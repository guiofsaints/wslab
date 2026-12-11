//go:build integration

package integration

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	customerservice "github.com/guiofsaints/wslab/capabilities/customer-service"
	"github.com/guiofsaints/wslab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/wslab/capabilities/customer-service/domain"
	"github.com/guiofsaints/wslab/capabilities/customer-service/ports"
	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/authz"
	"github.com/guiofsaints/wslab/internal/platform/database"
	"github.com/guiofsaints/wslab/internal/platform/maestro"
	"github.com/guiofsaints/wslab/internal/platform/procid"
)

// WSLAB-P05 bounded Maestro tests on task-owned databases: the live
// permit, reservation contention, fencing and late observations, the usage
// ledger, tool denials and decision-time audit. The "live" provider here is
// a controlled fake; no request leaves the process.

var envMain = database.Identity{EnvironmentID: "main", EnvironmentKind: "main", RepositoryKey: "github:1485075807"}

const liveProvider = "vertex-followup@1"

// fakeLive is a controllable ModelProvider. block, when set, holds every
// call until closed (or the call deadline); started receives one value per
// call before blocking.
type fakeLive struct {
	calls   atomic.Int32
	unknown atomic.Bool
	block   chan struct{}
	started chan struct{}
}

func (p *fakeLive) Generate(ctx context.Context, inp maestro.ModelInput) (maestro.ModelResult, error) {
	p.calls.Add(1)
	if p.started != nil {
		p.started <- struct{}{}
	}
	if p.block != nil {
		select {
		case <-p.block:
		case <-ctx.Done():
			return maestro.ModelResult{}, &maestro.CallError{Outcome: maestro.OutcomeUnknown, Code: "timeout",
				Usage: maestro.Usage{Source: maestro.SourceNotReported}}
		}
	}
	if p.unknown.Load() {
		return maestro.ModelResult{}, &maestro.CallError{Outcome: maestro.OutcomeUnknown, Code: "timeout",
			Usage: maestro.Usage{Source: maestro.SourceNotReported}}
	}
	in, out := 100, 20
	if inp.MaxInputUnits < in {
		return maestro.ModelResult{}, maestro.ErrInputTooLarge
	}
	return maestro.ModelResult{Text: "Synthetic live follow-up.", Provider: liveProvider, RequestID: "req-it-1",
		Usage: maestro.Usage{Source: maestro.SourceProviderReported, InputUnits: &in, OutputUnits: &out}}, nil
}

func liveTune(model maestro.ModelProvider) func(*customerservice.Journey) {
	return func(j *customerservice.Journey) {
		j.ModelMode, j.ModelID, j.Provider, j.Model = domain.ModeVertex, "gemini-synthetic", liveProvider, model
		j.DispatchProcess = thisProcess
	}
}

// thisProcess is the dispatch identity of the test process itself (the
// in-process "workers"); claimant children record their own.
var thisProcess = func() string {
	id, err := procid.Current()
	if err != nil {
		return ""
	}
	return id.String()
}()

// process is a second, independent capability instance (own pool) on the
// same database: another worker process for the permit's purposes.
func (f journeyFx) process(t *testing.T, model maestro.ModelProvider) customerservice.Capability {
	t.Helper()
	conn := f.pg.RuntimeConn(f.db)
	conn.MaxConns = 8
	pool, err := database.NewPool(context.Background(), conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	j := f.journey
	j.Store = postgres.Followups{Pool: pool, ReleaseID: "it-release-b"}
	j.Model = model
	return customerservice.NewWithJourney(authz.Authority{Source: database.Memberships{Pool: pool}}, postgres.Contacts{Pool: pool}, j)
}

func (f journeyFx) bindLive(t *testing.T) {
	t.Helper()
	if _, err := f.admin.Exec(context.Background(), `INSERT INTO wslab_foundation.live_binding (repository_key, live_environment_id, registered_by)
		VALUES ('github:1485075807', 'main', 'it-operator')`); err != nil {
		t.Fatal(err)
	}
}

func (f journeyFx) state(t *testing.T, execID string) (state, code string) {
	t.Helper()
	var c *string
	if err := f.admin.QueryRow(context.Background(), `SELECT state, error_code FROM wslab_customer_service.executions WHERE execution_id = $1`,
		execID).Scan(&state, &c); err != nil {
		t.Fatal(err)
	}
	if c != nil {
		code = *c
	}
	return state, code
}

func (f journeyFx) permit(t *testing.T, execID string) string {
	t.Helper()
	var s string
	err := f.admin.QueryRow(context.Background(), `SELECT state FROM wslab_customer_service.live_permits WHERE execution_id = $1`, execID).Scan(&s)
	if err != nil {
		return "none"
	}
	return s
}

func (f journeyFx) denied(t *testing.T, execID, reason string) {
	t.Helper()
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = $1
		AND action = 'live.admission.denied' AND outcome_code = $2`, execID, reason); n != 1 {
		t.Fatalf("%s: want one live.admission.denied %s event, got %d", execID, reason, n)
	}
	if s, c := f.state(t, execID); s != domain.StateFailed || c != domain.ErrorPreparationFailed {
		t.Fatalf("%s: denied admission must fail safely, got %s/%s", execID, s, c)
	}
}

// P05-A09/A10: one study-wide live permit, held from admission through the
// terminal state, across independent processes; uncertainty blocks every
// later admission until an attributable operator resolution.
func TestLivePermitStudyWide(t *testing.T) {
	model := &fakeLive{}
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(model))
	ctx := context.Background()

	// No operator binding: live admission is refused before any call.
	acc0 := f.request(t, web(itOpA), 600, "live without binding", past())
	if _, err := f.svc.PrepareProposal(ctx, f.ref(t, acc0.ExecutionID)); err != nil {
		t.Fatal(err)
	}
	f.denied(t, acc0.ExecutionID, "live_binding_mismatch")
	if model.calls.Load() != 0 || f.count(t, `SELECT count(*) FROM wslab_customer_service.live_permits`) != 0 {
		t.Fatal("refused admission must not call the provider or create a permit")
	}
	f.bindLive(t)
	// The binding is operator-owned: the runtime cannot write or rebind it.
	if _, err := f.pool.Exec(ctx, `UPDATE wslab_foundation.live_binding SET registered_by = 'runtime'`); !isCode(err, "42501") {
		t.Fatalf("runtime rebind: %v", err)
	}

	// Process A holds the permit while its call is in flight; process B is
	// refused immediately (fail fast, no queue) and calls nothing.
	model.block, model.started = make(chan struct{}), make(chan struct{}, 8)
	acc1 := f.request(t, web(itOpA), 601, "live one", past())
	done := make(chan StepOrErr, 1)
	go func() {
		r, err := f.svc.PrepareProposal(ctx, f.ref(t, acc1.ExecutionID))
		done <- StepOrErr{r.State, err}
	}()
	<-model.started
	other := &fakeLive{}
	procB := f.process(t, other)
	acc2 := f.request(t, web(itOpA), 602, "live two", past())
	if _, err := procB.PrepareProposal(ctx, f.ref(t, acc2.ExecutionID)); err != nil {
		t.Fatal(err)
	}
	f.denied(t, acc2.ExecutionID, "live_busy")
	if other.calls.Load() != 0 {
		t.Fatal("a refused process must not call the provider")
	}
	close(model.block)
	if r := <-done; r.err != nil || r.state != domain.StateAwaitingApproval {
		t.Fatalf("live preparation: %+v", r)
	}
	model.block, model.started = nil, nil
	// Awaiting approval still holds the permit (kept through terminal state).
	acc3 := f.request(t, web(itOpA), 603, "live three", past())
	if _, err := procB.PrepareProposal(ctx, f.ref(t, acc3.ExecutionID)); err != nil {
		t.Fatal(err)
	}
	f.denied(t, acc3.ExecutionID, "live_busy")
	if f.permit(t, acc1.ExecutionID) != "held" {
		t.Fatal("permit released before the terminal state")
	}
	if _, err := f.decide(web(itOpA), acc1.ExecutionID, 1, "reject", 604); err != nil {
		t.Fatal(err)
	}
	if r, err := f.svc.ResolveDecisionOrExpire(ctx, f.ref(t, acc1.ExecutionID)); err != nil || r.State != domain.StateRejected {
		t.Fatalf("reject: %+v %v", r, err)
	}
	if f.permit(t, acc1.ExecutionID) != "released" {
		t.Fatalf("terminal execution kept permit %s", f.permit(t, acc1.ExecutionID))
	}

	// A live unknown outcome fails the execution and blocks the permit.
	model.unknown.Store(true)
	acc4 := f.request(t, web(itOpA), 605, "live unknown", past())
	ref4 := f.ref(t, acc4.ExecutionID)
	if r, err := f.svc.PrepareProposal(ctx, ref4); err != nil || r.State != domain.StateFailed {
		t.Fatalf("live unknown: %+v %v", r, err)
	}
	if f.permit(t, acc4.ExecutionID) != "uncertain" || f.count(t, `SELECT count(*) FROM wslab_customer_service.attempts
		WHERE execution_id = $1 AND kind = 'model' AND state = 'unknown'`, acc4.ExecutionID) != 1 {
		t.Fatalf("unknown outcome must block the permit, got %s", f.permit(t, acc4.ExecutionID))
	}
	if model.calls.Load() != 2 {
		t.Fatalf("unknown outcome must not be retried: %d calls", model.calls.Load())
	}
	// The usage read keeps the unknown outcome unknown (never zero).
	u, err := f.svc.GetUsage(ctx, web(itOpA), customerservice.UsageFilter{ExecutionID: acc4.ExecutionID})
	if err != nil || len(u.Totals) != 1 {
		t.Fatalf("live usage: %+v %v", u, err)
	}
	if tot := u.Totals[0]; tot.ModelMode != domain.ModeVertex || tot.UnknownOutcome != 1 || tot.UnreportedAttempts != 1 ||
		tot.Cost.Status != "unknown" || tot.Cost.KnownSubtotal != nil || tot.SucceededExecutions != 0 {
		t.Fatalf("live unknown usage: %+v", tot)
	}
	model.unknown.Store(false)
	acc5 := f.request(t, web(itOpA), 606, "blocked by uncertainty", past())
	if _, err := procB.PrepareProposal(ctx, f.ref(t, acc5.ExecutionID)); err != nil {
		t.Fatal(err)
	}
	f.denied(t, acc5.ExecutionID, "live_busy")
	// Runtime code cannot clear uncertainty without a resolution.
	if _, err := f.pool.Exec(ctx, `UPDATE wslab_customer_service.live_permits SET state = 'released', released_at = clock_timestamp()
		WHERE execution_id = $1`, acc4.ExecutionID); !isCode(err, "42501") {
		t.Fatalf("unattributed release: %v", err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE wslab_customer_service.live_permits SET state = 'held' WHERE execution_id = $1`,
		acc4.ExecutionID); !isCode(err, "42501") {
		t.Fatalf("re-arm: %v", err)
	}
	store := postgres.Followups{Pool: f.pool}
	p, err := store.LivePermit(ctx, "main", acc4.ExecutionID)
	if err != nil || p == nil || p.State != "uncertain" {
		t.Fatalf("permit read: %+v %v", p, err)
	}
	// WSLAB-P05-CORRECTIONS F04: malformed or unsupported resolutions are
	// refused before any check; simulated completion is not a resolution.
	// The positive procedure needs the dispatching process retired, which
	// the in-process "worker" never is: see TestPermitRecoveryProcedure.
	base := ports.PermitResolution{EnvironmentID: "main", ExecutionID: acc4.ExecutionID, Generation: p.Generation,
		Resolution: "provider_evidence", EvidenceRef: "fixture:synthetic-billing-export", Note: "checked synthetic billing export",
		Actor: "it-operator", EngineStatus: "WORKFLOW_EXECUTION_STATUS_COMPLETED"}
	for finding, mutate := range map[string]func(*ports.PermitResolution){
		"generation_mismatch":    func(r *ports.PermitResolution) { r.Generation++ },
		"unsupported_resolution": func(r *ports.PermitResolution) { r.Resolution = "guessed" },
		"invalid_note":           func(r *ports.PermitResolution) { r.Note = "short" },
		"invalid_operator":       func(r *ports.PermitResolution) { r.Actor = "" },
		"evidence_ref_required":  func(r *ports.PermitResolution) { r.EvidenceRef = "" },
		"invalid_evidence_ref":   func(r *ports.PermitResolution) { r.EvidenceRef = "see the console, trust me" },
		"execution_absent":       func(r *ports.PermitResolution) { r.EnvironmentID = "local-other" },
		"workflow_run_mismatch":  func(r *ports.PermitResolution) {},
	} {
		r := base
		mutate(&r)
		if _, err := store.ResolveLivePermit(ctx, r); customerservice.PermitFinding(err) != finding {
			t.Fatalf("%s: got %v", finding, err)
		}
	}
	sim := base
	sim.Resolution = "simulated_completion"
	if _, err := store.ResolveLivePermit(ctx, sim); customerservice.PermitFinding(err) != "unsupported_resolution" {
		t.Fatalf("simulated completion: %v", err)
	}
	if f.permit(t, acc4.ExecutionID) != "uncertain" {
		t.Fatal("a refused resolution changed the permit")
	}

	// Admission race on a fresh study: many executions, two processes, one winner.
	model = &fakeLive{}
	f = newJourneyAs(t, migrations.FS, envMain, liveTune(model))
	f.bindLive(t)
	model.block, model.started = make(chan struct{}), make(chan struct{}, 32)
	procC := f.process(t, model)
	var ids []string
	for i := range 10 {
		ids = append(ids, f.request(t, web(itOpA), 620+i, "race", past()).ExecutionID)
	}
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc := f.svc
			if i%2 == 1 {
				svc = procC
			}
			_, _ = svc.PrepareProposal(ctx, f.ref(t, id))
		}()
	}
	<-model.started
	time.Sleep(500 * time.Millisecond) // let every loser reach its admission
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.live_permits WHERE state <> 'released'`); n != 1 {
		t.Fatalf("active permits %d", n)
	}
	close(model.block)
	wg.Wait()
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.execution_events WHERE action = 'live.admission.denied'
		AND outcome_code = 'live_busy' AND execution_id = ANY($1::uuid[])`, ids); n != 9 {
		t.Fatalf("race losers %d", n)
	}
	if model.calls.Load() != 1 {
		t.Fatalf("race: %d provider calls (want one)", model.calls.Load())
	}
}

// StepOrErr carries a PrepareProposal result across goroutines.
type StepOrErr struct {
	state string
	err   error
}

// P05-A03: concurrent reservations for the last slot: exactly one wins;
// the counter never exceeds the bound; every reservation is in the ledger.
func TestLastSlotContention(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc := f.request(t, web(itOpA), 700, "contention", past())
	ref := f.ref(t, acc.ExecutionID)
	store := postgres.Followups{Pool: f.pool}
	if _, err := store.StartPreparation(ctx, ref); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if _, err := store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "model", Owner: uuidN(710 + i), OutputUnits: 512}); err != nil {
			t.Fatal(err)
		}
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "model", Owner: uuidN(720 + i), OutputUnits: 512})
			switch {
			case err == nil:
				wins.Add(1)
			case errors.Is(err, domain.ErrPreparationExhausted), errors.Is(err, domain.ErrStaleAttempt):
			default:
				t.Errorf("reserve: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("last slot winners %d", wins.Load())
	}
	var attempts, steps, out int
	_ = f.admin.QueryRow(ctx, `SELECT model_attempts, steps, output_tokens_reserved FROM wslab_customer_service.executions WHERE execution_id = $1`,
		acc.ExecutionID).Scan(&attempts, &steps, &out)
	if attempts != 3 || steps != 3 || out != 1536 {
		t.Fatalf("counters %d/%d/%d", attempts, steps, out)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1 AND observation = 'reserved'`,
		acc.ExecutionID); n != 3 {
		t.Fatalf("reserved observations %d", n)
	}
	if s, c := f.state(t, acc.ExecutionID); s != domain.StateFailed || c != domain.ErrorBudgetExhausted {
		t.Fatalf("exhausted state %s/%s", s, c)
	}
}

// P05-A16: the ledger is append-only for every application principal and
// deduplicated by (attempt, observation); a completed preparation has one
// reserved and one completed observation per attempt.
func TestUsageLedgerIntegrity(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, _ := f.prepared(t, 800)
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1`, acc.ExecutionID); n != 4 {
		t.Fatalf("ledger rows %d (want reserved+completed for tool and model)", n)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1 AND attempt_kind = 'model'
		AND observation = 'completed' AND quantity_source = 'synthetic' AND cost_status = 'not_applicable' AND amount_micros IS NULL`,
		acc.ExecutionID); n != 1 {
		t.Fatal("mock model observation must be synthetic with no price")
	}
	for _, q := range []string{
		`UPDATE wslab_customer_service.usage_events SET output_units = 0`,
		`DELETE FROM wslab_customer_service.usage_events`,
		`TRUNCATE wslab_customer_service.usage_events`,
	} {
		if _, err := f.pool.Exec(ctx, q); err == nil || !isCode(err, "42501") {
			t.Fatalf("runtime %q: %v", q, err)
		}
		if _, err := f.admin.Exec(ctx, q); err == nil {
			t.Fatalf("migrator %q must be rejected", q)
		}
	}
	_, err := f.pool.Exec(ctx, `INSERT INTO wslab_customer_service.usage_events (environment_id, tenant_id, execution_id, attempt_kind,
		attempt_ordinal, observation, origin, outcome, model_mode, provider, budget_version, quantity_source, cost_status)
		SELECT environment_id, tenant_id, execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode, provider,
		       budget_version, 'not_reported', cost_status
		FROM wslab_customer_service.usage_events WHERE execution_id = $1 AND attempt_kind = 'model' AND observation = 'completed'`, acc.ExecutionID)
	if !isCode(err, "23505") {
		t.Fatalf("duplicate observation: %v", err)
	}
}

// P05-A11: the trusted ToolInvoker refuses anything outside the persisted
// delegation; a revoked read authority fails preparation before any model
// reservation.
func TestToolAuthorityAtPreparation(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc := f.request(t, web(itOpA), 900, "revoked before preparation", past())
	if _, err := f.admin.Exec(ctx, `DELETE FROM wslab_tenancy.membership_actions WHERE subject_id = $1 AND action = 'contacts:read'`, itOpA); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.PrepareProposal(ctx, f.ref(t, acc.ExecutionID))
	if err != nil || r.State != domain.StateFailed || r.ErrorCode != domain.ErrorAuthorityRevoked {
		t.Fatalf("revoked tool authority: %+v %v", r, err)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.attempts WHERE execution_id = $1 AND kind = 'model'`, acc.ExecutionID); n != 0 {
		t.Fatal("no model attempt after a tool denial")
	}
}

// P05-A12/A13/A15: decision-time authority is rechecked; an authorized
// observer's refused decision is audited; a failing audit write rolls the
// decision back (state and audit commit together).
func TestDecisionAuditAndRevocation(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, ref := f.prepared(t, 1000)
	// Revoked approve: forbidden, audited as a denial, nothing decided.
	if _, err := f.admin.Exec(ctx, `DELETE FROM wslab_tenancy.membership_actions WHERE subject_id = $1 AND action = 'followups:approve'`, itOpA); err != nil {
		t.Fatal(err)
	}
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 1001); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("revoked approve: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = $1 AND action = 'decision.denied'
		AND actor_subject = $2 AND release_id = 'it-release' AND agent_definition IS NOT NULL`, acc.ExecutionID, itOpA); n != 1 {
		t.Fatalf("denial audit rows %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions WHERE execution_id = $1`, acc.ExecutionID); n != 0 {
		t.Fatal("a refused decision must not be stored")
	}
	if _, err := f.admin.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions VALUES ($1, $2, 'followups:approve')`, itTenantA, itOpA); err != nil {
		t.Fatal(err)
	}
	// Failing audit write: the decision rolls back with it.
	f.superExec(t, `CREATE FUNCTION public.it_fail_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.action = 'decision.accepted' THEN RAISE EXCEPTION 'injected audit failure'; END IF; RETURN NEW; END $$`)
	f.superExec(t, `CREATE TRIGGER it_fail_audit BEFORE INSERT ON wslab_customer_service.execution_events FOR EACH ROW EXECUTE FUNCTION public.it_fail_audit()`)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 1002); err == nil {
		t.Fatal("decision must fail when its audit event cannot be written")
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions WHERE execution_id = $1`, acc.ExecutionID) +
		f.count(t, `SELECT count(*) FROM integration.outbox WHERE execution_id = $1 AND kind = 'workflow.decision'`, acc.ExecutionID); n != 0 {
		t.Fatalf("rolled-back decision left %d rows", n)
	}
	f.superExec(t, `DROP TRIGGER it_fail_audit ON wslab_customer_service.execution_events`)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 1003); err != nil {
		t.Fatal(err)
	}
	if r, err := f.svc.ResolveDecisionOrExpire(ctx, ref); err != nil || r.Outcome != customerservice.OutcomeApproved {
		t.Fatalf("decision after repair: %+v %v", r, err)
	}
}

// through4 returns migrations 1-4 exactly as integrated.
func through4(t *testing.T) fs.FS {
	t.Helper()
	return through(t, "00005")
}

// through returns the migrations named below before, exactly as integrated.
func through(t *testing.T, before string) fs.FS {
	t.Helper()
	set := fstest.MapFS{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") || e.Name() >= before {
			continue
		}
		b, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		set[e.Name()] = &fstest.MapFile{Data: b}
	}
	return set
}

// P05-A02: 00005 applies to a database that already holds P04 rows (the
// retained path) and back-fills its ledger from stored values only; Down
// returns to the P04 schema and Up again is equivalent.
func TestMaestroMigrationOnRetainedRows(t *testing.T) {
	f := newJourneyOn(t, through4(t))
	if res, err := f.migrateAll(t); err != nil || res.Version != expected(t) {
		t.Fatalf("migrate 4->5: %+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE origin = 'migration_backfill'`); n != 0 {
		t.Fatalf("empty schema back-filled %d rows", n)
	}
	// Run a real execution at v5, then exercise Down/Up on it.
	acc, _ := f.prepared(t, 1100)
	// Down runs newest first: 00008, 00007 and 00006 (WSLAB-P05-CORRECTIONS), then 00005.
	f.superExec(t, downOf(t, "00008_untrack_schema6_reservations.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 8`)
	f.superExec(t, downOf(t, "00007_dispatch_identity_guards.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 7`)
	f.superExec(t, downOf(t, "00006_dispatch_identity_and_permit_evidence.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 6`)
	f.superExec(t, downOf(t, "00005_bounded_maestro_accounting.sql")+`; DELETE FROM public.goose_db_version WHERE version_id = 5`)
	if res, err := f.migrateAll(t); err != nil || res.Version != expected(t) {
		t.Fatalf("migrate down/up: %+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1 AND origin = 'migration_backfill'`,
		acc.ExecutionID); n != 4 {
		t.Fatalf("back-filled rows %d (want reserved+completed per attempt)", n)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.executions WHERE execution_id = $1 AND budget_version = 'followup-budget@1'`,
		acc.ExecutionID); n != 1 {
		t.Fatal("re-added rows must carry the P04 budget version")
	}
}

// downOf returns the Down section of an embedded migration.
func downOf(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(migrations.FS, name)
	if err != nil {
		t.Fatal(err)
	}
	down := string(b)
	return down[strings.Index(down, "-- +goose Down")+len("-- +goose Down"):]
}

// P05-A18: the usage read is tenant-authorized, record-scoped, bounded and
// truthful about synthetic, reserved and unknown values.
func TestUsageRead(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, _ := f.prepared(t, 1200)
	pending := f.request(t, web(itOpA), 1202, "accepted, not prepared", past())
	now := time.Now()
	from, to := now.Add(-time.Hour), now.Add(time.Hour)

	u, err := f.svc.GetUsage(ctx, web(itOpA), customerservice.UsageFilter{From: &from, To: &to})
	if err != nil || len(u.Executions) != 2 || len(u.Totals) != 1 || u.Truncated || u.TenantID != itTenantA {
		t.Fatalf("operator window: %+v %v", u, err)
	}
	tot := u.Totals[0]
	if tot.ModelMode != domain.ModeMock || tot.Executions != 2 || tot.ModelAttempts != 1 || tot.ToolAttempts != 1 ||
		tot.SyntheticOutput < 1 || tot.ReportedInput != 0 || tot.Cost.Status != "not_applicable" || tot.Cost.KnownSubtotal != nil ||
		tot.ReservedOutput != 512 || tot.ReservedInput < 256 {
		t.Fatalf("mock totals: %+v", tot)
	}
	for _, e := range u.Executions {
		if e.ExecutionID == pending.ExecutionID && len(e.Attempts) != 0 {
			t.Fatalf("an unprepared execution has no attempts: %+v", e)
		}
	}
	if u, err := f.svc.GetUsage(ctx, web(itOpA), customerservice.UsageFilter{From: &from, To: &to, Limit: 1}); err != nil ||
		len(u.Executions) != 1 || !u.Truncated || u.Executions[0].ExecutionID != acc.ExecutionID {
		t.Fatalf("bounded read: %+v %v", u, err)
	}
	// Invalid filters.
	long := from.Add(-32 * 24 * time.Hour)
	for _, bad := range []customerservice.UsageFilter{
		{},
		{ExecutionID: acc.ExecutionID, From: &from, To: &to},
		{From: &from},
		{From: &to, To: &from},
		{From: &long, To: &to},
		{ExecutionID: "not-a-uuid"},
		{ExecutionID: acc.ExecutionID, Limit: 201},
	} {
		if _, err := f.svc.GetUsage(ctx, web(itOpA), bad); !errors.Is(err, customerservice.ErrInvalidInput) {
			t.Fatalf("filter %+v: %v", bad, err)
		}
	}
	// Viewer without the action; then with it, but only assigned contacts.
	if _, err := f.svc.GetUsage(ctx, web(itViewerA), customerservice.UsageFilter{ExecutionID: acc.ExecutionID}); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("viewer without usage:read: %v", err)
	}
	if _, err := f.admin.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions VALUES ($1, $2, 'usage:read')`, itTenantA, itViewerA); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetUsage(ctx, web(itViewerA), customerservice.UsageFilter{ExecutionID: acc.ExecutionID}); !errors.Is(err, customerservice.ErrExecutionNotFound) {
		t.Fatalf("viewer on an unassigned contact: %v", err)
	}
	if u, err := f.svc.GetUsage(ctx, web(itViewerA), customerservice.UsageFilter{From: &from, To: &to}); err != nil || len(u.Executions) != 0 || len(u.Totals) != 0 {
		t.Fatalf("viewer window: %+v %v", u, err)
	}
	// Foreign tenant with the action: nothing of tenant A.
	if _, err := f.svc.GetUsage(ctx, web(itOpB), customerservice.UsageFilter{ExecutionID: acc.ExecutionID}); !errors.Is(err, customerservice.ErrExecutionNotFound) {
		t.Fatalf("foreign tenant: %v", err)
	}
	// Revocation applies to the next read.
	if _, err := f.admin.Exec(ctx, `DELETE FROM wslab_tenancy.membership_actions WHERE subject_id = $1 AND action = 'usage:read'`, itOpA); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetUsage(ctx, web(itOpA), customerservice.UsageFilter{ExecutionID: acc.ExecutionID}); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("revoked operator: %v", err)
	}
}

// P05-A17 (before reservation): with the application database unreachable
// the worker cannot reserve, so it calls nothing; after recovery the same
// execution is admitted once and calls once.
func TestDatabaseOutageBeforeReservation(t *testing.T) {
	model := &fakeLive{}
	f := newJourneyAs(t, migrations.FS, envMain, liveTune(model))
	f.bindLive(t)
	ctx := context.Background()
	acc := f.request(t, web(itOpA), 950, "outage before reservation", past())
	ref := f.ref(t, acc.ExecutionID)

	down := f.pg.RuntimeConn(f.db)
	down.Port, down.ConnectTimeout = 1, time.Second // nothing listens: an unavailable database
	pool, err := database.NewPool(ctx, down)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	j := f.journey
	j.Store = postgres.Followups{Pool: pool, ReleaseID: "it-release-down"}
	j.Model = model
	outage := customerservice.NewWithJourney(authz.Authority{Source: database.Memberships{Pool: pool}}, postgres.Contacts{Pool: pool}, j)
	for range 3 { // activity retries during the outage
		if _, err := outage.PrepareProposal(ctx, ref); err == nil {
			t.Fatal("preparation must fail while the database is unavailable")
		}
	}
	if model.calls.Load() != 0 || f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1`, acc.ExecutionID) != 0 {
		t.Fatal("no call and no ledger row may exist before a reservation")
	}
	r, err := f.svc.PrepareProposal(ctx, ref)
	if err != nil || r.State != domain.StateAwaitingApproval {
		t.Fatalf("after recovery: %+v %v", r, err)
	}
	if model.calls.Load() != 1 {
		t.Fatalf("calls after recovery %d", model.calls.Load())
	}
}

// P05-A03: the fourth tool reservation and an input or output reservation
// above its per-attempt bound are refused by the store, so no adapter is
// ever invoked for them; the execution fails with budget_exhausted and no
// attempt row exists for the refused reservation. Steps are
// model_attempts + tool_attempts (schema CHECK, at most 6), so a seventh
// step requires a fourth call of one kind and is refused the same way.
func TestToolLimitAndExcessReservation(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	store := postgres.Followups{Pool: f.pool}
	start := func(n int, label string) ports.ExecutionRef {
		acc := f.request(t, web(itOpA), n, label, past())
		ref := f.ref(t, acc.ExecutionID)
		if _, err := store.StartPreparation(ctx, ref); err != nil {
			t.Fatal(err)
		}
		return ref
	}
	refused := func(ref ports.ExecutionRef, kind string, attempts int) {
		t.Helper()
		if s, c := f.state(t, ref.ExecutionID); s != domain.StateFailed || c != domain.ErrorBudgetExhausted {
			t.Fatalf("%s: state %s/%s", ref.ExecutionID, s, c)
		}
		if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.attempts WHERE execution_id = $1 AND kind = '`+kind+`'`,
			ref.ExecutionID); n != attempts {
			t.Fatalf("%s: %s attempt rows %d, want %d", ref.ExecutionID, kind, n, attempts)
		}
	}

	tools := start(800, "tool-limit")
	for i := range 3 {
		a, err := store.ReserveAttempt(ctx, tools, ports.Reservation{Kind: "tool", Owner: uuidN(810 + i), Tool: "contacts.read"})
		if err != nil || a.Ordinal != i+1 {
			t.Fatalf("tool reserve %d: %+v %v", i, a, err)
		}
	}
	if _, err := store.ReserveAttempt(ctx, tools, ports.Reservation{Kind: "tool", Owner: uuidN(820), Tool: "contacts.read"}); !errors.Is(err, domain.ErrPreparationExhausted) {
		t.Fatalf("fourth tool attempt: %v", err)
	}
	refused(tools, "tool", 3)

	input := start(830, "input-bound")
	if _, err := store.ReserveAttempt(ctx, input, ports.Reservation{Kind: "model", Owner: uuidN(831), OutputUnits: 512,
		InputUnits: domain.MaxInputUnitsPerAttempt + 1}); !errors.Is(err, domain.ErrPreparationExhausted) {
		t.Fatalf("excess input reservation: %v", err)
	}
	refused(input, "model", 0)

	output := start(840, "output-bound")
	if _, err := store.ReserveAttempt(ctx, output, ports.Reservation{Kind: "model", Owner: uuidN(841),
		OutputUnits: domain.MaxOutputTokens + 1}); !errors.Is(err, domain.ErrPreparationExhausted) {
		t.Fatalf("excess output reservation: %v", err)
	}
	refused(output, "model", 0)
}
