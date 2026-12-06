package temporal

import (
	"context"
	"errors"
	"fmt"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/converter"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// Engine evidence errors (RDV2-WS-P04-CORRECTIONS F01/F02).
var (
	// ErrNoRun: the engine has no run for the execution's workflow ID.
	ErrNoRun = errors.New("no engine run for the workflow ID")
	// ErrAmbiguousRun: more than one run carries the workflow ID; P04 never
	// starts a second run (reject-duplicate, no Continue-As-New).
	ErrAmbiguousRun = errors.New("more than one engine run for the workflow ID")
)

// Run is one engine run whose identity was verified against the execution.
type Run struct {
	RunID  string
	Status enumspb.WorkflowExecutionStatus
}

// Closed reports whether a verified run reached a recognized closed status
// of FollowupWorkflow@1. RUNNING, PAUSED, UNSPECIFIED, unknown values and
// CONTINUED_AS_NEW (never used by this workflow, so it cannot prove that the
// execution stopped) are not closed.
func Closed(s enumspb.WorkflowExecutionStatus) bool {
	switch s {
	case enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED,
		enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED, enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED,
		enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT:
		return true
	}
	return false
}

// verifyRun describes the exact run and checks that it is this execution's:
// workflow ID, run ID, workflow type, task queue and the request hash
// recorded in its memo. The client is bound to the environment's namespace
// from trusted configuration.
func verifyRun(ctx context.Context, eng Engine, taskQueue, workflowID, requestHash, runID string) (Run, error) {
	if runID == "" {
		return Run{}, ErrIdentityMismatch
	}
	desc, err := eng.DescribeWorkflowExecution(ctx, workflowID, runID)
	if err != nil {
		return Run{}, err
	}
	info := desc.GetWorkflowExecutionInfo()
	var hash string
	if f := info.GetMemo().GetFields()[memoRequestHash]; f != nil {
		_ = converter.GetDefaultDataConverter().FromPayload(f, &hash)
	}
	if info.GetExecution().GetWorkflowId() != workflowID || info.GetExecution().GetRunId() != runID ||
		info.GetType().GetName() != WorkflowType || info.GetTaskQueue() != taskQueue || hash != requestHash {
		return Run{}, ErrIdentityMismatch
	}
	return Run{RunID: runID, Status: info.GetStatus()}, nil
}

// discoverRun finds the run of the execution's deterministic workflow ID
// and verifies it. Existence comes from the engine's own record of the
// workflow ID (describe without a run ID), which is consistent with an
// accepted start, unlike the eventually consistent visibility store; the
// visibility store is consulted only to refuse a second run. No run,
// several runs or a foreign run is refused.
func discoverRun(ctx context.Context, eng Engine, taskQueue string, e customerservice.Execution) (Run, error) {
	desc, err := eng.DescribeWorkflowExecution(ctx, e.WorkflowID, "")
	var nf *serviceerror.NotFound
	if errors.As(err, &nf) {
		return Run{}, ErrNoRun
	}
	if err != nil {
		return Run{}, err
	}
	runID := desc.GetWorkflowExecutionInfo().GetExecution().GetRunId()
	resp, err := eng.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{
		PageSize: 2, Query: fmt.Sprintf("WorkflowId = '%s'", e.WorkflowID)})
	if err != nil {
		return Run{}, err
	}
	for _, r := range resp.GetExecutions() {
		if r.GetExecution().GetRunId() != runID {
			return Run{}, ErrAmbiguousRun
		}
	}
	if len(resp.GetNextPageToken()) > 0 {
		return Run{}, ErrAmbiguousRun
	}
	return verifyRun(ctx, eng, taskQueue, e.WorkflowID, e.RequestHash, runID)
}

// Running reports the one open status that is a healthy active run.
func Running(s enumspb.WorkflowExecutionStatus) bool {
	return s == enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING
}

// engineText is the output form of a verification result.
func engineText(r Run, err error) string {
	var nf *serviceerror.NotFound
	switch {
	case err == nil:
		if n, ok := enumspb.WorkflowExecutionStatus_name[int32(r.Status)]; ok {
			return n
		}
		return fmt.Sprintf("UNKNOWN_STATUS_%d", int32(r.Status))
	case errors.As(err, &nf):
		return "not_found"
	case errors.Is(err, ErrIdentityMismatch):
		return "mismatched"
	case errors.Is(err, ErrNoRun):
		return "no_run"
	case errors.Is(err, ErrAmbiguousRun):
		return "ambiguous"
	default:
		return "unavailable"
	}
}

// Recovery reconciles and diagnoses executions of one environment against
// its engine (operator commands of the worker image; no public surface).
type Recovery struct {
	Engine    Engine
	Worker    customerservice.Worker
	TaskQueue string
}

// Outcome is the bounded, identifier-only result of reconcile or diagnose.
type Outcome struct {
	ExecutionID   string `json:"executionId"`
	State         string `json:"state,omitempty"`
	WorkflowRunID string `json:"workflowRunId,omitempty"`
	Engine        string `json:"engine"`
	Binding       string `json:"binding,omitempty"`
	Finding       string `json:"finding,omitempty"`
	Action        string `json:"action,omitempty"`
	Outcome       string `json:"outcome,omitempty"`
}

// ErrRefused reports a reconciliation that changed nothing because the
// engine evidence does not allow it.
var ErrRefused = errors.New("reconcile refused")

// inspect verifies the engine evidence of one open execution. With bind, a
// discovered and verified run of an unbound execution is recorded (never
// over a different binding).
func (rc Recovery) inspect(ctx context.Context, x customerservice.Recovery, bind bool) (Outcome, Run, error) {
	e := x.Execution
	o := Outcome{ExecutionID: e.ExecutionID, State: e.State, WorkflowRunID: e.WorkflowRunID}
	if e.WorkflowRunID != "" {
		run, err := verifyRun(ctx, rc.Engine, rc.TaskQueue, e.WorkflowID, e.RequestHash, e.WorkflowRunID)
		o.Engine = engineText(run, err)
		return o, run, err
	}
	run, err := discoverRun(ctx, rc.Engine, rc.TaskQueue, e)
	o.Engine = engineText(run, err)
	if err != nil {
		return o, run, err
	}
	o.WorkflowRunID = run.RunID
	o.Binding = "discovered"
	if bind {
		ref := customerservice.ExecutionRef{EnvironmentID: e.EnvironmentID, TenantID: e.TenantID, ExecutionID: e.ExecutionID,
			SubjectID: e.SubjectID, RequestHash: e.RequestHash}
		if err := rc.Worker.RecordWorkflowRun(ctx, ref, e.WorkflowID, run.RunID); err != nil {
			return o, run, err
		}
		o.Binding = "recorded"
	}
	return o, run, nil
}

// Reconcile closes the projection of one execution of this environment,
// looked up by its exact ID, whose verified run is closed: it records
// workflow_finalization_failed through the application's transition logic.
// A terminal execution is returned unchanged without consulting the engine
// (its history may be gone). An absent target, a queued start, an active
// run and missing, ambiguous or mismatched evidence are refused (ErrRefused)
// and change nothing, except that a verified run of an unbound execution is
// bound. A run that is open but not running (paused, unspecified,
// continued-as-new or unknown) is refused as unexpected_status. It never starts a run, creates an effect or resets a budget.
func (rc Recovery) Reconcile(ctx context.Context, executionID string) (Outcome, error) {
	x, err := rc.Worker.ExecutionForRecovery(ctx, executionID)
	if errors.Is(err, customerservice.ErrExecutionNotFound) {
		return Outcome{ExecutionID: executionID, Engine: "unchecked", Outcome: "absent"}, ErrRefused
	}
	if err != nil {
		return Outcome{}, err
	}
	if customerservice.Terminal(x.State) {
		return Outcome{ExecutionID: executionID, State: x.State, WorkflowRunID: x.WorkflowRunID, Engine: "unchecked",
			Outcome: "terminal_unchanged"}, nil
	}
	if x.WorkflowRunID == "" && (x.StartCommand == "pending" || x.StartCommand == "inflight") {
		// The dispatcher still owns the start; a run it accepted is bound by
		// its delivery before the command is acknowledged.
		return Outcome{ExecutionID: executionID, State: x.State, Engine: "unchecked", Outcome: "start_queued"}, ErrRefused
	}
	o, run, err := rc.inspect(ctx, x, true)
	switch {
	case err != nil:
		o.Outcome = "unverifiable"
		return o, fmt.Errorf("%w: %s", ErrRefused, o.Engine)
	case Running(run.Status):
		o.Outcome = "active_run"
		return o, fmt.Errorf("%w: run is %s", ErrRefused, o.Engine)
	case !Closed(run.Status):
		o.Outcome = "unexpected_status"
		return o, fmt.Errorf("%w: run is %s", ErrRefused, o.Engine)
	}
	res, err := rc.Worker.RecordFailure(ctx, refOf(x.Execution), customerservice.ErrorFinalizationFailed)
	if err != nil {
		return o, err
	}
	o.State, o.Outcome = res.State, "recorded_"+res.ErrorCode
	if res.ErrorCode != customerservice.ErrorFinalizationFailed {
		o.Outcome = "terminal_unchanged" // became terminal concurrently
	}
	return o, nil
}

func refOf(e customerservice.Execution) customerservice.ExecutionRef {
	return customerservice.ExecutionRef{EnvironmentID: e.EnvironmentID, TenantID: e.TenantID, ExecutionID: e.ExecutionID,
		SubjectID: e.SubjectID, RequestHash: e.RequestHash}
}

// Report is the bounded diagnostic of one environment.
type Report struct {
	EnvironmentID string    `json:"environmentId"`
	OutboxOpen    int       `json:"outboxOpen"`
	OutboxDead    int       `json:"outboxDead"`
	Limit         int       `json:"limit"`
	Truncated     bool      `json:"truncated"`
	Executions    []Outcome `json:"executions"`
}

// Diagnose lists up to limit open executions with their engine evidence and
// the finding reconcile would act on; it changes nothing. Its action is
// "reconcile" exactly when Reconcile would record the failure, and "inspect"
// when the evidence is missing, ambiguous or mismatched or the run is open
// but not running (paused, unspecified, continued-as-new or unknown).
func (rc Recovery) Diagnose(ctx context.Context, limit int) (Report, error) {
	rep := Report{Limit: limit, Executions: []Outcome{}}
	xs, err := rc.Worker.OpenExecutions(ctx, limit+1)
	if err != nil {
		return rep, err
	}
	if len(xs) > limit {
		xs, rep.Truncated = xs[:limit], true
	}
	for _, x := range xs {
		if x.WorkflowRunID == "" && (x.StartCommand == "pending" || x.StartCommand == "inflight") {
			rep.Executions = append(rep.Executions, Outcome{ExecutionID: x.ExecutionID, State: x.State, Engine: "unchecked", Finding: "start_queued"})
			continue
		}
		o, run, err := rc.inspect(ctx, x, false)
		switch {
		case err != nil:
			o.Finding, o.Action = "unverifiable", "inspect"
		case Running(run.Status) && o.Binding == "":
			o.Finding = "active_run"
		case Running(run.Status):
			o.Finding = "unbound_active_run"
		case !Closed(run.Status):
			o.Finding, o.Action = "unexpected_status", "inspect"
		case o.Binding == "":
			o.Finding, o.Action = "closed_run", "reconcile"
		default:
			o.Finding, o.Action = "unbound_closed_run", "reconcile"
		}
		rep.Executions = append(rep.Executions, o)
	}
	return rep, nil
}
