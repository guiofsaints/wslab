package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

type fakeReadiness struct{ res readiness.Result }

func (f fakeReadiness) Check(context.Context) readiness.Result { return f.res }

func newTestRouter(t *testing.T, res readiness.Result) http.Handler {
	t.Helper()
	srv := &Server{
		Version:   httpgen.VersionInfo{Component: "api", EnvironmentId: "local-test"},
		Readiness: fakeReadiness{res},
		Verifier:  fakeVerifier{},
		Identity:  testIdentity(),
	}
	h, err := NewRouter(srv, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func call(h http.Handler, method, path string) (*httptest.ResponseRecorder, map[string]any) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func TestReadyAndNotReady(t *testing.T) {
	ready := newTestRouter(t, readiness.Result{Ready: true, ObservedVersion: 1, ExpectedVersion: 1})
	rec, body := call(ready, http.MethodGet, "/health/ready")
	if rec.Code != 200 || body["status"] != "ready" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("ready: %d %v", rec.Code, body)
	}

	secret := errors.New("dial tcp 10.0.0.5:5432: password authentication failed for user rdv2_app_runtime")
	for _, reason := range []readiness.Reason{
		readiness.ReasonDatabaseUnavailable, readiness.ReasonSchemaAbsent, readiness.ReasonSchemaIncompatible,
		readiness.ReasonOwnershipMissing, readiness.ReasonOwnershipMismatch,
	} {
		h := newTestRouter(t, readiness.Result{Reason: reason, Err: secret})
		rec, body := call(h, http.MethodGet, "/health/ready")
		if rec.Code != 503 || body["reason"] != string(reason) || body["code"] != "not_ready" {
			t.Fatalf("%s: %d %v", reason, rec.Code, body)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Fatalf("%s: content type %q", reason, ct)
		}
		if strings.Contains(rec.Body.String(), "10.0.0.5") || strings.Contains(rec.Body.String(), "password") {
			t.Fatalf("internal diagnostics leaked: %s", rec.Body.String())
		}
		// Liveness does not depend on readiness.
		if live, _ := call(h, http.MethodGet, "/health/live"); live.Code != 200 {
			t.Fatalf("liveness coupled to readiness: %d", live.Code)
		}
	}
}

func TestRoutingProblems(t *testing.T) {
	h := newTestRouter(t, readiness.Result{Ready: true})
	cases := []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodPost, "/version", 405, "method_not_allowed"},
		{http.MethodGet, "/api/contacts", 404, "not_found"},
		{http.MethodGet, "/mcp", 404, "reserved_route_not_implemented"},
		{http.MethodGet, "/mcp/tools/list", 404, "reserved_route_not_implemented"},
		{http.MethodGet, "/auth/login", 404, "reserved_route_not_implemented"},
		{http.MethodGet, "/.well-known/oauth-protected-resource", 404, "reserved_route_not_implemented"},
		{http.MethodGet, "/mcpx", 404, "not_found"},
	}
	for _, c := range cases {
		rec, body := call(h, c.method, c.path)
		if rec.Code != c.status || body["code"] != c.code || body["status"] != float64(c.status) {
			t.Errorf("%s %s: %d %v", c.method, c.path, rec.Code, body)
		}
		if c.status == 405 && rec.Header().Get("Allow") != "GET" {
			t.Errorf("405 without Allow: GET")
		}
	}
}

func TestContainerProbeRequiresLoopback(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	r.Header.Set(ContainerProbeHeader, "1")
	r.RemoteAddr = "127.0.0.1:41000"
	if !IsContainerProbe(r) {
		t.Fatal("loopback probe not recognized")
	}
	r.RemoteAddr = "172.18.0.7:41000" // the entry container
	if IsContainerProbe(r) {
		t.Fatal("non-loopback caller could suppress tracing")
	}
}

// A query string (where a client may misplace a credential) never reaches
// span attributes, while the application still sees the original query.
func TestQueryStringsStayOutOfSpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	var seen string
	srv := &Server{
		Version: httpgen.VersionInfo{Component: "api", EnvironmentId: "local-test"}, Readiness: fakeReadiness{readiness.Result{}},
		Verifier: fakeVerifier{}, Identity: testIdentity(),
		Mounts: map[string]http.Handler{"/mcp": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = r.URL.RawQuery + "|" + r.RequestURI
			w.WriteHeader(http.StatusNoContent)
		})},
	}
	h, err := NewRouter(srv, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/mcp?access_token=SECRET-IN-QUERY&x=1", nil))
	if seen != "access_token=SECRET-IN-QUERY&x=1|/mcp?access_token=SECRET-IN-QUERY&x=1" {
		t.Fatalf("application saw %q", seen)
	}
	spans := rec.Ended()
	if len(spans) == 0 {
		t.Fatal("no span recorded")
	}
	for _, s := range spans {
		for _, a := range s.Attributes() {
			if strings.Contains(a.Value.String(), "SECRET-IN-QUERY") {
				t.Fatalf("query reached span attribute %s", a.Key)
			}
		}
	}
}
