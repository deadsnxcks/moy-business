package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"moy-business/internal/ai"
	httpserver "moy-business/internal/app/http-server"
	"moy-business/internal/config"
	"moy-business/internal/handler/router"
	"moy-business/internal/repository/postgres"
	"moy-business/internal/service/admin"
	authsvc "moy-business/internal/service/auth"
	"moy-business/internal/service/buddy"
	"moy-business/internal/service/content"
	"moy-business/internal/service/employee"
	"moy-business/internal/service/file"
	"moy-business/internal/service/indexing"
	"moy-business/internal/service/learning"
	"moy-business/internal/service/quiz"
)

type App struct {
	log        *slog.Logger
	httpServer *httpserver.App
	db         *postgres.Repository
}

func New(ctx context.Context, log *slog.Logger, cfg *config.Config) (*App, error) {
	const op = "app.New"

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	db, err := postgres.New(ctx, cfg.Database.URL("postgres"))
	if err != nil {
		return nil, fmt.Errorf("%s: init db: %w", op, err)
	}

	authService := authsvc.New(log, db, cfg.Auth.SessionTTL)
	employeeService := employee.New(log, db, cfg.App.FrontendBaseURL, cfg.App.InvitationTTL)
	aiClient := ai.New(cfg.AI.ServiceURL, cfg.AI.InternalToken, cfg.AI.ChatTimeout(), cfg.AI.IndexTimeout())
	indexer := indexing.New(aiClient, db, cfg.Files.StorageDir)
	contentService := content.New(db, db, indexer, log)
	fileService := file.New(db, cfg.Files.StorageDir, file.Limits{
		MaxPDFBytes:   cfg.Files.MaxPDFBytes,
		MaxImageBytes: cfg.Files.MaxImageBytes,
	}, log)
	learningService := learning.New(db, cfg.App.CorporateEmailDomain, log)
	quizService := quiz.New(db, learningService, log)
	adminService := admin.New(db, learningService, log)
	buddyService := buddy.New(db, aiClient, log)

	httpServer := httpserver.New(
		log,
		cfg.HTTP.Port,
		router.New(cfg, log, db, authService, employeeService, contentService, fileService, learningService, quizService, adminService, buddyService),
		cfg.HTTP.ReadTimeout,
		cfg.HTTP.WriteTimeout,
	)

	return &App{
		log:        log,
		httpServer: httpServer,
		db:         db,
	}, nil
}

func (a *App) MustRun() {
	a.httpServer.MustRun()
}

func (a *App) Stop(ctx context.Context) error {
	var errs []error

	if err := a.httpServer.Stop(ctx); err != nil {
		errs = append(errs, err)
	}

	a.db.Close()

	return errors.Join(errs...)
}
