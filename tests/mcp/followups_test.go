//go:build mcp

package mcplive

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guiofsaints/rdv2-lab/contracts"
)

// RDV2-WS-P04: the durable reference journey through the real MCP client
// (P03 profile) and the HTTP API, against the real workflow engine, worker
// and dispatcher of the selected environment. The model provider is the
// deterministic `mock`; nothing here is live inference.

const (
	scopeFollowups  = "followups:request"
	scopeExecutions = "executions:read"
)

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// apiResp is one sanitized HTTP API exchange.
type apiResp struct {
	status   int
	location string
	body     map[string]any
}

// api calls the HTTP API with a real API token through the trusted entry.
func (s stack) api(t *testing.T, method, path, token, tenant string, body any) apiResp {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.entry+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tenant != "" {
		req.Header.Set("X-Rdv2-Tenant", tenant)
	}
	resp, err := s.client(nil).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }() // fully read below
	r := apiResp{status: resp.StatusCode, location: resp.Header.Get("Location")}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r.body)
	return r
}

// awaitState polls GET /api/v1/executions/{id} until one of states (or the
// timeout); it fails on any other terminal state.
func (s stack) awaitState(t *testing.T, token, id string, timeout time.Duration, states ...string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last map[string]any
	for time.Now().Before(deadline) {
		r := s.api(t, http.MethodGet, "/api/v1/executions/"+id, token, "", nil)
		if r.status != http.StatusOK {
			t.Fatalf("GET execution: %d", r.status)
		}
		last = r.body
		st, _ := last["state"].(string)
		if slices.Contains(states, st) {
			return last
		}
		if slices.Contains([]string{"succeeded", "rejected", "expired", "failed"}, st) {
			t.Fatalf("execution reached %s (error %v), want %v", st, last["errorCode"], states)
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("execution did not reach %v within %s (last state %v)", states, timeout, last["state"])
	return nil
}

func (s stack) decide(t *testing.T, token, id string, revision float64, decision string) apiResp {
	t.Helper()
	return s.api(t, http.MethodPost, "/api/v1/executions/"+id+"/decision", token, "",
		map[string]any{"proposalRevision": revision, "decision": decision, "requestId": newUUID()})
}

func dueIn(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

// structured calls a tool through the real client session and decodes its
// successful structured result.
func structured(t *testing.T, sess session, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := sess.cs.CallTool(ctx(t), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || res == nil || res.IsError {
		t.Fatalf("tools/call failed: err=%v isError=%v", err, res != nil && res.IsError)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func TestRealClientFollowupJourney(t *testing.T) {
	s := load(t)
	sess := s.connect(t, "tenant-a-operator", "", []string{scopeRead, scopeFollowups, scopeExecutions})
	c := claims(t, sess.token(t))
	if sc := strings.Fields(c["scope"].(string)); !slices.Contains(sc, scopeFollowups) || !slices.Contains(sc, scopeExecutions) || slices.Contains(sc, "followups:approve") {
		t.Fatalf("token scopes %v", sc)
	}

	// All three tools listed with the canonical schemas; no approval tool.
	lt, err := sess.cs.ListTools(ctx(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range lt.Tools {
		names = append(names, tl.Name)
		for kind, published := range map[string]any{"input": tl.InputSchema, "output": tl.OutputSchema} {
			want, err := contracts.Schema(contracts.MCP(), tl.Name+"."+kind+".schema.json")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(normalize(t, published), normalize(t, want)) {
				t.Fatalf("published %s %s schema differs from the canonical file", tl.Name, kind)
			}
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"contacts_get", "executions_get", "followups_request"}) {
		t.Fatalf("tools/list: %v", names)
	}
	milestone(t, "P04 tools/list with followups scopes: %v; published schemas equal contracts/mcp; no approval tool", names)

	// Request through MCP; an exact replay (same requestId) returns the same execution.
	args := map[string]any{"contactId": contactAViewer, "instruction": "Synthetic follow-up: confirm the demo meeting.", "dueAt": dueIn(4 * time.Second), "requestId": newUUID()}
	acc := structured(t, sess, "followups_request", args)
	id, _ := acc["executionId"].(string)
	if id == "" || acc["statusUrl"] != "/api/v1/executions/"+id {
		t.Fatalf("accepted: %v", acc)
	}
	again := structured(t, sess, "followups_request", args)
	if again["executionId"] != id {
		t.Fatal("exact MCP replay returned another execution")
	}
	if n := sql(t, "SELECT count(*) FROM integration.outbox WHERE execution_id = '"+id+"' AND kind = 'workflow.start'"); n != "1" {
		t.Fatalf("start commands for the execution: %s", n)
	}
	milestone(t, "P04 MCP followups_request accepted (state=%v) and exact replay returned the same execution; one start command", acc["state"])

	// Durable orchestration reaches the immutable proposal; MCP polls it.
	api := s.token(t, s.webGrant("tenant-a-operator"), false).Access
	view := s.awaitState(t, api, id, 60*time.Second, "awaiting_approval")
	prop, _ := view["proposal"].(map[string]any)
	if prop == nil || prop["revision"] != float64(1) {
		t.Fatalf("proposal: %v", prop)
	}
	mv := structured(t, sess, "executions_get", map[string]any{"executionId": id})
	if mv["state"] != "awaiting_approval" || len(mv["allowedActions"].([]any)) != 0 {
		t.Fatalf("executions_get: state=%v allowedActions=%v", mv["state"], mv["allowedActions"])
	}
	mp, _ := mv["proposal"].(map[string]any)
	if mp["contentHash"] != prop["contentHash"] || mp["approvalExpiresAt"] != prop["approvalExpiresAt"] {
		t.Fatal("MCP and HTTP views of the proposal differ")
	}
	milestone(t, "P04 awaiting_approval with proposal revision 1 (hash and expiry identical over HTTP and MCP); MCP allowedActions=[]")

	// MCP tokens cannot decide: wrong audience for the API.
	if r := s.decide(t, sess.token(t), id, 1, "approve"); r.status != http.StatusUnauthorized {
		t.Fatalf("decision with an MCP token: %d", r.status)
	}
	// The registered human decides through the API (web audience).
	r := s.decide(t, api, id, 1, "approve")
	if r.status != http.StatusOK && r.status != http.StatusAccepted {
		t.Fatalf("decision: %d %v", r.status, r.body)
	}
	done := s.awaitState(t, api, id, 60*time.Second, "succeeded")
	fid, _ := done["followupId"].(string)
	if fid == "" {
		t.Fatal("succeeded without a follow-up id")
	}
	if n := sql(t, "SELECT count(*) FROM rdv2_customer_service.followups WHERE execution_id = '"+id+"'"); n != "1" {
		t.Fatalf("effects for the execution: %s", n)
	}
	milestone(t, "P04 MCP request + human API decision -> succeeded with exactly one follow-up bound to revision 1; MCP token decision -> 401")
}
