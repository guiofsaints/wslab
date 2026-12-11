// Package database wires PostgreSQL access: pgxpool connections, the
// serialized goose migration runner with environment-ownership validation,
// and the schema-aware readiness probe. Generated sqlc types stay inside this
// adapter package.
package database

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ConnConfig describes one principal's connection. The password is read from a
// file (secret mount) and never logged.
type ConnConfig struct {
	Host         string
	Port         int
	Database     string
	User         string
	PasswordFile string
	// StatementTimeout bounds every statement on the session.
	StatementTimeout time.Duration
	ConnectTimeout   time.Duration
	MaxConns         int32
}

// DSN builds a connection string. The result contains a secret: never log it.
func (c ConnConfig) DSN() (string, error) {
	pw, err := os.ReadFile(c.PasswordFile)
	if err != nil {
		return "", fmt.Errorf("read database password file: %w", err)
	}
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, strings.TrimSpace(string(pw))),
		Host:   net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:   "/" + c.Database,
	}
	q := url.Values{}
	q.Set("sslmode", "disable") // private Compose network; TLS terminates at the edge (ADR-0004)
	q.Set("connect_timeout", strconv.Itoa(max(1, int(c.ConnectTimeout.Seconds()))))
	q.Set("application_name", "wslab")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// NewPool creates a lazily connecting pool so a valid API configuration can
// start (and stay diagnosable) while the database is unavailable.
func NewPool(ctx context.Context, c ConnConfig) (*pgxpool.Pool, error) {
	dsn, err := c.DSN()
	if err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database config: invalid settings")
	}
	if c.StatementTimeout > 0 {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(c.StatementTimeout.Milliseconds(), 10)
	}
	if c.MaxConns > 0 {
		cfg.MaxConns = c.MaxConns
	}
	cfg.MaxConnIdleTime = time.Minute
	return pgxpool.NewWithConfig(ctx, cfg)
}
