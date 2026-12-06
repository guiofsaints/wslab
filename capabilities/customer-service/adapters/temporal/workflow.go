// Package temporal is the customer-service workflow adapter (RDV2-WS-P04,
// ADR-0006 A2): the deterministic FollowupWorkflow, its activities (thin
// calls into the capability's Worker facade) and the outbox deliverer that
// starts and signals workflows.
//
// Temporal owns orchestration only: waiting, timers, retries and restarts.
// Every business decision, deadline, attempt and effect is decided inside a
// PostgreSQL transaction by the capability; workflow history carries only
// the bounded execution reference and step results, never the instruction,
// prompt, model output, tokens or credentials.
package temporal

import (
	"errors"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// Pinned workflow identity. A new incompatible workflow needs a new type,
// task queue suffix and agent/workflow version; there is no hot reload.
const (
	WorkflowType   = "FollowupWorkflow@1"
	DecisionSignal = "followup.decision.v1"
	// ErrTypeNonRetryable is the application error type that stops retries.
	ErrTypeNonRetryable = "NonRetryable"
	// ErrTypeFinalization marks a workflow that could not record its safe
	// terminal state: the projection needs `make reconcile-execution`.
	ErrTypeFinalization = "ProjectionReconciliationRequired"
)

// Bounded activity profiles.
var (
	dbActivity = workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 10 * time.Second,
			MaximumAttempts: 5, NonRetryableErrorTypes: []string{ErrTypeNonRetryable}},
	}
	// Preparation covers one tool read and one model call, each bounded by
	// its own persisted attempt deadline inside the 90-second window.
	prepActivity = workflow.ActivityOptions{
		StartToCloseTimeout: 75 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumInterval: 10 * time.Second,
			MaximumAttempts: 3, NonRetryableErrorTypes: []string{ErrTypeNonRetryable}},
	}
)

// Result is the workflow result (bounded identifiers only).
type Result struct {
	State      string `json:"state"`
	ErrorCode  string `json:"errorCode,omitempty"`
	FollowupID string `json:"followupId,omitempty"`
}

// minWait absorbs clock skew between the engine and the database clock: a
// timer that fires just before the database deadline re-arms briefly and
// the database resolver decides again.
const minWait = time.Second

// FollowupWorkflow drives one execution to a safe terminal state. It makes
// no network, SQL or model call itself.
func FollowupWorkflow(ctx workflow.Context, in customerservice.StartPayload) (Result, error) {
	info := workflow.GetInfo(ctx)
	if in.Version != 1 || in.WorkflowID != info.WorkflowExecution.ID ||
		in.WorkflowID != customerservice.WorkflowID(in.Ref.EnvironmentID, in.Ref.ExecutionID) {
		return Result{}, temporal.NewNonRetryableApplicationError("workflow input does not match its identity", ErrTypeNonRetryable, nil)
	}
	ref := in.Ref
	db := workflow.WithActivityOptions(ctx, dbActivity)
	prep := workflow.WithActivityOptions(ctx, prepActivity)
	var a *Activities

	var r customerservice.StepResult
	if err := workflow.ExecuteActivity(db, a.RecordWorkflowRun, ref, info.WorkflowExecution.ID, info.WorkflowExecution.RunID).Get(ctx, nil); err != nil {
		return finalize(ctx, db, ref, customerservice.ErrorStartFailed, err)
	}
	if err := workflow.ExecuteActivity(db, a.LoadExecution, ref).Get(ctx, &r); err != nil {
		return finalize(ctx, db, ref, customerservice.ErrorPreparationFailed, err)
	}
	signals := workflow.GetSignalChannel(ctx, DecisionSignal)
	for !customerservice.Terminal(r.State) {
		var err error
		switch r.State {
		case customerservice.StateRequested, customerservice.StateRunning:
			if err = workflow.ExecuteActivity(prep, a.PrepareProposal, ref).Get(ctx, &r); err != nil {
				return finalize(ctx, db, ref, customerservice.ErrorPreparationFailed, err)
			}
		case customerservice.StateAwaiting:
			if r, err = awaitDecision(ctx, db, signals, ref); err != nil {
				return finalize(ctx, db, ref, customerservice.ErrorCompletionFailed, err)
			}
		case customerservice.StateScheduled:
			if err = workflow.ExecuteActivity(db, a.CompleteFollowup, ref).Get(ctx, &r); err != nil {
				return finalize(ctx, db, ref, customerservice.ErrorCompletionFailed, err)
			}
			if r.State == customerservice.StateScheduled { // due time not reached: durable timer
				if err := workflow.Sleep(ctx, max(r.DueAt.Sub(workflow.Now(ctx)), minWait)); err != nil {
					return Result{}, err
				}
			}
		default:
			return Result{}, temporal.NewNonRetryableApplicationError("unknown execution state", ErrTypeNonRetryable, nil)
		}
	}
	return Result{State: r.State, ErrorCode: r.ErrorCode, FollowupID: r.FollowupID}, nil
}

// awaitDecision asks the database resolver first, then waits for a decision
// signal or the approval deadline, whichever comes first, and asks again.
// The signal is only a wake-up: its payload is never trusted as a decision.
func awaitDecision(ctx, db workflow.Context, signals workflow.ReceiveChannel, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	var a *Activities
	for {
		var r customerservice.StepResult
		if err := workflow.ExecuteActivity(db, a.ResolveDecisionOrExpire, ref).Get(ctx, &r); err != nil {
			return r, err
		}
		if r.Outcome != customerservice.OutcomePending {
			return r, nil
		}
		timerCtx, cancel := workflow.WithCancel(ctx)
		timer := workflow.NewTimer(timerCtx, max(r.ExpiresAt.Sub(workflow.Now(ctx)), minWait))
		sel := workflow.NewSelector(ctx)
		sel.AddFuture(timer, func(workflow.Future) {})
		sel.AddReceive(signals, func(c workflow.ReceiveChannel, _ bool) {
			var p customerservice.DecisionPayload
			c.Receive(ctx, &p)
		})
		sel.Select(ctx)
		cancel()
	}
}

// finalize records a guarded safe failure (never over success). If that is
// impossible the workflow fails with ErrTypeFinalization and the execution
// stays visible for scoped reconciliation.
func finalize(ctx, db workflow.Context, ref customerservice.ExecutionRef, code string, cause error) (Result, error) {
	var appErr *temporal.ApplicationError
	if errors.As(cause, &appErr) && appErr.Type() == ErrTypeNonRetryable {
		// A reference that does not match its execution must not write.
		return Result{}, temporal.NewNonRetryableApplicationError("execution reference rejected", ErrTypeNonRetryable, nil)
	}
	var a *Activities
	var r customerservice.StepResult
	if err := workflow.ExecuteActivity(db, a.RecordFailure, ref, code).Get(ctx, &r); err != nil {
		return Result{}, temporal.NewNonRetryableApplicationError("failure could not be recorded", ErrTypeFinalization, nil)
	}
	return Result{State: r.State, ErrorCode: r.ErrorCode, FollowupID: r.FollowupID}, nil
}

func workflowOptions() workflow.RegisterOptions { return workflow.RegisterOptions{Name: WorkflowType} }

// Register adds the pinned workflow and its activities to a worker.
func Register(w worker.Registry, acts *Activities) {
	w.RegisterWorkflowWithOptions(FollowupWorkflow, workflowOptions())
	w.RegisterActivity(acts)
}
