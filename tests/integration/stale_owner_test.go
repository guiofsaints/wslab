//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"

	enumspb "go.temporal.io/api/enums/v1"

	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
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
	// The final local authorization recorded exactly this OS process.
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1
		AND kind = 'model' AND dispatch_process = $2 AND dispatch_confirmed_at IS NOT NULL`, e1, a.ready.Process) != 1 {
		t.Fatalf("dispatch identity of owner A (%s) not recorded", a.ready.Process)
	}
	if id, err := procid.Parse(a.ready.Process); err != nil || id.PID != a.ready.PID {
		t.Fatalf("owner A identity %q does not name pid %d: %v", a.ready.Process, a.ready.PID, err)
	}

	resumed := false
	noCompetition := func(step string) {
		t.Helper()
		if n := srv.total() - srv.sends("A"); n != 0 {
			t.Fatalf("%s: %d competing request(s) reached the server while owner A (pid %d) can still send", step, n, a.ready.PID)
		}
		if !resumed && srv.sends("A") != 0 {
			t.Fatalf("%s: owner A sent before its barrier was released", step)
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
	// The operator procedure with an engine run that is already closed, so
	// only the dispatch evidence decides.
	eng := &fixtureEngine{}
	f.bindRun(t, eng, e1, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	release := func(step string) {
		t.Helper()
		for _, res := range []string{"provider_evidence", "known_completion", "retired_without_send"} {
			o, err := f.resolve(t, eng, e1, res, "fixture:counting-server/no-evidence")
			if o.Outcome != "refused" || !errors.Is(err, temporaladapter.ErrRefused) {
				t.Errorf("%s: %s was not refused while owner A (pid %d) can still send: %+v %v", step, res, a.ready.PID, o, err)
			}
			if f.permit(t, e1) == "uncertain" && o.Finding != "dispatch_not_retired" && o.Finding != "execution_open" {
				t.Errorf("%s: %s refused for %q, want the live dispatch process", step, res, o.Finding)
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
	later, err := f.recovery(eng).ResolvePermit(ctx, temporaladapter.PermitRequest{ExecutionID: e1, Generation: f.permitGen(t, e1) + 1,
		Resolution: "provider_evidence", EvidenceRef: "fixture:later-generation", Note: "later permit generation", Actor: "it-operator"},
		procRetirement{})
	refused(t, "later generation", later, err, "generation_mismatch")
	release("terminal row and later generation")

	// 4. Resume A: at most its original request is sent.
	resumed = true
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
	// A response that did arrive is the truthful late observation; the owner
	// is still alive, so the permit stays blocked.
	if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.usage_events WHERE execution_id = $1 AND attempt_kind = 'model'
		AND observation = 'late' AND quantity_source = 'provider_reported'`, e1); n != srv.sends("A") {
		t.Fatalf("late observations %d for %d sent request(s)", n, srv.sends("A"))
	}
	release("after the owner resumed")
	t.Logf("P05-A10/F01 owner A (pid %d, process %s) held its confirmed request at the transport barrier; takeover, admission, "+
		"premature release, deadline expiry, a dropped database session, the terminal row and a later generation produced no competing "+
		"request and no release", a.ready.PID, a.ready.Process)
}
