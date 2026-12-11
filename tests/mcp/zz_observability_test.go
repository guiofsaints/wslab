//go:build mcp

package mcplive

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// otlpFile is the subset of the collector's OTLP/JSON file export we read.
type otlpFile struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []kv `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []struct {
				TraceID    string `json:"traceId"`
				Name       string `json:"name"`
				Attributes []kv   `json:"attributes"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type kv struct {
	Key   string `json:"key"`
	Value struct {
		S string `json:"stringValue"`
		I string `json:"intValue"`
	} `json:"value"`
}

func attrs(l []kv) map[string]string {
	m := map[string]string{}
	for _, a := range l {
		m[a.Key] = a.Value.S + a.Value.I
	}
	return m
}

// TestTelemetryCorrelation: a real authenticated MCP call is exported by the
// local collector as one trace joining the MCP boundary span and the
// capability span, labelled with the selected environment and release.
func TestTelemetryCorrelation(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	trace := hex.EncodeToString(b)
	h := callHeaders("contacts_get", map[string]string{"Traceparent": "00-" + trace + "-00f067aa0ba902b7-01"})
	r := s.raw(t, http.MethodPost, f.opFull, rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": contactAViewer}}), h)
	if r.status != http.StatusOK || r.rpc.Error != nil {
		t.Fatalf("call: %d", r.status)
	}
	resp, err := s.client(nil).Get(s.entry + "/version")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&v)
	_ = resp.Body.Close() // fully decoded

	var mcpSpan, capSpan map[string]string
	var res map[string]string
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) && (mcpSpan == nil || capSpan == nil) {
		time.Sleep(2 * time.Second)
		fh, err := os.Open(s.otelFile)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
		for sc.Scan() {
			var o otlpFile
			if json.Unmarshal(sc.Bytes(), &o) != nil {
				continue
			}
			for _, rs := range o.ResourceSpans {
				for _, ss := range rs.ScopeSpans {
					for _, sp := range ss.Spans {
						if sp.TraceID != trace {
							continue
						}
						switch sp.Name {
						case "mcp tools/call":
							mcpSpan, res = attrs(sp.Attributes), attrs(rs.Resource.Attributes)
						case "customer_service.GetContact":
							capSpan = attrs(sp.Attributes)
						}
					}
				}
			}
		}
		_ = fh.Close() // read-only
	}
	if mcpSpan == nil || capSpan == nil {
		t.Fatalf("trace not exported: mcp=%v capability=%v", mcpSpan != nil, capSpan != nil)
	}
	if mcpSpan["wslab.mcp.tool"] != "contacts_get" || mcpSpan["wslab.mcp.method"] != "tools/call" || mcpSpan["rpc.system"] != "mcp" ||
		res["wslab.environment.id"] != s.envID || res["wslab.release.id"] != v["releaseId"] {
		t.Fatalf("span attributes mcp=%v resource env=%q release=%q", mcpSpan, res["wslab.environment.id"], res["wslab.release.id"])
	}
	milestone(t, "collector trace %s: span 'mcp tools/call' {rpc.system=mcp wslab.mcp.method=tools/call wslab.mcp.tool=contacts_get wslab.mcp.outcome=%s} + 'customer_service.GetContact' {wslab.authz.outcome=%s}; resource environment=%s release=%s; model mode none",
		trace, mcpSpan["wslab.mcp.outcome"], capSpan["wslab.authz.outcome"], res["wslab.environment.id"], res["wslab.release.id"])
}

// TestIdentityOutage (opt-in: WSLAB_MCP_OUTAGE=1, run by the evidence
// procedure): cached keys keep MCP working while Keycloak is down; a cold
// cache fails closed with 503 identity_unavailable; the same token works
// again after recovery. Keycloak is always restarted.
func TestIdentityOutage(t *testing.T) {
	if os.Getenv("WSLAB_MCP_OUTAGE") != "1" {
		t.Skip("run through make test-local-acceptance (stops Keycloak and restarts the API)")
	}
	s := load(t)
	f := s.fixtures(t)
	call := func() rawResp {
		return s.raw(t, http.MethodPost, f.opFull, rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": contactAViewer}}), callHeaders("contacts_get", nil))
	}
	if r := call(); r.status != http.StatusOK {
		t.Fatalf("before outage: %d", r.status)
	}
	defer compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "keycloak")
	compose(t, "stop", "keycloak")
	if r := call(); r.status != http.StatusOK {
		t.Fatalf("warm cache during outage: %d", r.status)
	}
	compose(t, "restart", "api")
	for i := 0; ; i++ {
		resp, err := s.client(nil).Get(s.entry + "/health/ready")
		if err == nil {
			_ = resp.Body.Close() // status only
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if i > 30 {
			t.Fatal("API not ready after restart")
		}
		time.Sleep(2 * time.Second)
	}
	r := call()
	if r.status != http.StatusServiceUnavailable || problemCode(r) != "identity_unavailable" || strings.Contains(string(r.body), "@") {
		t.Fatalf("cold cache during outage: %d %q", r.status, problemCode(r))
	}
	milestone(t, "Keycloak stopped: warm JWKS cache -> 200; API restarted (cold cache) -> 503 identity_unavailable")
	compose(t, "up", "-d", "--wait", "--wait-timeout", "180", "keycloak")
	for i := 0; ; i++ {
		if r := call(); r.status == http.StatusOK {
			break
		}
		if i > 18 {
			t.Fatal("no recovery after Keycloak restart")
		}
		time.Sleep(5 * time.Second)
	}
	milestone(t, "Keycloak restarted: the same token -> 200 (recovered)")
}

// TestZZLeakScan runs last: no credential, password or contact email seen
// during the run appears in this run's service logs and collector exports,
// the evidence directory or the milestones. Only counts are reported.
func TestZZLeakScan(t *testing.T) {
	s := load(t)
	sources := map[string]string{}
	for _, svc := range []string{"api", "entry", "keycloak", "web"} {
		sources["logs:"+svc] = compose(t, "logs", "--no-color", "--since", runStart.UTC().Format(time.RFC3339), svc)
	}
	// WSLAB-P05-CORRECTIONS F03 (same false-pass class): a source that
	// cannot be read, or holds none of this run's exports, fails the scan
	// instead of being left out of it.
	b, err := os.ReadFile(s.otelFile)
	if err != nil || int64(len(b)) <= otelOffset {
		t.Fatalf("collector export: %d bytes, offset %d at the start of the run: %v", len(b), otelOffset, err)
	}
	sources["collector"] = string(b[otelOffset:]) // this run's exports
	if s.out != "" {
		ents, err := os.ReadDir(s.out)
		if err != nil {
			t.Fatalf("evidence directory: %v", err)
		}
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(s.out, e.Name()))
			if err != nil {
				t.Fatalf("evidence file %s: %v", e.Name(), err)
			}
			sources["evidence:"+e.Name()] = string(b)
		}
	}
	milestoneMu.Lock()
	sources["milestones"] = strings.Join(milestones, "\n")
	milestoneMu.Unlock()

	var markers []string
	secretMu.Lock()
	for _, v := range secrets {
		if p := strings.Split(v, "."); len(p) == 3 && len(p[1]) > 60 {
			markers = append(markers, p[1][20:60], p[2][:20]) // payload and signature slices
		} else {
			markers = append(markers, v)
		}
	}
	secretMu.Unlock()
	ents, err := os.ReadDir(s.pwDir)
	if err != nil {
		t.Fatalf("fixture password directory: %v", err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(s.pwDir, e.Name()))
		if err != nil {
			t.Fatalf("fixture password %s: %v", e.Name(), err)
		}
		markers = append(markers, strings.TrimSpace(string(b)))
	}
	markers = append(markers, "@tenant-a.wslab.test", "@tenant-b.wslab.test", "code_verifier=", "client_secret=")
	jwt := regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}`)
	if len(markers) < 10 {
		t.Fatal("too few markers: the scan would prove nothing")
	}
	bad := 0
	for name, text := range sources {
		n := len(jwt.FindAllStringIndex(text, -1))
		for _, m := range markers {
			if m != "" {
				n += strings.Count(text, m)
			}
		}
		if n != 0 {
			bad++
			t.Errorf("%s: %d sensitive-marker occurrences", name, n)
		}
	}
	milestone(t, "leak scan: %d sources (api/entry/keycloak/web logs, collector, evidence files, milestones) x %d markers (run tokens/codes/verifiers/state, fixture passwords, contact email domains, JWT/Bearer patterns): %d sources with hits", len(sources), len(markers), bad)
}
