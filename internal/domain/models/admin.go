package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type DecisionType string

const (
	DecisionApproved       DecisionType = "APPROVED"
	DecisionReworkRequired DecisionType = "REWORK_REQUIRED"
)

type Decision struct {
	ID           uuid.UUID
	EnrollmentID uuid.UUID
	AdminID      uuid.UUID
	Type         DecisionType
	ModuleID     *uuid.UUID
	Reason       *string
	CreatedAt    time.Time
}

type ReworkInfo struct {
	ModuleID    uuid.UUID
	Reason      string
	CycleNumber int
	DecisionID  uuid.UUID
}

type AcknowledgementDetail struct {
	LessonID        uuid.UUID
	Title           string
	DocumentVersion int
	CycleNumber     int
	AcknowledgedAt  time.Time
}

type AttemptHistoryItem struct {
	ID             uuid.UUID
	QuizID         uuid.UUID
	QuizTitle      string
	ModuleID       uuid.UUID
	ModuleTitle    string
	CycleNumber    int
	CorrectAnswers int
	Score          float64
	IsPassed       bool
	PassingScore   int
	TotalQuestions int
	CompletedAt    time.Time
	Snapshot       json.RawMessage
	Answers        json.RawMessage
}

type NewDecision struct {
	EnrollmentID  uuid.UUID
	AdminID       uuid.UUID
	Type          DecisionType
	ModuleID      *uuid.UUID
	Reason        *string
	StartNewCycle bool
}
