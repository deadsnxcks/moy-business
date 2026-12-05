package models

import (
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleAdmin    Role = "ADMIN"
	RoleEmployee Role = "EMPLOYEE"
)

type User struct {
	ID           uuid.UUID
	FirstName    string
	LastName     string
	Patronymic   *string
	Role         Role
	PositionID   *uuid.UUID
	PositionName *string
	Email        *string
	PasswordHash *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Scope string

const (
	ScopePreOnboarding Scope = "PRE_ONBOARDING"
	ScopeFull          Scope = "FULL"
)

type Session struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Scope        Scope
	InvitationID *uuid.UUID
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	CreatedAt    time.Time
}

type NewSession struct {
	UserID       uuid.UUID
	Scope        Scope
	InvitationID *uuid.UUID
	TokenHash    string
	ExpiresAt    time.Time
}

type Invitation struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

type AuthContext struct {
	SessionID  uuid.UUID
	User       User
	Scope      Scope
	Enrollment *Enrollment
}

func (s Session) IsExpired(now time.Time) bool {
	return !now.Before(s.ExpiresAt)
}

func (s Session) IsRevoked() bool {
	return s.RevokedAt != nil
}
