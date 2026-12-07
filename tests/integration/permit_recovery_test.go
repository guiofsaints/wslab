//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"syscall"
	"testing"

	enumspb "go.temporal.io/api/enums/v1"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
)

// RDV2-WS-P05-CORRECTIONS F01 step 5 and F04: the permit-recovery
// procedure on deterministic fixtures. Owners are claimant OS processes;
// the engine is the fixture engine; retirement is read from /proc. The
// provider evidence of these fixtures is labelled `fixture:` and comes from
// the counting server: it is simulated evidence, accepted here only because
// the procedure records it as unverified operator input.

// attemptSnapshot is what a resolution must preserve.
type attemptSnapshot struct {
	reservedIn, reservedOut, execIn, execOut int
	deadline, reservedAt                     string
	usage                                    int
}

func (f journeyFx) attemptSnapshot(t *testing.T, execID string) attemptSnapshot {
	t.Helper()
	var s attemptSnapshot
	if err := f.admin.QueryRow(context.Background(), `SELECT a.reserved_input_units, a.reserved_output_tokens, e.input_units_reserved,
		e.output_tokens_reserved, a.deadline::text, a.reserved_at::text,
		(SELECT count(*) FROM rdv2_customer_service.usage_events u WHERE u.execution_id = a.execution_id AND u.attempt_kind = 'model')
		FROM rdv2_customer_service.attempts a JOIN rdv2_customer_service.executions e ON e.execution_id = a.execution_id
		WHERE a.execution_id = $1 AND a.kind = 'model' AND a.ordinal = 1`, execID).
		Scan(&s.reservedIn, &s.reservedOut, &s.execIn, &s.execOut, &s.deadline, &s.reservedAt, &s.usage); err != nil {
		t.Fatal(err)
	}
	return s
}

// holdAndTakeOver leaves execID failed with an uncertain permit while
// owner holds its confirmed (or, with confirm, unconfirmed) attempt.
func holdAndTakeOver(t *testing.T, f journeyFx, owner, other *claimant, execID string, beforeConfirm bool) {
	t.Helper()
	ref := f.ref(t, execID)
	if beforeConfirm {
		owner.send(t, claimOp{Op: "prepare", ID: "hold-" + execID, Ref: ref, HoldConfirm: true})
		owner.await(t, "confirm-barrier", "hold-"+execID, time2m)
	} else {
		owner.send(t, claimOp{Op: "prepare", ID: "hold-" + execID, Ref: ref, Hold: true})
		owner.await(t, "barrier", "hold-"+execID, time2m)
	}
	r := other.do(t, claimOp{Op: "prepare", ID: "takeover-" + execID, Ref: ref})
	if r.Err != "" || r.State != domain.StateFailed || f.permit(t, execID) != "uncertain" {
		t.Fatalf("takeover of %s: %+v permit %s", execID, r, f.permit(t, execID))
	}
}

// F01 step 5: retirement plus completion evidence come before replacement
// work; the spent reservations, the unknown usage and the original
// deadline are preserved.
func TestStaleOwnerRecovery(t *testing.T) {
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(&fakeLive{}))
	f.bindLive(t)
	srv := newCountingServer(t)
	a := startClaimant(t, f, "A", srv)
	b := startClaimant(t, f, "B", srv)
	eng := &fixtureEngine{}
	e1 := f.request(t, web(itOpA), 800, "recovery after a confirmed dispatch", past()).ExecutionID
	holdAndTakeOver(t, f, a, b, e1, false)
	f.bindRun(t, eng, e1, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	before := f.attemptSnapshot(t, e1)

	// A is alive at the barrier: no resolution, whatever its evidence.
	o, err := f.resolve(t, eng, e1, "provider_evidence", "fixture:counting-server/requests-from-A=0")
	refused(t, "owner alive", o, err, "dispatch_not_retired")

	// A is killed before sending: retired, but a send may have happened
	// from the procedure's point of view and no completion is recorded.
	a.kill(t)
	if srv.total() != 0 {
		t.Fatalf("a killed owner sent %d request(s)", srv.total())
	}
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "no recorded completion", o, err, "resolution_requires_provider_evidence")
	o, err = f.resolve(t, eng, e1, "provider_evidence", "")
	refused(t, "provider evidence without a reference", o, err, "evidence_ref_required")
	if f.permit(t, e1) != "uncertain" {
		t.Fatal("a refused resolution changed the permit")
	}

	o, err = f.resolve(t, eng, e1, "provider_evidence", "fixture:counting-server/requests-from-A=0")
	if err != nil || o.Outcome != "released" || o.Required != "provider_evidence" {
		t.Fatalf("resolution: %+v %v", o, err)
	}
	after := f.attemptSnapshot(t, e1)
	if after.reservedIn != before.reservedIn || after.reservedOut != before.reservedOut || after.execIn != before.execIn ||
		after.execOut != before.execOut || after.deadline != before.deadline || after.reservedAt != before.reservedAt {
		t.Fatalf("resolution changed the reservation: %+v -> %+v", before, after)
	}
	if after.usage != before.usage+1 || f.count(t, `SELECT count(*) FROM rdv2_customer_service.usage_events WHERE execution_id = $1
		AND attempt_kind = 'model' AND observation = 'completed' AND outcome = 'unknown' AND quantity_source = 'not_reported'
		AND cost_status = 'unknown'`, e1) != 1 {
		t.Fatalf("the fenced attempt must add exactly one unknown completed observation (usage %d -> %d)", before.usage, after.usage)
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND kind = 'model' AND state = 'unknown'`,
		e1) != 1 {
		t.Fatal("the unresolved attempt must stay unknown")
	}
	var ev struct {
		Machine struct {
			Generation int64  `json:"generation"`
			Required   string `json:"requiredResolution"`
			Engine     string `json:"engineStatus"`
			Retirement []customerservice.RetirementFact
		} `json:"machine"`
		Operator struct {
			EvidenceRef string `json:"evidenceRef"`
			Verified    bool   `json:"verified"`
		} `json:"operator"`
	}
	var raw []byte
	var resolution, by string
	if err := f.admin.QueryRow(context.Background(), `SELECT resolution, resolved_by, resolution_evidence::text
		FROM rdv2_customer_service.live_permits WHERE execution_id = $1`, e1).Scan(&resolution, &by, &raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		t.Fatal(err)
	}
	if resolution != "provider_evidence" || by != "it-operator" || ev.Operator.Verified || ev.Operator.EvidenceRef == "" ||
		ev.Machine.Required != "provider_evidence" || ev.Machine.Engine != "WORKFLOW_EXECUTION_STATUS_COMPLETED" ||
		len(ev.Machine.Retirement) != 1 || ev.Machine.Retirement[0].Process != a.ready.Process || !ev.Machine.Retirement[0].Retired ||
		ev.Machine.Retirement[0].Source != "proc_fixture" {
		t.Fatalf("resolution evidence: %s", raw)
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.execution_events WHERE execution_id = $1
		AND action = 'live.permit.resolved' AND actor_kind = 'operator' AND actor_subject = 'it-operator'`, e1) != 1 {
		t.Fatal("one attributable resolution event")
	}

	// Only now is replacement work admitted, and it sends.
	e2 := f.request(t, web(itOpA), 801, "replacement after recovery", past()).ExecutionID
	if r := b.do(t, claimOp{Op: "prepare", ID: "b-e2", Ref: f.ref(t, e2)}); r.Err != "" || r.State != domain.StateAwaitingApproval {
		t.Fatalf("replacement: %+v", r)
	}
	if srv.sends("B") != 1 || srv.total() != 1 {
		t.Fatalf("replacement sends: B %d total %d", srv.sends("B"), srv.total())
	}
	t.Logf("P05-A10/F01 recovery: owner A (%s) retired (killed at the barrier, 0 sends), provider evidence recorded as unverified "+
		"operator input, reservations %d/%d and deadline %s kept, attempt unknown; then one replacement request", a.ready.Process,
		after.reservedIn, after.reservedOut, after.deadline)
}

// F04: refusal and positive cases of the procedure; idempotent repeat and
// rejected repeat; a reservation that was never confirmed for dispatch.
func TestPermitRecoveryProcedure(t *testing.T) {
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(&fakeLive{}))
	f.bindLive(t)
	ctx := context.Background()
	srv := newCountingServer(t)
	a := startClaimant(t, f, "A", srv)
	b := startClaimant(t, f, "B", srv)
	eng := &fixtureEngine{}

	// A held permit (awaiting approval) is never resolved by the procedure.
	e0 := f.request(t, web(itOpA), 900, "held permit", past()).ExecutionID
	if r := b.do(t, claimOp{Op: "prepare", ID: "b-e0", Ref: f.ref(t, e0)}); r.State != domain.StateAwaitingApproval {
		t.Fatalf("held: %+v", r)
	}
	f.bindRun(t, eng, e0, enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	o, err := f.resolve(t, eng, e0, "known_completion", "")
	refused(t, "held permit", o, err, "permit_not_uncertain")
	if _, err := f.decide(web(itOpA), e0, 1, "reject", 901); err != nil {
		t.Fatal(err)
	}
	if r := b.do(t, claimOp{Op: "resolve", ID: "b-e0r", Ref: f.ref(t, e0)}); r.State != domain.StateRejected || f.permit(t, e0) != "released" {
		t.Fatalf("reject: %+v permit %s", r, f.permit(t, e0))
	}

	// Known completion: A's response arrived (recorded by its owner).
	e1 := f.request(t, web(itOpA), 902, "known completion", past()).ExecutionID
	holdAndTakeOver(t, f, a, b, e1, false)
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "no engine run", o, err, "no_run")
	wid := f.bindRun(t, eng, e1, enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "engine running", o, err, "engine_open")
	eng.set(wid, enumspb.WORKFLOW_EXECUTION_STATUS_PAUSED)
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "engine paused", o, err, "engine_open")
	eng.runs[wid].hash = "sha256:foreign"
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "foreign engine run", o, err, "engine_unverified")
	eng.runs[wid].hash = f.ref(t, e1).RequestHash
	eng.set(wid, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED)

	// The owner paused (SIGSTOP) is not retired, nor running idle.
	a.signal(t, syscall.SIGSTOP)
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "owner paused", o, err, "dispatch_not_retired")
	if len(o.Dispatches) != 1 || o.Dispatches[0].Retirement != "proc_fixture:paused" {
		t.Fatalf("paused owner report: %+v", o.Dispatches)
	}
	a.signal(t, syscall.SIGCONT)
	a.send(t, claimOp{Op: "release"})
	// Its response arrives inside the deadline: the owner records the
	// attempt; publishing then finds the execution failed (stale).
	a.await(t, "result", "hold-"+e1, time2m)
	if s, _ := f.state(t, e1); s != domain.StateFailed || f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts
		WHERE execution_id = $1 AND kind = 'model' AND state = 'succeeded'`, e1) != 1 {
		t.Fatalf("resumed owner: execution %s", s)
	}
	if srv.sends("A") != 1 {
		t.Fatalf("A sent %d", srv.sends("A"))
	}
	o, err = f.resolve(t, eng, e1, "known_completion", "")
	refused(t, "owner idle", o, err, "dispatch_not_retired")
	a.send(t, claimOp{Op: "exit"})
	<-a.exited

	// Wrong environment, generation and resolution.
	foreign := f
	foreign.svc = customerservice.NewWithJourney(f.authority, nil, func() customerservice.Journey {
		j := f.journey
		j.EnvironmentID = "local-other"
		return j
	}())
	o, err = foreign.recovery(eng).ResolvePermit(ctx, temporaladapter.PermitRequest{ExecutionID: e1, Generation: f.permitGen(t, e1),
		Resolution: "known_completion", Note: "wrong environment attempt", Actor: "it-operator"}, procRetirement{})
	refused(t, "another environment", o, err, "execution_absent")
	o, err = f.recovery(eng).ResolvePermit(ctx, temporaladapter.PermitRequest{ExecutionID: e1, Generation: f.permitGen(t, e1) + 7,
		Resolution: "known_completion", Note: "wrong generation attempt", Actor: "it-operator"}, procRetirement{})
	refused(t, "wrong generation", o, err, "generation_mismatch")
	for res, finding := range map[string]string{"provider_evidence": "resolution_requires_known_completion",
		"retired_without_send": "resolution_requires_known_completion", "simulated_completion": "resolution_requires_known_completion"} {
		o, err = f.resolve(t, eng, e1, res, "fixture:counting-server/requests-from-A=1")
		refused(t, res, o, err, finding)
	}
	if f.permit(t, e1) != "uncertain" || f.count(t, `SELECT count(*) FROM rdv2_customer_service.execution_events WHERE execution_id = $1
		AND action = 'live.permit.resolved'`, e1) != 0 {
		t.Fatal("refusals changed the permit or the audit")
	}

	o, err = f.resolve(t, eng, e1, "known_completion", "")
	if err != nil || o.Outcome != "released" || len(o.Dispatches) != 1 || o.Dispatches[0].Completion != "owner_recorded" ||
		o.Dispatches[0].Retirement != "proc_fixture:exited" {
		t.Fatalf("known completion: %+v %v", o, err)
	}
	// Repeats: identical is accepted without a second release or event;
	// a different one is refused.
	if o, err = f.resolve(t, eng, e1, "known_completion", ""); err != nil || o.Outcome != "already_resolved" {
		t.Fatalf("identical repeat: %+v %v", o, err)
	}
	o, err = f.resolve(t, eng, e1, "known_completion", "fixture:another-reference")
	refused(t, "different repeat", o, err, "already_resolved_differently")
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.execution_events WHERE execution_id = $1 AND action = 'live.permit.resolved'`,
		e1) != 1 {
		t.Fatal("repeats must not add events")
	}

	// Retired without send: the attempt was reserved but never confirmed.
	// Its owner is still alive and is fenced at the confirmation.
	b2 := startClaimant(t, f, "C", srv)
	e2 := f.request(t, web(itOpA), 903, "reserved, never confirmed", past()).ExecutionID
	holdAndTakeOver(t, f, b2, b, e2, true)
	f.bindRun(t, eng, e2, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	o, err = f.resolve(t, eng, e2, "provider_evidence", "fixture:nothing-to-show")
	refused(t, "unconfirmed with provider evidence", o, err, "resolution_requires_retired_without_send")
	o, err = f.resolve(t, eng, e2, "retired_without_send", "")
	if err != nil || o.Outcome != "released" {
		t.Fatalf("retired without send: %+v %v", o, err)
	}
	b2.send(t, claimOp{Op: "release-confirm"})
	if r := b2.await(t, "result", "hold-"+e2, time2m); r.State != domain.StateFailed {
		t.Fatalf("unconfirmed owner after the release: %+v", r)
	}
	if srv.sends("C") != 0 {
		t.Fatalf("an owner fenced at the confirmation sent %d request(s)", srv.sends("C"))
	}
	t.Logf("P05-A26/F04 procedure: refusals (held permit, no run, engine running/paused/foreign, owner paused/idle, another environment, " +
		"wrong generation, wrong resolution, simulated completion), known completion after the owner exited, identical repeat " +
		"accepted, different repeat refused, retired-without-send with the unconfirmed owner fenced (0 sends)")
}

// RDV2-WS-P05-CORRECTIONS F01/F04: 00006 on retained rows. A live attempt
// reserved before 00006 has no recorded dispatch identity: the procedure
// refuses to treat it as unsent or to name a process for it
// (dispatch_untracked). Later reservations default to tracked. Down and Up
// of 00006 keep that classification.
func TestDispatchMigrationOnRetainedRows(t *testing.T) {
	model := &fakeLive{}
	f := newJourneyAs(t, through(t, "00006"), envMain, liveTune(model))
	f.bindLive(t)
	ctx := context.Background()
	// At schema 5 the corrected code cannot confirm a dispatch (no dispatch
	// columns yet): the attempt stays reserved and unconfirmed, as an
	// attempt in flight during the upgrade would.
	e := f.request(t, web(itOpA), 1300, "reserved before 00006", past()).ExecutionID
	ref := f.ref(t, e)
	if _, err := f.svc.PrepareProposal(ctx, ref); err == nil || model.calls.Load() != 0 {
		t.Fatalf("dispatch on schema 5: %v, %d calls", err, model.calls.Load())
	}
	if _, err := f.svc.RecordFailure(ctx, ref, domain.ErrorPreparationFailed); err != nil {
		t.Fatal(err)
	}
	if f.permit(t, e) != "uncertain" {
		t.Fatalf("permit %s", f.permit(t, e))
	}
	migrate := func(step string) {
		t.Helper()
		if res, err := database.Migrate(ctx, migrateCfg(f.pg, f.db, envMain)); err != nil || res.Version != expected(t) {
			t.Fatalf("%s: %+v %v", step, res, err)
		}
	}
	migrate("5 -> 6")
	if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND NOT dispatch_tracked
		AND dispatch_process IS NULL`, e); n != 2 {
		t.Fatalf("retained attempts untracked: %d of 2", n)
	}
	if n := f.count(t, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'rdv2_customer_service'
		AND table_name = 'attempts' AND column_name = 'dispatch_tracked' AND column_default = 'true'`); n != 1 {
		t.Fatal("new attempts must default to tracked")
	}
	eng := &fixtureEngine{}
	f.bindRun(t, eng, e, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	check := func(step string) {
		t.Helper()
		for _, res := range []string{"retired_without_send", "provider_evidence", "known_completion"} {
			o, err := f.resolve(t, eng, e, res, "fixture:upgrade")
			refused(t, step+" "+res, o, err, "dispatch_untracked")
		}
	}
	check("after 00006")
	f.superExec(t, downOf(t, "00006_dispatch_identity_and_permit_evidence.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 6`)
	migrate("6 down and up")
	check("after 00006 down and up")
	if f.permit(t, e) != "uncertain" {
		t.Fatal("the legacy permit stays blocked")
	}
}
