//go:build mcp && workflows && maestro

package mcplive

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// WSLAB-P05 runtime checks of the bounded Maestro on the selected
// environment (`make test-maestro ENV=<id>`, deterministic model mode; no
// request leaves the environment): a real worker-process crash after the
// model reservation (P05-A04) and an application-database outage across a
// possibly dispatched attempt (P05-A17). Both use the test-only
// `before-dispatch` barrier, which blocks after the model reservation and
// before the provider call.

// modelAttempt is the durable identity and state of one model attempt.
func modelAttempt(t *testing.T, id string, ordinal int) string {
	return q(t, `SELECT concat_ws('|', owner_token, reserved_at, deadline, state, coalesce(outcome_code, '-'))
	FROM wslab_customer_service.attempts WHERE execution_id = '%s' AND kind = 'model' AND ordinal = %d`, id, ordinal)
}

// budgets is the spent budget and the persisted preparation deadline.
func budgets(t *testing.T, id string) string {
	return q(t, `SELECT concat_ws('|', model_attempts, tool_attempts, steps, output_tokens_reserved, preparation_deadline)
	FROM wslab_customer_service.executions WHERE execution_id = '%s'`, id)
}

// ledger lists the observations of the first model attempt.
func ledger(t *testing.T, id string) string {
	return q(t, `SELECT coalesce(string_agg(observation || ':' || outcome || ':' || quantity_source || ':' ||
	  coalesce(output_units::text, 'null'), ',' ORDER BY recorded_at), '')
	FROM wslab_customer_service.usage_events WHERE execution_id = '%s' AND attempt_kind = 'model' AND attempt_ordinal = 1`, id)
}

// reachReservation stops the normal worker, requests a follow-up and runs a
// barrier worker that holds the first model attempt after its reservation.
func reachReservation(t *testing.T, s stack, tok string) (string, barrier) {
	t.Helper()
	compose(t, "stop", "worker")
	t.Cleanup(func() { compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "worker") })
	id := s.requestHTTP(t, tok, dueIn(10*time.Minute))
	b := startBarrier(t, "worker", "before-dispatch", id)
	b.await(t, 2*time.Minute)
	if got := modelAttempt(t, id, 1); !strings.Contains(got, "|reserved|") {
		t.Fatalf("model attempt 1 at the barrier: %q", got)
	}
	return id, b
}

// afterRecovery checks the P05 invariants once the journey continued: the
// spent attempt is not refunded or rewritten, the deadline is the original
// one, and the unresolved attempt never becomes a known zero.
func afterRecovery(t *testing.T, s stack, tok, id, attempt1, before string) {
	t.Helper()
	s.awaitState(t, tok, id, 5*time.Minute, "awaiting_approval")
	b0, b1 := strings.Split(before, "|"), strings.Split(budgets(t, id), "|")
	if b1[4] != b0[4] {
		t.Fatalf("preparation deadline changed: %s -> %s", b0[4], b1[4])
	}
	if b1[0] < "2" {
		t.Fatalf("model attempts %s: the crashed attempt was refunded", b1[0])
	}
	got := modelAttempt(t, id, 1)
	if !strings.HasPrefix(got, strings.Join(strings.Split(attempt1, "|")[:3], "|")+"|") || strings.Contains(got, "|succeeded|") {
		t.Fatalf("model attempt 1 identity/state: before %q after %q", attempt1, got)
	}
	l := ledger(t, id)
	if !strings.HasPrefix(l, "reserved:reserved:") || strings.Contains(l, "succeeded") || strings.Contains(l, ":0,") || strings.HasSuffix(l, ":0") {
		t.Fatalf("ledger of attempt 1 must stay unresolved, never a known zero: %q", l)
	}
	u := s.api(t, http.MethodGet, "/api/v1/usage?executionId="+id, tok, "", nil)
	if u.status != http.StatusOK {
		t.Fatalf("usage read: %d", u.status)
	}
	execs, _ := u.body["executions"].([]any)
	if len(execs) != 1 {
		t.Fatalf("usage executions %d", len(execs))
	}
	for _, a := range execs[0].(map[string]any)["attempts"].([]any) {
		m := a.(map[string]any)
		if m["kind"] == "model" && m["ordinal"] == float64(1) {
			if m["outcome"] == "succeeded" || m["outputUnits"] != nil || m["reservedOutputUnits"] != float64(512) {
				t.Fatalf("usage read of the crashed attempt: %v", m)
			}
		}
	}
	milestone(t, "budgets before %s, after %s; attempt 1 %s; attempt 1 ledger %s", before, budgets(t, id), got, l)
}

// P05-A04: SIGKILL of a real worker process after the model reservation and
// before any known completion; the replacement worker continues within the
// original deadline and budget.
func TestMaestroWorkerCrashAfterReservation(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	id, b := reachReservation(t, s, tok)
	attempt1, before := modelAttempt(t, id, 1), budgets(t, id)
	killed := b.kill(t)
	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "worker")
	milestone(t, "P05-A04 execution %s: worker %s killed (SIGKILL) at before-dispatch with model attempt 1 reserved", id, killed)
	afterRecovery(t, s, tok, id, attempt1, before)
}

// P05-A17: the application database stops while a reserved attempt may have
// been dispatched; the worker restarts during the outage and the journey
// resumes only after recovery, with the unresolved attempt kept as such.
func TestMaestroDatabaseOutageAfterReservation(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	id, b := reachReservation(t, s, tok)
	attempt1, before := modelAttempt(t, id, 1), budgets(t, id)
	compose(t, "stop", "postgres")
	restarted := false
	t.Cleanup(func() {
		if !restarted {
			compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
		}
	})
	b.kill(t)
	compose(t, "up", "-d", "--no-deps", "worker") // cannot become ready while the database is down
	time.Sleep(20 * time.Second)
	compose(t, "up", "-d", "--wait", "--wait-timeout", "120", "--no-deps", "postgres")
	restarted = true
	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "worker")
	milestone(t, "P05-A17 execution %s: database stopped with model attempt 1 reserved, worker killed and restarted during the outage", id)
	afterRecovery(t, s, tok, id, attempt1, before)
}
