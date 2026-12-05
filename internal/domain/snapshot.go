package domain

import (
	"encoding/json"

	"github.com/google/uuid"
)

type QuizSnapshot struct {
	Questions []SnapshotQuestion `json:"questions"`
}

type SnapshotQuestion struct {
	ID          uuid.UUID        `json:"id"`
	Text        string           `json:"text"`
	Explanation string           `json:"explanation"`
	LessonID    *uuid.UUID       `json:"lesson_id"`
	Options     []SnapshotOption `json:"options"`
}

type SnapshotOption struct {
	ID        uuid.UUID `json:"id"`
	Text      string    `json:"text"`
	IsCorrect bool      `json:"is_correct"`
}

type SnapshotAnswer struct {
	OptionID  uuid.UUID `json:"option_id"`
	IsCorrect bool      `json:"is_correct"`
}

type SnapshotAnswers map[string]SnapshotAnswer

func ParseSnapshot(raw json.RawMessage) (QuizSnapshot, error) {
	var snapshot QuizSnapshot

	err := json.Unmarshal(raw, &snapshot)

	return snapshot, err
}

func ParseAnswers(raw json.RawMessage) (SnapshotAnswers, error) {
	answers := make(SnapshotAnswers)

	if len(raw) == 0 {
		return answers, nil
	}

	if err := json.Unmarshal(raw, &answers); err != nil {
		return nil, err
	}

	return answers, nil
}
