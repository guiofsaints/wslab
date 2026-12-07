//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
)

// RDV2-WS-P05-CORRECTIONS F02 (P05-A09): two claimant OS processes (distinct
// PIDs, independent pools and database sessions) drive the activity
// operations of FollowupWorkflow@1 in its order (prepare, resolve the
// decision, complete at the due time) on the real admission and dispatch
// path. Exactly one execution is admitted; competitors send nothing while
// the model call is in flight, while the proposal awaits approval and after
// a valid approval while the future due time has not come. After the
// terminal transition the permit is released once, a later admission
// succeeds, the effect exists once and replays are idempotent.
//
// The engine's durable timer is not involved: the due time is the stored
// database instant that CompleteFollowup enforces (the P04 workflow suite
// covers the engine timer). No business row is written by the test.
func TestClaimantProcessesThroughDueAt(t *testing.T) {
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(&fakeLive{}))
	f.bindLive(t)
	ctx := context.Background()
	srv := newCountingServer(t)
	a := startClaimant(t, f, "A", srv)
	b := startClaimant(t, f, "B", srv)
	if a.ready.PID == b.ready.PID || a.ready.Backend == b.ready.Backend || a.ready.Process == b.ready.Process {
		t.Fatalf("claimants share a process or a session: %+v %+v", a.ready, b.ready)
	}
	var sessions int
	if err := f.admin.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_stat_activity WHERE pid = ANY($1)`,
		[]int{a.ready.Backend, b.ready.Backend}).Scan(&sessions); err != nil || sessions != 2 {
		t.Fatalf("independent database sessions: %d %v", sessions, err)
	}
	t.Logf("claimants: A pid %d %s backend %d; B pid %d %s backend %d", a.ready.PID, a.ready.Process, a.ready.Backend,
		b.ready.PID, b.ready.Process, b.ready.Backend)

	// Two executions, one claim each, at the same time: exactly one is
	// admitted (it reaches the transport barrier), the other is refused.
	due := time.Now().Add(45 * time.Second).UTC().Truncate(time.Second)
	e1 := f.request(t, web(itOpA), 1000, "claimant one", due.Format(time.RFC3339)).ExecutionID
	e2 := f.request(t, web(itOpA), 1001, "claimant two", due.Format(time.RFC3339)).ExecutionID
	a.send(t, claimOp{Op: "prepare", ID: "a-e1", Ref: f.ref(t, e1), Hold: true})
	b.send(t, claimOp{Op: "prepare", ID: "b-e2", Ref: f.ref(t, e2), Hold: true})
	var w, l *claimant
	var we, le, wop, lop string
	first := func(c *claimant) (claimEvent, bool) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if len(c.pending) == 0 {
			return claimEvent{}, false
		}
		return c.pending[0], true
	}
	deadline := time.After(time2m)
	for w == nil {
		ea, oka := first(a)
		eb, okb := first(b)
		switch {
		case oka && okb && ea.Event == "barrier" && eb.Event == "result":
			w, l, we, le, wop, lop = a, b, e1, e2, "a-e1", "b-e2"
		case oka && okb && eb.Event == "barrier" && ea.Event == "result":
			w, l, we, le, wop, lop = b, a, e2, e1, "b-e2", "a-e1"
		case oka && okb:
			t.Fatalf("both or neither admitted: A %+v B %+v", ea, eb)
		default:
			select {
			case <-a.notify:
			case <-b.notify:
			case <-deadline:
				t.Fatal("no admission outcome")
			}
		}
	}
	wreq, winstr := 1000, "claimant one"
	if we == e2 {
		wreq, winstr = 1001, "claimant two"
	}
	w.await(t, "barrier", wop, time2m)
	if r := l.await(t, "result", lop, time2m); r.State != domain.StateFailed {
		t.Fatalf("loser: %+v", r)
	}
	f.denied(t, le, "live_busy")
	if srv.total() != 0 {
		t.Fatalf("sends while the winner is at its barrier: %d", srv.total())
	}
	t.Logf("winner %s (execution %s), loser %s refused live_busy", w.name, we, l.name)

	req := 1010
	competitor := func(step string) {
		t.Helper()
		req++
		e := f.request(t, web(itOpA), req, "competitor "+step, past()).ExecutionID
		if r := l.do(t, claimOp{Op: "prepare", ID: "l-" + e, Ref: f.ref(t, e)}); r.Err != "" {
			t.Fatalf("%s: %s", step, r.Err)
		}
		f.denied(t, e, "live_busy")
		if n := srv.sends(l.name); n != 0 {
			t.Fatalf("%s: competitor sent %d request(s)", step, n)
		}
		if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.live_permits WHERE state <> 'released'`); n != 1 {
			t.Fatalf("%s: %d active permits", step, n)
		}
	}
	// 1. The model operation is in progress.
	competitor("model call in flight")
	w.send(t, claimOp{Op: "release"})
	if r := w.await(t, "result", wop, time2m); r.State != domain.StateAwaitingApproval {
		t.Fatalf("winner preparation: %+v", r)
	}
	// 2. Awaiting approval.
	competitor("awaiting approval")
	if _, err := f.decide(web(itOpA), we, 1, "approve", 1100); err != nil {
		t.Fatal(err)
	}
	wref := f.ref(t, we)
	if r := w.do(t, claimOp{Op: "resolve", ID: "w-resolve", Ref: wref}); r.State != domain.StateScheduled {
		t.Fatalf("approval: %+v", r)
	}
	// 3. Approved, waiting for the future due time: no effect yet.
	competitor("approved, before the due time")
	for _, c := range []*claimant{w, l} {
		if r := c.do(t, claimOp{Op: "complete", ID: c.name + "-early", Ref: wref}); r.Outcome != "pending" || r.Followup != "" {
			t.Fatalf("%s completion before the due time: %+v", c.name, r)
		}
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.followups WHERE execution_id = $1`, we) != 0 {
		t.Fatal("effect before the due time")
	}

	// Wait for the stored due time on the database clock (time, not order).
	for {
		var reached bool
		if err := f.admin.QueryRow(ctx, `SELECT clock_timestamp() >= due_at FROM rdv2_customer_service.executions WHERE execution_id = $1`,
			we).Scan(&reached); err != nil {
			t.Fatal(err)
		}
		if reached {
			break
		}
		time.Sleep(time.Second)
	}

	r := w.do(t, claimOp{Op: "complete", ID: "w-complete", Ref: wref})
	if r.State != domain.StateSucceeded || r.Followup == "" {
		t.Fatalf("completion: %+v", r)
	}
	// Replays from both processes: the same effect, no second one.
	for _, c := range []*claimant{l, w} {
		if rr := c.do(t, claimOp{Op: "complete", ID: c.name + "-replay", Ref: wref}); rr.State != domain.StateSucceeded || rr.Followup != r.Followup {
			t.Fatalf("%s replay: %+v", c.name, rr)
		}
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.followups WHERE execution_id = $1`, we) != 1 {
		t.Fatal("exactly one effect")
	}
	if f.permit(t, we) != "released" || f.count(t, `SELECT count(*) FROM rdv2_customer_service.execution_events
		WHERE execution_id = $1 AND action = 'live.permit.released'`, we) != 1 {
		t.Fatal("one permit release at the terminal transition")
	}
	if again := f.request(t, web(itOpA), wreq, winstr, due.Format(time.RFC3339)); again.ExecutionID != we {
		t.Fatalf("request replay: %s != %s", again.ExecutionID, we)
	}

	// A later admission succeeds, in the former loser.
	e3 := f.request(t, web(itOpA), 1020, "later admission", past()).ExecutionID
	if rr := l.do(t, claimOp{Op: "prepare", ID: "l-e3", Ref: f.ref(t, e3)}); rr.State != domain.StateAwaitingApproval {
		t.Fatalf("later admission: %+v", rr)
	}
	if srv.sends(w.name) != 1 || srv.sends(l.name) != 1 || srv.total() != 2 {
		t.Fatalf("sends: winner %d loser %d total %d", srv.sends(w.name), srv.sends(l.name), srv.total())
	}
	t.Logf("P05-A09/F02 one admitted execution across two OS processes through the model call, approval wait and due-time wait; "+
		"competitors sent 0 requests; one release, one effect %s, idempotent replays, then one later admission", r.Followup)
}
