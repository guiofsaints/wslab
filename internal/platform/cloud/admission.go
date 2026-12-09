package cloud

import (
	"errors"
	"fmt"
	"time"
)

// The reservation ledger is the single authoritative admission record of the
// cloud study (ADR-0015). It is stored as one object whose writes are
// conditional on the generation that was read (GCS if-generation-match), so
// concurrent or retried events cannot double-book or release capacity.

// Reservation holds one slot for one environment incarnation.
type Reservation struct {
	EnvID       string    `json:"envId"`
	Kind        string    `json:"kind"` // main | preview | staging | restore
	Incarnation int       `json:"incarnation"`
	State       string    `json:"state"` // active | releasing
	Since       time.Time `json:"since"`
}

// LedgerSchema identifies the reservation ledger format.
const LedgerSchema = "rdv2.reservations/v1"

// ReservationLedger is the stored document.
type ReservationLedger struct {
	Schema       string        `json:"schema"`
	Reservations []Reservation `json:"reservations"`
}

// Decision outcomes.
var (
	ErrQueued        = errors.New("admission refused: no free slot (queue and retry)")
	ErrStale         = errors.New("rejected: another incarnation of this environment still holds a reservation")
	ErrMainProtected = errors.New("rejected: the main reservation is permanent and not reclaimable")
	ErrNotReleasable = errors.New("rejected: release requires verified cleanup of the same incarnation")
	ErrUnknownKind   = errors.New("rejected: unknown reservation kind")
)

// Reserve returns the ledger with the reservation added. Re-reserving the
// same environment incarnation is idempotent (no change, nil error).
func Reserve(l ReservationLedger, slots map[string]int, r Reservation) (ReservationLedger, bool, error) {
	limit, ok := slots[r.Kind]
	if !ok || limit <= 0 {
		return l, false, ErrUnknownKind
	}
	if r.Kind == "main" && r.EnvID != "main" || r.Kind != "main" && r.EnvID == "main" {
		return l, false, fmt.Errorf("%w: kind %s for environment %s", ErrUnknownKind, r.Kind, r.EnvID)
	}
	used := 0
	for _, x := range l.Reservations {
		if x.EnvID == r.EnvID {
			if x.Incarnation == r.Incarnation && x.Kind == r.Kind && x.State == "active" {
				return l, false, nil
			}
			return l, false, ErrStale
		}
		if x.Kind == r.Kind {
			used++
		}
	}
	if used >= limit {
		return l, false, ErrQueued
	}
	r.State = "active"
	next := ReservationLedger{Schema: LedgerSchema, Reservations: append(append([]Reservation{}, l.Reservations...), r)}
	return next, true, nil
}

// MarkReleasing fences a reservation at the start of teardown; the slot stays
// held until Release confirms verified cleanup.
func MarkReleasing(l ReservationLedger, envID string, incarnation int) (ReservationLedger, error) {
	if envID == "main" {
		return l, ErrMainProtected
	}
	next := ReservationLedger{Schema: LedgerSchema, Reservations: append([]Reservation{}, l.Reservations...)}
	for i, x := range next.Reservations {
		if x.EnvID == envID && x.Incarnation == incarnation {
			next.Reservations[i].State = "releasing"
			return next, nil
		}
	}
	return l, ErrNotReleasable
}

// Release frees a slot only for a releasing reservation of the same
// incarnation whose cleanup was verified (no residual resources).
func Release(l ReservationLedger, envID string, incarnation int, cleanupVerified bool) (ReservationLedger, error) {
	if envID == "main" {
		return l, ErrMainProtected
	}
	if !cleanupVerified {
		return l, ErrNotReleasable
	}
	next := ReservationLedger{Schema: LedgerSchema}
	found := false
	for _, x := range l.Reservations {
		if x.EnvID == envID && x.Incarnation == incarnation && x.State == "releasing" {
			found = true
			continue
		}
		next.Reservations = append(next.Reservations, x)
	}
	if !found {
		return l, ErrNotReleasable
	}
	return next, nil
}

// LedgerStore is a generation-conditional single-object store.
type LedgerStore interface {
	// Read returns the ledger and its generation (0 when absent).
	Read() (ReservationLedger, int64, error)
	// Write stores the ledger only if the stored generation still equals
	// ifGeneration; otherwise it returns ErrConflict.
	Write(l ReservationLedger, ifGeneration int64) error
}

// ErrConflict signals a concurrent write; callers re-read and re-decide.
var ErrConflict = errors.New("ledger generation changed concurrently")

// Update runs one read-decide-conditional-write cycle with a finite retry
// bound on generation conflicts.
func Update(s LedgerStore, decide func(ReservationLedger) (ReservationLedger, bool, error)) error {
	for attempt := 0; attempt < 5; attempt++ {
		l, gen, err := s.Read()
		if err != nil {
			return err
		}
		next, changed, err := decide(l)
		if err != nil || !changed {
			return err
		}
		switch err := s.Write(next, gen); {
		case err == nil:
			return nil
		case errors.Is(err, ErrConflict):
			continue
		default:
			return err
		}
	}
	return fmt.Errorf("%w: gave up after 5 attempts", ErrConflict)
}
