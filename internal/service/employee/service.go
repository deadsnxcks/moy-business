package employee

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/token"
)

type Repository interface {
	FindPositionByID(ctx context.Context, id uuid.UUID) (models.Position, error)
	ListPositions(ctx context.Context) ([]models.Position, error)
	CreateEmployee(ctx context.Context, in models.NewEmployee) (models.EmployeeCreated, error)
	ListEmployees(ctx context.Context) ([]models.EmployeeListItem, error)
	EmployeeProgress(ctx context.Context, enrollmentID uuid.UUID) (models.Progress, error)
	FindUserWithPosition(ctx context.Context, id uuid.UUID) (models.User, error)
	ReplaceInvitation(
		ctx context.Context,
		userID uuid.UUID,
		tokenHash string,
		expiresAt time.Time,
	) (models.Invitation, error)
}

type Service struct {
	log             *slog.Logger
	repo            Repository
	frontendBaseURL string
	invitationTTL   time.Duration
}

type CreateInput struct {
	FirstName  string
	LastName   string
	Patronymic *string
	PositionID uuid.UUID
}

type CreateResult struct {
	Employee            models.EmployeeCreated
	InvitationToken     string
	InvitationURL       string
	InvitationExpiresAt time.Time
}

type ReissueResult struct {
	InvitationURL string
	ExpiresAt     time.Time
}

type WithProgress struct {
	Employee models.EmployeeListItem
	Progress models.Progress
}

func New(
	log *slog.Logger,
	repo Repository,
	frontendBaseURL string,
	invitationTTL time.Duration,
) *Service {
	return &Service{
		log:             log,
		repo:            repo,
		frontendBaseURL: strings.TrimRight(frontendBaseURL, "/"),
		invitationTTL:   invitationTTL,
	}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (CreateResult, error) {
	if _, err := s.repo.FindPositionByID(ctx, in.PositionID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreateResult{}, domain.ErrInvalidPosition
		}

		return CreateResult{}, err
	}

	raw, hash, err := token.Generate()
	if err != nil {
		return CreateResult{}, err
	}

	expiresAt := time.Now().Add(s.invitationTTL)

	created, err := s.repo.CreateEmployee(ctx, models.NewEmployee{
		FirstName:           strings.TrimSpace(in.FirstName),
		LastName:            strings.TrimSpace(in.LastName),
		Patronymic:          in.Patronymic,
		PositionID:          in.PositionID,
		InvitationTokenHash: hash,
		InvitationExpiresAt: expiresAt,
	})
	if err != nil {
		return CreateResult{}, err
	}

	s.log.InfoContext(ctx, "employee created",
		slog.String("employee_id", created.User.ID.String()),
		slog.String("enrollment_id", created.Enrollment.ID.String()),
		slog.String("position_id", in.PositionID.String()),
	)

	return CreateResult{
		Employee:            created,
		InvitationToken:     raw,
		InvitationURL:       s.frontendBaseURL + "/invite/" + raw,
		InvitationExpiresAt: created.Invitation.ExpiresAt,
	}, nil
}

func (s *Service) ReissueInvitation(ctx context.Context, userID uuid.UUID) (ReissueResult, error) {
	user, err := s.repo.FindUserWithPosition(ctx, userID)
	if err != nil {
		return ReissueResult{}, err
	}

	if user.Email != nil {
		return ReissueResult{}, domain.ErrAccountAlreadyIssued
	}

	raw, hash, err := token.Generate()
	if err != nil {
		return ReissueResult{}, err
	}

	expiresAt := time.Now().Add(s.invitationTTL)

	invitation, err := s.repo.ReplaceInvitation(ctx, userID, hash, expiresAt)
	if err != nil {
		return ReissueResult{}, err
	}

	s.log.InfoContext(ctx, "invitation reissued",
		slog.String("employee_id", userID.String()),
		slog.Time("expires_at", invitation.ExpiresAt),
	)

	return ReissueResult{
		InvitationURL: s.frontendBaseURL + "/invite/" + raw,
		ExpiresAt:     invitation.ExpiresAt,
	}, nil
}

func (s *Service) List(ctx context.Context) ([]WithProgress, error) {
	employees, err := s.repo.ListEmployees(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]WithProgress, 0, len(employees))
	for _, employee := range employees {
		progress, err := s.repo.EmployeeProgress(ctx, employee.Enrollment.ID)
		if err != nil {
			return nil, err
		}

		if employee.Enrollment.Status == models.EnrollmentCompleted ||
			employee.Enrollment.Status == models.EnrollmentPendingReview {
			progress.CompletedSteps = progress.TotalSteps
		}

		result = append(result, WithProgress{
			Employee: employee,
			Progress: progress,
		})
	}

	return result, nil
}

func (s *Service) ListPositions(ctx context.Context) ([]models.Position, error) {
	return s.repo.ListPositions(ctx)
}
