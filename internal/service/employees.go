package service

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

type EmployeeRepository interface {
	FindPositionByID(ctx context.Context, id uuid.UUID) (models.Position, error)
	ListPositions(ctx context.Context) ([]models.Position, error)
	CreateEmployee(ctx context.Context, in models.NewEmployee) (models.EmployeeCreated, error)
	ListEmployees(ctx context.Context) ([]models.EmployeeListItem, error)
	EmployeeProgress(ctx context.Context, enrollmentID uuid.UUID) (models.Progress, error)
}

type EmployeeService struct {
	log             *slog.Logger
	repo            EmployeeRepository
	frontendBaseURL string
	invitationTTL   time.Duration
}

type CreateEmployeeInput struct {
	FirstName  string
	LastName   string
	Patronymic *string
	PositionID uuid.UUID
}

type CreateEmployeeResult struct {
	Employee            models.EmployeeCreated
	InvitationToken     string
	InvitationURL       string
	InvitationExpiresAt time.Time
}

type EmployeeWithProgress struct {
	Employee models.EmployeeListItem
	Progress models.Progress
}

func NewEmployeeService(
	log *slog.Logger,
	repo EmployeeRepository,
	frontendBaseURL string,
	invitationTTL time.Duration,
) *EmployeeService {
	return &EmployeeService{
		log:             log,
		repo:            repo,
		frontendBaseURL: strings.TrimRight(frontendBaseURL, "/"),
		invitationTTL:   invitationTTL,
	}
}

func (s *EmployeeService) Create(ctx context.Context, in CreateEmployeeInput) (CreateEmployeeResult, error) {
	if _, err := s.repo.FindPositionByID(ctx, in.PositionID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreateEmployeeResult{}, domain.ErrInvalidPosition
		}

		return CreateEmployeeResult{}, err
	}

	raw, hash, err := token.Generate()
	if err != nil {
		return CreateEmployeeResult{}, err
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
		return CreateEmployeeResult{}, err
	}

	return CreateEmployeeResult{
		Employee:            created,
		InvitationToken:     raw,
		InvitationURL:       s.frontendBaseURL + "/invite/" + raw,
		InvitationExpiresAt: created.Invitation.ExpiresAt,
	}, nil
}

func (s *EmployeeService) List(ctx context.Context) ([]EmployeeWithProgress, error) {
	employees, err := s.repo.ListEmployees(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]EmployeeWithProgress, 0, len(employees))
	for _, employee := range employees {
		progress, err := s.repo.EmployeeProgress(ctx, employee.Enrollment.ID)
		if err != nil {
			return nil, err
		}

		result = append(result, EmployeeWithProgress{
			Employee: employee,
			Progress: progress,
		})
	}

	return result, nil
}

func (s *EmployeeService) ListPositions(ctx context.Context) ([]models.Position, error) {
	return s.repo.ListPositions(ctx)
}
