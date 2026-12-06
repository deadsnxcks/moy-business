package models

import (
	"time"

	"github.com/google/uuid"
)

type LessonType string

const (
	LessonArticle LessonType = "ARTICLE"
	LessonPDF     LessonType = "PDF"
)

type IndexStatus string

const (
	IndexPending IndexStatus = "PENDING"
	IndexReady   IndexStatus = "READY"
	IndexError   IndexStatus = "ERROR"
)

type Module struct {
	ID              uuid.UUID
	RouteID         uuid.UUID
	Code            string
	Title           string
	Description     string
	SortOrder       int
	IsPreOnboarding bool
	RequiresQuiz    bool
	LessonCount     int
	QuizID          *uuid.UUID
}

type Lesson struct {
	ID                      uuid.UUID
	ModuleID                uuid.UUID
	Title                   string
	Type                    LessonType
	Content                 *string
	FileID                  *uuid.UUID
	ImageIDs                []uuid.UUID
	SortOrder               int
	RequiresAcknowledgement bool
	Version                 int
	IndexStatus             IndexStatus
	IndexError              *string
	UpdatedAt               time.Time
}

type NewModule struct {
	RouteID      *uuid.UUID
	Code         string
	Title        string
	Description  string
	RequiresQuiz bool
}

type NewLesson struct {
	ModuleID                uuid.UUID
	Title                   string
	Type                    LessonType
	Content                 *string
	FileID                  *uuid.UUID
	ImageIDs                []uuid.UUID
	RequiresAcknowledgement bool
}

type Quiz struct {
	ID           uuid.UUID
	ModuleID     uuid.UUID
	Title        string
	PassingScore int
	Version      int
	Questions    []Question
}

type QuizSummary struct {
	ID            uuid.UUID
	Title         string
	PassingScore  int
	QuestionCount int
	Version       int
}

type Question struct {
	ID          uuid.UUID
	Text        string
	Explanation string
	LessonID    *uuid.UUID
	SortOrder   int
	Options     []Option
}

type Option struct {
	ID        uuid.UUID
	Text      string
	IsCorrect bool
	SortOrder int
}

type NewQuiz struct {
	ModuleID     uuid.UUID
	Title        string
	PassingScore int
	Questions    []NewQuestion
}

type NewQuestion struct {
	Text        string
	Explanation string
	LessonID    *uuid.UUID
	Options     []NewOption
}

type NewOption struct {
	Text      string
	IsCorrect bool
}

type File struct {
	ID           uuid.UUID
	StorageKey   string
	OriginalName string
	MimeType     string
	SizeBytes    int64
	Sha256       string
	CreatedAt    time.Time
}

type NewFile struct {
	StorageKey   string
	OriginalName string
	MimeType     string
	SizeBytes    int64
	Sha256       string
}
