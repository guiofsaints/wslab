package cloud

// Desired state of ephemeral environments (RDV2-WS-P08, ADR-0015 A5): the
// engine renders an environment with the trusted renderer of main and
// commits the result to an operator-written state branch; the environment's
// Argo CD Application follows exactly that commit. Branch code never writes
// this branch; it only supplies the published, scanned images the render
// pins. Commits only move the branch forward; history is never rewritten.

import "regexp"

// StateRepo publishes rendered desired state.
type StateRepo interface {
	// Publish writes path (relative, under environments/) with data and
	// returns the commit that holds it (unchanged content keeps the commit).
	Publish(path string, data []byte, message string) (string, error)
	// Remove deletes path and returns the commit without it.
	Remove(path, message string) (string, error)
}

// StateBranch is the branch the engine writes.
const StateBranch = "rdv2-env-state"

var statePath = regexp.MustCompile(`^environments/(pv|stg)-[a-z0-9-]+/manifest\.yaml$|^environments/(pv|stg)-[a-z0-9-]+$`)
