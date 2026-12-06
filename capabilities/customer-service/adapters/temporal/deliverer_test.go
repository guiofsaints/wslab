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
	state  string
	loads  int
	failed []string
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
	return customerservice.StepResult{State: customerservice.StateFailed, ErrorCode: code}, nil
}

type fakeEngine struct {
	starts, signals int
	startErr        error
	signalErr       error
	desc            *workflowpb.WorkflowExecutionInfo
	opts            client.StartWorkflowOptions
}

func (e *fakeEngine) ExecuteWorkflow(_ context.Context, o client.StartWorkflowOptions, _ any, _ ...any) (client.WorkflowRun, error) {
	e.starts++
	e.opts = o
	return nil, e.startErr
}

func (e *fakeEngine) SignalWorkflow(context.Context, string, string, string, any) error {
	e.signals++
	return e.signalErr
}

func (e *fakeEngine) DescribeWorkflowExecution(context.Context, string, string) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	if e.desc == nil {
		return nil, serviceerror.NewNotFound("absent")
	}
	return &workflowservice.DescribeWorkflowExecutionResponse{WorkflowExecutionInfo: e.desc}, nil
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

	if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil || e.starts != 1 {
		t.Fatalf("start: %v %d", err, e.starts)
	}
	if e.opts.ID != customerservice.WorkflowID(testEnv, testExec) || e.opts.TaskQueue != queue ||
		e.opts.WorkflowIDReusePolicy != enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE ||
		e.opts.WorkflowIDConflictPolicy != enumspb.WORKFLOW_ID_CONFLICT_POLICY_FAIL || !e.opts.WorkflowExecutionErrorWhenAlreadyStarted {
		t.Fatalf("start options: %+v", e.opts)
	}

	// Engine accepted earlier, acknowledgment lost: the matching run is success.
	e.startErr = serviceerror.NewWorkflowExecutionAlreadyStarted("started", "", "run-1")
	e.desc = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING)
	if err := d.Deliver(context.Background(), startCommand(t, nil)); err != nil {
		t.Fatalf("already started, matching: %v", err)
	}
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
	// Dead start records the safe failure; a dead foreign command writes nothing.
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
