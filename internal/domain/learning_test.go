package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain/models"
)

func testModule(code string, order int) models.Module {
	return models.Module{
		ID:        uuid.New(),
		Code:      code,
		Title:     code,
		SortOrder: order,
	}
}

func testLesson(moduleID uuid.UUID, order int) models.Lesson {
	return models.Lesson{ID: uuid.New(), ModuleID: moduleID, Title: "l", SortOrder: order}
}

func completedProgress(cycle int) *models.ModuleProgress {
	now := time.Now()

	return &models.ModuleProgress{
		ID:          uuid.New(),
		CycleNumber: cycle,
		StartedAt:   &now,
		CompletedAt: &now,
	}
}

func TestBuildRouteSequentialUnlock(t *testing.T) {
	m1 := testModule("M1", 0)
	m2 := testModule("M2", 1)
	l1 := testLesson(m1.ID, 1)
	l2 := testLesson(m1.ID, 2)
	l3 := testLesson(m2.ID, 1)

	state := LearningState{
		ModuleOrder:         []models.Module{m1, m2},
		Lessons:             map[uuid.UUID][]models.Lesson{m1.ID: {l1, l2}, m2.ID: {l3}},
		Quizzes:             map[uuid.UUID]*models.QuizSummary{},
		Progress:            map[uuid.UUID]ProgressState{},
		CompletedLessons:    map[uuid.UUID]bool{},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
	}

	view := BuildRoute(state)

	if view.Modules[0].Status != StatusAvailable {
		t.Fatalf("first module = %s, want AVAILABLE", view.Modules[0].Status)
	}
	if view.Modules[1].Status != StatusLocked {
		t.Fatalf("second module = %s, want LOCKED", view.Modules[1].Status)
	}
	if view.Modules[0].Lessons[0].Status != StatusAvailable {
		t.Fatalf("first lesson = %s, want AVAILABLE", view.Modules[0].Lessons[0].Status)
	}
	if view.Modules[0].Lessons[1].Status != StatusLocked {
		t.Fatalf("second lesson = %s, want LOCKED", view.Modules[0].Lessons[1].Status)
	}
	if view.NextStep == nil || view.NextStep.Type != StepLesson || *view.NextStep.ID != l1.ID {
		t.Fatal("next step must be the first lesson")
	}
}

func TestBuildRouteQuizAfterLessons(t *testing.T) {
	m1 := testModule("M1", 0)
	l1 := testLesson(m1.ID, 1)
	quiz := &models.QuizSummary{ID: uuid.New(), Title: "q", PassingScore: 80}

	state := LearningState{
		ModuleOrder:         []models.Module{m1},
		Lessons:             map[uuid.UUID][]models.Lesson{m1.ID: {l1}},
		Quizzes:             map[uuid.UUID]*models.QuizSummary{m1.ID: quiz},
		Progress:            map[uuid.UUID]ProgressState{m1.ID: {Progress: &models.ModuleProgress{ID: uuid.New(), CycleNumber: 1}}},
		CompletedLessons:    map[uuid.UUID]bool{l1.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
	}

	view := BuildRoute(state)

	if view.Modules[0].Quiz == nil || view.Modules[0].Quiz.Status != StatusAvailable {
		t.Fatal("quiz must be available after all lessons")
	}
	if view.NextStep == nil || view.NextStep.Type != StepQuiz {
		t.Fatal("next step must be the quiz")
	}
}

func TestBuildRouteCompletedModuleUnlocksNext(t *testing.T) {
	m1 := testModule("M1", 0)
	m2 := testModule("M2", 1)
	l1 := testLesson(m1.ID, 1)
	l2 := testLesson(m2.ID, 1)
	quiz := &models.QuizSummary{ID: uuid.New(), Title: "q", PassingScore: 80}

	state := LearningState{
		ModuleOrder: []models.Module{m1, m2},
		Lessons:     map[uuid.UUID][]models.Lesson{m1.ID: {l1}, m2.ID: {l2}},
		Quizzes:     map[uuid.UUID]*models.QuizSummary{m1.ID: quiz},
		Progress: map[uuid.UUID]ProgressState{
			m1.ID: {Progress: completedProgress(1), CompletedEver: true},
			m2.ID: {},
		},
		CompletedLessons:    map[uuid.UUID]bool{l1.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{quiz.ID: true},
	}

	view := BuildRoute(state)

	if view.Modules[0].Status != StatusCompleted {
		t.Fatalf("first module = %s, want COMPLETED", view.Modules[0].Status)
	}
	if view.Modules[0].Quiz.Status != StatusCompleted {
		t.Fatalf("quiz = %s, want COMPLETED", view.Modules[0].Quiz.Status)
	}
	if view.Modules[1].Status != StatusAvailable {
		t.Fatalf("second module = %s, want AVAILABLE", view.Modules[1].Status)
	}
	if view.NextStep == nil || *view.NextStep.ID != l2.ID {
		t.Fatal("next step must be the first lesson of the next module")
	}
}

func TestBuildRouteCredentialsStep(t *testing.T) {
	m1 := testModule("PRE_ONBOARDING", 0)
	m1.IsPreOnboarding = true
	l1 := testLesson(m1.ID, 1)

	state := LearningState{
		ModuleOrder:         []models.Module{m1},
		Lessons:             map[uuid.UUID][]models.Lesson{m1.ID: {l1}},
		Quizzes:             map[uuid.UUID]*models.QuizSummary{},
		Progress:            map[uuid.UUID]ProgressState{m1.ID: {Progress: completedProgress(1), CompletedEver: true}},
		CompletedLessons:    map[uuid.UUID]bool{l1.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
		NeedsCredentials:    true,
	}

	view := BuildRoute(state)

	if view.NextStep == nil || view.NextStep.Type != StepCredentials {
		t.Fatal("next step must request credentials")
	}
}

func TestBuildRouteReworkDoesNotLockCompletedModules(t *testing.T) {
	m1 := testModule("M1", 0)
	m2 := testModule("M2", 1)
	l1 := testLesson(m1.ID, 1)
	l2 := testLesson(m2.ID, 1)

	state := LearningState{
		ModuleOrder: []models.Module{m1, m2},
		Lessons:     map[uuid.UUID][]models.Lesson{m1.ID: {l1}, m2.ID: {l2}},
		Quizzes:     map[uuid.UUID]*models.QuizSummary{},
		Progress: map[uuid.UUID]ProgressState{
			m1.ID: {Progress: &models.ModuleProgress{ID: uuid.New(), CycleNumber: 2}, CompletedEver: true},
			m2.ID: {Progress: completedProgress(1), CompletedEver: true},
		},
		CompletedLessons:    map[uuid.UUID]bool{l2.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
	}

	view := BuildRoute(state)

	if view.Modules[0].Status != StatusInProgress {
		t.Fatalf("rework module = %s, want IN_PROGRESS", view.Modules[0].Status)
	}
	if view.Modules[1].Status != StatusCompleted {
		t.Fatalf("completed module = %s, want COMPLETED", view.Modules[1].Status)
	}
	if view.NextStep == nil || *view.NextStep.ID != l1.ID {
		t.Fatal("next step must be the rework lesson")
	}
}

func TestBuildRouteCredentialsOverrideLaterModule(t *testing.T) {
	pre := testModule("PRE_ONBOARDING", 0)
	pre.IsPreOnboarding = true
	next := testModule("COMPANY", 1)
	preLesson := testLesson(pre.ID, 1)
	nextLesson := testLesson(next.ID, 1)

	state := LearningState{
		ModuleOrder:         []models.Module{pre, next},
		Lessons:             map[uuid.UUID][]models.Lesson{pre.ID: {preLesson}, next.ID: {nextLesson}},
		Quizzes:             map[uuid.UUID]*models.QuizSummary{},
		Progress:            map[uuid.UUID]ProgressState{pre.ID: {Progress: completedProgress(1), CompletedEver: true}},
		CompletedLessons:    map[uuid.UUID]bool{preLesson.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
		NeedsCredentials:    true,
	}

	view := BuildRoute(state)

	if view.NextStep == nil || view.NextStep.Type != StepCredentials {
		t.Fatalf("next step = %+v, want CREDENTIALS", view.NextStep)
	}
}

func TestBuildRouteNoNextStepWhenCompleted(t *testing.T) {
	pre := testModule("PRE_ONBOARDING", 0)
	pre.IsPreOnboarding = true
	next := testModule("COMPANY", 1)
	preLesson := testLesson(pre.ID, 1)
	nextLesson := testLesson(next.ID, 1)

	state := LearningState{
		Enrollment:          models.Enrollment{Status: models.EnrollmentCompleted},
		ModuleOrder:         []models.Module{pre, next},
		Lessons:             map[uuid.UUID][]models.Lesson{pre.ID: {preLesson}, next.ID: {nextLesson}},
		Quizzes:             map[uuid.UUID]*models.QuizSummary{},
		Progress:            map[uuid.UUID]ProgressState{pre.ID: {Progress: completedProgress(1), CompletedEver: true}},
		CompletedLessons:    map[uuid.UUID]bool{preLesson.ID: true},
		AcknowledgedVersion: map[uuid.UUID]int{},
		QuizPassed:          map[uuid.UUID]bool{},
		NeedsCredentials:    false,
	}

	view := BuildRoute(state)

	if view.NextStep != nil {
		t.Fatalf("next step = %+v, want nil for completed enrollment", view.NextStep)
	}
}
