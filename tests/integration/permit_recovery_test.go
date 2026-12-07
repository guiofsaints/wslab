//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	enumspb "go.temporal.io/api/enums/v1"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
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
			Generation int64      `json:"generation"`
			BlockedAt  *time.Time `json:"blockedAt"`
			Required   string     `json:"requiredResolution"`
			Engine     string     `json:"engineStatus"`
		} `json:"machine"`
		Retirement struct {
			ObservedOn string                           `json:"observedOn"`
			Facts      []customerservice.RetirementFact `json:"facts"`
		} `json:"retirement"`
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
		ev.Machine.BlockedAt == nil || ev.Retirement.ObservedOn != "operator_host" || len(ev.Retirement.Facts) != 1 ||
		ev.Retirement.Facts[0].Process != a.ready.Process || !ev.Retirement.Facts[0].Retired ||
		ev.Retirement.Facts[0].Source != "proc_fixture" || ev.Retirement.Facts[0].ObservedAt == nil ||
		!ev.Retirement.Facts[0].ObservedAt.After(*ev.Machine.BlockedAt) {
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

	// A retirement observation older than the block proves nothing.
	o, err = f.recovery(eng).ResolvePermit(ctx, temporaladapter.PermitRequest{ExecutionID: e1, Generation: f.permitGen(t, e1),
		Resolution: "known_completion", Note: "replayed retirement observation", Actor: "it-operator"},
		staleRetirement{at: time.Now().Add(-time.Hour)})
	refused(t, "stale retirement observation", o, err, "retirement_observed_before_block")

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
		"wrong generation, wrong resolution, simulated completion, retirement observed before the block), known completion after the " +
		"owner exited, identical repeat " +
		"accepted, different repeat refused, retired-without-send with the unconfirmed owner fenced (0 sends)")
}

// RDV2-WS-P05-CORRECTIONS F01/F04: 00006 and 00007 on retained rows. A
// live attempt reserved before 00006 has no recorded dispatch identity: the
// procedure refuses to treat it as unsent or to name a process for it
// (dispatch_untracked). After 00007 an attempt is tracked only when the
// current runtime says so: a worker built before 00006 that still runs
// during the upgrade inserts untracked attempts. Down and Up of 00006-00008
// keep that classification.
func TestDispatchMigrationOnRetainedRows(t *testing.T) {
	model := &fakeLive{}
	f := newJourneyAs(t, through(t, "00006"), envMain, liveTune(model))
	f.bindLive(t)
	ctx := context.Background()
	// At schema 5 the corrected code cannot reserve an attempt at all (it
	// records the dispatch flag) and calls nothing. The attempt in flight
	// during the upgrade is reserved with the statement of the P05 runtime
	// (2428e3a), by the runtime principal: a P05 worker that reserved it
	// before 00006 was applied.
	e := f.request(t, web(itOpA), 1300, "reserved before 00006", past()).ExecutionID
	ref := f.ref(t, e)
	if _, err := f.svc.PrepareProposal(ctx, ref); err == nil || model.calls.Load() != 0 {
		t.Fatalf("dispatch on schema 5: %v, %d calls", err, model.calls.Load())
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO rdv2_customer_service.attempts
		(environment_id, tenant_id, execution_id, kind, ordinal, step, owner_token, state, reserved_output_tokens, reserved_at, deadline,
		 reserved_input_units)
		SELECT environment_id, tenant_id, execution_id, 'model', 1, steps + 1, $2, 'reserved', 512, clock_timestamp(),
		  least(clock_timestamp() + interval '30 seconds', preparation_deadline), 1000
		FROM rdv2_customer_service.executions WHERE execution_id = $1`, e, uuidN(1301)); err != nil {
		t.Fatalf("P05 reservation at schema 5: %v", err)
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
	migrate("5 -> latest")
	if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND NOT dispatch_tracked
		AND dispatch_process IS NULL`, e); n != 1 {
		t.Fatalf("retained attempts untracked: %d of 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'rdv2_customer_service'
		AND table_name = 'attempts' AND column_name = 'dispatch_tracked' AND column_default = 'false'`); n != 1 {
		t.Fatal("an attempt inserted without the flag (a pre-00006 worker) must be untracked")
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
	check("after 00006 and 00007")
	f.superExec(t, downOf(t, "00008_untrack_schema6_reservations.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 8`)
	f.superExec(t, downOf(t, "00007_dispatch_identity_guards.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 7`)
	f.superExec(t, downOf(t, "00006_dispatch_identity_and_permit_evidence.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 6`)
	migrate("8, 7 and 6 down, then up")
	check("after 00006 and 00007 down and up")
	if f.permit(t, e) != "uncertain" {
		t.Fatal("the legacy permit stays blocked")
	}
}

// Owner review of PR #10 (F01/F04 reopened): while the schema is at 6
// (00006 applied, 00007 not yet), the default of dispatch_tracked is true.
// A P05 worker (2428e3a) omits the column, so its reservation reads as
// tracked, and its dispatch confirmation is a read that records nothing:
// the attempt shows no confirmed dispatch although that worker may be
// paused right before transport. The upgrade must leave such an attempt
// untracked, so no resolution (above all retired_without_send) can release
// the permit, and a current worker holding a reservation of that era is
// fenced at confirmation.
func TestOldWorkerReservationAtSchema6(t *testing.T) {
	model := &fakeLive{}
	f := newJourneyAs(t, through(t, "00007"), envMain, liveTune(model))
	f.bindLive(t)
	ctx := context.Background()
	store := postgres.Followups{Pool: f.pool}
	e := f.request(t, web(itOpA), 1500, "reserved by a P05 worker at schema 6", past()).ExecutionID
	ref := f.ref(t, e)
	if _, err := store.StartPreparation(ctx, ref); err != nil || f.permit(t, e) != "held" {
		t.Fatalf("admission at schema 6: %v, permit %s", err, f.permit(t, e))
	}
	// A reservation of the corrected runtime, not yet confirmed, then one
	// with the P05 reservation statement, by the runtime principal: no
	// dispatch_tracked column. A P05 confirmation records nothing.
	cur, err := store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "model", Owner: uuidN(1501), OutputUnits: 512})
	if err != nil {
		t.Fatalf("current reservation at schema 6: %v", err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO rdv2_customer_service.attempts
		(environment_id, tenant_id, execution_id, kind, ordinal, step, owner_token, state, reserved_output_tokens, reserved_at, deadline,
		 reserved_input_units)
		SELECT environment_id, tenant_id, execution_id, 'model', $3, steps + 1, $2, 'reserved', 512, clock_timestamp(),
		  least(clock_timestamp() + interval '30 seconds', preparation_deadline), 1000
		FROM rdv2_customer_service.executions WHERE execution_id = $1`, e, uuidN(1502), cur.Ordinal+1); err != nil {
		t.Fatalf("P05 reservation at schema 6: %v", err)
	}
	// A third P05 attempt whose outcome became unknown at schema 6 (P05
	// fenced a superseded reservation this way). Retained data has such
	// rows, and the guard of 00003 refuses any update of a non-reserved
	// attempt.
	if _, err := f.pool.Exec(ctx, `INSERT INTO rdv2_customer_service.attempts
		(environment_id, tenant_id, execution_id, kind, ordinal, step, owner_token, state, reserved_output_tokens, reserved_at, deadline,
		 reserved_input_units)
		SELECT environment_id, tenant_id, execution_id, 'model', $3, steps + 2, $2, 'reserved', 512, clock_timestamp(),
		  least(clock_timestamp() + interval '30 seconds', preparation_deadline), 1000
		FROM rdv2_customer_service.executions WHERE execution_id = $1`, e, uuidN(1503), cur.Ordinal+2); err != nil {
		t.Fatalf("second P05 reservation at schema 6: %v", err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE rdv2_customer_service.attempts SET state = 'unknown', completed_at = clock_timestamp(),
		outcome_code = 'superseded' WHERE execution_id = $1 AND kind = 'model' AND ordinal = $2`, e, cur.Ordinal+2); err != nil {
		t.Fatalf("P05 unknown outcome at schema 6: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND dispatch_tracked
		AND dispatch_process IS NULL`, e); n != 3 {
		t.Fatalf("precondition: at schema 6 the three attempts read as tracked and unconfirmed, got %d", n)
	}
	migrate := func(step string) {
		t.Helper()
		if res, err := database.Migrate(ctx, migrateCfg(f.pg, f.db, envMain)); err != nil || res.Version != expected(t) {
			t.Fatalf("%s: %+v %v", step, res, err)
		}
	}
	migrate("6 -> latest")
	if n := f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND NOT dispatch_tracked
		AND dispatch_process IS NULL`, e); n != 3 {
		t.Fatalf("attempts of the schema-6 era left tracked: %d of 3 untracked", n)
	}
	self, err := procid.Current()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmDispatch(ctx, ref, cur, self.String()); !errors.Is(err, domain.ErrDispatchFenced) {
		t.Fatalf("a worker holding a schema-6 reservation must be fenced at confirmation: %v", err)
	}
	if _, err := f.svc.RecordFailure(ctx, ref, domain.ErrorPreparationFailed); err != nil {
		t.Fatal(err)
	}
	if f.permit(t, e) != "uncertain" {
		t.Fatalf("permit %s", f.permit(t, e))
	}
	eng := &fixtureEngine{}
	f.bindRun(t, eng, e, enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	for _, res := range []string{"retired_without_send", "provider_evidence", "known_completion"} {
		o, err := f.resolve(t, eng, e, res, "fixture:schema6")
		refused(t, "schema-6 reservation "+res, o, err, "dispatch_untracked")
	}
	if f.permit(t, e) != "uncertain" || model.calls.Load() != 0 {
		t.Fatalf("permit %s, %d model calls", f.permit(t, e), model.calls.Load())
	}
}

// Review of 00006 (RDV2-WS-P05-CORRECTIONS): the database itself refuses a
// dispatch identity written at insert, takes the confirmation time from its
// own clock (a back-dated time cannot satisfy the "restarted after the
// confirmation" rule), refuses a confirmation after the deadline or a
// second one, and never releases a held permit while a model attempt of its
// execution has an unknown outcome. Each probe runs in a rolled-back
// transaction of the runtime principal unless stated otherwise.
func TestDispatchGuards(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	e := f.request(t, web(itOpA), 1400, "dispatch guards", past()).ExecutionID
	ref := f.ref(t, e)
	store := postgres.Followups{Pool: f.pool}
	if _, err := store.StartPreparation(ctx, ref); err != nil {
		t.Fatal(err)
	}
	a, err := store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "model", Owner: uuidN(1401), OutputUnits: 512})
	if err != nil {
		t.Fatal(err)
	}
	if f.count(t, `SELECT count(*) FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND kind = 'model'
		AND ordinal = $2 AND dispatch_tracked AND dispatch_process IS NULL`, e, a.Ordinal) != 1 {
		t.Fatal("the current runtime reserves tracked, unconfirmed attempts")
	}
	probe := func(name, want string, check func(pgx.Tx) error) {
		t.Helper()
		tx, err := f.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		err = check(tx)
		if want == "" && err != nil || want != "" && (err == nil || !isCode(err, "42501") || !strings.Contains(err.Error(), want)) {
			t.Fatalf("%s: %v (want %q)", name, err, want)
		}
	}
	const insert = `INSERT INTO rdv2_customer_service.attempts (environment_id, tenant_id, execution_id, kind, ordinal, step, owner_token,
		state, reserved_output_tokens, reserved_at, deadline, reserved_input_units%s)
		SELECT environment_id, tenant_id, execution_id, 'tool', 1, 2, owner_token, 'reserved', 0, reserved_at, deadline, 0%s
		FROM rdv2_customer_service.attempts WHERE execution_id = $1 AND kind = 'model' RETURNING dispatch_tracked`
	probe("identity at insert", "recorded only at confirmation", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, fmt.Sprintf(insert, ", dispatch_tracked, dispatch_process, dispatch_confirmed_at",
			", true, '0123456789ab/1/1', clock_timestamp()"), e)
		return err
	})
	probe("insert without the flag", "", func(tx pgx.Tx) error {
		var tracked bool
		if err := tx.QueryRow(ctx, fmt.Sprintf(insert, "", ""), e).Scan(&tracked); err != nil || tracked {
			return fmt.Errorf("tracked=%v: %w", tracked, err)
		}
		return nil
	})
	confirm := `UPDATE rdv2_customer_service.attempts SET dispatch_process = $3, dispatch_confirmed_at = '2000-01-01T00:00:00Z'
		WHERE execution_id = $1 AND kind = 'model' AND ordinal = $2 RETURNING dispatch_confirmed_at > reserved_at`
	probe("back-dated confirmation", "", func(tx pgx.Tx) error {
		var clocked bool
		if err := tx.QueryRow(ctx, confirm, e, a.Ordinal, "0123456789ab/1/1").Scan(&clocked); err != nil || !clocked {
			return fmt.Errorf("confirmation time not taken from the database clock (%v): %w", clocked, err)
		}
		return nil
	})
	probe("second confirmation", "written once", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, confirm, e, a.Ordinal, "0123456789ab/1/1"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, confirm, e, a.Ordinal, "0123456789ab/2/2")
		return err
	})
	// Test-only: move the persisted deadline into the past (superuser).
	f.superExec(t, `UPDATE rdv2_customer_service.attempts SET deadline = clock_timestamp() - interval '1 second'
		WHERE execution_id = $1 AND kind = 'model'`, e)
	probe("confirmation after the deadline", "before the attempt deadline", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, confirm, e, a.Ordinal, "0123456789ab/1/1")
		return err
	})

	// A held permit of a terminal execution with an unknown model outcome
	// (a state the runtime never writes: settlePermit makes it uncertain).
	model := &fakeLive{}
	lf := newJourneyAs(t, migrations.FS, envMain, liveTune(model))
	lf.bindLive(t)
	model.unknown.Store(true)
	u := lf.request(t, web(itOpA), 1410, "unknown outcome", past()).ExecutionID
	if r, err := lf.svc.PrepareProposal(ctx, lf.ref(t, u)); err != nil || r.State != domain.StateFailed || lf.permit(t, u) != "uncertain" {
		t.Fatalf("unknown outcome: %+v %v permit %s", r, err, lf.permit(t, u))
	}
	lf.superExec(t, `UPDATE rdv2_customer_service.live_permits SET state = 'held', blocked_at = NULL WHERE execution_id = $1`, u)
	if _, err := lf.pool.Exec(ctx, `UPDATE rdv2_customer_service.live_permits SET state = 'released', released_at = clock_timestamp()
		WHERE execution_id = $1`, u); !isCode(err, "42501") || !strings.Contains(err.Error(), "resolved only through uncertain") {
		t.Fatalf("held permit released over an unknown outcome: %v", err)
	}
}
