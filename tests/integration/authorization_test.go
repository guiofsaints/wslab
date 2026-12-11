//go:build integration

package integration

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	customerservice "github.com/guiofsaints/wslab/capabilities/customer-service"
	"github.com/guiofsaints/wslab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/authz"
	"github.com/guiofsaints/wslab/internal/platform/database"
	"github.com/guiofsaints/wslab/internal/platform/testsupport/pgtest"
)

// Synthetic fixture identities for a task-owned database (P02 T03/T05).
const (
	itTenantA, itTenantB = "0a000000-0000-4000-8000-00000000000a", "0b000000-0000-4000-8000-00000000000b"
	itOpA, itViewerA     = "it-subject-operator-a", "it-subject-viewer-a"
	itOpB, itMulti       = "it-subject-operator-b", "it-subject-multi"
	itContactA1          = "c0a00001-0000-4000-8000-000000000001" // A, assigned to viewer
	itContactA2          = "c0a00002-0000-4000-8000-000000000002" // A, assigned to operator
	itContactB           = "c0b00001-0000-4000-8000-000000000001"
)

var bound = []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive}

// authzFixture migrates a fresh owned database, loads synthetic tenancy and
// contacts as the migrator, and returns a runtime pool limited to maxConns.
func authzFixture(t *testing.T, maxConns int32) (pgtest.Env, string, *pgxpool.Pool, customerservice.Service) {
	return authzFixtureOn(t, maxConns, migrations.FS)
}

// authzFixtureOn is authzFixture on the given migration set.
func authzFixtureOn(t *testing.T, maxConns int32, set fs.FS) (pgtest.Env, string, *pgxpool.Pool, customerservice.Service) {
	t.Helper()
	return authzFixtureAs(t, maxConns, set, envA)
}

// authzFixtureAs is authzFixtureOn for a database owned by owner.
func authzFixtureAs(t *testing.T, maxConns int32, set fs.FS, owner database.Identity) (pgtest.Env, string, *pgxpool.Pool, customerservice.Service) {
	t.Helper()
	pg := pgtest.Load(t)
	ctx := context.Background()
	db := pg.CreateDatabase(t, database.MarkerPrefix+owner.EnvironmentID)
	cfg := migrateCfg(pg, db, owner)
	cfg.Migrations = set
	if _, err := database.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	mig, err := database.NewPool(ctx, pg.MigratorConn(db))
	if err != nil {
		t.Fatal(err)
	}
	defer mig.Close()
	for _, q := range []string{
		`INSERT INTO wslab_tenancy.tenants VALUES ('` + itTenantA + `', 'IT A'), ('` + itTenantB + `', 'IT B')`,
		`INSERT INTO wslab_tenancy.memberships VALUES
			('` + itTenantA + `', '` + itOpA + `', 'active', 'all'),
			('` + itTenantA + `', '` + itViewerA + `', 'active', 'assigned'),
			('` + itTenantB + `', '` + itOpB + `', 'active', 'all'),
			('` + itTenantA + `', '` + itMulti + `', 'active', 'all'),
			('` + itTenantB + `', '` + itMulti + `', 'active', 'all')`,
		`INSERT INTO wslab_tenancy.membership_actions VALUES
			('` + itTenantA + `', '` + itOpA + `', 'contacts:read'), ('` + itTenantA + `', '` + itOpA + `', 'contacts:read-sensitive'),
			('` + itTenantA + `', '` + itViewerA + `', 'contacts:read'),
			('` + itTenantB + `', '` + itOpB + `', 'contacts:read'), ('` + itTenantB + `', '` + itOpB + `', 'contacts:read-sensitive'),
			('` + itTenantA + `', '` + itMulti + `', 'contacts:read')`,
		`INSERT INTO wslab_customer_service.contacts VALUES
			('` + itTenantA + `', '` + itContactA1 + `', 'Ada (synthetic)', 'ada@it-a.wslab.test', '` + itViewerA + `'),
			('` + itTenantA + `', '` + itContactA2 + `', 'Ulysses (synthetic)', 'ulysses@it-a.wslab.test', '` + itOpA + `'),
			('` + itTenantB + `', '` + itContactB + `', 'Bea (synthetic)', 'bea@it-b.wslab.test', '` + itOpB + `')`,
	} {
		if _, err := mig.Exec(ctx, q); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	conn := pg.RuntimeConn(db)
	conn.MaxConns = maxConns
	pool, err := database.NewPool(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	authority := authz.Authority{Source: database.Memberships{Pool: pool}}
	return pg, db, pool, customerservice.New(authority, postgres.Contacts{Pool: pool})
}

func ac(subject, selector string) authz.AuthContext {
	return authz.NewAuthContext(subject, "wslab-web-it", selector, bound)
}

func emailOf(v customerservice.ContactView) string {
	if v.Email == nil {
		return "<omitted>"
	}
	return *v.Email
}

// expectRead asserts one GetContact outcome through the shared facade.
func expectRead(t *testing.T, svc customerservice.Service, ctx context.Context, a authz.AuthContext, id string, wantErr error, wantEmail string) {
	t.Helper()
	v, err := svc.GetContact(ctx, a, id)
	if !errors.Is(err, wantErr) {
		t.Fatalf("%s reading %s: err %v, want %v", a.Subject(), id, err, wantErr)
	}
	if wantErr == nil && emailOf(v) != wantEmail {
		t.Fatalf("%s reading %s: email %q, want %q", a.Subject(), id, emailOf(v), wantEmail)
	}
}

func TestContactPolicyAgainstPostgres(t *testing.T) {
	_, db, _, svc := authzFixture(t, 4)
	ctx := context.Background()
	nf, forbidden := customerservice.ErrContactNotFound, customerservice.ErrActionForbidden

	expectRead(t, svc, ctx, ac(itOpA, ""), itContactA1, nil, "ada@it-a.wslab.test")
	expectRead(t, svc, ctx, ac(itViewerA, ""), itContactA1, nil, "<omitted>")
	expectRead(t, svc, ctx, ac(itViewerA, ""), itContactA2, nf, "")
	expectRead(t, svc, ctx, ac(itOpA, ""), itContactB, nf, "")
	expectRead(t, svc, ctx, ac(itOpB, ""), itContactA1, nf, "")
	expectRead(t, svc, ctx, ac(itOpA, itTenantB), itContactB, nf, "") // unauthorized selector
	expectRead(t, svc, ctx, ac("it-unknown-subject", ""), itContactA1, nf, "")
	expectRead(t, svc, ctx, ac(itMulti, ""), itContactA1, customerservice.ErrTenantSelectionRequired, "")
	expectRead(t, svc, ctx, ac(itMulti, itTenantA), itContactA1, nil, "<omitted>")
	expectRead(t, svc, ctx, ac(itMulti, itTenantB), itContactB, forbidden, "") // membership without actions
	t.Logf("fixture matrix verified on %s", db)
}

// The same AuthContext stands for one still-valid JWT: database policy
// changes must apply to its next request.
func TestPolicyChangeAppliesToSameToken(t *testing.T) {
	pg, db, _, svc := authzFixture(t, 2)
	ctx := context.Background()
	token := ac(itOpA, "")
	admin, err := database.NewPool(ctx, pg.MigratorConn(db))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := admin.Exec(ctx, q, itTenantA, itOpA); err != nil {
			t.Fatal(err)
		}
	}
	expectRead(t, svc, ctx, token, itContactA2, nil, "ulysses@it-a.wslab.test")
	exec(`DELETE FROM wslab_tenancy.membership_actions WHERE tenant_id = $1 AND subject_id = $2 AND action = 'contacts:read-sensitive'`)
	expectRead(t, svc, ctx, token, itContactA2, nil, "<omitted>")
	exec(`UPDATE wslab_tenancy.memberships SET record_scope = 'assigned' WHERE tenant_id = $1 AND subject_id = $2`)
	expectRead(t, svc, ctx, token, itContactA1, customerservice.ErrContactNotFound, "")
	expectRead(t, svc, ctx, token, itContactA2, nil, "<omitted>")
	exec(`DELETE FROM wslab_tenancy.membership_actions WHERE tenant_id = $1 AND subject_id = $2`)
	expectRead(t, svc, ctx, token, itContactA2, customerservice.ErrActionForbidden, "")
	exec(`UPDATE wslab_tenancy.memberships SET status = 'suspended' WHERE tenant_id = $1 AND subject_id = $2`)
	expectRead(t, svc, ctx, token, itContactA2, customerservice.ErrContactNotFound, "")
}

// One pooled connection serves every request: no tenant authority, selector
// or data may survive across requests, cancellations or errors.
func TestSingleConnectionPoolReuse(t *testing.T) {
	_, _, pool, svc := authzFixture(t, 1)
	ctx := context.Background()
	backend := func() uint32 {
		t.Helper()
		var pid uint32
		if err := pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	pid := backend()

	for i := 0; i < 3; i++ {
		expectRead(t, svc, ctx, ac(itOpA, ""), itContactA2, nil, "ulysses@it-a.wslab.test")
		expectRead(t, svc, ctx, ac(itOpB, ""), itContactB, nil, "bea@it-b.wslab.test")
		expectRead(t, svc, ctx, ac(itOpB, ""), itContactA2, customerservice.ErrContactNotFound, "")
		expectRead(t, svc, ctx, ac(itViewerA, ""), itContactA1, nil, "<omitted>")
	}
	// A canceled request fails without leaking into the next one.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.GetContact(canceled, ac(itOpA, ""), itContactA2); err == nil || errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("canceled request: %v", err)
	}
	expectRead(t, svc, ctx, ac(itOpB, ""), itContactA2, customerservice.ErrContactNotFound, "")
	// Invalid and absent contexts never inherit the previous caller.
	expectRead(t, svc, ctx, ac("", ""), itContactB, customerservice.ErrContactNotFound, "")
	expectRead(t, svc, ctx, authz.AuthContext{}, itContactB, customerservice.ErrContactNotFound, "")
	expectRead(t, svc, ctx, ac(itOpB, ""), "not-a-uuid", customerservice.ErrInvalidContactID, "")
	expectRead(t, svc, ctx, ac(itOpA, ""), itContactA1, nil, "ada@it-a.wslab.test")
	if got := backend(); got != pid {
		t.Logf("pool replaced its connection after cancellation (pid %d -> %d)", pid, got)
	}
	if s := pool.Stat(); s.MaxConns() != 1 {
		t.Fatalf("pool max conns %d", s.MaxConns())
	}
}

func TestRuntimePrincipalIsReadOnlyForTheSlice(t *testing.T) {
	_, _, pool, _ := authzFixture(t, 1)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO wslab_tenancy.memberships VALUES ('` + itTenantB + `', '` + itOpA + `', 'active', 'all')`,
		`UPDATE wslab_tenancy.membership_actions SET action = 'contacts:read-sensitive'`,
		`UPDATE wslab_customer_service.contacts SET email = 'x@x.test'`,
		`SELECT count(*) FROM wslab_tenancy.tenants`,
	} {
		_, err := pool.Exec(ctx, q)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("runtime principal must be denied (42501) for %q, got %v", strings.Fields(q)[0], err)
		}
	}
}

// The environment's Keycloak database and role are separate from the
// application database in both directions.
func TestIdentityDatabaseIsolation(t *testing.T) {
	pg := pgtest.Load(t)
	identityDB, identityUser := os.Getenv("WSLAB_TEST_IDENTITY_DB_NAME"), os.Getenv("WSLAB_TEST_IDENTITY_DB_USER")
	appDB := os.Getenv("WSLAB_TEST_APP_DB_NAME")
	if identityDB == "" || identityUser == "" || appDB == "" {
		t.Fatal("WSLAB_TEST_IDENTITY_DB_NAME/USER and WSLAB_TEST_APP_DB_NAME are required")
	}
	ctx := context.Background()
	denied := func(name string, c database.ConnConfig) {
		t.Helper()
		dsn, err := c.DSN()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := pgx.Connect(ctx, dsn)
		if err == nil {
			_ = conn.Close(ctx)
			t.Fatalf("%s: connection unexpectedly allowed", name)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("%s: want permission denied (42501), got %v", name, err)
		}
	}
	denied("runtime principal -> identity database", pg.Conn(identityDB, pg.RuntimeUser, pg.RuntimePasswordFile))
	denied("migrator -> identity database", pg.Conn(identityDB, pg.MigratorUser, pg.MigratorPasswordFile))
	denied("identity principal -> application database", pg.Conn(appDB, identityUser, os.Getenv("WSLAB_TEST_IDENTITY_DB_PASSWORD_FILE")))
}
