package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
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

type AuthService struct {
	log        *slog.Logger
	repo       Repository
	sessionTTL time.Duration
}

type AuthResult struct {
	Token      string
	ExpiresAt  time.Time
	Scope      models.Scope
	User       models.User
	Enrollment *models.Enrollment
}

func NewAuthService(log *slog.Logger, repo Repository, sessionTTL time.Duration) *AuthService {
	return &AuthService{
		log:        log,
		repo:       repo,
		sessionTTL: sessionTTL,
	}
}

func (s *AuthService) Login(ctx context.Context, email, password string) (AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AuthResult{}, domain.ErrInvalidCredentials
		}

		return AuthResult{}, err
	}

	if user.PasswordHash == nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		return AuthResult{}, domain.ErrInvalidCredentials
	}

	return s.issue(ctx, user, models.ScopeFull, nil)
}

func (s *AuthService) InvitationLogin(ctx context.Context, token string) (AuthResult, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return AuthResult{}, domain.ErrInvitationInvalid
	}

	invitation, err := s.repo.FindInvitationByTokenHash(ctx, hashToken(token))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AuthResult{}, domain.ErrInvitationInvalid
		}

		return AuthResult{}, err
	}

	if invitation.UsedAt != nil || !time.Now().Before(invitation.ExpiresAt) {
		return AuthResult{}, domain.ErrInvitationInvalid
	}

	user, err := s.repo.FindUserByID(ctx, invitation.UserID)
	if err != nil {
		return AuthResult{}, err
	}

	return s.issue(ctx, user, models.ScopePreOnboarding, &invitation.ID)
}

func (s *AuthService) Authenticate(ctx context.Context, token string) (models.AuthContext, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return models.AuthContext{}, domain.ErrUnauthorized
	}

	session, err := s.repo.FindSessionByTokenHash(ctx, hashToken(token))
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

func (s *AuthService) Logout(ctx context.Context, sessionID uuid.UUID) error {
	return s.repo.RevokeSession(ctx, sessionID)
}

func (s *AuthService) issue(
	ctx context.Context,
	user models.User,
	scope models.Scope,
	invitationID *uuid.UUID,
) (AuthResult, error) {
	raw, hash, err := generateToken()
	if err != nil {
		return AuthResult{}, err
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
		return AuthResult{}, err
	}

	return AuthResult{
		Token:      raw,
		ExpiresAt:  session.ExpiresAt,
		Scope:      session.Scope,
		User:       user,
		Enrollment: s.enrollment(ctx, user),
	}, nil
}

func (s *AuthService) enrollment(ctx context.Context, user models.User) *models.Enrollment {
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

func generateToken() (string, string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}

	raw := base64.RawURLEncoding.EncodeToString(b)

	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))

	return hex.EncodeToString(sum[:])
}
