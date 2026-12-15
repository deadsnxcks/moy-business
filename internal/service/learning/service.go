package learning

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math/big"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/logger/sl"
)

type Repository interface {
	FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error)
	FindRouteByID(ctx context.Context, id uuid.UUID) (models.Route, error)
	ListModulesByRoute(ctx context.Context, routeID uuid.UUID) ([]models.Module, error)
	ListLessonsByModule(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error)
	FindLessonByID(ctx context.Context, id uuid.UUID) (models.Lesson, error)
	FindQuizByModuleID(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error)
	ListModuleProgressByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.ModuleProgress, error)
	ListLessonProgressByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.LessonProgress, error)
	ListAcknowledgementsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.Acknowledgement, error)
	ListAttemptsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.AttemptResult, error)
	EnsureModuleProgress(ctx context.Context, enrollmentID, moduleID uuid.UUID) (models.ModuleProgress, error)
	CompleteLessonStep(ctx context.Context, moduleProgressID, lessonID uuid.UUID) error
	AcknowledgeDocument(ctx context.Context, userID, moduleProgressID, lessonID uuid.UUID, version int) error
	CountCompletedLessons(ctx context.Context, moduleProgressID uuid.UUID) (int, error)
	IsQuizPassed(ctx context.Context, moduleProgressID, quizID uuid.UUID) (bool, error)
	CompleteModuleProgress(ctx context.Context, moduleProgressID uuid.UUID, steps int) error
	AreAllModulesCompleted(ctx context.Context, routeID, enrollmentID uuid.UUID) (bool, error)
	UpdateEnrollmentStatus(ctx context.Context, enrollmentID uuid.UUID, status models.EnrollmentStatus) error
	EmailExists(ctx context.Context, email string) (bool, error)
	IssueCredentials(ctx context.Context, userID uuid.UUID, email, passwordHash string) error
	FindUserByID(ctx context.Context, id uuid.UUID) (models.User, error)
	FindLatestReworkDecision(ctx context.Context, enrollmentID uuid.UUID) (*models.Decision, error)
	ListDecisionsByEnrollment(ctx context.Context, enrollmentID uuid.UUID) ([]models.Decision, error)
}

type Service struct {
	repo        Repository
	emailDomain string
	log         *slog.Logger
}

type LessonItem struct {
	Lesson models.Lesson
	Status domain.Status
}

type QuizItem struct {
	Quiz      models.QuizSummary
	Status    domain.Status
	BestScore *float64
}

type ModuleData struct {
	Module      models.Module
	Status      domain.Status
	CycleNumber int
	Lessons     []LessonItem
	Quiz        *QuizItem
}

type RouteData struct {
	EnrollmentID uuid.UUID
	Title        string
	Status       models.EnrollmentStatus
	Progress     models.Progress
	Modules      []ModuleData
	NextStep     *domain.NextStep
	Rework       *models.ReworkInfo
}

type LessonData struct {
	Lesson       models.Lesson
	Status       domain.Status
	Acknowledged bool
	CanComplete  bool
}

type StepResult struct {
	LessonID         uuid.UUID
	Status           domain.Status
	Progress         models.Progress
	EnrollmentStatus models.EnrollmentStatus
	NextStep         *domain.NextStep
}

type Requirements struct {
	LessonsCompleted      bool
	DocumentsAcknowledged bool
	IntroQuizPassed       bool
}

type AccessData struct {
	Eligible          bool
	CredentialsIssued bool
	Requirements      Requirements
	Resources         []Resource
}

type Resource struct {
	Code   string
	Title  string
	Status string
}

type Credentials struct {
	Email    string
	Password string
}

func New(repo Repository, emailDomain string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{
		repo:        repo,
		emailDomain: strings.TrimPrefix(emailDomain, "@"),
		log:         log,
	}
}

func (s *Service) Route(ctx context.Context, authCtx models.AuthContext) (RouteData, error) {
	return s.routeForUser(ctx, authCtx.User, authCtx.Scope)
}

func (s *Service) RouteForUser(ctx context.Context, userID uuid.UUID, scope models.Scope) (RouteData, error) {
	user, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		return RouteData{}, err
	}

	return s.routeForUser(ctx, user, scope)
}

func (s *Service) routeForUser(
	ctx context.Context,
	user models.User,
	scope models.Scope,
) (RouteData, error) {
	state, progress, err := s.loadState(ctx, user, scope)
	if err != nil {
		return RouteData{}, err
	}

	view := domain.BuildRoute(*state)

	modules := make([]ModuleData, 0, len(view.Modules))
	for _, module := range view.Modules {
		if scope == models.ScopePreOnboarding && !module.Module.IsPreOnboarding {
			continue
		}

		modules = append(modules, ModuleData{
			Module:      module.Module,
			Status:      module.Status,
			CycleNumber: module.CycleNumber,
			Lessons:     toLessonItems(module.Lessons),
			Quiz:        toQuizItem(module.Quiz),
		})
	}

	nextStep := view.NextStep
	if scope == models.ScopePreOnboarding && nextStep != nil && nextStep.ModuleID != nil {
		visible := false
		for _, module := range modules {
			if module.Module.ID == *nextStep.ModuleID {
				visible = true

				break
			}
		}

		if !visible {
			nextStep = nil
		}
	}

	return RouteData{
		EnrollmentID: state.Enrollment.ID,
		Title:        state.RouteTitle,
		Status:       state.Enrollment.Status,
		Progress:     progress,
		Modules:      modules,
		NextStep:     nextStep,
		Rework:       s.reworkInfo(ctx, state),
	}, nil
}

func (s *Service) Decisions(ctx context.Context, authCtx models.AuthContext) ([]models.Decision, error) {
	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, authCtx.User.ID)
	if err != nil {
		return nil, err
	}

	return s.repo.ListDecisionsByEnrollment(ctx, enrollment.ID)
}

func (s *Service) reworkInfo(ctx context.Context, state *domain.LearningState) *models.ReworkInfo {
	if state.Enrollment.Status != models.EnrollmentRework {
		return nil
	}

	decision, err := s.repo.FindLatestReworkDecision(ctx, state.Enrollment.ID)
	if err != nil || decision.ModuleID == nil {
		return nil
	}

	cycleNumber := 0
	if progress, ok := state.Progress[*decision.ModuleID]; ok && progress.Progress != nil {
		cycleNumber = progress.Progress.CycleNumber
	}

	reason := ""
	if decision.Reason != nil {
		reason = *decision.Reason
	}

	return &models.ReworkInfo{
		ModuleID:    *decision.ModuleID,
		Reason:      reason,
		CycleNumber: cycleNumber,
		DecisionID:  decision.ID,
	}
}

func (s *Service) Progress(ctx context.Context, authCtx models.AuthContext) (RouteData, error) {
	return s.Route(ctx, authCtx)
}

func (s *Service) Lesson(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID) (LessonData, error) {
	state, _, err := s.loadState(ctx, authCtx.User, authCtx.Scope)
	if err != nil {
		return LessonData{}, err
	}

	lesson, module, err := findLesson(state, lessonID)
	if err != nil {
		return LessonData{}, err
	}

	if authCtx.Scope == models.ScopePreOnboarding && !module.IsPreOnboarding {
		return LessonData{}, domain.ErrNotFound
	}

	view := domain.BuildRoute(*state)
	status, ok := view.LessonStatus(lessonID)
	if !ok {
		return LessonData{}, domain.ErrNotFound
	}

	acknowledged := state.AcknowledgedVersion[lessonID] == lesson.Version

	return LessonData{
		Lesson:       lesson,
		Status:       status,
		Acknowledged: acknowledged,
		CanComplete:  status == domain.StatusAvailable && !lesson.RequiresAcknowledgement,
	}, nil
}

func (s *Service) Complete(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID) (StepResult, error) {
	state, _, err := s.loadState(ctx, authCtx.User, authCtx.Scope)
	if err != nil {
		return StepResult{}, err
	}

	lesson, module, err := findLesson(state, lessonID)
	if err != nil {
		return StepResult{}, err
	}

	if authCtx.Scope == models.ScopePreOnboarding && !module.IsPreOnboarding {
		return StepResult{}, domain.ErrNotFound
	}

	view := domain.BuildRoute(*state)
	status, ok := view.LessonStatus(lessonID)
	if !ok {
		return StepResult{}, domain.ErrNotFound
	}

	if status != domain.StatusAvailable {
		return StepResult{}, domain.ErrModuleLocked
	}

	if lesson.RequiresAcknowledgement {
		return StepResult{}, domain.ErrLessonRequiresAcknowledgement
	}

	moduleProgress, err := s.repo.EnsureModuleProgress(ctx, state.Enrollment.ID, module.ID)
	if err != nil {
		return StepResult{}, err
	}

	if err := s.repo.CompleteLessonStep(ctx, moduleProgress.ID, lesson.ID); err != nil {
		return StepResult{}, err
	}

	if err := s.finalize(ctx, state, module, moduleProgress); err != nil {
		return StepResult{}, err
	}

	s.log.InfoContext(ctx, "lesson completed",
		slog.String("user_id", authCtx.User.ID.String()),
		slog.String("lesson_id", lesson.ID.String()),
		slog.String("module_id", module.ID.String()),
	)

	return s.stepResult(ctx, authCtx, lessonID)
}

func (s *Service) Acknowledge(
	ctx context.Context,
	authCtx models.AuthContext,
	lessonID uuid.UUID,
	version int,
	accepted bool,
) (StepResult, error) {
	state, _, err := s.loadState(ctx, authCtx.User, authCtx.Scope)
	if err != nil {
		return StepResult{}, err
	}

	lesson, module, err := findLesson(state, lessonID)
	if err != nil {
		return StepResult{}, err
	}

	if !lesson.RequiresAcknowledgement {
		return StepResult{}, domain.ErrInvalidLesson
	}

	if !accepted {
		return StepResult{}, domain.ErrDocumentNotAccepted
	}

	if version != lesson.Version {
		return StepResult{}, domain.ErrDocumentVersionChanged
	}

	if authCtx.Scope == models.ScopePreOnboarding && !module.IsPreOnboarding {
		return StepResult{}, domain.ErrNotFound
	}

	view := domain.BuildRoute(*state)
	status, ok := view.LessonStatus(lessonID)
	if !ok {
		return StepResult{}, domain.ErrNotFound
	}

	if status != domain.StatusAvailable {
		return StepResult{}, domain.ErrModuleLocked
	}

	moduleProgress, err := s.repo.EnsureModuleProgress(ctx, state.Enrollment.ID, module.ID)
	if err != nil {
		return StepResult{}, err
	}

	if err := s.repo.AcknowledgeDocument(ctx, authCtx.User.ID, moduleProgress.ID, lesson.ID, version); err != nil {
		return StepResult{}, err
	}

	if err := s.repo.CompleteLessonStep(ctx, moduleProgress.ID, lesson.ID); err != nil {
		return StepResult{}, err
	}

	if err := s.finalize(ctx, state, module, moduleProgress); err != nil {
		return StepResult{}, err
	}

	s.log.InfoContext(ctx, "document acknowledged",
		slog.String("user_id", authCtx.User.ID.String()),
		slog.String("lesson_id", lesson.ID.String()),
		slog.Int("document_version", version),
	)

	return s.stepResult(ctx, authCtx, lessonID)
}

func (s *Service) Access(ctx context.Context, authCtx models.AuthContext) (AccessData, error) {
	state, _, err := s.loadState(ctx, authCtx.User, authCtx.Scope)
	if err != nil {
		return AccessData{}, err
	}

	requirements := s.requirements(state)

	issued := authCtx.User.Email != nil

	eligible := state.Enrollment.Status == models.EnrollmentPreOnboarding &&
		!issued &&
		requirements.LessonsCompleted &&
		requirements.DocumentsAcknowledged &&
		requirements.IntroQuizPassed

	resources := []Resource{
		{Code: "EMAIL", Title: "Корпоративная почта", Status: "LOCKED"},
		{Code: "CRM", Title: "Битрикс24", Status: "LOCKED"},
		{Code: "FILE_SERVER", Title: "Файловый сервер", Status: "LOCKED"},
	}

	if issued {
		for i := range resources {
			resources[i].Status = "GRANTED_DEMO"
		}
	}

	return AccessData{
		Eligible:          eligible,
		CredentialsIssued: issued,
		Requirements:      requirements,
		Resources:         resources,
	}, nil
}

func (s *Service) Credentials(ctx context.Context, authCtx models.AuthContext) (Credentials, error) {
	state, _, err := s.loadState(ctx, authCtx.User, authCtx.Scope)
	if err != nil {
		return Credentials{}, err
	}

	if authCtx.User.Email != nil {
		return Credentials{}, domain.ErrAccountAlreadyIssued
	}

	if state.Enrollment.Status != models.EnrollmentPreOnboarding {
		return Credentials{}, domain.ErrAccessGateFailed
	}

	requirements := s.requirements(state)
	if !requirements.LessonsCompleted || !requirements.DocumentsAcknowledged || !requirements.IntroQuizPassed {
		return Credentials{}, domain.ErrAccessGateFailed
	}

	email, err := s.corporateEmail(ctx, authCtx.User)
	if err != nil {
		return Credentials{}, err
	}

	password, err := generatePassword()
	if err != nil {
		return Credentials{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Credentials{}, err
	}

	if err := s.repo.IssueCredentials(ctx, authCtx.User.ID, email, string(hash)); err != nil {
		return Credentials{}, err
	}

	s.log.InfoContext(ctx, "credentials issued",
		slog.String("user_id", authCtx.User.ID.String()),
		sl.Masked("email", email),
	)

	return Credentials{Email: email, Password: password}, nil
}

func (s *Service) Contacts(_ context.Context) []models.Contact {
	return []models.Contact{
		{
			ID: "c1", Name: "Администратор офиса", JobTitle: "Канцелярия и быт",
			Responsibility: "Пропуска, канцелярия, бытовые вопросы",
			Email:          "office@stell-demo.example", Phone: "+7 (000) 000-00-01",
		},
		{
			ID: "c2", Name: "HR-специалист", JobTitle: "Отдел персонала",
			Responsibility: "Оформление, документы, лист мотивации",
			Email:          "hr@stell-demo.example", Phone: "+7 (000) 000-00-02",
		},
		{
			ID: "c3", Name: "Руководитель отдела закупок", JobTitle: "Наставник",
			Responsibility: "Профессиональные вопросы и бизнес-процессы",
			Email:          "procurement@stell-demo.example", Phone: "+7 (000) 000-00-03",
		},
		{
			ID: "c4", Name: "Служба информационной безопасности", JobTitle: "ИБ",
			Responsibility: "Доступы, рабочая почта, файловый сервер",
			Email:          "security@stell-demo.example", Phone: "+7 (000) 000-00-04",
		},
	}
}

func (s *Service) stepResult(ctx context.Context, authCtx models.AuthContext, lessonID uuid.UUID) (StepResult, error) {
	route, err := s.Route(ctx, authCtx)
	if err != nil {
		return StepResult{}, err
	}

	return StepResult{
		LessonID:         lessonID,
		Status:           domain.StatusCompleted,
		Progress:         route.Progress,
		EnrollmentStatus: route.Status,
		NextStep:         route.NextStep,
	}, nil
}

func (s *Service) finalize(
	ctx context.Context,
	state *domain.LearningState,
	module models.Module,
	moduleProgress models.ModuleProgress,
) error {
	completed, err := s.repo.CountCompletedLessons(ctx, moduleProgress.ID)
	if err != nil {
		return err
	}

	quizPassed := true
	if quiz := state.Quizzes[module.ID]; quiz != nil {
		quizPassed, err = s.repo.IsQuizPassed(ctx, moduleProgress.ID, quiz.ID)
		if err != nil {
			return err
		}
	}

	if completed >= len(state.Lessons[module.ID]) && quizPassed {
		steps := completed
		if state.Quizzes[module.ID] != nil {
			steps++
		}

		if err := s.repo.CompleteModuleProgress(ctx, moduleProgress.ID, steps); err != nil {
			return err
		}

		s.log.InfoContext(ctx, "module completed",
			slog.String("module_id", module.ID.String()),
			slog.String("module_progress_id", moduleProgress.ID.String()),
			slog.Int("steps", steps),
		)
	}

	allDone, err := s.repo.AreAllModulesCompleted(ctx, state.Enrollment.RouteID, state.Enrollment.ID)
	if err != nil {
		return err
	}

	if allDone && (state.Enrollment.Status == models.EnrollmentInProgress ||
		state.Enrollment.Status == models.EnrollmentRework) {
		if err := s.repo.UpdateEnrollmentStatus(ctx, state.Enrollment.ID, models.EnrollmentPendingReview); err != nil {
			return err
		}

		s.log.InfoContext(ctx, "enrollment ready for review",
			slog.String("enrollment_id", state.Enrollment.ID.String()),
		)
	}

	return nil
}

func (s *Service) requirements(state *domain.LearningState) Requirements {
	var preModule *models.Module
	for i := range state.ModuleOrder {
		if state.ModuleOrder[i].IsPreOnboarding {
			preModule = &state.ModuleOrder[i]

			break
		}
	}

	if preModule == nil {
		return Requirements{}
	}

	lessons := state.Lessons[preModule.ID]
	current := state.Progress[preModule.ID]

	result := Requirements{IntroQuizPassed: true}

	if state.Quizzes[preModule.ID] != nil {
		result.IntroQuizPassed = current.Progress != nil && state.QuizPassed[state.Quizzes[preModule.ID].ID]
	}

	if len(lessons) == 0 {
		return Requirements{}
	}

	lessonsCompleted := true
	documentsAcknowledged := true

	for _, lesson := range lessons {
		if current.Progress == nil || !state.CompletedLessons[lesson.ID] {
			lessonsCompleted = false
		}

		if lesson.RequiresAcknowledgement {
			if state.AcknowledgedVersion[lesson.ID] != lesson.Version {
				documentsAcknowledged = false
			}
		}
	}

	result.LessonsCompleted = lessonsCompleted
	result.DocumentsAcknowledged = documentsAcknowledged

	return result
}

func (s *Service) corporateEmail(ctx context.Context, user models.User) (string, error) {
	base := strings.ToLower(transliterate(user.LastName))
	if base == "" {
		base = "employee"
	}

	candidate := base + "@" + s.emailDomain

	for i := 0; i < 50; i++ {
		exists, err := s.repo.EmailExists(ctx, candidate)
		if err != nil {
			return "", err
		}

		if !exists {
			return candidate, nil
		}

		candidate = fmt.Sprintf("%s%d@%s", base, i+2, s.emailDomain)
	}

	return "", domain.ErrEmailTaken
}

func generatePassword() (string, error) {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	result := make([]byte, 12)
	for i := range result {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}

		result[i] = alphabet[n.Int64()]
	}

	return string(result), nil
}

func transliterate(value string) string {
	replacements := map[rune]string{
		'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
		'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
		'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
		'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
		'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	}

	var builder strings.Builder
	for _, r := range strings.ToLower(value) {
		if replacement, ok := replacements[r]; ok {
			builder.WriteString(replacement)
			continue
		}

		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
		}
	}

	return builder.String()
}

func (s *Service) loadState(
	ctx context.Context,
	user models.User,
	scope models.Scope,
) (*domain.LearningState, models.Progress, error) {
	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, user.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	route, err := s.repo.FindRouteByID(ctx, enrollment.RouteID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	modules, err := s.repo.ListModulesByRoute(ctx, route.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	state := &domain.LearningState{
		Enrollment:          enrollment,
		RouteTitle:          route.Title,
		ModuleOrder:         modules,
		Lessons:             make(map[uuid.UUID][]models.Lesson, len(modules)),
		Quizzes:             make(map[uuid.UUID]*models.QuizSummary, len(modules)),
		Progress:            make(map[uuid.UUID]domain.ProgressState, len(modules)),
		CompletedLessons:    make(map[uuid.UUID]bool),
		QuizPassed:          make(map[uuid.UUID]bool),
		QuizBestScore:       make(map[uuid.UUID]*float64),
		AcknowledgedVersion: make(map[uuid.UUID]int),
	}

	totalSteps := 0

	for _, module := range modules {
		lessons, err := s.repo.ListLessonsByModule(ctx, module.ID)
		if err != nil {
			return nil, models.Progress{}, err
		}

		state.Lessons[module.ID] = lessons
		totalSteps += len(lessons)

		quiz, err := s.repo.FindQuizByModuleID(ctx, module.ID)
		if err != nil {
			return nil, models.Progress{}, err
		}

		if quiz != nil {
			state.Quizzes[module.ID] = &models.QuizSummary{
				ID:            quiz.ID,
				Title:         quiz.Title,
				PassingScore:  quiz.PassingScore,
				QuestionCount: len(quiz.Questions),
				Version:       quiz.Version,
			}
			totalSteps++
		}
	}

	progressRows, err := s.repo.ListModuleProgressByEnrollment(ctx, enrollment.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	current := make(map[uuid.UUID]models.ModuleProgress)

	for _, row := range progressRows {
		existing, ok := current[row.ModuleID]
		if !ok || row.CycleNumber > existing.CycleNumber {
			current[row.ModuleID] = row
		}

		progressState := state.Progress[row.ModuleID]
		progressState.CompletedEver = progressState.CompletedEver || row.CompletedAt != nil
		state.Progress[row.ModuleID] = progressState
	}

	for moduleID, row := range current {
		progressState := state.Progress[moduleID]
		progressCopy := row
		progressState.Progress = &progressCopy
		state.Progress[moduleID] = progressState
	}

	currentIDs := make(map[uuid.UUID]bool, len(current))
	for _, row := range current {
		currentIDs[row.ID] = true
	}

	lessonProgress, err := s.repo.ListLessonProgressByEnrollment(ctx, enrollment.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	completedSteps := 0

	for _, row := range lessonProgress {
		if currentIDs[row.ModuleProgressID] {
			state.CompletedLessons[row.LessonID] = true
			completedSteps++
		}
	}

	acknowledgements, err := s.repo.ListAcknowledgementsByEnrollment(ctx, enrollment.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	for _, row := range acknowledgements {
		if !currentIDs[row.ModuleProgressID] {
			continue
		}

		if row.DocumentVersion > state.AcknowledgedVersion[row.LessonID] {
			state.AcknowledgedVersion[row.LessonID] = row.DocumentVersion
		}
	}

	attempts, err := s.repo.ListAttemptsByEnrollment(ctx, enrollment.ID)
	if err != nil {
		return nil, models.Progress{}, err
	}

	passedSteps := 0

	for _, row := range attempts {
		if !currentIDs[row.ModuleProgressID] {
			continue
		}

		if row.IsPassed {
			if !state.QuizPassed[row.QuizID] {
				passedSteps++
			}

			state.QuizPassed[row.QuizID] = true
		}

		if best, ok := state.QuizBestScore[row.QuizID]; !ok || row.Score > *best {
			score := row.Score
			state.QuizBestScore[row.QuizID] = &score
		}
	}

	state.NeedsCredentials = enrollment.Status == models.EnrollmentPreOnboarding && user.Email == nil

	progress := models.Progress{
		CompletedSteps: completedSteps + passedSteps,
		TotalSteps:     totalSteps,
	}

	if enrollment.Status == models.EnrollmentCompleted ||
		enrollment.Status == models.EnrollmentPendingReview {
		progress.CompletedSteps = progress.TotalSteps
	}

	return state, progress, nil
}

func findLesson(state *domain.LearningState, lessonID uuid.UUID) (models.Lesson, models.Module, error) {
	for _, module := range state.ModuleOrder {
		for _, lesson := range state.Lessons[module.ID] {
			if lesson.ID == lessonID {
				return lesson, module, nil
			}
		}
	}

	return models.Lesson{}, models.Module{}, domain.ErrNotFound
}

func toLessonItems(lessons []domain.LessonView) []LessonItem {
	items := make([]LessonItem, 0, len(lessons))
	for _, lesson := range lessons {
		items = append(items, LessonItem{Lesson: lesson.Lesson, Status: lesson.Status})
	}

	return items
}

func toQuizItem(quiz *domain.QuizView) *QuizItem {
	if quiz == nil {
		return nil
	}

	return &QuizItem{
		Quiz:      quiz.Quiz,
		Status:    quiz.Status,
		BestScore: quiz.BestScore,
	}
}
