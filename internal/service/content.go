package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"moy-business/internal/domain"
	"moy-business/internal/domain/models"
)

type ContentRepository interface {
	ListModules(ctx context.Context) ([]models.Module, error)
	FindModuleByID(ctx context.Context, id uuid.UUID) (models.Module, error)
	ListLessonsByModule(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error)
	FindLessonByID(ctx context.Context, id uuid.UUID) (models.Lesson, error)
	CreateLesson(ctx context.Context, in models.NewLesson) (models.Lesson, error)
	UpdateLesson(ctx context.Context, id uuid.UUID, in models.NewLesson) (models.Lesson, error)
	SoftDeleteLesson(ctx context.Context, id uuid.UUID) error
	ListActiveLessonIDs(ctx context.Context, moduleID uuid.UUID) ([]uuid.UUID, error)
	ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error
	FindQuizByModuleID(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error)
	SaveQuiz(ctx context.Context, in models.NewQuiz) (*models.Quiz, error)
}

type LessonFileRepository interface {
	FindFileByID(ctx context.Context, id uuid.UUID) (models.File, error)
}

type ContentService struct {
	repo  ContentRepository
	files LessonFileRepository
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

func NewContentService(repo ContentRepository, files LessonFileRepository) *ContentService {
	return &ContentService{repo: repo, files: files}
}

func (s *ContentService) ListModules(ctx context.Context) ([]models.Module, error) {
	return s.repo.ListModules(ctx)
}

func (s *ContentService) GetModule(ctx context.Context, id uuid.UUID) (ModuleDetails, error) {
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

func (s *ContentService) CreateLesson(ctx context.Context, moduleID uuid.UUID, in LessonInput) (models.Lesson, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return models.Lesson{}, err
	}

	if err := s.validateLesson(ctx, in); err != nil {
		return models.Lesson{}, err
	}

	return s.repo.CreateLesson(ctx, toNewLesson(moduleID, in))
}

func (s *ContentService) UpdateLesson(ctx context.Context, id uuid.UUID, in LessonInput) (models.Lesson, error) {
	existing, err := s.repo.FindLessonByID(ctx, id)
	if err != nil {
		return models.Lesson{}, err
	}

	if err := s.validateLesson(ctx, in); err != nil {
		return models.Lesson{}, err
	}

	return s.repo.UpdateLesson(ctx, id, toNewLesson(existing.ModuleID, in))
}

func (s *ContentService) DeleteLesson(ctx context.Context, id uuid.UUID) error {
	if _, err := s.repo.FindLessonByID(ctx, id); err != nil {
		return err
	}

	return s.repo.SoftDeleteLesson(ctx, id)
}

func (s *ContentService) ReorderLessons(ctx context.Context, moduleID uuid.UUID, lessonIDs []uuid.UUID) error {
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

	return s.repo.ReorderLessons(ctx, moduleID, lessonIDs)
}

func (s *ContentService) ListLessons(ctx context.Context, moduleID uuid.UUID) ([]models.Lesson, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return nil, err
	}

	return s.repo.ListLessonsByModule(ctx, moduleID)
}

func (s *ContentService) GetQuiz(ctx context.Context, moduleID uuid.UUID) (*models.Quiz, error) {
	if _, err := s.repo.FindModuleByID(ctx, moduleID); err != nil {
		return nil, err
	}

	return s.repo.FindQuizByModuleID(ctx, moduleID)
}

func (s *ContentService) SaveQuiz(ctx context.Context, moduleID uuid.UUID, in models.NewQuiz) (*models.Quiz, error) {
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

	return s.repo.SaveQuiz(ctx, in)
}

func (s *ContentService) validateLesson(ctx context.Context, in LessonInput) error {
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

func (s *ContentService) validateQuiz(ctx context.Context, moduleID uuid.UUID, in models.NewQuiz) error {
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
