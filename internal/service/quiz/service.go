package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	learningsvc "moy-business/internal/service/learning"
)

type Repository interface {
	FindActiveEnrollmentByUserID(ctx context.Context, userID uuid.UUID) (models.Enrollment, error)
	FindModuleByID(ctx context.Context, id uuid.UUID) (models.Module, error)
	FindQuizByID(ctx context.Context, id uuid.UUID) (*models.Quiz, error)
	FindQuizByModuleID(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error)
	FindCurrentModuleProgress(ctx context.Context, enrollmentID, moduleID uuid.UUID) (models.ModuleProgress, error)
	CountActiveLessonsByModule(ctx context.Context, moduleID uuid.UUID) (int, error)
	CountCompletedLessons(ctx context.Context, moduleProgressID uuid.UUID) (int, error)
	IsQuizPassed(ctx context.Context, moduleProgressID, quizID uuid.UUID) (bool, error)
	AbandonActiveAttempts(ctx context.Context, moduleProgressID, quizID uuid.UUID) error
	CreateAttempt(ctx context.Context, in models.NewAttempt) (models.QuizAttempt, error)
	FindAttemptForUser(ctx context.Context, attemptID, userID uuid.UUID) (models.QuizAttempt, error)
	UpdateAttemptAnswers(ctx context.Context, attemptID uuid.UUID, answers json.RawMessage) error
	CompleteAttempt(ctx context.Context, attemptID uuid.UUID, correct int, score float64, passed bool) error
	CompleteModuleProgress(ctx context.Context, moduleProgressID uuid.UUID, steps int) error
	AreAllModulesCompleted(ctx context.Context, routeID, enrollmentID uuid.UUID) (bool, error)
	UpdateEnrollmentStatus(ctx context.Context, enrollmentID uuid.UUID, status models.EnrollmentStatus) error
}

type RouteProvider interface {
	Route(ctx context.Context, authCtx models.AuthContext) (learningsvc.RouteData, error)
}

type Service struct {
	repo  Repository
	route RouteProvider
	log   *slog.Logger
}

type Option struct {
	ID   uuid.UUID
	Text string
}

type Question struct {
	ID      uuid.UUID
	Number  int
	Text    string
	Options []Option
}

type StartResult struct {
	AttemptID      uuid.UUID
	QuizID         uuid.UUID
	TotalQuestions int
	PassingScore   int
	Question       Question
}

type Feedback struct {
	QuestionID          uuid.UUID
	IsCorrect           bool
	CorrectOptionID     uuid.UUID
	Explanation         string
	RecommendedLessonID *uuid.UUID
	AnsweredCount       int
	TotalQuestions      int
	NextQuestion        *Question
}

type Result struct {
	AttemptID            uuid.UUID
	QuizID               uuid.UUID
	CorrectAnswers       int
	TotalQuestions       int
	Score                float64
	PassingScore         int
	IsPassed             bool
	RecommendedLessonIDs []uuid.UUID
	CompletedAt          time.Time
	Progress             models.Progress
	EnrollmentStatus     models.EnrollmentStatus
	NextStep             *domain.NextStep
}

func New(repo Repository, route RouteProvider, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}

	return &Service{repo: repo, route: route, log: log}
}

func (s *Service) Start(ctx context.Context, authCtx models.AuthContext, quizID uuid.UUID) (StartResult, error) {
	quiz, err := s.repo.FindQuizByID(ctx, quizID)
	if err != nil {
		return StartResult{}, err
	}

	module, err := s.repo.FindModuleByID(ctx, quiz.ModuleID)
	if err != nil {
		return StartResult{}, err
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, authCtx.User.ID)
	if err != nil {
		return StartResult{}, err
	}

	if module.RouteID != enrollment.RouteID {
		return StartResult{}, domain.ErrNotFound
	}

	if authCtx.Scope == models.ScopePreOnboarding && !module.IsPreOnboarding {
		return StartResult{}, domain.ErrNotFound
	}

	if len(quiz.Questions) == 0 {
		return StartResult{}, domain.ErrInvalidQuiz
	}

	progress, err := s.repo.FindCurrentModuleProgress(ctx, enrollment.ID, module.ID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return StartResult{}, domain.ErrModuleLocked
		}

		return StartResult{}, err
	}

	totalLessons, err := s.repo.CountActiveLessonsByModule(ctx, module.ID)
	if err != nil {
		return StartResult{}, err
	}

	completedLessons, err := s.repo.CountCompletedLessons(ctx, progress.ID)
	if err != nil {
		return StartResult{}, err
	}

	if completedLessons < totalLessons {
		return StartResult{}, domain.ErrModuleLocked
	}

	passed, err := s.repo.IsQuizPassed(ctx, progress.ID, quiz.ID)
	if err != nil {
		return StartResult{}, err
	}

	if passed {
		return StartResult{}, domain.ErrQuizAlreadyPassed
	}

	if err := s.repo.AbandonActiveAttempts(ctx, progress.ID, quiz.ID); err != nil {
		return StartResult{}, err
	}

	snap := buildSnapshot(quiz)
	raw, err := json.Marshal(snap)
	if err != nil {
		return StartResult{}, err
	}

	attempt, err := s.repo.CreateAttempt(ctx, models.NewAttempt{
		ModuleProgressID: progress.ID,
		QuizID:           quiz.ID,
		Snapshot:         raw,
		PassingScore:     quiz.PassingScore,
		TotalQuestions:   len(quiz.Questions),
	})
	if err != nil {
		return StartResult{}, err
	}

	s.log.InfoContext(ctx, "quiz attempt started",
		slog.String("attempt_id", attempt.ID.String()),
		slog.String("quiz_id", quiz.ID.String()),
		slog.String("user_id", authCtx.User.ID.String()),
		slog.Int("total_questions", attempt.TotalQuestions),
	)

	return StartResult{
		AttemptID:      attempt.ID,
		QuizID:         quiz.ID,
		TotalQuestions: attempt.TotalQuestions,
		PassingScore:   attempt.PassingScore,
		Question:       toQuestion(snap.Questions[0], 0),
	}, nil
}

func (s *Service) Answer(
	ctx context.Context,
	authCtx models.AuthContext,
	attemptID, questionID, optionID uuid.UUID,
) (Feedback, error) {
	attempt, err := s.repo.FindAttemptForUser(ctx, attemptID, authCtx.User.ID)
	if err != nil {
		return Feedback{}, err
	}

	switch attempt.Status {
	case models.AttemptInProgress:
	case models.AttemptCompleted:
		return Feedback{}, domain.ErrAnswerAlreadyChecked
	default:
		return Feedback{}, domain.ErrAttemptNotFound
	}

	snap, answers, err := parseAttempt(attempt)
	if err != nil {
		return Feedback{}, err
	}

	index := -1
	for i, question := range snap.Questions {
		if question.ID == questionID {
			index = i

			break
		}
	}

	if index < 0 {
		return Feedback{}, domain.ErrInvalidAnswer
	}

	if _, ok := answers[questionID.String()]; ok {
		return Feedback{}, domain.ErrAnswerAlreadyChecked
	}

	question := snap.Questions[index]

	var selected *domain.SnapshotOption
	var correct *domain.SnapshotOption

	for i := range question.Options {
		option := &question.Options[i]
		if option.ID == optionID {
			selected = option
		}

		if option.IsCorrect {
			correct = option
		}
	}

	if selected == nil || correct == nil {
		return Feedback{}, domain.ErrInvalidAnswer
	}

	answers[questionID.String()] = domain.SnapshotAnswer{
		OptionID:  optionID,
		IsCorrect: selected.IsCorrect,
	}

	rawAnswers, err := json.Marshal(answers)
	if err != nil {
		return Feedback{}, err
	}

	if err := s.repo.UpdateAttemptAnswers(ctx, attempt.ID, rawAnswers); err != nil {
		return Feedback{}, err
	}

	s.log.InfoContext(ctx, "quiz answer checked",
		slog.String("attempt_id", attempt.ID.String()),
		slog.String("question_id", questionID.String()),
		slog.Bool("is_correct", selected.IsCorrect),
		slog.Int("answered_count", len(answers)),
	)

	feedback := Feedback{
		QuestionID:          questionID,
		IsCorrect:           selected.IsCorrect,
		CorrectOptionID:     correct.ID,
		Explanation:         question.Explanation,
		RecommendedLessonID: question.LessonID,
		AnsweredCount:       len(answers),
		TotalQuestions:      attempt.TotalQuestions,
	}

	for i := index + 1; i < len(snap.Questions); i++ {
		if _, ok := answers[snap.Questions[i].ID.String()]; !ok {
			next := toQuestion(snap.Questions[i], i)
			feedback.NextQuestion = &next

			break
		}
	}

	return feedback, nil
}

func (s *Service) Complete(ctx context.Context, authCtx models.AuthContext, attemptID uuid.UUID) (Result, error) {
	attempt, err := s.repo.FindAttemptForUser(ctx, attemptID, authCtx.User.ID)
	if err != nil {
		return Result{}, err
	}

	if attempt.Status == models.AttemptCompleted {
		return s.result(ctx, authCtx, attempt)
	}

	if attempt.Status != models.AttemptInProgress {
		return Result{}, domain.ErrAttemptNotFound
	}

	snap, answers, err := parseAttempt(attempt)
	if err != nil {
		return Result{}, err
	}

	if len(answers) != attempt.TotalQuestions {
		return Result{}, domain.ErrAttemptIncomplete
	}

	correct := 0
	for _, question := range snap.Questions {
		record, ok := answers[question.ID.String()]
		if !ok {
			return Result{}, domain.ErrAttemptIncomplete
		}

		if record.IsCorrect {
			correct++
		}
	}

	passed := correct*100 >= attempt.PassingScore*attempt.TotalQuestions
	score := math.Round(float64(correct)*1000/float64(attempt.TotalQuestions)) / 10

	if err := s.repo.CompleteAttempt(ctx, attempt.ID, correct, score, passed); err != nil {
		return Result{}, err
	}

	s.log.InfoContext(ctx, "quiz attempt completed",
		slog.String("attempt_id", attempt.ID.String()),
		slog.String("quiz_id", attempt.QuizID.String()),
		slog.Float64("score", score),
		slog.Bool("passed", passed),
	)

	attempt.Status = models.AttemptCompleted
	attempt.CorrectAnswers = correct
	attempt.Score = score
	attempt.IsPassed = passed
	now := time.Now()
	attempt.CompletedAt = &now

	if passed {
		if err := s.finalizeAfterPass(ctx, authCtx, attempt); err != nil {
			return Result{}, err
		}
	}

	return s.result(ctx, authCtx, attempt)
}

func (s *Service) Result(ctx context.Context, authCtx models.AuthContext, attemptID uuid.UUID) (Result, error) {
	attempt, err := s.repo.FindAttemptForUser(ctx, attemptID, authCtx.User.ID)
	if err != nil {
		return Result{}, err
	}

	if attempt.Status != models.AttemptCompleted {
		return Result{}, domain.ErrAttemptIncomplete
	}

	return s.result(ctx, authCtx, attempt)
}

func (s *Service) result(
	ctx context.Context,
	authCtx models.AuthContext,
	attempt models.QuizAttempt,
) (Result, error) {
	snap, answers, err := parseAttempt(attempt)
	if err != nil {
		return Result{}, err
	}

	recommended := make([]uuid.UUID, 0)
	seen := make(map[uuid.UUID]struct{})

	for _, question := range snap.Questions {
		record, ok := answers[question.ID.String()]
		if !ok || record.IsCorrect || question.LessonID == nil {
			continue
		}

		if _, ok := seen[*question.LessonID]; ok {
			continue
		}

		seen[*question.LessonID] = struct{}{}
		recommended = append(recommended, *question.LessonID)
	}

	route, err := s.route.Route(ctx, authCtx)
	if err != nil {
		return Result{}, err
	}

	completedAt := time.Now()
	if attempt.CompletedAt != nil {
		completedAt = *attempt.CompletedAt
	}

	return Result{
		AttemptID:            attempt.ID,
		QuizID:               attempt.QuizID,
		CorrectAnswers:       attempt.CorrectAnswers,
		TotalQuestions:       attempt.TotalQuestions,
		Score:                attempt.Score,
		PassingScore:         attempt.PassingScore,
		IsPassed:             attempt.IsPassed,
		RecommendedLessonIDs: recommended,
		CompletedAt:          completedAt,
		Progress:             route.Progress,
		EnrollmentStatus:     route.Status,
		NextStep:             route.NextStep,
	}, nil
}

func (s *Service) finalizeAfterPass(
	ctx context.Context,
	authCtx models.AuthContext,
	attempt models.QuizAttempt,
) error {
	quiz, err := s.repo.FindQuizByID(ctx, attempt.QuizID)
	if err != nil {
		return err
	}

	enrollment, err := s.repo.FindActiveEnrollmentByUserID(ctx, authCtx.User.ID)
	if err != nil {
		return err
	}

	completed, err := s.repo.CountCompletedLessons(ctx, attempt.ModuleProgressID)
	if err != nil {
		return err
	}

	total, err := s.repo.CountActiveLessonsByModule(ctx, quiz.ModuleID)
	if err != nil {
		return err
	}

	if completed >= total {
		if err := s.repo.CompleteModuleProgress(ctx, attempt.ModuleProgressID, completed+1); err != nil {
			return err
		}
	}

	allDone, err := s.repo.AreAllModulesCompleted(ctx, enrollment.RouteID, enrollment.ID)
	if err != nil {
		return err
	}

	if allDone && (enrollment.Status == models.EnrollmentInProgress ||
		enrollment.Status == models.EnrollmentRework) {
		return s.repo.UpdateEnrollmentStatus(ctx, enrollment.ID, models.EnrollmentPendingReview)
	}

	return nil
}

func buildSnapshot(quiz *models.Quiz) domain.QuizSnapshot {
	snap := domain.QuizSnapshot{Questions: make([]domain.SnapshotQuestion, 0, len(quiz.Questions))}

	for _, question := range quiz.Questions {
		item := domain.SnapshotQuestion{
			ID:          question.ID,
			Text:        question.Text,
			Explanation: question.Explanation,
			LessonID:    question.LessonID,
			Options:     make([]domain.SnapshotOption, 0, len(question.Options)),
		}

		for _, option := range question.Options {
			item.Options = append(item.Options, domain.SnapshotOption{
				ID:        option.ID,
				Text:      option.Text,
				IsCorrect: option.IsCorrect,
			})
		}

		snap.Questions = append(snap.Questions, item)
	}

	return snap
}

func parseAttempt(attempt models.QuizAttempt) (domain.QuizSnapshot, domain.SnapshotAnswers, error) {
	snap, err := domain.ParseSnapshot(attempt.Snapshot)
	if err != nil {
		return domain.QuizSnapshot{}, nil, err
	}

	answers, err := domain.ParseAnswers(attempt.Answers)
	if err != nil {
		return domain.QuizSnapshot{}, nil, err
	}

	return snap, answers, nil
}

func toQuestion(question domain.SnapshotQuestion, index int) Question {
	options := make([]Option, 0, len(question.Options))
	for _, option := range question.Options {
		options = append(options, Option{ID: option.ID, Text: option.Text})
	}

	return Question{
		ID:      question.ID,
		Number:  index + 1,
		Text:    question.Text,
		Options: options,
	}
}
