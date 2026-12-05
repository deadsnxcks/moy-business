package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AttemptStatus string

const (
	AttemptInProgress AttemptStatus = "IN_PROGRESS"
	AttemptCompleted  AttemptStatus = "COMPLETED"
	AttemptAbandoned  AttemptStatus = "ABANDONED"
)

type QuizAttempt struct {
	ID               uuid.UUID
	ModuleProgressID uuid.UUID
	QuizID           uuid.UUID
	Status           AttemptStatus
	Snapshot         json.RawMessage
	Answers          json.RawMessage
	PassingScore     int
	TotalQuestions   int
	CorrectAnswers   int
	Score            float64
	IsPassed         bool
	StartedAt        time.Time
	CompletedAt      *time.Time
}

type NewAttempt struct {
	ModuleProgressID uuid.UUID
	QuizID           uuid.UUID
	Snapshot         json.RawMessage
	PassingScore     int
	TotalQuestions   int
}
