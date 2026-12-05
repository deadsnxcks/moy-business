package postgres

import (
	"context"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) CreateFile(ctx context.Context, in models.NewFile) (models.File, error) {
	row, err := r.queries.CreateFile(ctx, sqlcgen.CreateFileParams{
		StorageKey:   in.StorageKey,
		OriginalName: in.OriginalName,
		MimeType:     in.MimeType,
		SizeBytes:    in.SizeBytes,
		Sha256:       in.Sha256,
	})
	if err != nil {
		return models.File{}, err
	}

	return models.File{
		ID:           row.ID,
		StorageKey:   row.StorageKey,
		OriginalName: row.OriginalName,
		MimeType:     row.MimeType,
		SizeBytes:    row.SizeBytes,
		Sha256:       row.Sha256,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error) {
	row, err := r.queries.FindFileByID(ctx, id)
	if err != nil {
		return models.File{}, mapErr(err)
	}

	return models.File{
		ID:           row.ID,
		StorageKey:   row.StorageKey,
		OriginalName: row.OriginalName,
		MimeType:     row.MimeType,
		SizeBytes:    row.SizeBytes,
		Sha256:       row.Sha256,
		CreatedAt:    row.CreatedAt,
	}, nil
}

func (r *Repository) CanEmployeeAccessFile(
	ctx context.Context,
	fileID uuid.UUID,
	userID uuid.UUID,
	fullAccess bool,
) (bool, error) {
	return r.queries.CanEmployeeAccessFile(ctx, sqlcgen.CanEmployeeAccessFileParams{
		FileID:     &fileID,
		UserID:     userID,
		FullAccess: fullAccess,
	})
}
