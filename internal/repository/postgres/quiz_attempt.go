package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres/sqlcgen"
)

func (r *Repository) FindCurrentModuleProgress(
	ctx context.Context,
	enrollmentID, moduleID uuid.UUID,
) (models.ModuleProgress, error) {
	row, err := r.queries.FindCurrentModuleProgress(ctx, sqlcgen.FindCurrentModuleProgressParams{
		EnrollmentID: enrollmentID,
		ModuleID:     moduleID,
	})
	if err != nil {
		return models.ModuleProgress{}, mapErr(err)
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

func (r *Repository) AbandonActiveAttempts(ctx context.Context, moduleProgressID, quizID uuid.UUID) error {
	return r.queries.AbandonActiveAttempts(ctx, sqlcgen.AbandonActiveAttemptsParams{
		ModuleProgressID: moduleProgressID,
		QuizID:           quizID,
	})
}

func (r *Repository) CreateAttempt(ctx context.Context, in models.NewAttempt) (models.QuizAttempt, error) {
	row, err := r.queries.CreateQuizAttempt(ctx, sqlcgen.CreateQuizAttemptParams{
		ModuleProgressID: in.ModuleProgressID,
		QuizID:           in.QuizID,
		Snapshot:         in.Snapshot,
		PassingScore:     int32(in.PassingScore),
		TotalQuestions:   int32(in.TotalQuestions),
	})
	if err != nil {
		return models.QuizAttempt{}, err
	}

	return attemptFrom(
		row.ID, row.ModuleProgressID, row.QuizID, row.Status, row.Snapshot, row.Answers,
		row.PassingScore, row.TotalQuestions, row.CorrectAnswers, row.Score, row.IsPassed,
		row.StartedAt, row.CompletedAt,
	), nil
}

func (r *Repository) FindAttemptForUser(
	ctx context.Context,
	attemptID, userID uuid.UUID,
) (models.QuizAttempt, error) {
	row, err := r.queries.FindAttemptForUser(ctx, sqlcgen.FindAttemptForUserParams{
		ID:     attemptID,
		UserID: userID,
	})
	if err != nil {
		return models.QuizAttempt{}, mapErr(err)
	}

	return attemptFrom(
		row.ID, row.ModuleProgressID, row.QuizID, row.Status, row.Snapshot, row.Answers,
		row.PassingScore, row.TotalQuestions, row.CorrectAnswers, row.Score, row.IsPassed,
		row.StartedAt, row.CompletedAt,
	), nil
}

func (r *Repository) UpdateAttemptAnswers(ctx context.Context, attemptID uuid.UUID, answers json.RawMessage) error {
	return r.queries.UpdateAttemptAnswers(ctx, sqlcgen.UpdateAttemptAnswersParams{
		ID:      attemptID,
		Answers: answers,
	})
}

func (r *Repository) CompleteAttempt(
	ctx context.Context,
	attemptID uuid.UUID,
	correct int,
	score float64,
	passed bool,
) error {
	correct32 := int32(correct)

	return r.queries.CompleteAttempt(ctx, sqlcgen.CompleteAttemptParams{
		ID:             attemptID,
		CorrectAnswers: &correct32,
		Column3:        score,
		IsPassed:       &passed,
	})
}

func attemptFrom(
	id, moduleProgressID, quizID uuid.UUID,
	status string,
	snapshot, answers json.RawMessage,
	passingScore, totalQuestions, correctAnswers int32,
	score float64,
	passed bool,
	started time.Time,
	completed *time.Time,
) models.QuizAttempt {
	return models.QuizAttempt{
		ID:               id,
		ModuleProgressID: moduleProgressID,
		QuizID:           quizID,
		Status:           models.AttemptStatus(status),
		Snapshot:         snapshot,
		Answers:          answers,
		PassingScore:     int(passingScore),
		TotalQuestions:   int(totalQuestions),
		CorrectAnswers:   int(correctAnswers),
		Score:            score,
		IsPassed:         passed,
		StartedAt:        started,
		CompletedAt:      completed,
	}
}
