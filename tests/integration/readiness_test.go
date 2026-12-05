//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/testsupport/pgtest"
)

func checker(t *testing.T, pg pgtest.Env, db string, want database.Identity, expectedVersion int64) *database.ReadinessChecker {
	t.Helper()
	pool, err := database.NewPool(context.Background(), pg.RuntimeConn(db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &database.ReadinessChecker{Pool: pool, Want: want, ExpectedVersion: expectedVersion, Timeout: 2 * time.Second}
}

func TestReadinessReflectsSchemaAndOwnership(t *testing.T) {
	pg := pgtest.Load(t)
	ctx := context.Background()
	exp := expected(t)
	db := pg.CreateDatabase(t, database.MarkerPrefix+envA.EnvironmentID)

	assert := func(name string, c *database.ReadinessChecker, ready bool, reason database.Reason) {
		t.Helper()
		r := c.Check(ctx)
		if r.Ready != ready || r.Reason != reason {
			t.Fatalf("%s: ready=%v reason=%q (err %v)", name, r.Ready, r.Reason, r.Err)
		}
		t.Logf("%s: ready=%v reason=%q observed=%d expected=%d", name, r.Ready, r.Reason, r.ObservedVersion, r.ExpectedVersion)
	}

	assert("absent schema", checker(t, pg, db, envA, exp), false, database.ReasonSchemaAbsent)

	if _, err := database.Migrate(ctx, migrateCfg(pg, db, envA)); err != nil {
		t.Fatal(err)
	}
	assert("migrated and owned", checker(t, pg, db, envA, exp), true, "")
	assert("foreign environment", checker(t, pg, db, envB, exp), false, database.ReasonOwnershipMismatch)
	assert("build expects newer schema", checker(t, pg, db, envA, exp+1), false, database.ReasonSchemaIncompatible)

	// Partial initialization: schema present, ownership row missing.
	c := pg.Superuser(ctx, t, db)
	if _, err := c.Exec(ctx, "DELETE FROM rdv2_foundation.environment_ownership"); err != nil {
		t.Fatal(err)
	}
	_ = c.Close(ctx)
	assert("ownership missing", checker(t, pg, db, envA, exp), false, database.ReasonOwnershipMissing)
	res, err := database.Migrate(ctx, migrateCfg(pg, db, envA))
	if err != nil || !res.OwnershipInitialized || len(res.Applied) != 0 {
		t.Fatalf("recovery run: %+v %v", res, err)
	}
	assert("recovered", checker(t, pg, db, envA, exp), true, "")
}

func TestReadinessBoundedWhenDatabaseUnavailable(t *testing.T) {
	pg := pgtest.Load(t)
	cfg := pg.RuntimeConn("rdv2_app")
	cfg.Host = "unreachable.invalid"
	pool, err := database.NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	c := &database.ReadinessChecker{Pool: pool, Want: envA, ExpectedVersion: expected(t), Timeout: 2 * time.Second}
	began := time.Now()
	r := c.Check(context.Background())
	if r.Ready || r.Reason != database.ReasonDatabaseUnavailable {
		t.Fatalf("unexpected: %+v", r)
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("readiness probe not bounded: %s", d)
	}
}
