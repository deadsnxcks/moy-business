package domain

import "errors"

var (
	ErrEmptyMessage  = errors.New("empty message")
	ErrAIUnavailable = errors.New("ai unavailable")
	ErrAIUpstream    = errors.New("ai upstream error")
)
