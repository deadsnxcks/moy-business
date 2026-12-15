package content

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"moy-business/internal/ai"
	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
	"moy-business/pkg/logger/sl"
)

type Repository interface {
	ListModules(ctx context.Context) ([]models.Module, error)
	FindModuleByID(ctx context.Context, id uuid.UUID) (models.Module, error)
	FindFirstRouteID(ctx context.Context) (uuid.UUID, error)
	CreateModule(ctx context.Context, in models.NewModule) (models.Module, error)
	UpdateModule(ctx context.Context, id uuid.UUID, in models.NewModule) (models.Module, error)
	DeleteModule(ctx context.Context, id uuid.UUID) error
	ReorderModules(ctx context.Context, moduleIDs []uuid.UUID) error
	ListLessonsByModule(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error)
	FindLessonByID(ctx context.Context, id uuid.UUID) (models.Lesson, error)
	CreateLesson(ctx context.Context, in models.NewLesson) (models.Lesson, error)
	UpdateLesson(ctx context.Context, id uuid.UUID, in models.NewLesson) (models.Lesson, error)
	SoftDeleteLesson(ctx context.Context, id uuid.UUID) error
	ListActiveLessonIDs(ctx context.Context, moduleID uuid.UUID) ([]uuid.UUID, error)
	ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error
	FindQuizByModuleID(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error)
	SaveQuiz(ctx context.Context, in models.NewQuiz) (*models.Quiz, error)
	SetLessonIndexStatus(
		ctx context.Context,
		lessonID uuid.UUID,
		version int,
		status models.IndexStatus,
		indexError *string,
	) error
}

type FileRepository interface {
	FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error)
}

type Indexer interface {
	Index(ctx context.Context, lesson models.Lesson) error
	Delete(ctx context.Context, lessonID uuid.UUID) error
}

type Service struct {
	repo    Repository
	files   FileRepository
	indexer Indexer
	log     *slog.Logger
}

type ModuleInput struct {
	RouteID      *uuid.UUID
	Code         string
	Title        string
	Description  string
	RequiresQuiz bool
}

type LessonInput struct {
	Title                   string
	Type                    models.LessonType
	Content                 *string
	FileID                  *uuid.UUID
	ImageIDs                []uuid.UUID
	RequiresAcknowledgement bool
}

type ModuleDetails struct {
	Module  models.Module
	Lessons []models.Lesson
	Quiz    *models.QuizSummary
}

func New(repo Repository, files FileRepository, indexer Indexer, log *slog.Logger) *Service {
	return &Service{repo: repo, files: files, indexer: indexer, log: log}
}

func (s *Service) ListModules(ctx context.Context) ([]models.Module, error) {
	return s.repo.ListModules(ctx)
}

func (s *Service) CreateModule(ctx context.Context, in ModuleInput) (models.Module, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	title := strings.TrimSpace(in.Title)

	if code == "" || title == "" || !validModuleCode(code) {
		return models.Module{}, domain.ErrInvalidModule
	}

	module, err := s.repo.CreateModule(ctx, models.NewModule{
		RouteID:      in.RouteID,
		Code:         code,
		Title:        title,
		Description:  strings.TrimSpace(in.Description),
		RequiresQuiz: in.RequiresQuiz,
	})
	if err != nil {
		return models.Module{}, err
	}

	s.log.InfoContext(ctx, "module created",
		slog.String("module_id", module.ID.String()),
		slog.String("code", module.Code),
	)

	return module, nil
}

func (s *Service) UpdateModule(ctx context.Context, id uuid.UUID, in ModuleInput) (models.Module, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	title := strings.TrimSpace(in.Title)

	if code == "" || title == "" || !validModuleCode(code) {
		return models.Module{}, domain.ErrInvalidModule
	}

	module, err := s.repo.UpdateModule(ctx, id, models.NewModule{
		Code:         code,
		Title:        title,
		Description:  strings.TrimSpace(in.Description),
		RequiresQuiz: in.RequiresQuiz,
	})
	if err != nil {
		return models.Module{}, err
	}

	s.log.InfoContext(ctx, "module updated",
		slog.String("module_id", module.ID.String()),
		slog.String("code", module.Code),
	)

	return module, nil
}

func (s *Service) DeleteModule(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteModule(ctx, id); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "module deleted", slog.String("module_id", id.String()))

	return nil
}

func (s *Service) ReorderModules(ctx context.Context, moduleIDs []uuid.UUID) error {
	if len(moduleIDs) == 0 {
		return domain.ErrInvalidModule
	}

	if err := s.repo.ReorderModules(ctx, moduleIDs); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "modules reordered", slog.Int("count", len(moduleIDs)))

	return nil
}

func validModuleCode(code string) bool {
	for _, r := range code {
		if r >= 'A' && r <= 'Z' {
			continue
		}

		if r >= '0' && r <= '9' {
			continue
		}

		if r == '_' {
			continue
		}

		return false
	}

	return true
}

func (s *Service) GetModule(ctx context.Context, id uuid.UUID) (ModuleDetails, error) {
	module, err := s.repo.FindModuleByID(ctx, id)
	if err != nil {
		return ModuleDetails{}, err
	}

	lessons, err := s.repo.ListLessonsByModule(ctx, id)
	if err != nil {
		return ModuleDetails{}, err
	}

	details := ModuleDetails{Module: module, Lessons: lessons}

	quiz, err := s.repo.FindQuizByModuleID(ctx, id)
	if err != nil {
		return ModuleDetails{}, err
	}

	if quiz != nil {
		details.Quiz = &models.QuizSummary{
			ID:            quiz.ID,
			Title:         quiz.Title,
			PassingScore:  quiz.PassingScore,
			QuestionCount: len(quiz.Questions),
			Version:       quiz.Version,
		}
	}

	return details, nil
}

func (s *Service) ListLessons(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return nil, err
	}

	return s.repo.ListLessonsByModule(ctx, moduleID)
}

func (s *Service) CreateLesson(ctx context.Context, moduleID uuid.UUID, in LessonInput) (models.Lesson, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return models.Lesson{}, err
	}

	if err := s.validateLesson(ctx, in); err != nil {
		return models.Lesson{}, err
	}

	lesson, err := s.repo.CreateLesson(ctx, toNewLesson(moduleID, in))
	if err != nil {
		return models.Lesson{}, err
	}

	lesson = s.indexLesson(ctx, lesson)

	s.log.InfoContext(ctx, "lesson created",
		slog.String("lesson_id", lesson.ID.String()),
		slog.String("module_id", moduleID.String()),
		slog.String("type", string(lesson.Type)),
		slog.String("index_status", string(lesson.IndexStatus)),
	)

	return lesson, nil
}

func (s *Service) UpdateLesson(ctx context.Context, id uuid.UUID, in LessonInput) (models.Lesson, error) {
	existing, err := s.repo.FindLessonByID(ctx, id)
	if err != nil {
		return models.Lesson{}, err
	}

	if err := s.validateLesson(ctx, in); err != nil {
		return models.Lesson{}, err
	}

	lesson, err := s.repo.UpdateLesson(ctx, id, toNewLesson(existing.ModuleID, in))
	if err != nil {
		return models.Lesson{}, err
	}

	lesson = s.indexLesson(ctx, lesson)

	s.log.InfoContext(ctx, "lesson updated",
		slog.String("lesson_id", lesson.ID.String()),
		slog.String("module_id", lesson.ModuleID.String()),
		slog.Int("version", lesson.Version),
		slog.String("index_status", string(lesson.IndexStatus)),
	)

	return lesson, nil
}

func (s *Service) DeleteLesson(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.FindLessonByID(ctx, id); err != nil {
		return err
	}

	if err := s.repo.SoftDeleteLesson(ctx, id); err != nil {
		return err
	}

	if s.indexer != nil {
		if err := s.indexer.Delete(ctx, id); err != nil {
			s.log.WarnContext(ctx, "failed to remove lesson from index", sl.Err(err))
		}
	}

	s.log.InfoContext(ctx, "lesson deleted", slog.String("lesson_id", id.String()))

	return nil
}

func (s *Service) Reindex(ctx context.Context, id uuid.UUID) (models.Lesson, error) {
	lesson, err := s.repo.FindLessonByID(ctx, id)
	if err != nil {
		return models.Lesson{}, err
	}

	return s.indexLesson(ctx, lesson), nil
}

func (s *Service) indexLesson(ctx context.Context, lesson models.Lesson) models.Lesson {
	if s.indexer == nil {
		return lesson
	}

	if err := s.indexer.Index(ctx, lesson); err != nil {
		message := indexErrorMessage(err)
		status := models.IndexError

		if updateErr := s.repo.SetLessonIndexStatus(ctx, lesson.ID, lesson.Version, status, &message); updateErr != nil {
			s.log.WarnContext(ctx, "failed to store index error", sl.Err(updateErr))
		}

		s.log.WarnContext(ctx, "failed to index lesson",
			slog.String("lesson_id", lesson.ID.String()),
			sl.Err(err),
		)

		lesson.IndexStatus = status
		lesson.IndexError = &message

		return lesson
	}

	if err := s.repo.SetLessonIndexStatus(ctx, lesson.ID, lesson.Version, models.IndexReady, nil); err != nil {
		s.log.WarnContext(ctx, "failed to store index status", sl.Err(err))
	}

	lesson.IndexStatus = models.IndexReady
	lesson.IndexError = nil

	s.log.InfoContext(ctx, "lesson indexed",
		slog.String("lesson_id", lesson.ID.String()),
		slog.Int("version", lesson.Version),
	)

	return lesson
}

func indexErrorMessage(err error) string {
	if errors.Is(err, ai.ErrUnavailable) {
		return "AI service unavailable"
	}

	return "AI indexing failed"
}

func (s *Service) ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return err
	}

	active, err := s.repo.ListActiveLessonIDs(ctx, moduleID)
	if err != nil {
		return err
	}

	if len(active) != len(lessonIDs) {
		return domain.ErrInvalidLesson
	}

	activeSet := make(map[uuid.UUID]struct{}, len(active))
	for _, id := range active {
		activeSet[id] = struct{}{}
	}

	seen := make(map[uuid.UUID]struct{}, len(lessonIDs))
	for _, id := range lessonIDs {
		if _, ok := activeSet[id]; !ok {
			return domain.ErrInvalidLesson
		}

		if _, ok := seen[id]; ok {
			return domain.ErrInvalidLesson
		}

		seen[id] = struct{}{}
	}

	if err := s.repo.ReorderLessons(ctx, moduleID, lessonIDs); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "lessons reordered",
		slog.String("module_id", moduleID.String()),
		slog.Int("count", len(lessonIDs)),
	)

	return nil
}

func (s *Service) GetQuiz(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return nil, err
	}

	return s.repo.FindQuizByModuleID(ctx, moduleID)
}

func (s *Service) SaveQuiz(ctx context.Context, moduleID uuid.UUID, in models.NewQuiz) (*models.Quiz, error) {
	module, err := s.repo.FindModuleByID(ctx, moduleID)
	if err != nil {
		return nil, err
	}

	if !module.RequiresQuiz {
		return nil, domain.ErrInvalidQuiz
	}

	if err := s.validateQuiz(ctx, moduleID, in); err != nil {
		return nil, err
	}

	in.ModuleID = moduleID

	quiz, err := s.repo.SaveQuiz(ctx, in)
	if err != nil {
		return nil, err
	}

	s.log.InfoContext(ctx, "quiz saved",
		slog.String("quiz_id", quiz.ID.String()),
		slog.String("module_id", moduleID.String()),
		slog.Int("version", quiz.Version),
		slog.Int("questions", len(quiz.Questions)),
	)

	return quiz, nil
}

func (s *Service) validateLesson(ctx context.Context, in LessonInput) error {
	if strings.TrimSpace(in.Title) == "" {
		return domain.ErrInvalidLesson
	}

	switch in.Type {
	case models.LessonArticle:
		if in.FileID != nil || in.Content == nil || strings.TrimSpace(*in.Content) == "" {
			return domain.ErrInvalidLesson
		}
	case models.LessonPDF:
		if in.FileID == nil || in.Content != nil {
			return domain.ErrInvalidLesson
		}

		file, err := s.files.FindFileByID(ctx, *in.FileID)
		if err != nil || file.MimeType != "application/pdf" {
			return domain.ErrInvalidLesson
		}
	default:
		return domain.ErrInvalidLesson
	}

	return nil
}

func (s *Service) validateQuiz(ctx context.Context, moduleID uuid.UUID, in models.NewQuiz) error {
	if strings.TrimSpace(in.Title) == "" {
		return domain.ErrInvalidQuiz
	}

	if in.PassingScore < 1 || in.PassingScore > 100 {
		return domain.ErrInvalidQuiz
	}

	if len(in.Questions) == 0 {
		return domain.ErrInvalidQuiz
	}

	for _, question := range in.Questions {
		if strings.TrimSpace(question.Text) == "" {
			return domain.ErrInvalidQuiz
		}

		if len(question.Options) < 2 {
			return domain.ErrInvalidQuiz
		}

		correct := 0
		for _, option := range question.Options {
			if strings.TrimSpace(option.Text) == "" {
				return domain.ErrInvalidQuiz
			}

			if option.IsCorrect {
				correct++
			}
		}

		if correct != 1 {
			return domain.ErrInvalidQuiz
		}

		if question.LessonID != nil {
			lesson, err := s.repo.FindLessonByID(ctx, *question.LessonID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return domain.ErrInvalidQuiz
				}

				return err
			}

			if lesson.ModuleID != moduleID {
				return domain.ErrInvalidQuiz
			}
		}
	}

	return nil
}

func toNewLesson(moduleID uuid.UUID, in LessonInput) models.NewLesson {
	return models.NewLesson{
		ModuleID:                moduleID,
		Title:                   strings.TrimSpace(in.Title),
		Type:                    in.Type,
		Content:                 in.Content,
		FileID:                  in.FileID,
		ImageIDs:                in.ImageIDs,
		RequiresAcknowledgement: in.RequiresAcknowledgement,
	}
}
