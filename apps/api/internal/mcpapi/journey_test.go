package mcpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/guiofsaints/rdv2-lab/contracts"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	return res
}

// P04-A12: tools appear only for the pinned actions, never offer approval,
// and the trusted context comes from the token, not from arguments.
func TestJourneyToolsListingAndCalls(t *testing.T) {
	f := newFixture(t)
	names := func(token string) []string {
		lt, err := f.connect(t, token, "").ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, tl := range lt.Tools {
			out = append(out, tl.Name)
		}
		slices.Sort(out)
		return out
	}
	if got := names("tok-op-a+journey"); !slices.Equal(got, []string{"contacts_get", "executions_get", "followups_request"}) {
		t.Fatalf("journey scopes: %v", got)
	}
	if got := names("tok-op-a"); !slices.Equal(got, []string{"contacts_get"}) {
		t.Fatalf("without journey scopes: %v", got)
	}
	if got := names("tok-reader-a+journey"); !slices.Equal(got, []string{"executions_get"}) {
		t.Fatalf("read-only member: %v", got)
	}
	lt, _ := f.connect(t, "tok-op-a+journey", "").ListTools(context.Background(), nil)
	for _, tl := range lt.Tools {
		if strings.Contains(tl.Name, "decision") || strings.Contains(tl.Name, "approve") {
			t.Fatalf("approval tool exposed: %s", tl.Name)
		}
		if tl.Name == contracts.ToolFollowupsRequest && (tl.Annotations.ReadOnlyHint || !tl.Annotations.IdempotentHint || *tl.Annotations.DestructiveHint) {
			t.Fatalf("followups_request annotations: %+v", tl.Annotations)
		}
	}

	cs := f.connect(t, "tok-op-a+journey", "")
	args := map[string]any{"contactId": contactAOther, "instruction": "Olá ✓", "dueAt": "2026-12-06T12:00:00Z", "requestId": "0f000000-0000-4000-8000-000000000001"}
	res := callTool(t, cs, contracts.ToolFollowupsRequest, args)
	if res.IsError {
		t.Fatalf("request: %+v", res)
	}
	b, _ := json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"statusUrl":"/api/v1/executions/`+executionID+`"`) {
		t.Fatalf("accepted: %s", b)
	}
	ac := f.service.lastAC.Load()
	if ac.Subject() != "op-a" || ac.ClientID() != mcpClient || slices.Contains(ac.UpperBound(), authz.ActionFollowupsApprove) {
		t.Fatalf("trusted context: %s %s %v", ac.Subject(), ac.ClientID(), ac.UpperBound())
	}
	args["requestId"] = conflictKey
	if code := toolErrCode(t, callTool(t, cs, contracts.ToolFollowupsRequest, args)); code != "idempotency_conflict" {
		t.Fatalf("conflict: %s", code)
	}
	args["requestId"] = storeFailKey
	res = callTool(t, cs, contracts.ToolFollowupsRequest, args)
	if code := toolErrCode(t, res); code != "service_unavailable" || strings.Contains(res.Content[0].(*mcp.TextContent).Text, "sql") {
		t.Fatalf("store failure: %+v", res)
	}

	res = callTool(t, cs, contracts.ToolExecutionsGet, map[string]any{"executionId": executionID})
	if res.IsError {
		t.Fatalf("get: %+v", res)
	}
	b, _ = json.Marshal(res.StructuredContent)
	if !strings.Contains(string(b), `"allowedActions":[]`) || strings.Contains(string(b), "instruction") {
		t.Fatalf("view must never offer a decision over MCP: %s", b)
	}
	if code := toolErrCode(t, callTool(t, cs, contracts.ToolExecutionsGet, map[string]any{"executionId": "e0000000-0000-4000-8000-000000000009"})); code != "execution_not_found" {
		t.Fatalf("not found: %s", code)
	}
}

// Shared fixtures: invalid arguments never reach the capability and errors
// never echo input.
func TestJourneyArgumentFixtures(t *testing.T) {
	f := newFixture(t)
	cs := f.connect(t, "tok-op-a+journey", "")
	for _, tool := range []string{contracts.ToolFollowupsRequest, contracts.ToolExecutionsGet} {
		var fx struct {
			Inputs []struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
				Valid     bool           `json:"valid"`
			} `json:"inputs"`
		}
		b, _ := contracts.Schema(contracts.MCP(), tool+".fixtures.json")
		_ = json.Unmarshal(b, &fx)
		for _, c := range fx.Inputs {
			before := f.service.calls.Load()
			res := callTool(t, cs, tool, c.Arguments)
			reached := f.service.calls.Load() != before
			if c.Valid != reached {
				t.Errorf("%s %q: capability reached=%v, want %v", tool, c.Name, reached, c.Valid)
			}
			if !c.Valid {
				if code := toolErrCode(t, res); code != "invalid_request" {
					t.Errorf("%s %q: %s", tool, c.Name, code)
				}
				if txt := res.Content[0].(*mcp.TextContent).Text; strings.Contains(txt, "tenantId") || strings.Contains(txt, "1234567") {
					t.Errorf("%s %q: error echoes input: %q", tool, c.Name, txt)
				}
			}
		}
	}
}

// Invalid UTF-8 is rejected at the boundary instead of being replaced.
func TestInvalidUTF8IsRejected(t *testing.T) {
	f := newFixture(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"followups_request","arguments":{"contactId":"` + contactAOther +
		`","instruction":"bad ` + "\xff" + `","dueAt":"2026-12-06T12:00:00Z","requestId":"0f000000-0000-4000-8000-000000000001"}}}`
	rec, _ := raw(t, f.handler, http.MethodPost, body, map[string]string{"Authorization": "Bearer tok-op-a+journey",
		"Mcp-Protocol-Version": contracts.ProtocolVersion})
	if rec.Code != http.StatusBadRequest || f.service.calls.Load() != 0 {
		t.Fatalf("invalid UTF-8: %d, calls %d", rec.Code, f.service.calls.Load())
	}
}
