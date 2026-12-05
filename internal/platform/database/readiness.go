package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/guiofsaints/rdv2-lab/internal/platform/database/dbgen"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

// Aliases keep the adapter's vocabulary while the types live in the port.
type (
	// Reason is readiness.Reason.
	Reason = readiness.Reason
	// ReadinessResult is readiness.Result.
	ReadinessResult = readiness.Result
)

// Readiness failure reasons (see package readiness).
const (
	ReasonDatabaseUnavailable = readiness.ReasonDatabaseUnavailable
	ReasonSchemaAbsent        = readiness.ReasonSchemaAbsent
	ReasonSchemaIncompatible  = readiness.ReasonSchemaIncompatible
	ReasonOwnershipMissing    = readiness.ReasonOwnershipMissing
	ReasonOwnershipMismatch   = readiness.ReasonOwnershipMismatch
)

var _ readiness.Checker = (*ReadinessChecker)(nil)

// Identity is the environment the running build was configured for.
type Identity struct {
	EnvironmentID   string
	EnvironmentKind string
	RepositoryKey   string
}

// ReadinessChecker runs a real bounded SQL probe with the API's runtime
// principal: it inspects the migrated objects, the observed schema version and
// the environment ownership record.
type ReadinessChecker struct {
	Pool            *pgxpool.Pool
	Want            Identity
	ExpectedVersion int64
	Timeout         time.Duration
}

// Check executes the probe.
func (c *ReadinessChecker) Check(ctx context.Context) ReadinessResult {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	res := ReadinessResult{ExpectedVersion: c.ExpectedVersion}
	row, err := dbgen.New(c.Pool).ReadinessProbe(ctx)
	if err != nil {
		res.Err = err
		var pgErr *pgconn.PgError
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			res.Reason = ReasonOwnershipMissing
		case errors.As(err, &pgErr) && (pgErr.Code == "42P01" || pgErr.Code == "3F000"):
			res.Reason = ReasonSchemaAbsent // undefined_table / invalid_schema_name
		case errors.As(err, &pgErr) && pgErr.Code == "42501":
			res.Reason = ReasonSchemaIncompatible // runtime grants absent: schema not as expected
		default:
			res.Reason = ReasonDatabaseUnavailable
		}
		return res
	}
	res.ObservedVersion = row.ObservedVersion
	switch {
	case row.EnvironmentID != c.Want.EnvironmentID || row.EnvironmentKind != c.Want.EnvironmentKind || row.RepositoryKey != c.Want.RepositoryKey:
		res.Reason = ReasonOwnershipMismatch
	case row.ObservedVersion < c.ExpectedVersion:
		// Older schema than this build requires. A newer schema is accepted:
		// migrations follow expand/contract so the prior build stays compatible.
		res.Reason = ReasonSchemaIncompatible
	default:
		res.Ready = true
	}
	return res
}
