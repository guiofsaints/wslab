// Package outbox delivers the transactional outbox (integration.outbox) of
// one environment with leased, fenced claims (RDV2-WS-P04, ADR-0006 A2).
//
// PostgreSQL owns the command, its attempts and its terminal status. A
// dispatcher claims due rows with FOR UPDATE SKIP LOCKED, receives a lease
// (owner token, generation, expiry on the database clock), delivers without
// holding a transaction, and acknowledges only while its exact lease is
// still current. A lease that expired before delivery is not used; an
// acknowledgment from a stale or expired owner changes nothing. Delivery is
// therefore at-least-once, and every consumer must be idempotent.
//
// Every claim spends one attempt before the send, so a send whose outcome is
// unknown (crash, expired lease, lost acknowledgment) is never refunded and
// a command that keeps failing becomes dead after MaxAttempts claims.
package outbox

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Profile is the bounded delivery profile.
type Profile struct {
	Lease       time.Duration // lease length on the database clock
	Poll        time.Duration // idle polling interval
	RPCTimeout  time.Duration // one delivery call
	MaxAttempts int           // attempts before the command is dead
	BaseBackoff time.Duration // first retry delay, doubled per attempt
	MaxBackoff  time.Duration // retry delay ceiling
	Batch       int           // commands claimed per poll
}

// DefaultProfile is the P04 local profile.
var DefaultProfile = Profile{Lease: 30 * time.Second, Poll: time.Second, RPCTimeout: 5 * time.Second,
	MaxAttempts: 10, BaseBackoff: time.Second, MaxBackoff: 30 * time.Second, Batch: 4}

// Command is one claimed outbox row with its lease.
type Command struct {
	ID, EnvironmentID, TenantID, ExecutionID, Kind, DedupKey string
	Payload                                                  []byte
	Attempts                                                 int
	Owner                                                    string
	Generation                                               int64
	LeaseUntil                                               time.Time
	// Exhausted: every allowed attempt was already spent before this claim
	// (the last one ended without an acknowledgment); it is not sent again.
	Exhausted bool
}

// ErrLeaseLost reports an acknowledgment from a stale or expired lease.
var ErrLeaseLost = errors.New("outbox lease lost")

// ErrSettled is returned by an OnDead handler that verified the command
// already took effect (for example a workflow start the engine accepted
// while its acknowledgment was lost): Dead records it delivered, not dead.
var ErrSettled = errors.New("outbox command already took effect")

// Permanent marks a delivery failure that retries cannot fix (for example a
// payload that does not match the environment): the command becomes dead.
type Permanent struct{ Err error }

func (p Permanent) Error() string { return "permanent: " + p.Err.Error() }
func (p Permanent) Unwrap() error { return p.Err }

// Store is the environment-scoped outbox persistence.
type Store struct {
	Pool          *pgxpool.Pool
	EnvironmentID string
	Profile       Profile
}

const cols = `o.id::text, o.environment_id, o.tenant_id::text, o.execution_id::text, o.kind, o.dedup_key, o.payload::text, o.attempts,
	o.lease_owner::text, o.lease_generation, o.lease_until`

func scan(row pgx.Row) (Command, error) {
	var c Command
	var payload string
	err := row.Scan(&c.ID, &c.EnvironmentID, &c.TenantID, &c.ExecutionID, &c.Kind, &c.DedupKey, &payload, &c.Attempts,
		&c.Owner, &c.Generation, &c.LeaseUntil, &c.Exhausted)
	c.Payload = []byte(payload)
	return c, err
}

// Claim leases up to limit due commands of this environment: pending rows
// whose retry time has come and in-flight rows whose lease expired. Each
// claim increments the generation, so an earlier owner's acknowledgment is
// fenced out, and spends one attempt; a row whose attempts were already
// exhausted is claimed only to be made dead.
func (s Store) Claim(ctx context.Context, owner string, limit int) ([]Command, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE integration.outbox o SET status = 'inflight', lease_owner = $2::uuid,
			lease_generation = o.lease_generation + 1, lease_until = clock_timestamp() + make_interval(secs => $3),
			attempts = least(o.attempts + 1, $5)
		FROM (SELECT id, attempts AS before FROM integration.outbox
			WHERE environment_id = $1 AND available_at <= clock_timestamp()
			  AND (status = 'pending' OR (status = 'inflight' AND lease_until <= clock_timestamp()))
			ORDER BY available_at, created_at LIMIT $4 FOR UPDATE SKIP LOCKED) d
		WHERE o.id = d.id
		RETURNING `+cols+`, d.before >= $5`, s.EnvironmentID, owner, s.Profile.Lease.Seconds(), limit, s.Profile.MaxAttempts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Command
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LeaseValid reports whether c's exact lease is still current on the
// database clock with at least margin left: a dispatcher never knowingly
// sends under an expired lease.
func (s Store) LeaseValid(ctx context.Context, c Command, margin time.Duration) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM integration.outbox WHERE id = $1 AND environment_id = $2
		AND status = 'inflight' AND lease_owner = $3::uuid AND lease_generation = $4
		AND lease_until > clock_timestamp() + make_interval(secs => $5))`,
		c.ID, s.EnvironmentID, c.Owner, c.Generation, margin.Seconds()).Scan(&ok)
	return ok, err
}

// fenced is the WHERE clause shared by acknowledgments.
const fenced = `id = $1 AND environment_id = $2 AND status = 'inflight' AND lease_owner = $3::uuid
	AND lease_generation = $4 AND lease_until > clock_timestamp()`

// Delivered acknowledges a successful delivery under the current lease.
func (s Store) Delivered(ctx context.Context, c Command) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE integration.outbox SET status = 'delivered', delivered_at = clock_timestamp(),
		lease_owner = NULL, lease_until = NULL, last_error_code = NULL WHERE `+fenced,
		c.ID, s.EnvironmentID, c.Owner, c.Generation)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrLeaseLost
	}
	return nil
}

// Failed records a failed attempt under the current lease: the command is
// rescheduled with bounded exponential backoff, or becomes dead when its
// attempts are exhausted or the failure is permanent. It reports dead. A
// dead command whose business outcome must be recorded goes through Dead.
func (s Store) Failed(ctx context.Context, c Command, code string, permanent bool) (bool, error) {
	dead := permanent || c.Attempts >= s.Profile.MaxAttempts
	status := "pending"
	if dead {
		status = "dead"
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE integration.outbox SET status = $5, lease_owner = NULL, lease_until = NULL,
		available_at = clock_timestamp() + make_interval(secs => $6), last_error_code = $7 WHERE `+fenced,
		c.ID, s.EnvironmentID, c.Owner, c.Generation, status, s.Profile.Backoff(c.Attempts).Seconds(), code)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, ErrLeaseLost
	}
	return dead, nil
}

// Dead makes the command dead after record (the safe business outcome) has
// succeeded, or delivered when record returns ErrSettled, while this owner
// holds the row: the lease is checked and the row locked first, so no other
// dispatcher can reclaim, send or acknowledge it while record runs, and a
// lost lease means record never runs. If record fails otherwise, nothing
// changes and the command is retried after the lease expires.
func (s Store) Dead(ctx context.Context, c Command, code string, record func(context.Context) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after commit
	var held bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM integration.outbox WHERE `+fenced+` FOR UPDATE)`,
		c.ID, s.EnvironmentID, c.Owner, c.Generation).Scan(&held); err != nil {
		return err
	}
	if !held {
		return ErrLeaseLost
	}
	rctx, cancel := context.WithTimeout(ctx, s.Profile.RPCTimeout)
	err = record(rctx)
	cancel()
	settled := errors.Is(err, ErrSettled)
	if err != nil && !settled {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE integration.outbox SET status = CASE WHEN $6 THEN 'delivered' ELSE 'dead' END,
		delivered_at = CASE WHEN $6 THEN clock_timestamp() END, lease_owner = NULL, lease_until = NULL,
		last_error_code = $5 WHERE id = $1 AND environment_id = $2 AND lease_owner = $3::uuid AND lease_generation = $4`,
		c.ID, s.EnvironmentID, c.Owner, c.Generation, code, settled); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Backoff is the delay after the given attempt count: base doubled per
// attempt, capped.
func (p Profile) Backoff(attempts int) time.Duration {
	d := p.BaseBackoff
	for i := 1; i < attempts && d < p.MaxBackoff; i++ {
		d *= 2
	}
	return min(d, p.MaxBackoff)
}

// Backlog counts this environment's pending+inflight and dead commands.
func (s Store) Backlog(ctx context.Context) (open, dead int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status IN ('pending', 'inflight')),
		count(*) FILTER (WHERE status = 'dead') FROM integration.outbox WHERE environment_id = $1`, s.EnvironmentID).Scan(&open, &dead)
	return open, dead, err
}

// Deliverer sends one command to its consumer. Returning Permanent makes the
// command dead at once; any other error is retried with backoff.
type Deliverer interface {
	Deliver(ctx context.Context, c Command) error
}

// Dispatcher runs the claim/deliver/acknowledge loop.
type Dispatcher struct {
	Store   Store
	Deliver Deliverer
	// OnDead runs while the dead command's row is held under its lease (for
	// example to record a safe business failure). If it fails, the command
	// stays leased and is retried after its lease expires.
	OnDead func(ctx context.Context, c Command) error
	Logger *slog.Logger
	// Owner is this process's lease token (a random UUID by default).
	Owner string
}

// NewOwner returns a random lease owner token (UUIDv4 text).
func NewOwner() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Run polls until ctx ends.
func (d Dispatcher) Run(ctx context.Context) error {
	if d.Owner == "" {
		d.Owner = NewOwner()
	}
	t := time.NewTicker(d.Store.Profile.Poll)
	defer t.Stop()
	for {
		n, err := d.Once(ctx)
		if err != nil && ctx.Err() == nil {
			d.Logger.WarnContext(ctx, "outbox poll failed", "error_kind", errorKind(err))
		}
		if n > 0 {
			continue // drain without waiting while work is due
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}

// Once claims one batch and processes it; it returns the number claimed.
func (d Dispatcher) Once(ctx context.Context) (int, error) {
	cmds, err := d.Store.Claim(ctx, d.Owner, d.Store.Profile.Batch)
	if err != nil {
		return 0, err
	}
	for _, c := range cmds {
		d.process(ctx, c)
	}
	return len(cmds), nil
}

func (d Dispatcher) process(ctx context.Context, c Command) {
	ctx, sp := startDelivery(ctx, c)
	defer sp.End()
	log := d.Logger.With("outbox_id", c.ID, "kind", c.Kind, "execution_id", c.ExecutionID, "attempt", c.Attempts)
	if c.Exhausted {
		d.fail(ctx, log, c, "attempts_exhausted", true)
		return
	}
	// Never knowingly send under an expired lease: require room for a full call.
	if ok, err := d.Store.LeaseValid(ctx, c, d.Store.Profile.RPCTimeout); err != nil || !ok {
		record(ctx, c.Kind, "lease_skipped")
		log.WarnContext(ctx, "outbox lease not usable; skipped", "lease_valid", ok)
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, d.Store.Profile.RPCTimeout)
	started := time.Now()
	err := d.Deliver.Deliver(callCtx, c)
	cancel()
	deliveryS.Record(ctx, time.Since(started).Seconds())
	if err == nil {
		if err := d.Store.Delivered(ctx, c); err != nil {
			record(ctx, c.Kind, "ack_rejected")
			log.WarnContext(ctx, "outbox acknowledgment rejected", "error_kind", errorKind(err))
			return
		}
		record(ctx, c.Kind, "delivered")
		log.InfoContext(ctx, "outbox delivered")
		return
	}
	var perm Permanent
	permanent := errors.As(err, &perm)
	code := "delivery_failed"
	if permanent {
		code = "delivery_rejected"
	}
	d.fail(ctx, log, c, code, permanent)
}

// fail reschedules the command or, when it is dead, records the safe
// business outcome (OnDead) and the dead status under the held row.
func (d Dispatcher) fail(ctx context.Context, log *slog.Logger, c Command, code string, permanent bool) {
	if (permanent || c.Attempts >= d.Store.Profile.MaxAttempts) && d.OnDead != nil {
		settled := false
		if err := d.Store.Dead(ctx, c, code, func(ctx context.Context) error {
			err := d.OnDead(ctx, c)
			settled = errors.Is(err, ErrSettled)
			return err
		}); err != nil {
			log.WarnContext(ctx, "outbox dead handling failed; retried after lease expiry", "error_kind", errorKind(err))
			return
		}
		if settled {
			record(ctx, c.Kind, "settled")
			log.InfoContext(ctx, "outbox delivered", "settled", true, "code", code)
			return
		}
		record(ctx, c.Kind, "dead")
		log.WarnContext(ctx, "outbox delivery failed", "dead", true, "code", code)
		return
	}
	dead, err := d.Store.Failed(ctx, c, code, permanent)
	if err != nil {
		record(ctx, c.Kind, "ack_rejected")
		log.WarnContext(ctx, "outbox failure acknowledgment rejected", "error_kind", errorKind(err))
		return
	}
	result := "retry"
	if dead {
		result = "dead"
	}
	record(ctx, c.Kind, result)
	log.WarnContext(ctx, "outbox delivery failed", "dead", dead, "code", code)
}

func errorKind(err error) string {
	switch {
	case errors.Is(err, ErrLeaseLost):
		return "lease_lost"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "dependency"
	}
}
