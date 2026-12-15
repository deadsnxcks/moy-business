package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/logger/sl"
	"moy-business/pkg/token"
)

type Repository interface {
	FindUserByEmail(ctx context.Context, email string) (models.User, error)
	FindUserByID(ctx context.Context, id uuid.UUID) (models.User, error)
	CreateSession(ctx context.Context, s models.NewSession) (models.Session, error)
	FindSessionByTokenHash(ctx context.Context, tokenHash string) (models.Session, error)
	RevokeSession(ctx context.Context, sessionID uuid.UUID) error
	FindInvitationByTokenHash(ctx context.Context, tokenHash string) (models.Invitation, error)
	FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error)
}

type Service struct {
	log        *slog.Logger
	repo       Repository
	sessionTTL time.Duration
}

type Result struct {
	Token      string
	ExpiresAt  time.Time
	Scope      models.Scope
	User       models.User
	Enrollment *models.Enrollment
}

func New(log *slog.Logger, repo Repository, sessionTTL time.Duration) *Service {
	return &Service{
		log:        log,
		repo:       repo,
		sessionTTL: sessionTTL,
	}
}

func (s *Service) Login(ctx context.Context, email, password string) (Result, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			s.log.WarnContext(ctx, "login failed",
				sl.Masked("email", email),
				slog.String("reason", "user_not_found"),
			)

			return Result{}, domain.ErrInvalidCredentials
		}

		return Result{}, err
	}

	if user.PasswordHash == nil {
		s.log.WarnContext(ctx, "login failed",
			slog.String("user_id", user.ID.String()),
			slog.String("reason", "no_password"),
		)

		return Result{}, domain.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		s.log.WarnContext(ctx, "login failed",
			slog.String("user_id", user.ID.String()),
			slog.String("reason", "wrong_password"),
		)

		return Result{}, domain.ErrInvalidCredentials
	}

	result, err := s.issue(ctx, user, models.ScopeFull, nil)
	if err != nil {
		return Result{}, err
	}

	s.log.InfoContext(ctx, "user logged in",
		slog.String("user_id", user.ID.String()),
		slog.String("role", string(user.Role)),
		slog.String("scope", string(models.ScopeFull)),
	)

	return result, nil
}

func (s *Service) InvitationLogin(ctx context.Context, raw string) (Result, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		s.log.WarnContext(ctx, "invitation login failed", slog.String("reason", "empty_token"))

		return Result{}, domain.ErrInvitationInvalid
	}

	invitation, err := s.repo.FindInvitationByTokenHash(ctx, token.Hash(raw))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			s.log.WarnContext(ctx, "invitation login failed", slog.String("reason", "not_found"))

			return Result{}, domain.ErrInvitationInvalid
		}

		return Result{}, err
	}

	if invitation.UsedAt != nil || !time.Now().Before(invitation.ExpiresAt) {
		s.log.WarnContext(ctx, "invitation login failed",
			slog.String("invitation_id", invitation.ID.String()),
			slog.String("reason", "used_or_expired"),
		)

		return Result{}, domain.ErrInvitationInvalid
	}

	user, err := s.repo.FindUserByID(ctx, invitation.UserID)
	if err != nil {
		return Result{}, err
	}

	result, err := s.issue(ctx, user, models.ScopePreOnboarding, &invitation.ID)
	if err != nil {
		return Result{}, err
	}

	s.log.InfoContext(ctx, "invitation session created",
		slog.String("user_id", user.ID.String()),
		slog.String("invitation_id", invitation.ID.String()),
		slog.String("scope", string(models.ScopePreOnboarding)),
	)

	return result, nil
}

func (s *Service) Authenticate(ctx context.Context, raw string) (models.AuthContext, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return models.AuthContext{}, domain.ErrUnauthorized
	}

	session, err := s.repo.FindSessionByTokenHash(ctx, token.Hash(raw))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return models.AuthContext{}, domain.ErrUnauthorized
		}

		return models.AuthContext{}, err
	}

	if session.IsRevoked() {
		return models.AuthContext{}, domain.ErrSessionRevoked
	}

	if session.IsExpired(time.Now()) {
		return models.AuthContext{}, domain.ErrSessionExpired
	}

	user, err := s.repo.FindUserByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return models.AuthContext{}, domain.ErrUnauthorized
		}

		return models.AuthContext{}, err
	}

	return models.AuthContext{
		SessionID:  session.ID,
		User:       user,
		Scope:      session.Scope,
		Enrollment: s.enrollment(ctx, user),
	}, nil
}

func (s *Service) Logout(ctx context.Context, sessionID uuid.UUID) error {
	if err := s.repo.RevokeSession(ctx, sessionID); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "user logged out", slog.String("session_id", sessionID.String()))

	return nil
}

func (s *Service) issue(
	ctx context.Context,
	user models.User,
	scope models.Scope,
	invitationID *uuid.UUID,
) (Result, error) {
	raw, hash, err := token.Generate()
	if err != nil {
		return Result{}, err
	}

	expiresAt := time.Now().Add(s.sessionTTL)

	session, err := s.repo.CreateSession(ctx, models.NewSession{
		UserID:       user.ID,
		Scope:        scope,
		InvitationID: invitationID,
		TokenHash:    hash,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		return Result{}, err
	}

	return Result{
		Token:      raw,
		ExpiresAt:  session.ExpiresAt,
		Scope:      session.Scope,
		User:       user,
		Enrollment: s.enrollment(ctx, user),
	}, nil
}

func (s *Service) enrollment(ctx context.Context, user models.User) *models.Enrollment {
	if user.Role != models.RoleEmployee {
		return nil
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, user.ID)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			s.log.WarnContext(ctx, "failed to load enrollment")
		}

		return nil
	}

	return &enrollment
}
