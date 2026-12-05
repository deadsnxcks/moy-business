package domain

import "errors"

var (
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrSessionExpired      = errors.New("session expired")
	ErrSessionRevoked      = errors.New("session revoked")
	ErrInvitationInvalid   = errors.New("invitation invalid")
	ErrInvalidPosition     = errors.New("invalid position")
	ErrInvalidLesson       = errors.New("invalid lesson")
	ErrInvalidQuiz         = errors.New("invalid quiz")
	ErrUnsupportedFileType = errors.New("unsupported file type")
	ErrFileTooLarge        = errors.New("file too large")
	ErrForbidden           = errors.New("forbidden")
	ErrNotFound            = errors.New("not found")
)
