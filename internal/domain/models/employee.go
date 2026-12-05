package models

import (
	"time"

	"github.com/google/uuid"
)

type Position struct {
	ID   uuid.UUID
	Name string
}

type Route struct {
	ID          uuid.UUID
	PositionID  uuid.UUID
	Title       string
	Description string
}

type NewEmployee struct {
	FirstName           string
	LastName            string
	Patronymic          *string
	PositionID          uuid.UUID
	InvitationTokenHash string
	InvitationExpiresAt time.Time
}

type EmployeeCreated struct {
	User       User
	Enrollment Enrollment
	Invitation Invitation
}

type EmployeeListItem struct {
	User       User
	Enrollment Enrollment
}

type Progress struct {
	CompletedSteps int
	TotalSteps     int
}
