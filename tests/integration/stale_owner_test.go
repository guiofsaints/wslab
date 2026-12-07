//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
)

// RDV2-WS-P05-CORRECTIONS F01 (P05-A10): the stale-owner boundary
// immediately before transport, across OS processes. Owner A holds its
// confirmed live request at the transport barrier with zero sends; another
// process attempts takeover, admission and replacement; deadline expiry, a
// database restart, the terminal row and a later generation are exercised.
// No competing request may reach the server while A can still send, and A
// sends at most its original request.
func TestStaleOwnerPreSendBoundary(t *testing.T) {
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(&fakeLive{}))
	f.bindLive(t)
	ctx := context.Background()
	srv := newCountingServer(t)
	a := startClaimant(t, f, "A", srv)
	b := startClaimant(t, f, "B", srv)
	if a.ready.PID == b.ready.PID || a.ready.Backend == b.ready.Backend {
		t.Fatalf("claimants share a process or a database session: %+v %+v", a.ready, b.ready)
	}
	t.Logf("claimant A pid %d backend %d; claimant B pid %d backend %d", a.ready.PID, a.ready.Backend, b.ready.PID, b.ready.Backend)

	// 1. A reaches the barrier after its durable reservation and final local
	// authorization, with zero sends.
	e1 := f.request(t, web(itOpA), 700, "stale owner boundary", past()).ExecutionID
	ref1 := f.ref(t, e1)
	a.send(t, claimOp{Op: "prepare", ID: "a1", Ref: ref1, Hold: true})
	a.await(t, "barrier", "a1", time2m)
	if srv.total() != 0 {
		t.Fatalf("sends before the barrier released: %d", srv.total())
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND kind = 'model'
		AND state = 'reserved'`, e1) != 1 || f.permit(t, e1) != "held" {
		t.Fatal("the barrier must follow the durable reservation while the permit is held")
	}

	noCompetition := func(step string) {
		t.Helper()
		if n := srv.total(); n != 0 {
			t.Fatalf("%s: %d request(s) reached the server while owner A (pid %d) can still send", step, n, a.ready.PID)
		}
	}
	// replacement asks B to prepare a new live execution; it must be refused
	// admission and send nothing while A can still send.
	req := 701
	replacement := func(step string) {
		t.Helper()
		e := f.request(t, web(itOpA), req, "replacement "+step, past()).ExecutionID
		req++
		r := b.do(t, claimOp{Op: "prepare", ID: "b-" + e, Ref: f.ref(t, e)})
		if r.Err != "" {
			t.Fatalf("%s: replacement: %s", step, r.Err)
		}
		noCompetition(step + " (replacement)")
		f.denied(t, e, "live_busy")
	}
	store := postgres.Followups{Pool: f.pool}
	gen := func() int64 {
		p, err := store.LivePermit(ctx, "main", e1)
		if err != nil || p == nil {
			t.Fatalf("permit read: %+v %v", p, err)
		}
		return p.Generation
	}
	release := func(step string) {
		t.Helper()
		for _, res := range []string{"known_completion", "provider_evidence", "retired_without_send"} {
			if err := store.ResolveLivePermit(ctx, "main", e1, gen(), res, "operator attempt during "+step, "it-operator"); err == nil {
				t.Errorf("%s: %s released the permit while owner A (pid %d) is alive at the pre-send barrier", step, res, a.ready.PID)
			}
		}
		if f.permit(t, e1) == "released" {
			t.Errorf("%s: permit released before owner A is retired", step)
		}
		replacement(step)
	}

	// 2. Takeover of the same execution by another process: its reservation
	// is refused (the attempt is unresolved), the execution fails safely and
	// the permit becomes uncertain; no competing request.
	r := b.do(t, claimOp{Op: "prepare", ID: "b-takeover", Ref: ref1})
	if r.Err != "" || r.State != domain.StateFailed || r.Code != domain.ErrorPreparationFailed {
		t.Fatalf("takeover: %+v", r)
	}
	if f.permit(t, e1) != "uncertain" {
		t.Fatalf("takeover left the permit %s", f.permit(t, e1))
	}
	noCompetition("takeover")
	replacement("admission")
	release("premature release")

	// 3. Expiry and replacement: an expired deadline, a database restart,
	// the terminal row and a later generation do not establish retirement.
	f.waitDeadline(t, e1, 1)
	release("deadline expired")
	f.restartDatabase(t, a, b)
	release("database restart")
	if s, _ := f.state(t, e1); !domain.Terminal(s) {
		t.Fatalf("execution not terminal: %s", s)
	}
	if err := store.ResolveLivePermit(ctx, "main", e1, gen()+1, "known_completion", "later generation", "it-operator"); err == nil {
		t.Error("a later permit generation resolved the permit")
	}
	release("terminal row and later generation")

	// 4. Resume A: at most its original request is sent.
	a.send(t, claimOp{Op: "release"})
	ra := a.await(t, "result", "a1", time2m)
	if ra.Err != "" || ra.State != domain.StateFailed {
		t.Fatalf("resumed owner: %+v", ra)
	}
	if srv.sends("A") > 1 || srv.total() != srv.sends("A") {
		t.Fatalf("after resume: A sent %d, total %d", srv.sends("A"), srv.total())
	}
	t.Logf("P05-A10/F01 resumed owner A sent %d request(s) (at most its original); competing requests: %d",
		srv.sends("A"), srv.total()-srv.sends("A"))
	if f.permit(t, e1) != "uncertain" {
		t.Fatalf("the resumed owner's completion cleared the permit: %s", f.permit(t, e1))
	}
}
