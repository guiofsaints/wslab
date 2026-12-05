//go:build integration

// Package integration exercises the migration runner and readiness probe
// against task-owned synthetic databases on the private Compose network.
package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/testsupport/pgtest"
)

var (
	envA  = database.Identity{EnvironmentID: "local-it-a", EnvironmentKind: "local", RepositoryKey: "github:1485075807"}
	envB  = database.Identity{EnvironmentID: "local-it-b", EnvironmentKind: "local", RepositoryKey: "github:1485075807"}
	quiet = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func migrateCfg(pg pgtest.Env, db string, owner database.Identity) database.MigrateConfig {
	return database.MigrateConfig{
		Conn: pg.MigratorConn(db), Owner: owner, CreatedByEvent: "it-bootstrap", ReleaseID: "it-release",
		Migrations: migrations.FS, LockWait: 30 * time.Second, Logger: quiet,
	}
}

func expected(t *testing.T) int64 {
	v, err := migrations.ExpectedVersion()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func gooseRows(ctx context.Context, t *testing.T, pg pgtest.Env, db string) (rows int64, exists bool) {
	c := pg.Superuser(ctx, t, db)
	defer func() { _ = c.Close(ctx) }()
	if err := c.QueryRow(ctx, "SELECT to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		if err := c.QueryRow(ctx, "SELECT count(*) FROM goose_db_version WHERE version_id > 0").Scan(&rows); err != nil {
			t.Fatal(err)
		}
	}
	return rows, exists
}

func TestFreshInitializationThenNoopRerun(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()
	db := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)

	first, err := database.Migrate(ctx, migrateCfg(pg, db, envA))
	if err != nil {
		t.Fatalf("fresh migrate: %v", err)
	}
	if len(first.Applied) == 0 || first.Version != expected(t) || !first.OwnershipInitialized {
		t.Fatalf("fresh run: %+v", first)
	}
	c := pg.Superuser(ctx, t, db)
	defer func() { _ = c.Close(ctx) }()
	var createdAt1, createdAt2 time.Time
	var id, event string
	if err := c.QueryRow(ctx, "SELECT environment_id, created_by_event, created_at FROM rdv2_foundation.environment_ownership").Scan(&id, &event, &createdAt1); err != nil {
		t.Fatal(err)
	}
	if id != envA.EnvironmentID || event != "it-bootstrap" {
		t.Fatalf("ownership row: %s %s", id, event)
	}

	second, err := database.Migrate(ctx, migrateCfg(pg, db, envA))
	if err != nil {
		t.Fatalf("rerun: %v", err)
	}
	if len(second.Applied) != 0 || second.OwnershipInitialized || second.Version != first.Version {
		t.Fatalf("rerun was not a no-op: %+v", second)
	}
	if err := c.QueryRow(ctx, "SELECT created_at FROM rdv2_foundation.environment_ownership").Scan(&createdAt2); err != nil {
		t.Fatal(err)
	}
	if !createdAt1.Equal(createdAt2) {
		t.Fatal("ownership timestamp changed on rerun")
	}
	if _, err := c.Exec(ctx, "UPDATE rdv2_foundation.environment_ownership SET environment_id = 'local-other'"); err == nil {
		t.Fatal("ownership record is mutable")
	}
	t.Logf("fresh applied=%v version=%d; rerun applied=%v", first.Applied, first.Version, second.Applied)
}

func TestOverlappingMigratorsSerializeOnLock(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()
	db := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)

	const runners = 4
	const hold = 1500 * time.Millisecond
	var (
		wg       sync.WaitGroup
		start    = make(chan struct{})
		mu       sync.Mutex
		inside   int
		maxInner int
		results  = make([]database.MigrateResult, runners)
		errs     = make([]error, runners)
	)
	for i := range runners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg := migrateCfg(pg, db, envA)
			cfg.AfterLock = func(context.Context) error {
				mu.Lock()
				inside++
				maxInner = max(maxInner, inside)
				mu.Unlock()
				time.Sleep(hold) // keep the lock while the other runners are already trying
				mu.Lock()
				inside--
				mu.Unlock()
				return nil
			}
			<-start
			results[i], errs[i] = database.Migrate(ctx, cfg)
		}()
	}
	began := time.Now()
	close(start)
	wg.Wait()
	elapsed := time.Since(began)

	applied, initialized, waited := 0, 0, 0
	for i := range runners {
		if errs[i] != nil {
			t.Fatalf("runner %d: %v", i, errs[i])
		}
		applied += len(results[i].Applied)
		if results[i].OwnershipInitialized {
			initialized++
		}
		if results[i].LockWaited >= hold-100*time.Millisecond {
			waited++
		}
		t.Logf("runner %d: applied=%v lock_waited=%s", i, results[i].Applied, results[i].LockWaited.Round(time.Millisecond))
	}
	rows, _ := gooseRows(ctx, t, pg, db)
	if maxInner != 1 {
		t.Fatalf("%d runners held the migration lock at once", maxInner)
	}
	if applied != int(expected(t)) || initialized != 1 || rows != expected(t) {
		t.Fatalf("change applied %d times, ownership initialized %d times, goose rows %d", applied, initialized, rows)
	}
	if waited < runners-1 || elapsed < time.Duration(runners)*hold {
		t.Fatalf("no observed contention: waited=%d elapsed=%s", waited, elapsed)
	}
	t.Logf("contention observed: %d of %d runners waited >= %s; total %s; migration applied once", waited, runners, hold, elapsed.Round(time.Millisecond))
}

func TestLockAcquisitionIsBounded(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()
	db := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)
	holder := pg.Superuser(ctx, t, db)
	defer func() { _ = holder.Close(ctx) }()
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", database.MigrationLockKey); err != nil {
		t.Fatal(err)
	}
	cfg := migrateCfg(pg, db, envA)
	cfg.LockWait = time.Second
	began := time.Now()
	_, err := database.Migrate(ctx, cfg)
	if !errors.Is(err, database.ErrLockTimeout) {
		t.Fatalf("expected lock timeout, got %v", err)
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Fatalf("lock wait not bounded: %s", d)
	}
	if _, exists := gooseRows(ctx, t, pg, db); exists {
		t.Fatal("target mutated without the lock")
	}
}

func TestForeignEnvironmentRejectedBeforeMutation(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()

	// A new database created for A cannot be bootstrapped as B.
	fresh := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)
	if _, err := database.Migrate(ctx, migrateCfg(pg, fresh, envB)); !errors.Is(err, database.ErrTargetMismatch) {
		t.Fatalf("fresh foreign target: %v", err)
	}
	if _, exists := gooseRows(ctx, t, pg, fresh); exists {
		t.Fatal("foreign fresh target was mutated")
	}

	// An initialized database owned by A rejects B.
	owned := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)
	if _, err := database.Migrate(ctx, migrateCfg(pg, owned, envA)); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Migrate(ctx, migrateCfg(pg, owned, envB)); !errors.Is(err, database.ErrTargetMismatch) {
		t.Fatalf("initialized foreign target: %v", err)
	}
	// Same ID with a different kind is also a different environment.
	wrongKind := envA
	wrongKind.EnvironmentKind = "preview"
	if _, err := database.Migrate(ctx, migrateCfg(pg, owned, wrongKind)); !errors.Is(err, database.ErrTargetMismatch) {
		t.Fatalf("kind mismatch: %v", err)
	}
}

func TestPreexistingDatabaseIsNotAdopted(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()
	unmarked := pg.CreateDatabase(t, "")
	if _, err := database.Migrate(ctx, migrateCfg(pg, unmarked, envA)); !errors.Is(err, database.ErrNotAdoptable) {
		t.Fatalf("unmarked database: %v", err)
	}
	nonEmpty := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)
	c := pg.Superuser(ctx, t, nonEmpty)
	if _, err := c.Exec(ctx, "CREATE TABLE public.someone_elses_data (id int)"); err != nil {
		t.Fatal(err)
	}
	_ = c.Close(ctx)
	if _, err := database.Migrate(ctx, migrateCfg(pg, nonEmpty, envA)); !errors.Is(err, database.ErrNotAdoptable) {
		t.Fatalf("non-empty database: %v", err)
	}
	for _, db := range []string{unmarked, nonEmpty} {
		if _, exists := gooseRows(ctx, t, pg, db); exists {
			t.Fatalf("%s was mutated", db)
		}
	}
}
