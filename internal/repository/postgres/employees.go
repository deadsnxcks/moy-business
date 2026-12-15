package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) ListPositions(ctx context.Context) ([]models.Position, error) {
	rows, err := r.queries.ListPositions(ctx)
	if err != nil {
		return nil, err
	}

	positions := make([]models.Position, 0, len(rows))
	for _, row := range rows {
		positions = append(positions, models.Position{
			ID:   row.ID,
			Name: row.Name,
		})
	}

	return positions, nil
}

func (r *Repository) FindPositionByID(ctx context.Context, id uuid.UUID) (models.Position, error) {
	row, err := r.queries.FindPositionByID(ctx, id)
	if err != nil {
		return models.Position{}, mapErr(err)
	}

	return models.Position{ID: row.ID, Name: row.Name}, nil
}

func (r *Repository) FindRouteByPositionID(ctx context.Context, positionID uuid.UUID) (models.Route, error) {
	row, err := r.queries.FindRouteByPositionID(ctx, positionID)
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

func (r *Repository) CreateEmployee(ctx context.Context, in models.NewEmployee) (models.EmployeeCreated, error) {
	const op = "repository.postgres.CreateEmployee"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	route, err := q.FindRouteByPositionID(ctx, in.PositionID)
	if err != nil {
		return models.EmployeeCreated{}, mapErr(err)
	}

	user, err := q.CreateUser(ctx, sqlcgen.CreateUserParams{
		FirstName:  in.FirstName,
		LastName:   in.LastName,
		Patronymic: in.Patronymic,
		PositionID: &in.PositionID,
	})
	if err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: create user: %w", op, err)
	}

	fullUser, err := q.FindUserWithPosition(ctx, user.ID)
	if err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: load user: %w", op, err)
	}

	enrollment, err := q.CreateEnrollment(ctx, sqlcgen.CreateEnrollmentParams{
		UserID:  user.ID,
		RouteID: route.ID,
	})
	if err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: create enrollment: %w", op, err)
	}

	invitation, err := q.CreateInvitation(ctx, sqlcgen.CreateInvitationParams{
		UserID:    user.ID,
		TokenHash: in.InvitationTokenHash,
		ExpiresAt: in.InvitationExpiresAt,
	})
	if err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: create invitation: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.EmployeeCreated{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return models.EmployeeCreated{
		User: models.User{
			ID:           fullUser.ID,
			FirstName:    fullUser.FirstName,
			LastName:     fullUser.LastName,
			Patronymic:   fullUser.Patronymic,
			Role:         models.Role(fullUser.Role),
			PositionID:   fullUser.PositionID,
			PositionName: fullUser.PositionName,
			Email:        fullUser.Email,
			PasswordHash: fullUser.PasswordHash,
			CreatedAt:    fullUser.CreatedAt,
			UpdatedAt:    fullUser.UpdatedAt,
		},
		Enrollment: toDomainEnrollment(enrollment),
		Invitation: models.Invitation{
			ID:        invitation.ID,
			UserID:    invitation.UserID,
			ExpiresAt: invitation.ExpiresAt,
			UsedAt:    invitation.UsedAt,
			CreatedAt: invitation.CreatedAt,
		},
	}, nil
}

func (r *Repository) ListEmployees(ctx context.Context) ([]models.EmployeeListItem, error) {
	rows, err := r.queries.ListEmployees(ctx)
	if err != nil {
		return nil, err
	}

	employees := make([]models.EmployeeListItem, 0, len(rows))
	for _, row := range rows {
		employees = append(employees, models.EmployeeListItem{
			User: models.User{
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
			},
			Enrollment: models.Enrollment{
				ID:        row.EnrollmentID,
				UserID:    row.ID,
				Status:    models.EnrollmentStatus(row.EnrollmentStatus),
				StartedAt: row.EnrollmentStartedAt,
			},
		})
	}

	return employees, nil
}

func (r *Repository) EmployeeProgress(ctx context.Context, enrollmentID uuid.UUID) (models.Progress, error) {
	row, err := r.queries.EmployeeProgress(ctx, enrollmentID)
	if err != nil {
		return models.Progress{}, mapErr(err)
	}

	return models.Progress{
		CompletedSteps: int(row.CompletedSteps),
		TotalSteps:     int(row.TotalSteps),
	}, nil
}

func toDomainEnrollment(enrollment sqlcgen.Enrollment) models.Enrollment {
	return models.Enrollment{
		ID:          enrollment.ID,
		UserID:      enrollment.UserID,
		RouteID:     enrollment.RouteID,
		Status:      models.EnrollmentStatus(enrollment.Status),
		StartedAt:   enrollment.StartedAt,
		CompletedAt: enrollment.CompletedAt,
	}
}

func (r *Repository) ReplaceInvitation(
	ctx context.Context,
	userID uuid.UUID,
	tokenHash string,
	expiresAt time.Time,
) (models.Invitation, error) {
	const op = "repository.postgres.ReplaceInvitation"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Invitation{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	if err := q.RevokeUserInvitations(ctx, userID); err != nil {
		return models.Invitation{}, fmt.Errorf("%s: revoke invitations: %w", op, err)
	}

	if err := q.RevokePreSessions(ctx, userID); err != nil {
		return models.Invitation{}, fmt.Errorf("%s: revoke sessions: %w", op, err)
	}

	row, err := q.CreateInvitation(ctx, sqlcgen.CreateInvitationParams{
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return models.Invitation{}, fmt.Errorf("%s: create: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Invitation{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return models.Invitation{
		ID:        row.ID,
		UserID:    row.UserID,
		ExpiresAt: row.ExpiresAt,
		UsedAt:    row.UsedAt,
		CreatedAt: row.CreatedAt,
	}, nil
}
