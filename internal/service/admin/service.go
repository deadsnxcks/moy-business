package admin

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	learningsvc "moy-business/internal/service/learning"
)

type Repository interface {
	FindUserWithPosition(ctx context.Context, id uuid.UUID) (models.User, error)
	FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error)
	ListAcknowledgementDetails(ctx context.Context, enrollmentID uuid.UUID) ([]models.AcknowledgementDetail, error)
	ListDecisionsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.Decision, error)
	ListCompletedAttemptsByUser(ctx context.Context, userID uuid.UUID) ([]models.AttemptHistoryItem, error)
	FindModuleInRoute(ctx context.Context, moduleID, routeID uuid.UUID) (models.Module, error)
	ApplyDecision(ctx context.Context, in models.NewDecision) (models.Decision, error)
	EmployeeProgress(ctx context.Context, enrollmentID uuid.UUID) (models.Progress, error)
	DeleteEmployee(ctx context.Context, userID uuid.UUID) error
}

type RouteProvider interface {
	RouteForUser(ctx context.Context, userID uuid.UUID, scope models.Scope) (learningsvc.RouteData, error)
}

type Service struct {
	repo  Repository
	route RouteProvider
	log   *slog.Logger
}

type Details struct {
	Employee         models.User
	Enrollment       models.Enrollment
	Route            learningsvc.RouteData
	Acknowledgements []models.AcknowledgementDetail
	Decisions        []models.Decision
}

type AttemptAnswer struct {
	QuestionText string
	SelectedText string
	CorrectText  string
	IsCorrect    bool
	Explanation  string
}

type Attempt struct {
	Item    models.AttemptHistoryItem
	Answers []AttemptAnswer
}

type DecideInput struct {
	Type     models.DecisionType
	ModuleID *uuid.UUID
	Reason   *string
}

type DecideResult struct {
	Decision models.Decision
	Status   models.EnrollmentStatus
	Progress models.Progress
}

func New(repo Repository, route RouteProvider, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{repo: repo, route: route, log: log}
}

func (s *Service) Employee(ctx context.Context, id uuid.UUID) (Details, error) {
	employee, err := s.repo.FindUserWithPosition(ctx, id)
	if err != nil {
		return Details{}, err
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, id)
	if err != nil {
		return Details{}, err
	}

	route, err := s.route.RouteForUser(ctx, id, models.ScopeFull)
	if err != nil {
		return Details{}, err
	}

	acknowledgements, err := s.repo.ListAcknowledgementDetails(ctx, enrollment.ID)
	if err != nil {
		return Details{}, err
	}

	decisions, err := s.repo.ListDecisionsByEnrollment(ctx, enrollment.ID)
	if err != nil {
		return Details{}, err
	}

	return Details{
		Employee:         employee,
		Enrollment:       enrollment,
		Route:            route,
		Acknowledgements: acknowledgements,
		Decisions:        decisions,
	}, nil
}

func (s *Service) Attempts(ctx context.Context, id uuid.UUID) ([]Attempt, error) {
	if _, err := s.repo.FindUserWithPosition(ctx, id); err != nil {
		return nil, err
	}

	items, err := s.repo.ListCompletedAttemptsByUser(ctx, id)
	if err != nil {
		return nil, err
	}

	attempts := make([]Attempt, 0, len(items))
	for _, item := range items {
		answers, err := buildAnswers(item)
		if err != nil {
			return nil, err
		}

		attempts = append(attempts, Attempt{Item: item, Answers: answers})
	}

	return attempts, nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.FindUserWithPosition(ctx, id); err != nil {
		return err
	}

	if err := s.repo.DeleteEmployee(ctx, id); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "employee deleted", slog.String("employee_id", id.String()))

	return nil
}

func (s *Service) Decide(
	ctx context.Context,
	adminID, employeeID uuid.UUID,
	in DecideInput,
) (DecideResult, error) {
	employee, err := s.repo.FindUserWithPosition(ctx, employeeID)
	if err != nil {
		return DecideResult{}, err
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, employee.ID)
	if err != nil {
		return DecideResult{}, err
	}

	if enrollment.Status != models.EnrollmentPendingReview {
		return DecideResult{}, domain.ErrInvalidAdaptationState
	}

	decision := models.NewDecision{
		EnrollmentID: enrollment.ID,
		AdminID:      adminID,
		Type:         in.Type,
	}

	switch in.Type {
	case models.DecisionApproved:
		decision.ModuleID = nil
		decision.Reason = nil
	case models.DecisionReworkRequired:
		if in.ModuleID == nil || in.Reason == nil || strings.TrimSpace(*in.Reason) == "" {
			return DecideResult{}, domain.ErrInvalidDecision
		}

		module, err := s.repo.FindModuleInRoute(ctx, *in.ModuleID, enrollment.RouteID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return DecideResult{}, domain.ErrInvalidDecision
			}

			return DecideResult{}, err
		}

		if module.IsPreOnboarding {
			return DecideResult{}, domain.ErrInvalidDecision
		}

		reason := strings.TrimSpace(*in.Reason)
		decision.ModuleID = &module.ID
		decision.Reason = &reason
	default:
		return DecideResult{}, domain.ErrInvalidDecision
	}

	saved, err := s.repo.ApplyDecision(ctx, decision)
	if err != nil {
		return DecideResult{}, err
	}

	attrs := []any{
		slog.String("decision_id", saved.ID.String()),
		slog.String("employee_id", employee.ID.String()),
		slog.String("admin_id", adminID.String()),
		slog.String("type", string(saved.Type)),
	}
	if saved.ModuleID != nil {
		attrs = append(attrs, slog.String("module_id", saved.ModuleID.String()))
	}

	s.log.InfoContext(ctx, "adaptation decision created", attrs...)

	status := models.EnrollmentCompleted
	if saved.Type == models.DecisionReworkRequired {
		status = models.EnrollmentRework
	}

	progress, err := s.repo.EmployeeProgress(ctx, enrollment.ID)
	if err != nil {
		return DecideResult{}, err
	}

	return DecideResult{
		Decision: saved,
		Status:   status,
		Progress: progress,
	}, nil
}

func buildAnswers(item models.AttemptHistoryItem) ([]AttemptAnswer, error) {
	snapshot, err := domain.ParseSnapshot(item.Snapshot)
	if err != nil {
		return nil, err
	}

	answers, err := domain.ParseAnswers(item.Answers)
	if err != nil {
		return nil, err
	}

	result := make([]AttemptAnswer, 0, len(snapshot.Questions))
	for _, question := range snapshot.Questions {
		record, ok := answers[question.ID.String()]

		answer := AttemptAnswer{
			QuestionText: question.Text,
			Explanation:  question.Explanation,
		}

		for _, option := range question.Options {
			if option.IsCorrect {
				answer.CorrectText = option.Text
			}

			if ok && option.ID == record.OptionID {
				answer.SelectedText = option.Text
			}
		}

		if ok {
			answer.IsCorrect = record.IsCorrect
		}

		result = append(result, answer)
	}

	return result, nil
}
