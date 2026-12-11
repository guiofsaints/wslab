//go:build mcp

package mcplive

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/guiofsaints/wslab/internal/platform/identity"
)

// fixtures caches the real tokens of the matrix (one browser login each).
type fixtures struct {
	once                                     sync.Once
	opFull, opRead, opNoScope, viewer, multi string // MCP access tokens
	opRefresh                                string // MCP refresh token (wrong token type)
	apiOp, apiViewer, apiMulti               string // web/API access tokens
	foreign                                  string // foreign realm MCP token
	viewerSub                                string
}

var fx fixtures

func (s stack) fixtures(t *testing.T) *fixtures {
	t.Helper()
	fx.once.Do(func() {
		full := s.token(t, s.mcpGrant("tenant-a-operator", scopeRead, scopeSensitive), true)
		fx.opFull, fx.opRefresh = full.Access, full.Refresh
		fx.opRead = s.token(t, s.mcpGrant("tenant-a-operator", scopeRead), true).Access
		fx.opNoScope = s.token(t, s.mcpGrant("tenant-a-operator"), true).Access
		fx.viewer = s.token(t, s.mcpGrant("tenant-a-viewer", scopeRead, scopeSensitive), true).Access
		fx.multi = s.token(t, s.mcpGrant("multi-tenant-operator", scopeRead, scopeSensitive), true).Access
		fx.apiOp = s.token(t, s.webGrant("tenant-a-operator"), false).Access
		fx.apiViewer = s.token(t, s.webGrant("tenant-a-viewer"), false).Access
		fx.apiMulti = s.token(t, s.webGrant("multi-tenant-operator"), false).Access
		fx.foreign = s.token(t, grant{env: foreignEnv, clientID: "wslab-mcp-cli-" + foreignEnv, redirect: s.id.MCPRedirectURI,
			persona: s.foreignPersona, scopes: []string{scopeRead, scopeSensitive}}, true).Access
		fx.viewerSub, _ = claims(t, fx.viewer)["sub"].(string)
	})
	if fx.opFull == "" || fx.foreign == "" {
		t.Fatal("token fixtures unavailable (an earlier fixture step failed)")
	}
	return &fx
}

func challengeOf(r rawResp) string { return r.header.Get("WWW-Authenticate") }

func problemCode(r rawResp) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.body, &p)
	return p.Code
}

// TestTokenBoundaries: real Keycloak tokens on both sides of the API/MCP
// boundary, the foreign environment's realm, scope and token-type checks.
func TestTokenBoundaries(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	prm := `resource_metadata="` + s.entry + `/.well-known/oauth-protected-resource/mcp"`

	mc, ac := claims(t, f.opRead), claims(t, f.apiOp)
	if !slices.Equal(audiences(mc), []string{s.id.MCPResource}) || mc["azp"] != s.id.MCPClientID {
		t.Fatalf("MCP token aud=%v azp=%v", audiences(mc), mc["azp"])
	}
	if slices.Contains(audiences(ac), s.id.MCPResource) || !slices.Contains(audiences(ac), s.id.APIAudience) || ac["azp"] != s.id.BrowserClientID {
		t.Fatalf("API token aud=%v azp=%v", audiences(ac), ac["azp"])
	}
	milestone(t, "real tokens: MCP aud=%v azp=%v | API aud=%v azp=%v (no cross audience)", audiences(mc), mc["azp"], audiences(ac), ac["azp"])

	discover := rpc("server/discover", nil)
	dh := map[string]string{"Mcp-Method": "server/discover"}
	if r := s.raw(t, http.MethodPost, f.opRead, discover, dh); r.status != http.StatusOK {
		t.Fatalf("valid MCP token: %d", r.status)
	}

	// The foreign realm's token is genuine: it verifies under that realm's
	// explicit issuer/JWKS/client policy before the selected env refuses it.
	fv, err := identity.NewVerifier(identity.VerifierConfig{
		Issuer: s.issuer(foreignEnv), Audience: s.resource(foreignEnv), ClientIDs: []string{"wslab-mcp-cli-" + foreignEnv},
		JWKSURL: s.issuer(foreignEnv) + "/protocol/openid-connect/certs", CAFile: s.caFile,
		Leeway: identity.DefaultLeeway, HTTPTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fv.Verify(context.Background(), f.foreign); err != nil {
		t.Fatalf("foreign token does not verify under its own realm: %v", errors.Unwrap(err) != nil)
	}
	fc := claims(t, f.foreign)
	milestone(t, "foreign realm MCP token verified under its own issuer=%v azp=%v aud=%v", fc["iss"], fc["azp"], audiences(fc))

	tampered := f.opRead[:len(f.opRead)-6] + flip(f.opRead[len(f.opRead)-6:])
	invalid := map[string]string{
		"API-audience token (web client) at /mcp":  f.apiOp,
		"foreign-environment MCP token (same aud)": f.foreign,
		"MCP refresh token used as bearer":         f.opRefresh,
		"tampered signature":                       tampered,
		"not a JWT":                                "wslab-not-a-token-0123456789",
	}
	for name, tok := range invalid {
		r := s.raw(t, http.MethodPost, tok, discover, dh)
		c := challengeOf(r)
		if r.status != http.StatusUnauthorized || problemCode(r) != "invalid_token" || !strings.Contains(c, `error="invalid_token"`) || !strings.Contains(c, prm) {
			t.Fatalf("%s: %d %q", name, r.status, problemCode(r))
		}
		milestone(t, "%s -> 401 invalid_token, challenge carries resource_metadata", name)
	}

	// MCP token at the HTTP API: refused by the API's audience/client policy.
	if st, body := s.apiContact(t, f.opFull, "", contactAViewer); st != http.StatusUnauthorized || body["code"] != "invalid_token" {
		t.Fatalf("MCP token at API: %d %v", st, body["code"])
	}
	if st, _ := s.apiContact(t, f.apiOp, "", contactAViewer); st != http.StatusOK {
		t.Fatalf("API token at API: %d", st)
	}
	milestone(t, "MCP token at /api/v1/contacts -> 401 invalid_token; API token at API -> 200")

	// Valid audience but no business scope: 403 insufficient_scope.
	nc := claims(t, f.opNoScope)
	if strings.Contains(fmt.Sprint(nc["scope"]), "contacts:") || !slices.Contains(audiences(nc), s.id.MCPResource) {
		t.Fatalf("no-scope token scope=%v aud=%v", nc["scope"], audiences(nc))
	}
	r := s.raw(t, http.MethodPost, f.opNoScope, discover, dh)
	if c := challengeOf(r); r.status != http.StatusForbidden || problemCode(r) != "insufficient_scope" ||
		!strings.Contains(c, `error="insufficient_scope"`) || !strings.Contains(c, `scope="contacts:read"`) || !strings.Contains(c, prm) {
		t.Fatalf("no-scope token: %d %q %q", r.status, problemCode(r), c)
	}
	milestone(t, "MCP token without business scopes (aud ok) -> 403 insufficient_scope scope=contacts:read")

	// Credentials only from the Authorization header.
	r = s.raw(t, http.MethodPost, "", discover, dh)
	if r.status != http.StatusUnauthorized || problemCode(r) != "unauthenticated" || strings.Contains(challengeOf(r), "error=") {
		t.Fatalf("no credentials: %d", r.status)
	}
	req, _ := http.NewRequest(http.MethodPost, s.entry+"/mcp?access_token="+url.QueryEscape(f.opRead), strings.NewReader("{}"))
	req.AddCookie(&http.Cookie{Name: "access_token", Value: f.opRead})
	resp, err := s.client(nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close() // status only
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("query/cookie credential: %d", resp.StatusCode)
	}
	milestone(t, "no credentials -> 401 unauthenticated (no error param); query/cookie token -> 401")
}

func flip(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] == 'A' {
			b[i] = 'B'
		} else {
			b[i] = 'A'
		}
	}
	return string(b)
}

// TestPolicyParityAndConcealment compares MCP results with the HTTP API for
// the same principal/effective authority and checks concealment equality.
func TestPolicyParityAndConcealment(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)

	// Operator with read+sensitive: identical projection to HTTP.
	for _, id := range []string{contactAViewer, contactAOther} {
		_, code, mcpOut := s.call(t, f.opFull, "", id)
		st, apiOut := s.apiContact(t, f.apiOp, "", id)
		if code != "" || st != http.StatusOK || !reflect.DeepEqual(mcpOut, apiOut) || mcpOut["email"] == nil {
			t.Fatalf("operator parity %s: mcp=%q api=%d equal=%v", id, code, st, reflect.DeepEqual(mcpOut, apiOut))
		}
	}
	milestone(t, "operator read+sensitive: MCP structuredContent == HTTP ContactView for 2 contacts (email present in both)")

	// Same operator, token limited to read: database sensitive grant alone
	// cannot widen the MCP bound.
	_, code, out := s.call(t, f.opRead, "", contactAViewer)
	if code != "" || out["email"] != nil || out["contactId"] != contactAViewer {
		t.Fatalf("read-only token: %q keys=%v", code, keys(out))
	}
	milestone(t, "operator token limited to contacts:read -> keys=%v (email absent)", keys(out))

	// Viewer requested the sensitive scope: still only assigned, no email.
	_, code, out = s.call(t, f.viewer, "", contactAViewer)
	_, apiOut := s.apiContact(t, f.apiViewer, "", contactAViewer)
	if code != "" || out["email"] != nil || !reflect.DeepEqual(out, apiOut) {
		t.Fatalf("viewer assigned: %q keys=%v", code, keys(out))
	}
	if sc := claims(t, f.viewer)["scope"]; !strings.Contains(fmt.Sprint(sc), scopeSensitive) {
		t.Fatal("viewer token was expected to carry the sensitive scope (client bound), membership must deny it")
	}
	milestone(t, "viewer with sensitive scope in token: assigned contact keys=%v == HTTP; email absent (membership)", keys(out))

	// Concealment: absent, foreign-tenant, unassigned, unauthorized selector.
	type probe struct {
		name, token, api, tenant, id string
	}
	cases := []probe{
		{"absent", f.opFull, f.apiOp, "", contactAbsent},
		{"foreign tenant", f.opFull, f.apiOp, "", contactB},
		{"unassigned (viewer)", f.viewer, f.apiViewer, "", contactAOther},
		{"unauthorized selector", f.opFull, f.apiOp, tenantB, contactB},
	}
	var texts []string
	for _, c := range cases {
		h := callHeaders("contacts_get", nil)
		if c.tenant != "" {
			h["X-Wslab-Tenant"] = c.tenant
		}
		r := s.raw(t, http.MethodPost, c.token, rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": c.id}}), h)
		_, mcode, _ := s.call(t, c.token, c.tenant, c.id)
		st, body := s.apiContact(t, c.api, c.tenant, c.id)
		if mcode != "contact_not_found" || body["code"] != mcode {
			t.Fatalf("%s: mcp=%q api=%d %v", c.name, mcode, st, body["code"])
		}
		var res map[string]any
		_ = json.Unmarshal(r.rpc.Result, &res)
		b, _ := json.Marshal(res)
		texts = append(texts, string(b))
		milestone(t, "concealment %-22s MCP isError contact_not_found | HTTP %d %v", c.name+":", st, body["code"])
	}
	for _, x := range texts[1:] {
		if x != texts[0] {
			t.Fatal("concealment results differ between cases")
		}
	}
	milestone(t, "concealment: the 4 MCP tool results are byte-identical")

	// Several memberships, no selector: empty list, explicit selection needed.
	names, _ := s.listTools(t, f.multi, "")
	_, code, _ = s.call(t, f.multi, "", contactAViewer)
	_, apiBody := s.apiContact(t, f.apiMulti, "", contactAViewer)
	if len(names) != 0 || code != "tenant_selection_required" || apiBody["code"] != code {
		t.Fatalf("multi without selector: list=%v call=%q api=%v", names, code, apiBody["code"])
	}
	namesA, _ := s.listTools(t, f.multi, tenantA)
	_, codeA, outA := s.call(t, f.multi, tenantA, contactAViewer)
	_, codeB, outB := s.call(t, f.multi, tenantB, contactB)
	_, apiB := s.apiContact(t, f.apiMulti, tenantB, contactB)
	if !slices.Equal(namesA, []string{"contacts_get"}) || codeA != "" || outA["email"] != nil || codeB != "" || outB["email"] == nil || !reflect.DeepEqual(outB, apiB) {
		t.Fatalf("multi with selector: list=%v a=%q/%v b=%q/%v", namesA, codeA, keys(outA), codeB, keys(outB))
	}
	milestone(t, "multi-tenant: no selector -> tools [] + tenant_selection_required (== HTTP); selector A -> keys=%v; selector B -> keys=%v (== HTTP)", keys(outA), keys(outB))

	// Unauthorized selector also hides the tool.
	if names, _ := s.listTools(t, f.opFull, tenantB); len(names) != 0 {
		t.Fatalf("unauthorized selector listed %v", names)
	}
	milestone(t, "unauthorized selector -> tools []")
}

// TestRevocationAndMissingAction mutates fixture authority between calls
// with the same still-valid token and restores it (a failed restoration
// fails the test).
func TestRevocationAndMissingAction(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	sub := f.viewerSub
	if len(sub) != 36 {
		t.Fatal("viewer subject")
	}
	where := fmt.Sprintf("tenant_id = '%s' and subject_id = '%s'", tenantA, sub)

	// Missing database read action: list filtered, guessed call denied. The
	// restoration is registered first and verified; a failed restore fails
	// the test.
	restore := func() {
		sql(t, "insert into wslab_tenancy.membership_actions (tenant_id, subject_id, action) select '"+tenantA+"', '"+sub+"', 'contacts:read' where not exists (select 1 from wslab_tenancy.membership_actions where "+where+" and action = 'contacts:read')")
		if got := sql(t, "select count(*) from wslab_tenancy.membership_actions where "+where+" and action = 'contacts:read'"); got != "1" {
			t.Errorf("FAILED to restore the viewer read action: %q", got)
		}
	}
	t.Cleanup(restore)
	if got := sql(t, "delete from wslab_tenancy.membership_actions where "+where+" and action = 'contacts:read' returning action"); got != "contacts:read" {
		t.Fatalf("remove action: %q", got)
	}
	names, _ := s.listTools(t, f.viewer, "")
	_, code, _ := s.call(t, f.viewer, "", contactAViewer)
	if len(names) != 0 || code != "action_forbidden" {
		t.Fatalf("missing action: list=%v call=%q", names, code)
	}
	milestone(t, "viewer without contacts:read action (same token) -> tools [] and direct call action_forbidden")
	restore()
	if _, code, _ := s.call(t, f.viewer, "", contactAViewer); code != "" {
		t.Fatalf("after restoring the action: %q", code)
	}

	// Revocation between two calls with the same token.
	if _, code, _ := s.call(t, f.viewer, "", contactAViewer); code != "" {
		t.Fatalf("before revocation: %q", code)
	}
	t.Cleanup(func() {
		if got := sql(t, "update wslab_tenancy.memberships set status = 'active' where "+where+" returning status"); got != "active" {
			t.Errorf("FAILED to restore the viewer membership: %q", got)
		}
	})
	sql(t, "update wslab_tenancy.memberships set status = 'suspended' where "+where)
	names, _ = s.listTools(t, f.viewer, "")
	_, code, _ = s.call(t, f.viewer, "", contactAViewer)
	if len(names) != 0 || code != "contact_not_found" {
		t.Fatalf("after suspension: list=%v call=%q", names, code)
	}
	milestone(t, "membership suspended between calls (same token): tools [] and call -> contact_not_found (no-membership concealment)")
	sql(t, "update wslab_tenancy.memberships set status = 'active' where "+where)
	if _, code, _ := s.call(t, f.viewer, "", contactAViewer); code != "" {
		t.Fatalf("after restore: %q", code)
	}
	milestone(t, "fixture restored: viewer call succeeds again")
}

// TestForgedAuthorityAndApproval: arguments, _meta and headers cannot widen
// authority; there is no approval tool.
func TestForgedAuthorityAndApproval(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	for name, args := range map[string]map[string]any{
		"extra tenantId": {"contactId": contactAViewer, "tenantId": tenantB},
		"extra auth":     {"contactId": contactAViewer, "auth": map[string]any{"subject": "x"}},
		"extra actions":  {"contactId": contactAViewer, "actions": []string{"contacts:read-sensitive"}},
		"uppercase id":   {"contactId": strings.ToUpper(contactAViewer)},
		"null id":        {"contactId": nil},
		"missing id":     {},
		"wrong type":     {"contactId": 7},
		"empty id":       {"contactId": ""},
		"oversized id":   {"contactId": strings.Repeat("a", 37)},
		"malformed id":   {"contactId": "not-a-uuid"},
	} {
		r := s.raw(t, http.MethodPost, f.viewer, rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": args}), callHeaders("contacts_get", nil))
		if r.status != http.StatusOK || r.rpc.Error != nil || !strings.Contains(string(r.rpc.Result), `"isError":true`) || !strings.Contains(string(r.rpc.Result), `\"invalid_request\"`) {
			t.Fatalf("%s: %d %s", name, r.status, r.rpc.Result)
		}
	}
	milestone(t, "10 forged/invalid argument cases -> isError invalid_request (closed input schema)")

	// Forged _meta authority and an extra authority header are ignored.
	m := meta()
	m["wslab/auth"] = map[string]any{"subject": "tenant-a-operator", "actions": []string{"contacts:read-sensitive"}, "tenant": tenantA}
	r := s.raw(t, http.MethodPost, f.viewer, rpc("tools/call", map[string]any{"_meta": m, "name": "contacts_get", "arguments": map[string]any{"contactId": contactAViewer}}),
		callHeaders("contacts_get", map[string]string{"X-Wslab-Actions": "contacts:read-sensitive", "X-Wslab-Subject": "tenant-a-operator"}))
	var res struct {
		Structured map[string]any `json:"structuredContent"`
	}
	_ = json.Unmarshal(r.rpc.Result, &res)
	if r.status != http.StatusOK || res.Structured == nil || res.Structured["email"] != nil {
		t.Fatalf("forged _meta/headers: %d keys=%v", r.status, keys(res.Structured))
	}
	milestone(t, "forged _meta authority + X-Wslab-Actions/X-Wslab-Subject headers -> ignored; viewer still keys=%v", keys(res.Structured))

	// Approval: no such tool or method.
	names, _ := s.listTools(t, f.opFull, "")
	r = s.raw(t, http.MethodPost, f.opFull, rpc("tools/call", map[string]any{"name": "contacts_approve", "arguments": map[string]any{"contactId": contactAViewer}}), callHeaders("contacts_approve", nil))
	if !slices.Equal(names, []string{"contacts_get"}) || r.rpc.Error == nil || r.rpc.Error.Code != -32602 || r.rpc.Result != nil {
		t.Fatalf("approval tool: list=%v status=%d", names, r.status)
	}
	milestone(t, "tools/list == [contacts_get]; tools/call contacts_approve -> HTTP %d JSON-RPC %d, no result", r.status, r.rpc.Error.Code)
}

// TestConcurrentPrincipals runs operator, viewer and tenant selections in
// parallel; no output may leak between them.
func TestConcurrentPrincipals(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	type job struct {
		token, tenant, id string
		email             bool
	}
	jobs := []job{
		{f.opFull, "", contactAViewer, true},
		{f.viewer, "", contactAViewer, false},
		{f.multi, tenantA, contactAViewer, false},
		{f.multi, tenantB, contactB, true},
	}
	var wg sync.WaitGroup
	errs := make(chan string, 200)
	for i := range 20 {
		for _, j := range jobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, code, out := s.call(t, j.token, j.tenant, j.id)
				if code != "" || out["contactId"] != j.id || (out["email"] != nil) != j.email {
					errs <- fmt.Sprintf("round %d tenant=%q id=%s code=%q email=%v", i, j.tenant, j.id, code, out["email"] != nil)
				}
			}()
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	milestone(t, "80 concurrent calls (operator/viewer/multi A/multi B): projections never crossed principals")
}

// TestProtocolAndEdge: modern-profile negatives through the real entry with
// correctly authenticated requests, origin policy and metadata routes.
func TestProtocolAndEdge(t *testing.T) {
	s := load(t)
	f := s.fixtures(t)
	tok := f.opFull
	disc := rpc("server/discover", nil)
	r := s.raw(t, http.MethodPost, tok, disc, map[string]string{"Mcp-Method": "server/discover"})
	var dr map[string]any
	_ = json.Unmarshal(r.rpc.Result, &dr)
	if r.status != http.StatusOK || !reflect.DeepEqual(dr["supportedVersions"], []any{protocolVersion}) || dr["ttlMs"] != float64(0) || dr["cacheScope"] != "private" || r.header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("discover: %d %v", r.status, dr["supportedVersions"])
	}
	_, lr := s.listTools(t, tok, "")
	var lt map[string]any
	_ = json.Unmarshal(lr.rpc.Result, &lt)
	if lt["ttlMs"] != float64(0) || lt["cacheScope"] != "private" {
		t.Fatalf("tools/list cache policy %v %v", lt["ttlMs"], lt["cacheScope"])
	}
	milestone(t, "server/discover: supportedVersions=[%s] ttlMs=0 cacheScope=private, no Mcp-Session-Id; tools/list ttlMs=0 cacheScope=private", protocolVersion)

	call := rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": contactAViewer}})
	modern := rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": contactAViewer}})
	m := meta()
	m["io.modelcontextprotocol/protocolVersion"] = "2099-01-01"
	modern["params"].(map[string]any)["_meta"] = m
	legacy := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "legacy", "version": "1"}}}
	cases := []struct {
		name   string
		body   any
		hdr    map[string]string
		status int
		code   int
	}{
		{"missing Mcp-Method", call, map[string]string{"Mcp-Name": "contacts_get"}, 400, -32020},
		{"mismatched Mcp-Name", call, callHeaders("other_tool", nil), 400, -32020},
		{"header/_meta version mismatch", call, callHeaders("contacts_get", map[string]string{"MCP-Protocol-Version": "2099-01-01"}), 400, -32020},
		{"unsupported modern version 2099-01-01", modern, callHeaders("contacts_get", map[string]string{"MCP-Protocol-Version": "2099-01-01"}), 400, -32022},
		{"unknown RPC method", rpc("contacts/approve", nil), map[string]string{"Mcp-Method": "contacts/approve"}, 404, -32601},
		{"legacy initialize", legacy, map[string]string{"MCP-Protocol-Version": "", "Mcp-Method": "initialize"}, 400, 0},
		{"malformed JSON", `{"jsonrpc":`, map[string]string{"Mcp-Method": "tools/call"}, 400, 0},
		{"unsupported media type", call, callHeaders("contacts_get", map[string]string{"Content-Type": "text/plain"}), 0, 0},
		{"oversized body (128 KiB > 64 KiB MCP limit)", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"pad":"` + strings.Repeat("x", 128<<10) + `"}}`, callHeaders("contacts_get", nil), 0, 0},
		{"over the 1 MiB edge limit", `{"pad":"` + strings.Repeat("x", 1<<20+1024) + `"}`, callHeaders("contacts_get", nil), 413, 0},
	}
	for _, c := range cases {
		r := s.raw(t, http.MethodPost, tok, c.body, c.hdr)
		code := 0
		if r.rpc.Error != nil {
			code = r.rpc.Error.Code
		}
		if r.status < 400 || (c.status != 0 && r.status != c.status) || (c.code != 0 && code != c.code) || r.header.Get("Mcp-Session-Id") != "" || r.rpc.Result != nil ||
			strings.HasPrefix(r.header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s: %d code=%d ct=%q", c.name, r.status, code, r.header.Get("Content-Type"))
		}
		milestone(t, "%s -> HTTP %d JSON-RPC %d, no result, no session", c.name, r.status, code)
	}
	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		r := s.raw(t, m, tok, nil, nil)
		if r.status != http.StatusMethodNotAllowed || r.header.Get("Allow") != "POST" {
			t.Fatalf("%s /mcp: %d allow=%q", m, r.status, r.header.Get("Allow"))
		}
	}
	milestone(t, "GET and DELETE /mcp -> 405 Allow: POST")

	// Origin: exact origin passes; foreign/null/malformed are refused before
	// any MCP processing.
	for o, want := range map[string]int{s.entry: 200, "https://evil.example": 403, "null": 403, "https://localhost:8443.evil.example": 403, "http://localhost:8443": 403, "not a url": 403} {
		r := s.raw(t, http.MethodPost, tok, call, callHeaders("contacts_get", map[string]string{"Origin": o}))
		if r.status != want || (want == 403 && problemCode(r) != "origin_forbidden") {
			t.Fatalf("origin %q: %d", o, r.status)
		}
	}
	milestone(t, "Origin exact -> 200; foreign, null, suffix-spoofed, http-scheme, malformed -> 403 origin_forbidden")

	// Metadata/route set: JSON everywhere, never Next HTML.
	get := func(path string) (int, string, map[string]any) {
		resp, err := s.client(nil).Get(s.entry + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }() // fully read
		b, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return resp.StatusCode, resp.Header.Get("Content-Type"), m
	}
	_, _, alias := get("/.well-known/oauth-authorization-server/auth/realms/wslab-" + s.envID)
	st, ct, native := get("/auth/realms/wslab-" + s.envID + "/.well-known/openid-configuration")
	if st != 200 || !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("native OIDC: %d %s", st, ct)
	}
	for _, k := range []string{"issuer", "authorization_endpoint", "token_endpoint", "jwks_uri", "code_challenge_methods_supported", "authorization_response_iss_parameter_supported"} {
		if !reflect.DeepEqual(alias[k], native[k]) {
			t.Fatalf("alias and native metadata differ on %s", k)
		}
	}
	for _, k := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		if !strings.HasPrefix(fmt.Sprint(alias[k]), s.id.Issuer+"/") {
			t.Fatalf("%s is not under the canonical HTTPS issuer", k)
		}
	}
	if alias["issuer"] != s.id.Issuer || !slices.Contains(alias["code_challenge_methods_supported"].([]any), any("S256")) {
		t.Fatal("alias issuer/S256")
	}
	milestone(t, "RFC 8414 alias == native OIDC metadata on issuer/authorization/token/jwks/S256/iss-param; endpoints canonical HTTPS under %s", s.id.Issuer)
	for _, p := range []string{"/mcp/", "/mcp/tools", "/.well-known/unknown", "/.well-known/oauth-protected-resource",
		"/.well-known/oauth-authorization-server/auth/realms/wslab-" + foreignEnv, "/.well-known/oauth-authorization-server/auth/realms/master",
		"/.well-known/oauth-authorization-server/auth/realms/wslab-unknown", "/.well-known/openid-configuration/auth/realms/wslab-" + s.envID} {
		st, ct, body := get(p)
		if st != 404 || !strings.HasPrefix(ct, "application/problem+json") || body["code"] == nil {
			t.Fatalf("%s: %d %s", p, st, ct)
		}
	}
	milestone(t, "8 unknown/reserved/other-realm metadata paths -> 404 application/problem+json (never Next HTML or another environment's metadata)")
}

// TestOAuthNegatives: authorization cannot complete with a wrong PKCE
// verifier, without a challenge, with an unregistered redirect, or with a
// tampered state/issuer in the authorization response.
func TestOAuthNegatives(t *testing.T) {
	s := load(t)
	g := s.mcpGrant("tenant-a-operator", scopeRead)

	// Wrong verifier: the real code is refused at the token endpoint.
	_, challenge := pkce()
	state := rand.Text()
	q := s.code(t, g, state, challenge, true)
	remember(q.Get("code"))
	wrong, _ := pkce()
	st, tk, body := s.exchange(s.envID, g, q.Get("code"), wrong, true)
	if st != http.StatusBadRequest || tk.Access != "" || body["error"] != "invalid_grant" {
		t.Fatalf("wrong verifier: %d %v", st, body["error"])
	}
	milestone(t, "wrong PKCE verifier -> token endpoint %d %v, no token", st, body["error"])

	// No challenge / unregistered redirect: refused at the authorization
	// endpoint before any login; no code is issued.
	noRedirect := s.client(nil)
	for name, au := range map[string]string{
		"missing code_challenge": s.authURL(g, rand.Text(), "", true),
		"unregistered redirect":  s.authURL(grant{env: s.envID, clientID: g.clientID, redirect: "http://127.0.0.1:8766/oauth/callback", scopes: g.scopes}, rand.Text(), challenge, true),
		"redirect with suffix":   s.authURL(grant{env: s.envID, clientID: g.clientID, redirect: s.id.MCPRedirectURI + "/x", scopes: g.scopes}, rand.Text(), challenge, true),
	} {
		resp, err := noRedirect.Get(au)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close() // status and Location only
		loc, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode == http.StatusOK && strings.Contains(fmt.Sprint(resp.Header), "kc-form-login") {
			t.Fatalf("%s: login form offered", name)
		}
		if loc != nil && loc.Query().Get("code") != "" {
			t.Fatalf("%s: code issued", name)
		}
		outcome := fmt.Sprintf("HTTP %d", resp.StatusCode)
		if loc != nil && loc.Query().Get("error") != "" {
			if !strings.HasPrefix(loc.String(), s.id.MCPRedirectURI) {
				t.Fatalf("%s: error redirected to an unregistered URI", name)
			}
			outcome += " redirect error=" + loc.Query().Get("error")
		} else if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d", name, resp.StatusCode)
		}
		milestone(t, "%s -> %s, no code", name, outcome)
	}

	// SDK client: tampered state or issuer in the real callback is rejected
	// before any token request.
	for name, tamper := range map[string]func(*auth.AuthorizationResult){
		"callback state mismatch":  func(r *auth.AuthorizationResult) { r.State = rand.Text() },
		"callback issuer mismatch": func(r *auth.AuthorizationResult) { r.Iss = s.issuer(foreignEnv) },
		"callback issuer missing":  func(r *auth.AuthorizationResult) { r.Iss = "" },
	} {
		sess, err := s.connectWith(t, "tenant-a-operator", "", []string{scopeRead}, tamper)
		if err == nil {
			t.Fatalf("%s: connected", name)
		}
		for _, e := range sess.oauth.all() {
			if strings.HasSuffix(e.Path, "/token") {
				t.Fatalf("%s: token endpoint was called", name)
			}
		}
		milestone(t, "SDK client, %s -> authorization refused, no token request", name)
	}
}
