//go:build mcp

package mcplive

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// WSLAB-P04-CORRECTIONS F03: a request created by the real MCP client is
// opened by its ID in the real browser interface (tests/e2e/
// open-execution.spec.ts), reopened after reload and logout/relogin with the
// same proposal and deadline, and approved there by the human; another
// tenant's operator sees nothing. The MCP client never decides.
func TestMCPRequestApprovedInBrowser(t *testing.T) {
	s := load(t)
	sess := s.connect(t, "tenant-a-operator", "", []string{scopeRead, scopeFollowups, scopeExecutions})
	acc := structured(t, sess, "followups_request", map[string]any{"contactId": contactAOther,
		"instruction": "Synthetic follow-up opened in the browser.", "dueAt": dueIn(5 * time.Second), "requestId": newUUID()})
	id, _ := acc["executionId"].(string)
	if id == "" {
		t.Fatalf("accepted: %v", acc)
	}
	api := s.token(t, s.webGrant("tenant-a-operator"), false).Access
	view := s.awaitState(t, api, id, 60*time.Second, "awaiting_approval")
	prop, _ := view["proposal"].(map[string]any)
	expires, _ := prop["approvalExpiresAt"].(string)
	if expires == "" {
		t.Fatalf("proposal: %v", prop)
	}
	milestone(t, "F03 MCP followups_request accepted %s; awaiting_approval, approval closes %s", id, expires)

	cmd := exec.Command("pnpm", "exec", "playwright", "test", "open-execution.spec.ts")
	cmd.Dir = filepath.Join("..", "e2e")
	cmd.Env = append(os.Environ(), "WSLAB_OPEN_EXECUTION_ID="+id, "WSLAB_OPEN_EXPECT_EXPIRES="+expires,
		"WSLAB_FIXTURE_PASSWORD_DIR="+s.pwDir, "WSLAB_ENV_ID="+s.envID, "WSLAB_ENTRY_URL="+s.entry)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	t.Logf("browser:\n%s", strings.TrimSpace(out.String()))
	if err != nil || !strings.Contains(out.String(), "2 passed") {
		t.Fatalf("browser journey: %v", err)
	}

	done := s.awaitState(t, api, id, 60*time.Second, "succeeded")
	if fid, _ := done["followupId"].(string); fid == "" {
		t.Fatal("succeeded without a follow-up id")
	}
	if n := sql(t, "SELECT count(*) FROM wslab_customer_service.followups WHERE execution_id = '"+id+"'"); n != "1" {
		t.Fatalf("effects for the execution: %s", n)
	}
	clients := sql(t, "SELECT e.client_id || ' ' || d.client_id || ' ' || d.outcome FROM wslab_customer_service.executions e "+
		"JOIN wslab_customer_service.decisions d USING (execution_id) WHERE e.execution_id = '"+id+"'")
	if clients != "wslab-mcp-cli-"+s.envID+" wslab-web-"+s.envID+" approve" {
		t.Fatalf("request/decision clients: %s", clients)
	}
	milestone(t, "F03 MCP-created %s opened, reloaded, relogged and approved in the browser -> succeeded with one follow-up; requested by the MCP client, decided by the web client; foreign tenant saw 404", id)
}
