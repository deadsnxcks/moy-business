package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) ListAcknowledgementDetails(
	ctx context.Context,
	enrollmentID uuid.UUID,
) ([]models.AcknowledgementDetail, error) {
	rows, err := r.queries.ListAcknowledgementDetails(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.AcknowledgementDetail, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.AcknowledgementDetail{
			LessonID:        row.LessonID,
			Title:           row.Title,
			DocumentVersion: int(row.DocumentVersion),
			CycleNumber:     int(row.CycleNumber),
			AcknowledgedAt:  row.AcknowledgedAt,
		})
	}

	return result, nil
}

func (r *Repository) ListDecisionsByEnrollment(
	ctx context.Context,
	enrollmentID uuid.UUID,
) ([]models.Decision, error) {
	rows, err := r.queries.ListDecisionsByEnrollment(ctx, enrollmentID)
	if err != nil {
		return nil, err
	}

	result := make([]models.Decision, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.Decision{
			ID:           row.ID,
			EnrollmentID: row.EnrollmentID,
			AdminID:      row.AdminID,
			Type:         models.DecisionType(row.Type),
			ModuleID:     row.ModuleID,
			Reason:       row.Reason,
			CreatedAt:    row.CreatedAt,
		})
	}

	return result, nil
}

func (r *Repository) FindLatestReworkDecision(
	ctx context.Context,
	enrollmentID uuid.UUID,
) (*models.Decision, error) {
	row, err := r.queries.FindLatestReworkDecision(ctx, enrollmentID)
	if err != nil {
		return nil, mapErr(err)
	}

	return &models.Decision{
		ID:           row.ID,
		EnrollmentID: row.EnrollmentID,
		AdminID:      row.AdminID,
		Type:         models.DecisionType(row.Type),
		ModuleID:     row.ModuleID,
		Reason:       row.Reason,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) ApplyDecision(ctx context.Context, in models.NewDecision) (models.Decision, error) {
	const op = "repository.postgres.ApplyDecision"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Decision{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if in.Type == models.DecisionReworkRequired && in.ModuleID != nil {
		if _, err := q.CreateReworkCycle(ctx, sqlcgen.CreateReworkCycleParams{
			EnrollmentID: in.EnrollmentID,
			ModuleID:     *in.ModuleID,
		}); err != nil {
			return models.Decision{}, fmt.Errorf("%s: create cycle: %w", op, err)
		}
	}

	status := models.EnrollmentCompleted
	if in.Type == models.DecisionReworkRequired {
		status = models.EnrollmentRework
	}

	if err := q.UpdateEnrollmentStatus(ctx, sqlcgen.UpdateEnrollmentStatusParams{
		ID:     in.EnrollmentID,
		Status: string(status),
	}); err != nil {
		return models.Decision{}, fmt.Errorf("%s: update enrollment: %w", op, err)
	}

	row, err := q.CreateDecision(ctx, sqlcgen.CreateDecisionParams{
		EnrollmentID: in.EnrollmentID,
		AdminID:      in.AdminID,
		Type:         string(in.Type),
		ModuleID:     in.ModuleID,
		Reason:       in.Reason,
	})
	if err != nil {
		return models.Decision{}, fmt.Errorf("%s: create decision: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Decision{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return models.Decision{
		ID:           row.ID,
		EnrollmentID: row.EnrollmentID,
		AdminID:      row.AdminID,
		Type:         models.DecisionType(row.Type),
		ModuleID:     row.ModuleID,
		Reason:       row.Reason,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) ListCompletedAttemptsByUser(
	ctx context.Context,
	userID uuid.UUID,
) ([]models.AttemptHistoryItem, error) {
	rows, err := r.queries.ListCompletedAttemptsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]models.AttemptHistoryItem, 0, len(rows))
	for _, row := range rows {
		completedAt := row.CompletedAt
		if completedAt == nil {
			continue
		}

		result = append(result, models.AttemptHistoryItem{
			ID:             row.ID,
			QuizID:         row.QuizID,
			QuizTitle:      row.QuizTitle,
			ModuleID:       row.ModuleID,
			ModuleTitle:    row.ModuleTitle,
			CycleNumber:    int(row.CycleNumber),
			CorrectAnswers: int(row.CorrectAnswers),
			Score:          row.Score,
			IsPassed:       row.IsPassed,
			PassingScore:   int(row.PassingScore),
			TotalQuestions: int(row.TotalQuestions),
			CompletedAt:    *completedAt,
			Snapshot:       row.Snapshot,
			Answers:        row.Answers,
		})
	}

	return result, nil
}

func (r *Repository) FindModuleInRoute(ctx context.Context, moduleID, routeID uuid.UUID) (models.Module, error) {
	row, err := r.queries.FindModuleInRoute(ctx, sqlcgen.FindModuleInRouteParams{
		ID:      moduleID,
		RouteID: routeID,
	})
	if err != nil {
		return models.Module{}, mapErr(err)
	}

	return models.Module{
		ID:              row.ID,
		RouteID:         row.RouteID,
		Code:            row.Code,
		Title:           row.Title,
		IsPreOnboarding: row.IsPreOnboarding,
	}, nil
}

func (r *Repository) FindUserWithPosition(ctx context.Context, id uuid.UUID) (models.User, error) {
	row, err := r.queries.FindUserWithPosition(ctx, id)
	if err != nil {
		return models.User{}, mapErr(err)
	}

	return models.User{
		ID:           row.ID,
		FirstName:    row.FirstName,
		LastName:     row.LastName,
		Patronymic:   row.Patronymic,
		Role:         models.Role(row.Role),
		PositionID:   row.PositionID,
		PositionName: row.PositionName,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}, nil
}

func (r *Repository) DeleteEmployee(ctx context.Context, userID uuid.UUID) error {
	const op = "repository.postgres.DeleteEmployee"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if _, err := q.FindUserWithPosition(ctx, userID); err != nil {
		return mapErr(err)
	}

	if err := q.RevokeUserSessions(ctx, userID); err != nil {
		return fmt.Errorf("%s: revoke sessions: %w", op, err)
	}

	if err := q.RevokeUserInvitations(ctx, userID); err != nil {
		return fmt.Errorf("%s: revoke invitations: %w", op, err)
	}

	if err := q.SoftDeleteUser(ctx, userID); err != nil {
		return fmt.Errorf("%s: soft delete: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%s: commit: %w", op, err)
	}

	return nil
}
