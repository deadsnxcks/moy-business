package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/config"
	"moy-business/internal/domain/models"
	"moy-business/internal/repository/postgres"
	contentsvc "moy-business/internal/service/content"
	filesvc "moy-business/internal/service/file"
	"moy-business/pkg/logger/sl"
)

const service = "moy-business-seed"

var (
	adminID    = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	positionID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	routeID    = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

type moduleSeed struct {
	id              string
	code            string
	title           string
	description     string
	sortOrder       int
	isPreOnboarding bool
	requiresQuiz    bool
}

var modules = []moduleSeed{
	{
		id: "33333333-3333-3333-3333-333333333330", code: "PRE_ONBOARDING",
		title: "Получение доступов", description: "Обязательные документы",
		sortOrder: 0, isPreOnboarding: true, requiresQuiz: true,
	},
	{
		id: "33333333-3333-3333-3333-333333333331", code: "COMPANY",
		title: "Знакомство с компанией", description: "История, направления деятельности, ценности",
		sortOrder: 1, isPreOnboarding: false, requiresQuiz: true,
	},
	{
		id: "33333333-3333-3333-3333-333333333332", code: "TEAM",
		title: "Знакомство с командой", description: "Коллеги, обязанности, ответственные лица",
		sortOrder: 2, isPreOnboarding: false, requiresQuiz: true,
	},
	{
		id: "33333333-3333-3333-3333-333333333333", code: "OFFICE",
		title: "Знакомство с офисом", description: "Расположение помещений, бытовые вопросы",
		sortOrder: 3, isPreOnboarding: false, requiresQuiz: false,
	},
	{
		id: "33333333-3333-3333-3333-333333333334", code: "PRODUCTION",
		title: "Знакомство с производством", description: "Технологии, продукция, материалы",
		sortOrder: 4, isPreOnboarding: false, requiresQuiz: true,
	},
	{
		id: "33333333-3333-3333-3333-333333333335", code: "PROCUREMENT",
		title: "Профессиональная подготовка", description: "Обязанности закупщика и бизнес-процессы отдела",
		sortOrder: 5, isPreOnboarding: false, requiresQuiz: true,
	},
}

func main() {
	cfg := config.MustLoad()

	log := sl.NewLogger(sl.Config{
		Env:     cfg.Env,
		Service: service,
		Version: "dev",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := run(ctx, cfg, log); err != nil {
		log.Error("seed failed", sl.Err(err))
		os.Exit(1)
	}

	log.Info("seed applied")
}

func run(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	pool, err := pgxpool.New(ctx, cfg.Database.URL("postgres"))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.Seed.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`INSERT INTO positions (id, name) VALUES ($1, $2)
		 ON CONFLICT (id) DO NOTHING`,
		positionID, "Менеджер по закупкам",
	); err != nil {
		return fmt.Errorf("seed position: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO routes (id, position_id, title, description) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (id) DO NOTHING`,
		routeID, positionID,
		"Адаптация менеджера по закупкам",
		"Базовый маршрут адаптации для подразделения «Примконструкт»",
	); err != nil {
		return fmt.Errorf("seed route: %w", err)
	}

	for _, m := range modules {
		if _, err := tx.Exec(ctx,
			`INSERT INTO modules (id, route_id, code, title, description, sort_order, is_pre_onboarding, requires_quiz)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 ON CONFLICT (id) DO NOTHING`,
			m.id, routeID, m.code, m.title, m.description, m.sortOrder, m.isPreOnboarding, m.requiresQuiz,
		); err != nil {
			return fmt.Errorf("seed module %s: %w", m.code, err)
		}
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO users (id, first_name, last_name, role, email, password_hash)
		 VALUES ($1, $2, $3, 'ADMIN', $4, $5)
		 ON CONFLICT (id) DO NOTHING`,
		adminID, "Администратор", "Системный", cfg.Seed.AdminEmail, string(hash),
	); err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	if err := importContent(ctx, cfg, log); err != nil {
		return fmt.Errorf("import demo content: %w", err)
	}

	return nil
}

type manifest struct {
	Modules []manifestModule `json:"modules"`
}

type manifestModule struct {
	Code    string           `json:"code"`
	Lessons []manifestLesson `json:"lessons"`
	Quiz    *manifestQuiz    `json:"quiz"`
}

type manifestLesson struct {
	Title                   string  `json:"title"`
	Type                    string  `json:"type"`
	Content                 *string `json:"content"`
	File                    string  `json:"file"`
	RequiresAcknowledgement bool    `json:"requires_acknowledgement"`
}

type manifestQuiz struct {
	Title        string             `json:"title"`
	PassingScore int                `json:"passing_score"`
	Questions    []manifestQuestion `json:"questions"`
}

type manifestQuestion struct {
	Text        string           `json:"text"`
	Explanation string           `json:"explanation"`
	LessonTitle string           `json:"lesson_title"`
	Options     []manifestOption `json:"options"`
}

type manifestOption struct {
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

func importContent(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	path := filepath.Join(cfg.Demo.DataDir, "manifest.json")

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Warn("demo manifest not found, skipping content import", slog.String("path", path))

			return nil
		}

		return fmt.Errorf("read manifest: %w", err)
	}

	var data manifest
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}

	repo, err := postgres.New(ctx, cfg.Database.URL("postgres"))
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer repo.Close()

	fileService := filesvc.New(repo, cfg.Files.StorageDir, filesvc.Limits{
		MaxPDFBytes:   cfg.Files.MaxPDFBytes,
		MaxImageBytes: cfg.Files.MaxImageBytes,
	})
	contentService := contentsvc.New(repo, repo)

	moduleIDs := make(map[string]uuid.UUID, len(modules))
	for _, module := range modules {
		moduleIDs[module.code] = uuid.MustParse(module.id)
	}

	lessonIDs := make(map[string]uuid.UUID)

	for _, module := range data.Modules {
		moduleID, ok := moduleIDs[module.Code]
		if !ok {
			continue
		}

		existing, err := repo.ListLessonsByModule(ctx, moduleID)
		if err != nil {
			return fmt.Errorf("list lessons %s: %w", module.Code, err)
		}

		for _, lesson := range existing {
			lessonIDs[lesson.Title] = lesson.ID
		}

		for _, lesson := range module.Lessons {
			if _, ok := lessonIDs[lesson.Title]; ok {
				continue
			}

			input := contentsvc.LessonInput{
				Title:                   lesson.Title,
				Type:                    models.LessonType(lesson.Type),
				Content:                 lesson.Content,
				RequiresAcknowledgement: lesson.RequiresAcknowledgement,
			}

			if lesson.Type == string(models.LessonPDF) {
				filePath := filepath.Join(cfg.Demo.DataDir, lesson.File)

				body, err := os.ReadFile(filePath)
				if err != nil {
					return fmt.Errorf("read %s: %w", filePath, err)
				}

				saved, err := fileService.Save(ctx, filepath.Base(filePath), body)
				if err != nil {
					return fmt.Errorf("save %s: %w", filePath, err)
				}

				input.FileID = &saved.ID
			}

			created, err := contentService.CreateLesson(ctx, moduleID, input)
			if err != nil {
				return fmt.Errorf("create lesson %q: %w", lesson.Title, err)
			}

			lessonIDs[created.Title] = created.ID
		}
	}

	for _, module := range data.Modules {
		moduleID, ok := moduleIDs[module.Code]
		if !ok || module.Quiz == nil {
			continue
		}

		existingQuiz, err := repo.FindQuizByModuleID(ctx, moduleID)
		if err != nil {
			return fmt.Errorf("find quiz %s: %w", module.Code, err)
		}

		if existingQuiz != nil {
			continue
		}

		quiz := models.NewQuiz{
			Title:        module.Quiz.Title,
			PassingScore: module.Quiz.PassingScore,
			Questions:    make([]models.NewQuestion, 0, len(module.Quiz.Questions)),
		}

		for _, question := range module.Quiz.Questions {
			item := models.NewQuestion{
				Text:        question.Text,
				Explanation: question.Explanation,
				Options:     make([]models.NewOption, 0, len(question.Options)),
			}

			if lessonID, ok := lessonIDs[question.LessonTitle]; ok {
				item.LessonID = &lessonID
			}

			for _, option := range question.Options {
				item.Options = append(item.Options, models.NewOption{
					Text:      option.Text,
					IsCorrect: option.IsCorrect,
				})
			}

			quiz.Questions = append(quiz.Questions, item)
		}

		if _, err := contentService.SaveQuiz(ctx, moduleID, quiz); err != nil {
			return fmt.Errorf("save quiz %s: %w", module.Code, err)
		}

		log.Info("demo quiz imported", slog.String("module", module.Code))
	}

	return nil
}
