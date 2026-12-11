//go:build mcp && workflows

package mcplive

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"

	temporaladapter "github.com/guiofsaints/wslab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/wslab/tests/mcp/obsevidence"
)

// WSLAB-P04 workflow suite (`make test-workflows ENV=<id>`): the real
// engine, worker, dispatcher and application database of the SELECTED
// environment. These tests kill and replace the worker, restart the engine
// and stop the application database; they never touch another environment
// except for the read-only isolation probe (WSLAB_PEER_PROJECT). Tests run in
// file order: the expiry started first is checked last, so its durable timer
// also survives every restart in between.

// sentinel is a synthetic marker placed in request instructions; it must
// never appear in workflow history, logs, telemetry or evidence.
var sentinel = "WSLAB-P04-SENTINEL-" + strings.ReplaceAll(newUUID()[:13], "-", "")

var (
	expiryID   string // started by TestWorkflowA, checked by TestWorkflowZ
	approvedID string // succeeded in TestWorkflowApprovalWaitRestart
)

func (s stack) apiToken(t *testing.T) string {
	t.Helper()
	return s.token(t, s.webGrant("tenant-a-operator"), false).Access
}

// requestHTTP requests a follow-up through the HTTP API and returns the
// execution ID.
func (s stack) requestHTTP(t *testing.T, token, due string) string {
	t.Helper()
	r := s.api(t, http.MethodPost, "/api/v1/followups", token, "", map[string]any{
		"contactId": contactAViewer, "instruction": "Synthetic follow-up " + sentinel, "dueAt": due, "requestId": newUUID()})
	id, _ := r.body["executionId"].(string)
	if r.status != http.StatusAccepted || id == "" || r.location != "/api/v1/executions/"+id {
		t.Fatalf("request: %d location=%q", r.status, r.location)
	}
	return id
}

func q(t *testing.T, stmt string, args ...any) string { return sql(t, fmt.Sprintf(stmt, args...)) }

// durable is the durable identity of an execution that no restart may change.
func durable(t *testing.T, id string) string {
	return q(t, `SELECT concat_ws('|', e.workflow_id, e.workflow_run_id, e.preparation_deadline, e.model_attempts, e.steps,
	  p.content_hash, p.created_at, p.approval_expires_at)
	FROM wslab_customer_service.executions e LEFT JOIN wslab_customer_service.proposals p USING (execution_id)
	WHERE e.execution_id = '%s'`, id)
}

func effects(t *testing.T, id string) string {
	return q(t, "SELECT count(*) FROM wslab_customer_service.followups WHERE execution_id = '%s'", id)
}

func state(t *testing.T, id string) string {
	return q(t, "SELECT state FROM wslab_customer_service.executions WHERE execution_id = '%s'", id)
}

func workflowID(t *testing.T, id string) (string, string) {
	v := strings.Split(q(t, "SELECT workflow_id || '|' || coalesce(workflow_run_id, '') FROM wslab_customer_service.executions WHERE execution_id = '%s'", id), "|")
	return v[0], v[1]
}

func containerID(t *testing.T, service string) string {
	return strings.TrimSpace(compose(t, "ps", "-q", service))
}

// replaceWorker kills the worker and starts a new container in its place;
// in a cloud environment it deletes the worker pod and waits for the
// Deployment's replacement.
func replaceWorker(t *testing.T) {
	t.Helper()
	if os.Getenv("WSLAB_KUBE_NAMESPACE") != "" {
		sel := "app.kubernetes.io/name=wslab-worker"
		before := kube(t, "get", "pods", "-l", sel, "-o", "jsonpath={.items[*].metadata.name}")
		kube(t, append([]string{"delete", "pod", "--wait=true"}, strings.Fields(before)...)...)
		kube(t, "rollout", "status", "deployment/wslab-worker", "--timeout=180s")
		if after := kube(t, "get", "pods", "-l", sel, "--field-selector=status.phase=Running", "-o", "jsonpath={.items[*].metadata.name}"); after == "" || after == before {
			t.Fatal("worker pod was not replaced")
		}
		return
	}
	before := containerID(t, "worker")
	compose(t, "kill", "worker")
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--force-recreate", "--no-deps", "worker")
	if after := containerID(t, "worker"); after == before || after == "" {
		t.Fatal("worker container was not replaced")
	}
}

// restartEngine restarts the workflow engine with its persistence kept and
// waits until the engine and the worker serve again: a Compose restart, or a
// rollout of the cloud environment's engine Deployment.
func restartEngine(t *testing.T) {
	t.Helper()
	if os.Getenv("WSLAB_KUBE_NAMESPACE") != "" {
		deploy, _ := cloudWorkflowTier()
		kube(t, "rollout", "restart", "deployment/"+deploy)
		kube(t, "rollout", "status", "deployment/"+deploy, "--timeout=300s")
		kube(t, "rollout", "status", "deployment/wslab-worker", "--timeout=180s")
		return
	}
	compose(t, "restart", "temporal")
	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "temporal")
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "worker", "dispatcher")
}

// cloudWorkflowTier names the engine Deployment and its PostgreSQL pod: main
// keeps the platform's tier (components/temporal-main), an ephemeral
// environment runs its own (deployment.Stack).
func cloudWorkflowTier() (deploy, pgPod string) {
	if os.Getenv("WSLAB_ENV_ID") == "main" {
		return "main-workflow", "main-workflow-postgres-0"
	}
	return "workflow", "workflow-postgres-0"
}

// kube runs kubectl in the cloud environment's namespace.
func kube(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command(envOr("WSLAB_KUBECTL", "kubectl"), append([]string{"-n", os.Getenv("WSLAB_KUBE_NAMESPACE")}, args...)...) //nolint:gosec // fixed commands of this suite
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("kubectl %s: %v (%s)", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out))
}

// temporalCLI runs the pinned CLI on this environment's workflow network.
func temporalCLI(t *testing.T, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"ops/wslab.sh", "compose", "--profile", "tools", "run", "--rm", "--no-deps", "-T", "temporal-cli"}, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("temporal %s: %v", args[0], err)
	}
	return out.Bytes()
}

func engineStatus(t *testing.T, wid, run string) string {
	var d struct {
		WorkflowExecutionInfo struct {
			Status string `json:"status"`
		} `json:"workflowExecutionInfo"`
	}
	if err := json.Unmarshal(temporalCLI(t, "workflow", "describe", "-w", wid, "-r", run, "-o", "json"), &d); err != nil {
		t.Fatal(err)
	}
	return d.WorkflowExecutionInfo.Status
}

func runsOf(t *testing.T, wid string) int {
	if os.Getenv("WSLAB_KUBE_NAMESPACE") != "" {
		// No CLI container runs in a cloud environment: count the runs in
		// the engine's visibility store (the workflow id is the one the
		// application recorded for the execution).
		_, pod := cloudWorkflowTier()
		var n int
		_, _ = fmt.Sscanf(kube(t, "exec", pod, "-c", "postgres", "--", "psql", "-U", "postgres", "-d", "temporal_visibility", "-qXAtc",
			"SELECT count(*) FROM executions_visibility WHERE workflow_id = '"+wid+"'"), "%d", &n)
		return n
	}
	out := temporalCLI(t, "workflow", "count", "--query", "WorkflowId='"+wid+"'")
	var n int
	_, _ = fmt.Sscanf(strings.TrimPrefix(strings.TrimSpace(string(out)), "Total: "), "%d", &n)
	return n
}

func TestWorkflowAExpiryStart(t *testing.T) {
	s := load(t)
	expiryID = s.requestHTTP(t, s.apiToken(t), dueIn(time.Minute))
	s.awaitState(t, s.apiToken(t), expiryID, 60*time.Second, "awaiting_approval")
	milestone(t, "P04-A12 expiry execution reached awaiting_approval; no decision will be sent (checked by TestWorkflowZRealExpiry)")
}

// P04-A13: terminate the worker while awaiting approval; the replacement
// resumes the same execution/run/proposal/deadline and completes once. The
// accepted due time is already past, so the effect runs only after approval.
func TestWorkflowApprovalWaitRestart(t *testing.T) {
	s := load(t)
	id := s.requestHTTP(t, s.apiToken(t), dueIn(0))
	s.awaitState(t, s.apiToken(t), id, 60*time.Second, "awaiting_approval")
	before := durable(t, id)
	replaceWorker(t)
	time.Sleep(3 * time.Second)
	if state(t, id) != "awaiting_approval" || durable(t, id) != before || effects(t, id) != "0" {
		t.Fatal("worker replacement changed the waiting execution")
	}
	tok := s.apiToken(t)
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 60*time.Second, "succeeded")
	if durable(t, id) != before || effects(t, id) != "1" {
		t.Fatal("identity changed or effect count is not one after completion")
	}
	if q(t, `SELECT f.created_at >= d.accepted_at FROM wslab_customer_service.followups f
	  JOIN wslab_customer_service.decisions d USING (execution_id) WHERE f.execution_id = '%s'`, id) != "t" {
		t.Fatal("effect preceded the approval")
	}
	wid, _ := workflowID(t, id)
	if n := runsOf(t, wid); n != 1 {
		t.Fatalf("engine runs for the execution: %d", n)
	}
	approvedID = id
	milestone(t, "P04-A13 worker killed and replaced while awaiting_approval: same run/proposal/deadline/budget; approval after a past due time -> one effect after the decision; one engine run")
}

// P04-A14: a future due time creates no early effect; worker replacement and
// an actual engine restart (persistence preserved) keep the waiting run,
// which completes at the same due time.
func TestWorkflowScheduledEngineRestart(t *testing.T) {
	s := load(t)
	due := dueIn(100 * time.Second)
	id := s.requestHTTP(t, s.apiToken(t), due)
	tok := s.apiToken(t)
	s.awaitState(t, tok, id, 60*time.Second, "awaiting_approval")
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 30*time.Second, "scheduled")
	before := durable(t, id)
	replaceWorker(t)
	restartEngine(t)
	dueAt, _ := time.Parse(time.RFC3339, due)
	if time.Now().After(dueAt) {
		t.Fatal("restart took longer than the due time; cannot observe the early-effect window")
	}
	if state(t, id) != "scheduled" || effects(t, id) != "0" || durable(t, id) != before {
		t.Fatal("restart changed the scheduled execution or produced an early effect")
	}
	milestone(t, "P04-A14 scheduled execution survived worker replacement and an engine restart with no early effect")
	s.awaitState(t, s.apiToken(t), id, time.Until(dueAt)+90*time.Second, "succeeded")
	if q(t, `SELECT f.created_at >= e.due_at FROM wslab_customer_service.followups f
	  JOIN wslab_customer_service.executions e USING (execution_id) WHERE f.execution_id = '%s'`, id) != "t" || effects(t, id) != "1" || durable(t, id) != before {
		t.Fatal("effect before the original due time, not exactly one, or identity changed")
	}
	wid, _ := workflowID(t, id)
	if n := runsOf(t, wid); n != 1 {
		t.Fatalf("engine runs: %d", n)
	}
	milestone(t, "P04-A14 completed at the original due time (effect >= dueAt), one effect, same run")
}

// P04-A05/A06: redeliver the already-delivered start and decision commands
// of a completed execution (as if the acknowledgment had been lost after
// the engine accepted them). Delivery succeeds idempotently: no new run,
// no new effect, state unchanged.
func TestWorkflowRedeliveryAfterCompletion(t *testing.T) {
	if approvedID == "" {
		t.Skip("needs TestWorkflowApprovalWaitRestart")
	}
	id := approvedID
	eventsBefore := q(t, "SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = '%s'", id)
	// Fixture control only: the guard trigger makes delivered rows final, so
	// the superuser disables triggers for this one statement.
	q(t, `BEGIN; SET LOCAL session_replication_role = replica;
	  UPDATE integration.outbox SET status = 'pending', delivered_at = NULL, available_at = clock_timestamp()
	  WHERE execution_id = '%s'; COMMIT;`, id)
	deadline := time.Now().Add(60 * time.Second)
	for q(t, "SELECT count(*) FROM integration.outbox WHERE execution_id = '%s' AND status <> 'delivered'", id) != "0" {
		if time.Now().After(deadline) {
			t.Fatalf("redelivery did not complete: %s", q(t, "SELECT string_agg(kind || '=' || status || ':' || coalesce(last_error_code, ''), ',') FROM integration.outbox WHERE execution_id = '%s'", id))
		}
		time.Sleep(time.Second)
	}
	wid, _ := workflowID(t, id)
	if state(t, id) != "succeeded" || effects(t, id) != "1" || runsOf(t, wid) != 1 ||
		q(t, "SELECT count(*) FROM wslab_customer_service.execution_events WHERE execution_id = '%s'", id) != eventsBefore {
		t.Fatal("redelivery changed the completed execution")
	}
	milestone(t, "P04-A05/A06 start+decision redelivered after completion: delivered idempotently; still succeeded, one effect, one run, no new events")
}

// P04-A15: a database outage that outlasts the completion and
// failure-recording retries closes the run while the application projection
// stays `scheduled` (unreconciled). After recovery, the scoped reconciliation
// records workflow_finalization_failed once, without effect/run/budget change.
func TestWorkflowDatabaseOutageReconcile(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	due := dueIn(25 * time.Second)
	id := s.requestHTTP(t, tok, due)
	s.awaitState(t, tok, id, 60*time.Second, "awaiting_approval")
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 30*time.Second, "scheduled")
	before := durable(t, id)
	wid, run := workflowID(t, id)
	compose(t, "stop", "postgres")
	restarted := false
	t.Cleanup(func() {
		if !restarted {
			compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
		}
	})
	deadline := time.Now().Add(4 * time.Minute)
	for engineStatus(t, wid, run) == "WORKFLOW_EXECUTION_STATUS_RUNNING" {
		if time.Now().After(deadline) {
			t.Fatal("run did not close during the outage")
		}
		time.Sleep(5 * time.Second)
	}
	closed := engineStatus(t, wid, run)
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
	restarted = true
	if st := state(t, id); st != "scheduled" || effects(t, id) != "0" {
		t.Fatalf("before reconciliation: state=%s effects=%s", st, effects(t, id))
	}
	milestone(t, "P04-A15 database outage outlasted completion/failure-recording retries: run %s, application projection still `scheduled` (unreconciled), no effect", closed)

	reconcile := func() string {
		cmd := exec.Command("bash", "ops/wslab.sh", "reconcile-execution")
		cmd.Dir = filepath.Join("..", "..")
		cmd.Env = append(os.Environ(), "EXECUTION_ID="+id)
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("reconcile-execution: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return lines[len(lines)-1]
	}
	first := reconcile()
	if !strings.Contains(first, `"outcome":"recorded_workflow_finalization_failed"`) {
		t.Fatalf("first reconciliation: %s", first)
	}
	second := reconcile()
	if !strings.Contains(second, `"outcome":"terminal_unchanged"`) {
		t.Fatalf("second reconciliation: %s", second)
	}
	if state(t, id) != "failed" || effects(t, id) != "0" || durable(t, id) != before || runsOf(t, wid) != 1 ||
		q(t, "SELECT error_code FROM wslab_customer_service.executions WHERE execution_id = '%s'", id) != "workflow_finalization_failed" {
		t.Fatal("reconciliation result")
	}
	milestone(t, "P04-A15 reconcile-execution: first %s; second %s; failed/workflow_finalization_failed, no effect, same run/budget, one run", first, second)
}

// P04-A18/A21: export the real history of the approved execution, replay it
// with the final workflow code, and scan history, service logs and
// telemetry for the instruction sentinel and every secret of the
// environment.
func TestWorkflowHistoryReplayAndSentinels(t *testing.T) {
	s := load(t)
	if approvedID == "" {
		t.Skip("needs TestWorkflowApprovalWaitRestart")
	}
	wid, run := workflowID(t, approvedID)
	hist := temporalCLI(t, "workflow", "show", "-w", wid, "-r", run, "-o", "json")
	path := filepath.Join(s.out, "followup-history.json")
	if err := os.WriteFile(path, hist, 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := client.HistoryFromJSON(bytes.NewReader(hist), client.HistoryJSONOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r := worker.NewWorkflowReplayer()
	r.RegisterWorkflowWithOptions(temporaladapter.FollowupWorkflow, workflow.RegisterOptions{Name: temporaladapter.WorkflowType})
	// The workflow verifies its input against its own workflow ID, so the
	// replay runs under the original execution identity.
	if err := r.ReplayWorkflowHistoryWithOptions(nil, h, worker.ReplayWorkflowHistoryOptions{
		OriginalExecution: workflow.Execution{ID: wid, RunID: run}}); err != nil {
		t.Fatalf("replay: %v", err)
	}
	milestone(t, "P04-A18 real history of the approved execution (%d bytes) replayed with the final workflow code", len(hist))

	logs := compose(t, "logs", "--no-color", "api", "worker", "dispatcher", "temporal", "entry", "web")
	traces, err := obsevidence.ReadExport(s.otelFile) // WSLAB-P05-CORRECTIONS F03: unreadable or empty is a failure
	if err != nil {
		t.Fatalf("trace export: %v", err)
	}
	secrets, _ := filepath.Glob(filepath.Join(filepath.Dir(s.pwDir), "secrets", "*"))
	needles := map[string]string{"instruction sentinel": sentinel}
	for _, f := range secrets {
		if b, err := os.ReadFile(f); err == nil && len(bytes.TrimSpace(b)) >= 8 {
			needles["secret "+filepath.Base(f)] = string(bytes.TrimSpace(b))
		}
	}
	found := 0
	for name, v := range needles {
		for src, hay := range map[string][]byte{"history": withDecodedPayloads(t, hist), "logs": []byte(logs), "traces": traces} {
			if bytes.Contains(hay, []byte(v)) {
				t.Errorf("%s found in %s", name, src)
				found++
			}
		}
	}
	if q(t, "SELECT count(*) FROM wslab_customer_service.executions WHERE instruction LIKE '%%%s%%'", sentinel) == "0" {
		t.Fatal("sentinel control: the instruction was not stored where it belongs")
	}
	milestone(t, "P04-A21 %d needles (instruction sentinel + %d environment secrets) scanned in history, service logs and telemetry: %d found; control: sentinel present in its owning table", len(needles), len(needles)-1, found)
}

// withDecodedPayloads appends every base64 payload of a history (engine
// JSON keeps payload data encoded) so the scan sees plain values too.
func withDecodedPayloads(t *testing.T, hist []byte) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(hist, &v); err != nil {
		t.Fatal(err)
	}
	out := append([]byte{}, hist...)
	var walk func(any)
	walk = func(n any) {
		switch x := n.(type) {
		case map[string]any:
			for k, c := range x {
				if s, ok := c.(string); ok && (k == "data" || k == "encoding") {
					if b, err := base64.StdEncoding.DecodeString(s); err == nil {
						out = append(append(out, '\n'), b...)
					}
				}
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(v)
	return out
}

// P04-A19: the API cannot reach the engine at all; this environment's worker
// cannot connect to another environment's engine or databases, while the
// peer's own network can (positive control).
func TestWorkflowIsolation(t *testing.T) {
	s := load(t)
	probe := func(network, host, port string) bool {
		cmd := exec.Command("docker", "run", "--rm", "--network", network, "--entrypoint", "nc",
			"temporalio/admin-tools:1.32.2@sha256:4a95866efba29d7e17ab012df5232795e8b0ad0f7d5f9d1ec4df321f7792a754", "-z", "-w", "3", host, port)
		return cmd.Run() == nil
	}
	api := "container:" + containerID(t, "api")
	wk := "container:" + containerID(t, "worker")
	if !probe(wk, "temporal", "7233") {
		t.Fatal("control: the worker cannot reach its own engine")
	}
	if probe(api, "temporal", "7233") || probe(api, "temporal-postgres", "5432") {
		t.Fatal("the API reaches the workflow engine or its database")
	}
	milestone(t, "P04-A19 api -> temporal:7233 / temporal-postgres:5432 refused; worker -> own temporal:7233 connected")

	peer := os.Getenv("WSLAB_PEER_PROJECT")
	if peer == "" || peer == s.project {
		t.Skip("WSLAB_PEER_PROJECT not set: cross-environment probe skipped")
	}
	ip := func(container, network string) string {
		out, err := exec.Command("docker", "inspect", "-f", "{{(index .NetworkSettings.Networks \""+network+"\").IPAddress}}", container).Output()
		if err != nil || strings.TrimSpace(string(out)) == "" {
			t.Fatalf("peer address of %s on %s", container, network)
		}
		return strings.TrimSpace(string(out))
	}
	peerEngine := ip(peer+"-temporal-1", peer+"_workflow")
	peerEngineDB := ip(peer+"-temporal-postgres-1", peer+"_workflow-db")
	peerAppDB := ip(peer+"-postgres-1", peer+"_default")
	if !probe(peer+"_workflow", peerEngine, "7233") {
		t.Fatal("positive control: the peer engine is not reachable from its own network")
	}
	for name, target := range map[string][2]string{"engine": {peerEngine, "7233"}, "engine database": {peerEngineDB, "5432"}, "application database": {peerAppDB, "5432"}} {
		if probe(wk, target[0], target[1]) {
			t.Fatalf("worker of %s reached the peer %s", s.envID, name)
		}
	}
	milestone(t, "P04-A19 worker of %s -> peer %s engine/engine-db/app-db by resolved address: all refused; positive control from the peer network connected", s.envID, peer)
}

// P04-A12: the default 300-second approval window expires against the real
// engine (no accelerated clock) and ends `expired` with zero effect.
func TestWorkflowZRealExpiry(t *testing.T) {
	s := load(t)
	if expiryID == "" {
		t.Skip("needs TestWorkflowAExpiryStart")
	}
	exp, _ := time.Parse(time.RFC3339Nano, q(t, `SELECT to_char(approval_expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
	  FROM wslab_customer_service.proposals WHERE execution_id = '%s'`, expiryID))
	s.awaitState(t, s.apiToken(t), expiryID, time.Until(exp)+60*time.Second, "expired")
	if effects(t, expiryID) != "0" || q(t, "SELECT count(*) FROM wslab_customer_service.decisions WHERE execution_id = '%s'", expiryID) != "0" {
		t.Fatal("expired execution has an effect or a decision")
	}
	if q(t, `SELECT e.updated_at >= p.approval_expires_at AND p.approval_expires_at = p.created_at + interval '300 seconds'
	  FROM wslab_customer_service.executions e JOIN wslab_customer_service.proposals p USING (execution_id) WHERE e.execution_id = '%s'`, expiryID) != "t" {
		t.Fatal("expiry recorded before the 300-second window closed")
	}
	if r := s.decide(t, s.apiToken(t), expiryID, 1, "approve"); r.status == http.StatusAccepted || r.status == http.StatusOK {
		t.Fatalf("late approval accepted: %d", r.status)
	}
	milestone(t, "P04-A12 real 300-second window (no accelerated clock) ended `expired` after the deadline; zero effect, no decision; late approval refused")
}
