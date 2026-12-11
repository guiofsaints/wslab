//go:build smoke

// Package smoke checks the running local stack only through the published
// HTTPS entry, with a client that trusts exactly the project-local CA. It
// never disables certificate verification.
package smoke

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

type stack struct {
	entry   string
	client  *http.Client
	build   map[string]string
	record  *environment.Record
	project string
}

func load(t *testing.T) stack {
	t.Helper()
	entry := os.Getenv("WSLAB_ENTRY_URL")
	if entry == "" {
		t.Skip("WSLAB_ENTRY_URL not set: run through `make smoke ENV=<id>`")
	}
	pem, err := os.ReadFile(os.Getenv("WSLAB_CA_FILE"))
	if err != nil {
		t.Fatalf("CA file: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("CA file has no certificates")
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:   &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2: true,
			Proxy:             nil, // loopback entry; never route through a proxy
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	build := map[string]string{}
	f, err := os.Open(os.Getenv("WSLAB_BUILD_ENV"))
	if err != nil {
		t.Fatalf("build env: %v", err)
	}
	defer func() { _ = f.Close() }() // read-only file
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			build[k] = v
		}
	}
	rec, err := environment.Load(os.Getenv("WSLAB_ENV_FILE"))
	if err != nil {
		t.Fatalf("environment record: %v", err)
	}
	return stack{entry: strings.TrimRight(entry, "/"), client: client, build: build, record: rec, project: os.Getenv("WSLAB_COMPOSE_PROJECT")}
}

func (s stack) do(t *testing.T, method, path string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, s.entry+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }() // the body is fully read below; read errors fail the test
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

func TestTLSIsVerifiedAgainstProjectCA(t *testing.T) {
	s := load(t)
	resp, _ := s.do(t, http.MethodGet, "/health/live", nil)
	if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 {
		t.Fatal("no verified certificate chain")
	}
	leaf := resp.TLS.PeerCertificates[0]
	if err := leaf.VerifyHostname("localhost"); err != nil {
		t.Fatal(err)
	}
	t.Logf("protocol=%s tls=%x leaf-issuer=%q notAfter=%s", resp.Proto, resp.TLS.Version, leaf.Issuer.CommonName, leaf.NotAfter.Format(time.RFC3339))

	// The same client without the project CA must fail: trust is not implicit.
	bare := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool()}, Proxy: nil}}
	if _, err := bare.Get(s.entry + "/health/live"); err == nil {
		t.Fatal("entry accepted by a client that does not trust the project CA")
	}
}

func TestOperationalEndpoints(t *testing.T) {
	s := load(t)
	for _, path := range []string{"/health/live", "/health/ready", "/version"} {
		resp, body := s.do(t, http.MethodGet, path, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, body)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("%s content type %q", path, ct)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s cache-control %q", path, cc)
		}
	}
}

func TestVersionMatchesBuildAndEnvironmentRecord(t *testing.T) {
	s := load(t)
	_, body := s.do(t, http.MethodGet, "/version", nil)
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"component":           "api",
		"environmentId":       s.record.ID,
		"environmentKind":     string(s.record.Kind),
		"runtimeTarget":       "local",
		"configVersion":       s.record.ConfigVersion,
		"releaseId":           s.build["WSLAB_RELEASE_ID"],
		"sourceState":         s.build["WSLAB_SOURCE_STATE"],
		"sourceContentDigest": s.build["WSLAB_SOURCE_CONTENT_DIGEST"],
		"imageId":             s.build["WSLAB_API_IMAGE_ID"],
		"contractVersion":     "0.4.0",
		"schemaVersion":       float64(8),
	}
	if rev := s.build["WSLAB_SOURCE_REVISION"]; rev != "" {
		want["sourceRevision"] = rev
	} else {
		want["sourceRevision"] = nil
	}
	for k, w := range want {
		if v[k] != w {
			t.Errorf("%s = %v, want %v", k, v[k], w)
		}
	}
	t.Logf("version: %s", body)
}

func TestMethodsOutsideContractAreRejected(t *testing.T) {
	s := load(t)
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodHead} {
		resp, body := s.do(t, m, "/version", nil)
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET" {
			t.Fatalf("%s /version: %d allow=%q", m, resp.StatusCode, resp.Header.Get("Allow"))
		}
		if m != http.MethodHead {
			assertProblem(t, resp, body, "method_not_allowed")
		}
	}
}

func assertProblem(t *testing.T, resp *http.Response, body []byte, code string) {
	t.Helper()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type %q body %s", ct, body)
	}
	var p map[string]any
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("problem body: %v", err)
	}
	if p["code"] != code || p["type"] != "urn:wslab:problem:"+strings.ReplaceAll(code, "_", "-") || p["status"] != float64(resp.StatusCode) {
		t.Fatalf("problem %v, want code %s", p, code)
	}
}

func TestReservedAndUnknownAPIRoutes(t *testing.T) {
	s := load(t)
	for path, code := range map[string]string{
		"/api":            "not_found",
		"/api/":           "not_found",
		"/api/contacts":   "not_found",
		"/health/unknown": "not_found",
		// /mcp itself is the MCP endpoint since WSLAB-P03 (see
		// TestMCPEndpointAndDiscovery); everything below it stays reserved.
		"/mcp/":          "reserved_route_not_implemented",
		"/mcp/tools":     "reserved_route_not_implemented",
		"/auth":          "reserved_route_not_implemented",
		"/auth/callback": "reserved_route_not_implemented",
		// Keycloak administration and the master realm are never published.
		"/auth/admin/": "reserved_route_not_implemented",
		"/auth/realms/master/.well-known/openid-configuration": "reserved_route_not_implemented",
		"/.well-known/oauth-protected-resource":                "reserved_route_not_implemented",
		"/.well-known/oauth-authorization-server":              "reserved_route_not_implemented",
	} {
		resp, body := s.do(t, http.MethodGet, path, http.Header{"Accept": {"text/html"}})
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		assertProblem(t, resp, body, code)
	}
}

// TestMCPEndpointAndDiscovery checks the public MCP surface without a token:
// the challenge names the protected-resource metadata, which names the
// selected environment's issuer, whose RFC 8414 alias is served verbatim.
func TestMCPEndpointAndDiscovery(t *testing.T) {
	s := load(t)
	id := s.record.Isolation.Identity
	resp, body := s.do(t, http.MethodPost, "/mcp", http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json, text/event-stream"}})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/mcp without token: %d %s", resp.StatusCode, body)
	}
	assertProblem(t, resp, body, "unauthenticated")
	prm := s.entry + "/.well-known/oauth-protected-resource/mcp"
	if c := resp.Header.Get("WWW-Authenticate"); !strings.Contains(c, `resource_metadata="`+prm+`"`) || !strings.Contains(c, `scope="contacts:read"`) {
		t.Fatalf("challenge %q", c)
	}
	resp, body = s.do(t, http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PRM: %d %s", resp.StatusCode, body)
	}
	var m struct {
		Resource string   `json:"resource"`
		AS       []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
		Bearer   []string `json:"bearer_methods_supported"`
	}
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	if m.Resource != id.MCPResource || len(m.AS) != 1 || m.AS[0] != id.Issuer || strings.Join(m.Bearer, ",") != "header" {
		t.Fatalf("PRM %s", body)
	}
	alias := "/.well-known/oauth-authorization-server" + strings.TrimPrefix(id.Issuer, s.entry)
	resp, body = s.do(t, http.MethodGet, alias, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("AS alias: %d %s", resp.StatusCode, body)
	}
	var as map[string]any
	if err := json.Unmarshal(body, &as); err != nil || as["issuer"] != id.Issuer {
		t.Fatalf("AS alias issuer %v (%v)", as["issuer"], err)
	}
	// Only the selected realm is aliased; the foreign and master realms are not.
	for _, other := range []string{"/.well-known/oauth-authorization-server/auth/realms/master", "/.well-known/oauth-authorization-server/auth/realms/wslab-local-foreign"} {
		if r, _ := s.do(t, http.MethodGet, other, nil); r.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d", other, r.StatusCode)
		}
	}
	t.Logf("mcp: challenge ok, PRM resource=%s issuer=%s, AS alias issuer matches", m.Resource, m.AS[0])
}

func TestWebRoutes(t *testing.T) {
	s := load(t)
	resp, body := s.do(t, http.MethodGet, "/", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("/: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !bytes.Contains(body, []byte("WSLAB")) {
		t.Fatal("/ did not render the status page")
	}
	asset := regexp.MustCompile(`/_next/static/[A-Za-z0-9_./~-]+\.(?:js|css)`).Find(body)
	if asset == nil {
		t.Fatal("no static asset referenced from /")
	}
	ar, _ := s.do(t, http.MethodGet, string(asset), nil)
	if ar.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d", asset, ar.StatusCode)
	}
	t.Logf("asset %s cache-control=%q", asset, ar.Header.Get("Cache-Control"))
	rr, rb := s.do(t, http.MethodGet, "/robots.txt", nil)
	if rr.StatusCode != http.StatusOK || !bytes.Contains(rb, []byte("Disallow")) {
		t.Fatalf("/robots.txt: %d", rr.StatusCode)
	}
	// Prefix matching is exact: /mcpx is not the reserved /mcp route.
	mr, _ := s.do(t, http.MethodGet, "/mcpx", nil)
	if strings.HasPrefix(mr.Header.Get("Content-Type"), "application/problem+json") {
		t.Fatal("/mcpx was routed to the API")
	}
	if !strings.HasPrefix(mr.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("/mcpx not served by web: %d %s", mr.StatusCode, mr.Header.Get("Content-Type"))
	}
}

// TestBuildRecordsItsSourceRef checks build provenance: local records select
// a profile (source.ref from-build), and the build records the ref it was
// made from, refs/heads/<branch> or detached, identically in build.env and
// on every runtime image.
func TestBuildRecordsItsSourceRef(t *testing.T) {
	s := load(t)
	ref := s.build["WSLAB_SOURCE_REF"]
	switch {
	case s.record.Kind == "local" && s.record.Source.Ref != "from-build":
		t.Fatalf("local record source.ref = %q, want from-build", s.record.Source.Ref)
	case s.record.Kind != "local" && (s.record.Source.Revision != s.build["WSLAB_SOURCE_REVISION"] || s.build["WSLAB_SOURCE_STATE"] != "clean"):
		// A realized preview/staging/main record (WSLAB-P06) names the
		// exact clean revision its bound release was built from.
		t.Fatalf("%s record revision %q, bound build %q (%s)", s.record.Kind, s.record.Source.Revision, s.build["WSLAB_SOURCE_REVISION"], s.build["WSLAB_SOURCE_STATE"])
	}
	if ref != "detached" && !regexp.MustCompile(`^refs/heads/[A-Za-z0-9._/-]{1,200}$`).MatchString(ref) {
		t.Fatalf("WSLAB_SOURCE_REF = %q, want refs/heads/<branch> or detached", ref)
	}
	for _, img := range []string{"wslab-api", "wslab-web", "wslab-entry"} {
		out, err := exec.Command("docker", "image", "inspect", "-f", `{{index .Config.Labels "dev.wslab.source.ref"}}`,
			img+":"+s.build["WSLAB_RELEASE_ID"]).Output()
		if err != nil {
			t.Fatalf("%s: %v", img, err)
		}
		if got := strings.TrimSpace(string(out)); got != ref {
			t.Fatalf("%s label dev.wslab.source.ref = %q, build.env says %q", img, got, ref)
		}
	}
	t.Logf("build %s: %s at %s (%s)", s.build["WSLAB_RELEASE_ID"], ref, s.build["WSLAB_SOURCE_REVISION"], s.build["WSLAB_SOURCE_STATE"])
}

// allowedPublished lists every host port a local stack may publish. All of
// them bind loopback only: the Grafana UI and the collector's Fluent Forward
// receiver, which the Docker daemon's fluentd log driver reaches from the
// host network namespace (ADR 0011), on ports allocated per environment.
// Since WSLAB-P06 the entry publishes nothing: 127.0.0.1:8443 belongs to
// the access selector only (TestOnlyAccessSelectorPublishesEntry).
var allowedPublished = map[string]string{
	"otel-collector/3000":  "Grafana UI",
	"otel-collector/24224": "Fluent Forward log route",
}

func TestOnlyLoopbackEntryIsPublished(t *testing.T) {
	s := load(t)
	if s.project == "" {
		t.Skip("WSLAB_COMPOSE_PROJECT not set")
	}
	out, err := exec.Command("docker", "ps", "--filter", "label=com.docker.compose.project="+s.project,
		"--format", "{{.Label \"com.docker.compose.service\"}}\t{{.Ports}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	published := regexp.MustCompile(`([0-9a-f.:\[\]]+):(\d+)->(\d+)`)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		svc, ports, _ := strings.Cut(line, "\t")
		for _, m := range published.FindAllStringSubmatch(ports, -1) {
			if _, ok := allowedPublished[svc+"/"+m[3]]; !ok || m[1] != "127.0.0.1" {
				t.Fatalf("unexpected published port on %s: %s", svc, m[0])
			}
		}
		t.Logf("%s: %s", svc, ports)
	}
}

func TestOnlyAccessSelectorPublishesEntry(t *testing.T) {
	out, err := exec.Command("docker", "ps", "--filter", "publish=8443", "--format", `{{.Names}} {{.Label "dev.wslab.access.target"}} {{.Ports}}`).Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	env := os.Getenv("WSLAB_ENV_ID")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "wslab-access "+env+" ") || !strings.Contains(lines[0], "127.0.0.1:8443->8443/tcp") {
		t.Fatalf("8443 publishers: %q (want only wslab-access for %s on 127.0.0.1)", lines, env)
	}
	t.Log(lines[0])
}

// TestTracePropagationThroughEntry sends a caller-chosen W3C traceparent
// through Nginx and finds the API server span parented to it in the local
// collector's file export.
func TestTracePropagationThroughEntry(t *testing.T) {
	s := load(t)
	file := os.Getenv("WSLAB_OTEL_FILE")
	if file == "" {
		t.Skip("WSLAB_OTEL_FILE not set")
	}
	traceID, parent := randHex(16), randHex(8)
	tp := "00-" + traceID + "-" + parent + "-01"
	for _, path := range []string{"/version", "/"} {
		resp, _ := s.do(t, http.MethodGet, path, http.Header{"Traceparent": {tp}})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		found := spansFor(t, file, traceID)
		api, web := found["wslab-api"], found["wslab-web"]
		if len(api) > 0 && len(web) > 0 {
			for _, sp := range api {
				if sp.Name == "GET /version" && sp.ParentSpanID == parent && sp.Kind == 2 {
					t.Logf("api span %q parent=%s instance=%s", sp.Name, sp.ParentSpanID, sp.Instance)
					for _, w := range web {
						t.Logf("web span %q parent=%s instance=%s", w.Name, w.ParentSpanID, w.Instance)
					}
					return
				}
			}
			t.Fatalf("api spans present but none parented to %s: %+v", parent, api)
		}
		if time.Now().After(deadline) {
			t.Fatalf("trace %s not exported (api=%d web=%d spans)", traceID, len(api), len(web))
		}
		time.Sleep(time.Second)
	}
}

type span struct {
	Name, ParentSpanID, Instance string
	Kind                         int
}

func spansFor(t *testing.T, file, traceID string) map[string][]span {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	type attr struct {
		Key   string `json:"key"`
		Value struct {
			S string `json:"stringValue"`
		} `json:"value"`
	}
	out := map[string][]span{}
	for _, line := range bytes.Split(data, []byte("\n")) {
		if !bytes.Contains(line, []byte(traceID)) {
			continue
		}
		var doc struct {
			ResourceSpans []struct {
				Resource struct {
					Attributes []attr `json:"attributes"`
				} `json:"resource"`
				ScopeSpans []struct {
					Spans []struct {
						TraceID      string `json:"traceId"`
						ParentSpanID string `json:"parentSpanId"`
						Name         string `json:"name"`
						Kind         int    `json:"kind"`
					} `json:"spans"`
				} `json:"scopeSpans"`
			} `json:"resourceSpans"`
		}
		if err := json.Unmarshal(line, &doc); err != nil {
			continue
		}
		for _, rs := range doc.ResourceSpans {
			var svc, inst string
			for _, a := range rs.Resource.Attributes {
				switch a.Key {
				case "service.name":
					svc = a.Value.S
				case "service.instance.id":
					inst = a.Value.S
				}
			}
			for _, ss := range rs.ScopeSpans {
				for _, sp := range ss.Spans {
					if sp.TraceID == traceID {
						out[svc] = append(out[svc], span{sp.Name, sp.ParentSpanID, inst, sp.Kind})
					}
				}
			}
		}
	}
	return out
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
