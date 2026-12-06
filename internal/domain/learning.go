package domain

import (
	"github.com/google/uuid"

	"moy-business/internal/domain/models"
)

type Status string

const (
	StatusLocked     Status = "LOCKED"
	StatusAvailable  Status = "AVAILABLE"
	StatusInProgress Status = "IN_PROGRESS"
	StatusCompleted  Status = "COMPLETED"
)

type StepType string

const (
	StepLesson      StepType = "LESSON"
	StepQuiz        StepType = "QUIZ"
	StepCredentials StepType = "CREDENTIALS"
)

type NextStep struct {
	Type     StepType
	ModuleID *uuid.UUID
	ID       *uuid.UUID
}

type LessonView struct {
	Lesson models.Lesson
	Status Status
}

type QuizView struct {
	Quiz      models.QuizSummary
	Status    Status
	BestScore *float64
}

type ModuleView struct {
	Module      models.Module
	Status      Status
	CycleNumber int
	Lessons     []LessonView
	Quiz        *QuizView
}

type RouteView struct {
	Modules  []ModuleView
	NextStep *NextStep
}

type ProgressState struct {
	Progress      *models.ModuleProgress
	CompletedEver bool
}

type LearningState struct {
	Enrollment          models.Enrollment
	RouteTitle          string
	ModuleOrder         []models.Module
	Lessons             map[uuid.UUID][]models.Lesson
	Quizzes             map[uuid.UUID]*models.QuizSummary
	Progress            map[uuid.UUID]ProgressState
	CompletedLessons    map[uuid.UUID]bool
	AcknowledgedVersion map[uuid.UUID]int
	QuizPassed          map[uuid.UUID]bool
	QuizBestScore       map[uuid.UUID]*float64
	NeedsCredentials    bool
}

func BuildRoute(state LearningState) RouteView {
	view := RouteView{Modules: make([]ModuleView, 0, len(state.ModuleOrder))}

	previousCompleted := true

	for _, module := range state.ModuleOrder {
		progress := state.Progress[module.ID]
		moduleCompleted := progress.Progress != nil && progress.Progress.CompletedAt != nil

		status := StatusLocked
		switch {
		case moduleCompleted:
			status = StatusCompleted
		case progress.CompletedEver:
			status = StatusInProgress
		case previousCompleted:
			if progress.Progress != nil {
				status = StatusInProgress
			} else {
				status = StatusAvailable
			}
		}

		lessons := state.Lessons[module.ID]
		lessonViews := make([]LessonView, 0, len(lessons))
		allLessonsCompleted := true
		firstPendingGiven := false

		for _, lesson := range lessons {
			completed := state.CompletedLessons[lesson.ID]
			if !completed {
				allLessonsCompleted = false
			}

			lessonStatus := StatusLocked
			switch {
			case completed:
				lessonStatus = StatusCompleted
			case status == StatusCompleted:
				lessonStatus = StatusAvailable
			case status == StatusAvailable || status == StatusInProgress:
				if !firstPendingGiven {
					lessonStatus = StatusAvailable
					firstPendingGiven = true
				}
			}

			lessonViews = append(lessonViews, LessonView{Lesson: lesson, Status: lessonStatus})
		}

		var quizView *QuizView
		if quiz := state.Quizzes[module.ID]; quiz != nil {
			passed := state.QuizPassed[quiz.ID]

			quizStatus := StatusLocked
			switch {
			case passed:
				quizStatus = StatusCompleted
			case status == StatusCompleted:
				quizStatus = StatusLocked
			case (status == StatusAvailable || status == StatusInProgress) && allLessonsCompleted:
				quizStatus = StatusAvailable
			}

			quizView = &QuizView{
				Quiz:      *quiz,
				Status:    quizStatus,
				BestScore: state.QuizBestScore[quiz.ID],
			}
		}

		cycleNumber := 0
		if progress.Progress != nil {
			cycleNumber = progress.Progress.CycleNumber
		}

		view.Modules = append(view.Modules, ModuleView{
			Module:      module,
			Status:      status,
			CycleNumber: cycleNumber,
			Lessons:     lessonViews,
			Quiz:        quizView,
		})

		if view.NextStep == nil && (status == StatusAvailable || status == StatusInProgress) {
			for _, lesson := range lessons {
				if !state.CompletedLessons[lesson.ID] {
					moduleID := module.ID
					lessonID := lesson.ID
					view.NextStep = &NextStep{Type: StepLesson, ModuleID: &moduleID, ID: &lessonID}

					break
				}
			}

			if view.NextStep == nil {
				if quiz := state.Quizzes[module.ID]; quiz != nil && !state.QuizPassed[quiz.ID] {
					moduleID := module.ID
					quizID := quiz.ID
					view.NextStep = &NextStep{Type: StepQuiz, ModuleID: &moduleID, ID: &quizID}
				}
			}
		}

		if !progress.CompletedEver {
			previousCompleted = false
		}
	}

	if state.Enrollment.Status == models.EnrollmentCompleted ||
		state.Enrollment.Status == models.EnrollmentPendingReview {
		view.NextStep = nil
	} else if state.NeedsCredentials && state.preOnboardingCompleted() {
		view.NextStep = &NextStep{Type: StepCredentials}
	}

	return view
}

func (s LearningState) preOnboardingCompleted() bool {
	for _, module := range s.ModuleOrder {
		if !module.IsPreOnboarding {
			continue
		}

		progress := s.Progress[module.ID]

		return progress.Progress != nil && progress.Progress.CompletedAt != nil
	}

	return false
}

func (v RouteView) LessonStatus(lessonID uuid.UUID) (Status, bool) {
	for _, module := range v.Modules {
		for _, lesson := range module.Lessons {
			if lesson.Lesson.ID == lessonID {
				return lesson.Status, true
			}
		}
	}

	return StatusLocked, false
}

func (v RouteView) ModuleStatus(moduleID uuid.UUID) (Status, bool) {
	for _, module := range v.Modules {
		if module.Module.ID == moduleID {
			return module.Status, true
		}
	}

	return StatusLocked, false
}
