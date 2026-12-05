package models

import (
	"time"

	"github.com/google/uuid"
)

type EnrollmentStatus string

const (
	EnrollmentPreOnboarding EnrollmentStatus = "PRE_ONBOARDING"
	EnrollmentInProgress    EnrollmentStatus = "IN_PROGRESS"
	EnrollmentPendingReview EnrollmentStatus = "PENDING_REVIEW"
	EnrollmentRework        EnrollmentStatus = "REWORK"
	EnrollmentCompleted     EnrollmentStatus = "COMPLETED"
)

type Enrollment struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	RouteID     uuid.UUID
	Status      EnrollmentStatus
	StartedAt   time.Time
	CompletedAt *time.Time
}
