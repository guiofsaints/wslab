// Package config loads and validates process configuration for the API and
// migration commands. Invalid configuration fails startup with a sanitized
// error; secrets are only referenced by file path.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/buildinfo"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// Common is configuration shared by the API and the migration runner.
type Common struct {
	Env             *environment.Record
	Build           buildinfo.Info
	ExpectedVersion int64
	DBHost          string
	DBPort          int
}

// LoadCommon reads RDV2_ENVIRONMENT_FILE and database location variables.
func LoadCommon() (Common, error) {
	var c Common
	var errs []error
	path := os.Getenv("RDV2_ENVIRONMENT_FILE")
	if path == "" {
		return c, errors.New("RDV2_ENVIRONMENT_FILE is required")
	}
	env, err := environment.Load(path)
	if err != nil {
		return c, fmt.Errorf("environment record: %w", err)
	}
	if err := env.Runnable(); err != nil {
		return c, err
	}
	c.Env = env
	if c.Build, err = buildinfo.Load(); err != nil {
		errs = append(errs, err)
	}
	if c.ExpectedVersion, err = migrations.ExpectedVersion(); err != nil {
		errs = append(errs, err)
	}
	c.DBHost = os.Getenv("RDV2_DB_HOST")
	if c.DBHost == "" {
		errs = append(errs, errors.New("RDV2_DB_HOST is required"))
	}
	c.DBPort = 5432
	if v := os.Getenv("RDV2_DB_PORT"); v != "" {
		if c.DBPort, err = strconv.Atoi(v); err != nil || c.DBPort <= 0 || c.DBPort > 65535 {
			errs = append(errs, errors.New("RDV2_DB_PORT must be a TCP port"))
		}
	}
	return c, errors.Join(errs...)
}

// Identity returns the expected database ownership identity.
func (c Common) Identity() database.Identity {
	return database.Identity{
		EnvironmentID:   c.Env.ID,
		EnvironmentKind: string(c.Env.Kind),
		RepositoryKey:   c.Env.Owner.RepositoryKey,
	}
}

// Conn builds a connection config for a principal whose password file is
// named by the given environment variable.
func (c Common) Conn(user, passwordFileVar string, statementTimeout time.Duration) (database.ConnConfig, error) {
	pf := os.Getenv(passwordFileVar)
	if pf == "" {
		return database.ConnConfig{}, fmt.Errorf("%s is required", passwordFileVar)
	}
	if _, err := os.Stat(pf); err != nil {
		return database.ConnConfig{}, fmt.Errorf("%s: secret file not readable", passwordFileVar)
	}
	return database.ConnConfig{
		Host: c.DBHost, Port: c.DBPort, Database: c.Env.Isolation.Database.Name, User: user,
		PasswordFile: pf, StatementTimeout: statementTimeout, ConnectTimeout: 2 * time.Second, MaxConns: 4,
	}, nil
}

// Duration reads an optional duration variable.
func Duration(name string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", name)
	}
	return d, nil
}
