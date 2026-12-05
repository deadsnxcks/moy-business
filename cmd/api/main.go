package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"moy-business/internal/app"
	"moy-business/internal/config"
	"moy-business/pkg/logger/sl"
)

const serviceName = "moy-business-backend"

var version = "dev"

func main() {
	cfg := config.MustLoad()

	log := sl.NewLogger(sl.Config{
		Env:     cfg.Env,
		Service: serviceName,
		Version: version,
	})

	log.Info("starting app...")

	ctx, stop := signal.NotifyContext(
		context.Background(),
		syscall.SIGTERM,
		syscall.SIGINT,
	)
	defer stop()

	application, err := app.New(ctx, log, cfg)
	if err != nil {
		log.Error("failed to initialize application", sl.Err(err))
		os.Exit(1)
	}

	application.MustRun()

	<-ctx.Done()

	log.Info("stopping application...")

	shutdownCtx, cancelShutdown := context.WithTimeout(
		context.Background(),
		cfg.HTTP.ShutdownTimeout,
	)
	defer cancelShutdown()

	if err := application.Stop(shutdownCtx); err != nil {
		log.Error("failed to stop app", sl.Err(err))
		os.Exit(1)
	}

	log.Info("application stopped successfully")
}
