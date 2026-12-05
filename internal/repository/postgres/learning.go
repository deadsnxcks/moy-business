package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) FindRouteByID(ctx context.Context, id uuid.UUID) (models.Route, error) {
	row, err := r.queries.FindRouteByID(ctx, id)
	if err != nil {
		return models.Route{}, mapErr(err)
	}

	return models.Route{
		ID:          row.ID,
		PositionID:  row.PositionID,
		Title:       row.Title,
		Description: row.Description,
	}, nil
}

func (r *Repository) ListModulesByRoute(ctx context.Context, routeID uuid.UUID) ([]models.Module, error) {
	rows, err := r.queries.ListModulesByRoute(ctx, routeID)
	if err != nil {
		return nil, err
	}

	modules := make([]models.Module, 0, len(rows))
	for _, row := range rows {
		modules = append(modules, models.Module{
			ID:              row.ID,
			RouteID:         row.RouteID,
			Code:            row.Code,
			Title:           row.Title,
			Description:     row.Description,
			SortOrder:       int(row.SortOrder),
			IsPreOnboarding: row.IsPreOnboarding,
			RequiresQuiz:    row.RequiresQuiz,
			LessonCount:     int(row.LessonCount),
			QuizID:          row.QuizID,
		})
	}

	return modules, nil
}

func (r *Repository) ListModuleProgressByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.ModuleProgress, error) {
	rows, err := r.queries.ListModuleProgressByEnrollment(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.ModuleProgress, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.ModuleProgress{
			ID:                 row.ID,
			EnrollmentID:       row.EnrollmentID,
			ModuleID:           row.ModuleID,
			CycleNumber:        int(row.CycleNumber),
			StartedAt:          row.StartedAt,
			CompletedAt:        row.CompletedAt,
			CompletedStepCount: intPtr(row.CompletedStepCount),
		})
	}

	return result, nil
}

func (r *Repository) ListLessonProgressByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.LessonProgress, error) {
	rows, err := r.queries.ListLessonProgressByEnrollment(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.LessonProgress, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.LessonProgress{
			ModuleProgressID: row.ModuleProgressID,
			LessonID:         row.LessonID,
			CompletedAt:      row.CompletedAt,
		})
	}

	return result, nil
}

func (r *Repository) ListAcknowledgementsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.Acknowledgement, error) {
	rows, err := r.queries.ListAcknowledgementsByEnrollment(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.Acknowledgement, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.Acknowledgement{
			ModuleProgressID: row.ModuleProgressID,
			LessonID:         row.LessonID,
			DocumentVersion:  int(row.DocumentVersion),
			AcknowledgedAt:   row.AcknowledgedAt,
		})
	}

	return result, nil
}

func (r *Repository) ListAttemptsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.AttemptResult, error) {
	rows, err := r.queries.ListAttemptsByEnrollment(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.AttemptResult, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.AttemptResult{
			ModuleProgressID: row.ModuleProgressID,
			QuizID:           row.QuizID,
			Score:            row.Score,
			IsPassed:         row.IsPassed,
			CompletedAt:      row.CompletedAt,
		})
	}

	return result, nil
}

func (r *Repository) EnsureModuleProgress(ctx context.Context, enrollmentID, moduleID uuid.UUID) (models.ModuleProgress, error) {
	row, err := r.queries.FindCurrentModuleProgress(ctx, sqlcgen.FindCurrentModuleProgressParams{
		EnrollmentID: enrollmentID,
		ModuleID:     moduleID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return r.createModuleProgress(ctx, enrollmentID, moduleID)
		}

		return models.ModuleProgress{}, err
	}

	return models.ModuleProgress{
		ID:                 row.ID,
		EnrollmentID:       row.EnrollmentID,
		ModuleID:           row.ModuleID,
		CycleNumber:        int(row.CycleNumber),
		StartedAt:          row.StartedAt,
		CompletedAt:        row.CompletedAt,
		CompletedStepCount: intPtr(row.CompletedStepCount),
	}, nil
}

func (r *Repository) createModuleProgress(ctx context.Context, enrollmentID, moduleID uuid.UUID) (models.ModuleProgress, error) {
	row, err := r.queries.CreateModuleProgress(ctx, sqlcgen.CreateModuleProgressParams{
		EnrollmentID: enrollmentID,
		ModuleID:     moduleID,
	})
	if err != nil {
		return models.ModuleProgress{}, err
	}

	return models.ModuleProgress{
		ID:                 row.ID,
		EnrollmentID:       row.EnrollmentID,
		ModuleID:           row.ModuleID,
		CycleNumber:        int(row.CycleNumber),
		StartedAt:          row.StartedAt,
		CompletedAt:        row.CompletedAt,
		CompletedStepCount: intPtr(row.CompletedStepCount),
	}, nil
}

func (r *Repository) CompleteLessonStep(ctx context.Context, moduleProgressID, lessonID uuid.UUID) error {
	return r.queries.CompleteLessonStep(ctx, sqlcgen.CompleteLessonStepParams{
		ModuleProgressID: moduleProgressID,
		LessonID:         lessonID,
	})
}

func (r *Repository) AcknowledgeDocument(
	ctx context.Context,
	userID, moduleProgressID, lessonID uuid.UUID,
	version int,
) error {
	return r.queries.AcknowledgeDocument(ctx, sqlcgen.AcknowledgeDocumentParams{
		UserID:           userID,
		ModuleProgressID: moduleProgressID,
		LessonID:         lessonID,
		DocumentVersion:  int32(version),
	})
}

func (r *Repository) CountCompletedLessons(ctx context.Context, moduleProgressID uuid.UUID) (int, error) {
	count, err := r.queries.CountCompletedLessons(ctx, moduleProgressID)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *Repository) IsQuizPassed(ctx context.Context, moduleProgressID, quizID uuid.UUID) (bool, error) {
	return r.queries.IsQuizPassed(ctx, sqlcgen.IsQuizPassedParams{
		ModuleProgressID: moduleProgressID,
		QuizID:           quizID,
	})
}

func (r *Repository) CompleteModuleProgress(ctx context.Context, moduleProgressID uuid.UUID, steps int) error {
	return r.queries.CompleteModuleProgress(ctx, sqlcgen.CompleteModuleProgressParams{
		ID:                 moduleProgressID,
		CompletedStepCount: int32Ptr(steps),
	})
}

func (r *Repository) AreAllModulesCompleted(ctx context.Context, routeID, enrollmentID uuid.UUID) (bool, error) {
	return r.queries.AreAllModulesCompleted(ctx, sqlcgen.AreAllModulesCompletedParams{
		RouteID:      routeID,
		EnrollmentID: enrollmentID,
	})
}

func (r *Repository) UpdateEnrollmentStatus(ctx context.Context, enrollmentID uuid.UUID, status models.EnrollmentStatus) error {
	return r.queries.UpdateEnrollmentStatus(ctx, sqlcgen.UpdateEnrollmentStatusParams{
		ID:     enrollmentID,
		Status: string(status),
	})
}

func (r *Repository) EmailExists(ctx context.Context, email string) (bool, error) {
	return r.queries.EmailExists(ctx, email)
}

func (r *Repository) IssueCredentials(
	ctx context.Context,
	userID uuid.UUID,
	email string,
	passwordHash string,
) error {
	const op = "repository.postgres.IssueCredentials"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if err := q.SetUserCredentials(ctx, sqlcgen.SetUserCredentialsParams{
		ID:           userID,
		Email:        &email,
		PasswordHash: &passwordHash,
	}); err != nil {
		return fmt.Errorf("%s: set credentials: %w", op, err)
	}

	invitation, err := q.FindActiveInvitationByUserID(ctx, userID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: find invitation: %w", op, err)
	}

	if err == nil {
		if err := q.MarkInvitationUsed(ctx, invitation.ID); err != nil {
			return fmt.Errorf("%s: mark invitation: %w", op, err)
		}
	}

	if err := q.RevokePreSessions(ctx, userID); err != nil {
		return fmt.Errorf("%s: revoke sessions: %w", op, err)
	}

	enrollment, err := q.FindActiveEnrollmentByUserID(ctx, userID)
	if err != nil {
		return fmt.Errorf("%s: find enrollment: %w", op, err)
	}

	if err := q.UpdateEnrollmentStatus(ctx, sqlcgen.UpdateEnrollmentStatusParams{
		ID:     enrollment.ID,
		Status: string(models.EnrollmentInProgress),
	}); err != nil {
		return fmt.Errorf("%s: update enrollment: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", op, err)
	}

	return nil
}

func intPtr(v *int32) *int {
	if v == nil {
		return nil
	}

	result := int(*v)

	return &result
}

func int32Ptr(v int) *int32 {
	result := int32(v)

	return &result
}

var _ = domain.ErrNotFound

func (r *Repository) CountActiveLessonsByModule(ctx context.Context, moduleID uuid.UUID) (int, error) {
	count, err := r.queries.CountActiveLessonsByModule(ctx, moduleID)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}
