package domain

import "errors"

var (
	ErrInvalidAdaptationState = errors.New("invalid adaptation state")
	ErrInvalidDecision        = errors.New("invalid decision")
)
