// Command worker is the trusted Temporal worker of one environment
// (RDV2-WS-P04). It polls only the environment's namespace and versioned
// task queue, after verifying database ownership and schema version.
//
// Subcommands:
//
//	worker                        run the worker
//	worker healthcheck            container healthcheck (loopback only)
//	worker diagnose               outbox backlog and open executions vs engine state
//	worker reconcile <execution>  scoped, idempotent projection reconciliation
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/worker"

	"github.com/guiofsaints/rdv2-lab/apps/worker/internal/runtime"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "healthcheck" {
		os.Exit(runtime.Healthcheck())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	var err error
	switch {
	case len(args) == 0:
		err = run(ctx)
	case len(args) == 1 && args[0] == "diagnose":
		err = withRuntime(ctx, "worker-diagnose", diagnose)
	case len(args) == 2 && args[0] == "reconcile":
		err = withRuntime(ctx, "worker-reconcile", func(ctx context.Context, r *runtime.Runtime) error { return reconcile(ctx, r, args[1]) })
	default:
		err = errors.New("usage: worker [healthcheck | diagnose | reconcile <execution-id>]")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func withRuntime(ctx context.Context, component string, f func(context.Context, *runtime.Runtime) error) error {
	r, err := runtime.Start(ctx, component)
	if err != nil {
		return err
	}
	defer r.Close()
	return f(ctx, r)
}

func run(ctx context.Context) error {
	r, err := runtime.Start(ctx, "worker")
	if err != nil {
		return err
	}
	defer r.Close()
	queue := r.Env.Isolation.Workflow.TaskQueue
	w := worker.New(r.Temporal, queue, worker.Options{
		// P04 local profile: one worker process, one activity at a time;
		// durable claims and finite retries still bound every activity.
		MaxConcurrentActivityExecutionSize:     1,
		MaxConcurrentWorkflowTaskExecutionSize: 2,
		WorkerStopTimeout:                      10 * time.Second,
	})
	temporaladapter.Register(w, &temporaladapter.Activities{Worker: r.Capability})
	if err := w.Start(); err != nil {
		return err
	}
	defer w.Stop()
	r.SetReady(true)
	r.Logger.InfoContext(ctx, "worker started", "namespace", r.Env.Isolation.Workflow.Namespace, "task_queue", queue,
		"workflow_type", temporaladapter.WorkflowType)
	r.ServeHealth(ctx)
	return nil
}

type report struct {
	EnvironmentID string        `json:"environmentId"`
	OutboxOpen    int           `json:"outboxOpen"`
	OutboxDead    int           `json:"outboxDead"`
	Executions    []execOutcome `json:"executions"`
}

type execOutcome struct {
	ExecutionID string `json:"executionId"`
	State       string `json:"state"`
	Engine      string `json:"engine"`
	Action      string `json:"action,omitempty"`
}

// engineState reports the engine's view of one recorded workflow run. A
// described run whose identity differs from the recorded one is reported as
// "mismatched".
func engineState(ctx context.Context, r *runtime.Runtime, workflowID, runID string) (string, error) {
	d, err := r.Temporal.DescribeWorkflow(ctx, workflowID, runID)
	var nf *serviceerror.NotFound
	if errors.As(err, &nf) {
		return "not_found", nil
	}
	if err != nil {
		return "", err
	}
	info := d.RawResponse.GetWorkflowExecutionInfo()
	if info.GetExecution().GetWorkflowId() != workflowID || info.GetExecution().GetRunId() != runID {
		return "mismatched", nil
	}
	return enumspb.WorkflowExecutionStatus_name[int32(info.GetStatus())], nil
}

const running = "Running"

// diagnose lists discrepancies without changing anything.
func diagnose(ctx context.Context, r *runtime.Runtime) error {
	open, dead, err := outbox.Store{Pool: r.Pool, EnvironmentID: r.Env.ID}.Backlog(ctx)
	if err != nil {
		return err
	}
	rep := report{EnvironmentID: r.Env.ID, OutboxOpen: open, OutboxDead: dead, Executions: []execOutcome{}}
	execs, err := r.Capability.OpenExecutionsWithRun(ctx, 200)
	if err != nil {
		return err
	}
	for _, e := range execs {
		s, err := engineState(ctx, r, e.WorkflowID, e.WorkflowRunID)
		if err != nil {
			return err
		}
		o := execOutcome{ExecutionID: e.ExecutionID, State: e.State, Engine: s}
		if s != running {
			o.Action = "reconcile"
		}
		rep.Executions = append(rep.Executions, o)
	}
	return json.NewEncoder(os.Stdout).Encode(rep)
}

// reconcile closes the projection of one open execution whose recorded
// workflow run is verifiably closed: it records workflow_finalization_failed
// through the application's transition logic (never over a terminal state).
// It never starts a run, creates an effect or resets a budget; a running,
// mismatched or unverifiable run is refused; running it again changes
// nothing.
func reconcile(ctx context.Context, r *runtime.Runtime, executionID string) error {
	execs, err := r.Capability.OpenExecutionsWithRun(ctx, 1000)
	if err != nil {
		return err
	}
	out := execOutcome{ExecutionID: executionID, State: "not_open", Engine: "unchecked", Action: "none"}
	var refused error
	for _, e := range execs {
		if e.ExecutionID != executionID {
			continue
		}
		s, err := engineState(ctx, r, e.WorkflowID, e.WorkflowRunID)
		if err != nil {
			return err
		}
		out.State, out.Engine = e.State, s
		if s == running || s == "mismatched" || s == "not_found" {
			out.Action = "refused"
			refused = fmt.Errorf("reconcile refused: recorded run is %s", s)
			break
		}
		ref := customerservice.ExecutionRef{EnvironmentID: e.EnvironmentID, TenantID: e.TenantID, ExecutionID: e.ExecutionID,
			SubjectID: e.SubjectID, RequestHash: e.RequestHash}
		res, err := r.Capability.RecordFailure(ctx, ref, customerservice.ErrorFinalizationFailed)
		if err != nil {
			return err
		}
		out.State, out.Action = res.State, "recorded_"+res.ErrorCode
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		return err
	}
	return refused
}
