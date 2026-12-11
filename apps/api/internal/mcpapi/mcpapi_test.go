package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	customerservice "github.com/guiofsaints/wslab/capabilities/customer-service"
	"github.com/guiofsaints/wslab/capabilities/customer-service/domain"
	"github.com/guiofsaints/wslab/contracts"
	"github.com/guiofsaints/wslab/internal/platform/authz"
	"github.com/guiofsaints/wslab/internal/platform/identity"
)

const (
	origin           = "https://localhost:8443"
	resource         = origin + "/mcp"
	issuer           = origin + "/auth/realms/wslab-local-test"
	mcpClient        = "wslab-mcp-cli-local-test"
	tenantA, tenantB = "0a000000-0000-4000-8000-00000000000a", "0b000000-0000-4000-8000-00000000000b"
	contactAViewer   = "c0a00001-0000-4000-8000-000000000001"
	contactAOther    = "c0a00002-0000-4000-8000-000000000002"
	contactB         = "c0b00001-0000-4000-8000-000000000001"
	readScope        = "contacts:read"
	sensitiveScope   = "contacts:read-sensitive"
)

// fakeVerifier maps opaque test tokens "tok-<subject>[+sensitive|-noread]"
// to principals; real JWT validation is covered by internal/platform/identity
// and the live MCP suite.
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, raw string) (identity.Principal, error) {
	switch raw {
	case "tok-unavailable":
		return identity.Principal{}, identity.ErrUnavailable
	case "tok-invalid":
		return identity.Principal{}, identity.ErrInvalidToken
	}
	subject, ok := strings.CutPrefix(raw, "tok-")
	if !ok {
		return identity.Principal{}, identity.ErrInvalidToken
	}
	scopes := []string{"openid", readScope}
	switch {
	case strings.HasSuffix(subject, "+sensitive"):
		subject, scopes = strings.TrimSuffix(subject, "+sensitive"), append(scopes, sensitiveScope)
	case strings.HasSuffix(subject, "+journey"):
		subject, scopes = strings.TrimSuffix(subject, "+journey"), append(scopes, "followups:request", "executions:read", "followups:approve")
	case strings.HasSuffix(subject, "-noread"):
		subject, scopes = strings.TrimSuffix(subject, "-noread"), []string{"openid", "profile"}
	}
	return identity.Principal{Subject: subject, ClientID: mcpClient, Expiry: time.Now().Add(time.Minute), Scopes: scopes}, nil
}

type memberships map[string][]authz.Membership

func (m memberships) ActiveMemberships(_ context.Context, subject string) ([]authz.Membership, error) {
	if subject == "fail" {
		return nil, errors.New("pq: secret sql detail")
	}
	return m[subject], nil
}

type contactStore struct {
	calls atomic.Int64
	rows  map[string]struct {
		tenant string
		c      domain.Contact
	}
}

func (cs *contactStore) GetContact(_ context.Context, tenantID, contactID, assignee string) (domain.Contact, bool, error) {
	cs.calls.Add(1)
	r, ok := cs.rows[contactID]
	if !ok || r.tenant != tenantID || (assignee != "" && r.c.AssignedSubject != assignee) {
		return domain.Contact{}, false, nil
	}
	return r.c, true, nil
}

type countingService struct {
	customerservice.Service
	calls  atomic.Int64
	lastAC atomic.Pointer[customerservice.AuthContext]
}

func (c *countingService) GetContact(ctx context.Context, ac customerservice.AuthContext, id string) (customerservice.ContactView, error) {
	c.calls.Add(1)
	return c.Service.GetContact(ctx, ac, id)
}

// RequestFollowup and GetExecution stand in for the journey store: they
// apply the capability's own authorization first (through GetContact-free
// checks in the real service); here they record the trusted context.
func (c *countingService) RequestFollowup(_ context.Context, ac customerservice.AuthContext, r customerservice.FollowupRequest) (customerservice.ExecutionAccepted, error) {
	c.calls.Add(1)
	c.lastAC.Store(&ac)
	switch r.RequestID {
	case conflictKey:
		return customerservice.ExecutionAccepted{}, customerservice.ErrIdempotencyConflict
	case storeFailKey:
		return customerservice.ExecutionAccepted{}, errors.New("pq: secret sql detail")
	}
	return customerservice.ExecutionAccepted{ExecutionID: executionID, State: "requested", StatusURL: "/api/v1/executions/" + executionID}, nil
}

func (c *countingService) GetExecution(_ context.Context, ac customerservice.AuthContext, id string) (customerservice.ExecutionView, error) {
	c.calls.Add(1)
	c.lastAC.Store(&ac)
	if id != executionID {
		return customerservice.ExecutionView{}, customerservice.ErrExecutionNotFound
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	return customerservice.ExecutionView{ExecutionID: id, EnvironmentID: "local-test", ContactID: contactAOther, State: "awaiting_approval",
		DueAt: now, CreatedAt: now, AllowedActions: []string{"approve", "reject"}, AgentDefinition: "followup-assistant@1", ModelMode: "mock",
		Provider: "mock-followup@1", WorkflowVersion: "FollowupWorkflow@1",
		Proposal: &customerservice.ProposalView{Revision: 1, Content: "Synthetic follow-up.", ContentHash: "sha256:" + strings.Repeat("a", 64),
			CreatedAt: now, ApprovalExpiresAt: now.Add(5 * time.Minute)}}, nil
}

const (
	executionID  = "e0000000-0000-4000-8000-000000000001"
	conflictKey  = "0f000000-0000-4000-8000-0000000000c0"
	storeFailKey = "0f000000-0000-4000-8000-0000000000f0"
)

type fixture struct {
	handler http.Handler
	service *countingService
	store   *contactStore
	issuer  *httptest.Server
	logs    *bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	all := []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive}
	journey := append(slices.Clone(all), authz.ActionFollowupsRequest, authz.ActionExecutionsRead, authz.ActionFollowupsApprove)
	ms := memberships{
		"op-a":     {{TenantID: tenantA, Actions: journey, RecordScope: authz.ScopeAll}},
		"reader-a": {{TenantID: tenantA, Actions: []string{authz.ActionExecutionsRead}, RecordScope: authz.ScopeAll}},
		"viewer-a": {{TenantID: tenantA, Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAssigned}},
		"noaction": {{TenantID: tenantA, Actions: []string{}, RecordScope: authz.ScopeAll}},
		"multi": {
			{TenantID: tenantA, Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAll},
			{TenantID: tenantB, Actions: all, RecordScope: authz.ScopeAll},
		},
	}
	store := &contactStore{rows: map[string]struct {
		tenant string
		c      domain.Contact
	}{
		contactAViewer: {tenantA, domain.Contact{ID: contactAViewer, DisplayName: "Ada", Email: "ada@tenant-a.test", AssignedSubject: "viewer-a"}},
		contactAOther:  {tenantA, domain.Contact{ID: contactAOther, DisplayName: "Ulysses", Email: "ulysses@tenant-a.test", AssignedSubject: "op-a"}},
		contactB:       {tenantB, domain.Contact{ID: contactB, DisplayName: "Bea", Email: "bea@tenant-b.test", AssignedSubject: "op-b"}},
	}}
	authority := authz.Authority{Source: ms}
	svc := &countingService{Service: customerservice.New(authority, store)}
	// Stands in for Keycloak's native OIDC metadata behind the trusted entry.
	iss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/realms/wslab-local-test/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"issuer":"`+issuer+`","authorization_endpoint":"`+issuer+`/protocol/openid-connect/auth","code_challenge_methods_supported":["plain","S256"]}`)
	}))
	t.Cleanup(iss.Close)
	logs := &bytes.Buffer{}
	a, err := New(Config{
		PublicOrigin: origin, Resource: resource, Issuer: issuer, Realm: "wslab-local-test", ClientID: mcpClient,
		ClientActions:     append(slices.Clone(all), authz.ActionFollowupsRequest, authz.ActionExecutionsRead),
		IssuerMetadataURL: iss.URL + "/auth/realms/wslab-local-test/.well-known/openid-configuration",
		MetadataClient:    iss.Client(), ServerVersion: "test",
	}, Deps{Verifier: fakeVerifier{}, Authority: authority, Contacts: svc, Logger: slog.New(slog.NewJSONHandler(logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	for p, h := range a.Routes() {
		r.Handle(p, h)
	}
	return &fixture{handler: r, service: svc, store: store, issuer: iss, logs: logs}
}

// headerTransport adds the caller's credentials and selector to MCP calls.
type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range h.headers {
		r.Header.Set(k, v)
	}
	return h.base.RoundTrip(r)
}

func (f *fixture) connect(t *testing.T, token, tenant string) *mcp.ClientSession {
	t.Helper()
	srv := httptest.NewServer(f.handler)
	t.Cleanup(srv.Close)
	hdr := map[string]string{"Authorization": "Bearer " + token}
	if tenant != "" {
		hdr["X-Wslab-Tenant"] = tenant
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "wslab-test", Version: "test"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: headerTransport{http.DefaultTransport, hdr}},
	}, &mcp.ClientSessionOptions{ProtocolVersion: contracts.ProtocolVersion})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	if got := cs.InitializeResult().ProtocolVersion; got != contracts.ProtocolVersion {
		t.Fatalf("negotiated %q, want %q (no fallback)", got, contracts.ProtocolVersion)
	}
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: contracts.ToolContactsGet, Arguments: args})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	return res
}

func toolErrCode(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if !res.IsError || res.StructuredContent != nil || len(res.Content) != 1 {
		t.Fatalf("want a tool error without structured content, got %+v", res)
	}
	var te toolError
	text := res.Content[0].(*mcp.TextContent).Text
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&te); err != nil {
		t.Fatalf("tool error is not the contract object: %q", text)
	}
	return te.Code
}

func raw(t *testing.T, h http.Handler, method, body string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestAuthenticationBoundaryBeforeProtocol(t *testing.T) {
	f := newFixture(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"contacts_get","arguments":{"contactId":"` + contactAOther + `"}}}`
	prm := `resource_metadata="https://localhost:8443/.well-known/oauth-protected-resource/mcp"`
	cases := []struct {
		name      string
		hdr       map[string]string
		status    int
		challenge string
	}{
		{"missing", nil, 401, `Bearer ` + prm + `, scope="contacts:read"`},
		{"other scheme", map[string]string{"Authorization": "Basic Zm9vOmJhcg=="}, 401, `Bearer ` + prm + `, scope="contacts:read"`},
		{"malformed", map[string]string{"Authorization": "Bearer a b"}, 401, `Bearer error="invalid_token", ` + prm},
		{"invalid", map[string]string{"Authorization": "Bearer tok-invalid"}, 401, `Bearer error="invalid_token", ` + prm},
		{"key source down", map[string]string{"Authorization": "Bearer tok-unavailable"}, 503, ""},
		{"no read scope", map[string]string{"Authorization": "Bearer tok-op-a-noread"}, 403, `Bearer error="insufficient_scope", ` + prm + `, scope="contacts:read"`},
		{"foreign origin", map[string]string{"Authorization": "Bearer tok-op-a", "Origin": "https://evil.example"}, 403, ""},
		{"null origin", map[string]string{"Authorization": "Bearer tok-op-a", "Origin": "null"}, 403, ""},
		{"origin with path", map[string]string{"Authorization": "Bearer tok-op-a", "Origin": origin + "/"}, 403, ""},
		{"bad selector", map[string]string{"Authorization": "Bearer tok-op-a", "X-Wslab-Tenant": "TENANT"}, 400, ""},
	}
	for _, c := range cases {
		rec, problem := raw(t, f.handler, http.MethodPost, body, c.hdr)
		if rec.Code != c.status || rec.Header().Get("WWW-Authenticate") != c.challenge ||
			rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %q %q", c.name, rec.Code, rec.Header().Get("WWW-Authenticate"), rec.Header().Get("Content-Type"))
		}
		if strings.Contains(rec.Body.String(), "tok-") || problem["code"] == nil {
			t.Errorf("%s: unsafe or missing problem body %s", c.name, rec.Body.String())
		}
	}
	if n := f.service.calls.Load(); n != 0 {
		t.Fatalf("capability invoked %d times before authentication succeeded", n)
	}
	// The exact canonical origin is accepted (browser-originated calls).
	rec, _ := raw(t, f.handler, http.MethodGet, "", map[string]string{"Authorization": "Bearer tok-op-a", "Origin": origin})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("canonical origin: %d", rec.Code)
	}
}

func TestModernProfileDiscoverAndCachePolicy(t *testing.T) {
	f := newFixture(t)
	cs := f.connect(t, "tok-op-a", "")
	ir := cs.InitializeResult()
	// Compared on the wire form: tools is the only advertised capability.
	var caps map[string]any
	b, _ := json.Marshal(ir.Capabilities)
	if err := json.Unmarshal(b, &caps); err != nil || len(caps) != 1 || caps["tools"] == nil {
		t.Fatalf("capabilities %s: tools only", b)
	}
	lt, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if lt.TTLMs != 0 || lt.CacheScope != "private" {
		t.Fatalf("tools/list cache %d %q", lt.TTLMs, lt.CacheScope)
	}
	// server/discover over the wire: only the selected version, private, ttl 0.
	rec, out := raw(t, f.handler, http.MethodPost,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"t","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`,
		map[string]string{"Authorization": "Bearer tok-op-a", "MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "server/discover"})
	res, _ := out["result"].(map[string]any)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || rec.Header().Get("Mcp-Session-Id") != "" ||
		!reflect.DeepEqual(res["supportedVersions"], []any{"2026-07-28"}) || res["ttlMs"] != float64(0) || res["cacheScope"] != "private" {
		t.Fatalf("discover: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPublishedSchemasAreTheContractFiles(t *testing.T) {
	f := newFixture(t)
	lt, err := f.connect(t, "tok-op-a", "").ListTools(context.Background(), nil)
	if err != nil || len(lt.Tools) != 1 {
		t.Fatalf("list: %v %+v", err, lt)
	}
	tool := lt.Tools[0]
	for name, got := range map[string]any{"contacts_get.input.schema.json": tool.InputSchema, "contacts_get.output.schema.json": tool.OutputSchema} {
		want, _ := contracts.Schema(contracts.MCP(), name)
		var w, g any
		_ = json.Unmarshal(want, &w)
		b, _ := json.Marshal(got)
		_ = json.Unmarshal(b, &g)
		if !reflect.DeepEqual(w, g) {
			t.Errorf("published %s differs from the contract file:\n got %s\nwant %s", name, b, want)
		}
	}
	if a := tool.Annotations; a == nil || !a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint {
		t.Errorf("annotations %+v", tool.Annotations)
	}
}

func TestToolListingFollowsCurrentAuthority(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		token, tenant string
		want          int
	}{
		{"tok-op-a", "", 1},
		{"tok-viewer-a", "", 1},
		{"tok-multi", "", 0},      // several memberships, no selector: never the first row
		{"tok-multi", tenantA, 1}, // explicit selection
		{"tok-multi", "0c000000-0000-4000-8000-00000000000c", 0}, // unauthorized selector
		{"tok-nobody", "", 0},   // no membership
		{"tok-noaction", "", 0}, // membership without contacts:read
	}
	for _, c := range cases {
		lt, err := f.connect(t, c.token, c.tenant).ListTools(context.Background(), nil)
		if err != nil || lt.Tools == nil || len(lt.Tools) != c.want {
			t.Errorf("%s/%s: %v %+v", c.token, c.tenant, err, lt)
		}
	}
	// Listing never queries contacts.
	if f.store.calls.Load() != 0 {
		t.Fatal("tools/list reached the contact store")
	}
	// An authority-store failure is a protocol error, not an empty list.
	if _, err := f.connect(t, "tok-fail", "").ListTools(context.Background(), nil); err == nil || strings.Contains(err.Error(), "sql") {
		t.Fatalf("store failure: %v", err)
	}
}

func TestContactsGetPolicyProjectionAndErrors(t *testing.T) {
	f := newFixture(t)
	opSensitive := f.connect(t, "tok-op-a+sensitive", "")
	res := call(t, opSensitive, map[string]any{"contactId": contactAOther})
	var sc map[string]any
	b, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(b, &sc)
	if res.IsError || sc["email"] != "ulysses@tenant-a.test" || len(res.Content) != 1 {
		t.Fatalf("operator with sensitive scope: %+v", res)
	}
	var text map[string]any
	_ = json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &text)
	if !reflect.DeepEqual(text, sc) {
		t.Fatalf("text %v and structured %v representations differ", text, sc)
	}
	// Database grant alone cannot widen a token limited to contacts:read.
	res = call(t, f.connect(t, "tok-op-a", ""), map[string]any{"contactId": contactAOther})
	b, _ = json.Marshal(res)
	if res.IsError || strings.Contains(string(b), "email") || strings.Contains(string(b), "@") {
		t.Fatalf("read-only token leaked email: %s", b)
	}
	// Viewer: assigned record only, never email even with the sensitive scope.
	viewer := f.connect(t, "tok-viewer-a+sensitive", "")
	res = call(t, viewer, map[string]any{"contactId": contactAViewer})
	b, _ = json.Marshal(res)
	if res.IsError || strings.Contains(string(b), "@") {
		t.Fatalf("viewer: %s", b)
	}
	// Concealment: absent, foreign-tenant, unassigned and no-membership are
	// byte-identical tool errors.
	var texts []string
	for _, c := range []struct {
		cs *mcp.ClientSession
		id string
	}{
		{viewer, "c0a00009-0000-4000-8000-000000000009"},
		{viewer, contactB},
		{viewer, contactAOther},
		{f.connect(t, "tok-nobody", ""), contactAOther},
		{f.connect(t, "tok-multi", "0c000000-0000-4000-8000-00000000000c"), contactAOther},
	} {
		res := call(t, c.cs, map[string]any{"contactId": c.id})
		if toolErrCode(t, res) != "contact_not_found" {
			t.Fatalf("concealment case %s: %+v", c.id, res)
		}
		texts = append(texts, res.Content[0].(*mcp.TextContent).Text)
	}
	for _, s := range texts[1:] {
		if s != texts[0] {
			t.Fatalf("concealment representations differ: %q vs %q", s, texts[0])
		}
	}
	if code := toolErrCode(t, call(t, f.connect(t, "tok-multi", ""), map[string]any{"contactId": contactAOther})); code != "tenant_selection_required" {
		t.Fatalf("multi without selector: %s", code)
	}
	before := f.store.calls.Load()
	if code := toolErrCode(t, call(t, f.connect(t, "tok-noaction", ""), map[string]any{"contactId": contactAOther})); code != "action_forbidden" {
		t.Fatalf("no action: %s", code)
	}
	if f.store.calls.Load() != before {
		t.Fatal("record lookup happened before the action check")
	}
	if code := toolErrCode(t, call(t, f.connect(t, "tok-fail", ""), map[string]any{"contactId": contactAOther})); code != "internal_error" {
		t.Fatalf("store failure: %s", code)
	}
	if strings.Contains(f.logs.String(), "secret sql") || strings.Contains(f.logs.String(), "tok-") {
		t.Fatal("logs carry dependency detail or credentials")
	}
}

// Every shared invalid input fixture is an invalid_request tool error with
// no echo of the input, and forged authority arguments never widen access.
func TestArgumentFixturesAreRejectedSafely(t *testing.T) {
	f := newFixture(t)
	var fx struct {
		Inputs []struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
			Valid     bool           `json:"valid"`
		} `json:"inputs"`
	}
	b, _ := contracts.Schema(contracts.MCP(), "contacts_get.fixtures.json")
	_ = json.Unmarshal(b, &fx)
	cs := f.connect(t, "tok-viewer-a", "")
	before := f.service.calls.Load()
	invalid := 0
	for _, c := range fx.Inputs {
		res := call(t, cs, c.Arguments)
		if c.Valid {
			if res.IsError {
				t.Errorf("%s: %+v", c.Name, res)
			}
			continue
		}
		invalid++
		if code := toolErrCode(t, res); code != "invalid_request" {
			t.Errorf("%s: %s", c.Name, code)
		}
		if txt := res.Content[0].(*mcp.TextContent).Text; strings.Contains(txt, "C0A0") || strings.Contains(txt, "not-a-uuid") || strings.Contains(txt, "tenantId") {
			t.Errorf("%s: error echoes input: %q", c.Name, txt)
		}
	}
	if got := f.service.calls.Load() - before; got != int64(len(fx.Inputs)-invalid) {
		t.Fatalf("capability reached for %d calls; want only the %d valid ones", got, len(fx.Inputs)-invalid)
	}
}

func TestProtocolNegativesThroughTheBoundary(t *testing.T) {
	f := newFixture(t)
	auth := map[string]string{"Authorization": "Bearer tok-op-a", "MCP-Protocol-Version": "2026-07-28"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range auth {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"t","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}`
	callBody := func(name string) string {
		return `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + name + `","arguments":{"contactId":"` + contactAOther + `"},` + meta + `}}`
	}
	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		rec, _ := raw(t, f.handler, m, "", auth)
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
			t.Errorf("%s: %d Allow=%q", m, rec.Code, rec.Header().Get("Allow"))
		}
	}
	errCode := func(out map[string]any) float64 {
		e, _ := out["error"].(map[string]any)
		c, _ := e["code"].(float64)
		return c
	}
	cases := []struct {
		name   string
		body   string
		hdr    map[string]string
		status int
		code   float64
	}{
		{"missing Mcp-Method", callBody("contacts_get"), with(map[string]string{"Mcp-Name": "contacts_get"}), 400, -32020},
		{"mismatched Mcp-Name", callBody("contacts_get"), with(map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "other"}), 400, -32020},
		{"header/meta version mismatch", callBody("contacts_get"), with(map[string]string{"MCP-Protocol-Version": "2099-01-01", "Mcp-Method": "tools/call", "Mcp-Name": "contacts_get"}), 400, -32020},
		{"unsupported modern version", strings.ReplaceAll(callBody("contacts_get"), "2026-07-28", "2099-01-01"), with(map[string]string{"MCP-Protocol-Version": "2099-01-01", "Mcp-Method": "tools/call", "Mcp-Name": "contacts_get"}), 400, -32022},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"contacts/approve","params":{` + meta + `}}`, with(map[string]string{"Mcp-Method": "contacts/approve"}), 404, -32601},
		{"legacy initialize", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`, map[string]string{"Authorization": "Bearer tok-op-a"}, 400, -32022},
	}
	for _, c := range cases {
		rec, out := raw(t, f.handler, http.MethodPost, c.body, c.hdr)
		if rec.Code != c.status || errCode(out) != c.code || rec.Header().Get("Mcp-Session-Id") != "" {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
	}
	// Unknown tool (for example an approval tool): -32602, no effect.
	rec, out := raw(t, f.handler, http.MethodPost, callBody("contacts_approve"),
		with(map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "contacts_approve"}))
	if rec.Code != http.StatusBadRequest || errCode(out) != -32602 || strings.Contains(rec.Body.String(), "contacts_approve") {
		t.Errorf("unknown tool: %d %s", rec.Code, rec.Body.String())
	}
	// Unsupported media type and oversized bodies never reach dispatch.
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(callBody("contacts_get")))
	for k, v := range with(map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "contacts_get"}) {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rr := httptest.NewRecorder()
	f.handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnsupportedMediaType {
		t.Errorf("media type: %d", rr.Code)
	}
	big := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"contacts_get","arguments":{"contactId":"` + strings.Repeat("a", 70000) + `"},` + meta + `}}`
	rec, _ = raw(t, f.handler, http.MethodPost, big, with(map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "contacts_get"}))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized: %d", rec.Code)
	}
	rec, _ = raw(t, f.handler, http.MethodPost, `{"jsonrpc":`, with(map[string]string{"Mcp-Method": "tools/call"}))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("malformed JSON: %d", rec.Code)
	}
	if n := f.service.calls.Load(); n != 0 {
		t.Fatalf("capability invoked %d times by protocol negatives", n)
	}
}

func TestConcurrentCallersDoNotShareContext(t *testing.T) {
	f := newFixture(t)
	op := f.connect(t, "tok-op-a+sensitive", "")
	viewer := f.connect(t, "tok-viewer-a+sensitive", "")
	var wg sync.WaitGroup
	errs := make(chan string, 200)
	for i := range 50 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			res, err := op.CallTool(context.Background(), &mcp.CallToolParams{Name: contracts.ToolContactsGet, Arguments: map[string]any{"contactId": contactAOther}})
			if err != nil || res.IsError {
				errs <- "operator denied"
				return
			}
			if b, _ := json.Marshal(res.StructuredContent); !strings.Contains(string(b), "ulysses@") {
				errs <- "operator lost its projection"
			}
		}()
		go func() {
			defer wg.Done()
			res, err := viewer.CallTool(context.Background(), &mcp.CallToolParams{Name: contracts.ToolContactsGet, Arguments: map[string]any{"contactId": contactAOther}})
			if err != nil || !res.IsError {
				errs <- "viewer saw an unassigned record (iteration " + string(rune('0'+i%10)) + ")"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}

func TestDiscoveryDocuments(t *testing.T) {
	f := newFixture(t)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	rec := get("/.well-known/oauth-protected-resource/mcp")
	var prm map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &prm)
	want := map[string]any{"resource": resource, "authorization_servers": []any{issuer}, "scopes_supported": []any{readScope}, "bearer_methods_supported": []any{"header"}}
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" || !reflect.DeepEqual(prm, want) {
		t.Fatalf("protected-resource metadata: %d %s", rec.Code, rec.Body.String())
	}
	rec = get("/.well-known/oauth-authorization-server/auth/realms/wslab-local-test")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"issuer":"`+issuer+`"`) || !strings.Contains(rec.Body.String(), "S256") {
		t.Fatalf("AS alias: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{
		"/.well-known/oauth-authorization-server/auth/realms/wslab-local-foreign",
		"/.well-known/oauth-authorization-server/auth/realms/master",
		"/.well-known/oauth-authorization-server/auth/realms/wslab-local-test/extra",
		"/.well-known/openid-configuration/auth/realms/wslab-local-test",
	} {
		if rec := get(p); rec.Code != 404 || rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	// An upstream naming another issuer is never relayed.
	f.issuer.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"issuer":"https://localhost:8443/auth/realms/wslab-local-foreign"}`)
	})
	if rec := get("/.well-known/oauth-authorization-server/auth/realms/wslab-local-test"); rec.Code != 503 || strings.Contains(rec.Body.String(), "foreign") {
		t.Fatalf("issuer mismatch: %d %s", rec.Code, rec.Body.String())
	}
}

// TestCloudOriginStarts: the profile's URLs are relative to the serving
// environment's origin (ADR-0005 A6), so a cloud environment starts and
// advertises its own resource and metadata; a resource of another origin
// is refused.
func TestCloudOriginStarts(t *testing.T) {
	const cloud = "https://stg-0123456789ab.wslab.tmp.site"
	cloudIssuer := cloud + "/auth/realms/wslab-stg-0123456789ab"
	authority := authz.Authority{Source: memberships{}}
	deps := Deps{Verifier: fakeVerifier{}, Authority: authority, Contacts: customerservice.New(authority, &contactStore{}),
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	cfg := Config{PublicOrigin: cloud, Resource: cloud + Path, Issuer: cloudIssuer, Realm: "wslab-stg-0123456789ab",
		ClientID: "wslab-mcp-cli-stg-0123456789ab", ClientActions: []string{authz.ActionContactsRead},
		IssuerMetadataURL: "https://wslab-entry.wslab-stg-0123456789ab.svc.cluster.local:8443/auth/realms/wslab-stg-0123456789ab/.well-known/openid-configuration",
		MetadataClient:    http.DefaultClient, ServerVersion: "test"}
	a, err := New(cfg, deps)
	if err != nil {
		t.Fatalf("cloud origin refused: %v", err)
	}
	r := chi.NewRouter()
	for p, h := range a.Routes() {
		r.Handle(p, h)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ResourceMetadataPth, nil))
	var prm map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &prm)
	if rec.Code != 200 || prm["resource"] != cloud+Path || !reflect.DeepEqual(prm["authorization_servers"], []any{cloudIssuer}) {
		t.Fatalf("protected-resource metadata: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{}`)))
	if want := `resource_metadata="` + cloud + ResourceMetadataPth + `"`; rec.Code != 401 || !strings.Contains(rec.Header().Get("WWW-Authenticate"), want) {
		t.Fatalf("challenge: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	cfg.Resource = origin + Path // a resource of another origin
	if _, err := New(cfg, deps); err == nil {
		t.Fatal("a resource outside the environment origin was accepted")
	}
}
