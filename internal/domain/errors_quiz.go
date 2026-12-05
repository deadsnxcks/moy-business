package domain

import "errors"

var (
	ErrQuizAlreadyPassed    = errors.New("quiz already passed")
	ErrAttemptIncomplete    = errors.New("attempt incomplete")
	ErrAnswerAlreadyChecked = errors.New("answer already checked")
	ErrAttemptNotFound      = errors.New("attempt not found")
	ErrInvalidAnswer        = errors.New("invalid answer")
)
