//go:build entry

// Package entry checks the real entry configuration (platform/entry/nginx.conf
// in the built image) against a test-only echo upstream: client-supplied
// trust headers must be overwritten or removed on every upstream location,
// while W3C trace context still passes through. Run with `make test-entry`.
package entry

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type echo struct {
	Upstream string              `json:"upstream"`
	Path     string              `json:"path"`
	Host     string              `json:"host"`
	Headers  map[string][]string `json:"headers"`
}

func client(t *testing.T) *http.Client {
	t.Helper()
	pem, err := os.ReadFile(os.Getenv("WSLAB_CA_FILE"))
	if err != nil {
		t.Skip("WSLAB_CA_FILE not readable: run through `make test-entry ENV=<id>`")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("no CA certificate")
	}
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12},
		Proxy:           nil,
	}}
}

// ownIP is the address the entry sees for this test container.
func ownIP(t *testing.T, entry string) string {
	t.Helper()
	c, err := net.Dial("udp", entry+":8443")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }() // UDP "dial" sends nothing; only the local address is used
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func TestTrustHeadersAreEdgeDerivedOnEveryLocation(t *testing.T) {
	c := client(t)
	entry := os.Getenv("WSLAB_ENTRY_HOST")
	if entry == "" {
		entry = "entry"
	}
	me := ownIP(t, entry)
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	cases := []struct{ path, upstream string }{
		{"/", "web"},
		{"/_next/static/chunks/app.js", "web"},
		{"/robots.txt", "web"},
		{"/mcpx", "web"},
		{"/version", "api"},
		{"/health/ready", "api"},
		{"/api/contacts", "api"},
		{"/mcp", "api"},
		{"/mcp/", "api"},
		{"/.well-known/oauth-protected-resource/mcp", "api"},
		{"/.well-known/oauth-authorization-server/auth/realms/wslab-local-dev", "api"},
		{"/.well-known/openid-configuration/auth/realms/wslab-local-dev", "api"},
		{"/auth/callback", "api"},
		{"/auth/realms/wslab-local-dev/protocol/openid-connect/certs", "keycloak"},
		{"/auth/resources/abc/login/keycloak.v2/css/login.css", "keycloak"},
		{"/auth/realms/master/protocol/openid-connect/token", "api"},
		{"/auth/admin/master/console/", "api"},
		{"/login/callback", "web"},
		{"/.well-known/oauth-protected-resource", "api"},
	}
	for _, tc := range cases {
		req, _ := http.NewRequest(http.MethodGet, "https://"+entry+":8443"+tc.path, nil)
		req.Host = "localhost"
		req.Header.Set("Forwarded", "for=203.0.113.9;proto=http;host=evil.example")
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		req.Header.Set("X-Forwarded-Proto", "http")
		req.Header.Set("X-Forwarded-Host", "evil.example")
		req.Header.Set("X-Real-IP", "203.0.113.9")
		req.Header.Set("Traceparent", traceparent)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", tc.path, err)
		}
		body, err := io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatalf("%s: reading the echo response: %v", tc.path, err)
		}
		var e echo
		if err := json.Unmarshal(body, &e); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %d %s", tc.path, resp.StatusCode, body)
		}
		h := http.Header(e.Headers)
		want := map[string]string{
			"X-Forwarded-For":   me,
			"X-Real-Ip":         me,
			"X-Forwarded-Proto": "https",
			"X-Forwarded-Host":  "localhost",
			"Traceparent":       traceparent,
		}
		for k, v := range want {
			if got := h.Values(k); len(got) != 1 || got[0] != v {
				t.Errorf("%s (%s): %s = %q, want %q", tc.path, e.Upstream, k, got, v)
			}
		}
		if f := h.Values("Forwarded"); len(f) != 0 {
			t.Errorf("%s (%s): untrusted Forwarded reached upstream: %q", tc.path, e.Upstream, f)
		}
		if e.Upstream != tc.upstream || e.Host != "localhost" || e.Path != tc.path {
			t.Errorf("%s: routed to %s host=%q path=%q", tc.path, e.Upstream, e.Host, e.Path)
		}
		if strings.Contains(string(body), "203.0.113.9") || strings.Contains(string(body), "evil.example") {
			t.Errorf("%s: forged value reached upstream: %s", tc.path, body)
		}
		t.Logf("%-40s -> %s  xff=%s proto=%s fhost=%s forwarded=%q traceparent=ok",
			tc.path, e.Upstream, h.Get("X-Forwarded-For"), h.Get("X-Forwarded-Proto"), h.Get("X-Forwarded-Host"), h.Values("Forwarded"))
	}
}

// TestMCPRequestHeadersReachAPIUnchanged checks that the entry forwards the
// MCP request as the API must see it: POST body, Authorization, the MCP
// protocol/method headers, the tenant selector and Origin pass through
// unchanged (the API, not the edge, decides on them), while edge-derived
// headers are still overwritten.
func TestMCPRequestHeadersReachAPIUnchanged(t *testing.T) {
	c := client(t)
	entry := os.Getenv("WSLAB_ENTRY_HOST")
	if entry == "" {
		entry = "entry"
	}
	req, _ := http.NewRequest(http.MethodPost, "https://"+entry+":8443/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"server/discover"}`))
	req.Host = "localhost"
	pass := map[string]string{
		"Authorization":        "Bearer synthetic-not-a-token",
		"Mcp-Protocol-Version": "2026-07-28",
		"Mcp-Method":           "server/discover",
		"X-Wslab-Tenant":       "0a000000-0000-4000-8000-00000000000a",
		"Origin":               "https://localhost:8443",
		"Content-Type":         "application/json",
		"Accept":               "application/json, text/event-stream",
	}
	for k, v := range pass {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Forwarded-Host", "evil.example")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close() // fully read above
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		echo
		Method string `json:"method"`
	}
	if err := json.Unmarshal(body, &e); err != nil || resp.StatusCode != 200 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	h := http.Header(e.Headers)
	if e.Upstream != "api" || e.Method != http.MethodPost || e.Path != "/mcp" {
		t.Fatalf("routed to %s %s %s", e.Upstream, e.Method, e.Path)
	}
	for k, v := range pass {
		if got := h.Values(k); len(got) != 1 || got[0] != v {
			t.Errorf("%s changed or duplicated (%d values)", k, len(got))
		}
	}
	if got := h.Get("X-Forwarded-Host"); got != "localhost" {
		t.Errorf("X-Forwarded-Host = %q", got)
	}
	t.Logf("POST /mcp -> api: Authorization, Mcp-Protocol-Version, Mcp-Method, X-Wslab-Tenant, Origin forwarded unchanged; X-Forwarded-Host edge-derived")
}
