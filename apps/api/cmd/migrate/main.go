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

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/config"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/telemetry"
)

func main() {
	logger := telemetry.NewLogger(os.Stdout, slog.LevelInfo, "service.name", "rdv2-migrate")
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
	conn, err := cfg.Conn(cfg.Env.Isolation.Database.MigrationPrincipal, "RDV2_DB_MIGRATOR_PASSWORD_FILE", 5*time.Minute)
	if err != nil {
		return err
	}
	wait, err := config.Duration("RDV2_MIGRATION_LOCK_WAIT", 60*time.Second)
	if err != nil {
		return err
	}
	event := os.Getenv("RDV2_CREATED_BY_EVENT")
	if event == "" {
		return errors.New("RDV2_CREATED_BY_EVENT is required")
	}
	logger = logger.With("rdv2.environment.id", cfg.Env.ID, "rdv2.release.id", cfg.Build.ReleaseID)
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
