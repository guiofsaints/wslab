//go:build mcp && workflows && observability

package mcplive

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/tests/mcp/obsevidence"
)

// WSLAB-P05 observability checks on the selected environment's real
// collector, Tempo, Loki, Prometheus and Grafana (`make test-observability
// ENV=<id>`; deterministic model mode only). Queries run inside the
// collector container (backends are not published); Grafana is reached on
// its loopback port with the environment's generated admin secret. Every
// query and its returned data are written to the evidence directory.

// grafanaURL is the environment's own loopback Grafana port (WSLAB-P06
// allocation), exported by the command layer.
var grafanaURL = func() string {
	if u := os.Getenv("WSLAB_GRAFANA_URL"); u != "" {
		return u
	}
	return "http://127.0.0.1:3300"
}()

var (
	obsJourney string // succeeded journey of TestObservabilitySignals
	obsStarted = time.Now()
	obsMarker  string // synthetic marker of the redaction scan, never written to evidence
)

// evidence appends one named query and its raw result to the run's
// observability evidence file.
func evidence(t *testing.T, s stack, name, query string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(s.out, "observability-queries.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if obsMarker != "" {
		query = strings.ReplaceAll(query, obsMarker, "<marker>")
		data = bytes.ReplaceAll(data, []byte(obsMarker), []byte("<marker>"))
	}
	if len(data) > 64<<10 {
		data = append(data[:64<<10:64<<10], []byte("...(truncated)")...)
	}
	line, err := json.Marshal(map[string]any{"at": time.Now().UTC().Format(time.RFC3339), "test": t.Name(), "name": name, "query": query,
		"result": string(data)})
	if err == nil {
		_, err = f.Write(append(line, '\n'))
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatalf("evidence %q not written: %v", name, err)
	}
}

// backend runs a GET against a backend inside the collector container and
// fails the test on any HTTP or transport error.
func backend(t *testing.T, port, path string, params url.Values) []byte {
	t.Helper()
	b, err := backendStatus(port, path, params)
	if err != nil {
		t.Fatalf("GET :%s%s: %v %s", port, path, err, b)
	}
	return b
}

// backendStatus is backend without failing: err is set for a non-2xx answer.
func backendStatus(port, path string, params url.Values) ([]byte, error) {
	args := []string{"ops/wslab.sh", "compose", "exec", "-T", "otel-collector", "curl", "-sS", "--fail-with-body", "-G",
		"http://127.0.0.1:" + port + path}
	for k, vs := range params {
		for _, v := range vs {
			args = append(args, "--data-urlencode", k+"="+v)
		}
	}
	cmd := exec.Command("bash", args...)
	cmd.Dir = filepath.Join("..", "..")
	return cmd.Output()
}

func ns(s stack) string { return "wslab." + s.envID }

// prom runs an instant PromQL query and returns its vector.
func prom(t *testing.T, s stack, name, expr string) []map[string]any {
	t.Helper()
	b := backend(t, "9090", "/api/v1/query", url.Values{"query": {expr}})
	evidence(t, s, name, expr, b)
	if _, err := obsevidence.Vector(b); err != nil {
		t.Fatalf("prometheus %s: %v %s", name, err, b)
	}
	var r struct {
		Status string `json:"status"`
		Data   struct {
			Result []map[string]any `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.Status != "success" {
		t.Fatalf("prometheus %s: %v %s", name, err, b)
	}
	return r.Data.Result
}

// loki runs a range query over the test window and returns the streams.
func loki(t *testing.T, s stack, name, expr string) []map[string]any {
	t.Helper()
	p := url.Values{"query": {expr}, "limit": {"200"}, "start": {fmt.Sprint(obsStarted.Add(-time.Hour).UnixNano())},
		"end": {fmt.Sprint(time.Now().Add(time.Minute).UnixNano())}}
	b := backend(t, "3100", "/loki/api/v1/query_range", p)
	evidence(t, s, name, expr, b)
	if _, err := obsevidence.Streams(b); err != nil {
		t.Fatalf("loki %s: %v %s", name, err, b)
	}
	var r struct {
		Status string `json:"status"`
		Data   struct {
			Result []map[string]any `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.Status != "success" {
		t.Fatalf("loki %s: %v %s", name, err, b)
	}
	return r.Data.Result
}

// awaitControl polls check every 3 s until it reports ready and fails with
// its last state after within (F03: positive controls are established
// before an absence is read; the polling is not an ordering proof).
func awaitControl(t *testing.T, name string, within time.Duration, check func() (bool, string)) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		ok, state := check()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s not established within %s: %s", name, within, state)
		}
		time.Sleep(3 * time.Second)
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func lines(streams []map[string]any) int {
	n := 0
	for _, st := range streams {
		v, _ := st["values"].([]any)
		n += len(v)
	}
	return n
}

// tempoSearch runs a TraceQL search over the test window.
func tempoSearch(t *testing.T, s stack, name, traceql string) []map[string]any {
	t.Helper()
	const limit = 500
	p := url.Values{"q": {traceql}, "limit": {fmt.Sprint(limit)}, "start": {fmt.Sprint(obsStarted.Add(-time.Hour).Unix())},
		"end": {fmt.Sprint(time.Now().Add(time.Minute).Unix())}}
	b := backend(t, "3200", "/api/search", p)
	evidence(t, s, name, traceql, b)
	var r struct {
		Traces []map[string]any `json:"traces"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.Traces == nil {
		t.Fatalf("tempo %s: no trace list: %v %s", name, err, b)
	}
	// F03: a truncated answer cannot prove which spans the execution has.
	if len(r.Traces) >= limit {
		t.Fatalf("tempo %s: %d traces, the search limit; result truncated", name, len(r.Traces))
	}
	return r.Traces
}

// tempoTrace returns service name -> span names of one trace, and the
// resource attributes per service.
func tempoTrace(t *testing.T, s stack, traceID string) (map[string][]string, map[string]map[string]string) {
	t.Helper()
	b := backend(t, "3200", "/api/traces/"+traceID, nil)
	evidence(t, s, "trace "+traceID, "/api/traces/"+traceID, b)
	var tr struct {
		Batches []struct {
			Resource struct {
				Attributes []kv `json:"attributes"`
			} `json:"resource"`
			ScopeSpans []struct {
				Spans []struct {
					Name string `json:"name"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(b, &tr); err != nil {
		t.Fatalf("trace %s: %v", traceID, err)
	}
	spans, res := map[string][]string{}, map[string]map[string]string{}
	for _, bt := range tr.Batches {
		r := attrs(bt.Resource.Attributes)
		svc := r["service.name"]
		res[svc] = r
		for _, ss := range bt.ScopeSpans {
			for _, sp := range ss.Spans {
				spans[svc] = append(spans[svc], sp.Name)
			}
		}
	}
	return spans, res
}

// version reads the selected entry's /version (release identity).
func version(t *testing.T, s stack) map[string]any {
	t.Helper()
	resp, err := s.client(nil).Get(s.entry + "/version")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }() // fully decoded
	var v map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// journey runs one approved follow-up to success and returns its ID.
func (s stack) journey(t *testing.T, tok, instruction string, hdr map[string]string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"contactId": contactAViewer, "instruction": instruction, "dueAt": dueIn(20 * time.Second),
		"requestId": newUUID()})
	req, _ := http.NewRequest(http.MethodPost, s.entry+"/api/v1/followups", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := s.client(nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var acc map[string]any
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&acc)
	_ = resp.Body.Close() // fully decoded
	id, _ := acc["executionId"].(string)
	if resp.StatusCode != http.StatusAccepted || id == "" {
		t.Fatalf("request: %d", resp.StatusCode)
	}
	s.awaitState(t, tok, id, 2*time.Minute, "awaiting_approval")
	if r := s.decide(t, tok, id, 1, "approve"); r.status != http.StatusAccepted && r.status != http.StatusOK {
		t.Fatalf("decision: %d", r.status)
	}
	s.awaitState(t, tok, id, 2*time.Minute, "succeeded")
	return id
}

// durableRecord is the audit/usage/effect record of an execution.
func durableRecord(t *testing.T, id string) string {
	return q(t, `SELECT concat_ws('|', e.state, e.model_attempts, e.tool_attempts, e.steps,
	  (SELECT count(*) FROM wslab_customer_service.execution_events v WHERE v.execution_id = e.execution_id),
	  (SELECT count(*) FROM wslab_customer_service.usage_events u WHERE u.execution_id = e.execution_id),
	  (SELECT string_agg(attempt_kind || attempt_ordinal || ':' || observation || ':' || outcome, ',' ORDER BY attempt_kind, attempt_ordinal, recorded_at)
	     FROM wslab_customer_service.usage_events u WHERE u.execution_id = e.execution_id),
	  (SELECT count(*) FROM wslab_customer_service.followups f WHERE f.execution_id = e.execution_id),
	  (SELECT count(*) FROM integration.outbox o WHERE o.execution_id = e.execution_id AND o.status = 'delivered'))
	FROM wslab_customer_service.executions e WHERE e.execution_id = '%s'`, id)
}

// wantDurable is the record of a successful deterministic journey: one tool
// and one model attempt (reserved + completed each), one effect, two
// delivered commands (start, decision).
func wantDurable(t *testing.T, id, rec string) {
	t.Helper()
	p := strings.Split(rec, "|")
	if len(p) != 9 || p[0] != "succeeded" || p[1] != "1" || p[2] != "1" || p[5] != "4" || p[7] != "1" || p[8] != "2" ||
		p[6] != "model1:reserved:reserved,model1:completed:succeeded,tool1:reserved:reserved,tool1:completed:succeeded" {
		t.Fatalf("durable record of %s: %s", id, rec)
	}
	if n := p[4]; n == "0" {
		t.Fatalf("no audit events for %s", id)
	}
}

// P05-A19/A20: real traces, logs and metrics of a known journey, with the
// environment/release identity and the async correlation through
// dispatcher, worker, tool, model and effect.
func TestObservabilitySignals(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	v := version(t, s)
	release, _ := v["releaseId"].(string)
	id := s.journey(t, tok, "Synthetic follow-up for the observability check", nil)
	obsJourney = id
	rec := durableRecord(t, id)
	wantDurable(t, id, rec)
	traceID := q(t, "SELECT trace_id FROM wslab_customer_service.executions WHERE execution_id = '%s'", id)
	time.Sleep(15 * time.Second) // batch export and one metric interval

	// Traces: the stored request trace, and every async span tagged with
	// the execution.
	spans, res := tempoTrace(t, s, traceID)
	if !slices.Contains(spans["wslab-api"], "customer_service.RequestFollowup") {
		t.Fatalf("request trace %s lacks the API capability span: %v", traceID, spans)
	}
	services := map[string][]string{}
	for _, tr := range tempoSearch(t, s, "execution traces", fmt.Sprintf(`{ span.wslab.execution.id = "%s" }`, id)) {
		sp, r := tempoTrace(t, s, tr["traceID"].(string))
		for svc, names := range sp {
			services[svc] = append(services[svc], names...)
			res[svc] = r[svc]
		}
	}
	for svc, want := range map[string][]string{
		"wslab-api":        {"customer_service.RequestFollowup", "customer_service.DecideFollowup"},
		"wslab-dispatcher": {"outbox.deliver"},
		"wslab-worker":     {"customer_service.prepare", "maestro.tool.invoke", "maestro.model.generate", "customer_service.complete"},
	} {
		for _, name := range want {
			if !slices.Contains(services[svc], name) {
				t.Fatalf("%s: span %s missing for execution %s (have %v)", svc, name, id, services[svc])
			}
		}
		r := res[svc]
		if r["service.namespace"] != ns(s) || r["wslab.environment.id"] != s.envID || r["wslab.release.id"] != release ||
			r["service.instance.id"] == "" || r["deployment.environment.name"] == "" || r["wslab.runtime.target"] != "local" {
			t.Fatalf("%s resource identity: %v", svc, r)
		}
	}
	milestone(t, "P05-A19/A20 execution %s: request trace %s; execution spans api=%d dispatcher=%d worker=%d with namespace %s release %s",
		id, traceID, len(services["wslab-api"]), len(services["wslab-dispatcher"]), len(services["wslab-worker"]), ns(s), release)

	// Logs: one route per component, no duplicate route for Go services.
	for _, svc := range []string{"wslab-api", "wslab-worker", "wslab-dispatcher", "wslab-web", "wslab-entry"} {
		if n := lines(loki(t, s, "logs "+svc, fmt.Sprintf(`{service_namespace=%q, service_name=%q}`, ns(s), svc))); n == 0 {
			t.Fatalf("no Loki records for %s in %s", svc, ns(s))
		}
	}
	if n := lines(loki(t, s, "go via forwarding", fmt.Sprintf(`{service_namespace=%q, service_name=~"wslab-api|wslab-worker|wslab-dispatcher"} | wslab_log_route="fluentd-forward"`, ns(s)))); n != 0 {
		t.Fatalf("Go services also forwarded through the log driver: %d records (duplicate route)", n)
	}
	if n := lines(loki(t, s, "forwarded route", fmt.Sprintf(`{service_namespace=%q, service_name=~"wslab-web|wslab-entry"} | wslab_log_route="fluentd-forward"`, ns(s)))); n == 0 {
		t.Fatal("web/entry records lack the forwarded route label")
	}
	goLogs := lines(loki(t, s, "execution logs (go)", fmt.Sprintf(`{service_namespace=%q} | execution_id=%q`, ns(s), id)))
	entryLogs := lines(loki(t, s, "execution logs (entry)", fmt.Sprintf(`{service_namespace=%q, service_name="wslab-entry"} |= %q`, ns(s), id)))
	if goLogs == 0 || entryLogs == 0 {
		t.Fatalf("execution %s logs: go=%d entry=%d", id, goLogs, entryLogs)
	}
	milestone(t, "P05-A19 Loki: records for api/worker/dispatcher (OTLP bridge) and web/entry (fluentd forward); execution %s: %d Go records by execution_id, %d entry records", id, goLogs, entryLogs)

	// Metrics.
	for name, expr := range map[string]string{
		"succeeded executions":  fmt.Sprintf(`sum(wslab_executions{service_namespace=%q, wslab_execution_state="succeeded"}) > 0`, ns(s)),
		"outbox status":         fmt.Sprintf(`sum by (wslab_outbox_status) (wslab_outbox_commands{service_namespace=%q})`, ns(s)),
		"usage attempts":        fmt.Sprintf(`sum by (wslab_model_mode, wslab_attempt_kind) (wslab_usage_attempts{service_namespace=%q})`, ns(s)),
		"followups route":       fmt.Sprintf(`sum(http_server_request_duration_seconds_count{service_namespace=%q, http_route="/api/v1/followups"}) > 0`, ns(s)),
		"model calls":           fmt.Sprintf(`sum(wslab_maestro_model_calls_total{service_namespace=%q, wslab_model_mode="mock"}) > 0`, ns(s)),
		"approval wait":         fmt.Sprintf(`sum(wslab_journey_approval_wait_seconds_count{service_namespace=%q}) > 0`, ns(s)),
		"dispatcher deliveries": fmt.Sprintf(`sum(wslab_outbox_deliveries_total{service_namespace=%q, wslab_outcome="delivered"}) > 0`, ns(s)),
	} {
		if len(prom(t, s, name, expr)) == 0 {
			t.Fatalf("metric %s: no data for %s", name, expr)
		}
	}
	up := prom(t, s, "processes", fmt.Sprintf(`max by (service_name) (wslab_process_uptime_seconds{service_namespace=%q})`, ns(s)))
	if len(up) < 3 {
		t.Fatalf("process metrics for %d components, want api, worker, dispatcher", len(up))
	}
	milestone(t, "P05-A19 Prometheus: journey, outbox, usage, route, model, approval, dispatcher and process series present for %s", ns(s))
}

// grafana calls the Grafana HTTP API with basic credentials.
func grafana(t *testing.T, user, pass, path string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, grafanaURL+path, nil)
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := (&http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		t.Fatalf("grafana %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := obsevidence.ReadBody(resp.Body, 4<<20)
	if err != nil {
		t.Fatalf("grafana %s: %v", path, err)
	}
	return resp.StatusCode, b
}

// P05-A21: the three provisioned dashboards exist behind non-default
// credentials, and their queries return real data for this environment
// (panels that may legitimately be empty are listed).
func TestObservabilityDashboards(t *testing.T) {
	s := load(t)
	pw, err := os.ReadFile(filepath.Join(filepath.Dir(s.pwDir), "secrets", "grafana_admin_password"))
	if err != nil {
		t.Fatal(err)
	}
	pass := strings.TrimSpace(string(pw))
	if c, _ := grafana(t, "", "", "/api/search"); c != http.StatusUnauthorized {
		t.Fatalf("anonymous Grafana access: %d", c)
	}
	if c, _ := grafana(t, "admin", "admin", "/api/search"); c != http.StatusUnauthorized {
		t.Fatalf("default Grafana credentials: %d", c)
	}
	execID := obsJourney
	if execID == "" {
		t.Skip("needs TestObservabilitySignals")
	}
	optional := map[string]bool{ // empty is a truthful state in a short local run
		"Budget stops (24h)": true, "Live permit (study-wide)": false, "Worker step errors (retried)": true,
		"Telemetry export errors (15m)": true, "Dispatcher delivery latency p95": true, "Model call latency p95 by mode": true,
		"Approval wait (p50, p95)": true, "API latency p95 by route": true, "Dispatcher results (rate)": true,
		"API requests by route and status": true, "Collector queue and refused items": true, "Warnings and errors": true,
	}
	for _, uid := range []string{"wslab-reference-journey", "wslab-platform-health", "wslab-study-cost-usage"} {
		c, b := grafana(t, "wslab-admin", pass, "/api/dashboards/uid/"+uid)
		if c != http.StatusOK {
			t.Fatalf("dashboard %s: %d", uid, c)
		}
		var d struct {
			Dashboard struct {
				Panels []struct {
					Title      string `json:"title"`
					Datasource struct {
						UID string `json:"uid"`
					} `json:"datasource"`
					Targets []struct {
						Expr  string `json:"expr"`
						Query string `json:"query"`
					} `json:"targets"`
				} `json:"panels"`
			} `json:"dashboard"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatal(err)
		}
		populated := 0
		for _, p := range d.Dashboard.Panels {
			if len(p.Targets) == 0 {
				continue
			}
			n := 0
			for _, tg := range p.Targets {
				expr := strings.NewReplacer("$namespace", ns(s), "$execution_id", execID).Replace(tg.Expr + tg.Query)
				switch p.Datasource.UID {
				case "prometheus":
					n += len(prom(t, s, uid+" / "+p.Title, expr))
				case "loki":
					n += lines(loki(t, s, uid+" / "+p.Title, expr))
				case "tempo":
					n += len(tempoSearch(t, s, uid+" / "+p.Title, expr))
				}
			}
			if n > 0 {
				populated++
			} else if !optional[p.Title] {
				t.Errorf("%s: panel %q has no data", uid, p.Title)
			}
		}
		milestone(t, "P05-A21 dashboard %s: %d of %d query panels populated for %s / execution %s", uid, populated, len(d.Dashboard.Panels), ns(s), execID)
	}
}

// P05-A22: with the collector (and every LGTM backend) stopped, a journey
// runs to its effect while the API and worker are restarted; audit, usage
// and the effect stay correct, export failures are bounded and visible, and
// telemetry resumes after the collector returns. An unsampled request has
// the same durable outcome and exports no trace.
func TestObservabilityCollectorOutage(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	compose(t, "stop", "otel-collector")
	restored := false
	t.Cleanup(func() {
		if !restored {
			compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "otel-collector")
		}
	})
	outageAt := time.Now()
	body, _ := json.Marshal(map[string]any{"contactId": contactAViewer, "instruction": "Synthetic follow-up during a collector outage",
		"dueAt": dueIn(40 * time.Second), "requestId": newUUID()})
	r := s.api(t, http.MethodPost, "/api/v1/followups", tok, "", json.RawMessage(body))
	id, _ := r.body["executionId"].(string)
	if r.status != http.StatusAccepted || id == "" {
		t.Fatalf("request during outage: %d", r.status)
	}
	s.awaitState(t, tok, id, 2*time.Minute, "awaiting_approval")
	started := time.Now()
	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--force-recreate", "--no-deps", "api", "worker")
	restart := time.Since(started)
	tok = s.apiToken(t)
	// The entry re-resolves the replaced API within its 10 s resolver
	// validity; a gateway error before that is retried with the SAME
	// request ID (idempotent decision), as a client would.
	decision := map[string]any{"proposalRevision": 1, "decision": "approve", "requestId": newUUID()}
	var dr apiResp
	for range 10 {
		dr = s.api(t, http.MethodPost, "/api/v1/executions/"+id+"/decision", tok, "", decision)
		if dr.status != http.StatusBadGateway && dr.status != http.StatusGatewayTimeout {
			break
		}
		time.Sleep(3 * time.Second)
	}
	if dr.status != http.StatusAccepted && dr.status != http.StatusOK {
		t.Fatalf("decision during outage: %d", dr.status)
	}
	s.awaitState(t, tok, id, 3*time.Minute, "succeeded")
	rec := durableRecord(t, id)
	wantDurable(t, id, rec)
	diag := compose(t, "logs", "--no-color", "--since", outageAt.UTC().Format(time.RFC3339), "api", "worker", "dispatcher")
	if !strings.Contains(diag, "telemetry export error") {
		t.Fatal("export failures during the outage are not diagnosable in the local process logs")
	}
	milestone(t, "P05-A22 execution %s succeeded with the collector stopped and api+worker recreated (%s): %s", id, restart.Round(time.Second), rec)

	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "--no-deps", "otel-collector")
	restored = true
	time.Sleep(25 * time.Second)
	if len(prom(t, s, "export errors after outage", fmt.Sprintf(`sum by (service_name) (wslab_telemetry_export_errors_total{service_namespace=%q}) > 0`, ns(s)))) == 0 {
		t.Fatal("export errors are not visible after recovery")
	}
	_ = version(t, s) // one fresh request after recovery
	time.Sleep(10 * time.Second)
	fresh := fmt.Sprintf(`sum(count_over_time({service_namespace=%q, service_name=~"wslab-api|wslab-entry"}[1m]))`, ns(s))
	fb := backend(t, "3100", "/loki/api/v1/query", url.Values{"query": {fresh}})
	evidence(t, s, "logs after recovery", fresh, fb)
	if !bytes.Contains(fb, []byte(`"result":[{`)) {
		t.Fatalf("no fresh records after the collector returned: %s", fb)
	}
	// Unsampled caller context, once the collector is back: the same
	// durable outcome and no exported trace. A sampled control journey sent
	// right after it must be found in Tempo first, so the absence cannot be
	// an export gap (with the collector stopped no trace could be exported
	// whatever the sampling decision).
	tok = s.apiToken(t)
	unsampled, sampled := randomHex(16), randomHex(16)
	id2 := s.journey(t, tok, "Synthetic unsampled follow-up", map[string]string{"Traceparent": "00-" + unsampled + "-00f067aa0ba902b7-00"})
	wantDurable(t, id2, durableRecord(t, id2))
	id3 := s.journey(t, tok, "Synthetic sampled control follow-up", map[string]string{"Traceparent": "00-" + sampled + "-00f067aa0ba902b7-01"})
	wantDurable(t, id3, durableRecord(t, id3))
	awaitControl(t, "sampled control trace in Tempo", 2*time.Minute, func() (bool, string) {
		cb, err := backendStatus("3200", "/api/traces/"+sampled, nil)
		if err == nil {
			evidence(t, s, "sampled control trace", "/api/traces/"+sampled, cb)
		}
		return err == nil, fmt.Sprintf("lookup: %v", err)
	})
	tb, terr := backendStatus("3200", "/api/traces/"+unsampled, nil)
	evidence(t, s, "unsampled trace", "/api/traces/"+unsampled, tb)
	if terr == nil {
		t.Fatalf("unsampled trace %s was exported", unsampled)
	}
	// F03: only Tempo's own "trace not found" (404 with an empty body)
	// proves absence; a failed query, or a 404 of an unknown path ("404
	// page not found"), does not.
	var xe *exec.ExitError
	if !errors.As(terr, &xe) || xe.ExitCode() != 22 || !strings.Contains(string(xe.Stderr), "404") || len(bytes.TrimSpace(tb)) != 0 {
		t.Fatalf("unsampled trace lookup was not Tempo's trace-not-found answer: %v %q", terr, tb)
	}
	milestone(t, "P05-A22 after the collector returned, unsampled execution %s (trace %s) succeeded with the same durable record and no exported trace, while the sampled control execution %s (trace %s) is in Tempo; telemetry resumed and export errors are queryable",
		id2, unsampled, id3, sampled)
}

// P05-A23: synthetic secret/payload markers never reach logs, telemetry,
// metric labels, workflow history or API errors; exported label sets are
// finite; no public OTLP path or privileged collector.
func TestObservabilityRedactionAndCardinality(t *testing.T) {
	s := load(t)
	tok := s.apiToken(t)
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	marker := "wslabp05marker" + hex.EncodeToString(b)
	obsMarker = marker
	tokenShaped := "eyJhbGciOiJSUzI1NiJ9." + marker + ".c2lnbmF0dXJl"
	// Contact fields carry the marker too: the trusted tool reads the
	// display name into the model context during preparation.
	orig := q(t, "SELECT display_name || '|' || email FROM wslab_customer_service.contacts WHERE contact_id = '%s'", contactAViewer)
	name, email, _ := strings.Cut(orig, "|")
	t.Cleanup(func() {
		q(t, "UPDATE wslab_customer_service.contacts SET display_name = $wslab$%s$wslab$, email = $wslab$%s$wslab$ WHERE contact_id = '%s'",
			name, email, contactAViewer)
	})
	q(t, "UPDATE wslab_customer_service.contacts SET display_name = display_name || ' %s', email = '%s@example.invalid' WHERE contact_id = '%s'",
		marker, marker, contactAViewer)
	id := s.journey(t, tok, "Synthetic follow-up "+marker+" with token "+tokenShaped, nil)

	// A forged token-shaped credential and a marker in a rejected request
	// body: refused without echoing them. (Identifiers in URL paths are
	// logged by design, so markers are never placed there.) Each carries a
	// known sampled trace ID, so its own records are the positive control
	// of the sources where the marker could leak.
	forgedTrace, badTrace := randomHex(16), randomHex(16)
	rejected := func(method, path, auth string, body []byte, trace string) (int, []byte) {
		t.Helper()
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, _ := http.NewRequest(method, s.entry+path, rd)
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("Traceparent", "00-"+trace+"-00f067aa0ba902b7-01")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := s.client(nil).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := obsevidence.ReadBody(resp.Body, 1<<20)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return resp.StatusCode, b
	}
	if code, b := rejected(http.MethodGet, "/api/v1/contacts/"+contactAViewer, tokenShaped, nil, forgedTrace); code != http.StatusUnauthorized ||
		bytes.Contains(b, []byte(marker)) {
		t.Fatalf("forged token: %d echo=%v", code, bytes.Contains(b, []byte(marker)))
	}
	badBody, _ := json.Marshal(map[string]any{"contactId": contactAViewer, "instruction": "Synthetic " + marker, "dueAt": marker,
		"requestId": newUUID()})
	if code, b := rejected(http.MethodPost, "/api/v1/followups", tok, badBody, badTrace); code != http.StatusBadRequest ||
		bytes.Contains(b, []byte(marker)) {
		t.Fatalf("invalid request body: %d echo=%v", code, bytes.Contains(b, []byte(marker)))
	}

	// F03: the positive controls are established first (bounded polling,
	// no fixed sleep): the execution's records and the API record of each
	// rejected request in Loki, all three traces in the collector export,
	// and the request route among the metric label values of this window.
	// Only then is the absence of the marker read.
	var traces []byte
	var lokiControl int
	window := url.Values{"start": {fmt.Sprint(obsStarted.Unix())}, "end": {fmt.Sprint(time.Now().Add(time.Hour).Unix())}}
	awaitControl(t, "redaction positive controls", 2*time.Minute, func() (bool, string) {
		lokiControl = lines(loki(t, s, "loki control: execution logs", fmt.Sprintf(`{service_namespace=%q} | execution_id=%q`, ns(s), id)))
		forged := lines(loki(t, s, "loki control: forged-token request", fmt.Sprintf(`{service_namespace=%q, service_name="wslab-api"} | trace_id=%q | status="401"`, ns(s), forgedTrace)))
		bad := lines(loki(t, s, "loki control: rejected body", fmt.Sprintf(`{service_namespace=%q, service_name="wslab-api"} | trace_id=%q | status="400"`, ns(s), badTrace)))
		var err error
		if traces, err = obsevidence.ReadExport(s.otelFile); err != nil {
			t.Fatalf("trace export: %v", err)
		}
		inExport := bytes.Contains(traces, []byte(id)) && bytes.Contains(traces, []byte(forgedTrace)) && bytes.Contains(traces, []byte(badTrace))
		return lokiControl > 0 && forged > 0 && bad > 0 && inExport,
			fmt.Sprintf("loki execution=%d forged=%d bad=%d; export has all three traces=%v", lokiControl, forged, bad, inExport)
	})

	wid, run := workflowID(t, id)
	hist := withDecodedPayloads(t, temporalCLI(t, "workflow", "show", "-w", wid, "-r", run, "-o", "json"))
	logs := compose(t, "logs", "--no-color", "api", "worker", "dispatcher", "web", "entry", "temporal", "otel-collector")
	labelNames, err := obsevidence.Strings(backend(t, "9090", "/api/v1/labels", window))
	if err != nil {
		t.Fatalf("prometheus label names: %v", err)
	}
	if !slices.Contains(labelNames, "http_route") {
		t.Fatalf("prometheus control: label http_route absent from %v", labelNames)
	}
	var labelValues bytes.Buffer
	for _, l := range labelNames {
		vals, err := obsevidence.Strings(backend(t, "9090", "/api/v1/label/"+l+"/values", window))
		if err != nil {
			t.Fatalf("prometheus values of %s: %v", l, err)
		}
		labelValues.WriteString(strings.Join(vals, "\n") + "\n")
	}
	lokiHits := lines(loki(t, s, "marker in loki", fmt.Sprintf(`{service_name=~".+"} |= %q`, marker)))
	found, err := obsevidence.Scan(marker, []obsevidence.Source{
		{Name: "workflow history", Data: hist, Control: id},
		{Name: "service logs", Data: []byte(logs), Control: id},
		{Name: "service logs (forged-token request)", Data: []byte(logs), Control: forgedTrace},
		{Name: "service logs (rejected body)", Data: []byte(logs), Control: badTrace},
		{Name: "trace export", Data: traces, Control: id},
		{Name: "trace export (forged-token request)", Data: traces, Control: forgedTrace},
		{Name: "trace export (rejected body)", Data: traces, Control: badTrace},
		{Name: "metric labels", Data: labelValues.Bytes(), Control: "/api/v1/followups"},
	})
	if err != nil {
		t.Fatalf("redaction evidence: %v", err)
	}
	if lokiHits != 0 {
		found = append(found, "loki")
	}
	if len(found) != 0 {
		t.Fatalf("marker leaked to %v", found)
	}
	if q(t, "SELECT count(*) FROM wslab_customer_service.executions WHERE execution_id = '%s' AND instruction LIKE '%%%s%%'", id, marker) != "1" ||
		q(t, "SELECT count(*) FROM wslab_customer_service.contacts WHERE contact_id = '%s' AND display_name LIKE '%%%s%%'", contactAViewer, marker) != "1" {
		t.Fatal("control: the marker is not in the governed instruction and contact columns")
	}
	milestone(t, "P05-A23 a random synthetic marker (instruction, contact display name/email, token-shaped value, forged bearer token, rejected body) scanned in workflow history, service logs, trace export (%d bytes), Loki and %d Prometheus label names' values of this window and API errors: none found; positive controls read before the scan: execution %s in workflow history %s, service logs, trace export and %d Loki records; the forged-token (401, trace %s) and rejected-body (400, trace %s) requests in Loki API records, service logs and trace export; route /api/v1/followups among label values; marker present in executions.instruction and contacts.display_name",
		len(traces), len(labelNames), id, wid, lokiControl, forgedTrace, badTrace)

	// Cardinality: finite metric label names and Loki index labels.
	allowedMetric := regexp.MustCompile(`^(__name__|job|instance|service_name|service_namespace|service_version|deployment_environment_name|` +
		`wslab_[a-z_]+|http_request_method|http_response_status_code|http_route|network_protocol_name|network_protocol_version|url_scheme|` +
		`otel_scope_[a-z_]+|le|exporter|receiver|processor|transport|data_type|span_kind|span_name|status_code|client|server|connection_type|` +
		`service_instance_id|telemetry_sdk_[a-z_]+|host_[a-z_]+|os_[a-z_]+|process_[a-z_]+|container_[a-z_]+|exported_[a-z_]+|` +
		`failure|error_type|otel_signal|otel_component_[a-z_]+|inserted|server_address|server_port|wslab_[a-z_]+)$`)
	forbidden := regexp.MustCompile(`(execution|tenant|subject|contact|trace|command|request_id|attempt_id|instance_id|user)`)
	sexpr := fmt.Sprintf(`count by (__name__) ({__name__=~"wslab_.+|http_server_.+", service_namespace=%q})`, ns(s))
	sb := backend(t, "9090", "/api/v1/query", url.Values{"query": {sexpr}})
	evidence(t, s, "wslab series", sexpr, sb)
	series, err := obsevidence.Vector(sb)
	if err != nil {
		t.Fatalf("series count: %v", err)
	}
	if len(series) == 0 {
		t.Fatalf("series control: no wslab/http series for %s", ns(s))
	}
	total := 0
	for _, r := range series {
		n, err := obsevidence.Count(r.Value)
		if err != nil {
			t.Fatalf("series count of %v: %v", r.Metric, err)
		}
		total += n
		if n > 300 {
			t.Errorf("metric %v has %d series", r.Metric, n)
		}
	}
	var mlabels, llabels struct{ Data []string }
	mlabels.Data, err = obsevidence.Strings(backend(t, "9090", "/api/v1/labels", url.Values{"match[]": {fmt.Sprintf(`{__name__=~"wslab_.+|http_server_.+", service_namespace=%q}`, ns(s))}}))
	if err != nil {
		t.Fatalf("metric label names: %v", err)
	}
	if !slices.Contains(mlabels.Data, "http_route") || !slices.Contains(mlabels.Data, "service_namespace") {
		t.Fatalf("metric label control: %v", mlabels.Data)
	}
	for _, l := range mlabels.Data {
		if !allowedMetric.MatchString(l) || (forbidden.MatchString(l) && !strings.HasPrefix(l, "wslab_execution_state")) {
			t.Errorf("unexpected metric label %q", l)
		}
	}
	// Index labels of every stream with data in the test window (the series
	// endpoint filters by time; the label-names endpoint may also answer
	// from index periods outside the window).
	lb := backend(t, "3100", "/loki/api/v1/series", url.Values{"match[]": {`{service_name=~".+"}`},
		"start": {fmt.Sprint(obsStarted.Add(-time.Hour).UnixNano())}, "end": {fmt.Sprint(time.Now().Add(time.Minute).UnixNano())}})
	evidence(t, s, "loki series", "index label sets of the streams in the window", lb)
	var streams int
	llabels.Data, streams, err = obsevidence.SeriesLabels(lb)
	if err != nil {
		t.Fatalf("loki series: %v", err)
	}
	if streams == 0 || !slices.Contains(llabels.Data, "service_name") || !slices.Contains(llabels.Data, "service_namespace") {
		t.Fatalf("loki series control: %d streams, labels %v", streams, llabels.Data)
	}
	for _, l := range llabels.Data {
		if forbidden.MatchString(l) {
			t.Errorf("high-cardinality Loki index label %q", l)
		}
	}
	evidence(t, s, "metric labels", "wslab_* and http_server_* label names", mustJSON(mlabels.Data))
	evidence(t, s, "loki labels", "index label names", mustJSON(llabels.Data))
	milestone(t, "P05-A23 %d wslab/http series for %s; metric labels %v; Loki index labels of %d streams in the window %v", total, ns(s),
		mlabels.Data, streams, llabels.Data)

	// No public OTLP path and no privileged collector.
	published, err := exec.Command("docker", "port", containerID(t, "otel-collector")).Output()
	if err != nil || strings.Contains(string(published), "4318") || strings.Contains(string(published), "4317") ||
		strings.Contains(string(published), "0.0.0.0") {
		t.Fatalf("collector published ports: %s %v", published, err)
	}
	if r := s.api(t, http.MethodPost, "/v1/traces", "", "", map[string]any{}); r.status != http.StatusNotFound {
		t.Fatalf("entry /v1/traces: %d", r.status)
	}
	insp, err := exec.Command("docker", "inspect", "-f", "{{.HostConfig.Privileged}} {{.HostConfig.PidMode}} {{range .Mounts}}{{.Source}} {{end}}",
		containerID(t, "otel-collector")).Output()
	if err != nil || !strings.HasPrefix(string(insp), "false ") || strings.Contains(string(insp), "docker.sock") ||
		strings.Contains(string(insp), " host ") {
		t.Fatalf("collector privileges: %s %v", insp, err)
	}
	milestone(t, "P05-A23 collector unprivileged without Docker socket or host PID; OTLP not published; entry /v1/traces 404")
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
