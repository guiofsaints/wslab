//go:build mcp && workflows

package mcplive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// WSLAB-P04-CORRECTIONS live checks on the selected environment's real
// engine, worker, dispatcher and database: reconciliation guards (F01),
// accepted-start binding and unbound-execution repair (F02/F06), and the
// pre-acknowledgment crash boundaries of P04-A05/A15 through the test-only
// barrier (WSLAB_TEST_BARRIER, honored only by local environment records).

// business is everything reconciliation and recovery must never change for
// an execution that is not repaired: state, decision, audit trail, effect
// and durable budgets/deadlines.
func business(t *testing.T, id string) string {
	return q(t, `SELECT concat_ws('|', e.state, coalesce(e.error_code, '-'), e.state_version, e.model_attempts, e.tool_attempts,
	  e.steps, e.preparation_deadline, coalesce(p.approval_expires_at::text, '-'),
	  (SELECT count(*) FROM wslab_customer_service.decisions d WHERE d.execution_id = e.execution_id),
	  (SELECT count(*) FROM wslab_customer_service.execution_events v WHERE v.execution_id = e.execution_id),
	  (SELECT count(*) FROM wslab_customer_service.followups f WHERE f.execution_id = e.execution_id))
	FROM wslab_customer_service.executions e LEFT JOIN wslab_customer_service.proposals p USING (execution_id)
	WHERE e.execution_id = '%s'`, id)
}

// startCommand is the start command's delivery record.
func startCommand(t *testing.T, id string) string {
	return q(t, `SELECT status || ':' || attempts || ':' || coalesce(last_error_code, '-') FROM integration.outbox
	  WHERE execution_id = '%s' AND kind = 'workflow.start'`, id)
}

// wslab runs an ops/wslab.sh command for the selected environment and
// returns its last stdout line and error (not fatal: refusals exit non-zero).
func wslab(t *testing.T, extraEnv []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"ops/wslab.sh"}, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), extraEnv...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	return lines[len(lines)-1], err
}

func reconcileExec(t *testing.T, id string) (string, error) {
	return wslab(t, []string{"EXECUTION_ID=" + id}, "reconcile-execution")
}

type diagExec struct {
	ExecutionID string `json:"executionId"`
	State       string `json:"state"`
	Engine      string `json:"engine"`
	Finding     string `json:"finding"`
	Action      string `json:"action"`
}

// diagnoseFor returns the bounded diagnostic entry for one execution (nil
// when the diagnostic does not list it).
func diagnoseFor(t *testing.T, id string) *diagExec {
	t.Helper()
	line, err := wslab(t, nil, "compose", "run", "--rm", "--no-deps", "-T", "worker", "diagnose")
	if err != nil {
		t.Fatalf("diagnose: %v (%s)", err, line)
	}
	var rep struct {
		Executions []diagExec `json:"executions"`
	}
	if err := json.Unmarshal([]byte(line), &rep); err != nil {
		t.Fatalf("diagnose output: %v", err)
	}
	for _, e := range rep.Executions {
		if e.ExecutionID == id {
			return &e
		}
	}
	return nil
}

func awaitEngineClosed(t *testing.T, wid, run string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		st := engineStatus(t, wid, run)
		if st != "WORKFLOW_EXECUTION_STATUS_RUNNING" {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatal("run did not close")
		}
		time.Sleep(5 * time.Second)
	}
}

// onlyRun returns the single engine run of a workflow ID (fails otherwise).
func onlyRun(t *testing.T, wid string) string {
	t.Helper()
	var runs []struct {
		Execution struct {
			RunID string `json:"runId"`
		} `json:"execution"`
	}
	out := temporalCLI(t, "workflow", "list", "--query", "WorkflowId='"+wid+"'", "-o", "json")
	if err := json.Unmarshal(out, &runs); err != nil || len(runs) != 1 {
		t.Fatalf("engine runs of %s: %d (%v)", wid, len(runs), err)
	}
	return runs[0].Execution.RunID
}

func awaitSQL(t *testing.T, timeout time.Duration, want, stmt string, args ...any) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		got := q(t, stmt, args...)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited for %q, last %q", want, got)
		}
		time.Sleep(time.Second)
	}
}

// barrier is one test-only process started with WSLAB_TEST_BARRIER.
type barrier struct {
	name, point, executionID string
}

// startBarrier starts a one-off worker or dispatcher container (same image,
// networks, secrets and record as the service) that blocks at point for the
// execution. The normal service must be stopped first.
func startBarrier(t *testing.T, service, point, executionID string) barrier {
	t.Helper()
	b := barrier{name: fmt.Sprintf("wslab-barrier-%s-%d", service, time.Now().UnixNano()), point: point, executionID: executionID}
	compose(t, "run", "-d", "--no-deps", "--name", b.name, "-e", "WSLAB_TEST_BARRIER="+point+":"+executionID, service)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", b.name).Run() })
	return b
}

// await waits for the process's own confirmation that the boundary was
// reached (a structured log line naming the point and execution).
func (b barrier) await(t *testing.T, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, _ := exec.Command("docker", "logs", b.name).CombinedOutput()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, `"msg":"test barrier reached"`) && strings.Contains(line, b.point) && strings.Contains(line, b.executionID) {
				return line
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("barrier %s not reached by %s", b.point, b.name)
	return ""
}

// kill interrupts the blocked process (SIGKILL) and returns its container ID.
func (b barrier) kill(t *testing.T) string {
	t.Helper()
	id, err := exec.Command("docker", "inspect", "-f", "{{.Id}}", b.name).Output()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("docker", "kill", b.name).CombinedOutput(); err != nil {
		t.Fatalf("kill %s: %v %s", b.name, err, out)
	}
	return strings.TrimSpace(string(id))[:12]
}

// P04-C02 (F01): reconciliation refuses a healthy active run, both while it
// awaits approval and while it is scheduled, and changes nothing.
func TestWorkflowCReconcileRefusesActiveRuns(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	id := s.requestHTTP(t, tok, dueIn(90*time.Second))
	s.awaitState(t, tok, id, 60*time.Second, "awaiting_approval")
	check := func(phase string) {
		before := business(t, id)
		if d := diagnoseFor(t, id); d == nil || d.Action != "" {
			t.Errorf("%s: diagnose must list the active run without an action: %+v", phase, d)
		}
		out, err := reconcileExec(t, id)
		if err == nil || !strings.Contains(out, `"outcome":"active_run"`) {
			t.Errorf("%s: reconcile did not refuse the active run: %v %s", phase, err, out)
		}
		if after := business(t, id); after != before {
			t.Fatalf("%s: refused reconcile changed the execution:\n before %s\n after  %s", phase, before, after)
		}
		if t.Failed() {
			t.FailNow()
		}
		milestone(t, "P04-C02 %s: active run refused (%s); state/decision/events/effect/budgets unchanged: %s", phase, out, before)
	}
	check("awaiting_approval")
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 30*time.Second, "scheduled")
	check("scheduled")
	s.awaitState(t, tok, id, 3*time.Minute, "succeeded")
	if effects(t, id) != "1" {
		t.Fatal("effect count after the refused reconciliations")
	}
}

// P04-C04 reproduction and repair: the start is delivered while the worker
// is paused, then the application database stays down through the run
// binding and failure-recording retries, so the engine closes the run.
// Before the correction the delivered start left the execution `requested`
// with no run binding, invisible to diagnose and reconcile. With the
// correction the dispatcher binds the run before acknowledging, so the
// closed run is listed and reconciled.
func TestWorkflowCUnboundStartAfterOutage(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	compose(t, "pause", "worker")
	paused := true
	dbDown := false
	t.Cleanup(func() {
		if dbDown {
			compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
		}
		if paused {
			compose(t, "unpause", "worker")
		}
	})
	id := s.requestHTTP(t, tok, dueIn(time.Minute))
	awaitSQL(t, 60*time.Second, "delivered", "SELECT status FROM integration.outbox WHERE execution_id = '%s' AND kind = 'workflow.start'", id)
	wid, bound := workflowID(t, id)
	run := onlyRun(t, wid)
	if bound != run {
		t.Fatalf("delivered start without its run binding: binding %q, run %s", bound, run)
	}
	before := business(t, id)
	milestone(t, "P04-C04 start delivered while the worker is paused: run %s accepted, recorded binding %q, start %s", run, bound, startCommand(t, id))
	compose(t, "stop", "postgres")
	dbDown = true
	compose(t, "unpause", "worker")
	paused = false
	closed := awaitEngineClosed(t, wid, run, 4*time.Minute)
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
	dbDown = false
	_, bound = workflowID(t, id)
	milestone(t, "P04-C04 outage outlasted binding and failure-recording retries: engine %s, application %s, recorded binding %q", closed, business(t, id), bound)
	if business(t, id) != before {
		t.Fatal("the outage changed the projection")
	}
	d := diagnoseFor(t, id)
	if d == nil || d.Finding != "closed_run" || d.Action != "reconcile" {
		t.Fatalf("diagnose does not expose the closed run of the delivered start: %+v", d)
	}
	first, err := reconcileExec(t, id)
	if err != nil || !strings.Contains(first, `"outcome":"recorded_workflow_finalization_failed"`) {
		t.Fatalf("first reconcile: %v %s", err, first)
	}
	second, err := reconcileExec(t, id)
	if err != nil || !strings.Contains(second, `"outcome":"terminal_unchanged"`) {
		t.Fatalf("second reconcile: %v %s", err, second)
	}
	if _, b := workflowID(t, id); b != run || state(t, id) != "failed" || effects(t, id) != "0" || runsOf(t, wid) != 1 {
		t.Fatalf("after reconcile: binding %s state %s effects %s", b, state(t, id), effects(t, id))
	}
	milestone(t, "P04-C04 diagnose %+v; reconcile: %s; then %s; binding %s, one run, no effect", *d, first, second, run)
}

// P04-C04 repair of an execution that already is in the legacy state
// (delivered start, closed matching run, no binding). WSLAB_LEGACY_EXECUTION_ID
// names one produced by the pre-correction implementation; otherwise a
// controlled fixture is made from a real run: the binding of a delivered,
// paused execution is cleared by the superuser (labeled in the milestone).
func TestWorkflowCLegacyUnboundRepair(t *testing.T) {
	s := load(t)
	id := os.Getenv("WSLAB_LEGACY_EXECUTION_ID")
	origin := "pre-correction implementation"
	if id == "" {
		origin = "controlled fixture (binding cleared by the superuser on a real run)"
		tok := s.apiToken(t)
		compose(t, "pause", "worker")
		paused := true
		t.Cleanup(func() {
			if paused {
				compose(t, "unpause", "worker")
			}
		})
		id = s.requestHTTP(t, tok, dueIn(time.Minute))
		awaitSQL(t, 60*time.Second, "delivered", "SELECT status FROM integration.outbox WHERE execution_id = '%s' AND kind = 'workflow.start'", id)
		wid, _ := workflowID(t, id)
		run := onlyRun(t, wid)
		q(t, `BEGIN; SET LOCAL session_replication_role = replica;
		  UPDATE wslab_customer_service.executions SET workflow_run_id = NULL WHERE execution_id = '%s'; COMMIT;`, id)
		compose(t, "stop", "postgres")
		compose(t, "unpause", "worker")
		paused = false
		awaitEngineClosed(t, wid, run, 4*time.Minute)
		compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
	}
	wid, bound := workflowID(t, id)
	before := business(t, id)
	if bound != "" || startCommand(t, id)[:9] != "delivered" || state(t, id) != "requested" {
		t.Fatalf("not the legacy state: binding %q start %s state %s", bound, startCommand(t, id), state(t, id))
	}
	run := onlyRun(t, wid)
	milestone(t, "P04-C04 legacy state (%s): execution %s requested, start %s, binding NULL, engine run %s %s",
		origin, id, startCommand(t, id), run, engineStatus(t, wid, run))
	d := diagnoseFor(t, id)
	if d == nil || d.Action != "reconcile" || d.Finding != "unbound_closed_run" {
		t.Fatalf("diagnose: %+v", d)
	}
	first, err := reconcileExec(t, id)
	if err != nil || !strings.Contains(first, `"outcome":"recorded_workflow_finalization_failed"`) {
		t.Fatalf("first reconcile: %v %s", err, first)
	}
	second, err := reconcileExec(t, id)
	if err != nil || !strings.Contains(second, `"outcome":"terminal_unchanged"`) {
		t.Fatalf("second reconcile: %v %s", err, second)
	}
	_, bound = workflowID(t, id)
	if bound != run || state(t, id) != "failed" || effects(t, id) != "0" || runsOf(t, wid) != 1 || startCommand(t, id)[:9] != "delivered" {
		t.Fatalf("after repair: binding %s state %s", bound, state(t, id))
	}
	milestone(t, "P04-C04 diagnose %+v; reconcile discovered and verified run %s, bound it and recorded the failure: %s; then %s; before %s", *d, run, first, second, before)
}

// P04-C09 (A05): the dispatcher is interrupted after Temporal accepted the
// real start and before the run binding and outbox acknowledgment
// committed. The worker stays paused until the replacement has finished, so
// the binding can only come from the replacement: it reclaims the command
// after the lease, gets AlreadyStarted, verifies the same run, binds it and
// acknowledges it; the journey then completes once.
func TestWorkflowCDispatcherCrashAfterAcceptedStart(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	compose(t, "stop", "dispatcher")
	t.Cleanup(func() { compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "dispatcher") })
	compose(t, "pause", "worker")
	paused := true
	t.Cleanup(func() {
		if paused {
			compose(t, "unpause", "worker")
		}
	})
	id := s.requestHTTP(t, tok, dueIn(0))
	b := startBarrier(t, "dispatcher", "dispatcher.start.accepted", id)
	confirmation := b.await(t, 60*time.Second)
	wid, atBarrier := workflowID(t, id)
	run := onlyRun(t, wid)
	cmdBefore := startCommand(t, id)
	killed := b.kill(t)
	milestone(t, "P04-C09 barrier confirmed (%s); dispatcher container %s killed; engine run %s; recorded binding %q; start command %s",
		strings.TrimSpace(confirmation), killed, run, atBarrier, cmdBefore)
	if !strings.HasPrefix(cmdBefore, "inflight:") || atBarrier != "" {
		t.Fatalf("binding or acknowledgment committed before the interruption: binding %q, start %s", atBarrier, cmdBefore)
	}
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "dispatcher")
	awaitSQL(t, 90*time.Second, "delivered", "SELECT status FROM integration.outbox WHERE execution_id = '%s' AND kind = 'workflow.start'", id)
	_, rebound := workflowID(t, id)
	if rebound != run || onlyRun(t, wid) != run {
		t.Fatalf("replacement acknowledged without binding the accepted run: binding %q, run %s", rebound, run)
	}
	milestone(t, "P04-C09 replacement (worker still paused) verified the already-started run and bound it before acknowledging: binding %s, start %s", rebound, startCommand(t, id))
	compose(t, "unpause", "worker")
	paused = false
	s.awaitState(t, tok, id, 60*time.Second, "awaiting_approval")
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 60*time.Second, "succeeded")
	_, bound := workflowID(t, id)
	if bound != run || onlyRun(t, wid) != run || effects(t, id) != "1" {
		t.Fatalf("binding %s run %s effects %s", bound, run, effects(t, id))
	}
	milestone(t, "P04-C09 replacement reclaimed and acknowledged the same run: start %s, binding %s, one run, one effect, %s",
		startCommand(t, id), bound, business(t, id))
}

// P04-C10 (A15): the worker is interrupted after the effect, success and
// audit transaction committed and before the activity completion reached
// Temporal. The replacement's retry returns the same follow-up.
func TestWorkflowCWorkerCrashAfterEffectCommit(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	id := s.requestHTTP(t, tok, dueIn(0))
	s.awaitState(t, tok, id, 60*time.Second, "awaiting_approval")
	compose(t, "stop", "worker")
	t.Cleanup(func() { compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "worker") })
	b := startBarrier(t, "worker", "worker.effect.committed", id)
	budgetBefore := q(t, "SELECT concat_ws('|', model_attempts, tool_attempts, steps, preparation_deadline) FROM wslab_customer_service.executions WHERE execution_id = '%s'", id)
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	confirmation := b.await(t, 90*time.Second)
	followup := q(t, "SELECT followup_id FROM wslab_customer_service.followups WHERE execution_id = '%s'", id)
	atBarrier := business(t, id)
	wid, run := workflowID(t, id)
	if engineStatus(t, wid, run) != "WORKFLOW_EXECUTION_STATUS_RUNNING" || state(t, id) != "succeeded" {
		t.Fatal("not at the effect boundary: the engine has not got the activity result while the effect is committed")
	}
	killed := b.kill(t)
	milestone(t, "P04-C10 barrier confirmed (%s); worker container %s killed; committed follow-up %s; %s",
		strings.TrimSpace(confirmation), killed, followup, atBarrier)
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "worker")
	awaitEngineClosed(t, wid, run, 2*time.Minute)
	var res struct {
		FollowupID string `json:"followupId"`
		State      string `json:"state"`
	}
	r := s.api(t, http.MethodGet, "/api/v1/executions/"+id, tok, "", nil)
	res.FollowupID, _ = r.body["followupId"].(string)
	res.State, _ = r.body["state"].(string)
	successEvents := q(t, "SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = '%s' AND to_state = 'succeeded'", id)
	if engineStatus(t, wid, run) != "WORKFLOW_EXECUTION_STATUS_COMPLETED" || business(t, id) != atBarrier || effects(t, id) != "1" ||
		successEvents != "1" || res.State != "succeeded" || res.FollowupID != followup || onlyRun(t, wid) != run ||
		q(t, "SELECT concat_ws('|', model_attempts, tool_attempts, steps, preparation_deadline) FROM wslab_customer_service.executions WHERE execution_id = '%s'", id) != budgetBefore {
		t.Fatalf("after recovery: engine %s business %s api %+v success events %s", engineStatus(t, wid, run), business(t, id), res, successEvents)
	}
	milestone(t, "P04-C10 replacement retried the activity: same follow-up %s, one effect, one success event, budgets %s unchanged, run %s completed",
		followup, budgetBefore, run)
}
