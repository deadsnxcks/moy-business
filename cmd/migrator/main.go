package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"moy-business/internal/config"
	"moy-business/migrations"
	"moy-business/pkg/logger/sl"
)

const service = "moy-business-migrator"

var version = "dev"

func main() {
	cfg := config.MustLoad()

	log := sl.NewLogger(sl.Config{
		Env:     cfg.Env,
		Service: service,
		Version: version,
	})

	if err := run(cfg, log); err != nil {
		log.Error("migrations failed", sl.Err(err))
		os.Exit(1)
	}
}

func run(cfg *config.Config, log *slog.Logger) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("init migrations source: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, cfg.Database.URL("pgx5"))
	if err != nil {
		return fmt.Errorf("init migrator: %w", err)
	}
	defer func() {
		srcErr, dbErr := m.Close()
		if err := errors.Join(srcErr, dbErr); err != nil {
			log.Warn("close migrator", sl.Err(err))
		}
	}()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}

	schemaVersion, dirty, err := m.Version()
	if err != nil {
		if errors.Is(err, migrate.ErrNilVersion) {
			log.Info("no migrations applied")

			return nil
		}

		return fmt.Errorf("get version: %w", err)
	}

	log.Info("migrations applied",
		slog.Uint64("version", uint64(schemaVersion)),
		slog.Bool("dirty", dirty),
	)

	return nil
}
