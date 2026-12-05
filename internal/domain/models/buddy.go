package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Message struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Role      string
	Content   string
	Sources   json.RawMessage
	CreatedAt time.Time
}

type IndexedMaterial struct {
	LessonID uuid.UUID
	Version  int
}
