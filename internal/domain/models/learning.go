package models

import (
	"time"

	"github.com/google/uuid"
)

type ModuleProgress struct {
	ID                 uuid.UUID
	EnrollmentID       uuid.UUID
	ModuleID           uuid.UUID
	CycleNumber        int
	StartedAt          *time.Time
	CompletedAt        *time.Time
	CompletedStepCount *int
}

type LessonProgress struct {
	ModuleProgressID uuid.UUID
	LessonID         uuid.UUID
	CompletedAt      time.Time
}

type Acknowledgement struct {
	ModuleProgressID uuid.UUID
	LessonID         uuid.UUID
	DocumentVersion  int
	AcknowledgedAt   time.Time
}

type AttemptResult struct {
	ModuleProgressID uuid.UUID
	QuizID           uuid.UUID
	Score            float64
	IsPassed         bool
	CompletedAt      *time.Time
}

type Contact struct {
	ID             string
	Name           string
	JobTitle       string
	Responsibility string
	Email          string
	Phone          string
}
