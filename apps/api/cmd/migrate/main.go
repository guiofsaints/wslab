// Command migrate is the dedicated, serialized goose migration runner. It
// validates the environment record and the target database ownership before
// any mutation and never rolls back automatically.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/guiofsaints/wslab/apps/api/internal/config"
	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/database"
	"github.com/guiofsaints/wslab/internal/platform/telemetry"
)

func main() {
	logger := telemetry.NewLogger(os.Stdout, slog.LevelInfo, "service.name", "wslab-migrate")
	if err := run(logger); err != nil {
		logger.Error("migration failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg, err := config.LoadCommon()
	if err != nil {
		return err
	}
	conn, err := cfg.Conn(cfg.Env.Isolation.Database.MigrationPrincipal, "WSLAB_DB_MIGRATOR_PASSWORD_FILE", 5*time.Minute)
	if err != nil {
		return err
	}
	wait, err := config.Duration("WSLAB_MIGRATION_LOCK_WAIT", 60*time.Second)
	if err != nil {
		return err
	}
	event := os.Getenv("WSLAB_CREATED_BY_EVENT")
	if event == "" {
		return errors.New("WSLAB_CREATED_BY_EVENT is required")
	}
	logger = logger.With("wslab.environment.id", cfg.Env.ID, "wslab.release.id", cfg.Build.ReleaseID)
	res, err := database.Migrate(ctx, database.MigrateConfig{
		Conn: conn, Owner: cfg.Identity(), CreatedByEvent: event, ReleaseID: cfg.Build.ReleaseID,
		Migrations: migrations.FS, LockWait: wait, Logger: logger,
	})
	if err != nil {
		return err
	}
	logger.Info("migration complete", "applied", res.Applied, "version", res.Version,
		"expected", cfg.ExpectedVersion, "ownership_initialized", res.OwnershipInitialized,
		"lock_waited_ms", res.LockWaited.Milliseconds())
	return nil
}
