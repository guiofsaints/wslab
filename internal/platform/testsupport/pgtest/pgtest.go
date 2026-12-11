// Package pgtest creates task-owned synthetic PostgreSQL databases for
// integration tests. It mirrors platform/local/postgres/init-environment.sh so
// tests exercise the same first-bootstrap shape, and drops only the databases
// it created. Configuration comes from WSLAB_TEST_* variables set by the
// Compose `tester` service.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guiofsaints/wslab/internal/platform/database"
)

// Env holds connection settings for the test cluster.
type Env struct {
	Host                 string
	SuperuserPassword    string
	MigratorUser         string
	MigratorPasswordFile string
	RuntimeUser          string
	RuntimePasswordFile  string
}

// Load reads WSLAB_TEST_* variables or skips the test when absent.
func Load(t *testing.T) Env {
	t.Helper()
	host := os.Getenv("WSLAB_TEST_DB_HOST")
	if host == "" {
		t.Skip("WSLAB_TEST_DB_HOST not set: run through `make test-integration ENV=<id>`")
	}
	pw, err := os.ReadFile(os.Getenv("WSLAB_TEST_SUPERUSER_PASSWORD_FILE"))
	if err != nil {
		t.Fatalf("superuser password file: %v", err)
	}
	return Env{
		Host:                 host,
		SuperuserPassword:    strings.TrimSpace(string(pw)),
		MigratorUser:         os.Getenv("WSLAB_TEST_MIGRATOR_USER"),
		MigratorPasswordFile: os.Getenv("WSLAB_TEST_MIGRATOR_PASSWORD_FILE"),
		RuntimeUser:          os.Getenv("WSLAB_TEST_RUNTIME_USER"),
		RuntimePasswordFile:  os.Getenv("WSLAB_TEST_RUNTIME_PASSWORD_FILE"),
	}
}

// Superuser opens a superuser connection to the named database.
func (e Env) Superuser(ctx context.Context, t *testing.T, db string) *pgx.Conn {
	t.Helper()
	cfg, err := pgx.ParseConfig("postgres://" + e.Host + ":5432/" + db + "?sslmode=disable&connect_timeout=5")
	if err != nil {
		t.Fatal(err)
	}
	cfg.User, cfg.Password = "postgres", e.SuperuserPassword
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("superuser connect: %v", err)
	}
	return conn
}

// CreateDatabase creates a synthetic database named wslab_it_<random>. When
// marker is non-empty it is written as the environment marker comment, as the
// local init script does for a newly created environment database. The
// database is dropped at test cleanup.
func (e Env) CreateDatabase(t *testing.T, marker string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "wslab_it_" + hex.EncodeToString(b)
	admin := e.Superuser(ctx, t, "postgres")
	defer func() { _ = admin.Close(ctx) }()
	ident := pgx.Identifier{name}.Sanitize()
	mig := pgx.Identifier{e.MigratorUser}.Sanitize()
	rt := pgx.Identifier{e.RuntimeUser}.Sanitize()
	stmts := []string{
		"CREATE DATABASE " + ident + " OWNER " + mig,
		"REVOKE ALL ON DATABASE " + ident + " FROM PUBLIC",
		"GRANT CONNECT ON DATABASE " + ident + " TO " + rt,
	}
	if marker != "" {
		stmts = append(stmts, "COMMENT ON DATABASE "+ident+" IS '"+strings.ReplaceAll(marker, "'", "''")+"'")
	}
	for _, s := range stmts {
		if _, err := admin.Exec(ctx, s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	dbc := e.Superuser(ctx, t, name)
	for _, s := range []string{
		"ALTER SCHEMA public OWNER TO " + mig,
		"REVOKE ALL ON SCHEMA public FROM PUBLIC",
		"GRANT USAGE ON SCHEMA public TO " + rt,
	} {
		if _, err := dbc.Exec(ctx, s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	_ = dbc.Close(ctx)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c := e.Superuser(ctx, t, "postgres")
		defer func() { _ = c.Close(ctx) }()
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			t.Logf("cleanup %s: %v", name, err)
		}
	})
	return name
}

// Conn returns connection settings for a principal on a database.
func (e Env) Conn(db, user, passwordFile string) database.ConnConfig {
	return database.ConnConfig{
		Host: e.Host, Port: 5432, Database: db, User: user, PasswordFile: passwordFile,
		StatementTimeout: 5 * time.Second, ConnectTimeout: 2 * time.Second, MaxConns: 4,
	}
}

// MigratorConn and RuntimeConn are shorthands for the two principals.
func (e Env) MigratorConn(db string) database.ConnConfig {
	return e.Conn(db, e.MigratorUser, e.MigratorPasswordFile)
}

// RuntimeConn returns the least-privileged runtime principal's settings.
func (e Env) RuntimeConn(db string) database.ConnConfig {
	return e.Conn(db, e.RuntimeUser, e.RuntimePasswordFile)
}
