//go:build integration

package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

// RDV2-WS-P04-CORRECTIONS T02 (F02, F06): operator recovery selects its
// target by exact execution ID inside the trusted environment, whatever its
// position in the bounded open listing; the listing includes executions
// whose start was delivered without a run binding; terminal executions are
// found by ID but never listed as open.
func TestRecoveryLookupIsExactAndScoped(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	store := postgres.Followups{Pool: f.pool}
	var ids []string
	for i := range 3 {
		ids = append(ids, f.request(t, web(itOpA), 90+i, fmt.Sprintf("Synthetic recovery probe %d", i), past()).ExecutionID)
	}

	// The target sits past a one-row page, yet the exact lookup finds it.
	page, err := store.OpenExecutions(ctx, journeyEnv, 1)
	if err != nil || len(page) != 1 || page[0].ExecutionID != ids[0] {
		t.Fatalf("first page: %+v %v", page, err)
	}
	r, err := store.FindForRecovery(ctx, journeyEnv, ids[2])
	if err != nil || r.ExecutionID != ids[2] || r.State != domain.StateRequested || r.WorkflowRunID != "" || r.StartCommand != "pending" {
		t.Fatalf("exact lookup: %+v %v", r, err)
	}
	// Fetching limit+1 lets a caller disclose truncation.
	if all, err := store.OpenExecutions(ctx, journeyEnv, 4); err != nil || len(all) != 3 {
		t.Fatalf("open listing: %d %v", len(all), err)
	}

	// Another environment, a malformed ID and an unknown ID are all absent.
	for _, c := range []struct{ env, id string }{{"local-it-b", ids[2]}, {journeyEnv, "not-a-uuid"}, {journeyEnv, uuidN(999)}} {
		if _, err := store.FindForRecovery(ctx, c.env, c.id); !errors.Is(err, domain.ErrExecutionNotFound) {
			t.Fatalf("lookup %s/%s: %v", c.env, c.id, err)
		}
	}
	if o, err := store.OpenExecutions(ctx, "local-it-b", 10); err != nil || len(o) != 0 {
		t.Fatalf("foreign listing: %d %v", len(o), err)
	}

	// A delivered start without a run binding (the F02 shape) is still open.
	f.superExec(t, `UPDATE integration.outbox SET status = 'delivered', attempts = 1, delivered_at = clock_timestamp()
		WHERE execution_id = $1`, ids[1])
	r, err = store.FindForRecovery(ctx, journeyEnv, ids[1])
	if err != nil || r.StartCommand != "delivered" || r.WorkflowRunID != "" {
		t.Fatalf("unbound delivered start: %+v %v", r, err)
	}

	// A terminal execution is found by ID and left out of the open listing.
	if st, err := f.svc.RecordFailure(ctx, f.ref(t, ids[0]), domain.ErrorWorkflowFinalizationFailed); err != nil || st.State != domain.StateFailed {
		t.Fatalf("fail: %+v %v", st, err)
	}
	r, err = store.FindForRecovery(ctx, journeyEnv, ids[0])
	if err != nil || r.State != domain.StateFailed || r.ErrorCode != domain.ErrorWorkflowFinalizationFailed {
		t.Fatalf("terminal lookup: %+v %v", r, err)
	}
	open, err := store.OpenExecutions(ctx, journeyEnv, 10)
	if err != nil || len(open) != 2 {
		t.Fatalf("open after failure: %d %v", len(open), err)
	}
	for _, o := range open {
		if o.ExecutionID == ids[0] {
			t.Fatal("terminal execution listed as open")
		}
	}
}

// RDV2-WS-P04-CORRECTIONS T02 (lease/dead-letter audit): when the dead
// handler verifies that the command already took effect (an accepted start
// whose acknowledgment was lost), the command is recorded delivered, never
// dead; a handler that cannot verify yet leaves the row for a later claim.
func TestOutboxDeadHandlerSettlesAcceptedCommand(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	prof := outbox.Profile{Lease: time.Second, Poll: 100 * time.Millisecond, RPCTimeout: 500 * time.Millisecond,
		MaxAttempts: 1, BaseBackoff: 100 * time.Millisecond, MaxBackoff: 100 * time.Millisecond, Batch: 4}
	store := outbox.Store{Pool: f.pool, EnvironmentID: journeyEnv, Profile: prof}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	acc := f.request(t, web(itOpA), 95, "Synthetic settle probe", past())
	row := func() (status string, attempts int, delivered bool) {
		t.Helper()
		if err := f.admin.QueryRow(ctx, `SELECT status, attempts, delivered_at IS NOT NULL FROM integration.outbox
			WHERE execution_id = $1`, acc.ExecutionID).Scan(&status, &attempts, &delivered); err != nil {
			t.Fatal(err)
		}
		return
	}
	failing := &recordingDeliverer{err: errors.New("acknowledgment lost")}

	// The engine cannot be consulted yet: nothing changes, the row stays held
	// until its lease expires.
	unverified := outbox.Dispatcher{Store: store, Deliver: failing, Logger: quiet, Owner: outbox.NewOwner(),
		OnDead: func(context.Context, outbox.Command) error { return errors.New("engine unavailable") }}
	if n, err := unverified.Once(ctx); err != nil || n != 1 {
		t.Fatalf("first claim: %d %v", n, err)
	}
	if st, att, _ := row(); st != "inflight" || att != 1 {
		t.Fatalf("unverified dead handling changed the row: %s %d", st, att)
	}

	// After the lease expires the exhausted command is claimed only for the
	// dead handler, which now verifies the accepted start: delivered.
	time.Sleep(prof.Lease + 200*time.Millisecond)
	settling := outbox.Dispatcher{Store: store, Deliver: failing, Logger: quiet, Owner: outbox.NewOwner(),
		OnDead: func(context.Context, outbox.Command) error { return outbox.ErrSettled }}
	if n, err := settling.Once(ctx); err != nil || n != 1 {
		t.Fatalf("exhausted claim: %d %v", n, err)
	}
	if st, att, delivered := row(); st != "delivered" || att != 1 || !delivered || failing.n() != 1 {
		t.Fatalf("settled command: %s attempts=%d delivered_at=%v sends=%d", st, att, delivered, failing.n())
	}
	if open, dead, err := store.Backlog(ctx); err != nil || open != 0 || dead != 0 {
		t.Fatalf("backlog open=%d dead=%d %v", open, dead, err)
	}
}
