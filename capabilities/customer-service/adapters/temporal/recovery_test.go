package temporal

import (
	"context"
	"errors"
	"testing"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// RDV2-WS-P04-CORRECTIONS F01: control flow uses the typed status; only a
// recognized closed status of this workflow is closed.
func TestClosedRecognizesOnlyClosedStatuses(t *testing.T) {
	closed := map[enumspb.WorkflowExecutionStatus]bool{
		enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED: true, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED: true,
		enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED: true, enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED: true,
		enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT: true,
	}
	for v := range enumspb.WorkflowExecutionStatus_name {
		s := enumspb.WorkflowExecutionStatus(v)
		if Closed(s) != closed[s] {
			t.Errorf("%s: closed=%v", s, Closed(s))
		}
	}
	for _, s := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING, enumspb.WORKFLOW_EXECUTION_STATUS_PAUSED,
		enumspb.WORKFLOW_EXECUTION_STATUS_UNSPECIFIED, enumspb.WORKFLOW_EXECUTION_STATUS_CONTINUED_AS_NEW, enumspb.WorkflowExecutionStatus(99)} {
		if Closed(s) {
			t.Errorf("%d must not be closed", s)
		}
	}
}

func recoveryFixture(t *testing.T, state, run, start string) (*fakeWorker, *fakeEngine, Recovery) {
	t.Helper()
	w := &fakeWorker{state: state, run: run, start: start}
	e := &fakeEngine{}
	return w, e, Recovery{Engine: e, Worker: w, TaskQueue: queue}
}

// F01/F02/F06: reconcile looks the execution up by exact ID, returns a
// terminal result unchanged without the engine, refuses every active,
// queued, missing, ambiguous, foreign or unverifiable case without any
// write, and repairs only a verified closed run (binding it first when the
// execution was unbound).
func TestReconcileGuards(t *testing.T) {
	ctx := context.Background()
	refused := func(name string, w *fakeWorker, rc Recovery, wantOutcome string, wantBinds int) {
		t.Helper()
		o, err := rc.Reconcile(ctx, testExec)
		if !errors.Is(err, ErrRefused) || o.Outcome != wantOutcome || len(w.failed) != 0 || w.binds != wantBinds {
			t.Errorf("%s: outcome %+v err %v failed %v binds %d", name, o, err, w.failed, w.binds)
		}
	}

	// Absent in this environment (unknown ID, or a row of another environment).
	w, _, rc := recoveryFixture(t, customerservice.StateAwaiting, "run-1", "delivered")
	w.missing = true
	refused("absent", w, rc, "absent", 0)

	// Terminal: unchanged, engine not consulted (history may be gone).
	w, e, rc := recoveryFixture(t, customerservice.StateSucceeded, "run-1", "delivered")
	e.descErr = errors.New("engine must not be called")
	if o, err := rc.Reconcile(ctx, testExec); err != nil || o.Outcome != "terminal_unchanged" || len(w.failed) != 0 {
		t.Errorf("terminal: %+v %v", o, err)
	}
	// Unbound terminal success, no engine history: unchanged as well.
	_, e, rc = recoveryFixture(t, customerservice.StateSucceeded, "", "delivered")
	e.descErr = errors.New("engine must not be called")
	if o, err := rc.Reconcile(ctx, testExec); err != nil || o.Outcome != "terminal_unchanged" {
		t.Errorf("unbound terminal: %+v %v", o, err)
	}

	// Start still owned by the dispatcher.
	for _, st := range []string{"pending", "inflight"} {
		w, _, rc = recoveryFixture(t, customerservice.StateRequested, "", st)
		refused("queued "+st, w, rc, "start_queued", 0)
	}

	// Bound run that is running, or open with another or unknown status.
	for _, st := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING, enumspb.WORKFLOW_EXECUTION_STATUS_PAUSED,
		enumspb.WORKFLOW_EXECUTION_STATUS_UNSPECIFIED, enumspb.WORKFLOW_EXECUTION_STATUS_CONTINUED_AS_NEW, enumspb.WorkflowExecutionStatus(42)} {
		want := "unexpected_status"
		if st == enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING {
			want = "active_run"
		}
		for _, state := range []string{customerservice.StateAwaiting, customerservice.StateScheduled} {
			w, e, rc = recoveryFixture(t, state, "run-1", "delivered")
			e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", st), "run-1"
			refused(st.String()+" "+state, w, rc, want, 0)
		}
	}

	// Bound run not found, mismatched or engine inspection failed.
	w, _, rc = recoveryFixture(t, customerservice.StateScheduled, "run-1", "delivered")
	refused("bound run not found", w, rc, "unverifiable", 0)
	for name, info := range map[string]func() (string, string){
		"other type":  func() (string, string) { return "OtherWorkflow", queue },
		"other queue": func() (string, string) { return WorkflowType, "rdv2-local-b-followups-v1" },
	} {
		typ, q := info()
		w, e, rc = recoveryFixture(t, customerservice.StateScheduled, "run-1", "delivered")
		e.desc, e.runID = describe(t, typ, q, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1"
		refused(name, w, rc, "unverifiable", 0)
	}
	w, e, rc = recoveryFixture(t, customerservice.StateScheduled, "run-1", "delivered")
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:other", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1"
	refused("other request hash", w, rc, "unverifiable", 0)
	w, e, rc = recoveryFixture(t, customerservice.StateScheduled, "run-1", "delivered")
	e.descErr = serviceerror.NewUnavailable("engine down")
	refused("engine unavailable", w, rc, "unverifiable", 0)

	// Unbound delivered start: no run, several runs, foreign run.
	w, _, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
	refused("no run", w, rc, "unverifiable", 0)
	for name, listed := range map[string][]string{"second run listed": {"run-1", "run-0"}, "other run listed": {"run-0"}} {
		w, e, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
		e.desc, e.runID, e.listed = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1", listed
		refused("ambiguous: "+name, w, rc, "unverifiable", 0)
	}
	w, e, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:other", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1"
	refused("foreign unbound run", w, rc, "unverifiable", 0)
	// Visibility not caught up yet: the engine's own record of the workflow
	// ID still finds and verifies the run.
	w, e, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
	e.desc, e.runID, e.listed = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1", []string{}
	if o, err := rc.Reconcile(ctx, testExec); err != nil || o.Binding != "recorded" || w.run != "run-1" || len(w.failed) != 1 {
		t.Errorf("visibility lag: %+v %v", o, err)
	}
	// Unbound with a verified active run: bound, still refused.
	w, e, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING), "run-1"
	refused("unbound active", w, rc, "active_run", 1)
	if w.run != "run-1" {
		t.Error("verified active run not bound")
	}

	// Recognized closed runs are repaired once; a second call is unchanged.
	for _, st := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED, enumspb.WORKFLOW_EXECUTION_STATUS_FAILED,
		enumspb.WORKFLOW_EXECUTION_STATUS_CANCELED, enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED, enumspb.WORKFLOW_EXECUTION_STATUS_TIMED_OUT} {
		for _, bound := range []string{"run-1", ""} {
			w, e, rc = recoveryFixture(t, customerservice.StateRequested, bound, "delivered")
			e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", st), "run-1"
			o, err := rc.Reconcile(ctx, testExec)
			if err != nil || o.Outcome != "recorded_"+customerservice.ErrorFinalizationFailed || w.run != "run-1" ||
				len(w.failed) != 1 || w.failed[0] != customerservice.ErrorFinalizationFailed {
				t.Errorf("%s bound=%q: %+v %v run=%q failed=%v", st, bound, o, err, w.run, w.failed)
			}
			if o, err := rc.Reconcile(ctx, testExec); err != nil || o.Outcome != "terminal_unchanged" || len(w.failed) != 1 {
				t.Errorf("%s second: %+v %v", st, o, err)
			}
		}
	}
	// A different existing binding is never overwritten.
	w, e, rc = recoveryFixture(t, customerservice.StateRequested, "", "delivered")
	e.desc, e.runID = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), "run-1"
	w.bindErr = customerservice.ErrNonRetryable
	if _, err := rc.Reconcile(ctx, testExec); !errors.Is(err, ErrRefused) || len(w.failed) != 0 {
		t.Errorf("binding conflict: %v failed=%v", err, w.failed)
	}
}

// F01/F06: the bounded diagnostic includes unbound executions, discloses
// truncation, and recommends reconcile exactly where reconcile acts.
func TestDiagnoseIsBoundedAndConsistent(t *testing.T) {
	e := &fakeEngine{desc: describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING), runID: "run-1"}
	mk := func(run, start string) customerservice.Recovery {
		w := &fakeWorker{state: customerservice.StateAwaiting, run: run, start: start}
		return w.recovery()
	}
	w := &fakeWorker{open: []customerservice.Recovery{mk("run-1", "delivered"), mk("", "pending"), mk("", "delivered")}}
	rc := Recovery{Engine: e, Worker: w, TaskQueue: queue}
	rep, err := rc.Diagnose(context.Background(), 2)
	if err != nil || !rep.Truncated || len(rep.Executions) != 2 || rep.Limit != 2 {
		t.Fatalf("truncation: %+v %v", rep, err)
	}
	if rep.Executions[0].Finding != "active_run" || rep.Executions[0].Action != "" || rep.Executions[1].Finding != "start_queued" {
		t.Fatalf("findings: %+v", rep.Executions)
	}
	rep, _ = rc.Diagnose(context.Background(), 10)
	if rep.Truncated || rep.Executions[2].Finding != "unbound_active_run" || rep.Executions[2].Action != "" {
		t.Fatalf("unbound active: %+v", rep)
	}
	e.desc = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_PAUSED)
	rep, _ = rc.Diagnose(context.Background(), 10)
	if rep.Executions[0].Finding != "unexpected_status" || rep.Executions[0].Action != "inspect" ||
		rep.Executions[2].Finding != "unexpected_status" || rep.Executions[2].Action != "inspect" {
		t.Fatalf("paused: %+v", rep.Executions)
	}
	e.desc = describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED)
	rep, _ = rc.Diagnose(context.Background(), 10)
	if rep.Executions[0].Action != "reconcile" || rep.Executions[0].Finding != "closed_run" ||
		rep.Executions[2].Action != "reconcile" || rep.Executions[2].Finding != "unbound_closed_run" || w.binds != 0 {
		t.Fatalf("closed: %+v binds=%d", rep.Executions, w.binds)
	}
	e.descErr = serviceerror.NewUnavailable("down")
	rep, _ = rc.Diagnose(context.Background(), 10)
	if rep.Executions[0].Action != "inspect" || rep.Executions[0].Finding != "unverifiable" {
		t.Fatalf("unverifiable: %+v", rep.Executions[0])
	}
}
