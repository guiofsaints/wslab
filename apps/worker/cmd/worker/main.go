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
//	worker live-permit <execution>
//	                              live permit, engine run and dispatches (read-only)
//	worker resolve-permit -execution <id> -generation <n> -resolution <r>
//	       -operator <name> -note <text> [-evidence-ref <ref>] < snapshot.json
//	                              evidence-bound release of an uncertain permit;
//	                              the Docker retirement snapshot comes on stdin
//	                              (ops/rdv2.sh resolve-live-permit gathers it)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.temporal.io/sdk/worker"

	"github.com/guiofsaints/rdv2-lab/apps/worker/internal/runtime"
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
	case len(args) == 2 && args[0] == "live-permit":
		err = withRuntime(ctx, "worker-live-permit", func(ctx context.Context, r *runtime.Runtime) error {
			out, err := recovery(r).PermitCase(ctx, args[1])
			return report(out, out.ExecutionID != "", err)
		})
	case len(args) > 1 && args[0] == "resolve-permit":
		var rq temporaladapter.PermitRequest
		if rq, err = permitRequest(args[1:]); err == nil {
			err = withRuntime(ctx, "worker-resolve-permit", func(ctx context.Context, r *runtime.Runtime) error {
				snap, err := runtime.ReadDockerSnapshot(os.Stdin)
				if err != nil {
					return err
				}
				out, err := recovery(r).ResolvePermit(ctx, rq, snap)
				return report(out, out.ExecutionID != "", err)
			})
		}
	default:
		err = errors.New("usage: worker [healthcheck | diagnose | reconcile <execution-id> | live-permit <execution-id> | resolve-permit <flags>]")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func withRuntime(ctx context.Context, component string, f func(context.Context, *runtime.Runtime) error) error {
	r, err := runtime.StartCommand(ctx, component)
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
	temporaladapter.Register(w, &temporaladapter.Activities{Worker: r.Capability,
		EffectCommitted: r.TestBarrier("worker.effect.committed")})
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

func recovery(r *runtime.Runtime) temporaladapter.Recovery {
	return temporaladapter.Recovery{Engine: r.Temporal, Worker: r.Capability, TaskQueue: r.Env.Isolation.Workflow.TaskQueue}
}

// diagnoseLimit bounds the diagnostic listing; truncation is reported.
const diagnoseLimit = 200

// diagnose lists open executions and their engine evidence (bounded,
// read-only) with the outbox backlog.
func diagnose(ctx context.Context, r *runtime.Runtime) error {
	open, dead, err := outbox.Store{Pool: r.Pool, EnvironmentID: r.Env.ID}.Backlog(ctx)
	if err != nil {
		return err
	}
	rep, err := recovery(r).Diagnose(ctx, diagnoseLimit)
	if err != nil {
		return err
	}
	rep.EnvironmentID, rep.OutboxOpen, rep.OutboxDead = r.Env.ID, open, dead
	return json.NewEncoder(os.Stdout).Encode(rep)
}

// reconcile repairs the projection of one execution of this environment,
// looked up by its exact ID (see temporaladapter.Recovery.Reconcile). It
// prints the outcome and fails when it was refused.
func reconcile(ctx context.Context, r *runtime.Runtime, executionID string) error {
	out, err := recovery(r).Reconcile(ctx, executionID)
	if out.ExecutionID != "" {
		if perr := json.NewEncoder(os.Stdout).Encode(out); perr != nil {
			return perr
		}
	}
	return err
}

// permitRequest parses the resolve-permit flags; every one but
// -evidence-ref is required.
func permitRequest(args []string) (temporaladapter.PermitRequest, error) {
	var rq temporaladapter.PermitRequest
	fs := flag.NewFlagSet("resolve-permit", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&rq.ExecutionID, "execution", "", "execution ID")
	fs.Int64Var(&rq.Generation, "generation", 0, "permit generation")
	fs.StringVar(&rq.Resolution, "resolution", "", "known_completion | provider_evidence | retired_without_send")
	fs.StringVar(&rq.EvidenceRef, "evidence-ref", "", "bounded operator evidence reference (required for provider_evidence)")
	fs.StringVar(&rq.Note, "note", "", "operator note, 8-240 characters")
	fs.StringVar(&rq.Actor, "operator", "", "operator name")
	if err := fs.Parse(args); err != nil {
		return rq, err
	}
	if fs.NArg() != 0 || rq.ExecutionID == "" || rq.Generation <= 0 || rq.Resolution == "" || rq.Note == "" || rq.Actor == "" {
		return rq, errors.New("resolve-permit needs -execution, -generation, -resolution, -note and -operator")
	}
	return rq, nil
}

// report prints the outcome as JSON when there is one and returns err; a
// refusal is named as a permit refusal (its finding is in the outcome).
func report(out any, print bool, err error) error {
	if print {
		if perr := json.NewEncoder(os.Stdout).Encode(out); perr != nil {
			return perr
		}
	}
	if errors.Is(err, temporaladapter.ErrRefused) {
		return errors.New("live permit command refused (see the finding)")
	}
	return err
}
