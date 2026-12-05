package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	httpserver "moy-business/internal/app/http-server"
	"moy-business/internal/config"
	httpapi "moy-business/internal/handler/httpapi"
	"moy-business/internal/repository/postgres"
	"moy-business/internal/service"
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

	health := httpapi.NewHealthHandler(db)
	authSvc := service.NewAuthService(log, db, cfg.Auth.SessionTTL)
	employeeSvc := service.NewEmployeeService(
		log,
		db,
		cfg.App.FrontendBaseURL,
		cfg.App.InvitationTTL,
	)
	router := httpapi.NewRouter(cfg, log, health, authSvc, employeeSvc)

	httpServer := httpserver.New(
		log,
		cfg.HTTP.Port,
		router,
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
