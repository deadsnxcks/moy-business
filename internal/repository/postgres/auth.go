package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) FindUserByEmail(ctx context.Context, email string) (models.User, error) {
	row, err := r.queries.FindUserByEmail(ctx, email)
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

func (r *Repository) FindUserByID(ctx context.Context, id uuid.UUID) (models.User, error) {
	row, err := r.queries.FindUserByID(ctx, id)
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

func (r *Repository) CreateSession(ctx context.Context, s models.NewSession) (models.Session, error) {
	row, err := r.queries.CreateSession(ctx, sqlcgen.CreateSessionParams{
		UserID:       s.UserID,
		Scope:        string(s.Scope),
		InvitationID: s.InvitationID,
		TokenHash:    s.TokenHash,
		ExpiresAt:    s.ExpiresAt,
	})
	if err != nil {
		return models.Session{}, err
	}

	return models.Session{
		ID:           row.ID,
		UserID:       row.UserID,
		Scope:        models.Scope(row.Scope),
		InvitationID: row.InvitationID,
		ExpiresAt:    row.ExpiresAt,
		RevokedAt:    row.RevokedAt,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) FindSessionByTokenHash(ctx context.Context, tokenHash string) (models.Session, error) {
	row, err := r.queries.FindSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return models.Session{}, mapErr(err)
	}

	return models.Session{
		ID:           row.ID,
		UserID:       row.UserID,
		Scope:        models.Scope(row.Scope),
		InvitationID: row.InvitationID,
		ExpiresAt:    row.ExpiresAt,
		RevokedAt:    row.RevokedAt,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) RevokeSession(ctx context.Context, sessionID uuid.UUID) error {
	return r.queries.RevokeSession(ctx, sessionID)
}

func (r *Repository) FindInvitationByTokenHash(ctx context.Context, tokenHash string) (models.Invitation, error) {
	row, err := r.queries.FindInvitationByTokenHash(ctx, tokenHash)
	if err != nil {
		return models.Invitation{}, mapErr(err)
	}

	return models.Invitation{
		ID:        row.ID,
		UserID:    row.UserID,
		ExpiresAt: row.ExpiresAt,
		UsedAt:    row.UsedAt,
		CreatedAt: row.CreatedAt,
	}, nil
}

func (r *Repository) FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error) {
	row, err := r.queries.FindActiveEnrollmentByUserID(ctx, userID)
	if err != nil {
		return models.Enrollment{}, mapErr(err)
	}

	return models.Enrollment{
		ID:          row.ID,
		UserID:      row.UserID,
		RouteID:     row.RouteID,
		Status:      models.EnrollmentStatus(row.Status),
		StartedAt:   row.StartedAt,
		CompletedAt: row.CompletedAt,
	}, nil
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}

	return err
}
