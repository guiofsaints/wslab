// Package readiness defines the port between inbound adapters (HTTP health
// endpoints) and the adapters that can tell whether this process may serve
// traffic. It carries no driver types, so an inbound adapter never imports a
// database adapter.
package readiness

import "context"

// Reason is a safe, stable readiness failure reason exposed on the wire.
type Reason string

// Readiness failure reasons; they mirror NotReadyProblem.reason in the
// OpenAPI contract.
const (
	ReasonDatabaseUnavailable Reason = "database_unavailable"
	ReasonSchemaAbsent        Reason = "schema_absent"
	ReasonSchemaIncompatible  Reason = "schema_incompatible"
	ReasonOwnershipMissing    Reason = "ownership_missing"
	ReasonOwnershipMismatch   Reason = "ownership_mismatch"
)

// Result is the outcome of one probe. Err is internal diagnostics only and
// must never be returned to clients.
type Result struct {
	Ready           bool
	Reason          Reason
	ObservedVersion int64
	ExpectedVersion int64
	Err             error
}

// Checker is implemented by adapters that can answer readiness.
type Checker interface {
	Check(ctx context.Context) Result
}
