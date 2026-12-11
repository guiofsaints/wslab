//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	followupassistant "github.com/guiofsaints/wslab/agents/followup-assistant"
	customerservice "github.com/guiofsaints/wslab/capabilities/customer-service"
	"github.com/guiofsaints/wslab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/wslab/capabilities/customer-service/domain"
	"github.com/guiofsaints/wslab/capabilities/customer-service/ports"
	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/authz"
	"github.com/guiofsaints/wslab/internal/platform/database"
	"github.com/guiofsaints/wslab/internal/platform/maestro"
	"github.com/guiofsaints/wslab/internal/platform/testsupport/pgtest"
)

// WSLAB-P04 durable application tests on task-owned PostgreSQL databases.
// They need no workflow engine: business persistence and policy must be
// correct on their own (T02/T03 gates).

const (
	itWeb      = "wslab-web-it"
	itMCP      = "wslab-mcp-cli-it"
	journeyEnv = "local-it-a"
)

var journeyBound = []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive, authz.ActionFollowupsRequest,
	authz.ActionExecutionsRead, authz.ActionFollowupsApprove, authz.ActionUsageRead}

type journeyFx struct {
	pg        pgtest.Env
	db        string
	pool      *pgxpool.Pool
	admin     *pgxpool.Pool
	svc       customerservice.Capability
	env       string
	journey   customerservice.Journey
	authority authz.Authority
}

func newJourney(t *testing.T) journeyFx {
	t.Helper()
	return newJourneyOn(t, migrations.FS)
}

// newJourneyOn is newJourney on the given migration set.
func newJourneyOn(t *testing.T, set fs.FS) journeyFx {
	t.Helper()
	return newJourneyAs(t, set, envA, nil)
}

// newJourneyAs is newJourneyOn for a database owned by owner; tune adjusts
// the journey configuration (model provider, mode, barrier) before use.
func newJourneyAs(t *testing.T, set fs.FS, owner database.Identity, tune func(*customerservice.Journey)) journeyFx {
	t.Helper()
	pg, db, pool, _ := authzFixtureAs(t, 8, set, owner)
	ctx := context.Background()
	admin, err := database.NewPool(ctx, pg.MigratorConn(db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	for _, q := range []string{
		`INSERT INTO wslab_tenancy.membership_actions VALUES
			('` + itTenantA + `', '` + itOpA + `', 'followups:request'), ('` + itTenantA + `', '` + itOpA + `', 'executions:read'),
			('` + itTenantA + `', '` + itOpA + `', 'followups:approve'),
			('` + itTenantA + `', '` + itViewerA + `', 'executions:read'), ('` + itTenantA + `', '` + itViewerA + `', 'followups:request'),
			('` + itTenantB + `', '` + itOpB + `', 'followups:request'), ('` + itTenantB + `', '` + itOpB + `', 'executions:read'),
			('` + itTenantB + `', '` + itOpB + `', 'followups:approve')`,
	} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatalf("journey fixture: %v", err)
		}
	}
	// usage:read exists from 00005 on; older migration sets lack it.
	var v5 bool
	if err := admin.QueryRow(ctx, `SELECT to_regclass('wslab_customer_service.usage_events') IS NOT NULL`).Scan(&v5); err != nil {
		t.Fatal(err)
	}
	if v5 {
		if _, err := admin.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions VALUES
			('`+itTenantA+`', '`+itOpA+`', 'usage:read'), ('`+itTenantB+`', '`+itOpB+`', 'usage:read')`); err != nil {
			t.Fatalf("usage fixture: %v", err)
		}
	}
	def, err := followupassistant.Load()
	if err != nil {
		t.Fatal(err)
	}
	authority := authz.Authority{Source: database.Memberships{Pool: pool}}
	j := customerservice.Journey{
		Store: postgres.Followups{Pool: pool, ReleaseID: "it-release"}, EnvironmentID: owner.EnvironmentID, ApproverClientID: itWeb,
		AgentDefinition: def.Ref(), PromptVersion: def.PromptVersion, Provider: def.Provider, WorkflowVersion: def.Workflow,
		Model: maestro.Deterministic{}, Prompt: followupassistant.Prompt(),
	}
	if tune != nil {
		tune(&j)
	}
	svc := customerservice.NewWithJourney(authority, postgres.Contacts{Pool: pool}, j)
	return journeyFx{pg: pg, db: db, pool: pool, admin: admin, svc: svc, env: owner.EnvironmentID, journey: j, authority: authority}
}

func web(subject string) authz.AuthContext {
	return authz.NewAuthContext(subject, itWeb, "", journeyBound)
}
func mcpCaller(subject string) authz.AuthContext {
	return authz.NewAuthContext(subject, itMCP, "", journeyBound)
}

func uuidN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func (f journeyFx) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.admin.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", q, err)
	}
	return n
}

// superExec runs q as the local superuser with triggers disabled
// (session_replication_role = replica): a test-only way to move persisted
// deadlines into the past without waiting. It is unavailable to every
// application principal.
func (f journeyFx) superExec(t *testing.T, q string, args ...any) {
	t.Helper()
	ctx := context.Background()
	c := f.pg.Superuser(ctx, t, f.db)
	defer func() { _ = c.Close(ctx) }()
	if _, err := c.Exec(ctx, `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, q, args...); err != nil {
		t.Fatalf("superuser exec: %v", err)
	}
}

func (f journeyFx) request(t *testing.T, a authz.AuthContext, req int, instruction, due string) customerservice.ExecutionAccepted {
	t.Helper()
	acc, err := f.svc.RequestFollowup(context.Background(), a, customerservice.FollowupRequest{
		ContactID: itContactA2, Instruction: instruction, DueAt: due, RequestID: uuidN(req)})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return acc
}

func (f journeyFx) ref(t *testing.T, executionID string) ports.ExecutionRef {
	t.Helper()
	r := ports.ExecutionRef{EnvironmentID: f.env, ExecutionID: executionID}
	if err := f.admin.QueryRow(context.Background(), `SELECT tenant_id::text, subject_id, request_hash FROM wslab_customer_service.executions
		WHERE execution_id = $1`, executionID).Scan(&r.TenantID, &r.SubjectID, &r.RequestHash); err != nil {
		t.Fatal(err)
	}
	return r
}

func past() string { return time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) }

func (f journeyFx) prepared(t *testing.T, req int) (customerservice.ExecutionAccepted, ports.ExecutionRef) {
	t.Helper()
	acc := f.request(t, web(itOpA), req, "Call back about the synthetic order", past())
	ref := f.ref(t, acc.ExecutionID)
	r, err := f.svc.PrepareProposal(context.Background(), ref)
	if err != nil || r.State != domain.StateAwaitingApproval || r.Revision != 1 {
		t.Fatalf("prepare: %+v %v", r, err)
	}
	return acc, ref
}

func isCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// P04-A03: a fault before commit leaves neither execution nor outbox; exact
// replays (sequential and concurrent, equivalent offsets) return one
// execution and one start command; changed content or another subject
// conflicts; another tenant has its own namespace.
func TestRequestAtomicityAndIdempotency(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	// Test-only fault: the outbox insert fails inside the acceptance transaction.
	f.superExec(t, `CREATE FUNCTION public.it_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$`)
	f.superExec(t, `CREATE TRIGGER it_fail BEFORE INSERT ON integration.outbox FOR EACH ROW EXECUTE FUNCTION public.it_fail()`)
	_, err := f.svc.RequestFollowup(ctx, web(itOpA), customerservice.FollowupRequest{ContactID: itContactA2,
		Instruction: "x", DueAt: past(), RequestID: uuidN(1)})
	if err == nil {
		t.Fatal("injected outbox failure must fail the request")
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.executions`) + f.count(t, `SELECT count(*) FROM wslab_customer_service.commands`) +
		f.count(t, `SELECT count(*) FROM integration.outbox`); n != 0 {
		t.Fatalf("rollback left %d rows", n)
	}
	f.superExec(t, `DROP TRIGGER it_fail ON integration.outbox`)

	due := "2026-12-06T12:00:00.123456-03:00"
	first := f.request(t, web(itOpA), 2, "Olá — synthetic ✓", due)
	// Equivalent offset, MCP adapter, same subject: same execution.
	same := f.request(t, mcpCaller(itOpA), 2, "Olá — synthetic ✓", "2026-12-06T15:00:00.123456Z")
	if same.ExecutionID != first.ExecutionID {
		t.Fatalf("replay created another execution")
	}
	// Concurrent exact replays under fresh keys: one execution and one start
	// command per key, whichever transaction wins the unique command key.
	var wg sync.WaitGroup
	type res struct {
		key int
		id  string
	}
	ids := make(chan res, 64)
	start := make(chan struct{})
	for k := 30; k < 34; k++ {
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				a, err := f.svc.RequestFollowup(ctx, web(itOpA), customerservice.FollowupRequest{ContactID: itContactA2,
					Instruction: "concurrent", DueAt: "2026-12-06T12:00:00Z", RequestID: uuidN(k)})
				if err != nil {
					t.Errorf("concurrent: %v", err)
					return
				}
				ids <- res{k, a.ExecutionID}
			}()
		}
	}
	close(start)
	wg.Wait()
	close(ids)
	perKey := map[int]map[string]bool{}
	for r := range ids {
		if perKey[r.key] == nil {
			perKey[r.key] = map[string]bool{}
		}
		perKey[r.key][r.id] = true
	}
	for k, m := range perKey {
		if len(m) != 1 {
			t.Fatalf("key %d: %d executions", k, len(m))
		}
	}
	if n := f.count(t, `SELECT count(*) FROM integration.outbox WHERE kind = 'workflow.start'`); n != 5 {
		t.Fatalf("outbox start commands %d, want 5", n)
	}
	for name, c := range map[string]struct {
		a     authz.AuthContext
		instr string
	}{"changed content": {web(itOpA), "Olá — synthetic ✓ "}, "other subject": {web(itMulti), "Olá — synthetic ✓"}} {
		a := c.a
		if name == "other subject" {
			a = authz.NewAuthContext(itMulti, itWeb, itTenantA, journeyBound)
			f.superExec(t, `INSERT INTO wslab_tenancy.membership_actions VALUES ($1, $2, 'followups:request')`, itTenantA, itMulti)
		}
		_, err := f.svc.RequestFollowup(ctx, a, customerservice.FollowupRequest{ContactID: itContactA2, Instruction: c.instr, DueAt: due, RequestID: uuidN(2)})
		if !errors.Is(err, customerservice.ErrIdempotencyConflict) {
			t.Fatalf("%s: want idempotency conflict, got %v", name, err)
		}
	}
	// Tenant B uses the same client UUID in its own namespace.
	b, err := f.svc.RequestFollowup(ctx, web(itOpB), customerservice.FollowupRequest{ContactID: itContactB, Instruction: "b", DueAt: past(), RequestID: uuidN(2)})
	if err != nil || b.ExecutionID == first.ExecutionID {
		t.Fatalf("tenant B namespace: %+v %v", b, err)
	}
	// Due time: > 24h ahead is 422; seven fractional digits are malformed.
	if _, err := f.svc.RequestFollowup(ctx, web(itOpA), customerservice.FollowupRequest{ContactID: itContactA2, Instruction: "x",
		DueAt: time.Now().Add(25 * time.Hour).UTC().Format(time.RFC3339), RequestID: uuidN(4)}); !errors.Is(err, customerservice.ErrDueAtOutOfRange) {
		t.Fatalf("25h ahead: %v", err)
	}
	if _, err := f.svc.RequestFollowup(ctx, web(itOpA), customerservice.FollowupRequest{ContactID: itContactA2, Instruction: "x",
		DueAt: "2026-12-06T12:00:00.1234567Z", RequestID: uuidN(5)}); !errors.Is(err, customerservice.ErrInvalidInput) {
		t.Fatalf("seven digits: %v", err)
	}
	var stored time.Time
	_ = f.admin.QueryRow(ctx, `SELECT due_at FROM wslab_customer_service.executions WHERE execution_id = $1`, first.ExecutionID).Scan(&stored)
	if want, _ := time.Parse(time.RFC3339Nano, due); !stored.Equal(want) {
		t.Fatalf("six-digit round trip: stored %s, want %s", stored.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	// Viewer (assigned scope) cannot request for an unassigned contact; an
	// actionless member is forbidden before any record lookup.
	if _, err := f.svc.RequestFollowup(ctx, web(itViewerA), customerservice.FollowupRequest{ContactID: itContactA2, Instruction: "x", DueAt: past(), RequestID: uuidN(6)}); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("viewer unassigned: %v", err)
	}
	if _, err := f.svc.RequestFollowup(ctx, authz.NewAuthContext(itMulti, itWeb, itTenantB, journeyBound), customerservice.FollowupRequest{ContactID: itContactB, Instruction: "x", DueAt: past(), RequestID: uuidN(7)}); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("no action: %v", err)
	}
	// The original instruction is stored exactly.
	var instr string
	_ = f.admin.QueryRow(ctx, `SELECT instruction FROM wslab_customer_service.executions WHERE execution_id = $1`, first.ExecutionID).Scan(&instr)
	if instr != "Olá — synthetic ✓" {
		t.Fatalf("instruction changed: %q", instr)
	}
}

// P04-A07/A17/A18: the proposal is immutable, its deadline is publication
// +300s, the preparation deadline is persisted once, reservations precede
// invocation and survive retries, results are reused, stale completions are
// fenced and bounds fail the execution.
func TestPreparationProposalAndBudgets(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, ref := f.prepared(t, 10)
	var created, expires, prepStart, prepDeadline time.Time
	var content, hash string
	_ = f.admin.QueryRow(ctx, `SELECT p.created_at, p.approval_expires_at, p.content, p.content_hash, e.preparation_started_at, e.preparation_deadline
		FROM wslab_customer_service.proposals p JOIN wslab_customer_service.executions e USING (execution_id) WHERE execution_id = $1`, acc.ExecutionID).
		Scan(&created, &expires, &content, &hash, &prepStart, &prepDeadline)
	if expires.Sub(created) != 300*time.Second || prepDeadline.Sub(prepStart) != 90*time.Second || hash != domain.ContentHash(content) {
		t.Fatalf("deadlines/hash: %s %s %s", expires.Sub(created), prepDeadline.Sub(prepStart), hash)
	}
	// Re-entry returns the same revision/deadline without a new attempt.
	again, err := f.svc.PrepareProposal(ctx, ref)
	if err != nil || !again.ExpiresAt.Equal(expires) || f.count(t, `SELECT count(*) FROM wslab_customer_service.attempts WHERE execution_id = $1`, acc.ExecutionID) != 2 {
		t.Fatalf("re-entry: %+v %v", again, err)
	}
	// Mutation is rejected for the runtime principal (privilege) and for
	// the migrator (trigger); deadlines and counters are written once.
	for _, q := range []string{
		`UPDATE wslab_customer_service.proposals SET content = 'changed'`,
		`DELETE FROM wslab_customer_service.proposals`,
		`UPDATE wslab_customer_service.executions SET preparation_deadline = preparation_deadline + interval '1 hour'`,
		`UPDATE wslab_customer_service.executions SET model_attempts = 0`,
	} {
		if _, err := f.pool.Exec(ctx, q); err == nil || !isCode(err, "42501") {
			t.Fatalf("runtime %q: want 42501, got %v", q, err)
		}
		if _, err := f.admin.Exec(ctx, q); err == nil || !isCode(err, "42501") {
			t.Fatalf("migrator %q: want 42501, got %v", q, err)
		}
	}

	// Budget: unknown (never completed) attempts stay spent; the fourth
	// model reservation fails the execution with budget_exhausted.
	acc2 := f.request(t, web(itOpA), 11, "budget", past())
	ref2 := f.ref(t, acc2.ExecutionID)
	if _, err := f.svc.LoadExecution(ctx, ref2); err != nil {
		t.Fatal(err)
	}
	store := postgres.Followups{Pool: f.pool}
	if _, err := store.StartPreparation(ctx, ref2); err != nil {
		t.Fatal(err)
	}
	var atts []ports.Attempt
	for i := range 3 {
		a, err := store.ReserveAttempt(ctx, ref2, ports.Reservation{Kind: "model", Owner: uuidN(100 + i), OutputUnits: 512, InputUnits: 1024})
		if err != nil || a.Ordinal != i+1 {
			t.Fatalf("reserve %d: %+v %v", i, a, err)
		}
		atts = append(atts, a)
	}
	ok := ports.AttemptOutcome{State: domain.AttemptSucceeded, Code: "ok", Result: []byte(`{"text":"x"}`), Usage: synthUsage(1),
		CostStatus: maestro.CostNotApplicable}
	// A stale owner cannot complete; the current owner can, once.
	if err := store.CompleteAttempt(ctx, ref2, ports.Attempt{Kind: "model", Ordinal: 3, Owner: uuidN(999)}, ok); !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("stale owner: %v", err)
	}
	if err := store.CompleteAttempt(ctx, ref2, atts[2], ports.AttemptOutcome{State: domain.AttemptFailed, Code: "model_error",
		CostStatus: maestro.CostNotApplicable}); err != nil {
		t.Fatal(err)
	}
	if err := store.CompleteAttempt(ctx, ref2, atts[2], ok); !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("completed attempt must stay completed: %v", err)
	}
	// P05: a newer reservation fenced attempts 1 and 2 to unknown; their
	// owners cannot complete, but an answer that did arrive is kept as a
	// `late` observation (P05-A05).
	if err := store.CompleteAttempt(ctx, ref2, atts[1], ok); !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("fenced owner: %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = $1 AND attempt_ordinal = 2
		AND observation = 'late' AND output_units = 1`, acc2.ExecutionID); n != 1 {
		t.Fatalf("late observation rows %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.attempts WHERE execution_id = $1 AND kind = 'model' AND state = 'unknown'
		AND outcome_code = 'superseded'`, acc2.ExecutionID); n != 2 {
		t.Fatalf("fenced attempts %d", n)
	}
	if _, err := store.ReserveAttempt(ctx, ref2, ports.Reservation{Kind: "model", Owner: uuidN(200), OutputUnits: 512}); !errors.Is(err, domain.ErrPreparationExhausted) {
		t.Fatalf("fourth model attempt: %v", err)
	}
	var state, code string
	var reserved int
	_ = f.admin.QueryRow(ctx, `SELECT state, error_code, output_tokens_reserved FROM wslab_customer_service.executions WHERE execution_id = $1`, acc2.ExecutionID).Scan(&state, &code, &reserved)
	if state != "failed" || code != "budget_exhausted" || reserved != 1536 {
		t.Fatalf("budget outcome %s/%s/%d", state, code, reserved)
	}
	if n := f.count(t, `SELECT count(*) FROM wslab_customer_service.proposals WHERE execution_id = $1`, acc2.ExecutionID); n != 0 {
		t.Fatalf("exhausted execution has %d proposals", n)
	}

	// Preparation deadline: a winner that completes after the persisted
	// deadline cannot publish, and the execution fails preparation_expired.
	acc3 := f.request(t, web(itOpA), 12, "late", past())
	ref3 := f.ref(t, acc3.ExecutionID)
	if _, err := store.StartPreparation(ctx, ref3); err != nil {
		t.Fatal(err)
	}
	a3, err := store.ReserveAttempt(ctx, ref3, ports.Reservation{Kind: "model", Owner: uuidN(300), OutputUnits: 512})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CompleteAttempt(ctx, ref3, a3, ports.AttemptOutcome{State: domain.AttemptSucceeded, Code: "ok",
		Result: []byte(`{"text":"late"}`), Usage: synthUsage(1), CostStatus: maestro.CostNotApplicable}); err != nil {
		t.Fatal(err)
	}
	f.superExec(t, `UPDATE wslab_customer_service.executions SET preparation_started_at = preparation_started_at - interval '91 seconds',
		preparation_deadline = preparation_deadline - interval '91 seconds' WHERE execution_id = $1`, acc3.ExecutionID)
	if _, err := store.PublishProposal(ctx, ref3, a3, "late"); !errors.Is(err, domain.ErrPreparationExhausted) {
		t.Fatalf("late publish: %v", err)
	}
	_ = f.admin.QueryRow(ctx, `SELECT state, error_code FROM wslab_customer_service.executions WHERE execution_id = $1`, acc3.ExecutionID).Scan(&state, &code)
	if state != "failed" || code != "preparation_expired" || f.count(t, `SELECT count(*) FROM wslab_customer_service.proposals WHERE execution_id = $1`, acc3.ExecutionID) != 0 {
		t.Fatalf("late publish outcome %s/%s", state, code)
	}
}

func (f journeyFx) decide(a authz.AuthContext, execID string, rev int, decision string, req int) (customerservice.ExecutionAccepted, error) {
	return f.svc.DecideFollowup(context.Background(), a, customerservice.FollowupDecision{ExecutionID: execID,
		ProposalRevision: rev, Decision: decision, RequestID: uuidN(req)})
}

// P04-A08/A09: only the registered web client decides; decision and outbox
// commit together; replays are idempotent and a new replay key is bound
// durably; concurrent approve/reject has one winner.
func TestDecisionAuthorityAtomicityAndConflicts(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, _ := f.prepared(t, 20)
	if _, err := f.decide(mcpCaller(itOpA), acc.ExecutionID, 1, "approve", 21); !errors.Is(err, customerservice.ErrApprovalClient) {
		t.Fatalf("MCP client decision: %v", err)
	}
	if _, err := f.decide(authz.NewAuthContext(itOpA, "wslab-service", "", journeyBound), acc.ExecutionID, 1, "approve", 21); !errors.Is(err, customerservice.ErrApprovalClient) {
		t.Fatalf("service client decision: %v", err)
	}
	if _, err := f.decide(web(itViewerA), acc.ExecutionID, 1, "approve", 21); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("viewer decision: %v", err)
	}
	if _, err := f.decide(web(itOpB), acc.ExecutionID, 1, "approve", 21); !errors.Is(err, customerservice.ErrExecutionNotFound) {
		t.Fatalf("foreign tenant decision: %v", err)
	}
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 2, "approve", 21); !errors.Is(err, customerservice.ErrRevisionConflict) {
		t.Fatalf("stale revision: %v", err)
	}
	// Fault inside the decision transaction: neither decision nor outbox.
	f.superExec(t, `CREATE FUNCTION public.it_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$`)
	f.superExec(t, `CREATE TRIGGER it_fail BEFORE INSERT ON integration.outbox FOR EACH ROW WHEN (NEW.kind = 'workflow.decision') EXECUTE FUNCTION public.it_fail()`)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 21); err == nil {
		t.Fatal("injected failure must fail the decision")
	}
	if f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions`)+f.count(t, `SELECT count(*) FROM integration.outbox WHERE kind = 'workflow.decision'`) != 0 {
		t.Fatal("rolled-back decision left rows")
	}
	f.superExec(t, `DROP TRIGGER it_fail ON integration.outbox`)

	// Concurrent approve and reject under different keys: one winner.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, d := range []string{"approve", "reject"} {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = f.decide(web(itOpA), acc.ExecutionID, 1, d, 30+i) }()
	}
	wg.Wait()
	wins := 0
	var winner string
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
			winner = []string{"approve", "reject"}[i]
		case !errors.Is(err, customerservice.ErrDecisionConflict):
			t.Fatalf("loser error: %v", err)
		}
	}
	if wins != 1 || f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions`) != 1 ||
		f.count(t, `SELECT count(*) FROM integration.outbox WHERE kind = 'workflow.decision'`) != 1 {
		t.Fatalf("concurrent decisions: wins %d", wins)
	}
	winKey := 30
	if winner == "reject" {
		winKey = 31
	}
	// Identical replay; a new key replaying the winner is bound durably and
	// the same key with the other outcome then conflicts. No new outbox row.
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, winner, winKey); err != nil {
		t.Fatalf("identical replay: %v", err)
	}
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, winner, 40); err != nil {
		t.Fatalf("new-key replay: %v", err)
	}
	other := map[string]string{"approve": "reject", "reject": "approve"}[winner]
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, other, 40); !errors.Is(err, customerservice.ErrIdempotencyConflict) {
		t.Fatalf("bound key with another outcome: %v", err)
	}
	if f.count(t, `SELECT count(*) FROM wslab_customer_service.commands WHERE operation = 'decide_followup'`) != 2 ||
		f.count(t, `SELECT count(*) FROM integration.outbox WHERE kind = 'workflow.decision'`) != 1 || f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions`) != 1 {
		t.Fatal("replays changed decisions or outbox")
	}
	// The decision record is immutable.
	if _, err := f.admin.Exec(ctx, `UPDATE wslab_customer_service.decisions SET outcome = 'approve'`); !isCode(err, "42501") {
		t.Fatalf("decision update: %v", err)
	}
}

// P04-A10: deadline arbitration with the database clock after the lock.
func TestDeadlineArbitration(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	// In-time decision wins even when the resolver runs after the deadline
	// (delayed signal).
	acc, ref := f.prepared(t, 50)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 51); err != nil {
		t.Fatal(err)
	}
	f.superExec(t, `UPDATE wslab_customer_service.proposals SET created_at = created_at - interval '1 hour',
		approval_expires_at = approval_expires_at - interval '1 hour' WHERE execution_id = $1`, acc.ExecutionID)
	r, err := f.svc.ResolveDecisionOrExpire(ctx, ref)
	if err != nil || r.Outcome != customerservice.OutcomeApproved {
		t.Fatalf("delayed signal resolution: %+v %v", r, err)
	}
	// No decision and the deadline reached: the resolver expires; a later
	// decision cannot win.
	acc2, ref2 := f.prepared(t, 52)
	f.superExec(t, `WITH n AS (SELECT clock_timestamp() AS t) UPDATE wslab_customer_service.proposals p SET created_at = n.t - interval '300 seconds',
		approval_expires_at = n.t FROM n WHERE p.execution_id = $1`, acc2.ExecutionID)
	r, err = f.svc.ResolveDecisionOrExpire(ctx, ref2)
	if err != nil || r.Outcome != customerservice.StateExpired {
		t.Fatalf("expiry: %+v %v", r, err)
	}
	if _, err := f.decide(web(itOpA), acc2.ExecutionID, 1, "approve", 53); !errors.Is(err, customerservice.ErrApprovalExpired) {
		t.Fatalf("decision after expiry: %v", err)
	}
	// Pending: before the deadline the resolver neither expires nor decides.
	acc3, ref3 := f.prepared(t, 54)
	if r, err := f.svc.ResolveDecisionOrExpire(ctx, ref3); err != nil || r.Outcome != customerservice.OutcomePending {
		t.Fatalf("pending: %+v %v", r, err)
	}
	// A decision whose transaction starts before the deadline but acquires
	// the arbitration lock after it is rejected.
	f.superExec(t, `WITH n AS (SELECT clock_timestamp() AS t) UPDATE wslab_customer_service.proposals p SET created_at = n.t - interval '298 seconds',
		approval_expires_at = n.t + interval '2 seconds' FROM n WHERE p.execution_id = $1`, acc3.ExecutionID)
	holder, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, `SELECT 1 FROM wslab_customer_service.executions WHERE execution_id = $1 FOR UPDATE`, acc3.ExecutionID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	start := time.Now()
	go func() { _, err := f.decide(web(itOpA), acc3.ExecutionID, 1, "approve", 55); done <- err }()
	time.Sleep(3500 * time.Millisecond)
	_ = holder.Rollback(ctx)
	if err := <-done; !errors.Is(err, customerservice.ErrApprovalExpired) {
		t.Fatalf("lock acquired after deadline (waited %s): %v", time.Since(start), err)
	}
	if f.count(t, `SELECT count(*) FROM wslab_customer_service.decisions WHERE execution_id = $1`, acc3.ExecutionID) != 0 {
		t.Fatal("late decision persisted")
	}
	// The DB rule: equality is expired.
	now := time.Now()
	if domain.DecisionWindowOpen(now, now) || !domain.DecisionWindowOpen(now, now.Add(time.Microsecond)) {
		t.Fatal("equality must be expired")
	}
}

// P04-A11/A15/A16: one effect bound to the approved revision; retries
// return the same follow-up; current authority is rechecked and a later
// promotion does not widen the original ceiling.
func TestEffectUniquenessAndCurrentAuthority(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc, ref := f.prepared(t, 60)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 61); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for range 3 { // retry after a lost acknowledgment returns the same effect
		r, err := f.svc.CompleteFollowup(ctx, ref)
		if err != nil || r.State != "succeeded" || r.FollowupID == "" {
			t.Fatalf("complete: %+v %v", r, err)
		}
		ids = append(ids, r.FollowupID)
	}
	if ids[0] != ids[1] || ids[1] != ids[2] || f.count(t, `SELECT count(*) FROM wslab_customer_service.followups WHERE execution_id = $1`, acc.ExecutionID) != 1 {
		t.Fatalf("effect not unique: %v", ids)
	}
	if st, err := f.svc.RecordFailure(ctx, ref, domain.ErrorCompletionFailed); err != nil || st.State != "succeeded" {
		t.Fatalf("failure after success must not downgrade: %+v %v", st, err)
	}
	var events int
	_ = f.admin.QueryRow(ctx, `SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = $1`, acc.ExecutionID).Scan(&events)
	if events != 5 { // requested, running, awaiting_approval, scheduled, succeeded
		t.Fatalf("events %d", events)
	}

	// Revocation of the initiator's action before the effect blocks it.
	acc2, ref2 := f.prepared(t, 62)
	if _, err := f.decide(web(itOpA), acc2.ExecutionID, 1, "approve", 63); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Exec(ctx, `DELETE FROM wslab_tenancy.membership_actions WHERE tenant_id = $1 AND subject_id = $2 AND action = 'followups:request'`, itTenantA, itOpA); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.CompleteFollowup(ctx, ref2)
	if err != nil || r.State != "failed" || r.ErrorCode != "authority_revoked" || f.count(t, `SELECT count(*) FROM wslab_customer_service.followups WHERE execution_id = $1`, acc2.ExecutionID) != 0 {
		t.Fatalf("revoked initiator: %+v %v", r, err)
	}
	_, _ = f.admin.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions VALUES ($1, $2, 'followups:request')`, itTenantA, itOpA)

	// Approver revocation blocks too (requester approved in this fixture).
	acc3, ref3 := f.prepared(t, 64)
	if _, err := f.decide(web(itOpA), acc3.ExecutionID, 1, "approve", 65); err != nil {
		t.Fatal(err)
	}
	_, _ = f.admin.Exec(ctx, `DELETE FROM wslab_tenancy.membership_actions WHERE tenant_id = $1 AND subject_id = $2 AND action = 'followups:approve'`, itTenantA, itOpA)
	if r, err := f.svc.CompleteFollowup(ctx, ref3); err != nil || r.ErrorCode != "authority_revoked" {
		t.Fatalf("revoked approver: %+v %v", r, err)
	}
	_, _ = f.admin.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions VALUES ($1, $2, 'followups:approve')`, itTenantA, itOpA)

	// A later promotion does not widen the ceiling: the viewer requested
	// with assigned scope; the contact is reassigned and the viewer is
	// promoted to scope all, which the original ceiling still forbids.
	vacc, err := f.svc.RequestFollowup(ctx, web(itViewerA), customerservice.FollowupRequest{ContactID: itContactA1, Instruction: "v", DueAt: past(), RequestID: uuidN(66)})
	if err != nil {
		t.Fatal(err)
	}
	vref := f.ref(t, vacc.ExecutionID)
	if _, err := f.svc.PrepareProposal(ctx, vref); err != nil {
		t.Fatal(err)
	}
	if _, err := f.decide(web(itOpA), vacc.ExecutionID, 1, "approve", 67); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE wslab_customer_service.contacts SET assigned_subject_id = '` + itOpA + `' WHERE contact_id = '` + itContactA1 + `'`,
		`UPDATE wslab_tenancy.memberships SET record_scope = 'all' WHERE subject_id = '` + itViewerA + `'`,
	} {
		if _, err := f.admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := f.svc.CompleteFollowup(ctx, vref); err != nil || r.ErrorCode != "authority_revoked" {
		t.Fatalf("promotion widened the ceiling: %+v %v", r, err)
	}

	// Reject and expiry produce zero effects.
	racc, rref := f.prepared(t, 68)
	if _, err := f.decide(web(itOpA), racc.ExecutionID, 1, "reject", 69); err != nil {
		t.Fatal(err)
	}
	if r, err := f.svc.ResolveDecisionOrExpire(ctx, rref); err != nil || r.Outcome != "rejected" {
		t.Fatalf("reject: %+v %v", r, err)
	}
	if r, err := f.svc.CompleteFollowup(ctx, rref); err != nil || r.State != "rejected" ||
		f.count(t, `SELECT count(*) FROM wslab_customer_service.followups WHERE execution_id = $1`, racc.ExecutionID) != 0 {
		t.Fatalf("rejected effect: %+v %v", r, err)
	}
}

// Future due time: the effect is not created early; the resolver reports
// the persisted due time.
func TestFutureDueTimeIsNotEarly(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc := f.request(t, web(itOpA), 70, "later", time.Now().Add(2*time.Hour).UTC().Format(time.RFC3339))
	ref := f.ref(t, acc.ExecutionID)
	if _, err := f.svc.PrepareProposal(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", 71); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.CompleteFollowup(ctx, ref)
	if err != nil || r.Outcome != customerservice.OutcomePending || r.DueAt.Before(time.Now().Add(time.Hour)) {
		t.Fatalf("early effect: %+v %v", r, err)
	}
	if f.count(t, `SELECT count(*) FROM wslab_customer_service.followups`) != 0 {
		t.Fatal("effect created before due time")
	}
	v, err := f.svc.GetExecution(ctx, web(itOpA), acc.ExecutionID)
	if err != nil || v.State != "scheduled" || v.Decision == nil || len(v.AllowedActions) != 0 {
		t.Fatalf("view: %+v %v", v, err)
	}
	b, _ := json.Marshal(v)
	if len(b) == 0 {
		t.Fatal("view not serializable")
	}
}

// A forged reference (another environment, subject or hash) is refused
// before any write.
func TestForgedReferenceIsRefused(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	acc := f.request(t, web(itOpA), 80, "x", past())
	good := f.ref(t, acc.ExecutionID)
	for name, mut := range map[string]func(*ports.ExecutionRef){
		"environment": func(r *ports.ExecutionRef) { r.EnvironmentID = "local-it-b" },
		"subject":     func(r *ports.ExecutionRef) { r.SubjectID = itOpB },
		"hash":        func(r *ports.ExecutionRef) { r.RequestHash = "sha256:" + fmt.Sprintf("%064d", 0) },
		"tenant":      func(r *ports.ExecutionRef) { r.TenantID = itTenantB },
	} {
		r := good
		mut(&r)
		if _, err := f.svc.PrepareProposal(ctx, r); !errors.Is(err, customerservice.ErrNonRetryable) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if f.count(t, `SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = $1`, acc.ExecutionID) != 1 {
		t.Fatal("forged reference changed the execution")
	}
	_ = pgx.ErrNoRows
}

// Review finding (defense in depth): a command or effect can only name the
// decision of its own execution.
func TestDecisionBindingIsPerExecution(t *testing.T) {
	f := newJourney(t)
	ctx := context.Background()
	a, _ := f.prepared(t, 70)
	b, _ := f.prepared(t, 72)
	if _, err := f.decide(web(itOpA), a.ExecutionID, 1, "approve", 71); err != nil {
		t.Fatal(err)
	}
	var decisionA string
	if err := f.admin.QueryRow(ctx, `SELECT decision_id::text FROM wslab_customer_service.decisions WHERE execution_id = $1`, a.ExecutionID).Scan(&decisionA); err != nil {
		t.Fatal(err)
	}
	_, err := f.admin.Exec(ctx, `INSERT INTO wslab_customer_service.followups (followup_id, environment_id, tenant_id, execution_id, contact_id,
		proposal_revision, content_hash, decision_id, created_at)
		SELECT gen_random_uuid(), environment_id, tenant_id, execution_id, contact_id, 1, 'sha256:' || repeat('0', 64), $2, clock_timestamp()
		FROM wslab_customer_service.executions WHERE execution_id = $1`, b.ExecutionID, decisionA)
	if !isCode(err, "23503") {
		t.Fatalf("effect bound to another execution's decision: %v", err)
	}
	_, err = f.admin.Exec(ctx, `UPDATE wslab_customer_service.commands SET decision_id = $2
		WHERE execution_id = $1 AND operation = 'request_followup'`, b.ExecutionID, decisionA)
	if err == nil {
		t.Fatal("command bound to another execution's decision")
	}
}

func synthUsage(out int) maestro.Usage {
	in := 1
	return maestro.Usage{Source: maestro.SourceSynthetic, InputUnits: &in, OutputUnits: &out}
}
