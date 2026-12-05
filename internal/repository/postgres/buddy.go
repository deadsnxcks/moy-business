package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) ListReadyMaterialsForUser(
	ctx context.Context,
	enrollmentID uuid.UUID,
	fullAccess bool,
) ([]models.IndexedMaterial, error) {
	rows, err := r.queries.ListReadyMaterialsForUser(ctx, sqlcgen.ListReadyMaterialsForUserParams{
		ID:         enrollmentID,
		FullAccess: fullAccess,
	})
	if err != nil {
		return nil, err
	}

	result := make([]models.IndexedMaterial, 0, len(rows))
	for _, row := range rows {
		result = append(result, models.IndexedMaterial{
			LessonID: row.ID,
			Version:  int(row.Version),
		})
	}

	return result, nil
}

func (r *Repository) ListRecentMessages(ctx context.Context, userID uuid.UUID, limit int) ([]models.Message, error) {
	rows, err := r.queries.ListRecentMessages(ctx, sqlcgen.ListRecentMessagesParams{
		UserID: userID,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, err
	}

	result := make([]models.Message, 0, len(rows))
	for _, row := range rows {
		result = append(result, toDomainMessage(
			row.ID, row.UserID, row.Role, row.Content, row.Sources, row.CreatedAt,
		))
	}

	return result, nil
}

func (r *Repository) SaveMessagePair(
	ctx context.Context,
	userID uuid.UUID,
	question string,
	answer string,
	sources json.RawMessage,
) (models.Message, models.Message, error) {
	const op = "repository.postgres.SaveMessagePair"

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Message{}, models.Message{}, fmt.Errorf("%s: begin: %w", op, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := r.queries.WithTx(tx)

	userMessage, err := q.CreateMessage(ctx, sqlcgen.CreateMessageParams{
		UserID:  userID,
		Role:    "USER",
		Content: question,
		Sources: json.RawMessage("[]"),
	})
	if err != nil {
		return models.Message{}, models.Message{}, fmt.Errorf("%s: user message: %w", op, err)
	}

	assistantMessage, err := q.CreateMessage(ctx, sqlcgen.CreateMessageParams{
		UserID:  userID,
		Role:    "ASSISTANT",
		Content: answer,
		Sources: sources,
	})
	if err != nil {
		return models.Message{}, models.Message{}, fmt.Errorf("%s: assistant message: %w", op, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.Message{}, models.Message{}, fmt.Errorf("%s: commit: %w", op, err)
	}

	return toDomainMessage(
			userMessage.ID, userMessage.UserID, userMessage.Role,
			userMessage.Content, userMessage.Sources, userMessage.CreatedAt,
		), toDomainMessage(
			assistantMessage.ID, assistantMessage.UserID, assistantMessage.Role,
			assistantMessage.Content, assistantMessage.Sources, assistantMessage.CreatedAt,
		), nil
}

func toDomainMessage(
	id, userID uuid.UUID,
	role, content string,
	sources json.RawMessage,
	createdAt time.Time,
) models.Message {
	return models.Message{
		ID:        id,
		UserID:    userID,
		Role:      role,
		Content:   content,
		Sources:   sources,
		CreatedAt: createdAt,
	}
}
