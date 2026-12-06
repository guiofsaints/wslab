package temporal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

// Engine is the subset of the Temporal client the deliverer uses.
type Engine interface {
	ExecuteWorkflow(ctx context.Context, options client.StartWorkflowOptions, workflow any, args ...any) (client.WorkflowRun, error)
	SignalWorkflow(ctx context.Context, workflowID, runID, signalName string, arg any) error
	DescribeWorkflowExecution(ctx context.Context, workflowID, runID string) (*workflowservice.DescribeWorkflowExecutionResponse, error)
	ListWorkflow(ctx context.Context, request *workflowservice.ListWorkflowExecutionsRequest) (*workflowservice.ListWorkflowExecutionsResponse, error)
}

// Outbox command kinds.
const (
	KindStart    = "workflow.start"
	KindDecision = "workflow.decision"
)

// Errors of start delivery.
var (
	ErrForeignCommand   = errors.New("outbox command does not belong to this environment or execution")
	ErrIdentityMismatch = errors.New("existing workflow does not match the execution identity")
)

const memoRequestHash = "requestHash"

// Deliverer starts and signals FollowupWorkflow runs from outbox commands of
// one environment. It validates every command against trusted configuration
// and the persisted execution before any engine call.
type Deliverer struct {
	Engine        Engine
	Worker        customerservice.Worker
	EnvironmentID string
	TaskQueue     string
	// StartAccepted, when set, runs after the engine accepted a start and
	// before the run is bound and the command acknowledged (test barrier of
	// local environments only; nil in ordinary execution).
	StartAccepted func(ctx context.Context, executionID string)
}

// Deliver implements outbox.Deliverer.
func (d Deliverer) Deliver(ctx context.Context, c outbox.Command) error {
	switch c.Kind {
	case KindStart:
		var p customerservice.StartPayload
		if err := json.Unmarshal(c.Payload, &p); err != nil || p.Version != 1 || !d.matches(c, p.Ref, p.WorkflowID) {
			return outbox.Permanent{Err: ErrForeignCommand}
		}
		return d.start(ctx, p)
	case KindDecision:
		var p customerservice.DecisionPayload
		if err := json.Unmarshal(c.Payload, &p); err != nil || p.Version != 1 || !d.matches(c, p.Ref, p.WorkflowID) {
			return outbox.Permanent{Err: ErrForeignCommand}
		}
		return d.signal(ctx, p)
	}
	return outbox.Permanent{Err: ErrForeignCommand}
}

// matches binds the payload to the claimed row and this environment.
func (d Deliverer) matches(c outbox.Command, ref customerservice.ExecutionRef, workflowID string) bool {
	return c.EnvironmentID == d.EnvironmentID && ref.EnvironmentID == d.EnvironmentID && ref.ExecutionID == c.ExecutionID &&
		ref.TenantID == c.TenantID && workflowID == customerservice.WorkflowID(d.EnvironmentID, ref.ExecutionID)
}

// load re-validates the reference against the persisted execution (subject,
// request hash, ownership) before any engine call.
func (d Deliverer) load(ctx context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	r, err := d.Worker.LoadExecution(ctx, ref)
	if errors.Is(err, customerservice.ErrNonRetryable) {
		return r, outbox.Permanent{Err: ErrForeignCommand}
	}
	return r, err
}

// start delivers the workflow.start command. The command counts as
// delivered only once the accepted run is bound to the execution, so an
// acknowledgment or binding lost after the engine accepted the start is
// recovered by the next delivery: the bound or already-started run is
// verified and bound, and no second run is ever started.
func (d Deliverer) start(ctx context.Context, p customerservice.StartPayload) error {
	r, err := d.load(ctx, p.Ref)
	if err != nil {
		return err
	}
	if customerservice.Terminal(r.State) {
		// Deduplication lives in PostgreSQL, independent of engine history
		// retention: a finished execution never gets a new run.
		return nil
	}
	x, err := d.Worker.ExecutionForRecovery(ctx, p.Ref.ExecutionID)
	if err != nil {
		return err
	}
	if x.WorkflowRunID != "" {
		// Already bound: verify the bound run, never start another.
		if _, err := verifyRun(ctx, d.Engine, d.TaskQueue, p.WorkflowID, p.Ref.RequestHash, x.WorkflowRunID); err != nil {
			return d.evidenceErr(err)
		}
		return nil
	}
	run, err := d.Engine.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                                       p.WorkflowID,
		TaskQueue:                                d.TaskQueue,
		WorkflowIDReusePolicy:                    enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
		WorkflowIDConflictPolicy:                 enumspb.WORKFLOW_ID_CONFLICT_POLICY_FAIL,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
		Memo:                                     map[string]any{memoRequestHash: p.Ref.RequestHash},
	}, WorkflowType, p)
	var runID string
	var already *serviceerror.WorkflowExecutionAlreadyStarted
	switch {
	case err == nil:
		runID = run.GetRunID()
	case errors.As(err, &already):
		// Accepted earlier (lost response or acknowledgment): only this
		// execution's own run is accepted, whether running or closed.
		if _, err := verifyRun(ctx, d.Engine, d.TaskQueue, p.WorkflowID, p.Ref.RequestHash, already.RunId); err != nil {
			return d.evidenceErr(err)
		}
		runID = already.RunId
	default:
		return err
	}
	if d.StartAccepted != nil {
		d.StartAccepted(ctx, p.Ref.ExecutionID)
	}
	if err := d.Worker.RecordWorkflowRun(ctx, p.Ref, p.WorkflowID, runID); err != nil {
		if errors.Is(err, customerservice.ErrNonRetryable) {
			return outbox.Permanent{Err: ErrIdentityMismatch} // bound to a different run
		}
		return err
	}
	return nil
}

// evidenceErr makes a mismatched run permanent; anything else (engine
// unavailable, run not found yet) is retried within the attempt budget.
func (d Deliverer) evidenceErr(err error) error {
	if errors.Is(err, ErrIdentityMismatch) {
		return outbox.Permanent{Err: ErrIdentityMismatch}
	}
	return err
}

func (d Deliverer) signal(ctx context.Context, p customerservice.DecisionPayload) error {
	if _, err := d.load(ctx, p.Ref); err != nil {
		return err
	}
	err := d.Engine.SignalWorkflow(ctx, p.WorkflowID, "", DecisionSignal, p)
	var nf *serviceerror.NotFound
	if !errors.As(err, &nf) {
		return err
	}
	// The run has finished (the timer path already resolved the decision) or
	// has not started yet; only the first is a delivered outcome.
	desc, derr := d.Engine.DescribeWorkflowExecution(ctx, p.WorkflowID, "")
	if derr == nil && desc.GetWorkflowExecutionInfo().GetStatus() != enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING {
		return nil
	}
	if r, lerr := d.Worker.LoadExecution(ctx, p.Ref); lerr == nil && customerservice.Terminal(r.State) {
		return nil
	}
	return fmt.Errorf("workflow not running yet: %w", err)
}

// OnDead records the safe business failure for an undeliverable start; a
// lost decision signal needs nothing, because the approval timer resolves
// the committed decision from the database. A start the engine verifiably
// accepted is not discarded: its run is bound and the command is settled as
// delivered (outbox.ErrSettled) instead of failing the execution.
func (d Deliverer) OnDead(ctx context.Context, c outbox.Command) error {
	if c.Kind != KindStart {
		return nil
	}
	var p customerservice.StartPayload
	if err := json.Unmarshal(c.Payload, &p); err != nil || !d.matches(c, p.Ref, p.WorkflowID) {
		return nil // foreign command: never write business state for it
	}
	x, err := d.Worker.ExecutionForRecovery(ctx, p.Ref.ExecutionID)
	if err != nil {
		return err
	}
	if x.WorkflowRunID == "" && !customerservice.Terminal(x.State) && x.RequestHash == p.Ref.RequestHash {
		run, derr := discoverRun(ctx, d.Engine, d.TaskQueue, x.Execution)
		switch {
		case derr == nil:
			if err := d.Worker.RecordWorkflowRun(ctx, p.Ref, p.WorkflowID, run.RunID); err != nil {
				return err
			}
			return outbox.ErrSettled
		case !errors.Is(derr, ErrNoRun) && !errors.Is(derr, ErrIdentityMismatch) && !errors.Is(derr, ErrAmbiguousRun):
			return derr // engine evidence unavailable: retried after the lease
		}
	} else if x.WorkflowRunID != "" {
		return outbox.ErrSettled // the accepted run is already bound
	}
	_, err = d.Worker.RecordFailure(ctx, p.Ref, customerservice.ErrorStartFailed)
	if errors.Is(err, customerservice.ErrNonRetryable) {
		return nil
	}
	return err
}
