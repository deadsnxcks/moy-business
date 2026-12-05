package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"moy-business/internal/config"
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

	if err := run(ctx, cfg); err != nil {
		log.Error("seed failed", sl.Err(err))
		os.Exit(1)
	}

	log.Info("seed applied")
}

func run(ctx context.Context, cfg *config.Config) error {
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

	return nil
}
