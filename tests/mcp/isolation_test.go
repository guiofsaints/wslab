//go:build mcp && isolation

package mcplive

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Cross-environment isolation of two real local runtimes (WSLAB-P06 §6).
// Both are served at the same canonical entry, one at a time, so the test
// runs in two phases driven by ops/evidence/p06/isolation.sh:
//
//  1. WSLAB_ISOLATION_MODE=export in environment X: obtain X's own web and
//     MCP tokens (real Code+PKCE), prove them valid in X, and write them with
//     X's identity and a sentinel execution ID to WSLAB_PEER_TOKEN_FILE
//     (0600, private directory; deleted by the caller).
//  2. WSLAB_ISOLATION_MODE=verify in environment Y after the access switch:
//     X's tokens are refused by Y over HTTP and MCP, Y's own fresh tokens
//     work (positive control), and X's execution ID reveals nothing in Y.
//
// No token is logged or written to evidence.
type peerTokens struct {
	Env       string `json:"env"`
	HTTP      string `json:"http"`
	MCP       string `json:"mcp"`
	Execution string `json:"execution"`
}

func TestIsolationPeerTokens(t *testing.T) {
	s := load(t)
	file := os.Getenv("WSLAB_PEER_TOKEN_FILE")
	mode := os.Getenv("WSLAB_ISOLATION_MODE")
	if file == "" || (mode != "export" && mode != "verify") {
		t.Fatal("WSLAB_PEER_TOKEN_FILE and WSLAB_ISOLATION_MODE=export|verify are required (run through ops/evidence/p06/isolation.sh)")
	}
	own := peerTokens{Env: s.envID,
		HTTP: s.token(t, s.webGrant("tenant-a-operator"), false).Access,
		MCP:  s.token(t, s.mcpGrant("tenant-a-operator", scopeRead), true).Access}
	// Positive controls in this environment.
	if r := s.api(t, http.MethodGet, "/api/v1/me", own.HTTP, "", nil); r.status != http.StatusOK {
		t.Fatalf("own HTTP token in %s: %d", s.envID, r.status)
	}
	if names, r := s.listTools(t, own.MCP, tenantA); len(names) == 0 || r.status != http.StatusOK {
		t.Fatalf("own MCP token in %s: status %d tools %v", s.envID, r.status, names)
	}
	milestone(t, "%s: own web and MCP tokens accepted (GET /api/v1/me 200, tools/list non-empty)", s.envID)

	if mode == "export" {
		own.Execution = sql(t, "select execution_id from wslab_customer_service.executions order by created_at desc limit 1")
		if own.Execution == "" {
			t.Fatalf("%s has no execution to serve as a sentinel", s.envID)
		}
		b, _ := json.Marshal(own)
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		milestone(t, "%s: exported its tokens privately with sentinel execution %s", s.envID, own.Execution)
		return
	}

	data, err := os.ReadFile(file) //nolint:gosec // caller-provided private file
	if err != nil {
		t.Fatal(err)
	}
	var peer peerTokens
	if err := json.Unmarshal(data, &peer); err != nil || peer.Env == "" || peer.Env == s.envID || peer.HTTP == "" || peer.MCP == "" {
		t.Fatalf("peer token file must hold another environment's tokens (peer %q, this %q)", peer.Env, s.envID)
	}
	if iss, _ := claims(t, peer.HTTP)["iss"].(string); !strings.HasSuffix(iss, "/wslab-"+peer.Env) {
		t.Fatalf("peer HTTP token issuer %q is not the peer realm", iss)
	}
	for _, c := range []struct{ name, path string }{{"me", "/api/v1/me"}, {"contact", "/api/v1/contacts/" + contactAViewer}} {
		if r := s.api(t, http.MethodGet, c.path, peer.HTTP, tenantA, nil); r.status != http.StatusUnauthorized {
			t.Fatalf("peer %s HTTP token on %s %s: %d, want 401", peer.Env, s.envID, c.path, r.status)
		}
	}
	if r := s.raw(t, http.MethodPost, peer.MCP, rpc("tools/list", map[string]any{"_meta": meta()}), map[string]string{"X-Wslab-Tenant": tenantA}); r.status != http.StatusUnauthorized {
		t.Fatalf("peer %s MCP token on %s: %d, want 401", peer.Env, s.envID, r.status)
	}
	milestone(t, "%s: tokens of %s refused over HTTP (me, contact) and MCP (tools/list) with 401", s.envID, peer.Env)
	// Optional A->B->A control: the tokens this environment exported before
	// the access switched away and back are still accepted (trusted keys and
	// issuer survive the round trip).
	if f := os.Getenv("WSLAB_OWN_TOKEN_FILE"); f != "" {
		b, err := os.ReadFile(f) //nolint:gosec // caller-provided private file
		if err != nil {
			t.Fatal(err)
		}
		var earlier peerTokens
		if err := json.Unmarshal(b, &earlier); err != nil || earlier.Env != s.envID {
			t.Fatalf("own token file must hold this environment's earlier tokens (got %q)", earlier.Env)
		}
		if r := s.api(t, http.MethodGet, "/api/v1/me", earlier.HTTP, "", nil); r.status != http.StatusOK {
			t.Fatalf("earlier own HTTP token after the access round trip: %d", r.status)
		}
		if names, r := s.listTools(t, earlier.MCP, tenantA); len(names) == 0 || r.status != http.StatusOK {
			t.Fatalf("earlier own MCP token after the access round trip: status %d", r.status)
		}
		milestone(t, "%s: its tokens issued before the access round trip are still accepted (HTTP 200, MCP tools/list)", s.envID)
	}
	if r := s.api(t, http.MethodGet, "/api/v1/executions/"+peer.Execution, own.HTTP, tenantA, nil); r.status != http.StatusNotFound {
		t.Fatalf("peer execution %s visible in %s: %d", peer.Execution, s.envID, r.status)
	}
	if n := sql(t, "select count(*) from wslab_customer_service.executions where execution_id = '"+peer.Execution+"'"); n != "0" {
		t.Fatalf("peer execution %s stored in %s", peer.Execution, s.envID)
	}
	milestone(t, "%s: the peer's execution %s is absent (API 404, no row)", s.envID, peer.Execution)
}
