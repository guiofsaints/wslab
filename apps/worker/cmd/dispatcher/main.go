// Command dispatcher delivers the environment's transactional outbox to its
// Temporal namespace (RDV2-WS-P04): leased claims, fenced acknowledgments,
// bounded retries and a dead state that records a safe business failure.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/guiofsaints/rdv2-lab/apps/worker/internal/runtime"
	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/internal/platform/outbox"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		os.Exit(runtime.Healthcheck())
	}
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: dispatcher [healthcheck]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "dispatcher:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	r, err := runtime.Start(ctx, "dispatcher")
	if err != nil {
		return err
	}
	defer r.Close()
	d := temporaladapter.Deliverer{Engine: r.Temporal, Worker: r.Capability, EnvironmentID: r.Env.ID,
		TaskQueue: r.Env.Isolation.Workflow.TaskQueue, StartAccepted: r.TestBarrier("dispatcher.start.accepted")}
	disp := outbox.Dispatcher{
		Store:   outbox.Store{Pool: r.Pool, EnvironmentID: r.Env.ID, Profile: outbox.DefaultProfile},
		Deliver: d, OnDead: d.OnDead, Logger: r.Logger, Owner: outbox.NewOwner(),
	}
	if err := r.RegisterProjection(); err != nil {
		return err
	}
	go r.ServeHealth(ctx)
	r.SetReady(true)
	r.Logger.InfoContext(ctx, "dispatcher started", "lease_owner", disp.Owner, "task_queue", d.TaskQueue)
	return disp.Run(ctx)
}
