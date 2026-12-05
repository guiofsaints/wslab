package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/guiofsaints/rdv2-lab/internal/platform/database/dbgen"
)

// MigrationLockKey is the PostgreSQL advisory lock serializing the entire
// migration operation (target validation, goose up, ownership initialization)
// across processes. It is distinct from goose's own session lock ID.
const MigrationLockKey int64 = 0x7264763270303100 // "rdv2p01\x00"

// MarkerPrefix is written as the database comment when the database is
// created for an environment (local: PostgreSQL init script).
const MarkerPrefix = "rdv2:environment="

// Errors returned before any mutation of the target.
var (
	ErrLockTimeout    = errors.New("migration lock not acquired within the bounded wait")
	ErrTargetMismatch = errors.New("target database belongs to a different environment")
	ErrNotAdoptable   = errors.New("target database has no ownership record and is not a new database created for this environment")
)

// MigrateConfig selects the target and identity for one migration run.
type MigrateConfig struct {
	Conn           ConnConfig
	Owner          Identity
	CreatedByEvent string
	ReleaseID      string
	Migrations     fs.FS
	LockWait       time.Duration
	Logger         *slog.Logger
	// AfterLock runs while the migration lock is held, before target
	// validation. Integration tests use it to force overlapping runners.
	AfterLock func(context.Context) error
}

// MigrateResult reports what one run did.
type MigrateResult struct {
	Applied              []int64
	Version              int64
	OwnershipInitialized bool
	LockWaited           time.Duration
}

// Migrate validates the target and applies migrations under one database
// lock. It never rolls back automatically and never adopts a foreign or
// pre-existing database.
func Migrate(ctx context.Context, cfg MigrateConfig) (MigrateResult, error) {
	var res MigrateResult
	pool, err := NewPool(ctx, cfg.Conn)
	if err != nil {
		return res, err
	}
	defer pool.Close()

	lockConn, err := pool.Acquire(ctx)
	if err != nil {
		return res, fmt.Errorf("connect for migration lock: %w", err)
	}
	defer lockConn.Release()

	start := time.Now()
	if err := acquireLock(ctx, lockConn.Conn(), cfg.LockWait); err != nil {
		return res, err
	}
	res.LockWaited = time.Since(start)
	defer func() {
		// Use a fresh context so a cancelled run still releases the lock.
		uctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = lockConn.Exec(uctx, "SELECT pg_advisory_unlock($1)", MigrationLockKey)
	}()
	cfg.Logger.InfoContext(ctx, "migration lock acquired", "waited_ms", res.LockWaited.Milliseconds())

	if cfg.AfterLock != nil {
		if err := cfg.AfterLock(ctx); err != nil {
			return res, err
		}
	}

	q := dbgen.New(lockConn)
	state, err := q.TargetState(ctx)
	if err != nil {
		return res, fmt.Errorf("inspect target: %w", err)
	}
	marker := MarkerPrefix + cfg.Owner.EnvironmentID
	if state.OwnershipTableExists {
		own, err := q.GetOwnership(ctx)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// Partial initialization: schema migrated, ownership not yet written.
			if state.DatabaseMarker != marker {
				return res, ErrNotAdoptable
			}
		case err != nil:
			return res, fmt.Errorf("read ownership: %w", err)
		case own.EnvironmentID != cfg.Owner.EnvironmentID || own.EnvironmentKind != cfg.Owner.EnvironmentKind || own.RepositoryKey != cfg.Owner.RepositoryKey:
			return res, ErrTargetMismatch
		}
	} else if state.DatabaseMarker != marker || state.ForeignRelations != 0 {
		// First bootstrap only for a new, empty database created for this environment.
		if state.DatabaseMarker != "" && state.DatabaseMarker != marker {
			return res, ErrTargetMismatch
		}
		return res, ErrNotAdoptable
	}

	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	applied, version, err := runGoose(ctx, db, cfg)
	if err != nil {
		return res, err
	}
	res.Applied, res.Version = applied, version

	n, err := q.InsertOwnership(ctx, dbgen.InsertOwnershipParams{
		EnvironmentID:        cfg.Owner.EnvironmentID,
		EnvironmentKind:      cfg.Owner.EnvironmentKind,
		RepositoryKey:        cfg.Owner.RepositoryKey,
		CreatedByEvent:       cfg.CreatedByEvent,
		InitializedByRelease: cfg.ReleaseID,
	})
	if err != nil {
		return res, fmt.Errorf("initialize ownership: %w", err)
	}
	res.OwnershipInitialized = n == 1
	own, err := q.GetOwnership(ctx)
	if err != nil {
		return res, fmt.Errorf("verify ownership: %w", err)
	}
	if own.EnvironmentID != cfg.Owner.EnvironmentID || own.EnvironmentKind != cfg.Owner.EnvironmentKind || own.RepositoryKey != cfg.Owner.RepositoryKey {
		return res, ErrTargetMismatch
	}
	return res, nil
}

func runGoose(ctx context.Context, db *sql.DB, cfg MigrateConfig) ([]int64, int64, error) {
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 30))
	if err != nil {
		return nil, 0, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, cfg.Migrations,
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSlog(cfg.Logger),
	)
	if err != nil {
		return nil, 0, fmt.Errorf("goose provider: %w", err)
	}
	results, err := p.Up(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("apply migrations: %w", err)
	}
	applied := make([]int64, 0, len(results))
	for _, r := range results {
		applied = append(applied, r.Source.Version)
	}
	v, err := p.GetDBVersion(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("read schema version: %w", err)
	}
	return applied, v, nil
}

// acquireLock polls pg_try_advisory_lock on the given session until the
// bounded wait expires or the context is cancelled.
func acquireLock(ctx context.Context, conn *pgx.Conn, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		var ok bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", MigrationLockKey).Scan(&ok); err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		if ok {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrLockTimeout
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
