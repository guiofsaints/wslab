package temporal

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

type fakeWorker struct {
	customerservice.Worker
	state   string
	loads   int
	failed  []string
	missing bool   // ExecutionForRecovery finds nothing
	run     string // recorded run binding
	start   string // start command status
	bindErr error
	binds   int
	open    []customerservice.Recovery
}

func (w *fakeWorker) LoadExecution(_ context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	w.loads++
	if ref.RequestHash != "sha256:test" {
		return customerservice.StepResult{}, customerservice.ErrNonRetryable
	}
	return customerservice.StepResult{State: w.state}, nil
}

func (w *fakeWorker) RecordFailure(_ context.Context, _ customerservice.ExecutionRef, code string) (customerservice.StepResult, error) {
	w.failed = append(w.failed, code)
	if customerservice.Terminal(w.state) {
		return customerservice.StepResult{State: w.state}, nil
	}
	w.state = customerservice.StateFailed
	return customerservice.StepResult{State: customerservice.StateFailed, ErrorCode: code}, nil
}

func (w *fakeWorker) recovery() customerservice.Recovery {
	in := input()
	return customerservice.Recovery{StartCommand: w.start, Execution: customerservice.Execution{ExecutionID: testExec,
		EnvironmentID: testEnv, TenantID: in.Ref.TenantID, SubjectID: in.Ref.SubjectID, RequestHash: in.Ref.RequestHash,
		WorkflowID: in.WorkflowID, WorkflowRunID: w.run, State: w.state}}
}

func (w *fakeWorker) ExecutionForRecovery(_ context.Context, id string) (customerservice.Recovery, error) {
	if w.missing || id != testExec {
		return customerservice.Recovery{}, customerservice.ErrExecutionNotFound
	}
	return w.recovery(), nil
}

func (w *fakeWorker) OpenExecutions(_ context.Context, limit int) ([]customerservice.Recovery, error) {
	return w.open[:min(limit, len(w.open))], nil
}

func (w *fakeWorker) RecordWorkflowRun(_ context.Context, _ customerservice.ExecutionRef, _, runID string) error {
	w.binds++
	if w.bindErr != nil {
		return w.bindErr
	}
	if w.run != "" && w.run != runID {
		return customerservice.ErrNonRetryable
	}
	w.run = runID
	return nil
}

type fakeRun struct {
	client.WorkflowRun
	id string
}

func (r fakeRun) GetRunID() string { return r.id }

// fakeEngine holds at most one run (runID, described by desc) of the
// execution's workflow ID; listed overrides the visibility result.
type fakeEngine struct {
	starts, signals int
	startErr        error
	signalErr       error
	desc            *workflowpb.WorkflowExecutionInfo
	runID           string
	listed          []string
	descErr         error
	opts            client.StartWorkflowOptions
}

func (e *fakeEngine) ExecuteWorkflow(_ context.Context, o client.StartWorkflowOptions, _ any, _ ...any) (client.WorkflowRun, error) {
	e.starts++
	e.opts = o
	if e.startErr != nil {
		return nil, e.startErr
	}
	return fakeRun{id: "run-new"}, nil
}

func (e *fakeEngine) SignalWorkflow(context.Context, string, string, string, any) error {
	e.signals++
	return e.signalErr
}

func (e *fakeEngine) DescribeWorkflowExecution(_ context.Context, wid, run string) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	if e.descErr != nil {
		return nil, e.descErr
	}
	if e.desc == nil || (run != "" && run != e.runID) {
		return nil, serviceerror.NewNotFound("absent")
	}
	info := &workflowpb.WorkflowExecutionInfo{Execution: &commonpb.WorkflowExecution{WorkflowId: wid, RunId: e.runID},
		Type: e.desc.Type, TaskQueue: e.desc.TaskQueue, Status: e.desc.Status, Memo: e.desc.Memo}
	return &workflowservice.DescribeWorkflowExecutionResponse{WorkflowExecutionInfo: info}, nil
}

func (e *fakeEngine) ListWorkflow(_ context.Context, r *workflowservice.ListWorkflowExecutionsRequest) (*workflowservice.ListWorkflowExecutionsResponse, error) {
	if e.descErr != nil {
		return nil, e.descErr
	}
	ids := e.listed
	if ids == nil && e.desc != nil {
		ids = []string{e.runID}
	}
	out := &workflowservice.ListWorkflowExecutionsResponse{}
	for _, id := range ids[:min(len(ids), int(r.GetPageSize()))] {
		out.Executions = append(out.Executions, &workflowpb.WorkflowExecutionInfo{Execution: &commonpb.WorkflowExecution{RunId: id}})
	}
	if len(ids) > int(r.GetPageSize()) {
		out.NextPageToken = []byte("more")
	}
	return out, nil
}

func describe(t *testing.T, typ, queue, hash string, status enumspb.WorkflowExecutionStatus) *workflowpb.WorkflowExecutionInfo {
	t.Helper()
	p, err := converter.GetDefaultDataConverter().ToPayload(hash)
	if err != nil {
		t.Fatal(err)
	}
	return &workflowpb.WorkflowExecutionInfo{Type: &commonpb.WorkflowType{Name: typ}, TaskQueue: queue, Status: status,
		Memo: &commonpb.Memo{Fields: map[string]*commonpb.Payload{memoRequestHash: p}}}
}

const queue = "rdv2-local-test-followups-v1"

func startCommand(t *testing.T, mutate func(*customerservice.StartPayload)) outbox.Command {
	t.Helper()
	p := input()
	if mutate != nil {
		mutate(&p)
	}
	b, _ := json.Marshal(p)
	return outbox.Command{Kind: KindStart, EnvironmentID: testEnv, TenantID: p.Ref.TenantID, ExecutionID: testExec, Payload: b}
}

// P04-A05/A06/A19: start identity, idempotent recovery after a lost
// acknowledgment, terminal deduplication without the engine, and forged
// commands rejected before any engine or business call.
func TestStartDeliveryIdentityAndDeduplication(t *testing.T) {
	w := &fakeWorker{state: customerservice.StateRequested}
	e := &fakeEngine{}
	d := Deliverer{Engine: e, Worker: w, EnvironmentID: testEnv, TaskQueue: queue}

	var hooked string
	d.StartAccepted = func(_ context.Context, id string) {
		if w.run != "" {
			t.Error("barrier hook must run before the binding")
		}
		hooked = id
	}
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil || e.starts != 1 || w.run != "run-new" || hooked != testExec {
		t.Fatalf("start must bind the accepted run before the acknowledgment: %v starts=%d run=%q hook=%q", err, e.starts, w.run, hooked)
	}
	d.StartAccepted = nil
	// A bound execution is never started again: the bound run is verified.
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING), "run-new"
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil || e.starts != 1 {
		t.Fatalf("bound redelivery: %v starts=%d", err, e.starts)
	}
	e.runID = "run-other" // bound run absent from the engine: retried, never restarted
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err == nil || e.starts != 1 {
		t.Fatalf("bound run missing: %v starts=%d", err, e.starts)
	}
	w.run = ""
	// The binding itself fails (database down after the engine accepted):
	// the command is not acknowledged.
	w.bindErr = errors.New("database unavailable")
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err == nil {
		t.Fatal("an unbound accepted start was acknowledged")
	}
	w.bindErr = nil
	if e.opts.ID != customerservice.WorkflowID(testEnv, testExec) || e.opts.TaskQueue != queue ||
		e.opts.WorkflowIDReusePolicy != enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE ||
		e.opts.WorkflowIDConflictPolicy != enumspb.WORKFLOW_ID_CONFLICT_POLICY_FAIL || !e.opts.WorkflowExecutionErrorWhenAlreadyStarted {
		t.Fatalf("start options: %+v", e.opts)
	}

	// Engine accepted earlier, acknowledgment or binding lost: the matching
	// run (running or already closed) is verified and bound.
	e.startErr = serviceerror.NewWorkflowExecutionAlreadyStarted("started", "", "run-1")
	e.runID = "run-1"
	for _, st := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED} {
		w.run = ""
		e.desc = describe(t, WorkflowType, queue, "sha256:test", st)
		if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil || w.run != "run-1" {
			t.Fatalf("already started (%s), matching: %v run=%q", st, err, w.run)
		}
	}
	w.run = ""
	for name, info := range map[string]*workflowpb.WorkflowExecutionInfo{
		"other type":  describe(t, "OtherWorkflow", queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING),
		"other queue": describe(t, WorkflowType, "rdv2-local-b-followups-v1", "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING),
		"other hash":  describe(t, WorkflowType, queue, "sha256:other", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING),
	} {
		e.desc = info
		var perm outbox.Permanent
		if err := d.Deliver(context.Background(), startCommand(t, nil)); !errors.As(err, &perm) || !errors.Is(err, ErrIdentityMismatch) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Terminal in PostgreSQL: no new start even if engine history is gone.
	e.startErr, e.desc = nil, nil
	before := e.starts
	w.state = customerservice.StateSucceeded
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil || e.starts != before {
		t.Fatalf("terminal execution restarted: %v starts=%d", err, e.starts-before)
	}

	// Forged commands: foreign environment, mismatched row, wrong workflow ID.
	w.state = customerservice.StateRequested
	loads := w.loads
	for name, c := range map[string]outbox.Command{
		"foreign payload env": startCommand(t, func(p *customerservice.StartPayload) { p.Ref.EnvironmentID = "local-b" }),
		"foreign row env":     func() outbox.Command { c := startCommand(t, nil); c.EnvironmentID = "local-b"; return c }(),
		"other workflow id":   startCommand(t, func(p *customerservice.StartPayload) { p.WorkflowID = "rdv2:local-b:followup:" + testExec }),
		"other tenant row": func() outbox.Command {
			c := startCommand(t, nil)
			c.TenantID = "0b000000-0000-4000-8000-00000000000b"
			return c
		}(),
	} {
		var perm outbox.Permanent
		if err := d.Deliver(context.Background(), c); !errors.As(err, &perm) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if w.loads != loads || e.starts != before {
		t.Fatal("forged commands reached the store or the engine")
	}
	// A reference the store rejects (forged hash) is permanent, with no start.
	if err := d.Deliver(context.Background(), startCommand(t, func(p *customerservice.StartPayload) { p.Ref.RequestHash = "sha256:forged" })); !errors.Is(err, ErrForeignCommand) || e.starts != before {
		t.Fatalf("forged hash: %v", err)
	}
	// A dead start whose run the engine accepted is settled and bound, not
	// failed (the attempts were exhausted while the acknowledgment was lost).
	e.startErr, w.run = nil, ""
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING), "run-2"
	if err := d.OnDead(context.Background(), startCommand(t, nil)); !errors.Is(err, outbox.ErrSettled) || w.run != "run-2" || len(w.failed) != 0 {
		t.Fatalf("accepted dead start: %v run=%q failed=%v", err, w.run, w.failed)
	}
	// The visibility store has not caught up: the engine's record of the
	// workflow ID still proves the accepted run.
	w.run, e.listed = "", []string{}
	if err := d.OnDead(context.Background(), startCommand(t, nil)); !errors.Is(err, outbox.ErrSettled) || w.run != "run-2" || len(w.failed) != 0 {
		t.Fatalf("accepted dead start before visibility: %v run=%q failed=%v", err, w.run, w.failed)
	}
	e.listed = nil
	// Engine evidence unavailable: retried later, nothing recorded.
	w.run, e.descErr = "", serviceerror.NewUnavailable("engine down")
	if err := d.OnDead(context.Background(), startCommand(t, nil)); err == nil || len(w.failed) != 0 {
		t.Fatalf("dead start without evidence: %v %v", err, w.failed)
	}
	// No run anywhere: the safe failure is recorded; a dead foreign command writes nothing.
	e.descErr, e.desc = nil, nil
	if err := d.OnDead(context.Background(), startCommand(t, nil)); err != nil || len(w.failed) != 1 || w.failed[0] != customerservice.ErrorStartFailed {
		t.Fatalf("dead start: %v %v", err, w.failed)
	}
	_ = d.OnDead(context.Background(), startCommand(t, func(p *customerservice.StartPayload) { p.Ref.EnvironmentID = "local-b" }))
	if len(w.failed) != 1 {
		t.Fatal("dead foreign command wrote business state")
	}
}

func TestDecisionSignalAfterCompletionIsDelivered(t *testing.T) {
	w := &fakeWorker{state: customerservice.StateAwaiting}
	e := &fakeEngine{signalErr: serviceerror.NewNotFound("closed")}
	d := Deliverer{Engine: e, Worker: w, EnvironmentID: testEnv, TaskQueue: queue}
	p := customerservice.DecisionPayload{Version: 1, Ref: input().Ref, WorkflowID: input().WorkflowID, DecisionID: "d", Revision: 1}
	b, _ := json.Marshal(p)
	c := outbox.Command{Kind: KindDecision, EnvironmentID: testEnv, TenantID: p.Ref.TenantID, ExecutionID: testExec, Payload: b}
	// Not started yet: retry later.
	if err := d.Deliver(context.Background(), c); err == nil {
		t.Fatal("signal before start must be retried")
	}
	// Finished run: the decision was resolved by the timer path.
	e.desc = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED)
	if err := d.Deliver(context.Background(), c); err != nil {
		t.Fatalf("signal after completion: %v", err)
	}
}
