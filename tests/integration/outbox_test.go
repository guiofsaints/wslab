//go:build integration

package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

// P04-A04: scoped claim, lease expiry reclaim, no send under an expired
// lease, attempts spent per claim and never refunded, fenced (stale owner)
// acknowledgment, bounded backoff, dead results with the business record
// held under the row, and the pending+inflight backlog.

type recordingDeliverer struct {
	mu    sync.Mutex
	calls []string
	err   error
	block chan struct{}
}

func (d *recordingDeliverer) Deliver(ctx context.Context, c outbox.Command) error {
	d.mu.Lock()
	d.calls = append(d.calls, c.Owner)
	d.mu.Unlock()
	if d.block != nil {
		<-d.block
	}
	return d.err
}

func (d *recordingDeliverer) n() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.calls)
}

func TestOutboxLeaseFencingAndBudget(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	prof := outbox.Profile{Lease: 2 * time.Second, Poll: 100 * time.Millisecond, RPCTimeout: 500 * time.Millisecond,
		MaxAttempts: 3, BaseBackoff: 100 * time.Millisecond, MaxBackoff: 300 * time.Millisecond, Batch: 4}
	store := outbox.Store{Pool: f.pool, EnvironmentID: journeyEnv, Profile: prof}
	foreign := outbox.Store{Pool: f.pool, EnvironmentID: "local-it-b", Profile: prof}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	acc := f.request(t, web(itOpA), 60, "Synthetic outbox probe", past())
	row := func() (status string, attempts int, gen int64, code string) {
		t.Helper()
		if err := f.admin.QueryRow(ctx, `SELECT status, attempts, lease_generation, coalesce(last_error_code, '')
			FROM integration.outbox WHERE execution_id = $1`, acc.ExecutionID).Scan(&status, &attempts, &gen, &code); err != nil {
			t.Fatal(err)
		}
		return
	}

	// Another environment's dispatcher cannot claim this environment's row.
	if cs, err := foreign.Claim(ctx, outbox.NewOwner(), 10); err != nil || len(cs) != 0 {
		t.Fatalf("foreign claim: %d %v", len(cs), err)
	}
	if open, _, _ := store.Backlog(ctx); open != 1 {
		t.Fatalf("backlog %d, want 1 pending", open)
	}

	// A claims; the claim spends attempt 1 before any send.
	ownerA := outbox.NewOwner()
	cs, err := store.Claim(ctx, ownerA, 10)
	if err != nil || len(cs) != 1 {
		t.Fatalf("claim: %d %v", len(cs), err)
	}
	a := cs[0]
	if st, att, _, _ := row(); st != "inflight" || att != 1 || a.Attempts != 1 || a.Exhausted {
		t.Fatalf("after claim: %s attempts=%d", st, att)
	}
	if open, _, _ := store.Backlog(ctx); open != 1 {
		t.Fatal("inflight row missing from the backlog")
	}
	// A live lease is not claimable by B.
	if cs, _ := store.Claim(ctx, outbox.NewOwner(), 10); len(cs) != 0 {
		t.Fatal("claimed a row under a live lease")
	}

	// A's lease expires (A crashed mid-send): no send under it, B reclaims,
	// the attempt A spent is not refunded, and A's acknowledgment is fenced.
	time.Sleep(prof.Lease + 200*time.Millisecond)
	if ok, _ := store.LeaseValid(ctx, a, prof.RPCTimeout); ok {
		t.Fatal("expired lease reported usable")
	}
	cs, err = store.Claim(ctx, outbox.NewOwner(), 10)
	if err != nil || len(cs) != 1 {
		t.Fatalf("reclaim: %d %v", len(cs), err)
	}
	b := cs[0]
	if _, att, gen, _ := row(); att != 2 || gen != a.Generation+1 {
		t.Fatalf("reclaim: attempts=%d generation=%d", att, gen)
	}
	if err := store.Delivered(ctx, a); !errors.Is(err, outbox.ErrLeaseLost) {
		t.Fatalf("stale owner delivered: %v", err)
	}
	if _, err := store.Failed(ctx, a, "delivery_failed", false); !errors.Is(err, outbox.ErrLeaseLost) {
		t.Fatalf("stale owner failed: %v", err)
	}
	recorded := false
	if err := store.Dead(ctx, a, "delivery_rejected", func(context.Context) error { recorded = true; return nil }); !errors.Is(err, outbox.ErrLeaseLost) || recorded {
		t.Fatalf("stale owner dead: %v recorded=%v", err, recorded)
	}

	// B fails transiently: rescheduled with backoff, still counted.
	if dead, err := store.Failed(ctx, b, "delivery_failed", false); err != nil || dead {
		t.Fatalf("transient failure: dead=%v %v", dead, err)
	}
	if st, att, _, code := row(); st != "pending" || att != 2 || code != "delivery_failed" {
		t.Fatalf("after transient failure: %s %d %s", st, att, code)
	}
	if cs, _ := store.Claim(ctx, outbox.NewOwner(), 10); len(cs) != 0 {
		t.Fatal("claimed before the backoff elapsed")
	}

	// The dispatcher's last attempt fails: the business record runs while the
	// row is held, then the command is dead. A concurrent claim during the
	// record sees nothing.
	time.Sleep(prof.Backoff(2) + 100*time.Millisecond)
	del := &recordingDeliverer{err: errors.New("unavailable")}
	var concurrent int
	d := outbox.Dispatcher{Store: store, Deliver: del, Logger: quiet, Owner: outbox.NewOwner(),
		OnDead: func(ctx context.Context, c outbox.Command) error {
			cs, err := store.Claim(ctx, outbox.NewOwner(), 10)
			if err != nil {
				return err
			}
			concurrent = len(cs)
			return nil
		}}
	if n, err := d.Once(ctx); err != nil || n != 1 || del.n() != 1 {
		t.Fatalf("final attempt: claimed=%d sends=%d %v", n, del.n(), err)
	}
	if st, att, _, code := row(); st != "dead" || att != 3 || code != "delivery_failed" || concurrent != 0 {
		t.Fatalf("after final attempt: %s attempts=%d %s concurrent claims=%d", st, att, code, concurrent)
	}
	if open, dead, _ := store.Backlog(ctx); open != 0 || dead != 1 {
		t.Fatalf("backlog open=%d dead=%d", open, dead)
	}
	// Dead is final: the guard trigger refuses any change.
	if _, err := f.admin.Exec(ctx, `UPDATE integration.outbox SET status = 'pending' WHERE execution_id = $1`, acc.ExecutionID); err == nil {
		t.Fatal("a dead command was reopened")
	}

	// A command whose attempts were all spent by crashed sends is claimed
	// only to be made dead: never sent again.
	acc2 := f.request(t, web(itOpA), 61, "Synthetic outbox probe 2", past())
	f.superExec(t, `UPDATE integration.outbox SET status = 'inflight', attempts = 3, lease_owner = gen_random_uuid(),
		lease_until = clock_timestamp() - interval '1 second' WHERE execution_id = $1`, acc2.ExecutionID)
	del2 := &recordingDeliverer{}
	var deadRecorded bool
	d2 := outbox.Dispatcher{Store: store, Deliver: del2, Logger: quiet, Owner: outbox.NewOwner(),
		OnDead: func(context.Context, outbox.Command) error { deadRecorded = true; return nil }}
	if n, err := d2.Once(ctx); err != nil || n != 1 {
		t.Fatalf("exhausted claim: %d %v", n, err)
	}
	var st, code string
	var att int
	if err := f.admin.QueryRow(ctx, `SELECT status, attempts, last_error_code FROM integration.outbox WHERE execution_id = $1`,
		acc2.ExecutionID).Scan(&st, &att, &code); err != nil {
		t.Fatal(err)
	}
	if del2.n() != 0 || !deadRecorded || st != "dead" || att != 3 || code != "attempts_exhausted" {
		t.Fatalf("exhausted command: sends=%d recorded=%v %s %d %s", del2.n(), deadRecorded, st, att, code)
	}

	// Bounded backoff.
	if prof.Backoff(1) != 100*time.Millisecond || prof.Backoff(2) != 200*time.Millisecond || prof.Backoff(9) != 300*time.Millisecond {
		t.Fatal("backoff profile")
	}
}
