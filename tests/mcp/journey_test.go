//go:build mcp

package mcplive

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/guiofsaints/wslab/contracts"
)

// exchange is one sanitized HTTP observation: no header values that carry
// credentials, no bodies (only the JSON-RPC method name of a request).
type exchange struct {
	Method, Path, RPC, Status, ContentType   string
	Version, McpMethod, McpName, SessionID   string
	HasAuth, HasTenant, HasResource, HasPKCE bool
	Challenge                                string
}

type recorder struct {
	mu   sync.Mutex
	next http.RoundTripper
	log  []exchange
	// tenant is attached to MCP requests only (never OAuth/metadata calls).
	tenant string
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	e := exchange{Method: req.Method, Path: req.URL.Path, HasAuth: req.Header.Get("Authorization") != "",
		Version: req.Header.Get("MCP-Protocol-Version"), McpMethod: req.Header.Get("Mcp-Method"), McpName: req.Header.Get("Mcp-Name")}
	if r.tenant != "" {
		req.Header.Set("X-Wslab-Tenant", r.tenant)
	}
	e.HasTenant = req.Header.Get("X-Wslab-Tenant") != ""
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(b))
		var m struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(b, &m) == nil {
			e.RPC = m.Method
		}
		if strings.HasSuffix(req.URL.Path, "/protocol/openid-connect/token") {
			f, _ := url.ParseQuery(string(b))
			e.HasResource = f.Get("resource") != ""
			e.HasPKCE = f.Get("code_verifier") != ""
		}
	}
	resp, err := r.next.RoundTrip(req)
	if err == nil {
		e.Status = resp.Status
		e.ContentType = resp.Header.Get("Content-Type")
		e.SessionID = resp.Header.Get("Mcp-Session-Id")
		if c := resp.Header.Get("WWW-Authenticate"); c != "" {
			e.Challenge = c // public challenge parameters only
		}
	}
	r.mu.Lock()
	r.log = append(r.log, e)
	r.mu.Unlock()
	return resp, err
}

func (r *recorder) all() []exchange {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.log)
}

// session is a real SDK client session authorized through the browser.
type session struct {
	cs      *mcp.ClientSession
	handler *auth.AuthorizationCodeHandler
	mcpRec  *recorder
	oauth   *recorder
	authURL url.Values // public parameters of the authorization request
	cbIss   bool
}

func (s session) token(t *testing.T) string {
	t.Helper()
	ts, err := s.handler.TokenSource(context.Background())
	if err != nil || ts == nil {
		t.Fatal("no token source")
	}
	tk, err := ts.Token()
	if err != nil {
		t.Fatal(err)
	}
	remember(tk.AccessToken, tk.RefreshToken)
	return tk.AccessToken
}

// connect runs the complete token-free journey for persona: 401 challenge,
// PRM and AS metadata discovery, browser Code+PKCE through the loopback
// callback, token exchange, then the modern discover handshake.
func (s stack) connect(t *testing.T, persona, tenant string, scopes []string) session {
	t.Helper()
	sess, err := s.connectWith(t, persona, tenant, scopes, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return sess
}

// connectWith is connect with an optional tamper hook applied to the real
// authorization response before the SDK validates it (negative tests).
func (s stack) connectWith(t *testing.T, persona, tenant string, scopes []string, tamper func(*auth.AuthorizationResult)) (session, error) {
	t.Helper()
	oauthRec := &recorder{next: s.client(nil).Transport}
	mcpRec := &recorder{next: s.client(nil).Transport, tenant: tenant}
	sess := session{mcpRec: mcpRec, oauth: oauthRec}
	fetch := func(ctx context.Context, a *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		u, err := url.Parse(a.URL)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		sess.authURL = url.Values{}
		for _, k := range []string{"client_id", "redirect_uri", "response_type", "code_challenge_method", "resource", "scope"} {
			sess.authURL.Set(k, q.Get(k))
		}
		sess.authURL.Set("has_state", map[bool]string{true: "true", false: "false"}[q.Get("state") != ""])
		sess.authURL.Set("has_challenge", map[bool]string{true: "true", false: "false"}[q.Get("code_challenge") != ""])
		sess.authURL.Set("endpoint", u.Scheme+"://"+u.Host+u.Path)
		cb := s.listenCallback(t)
		defer cb.close()
		s.browser(t, a.URL, persona, s.pwDir, s.id.MCPRedirectURI, false)
		got := cb.wait(t)
		remember(got.Get("code"), got.Get("state"))
		sess.cbIss = got.Get("iss") != ""
		res := &auth.AuthorizationResult{Code: got.Get("code"), State: got.Get("state"), Iss: got.Get("iss")}
		if tamper != nil {
			tamper(res)
		}
		return res, nil
	}
	h, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		PreregisteredClient:      &oauthex.ClientCredentials{ClientID: s.id.MCPClientID, Issuer: s.id.Issuer},
		RedirectURL:              s.id.MCPRedirectURI,
		AuthorizationCodeFetcher: fetch,
		ScopeFilter: func(discovered []string) []string {
			if scopes == nil {
				return discovered
			}
			return scopes
		},
		Client: &http.Client{Timeout: 15 * time.Second, Transport: oauthRec},
	})
	if err != nil {
		return sess, err
	}
	sess.handler = h
	client := mcp.NewClient(&mcp.Implementation{Name: "wslab-mcp-test-client", Version: "p03"}, nil)
	cs, err := client.Connect(ctx(t), &mcp.StreamableClientTransport{
		Endpoint:     s.id.MCPResource,
		HTTPClient:   &http.Client{Timeout: 15 * time.Second, Transport: mcpRec},
		OAuthHandler: h,
	}, &mcp.ClientSessionOptions{ProtocolVersion: protocolVersion})
	if err != nil {
		return sess, err
	}
	t.Cleanup(func() { _ = cs.Close() })
	sess.cs = cs
	return sess, nil
}

// TestRealClientJourney is the mandatory P03 journey (prompt section 9.1).
func TestRealClientJourney(t *testing.T) {
	s := load(t)
	start := time.Now()

	// 1. Selected environment identity through trusted TLS.
	resp, err := s.client(nil).Get(s.entry + "/version")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&v)
	_ = resp.Body.Close() // fully decoded
	if resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 || v["environmentId"] != s.envID {
		t.Fatalf("/version: verified=%v environment=%v", resp.TLS != nil, v["environmentId"])
	}
	milestone(t, "1 /version over verified TLS: environment=%v release=%v source=%v", v["environmentId"], v["releaseId"], v["sourceRevision"])

	// 2-5. Token-free start: 401 challenge, discovery, browser PKCE, discover.
	sess := s.connect(t, "tenant-a-operator", "", []string{scopeRead, scopeSensitive})
	ex := sess.mcpRec.all()
	first := ex[0]
	prm := s.entry + "/.well-known/oauth-protected-resource/mcp"
	if first.HasAuth || first.Status != "401 Unauthorized" || !strings.Contains(first.Challenge, `resource_metadata="`+prm+`"`) || !strings.Contains(first.Challenge, `scope="contacts:read"`) {
		t.Fatalf("first request: auth=%v status=%s challenge=%q", first.HasAuth, first.Status, first.Challenge)
	}
	milestone(t, "2 token-free POST /mcp (%s) -> %s; challenge=%s", first.RPC, first.Status, first.Challenge)

	var meta []string
	tokenReqs := 0
	for _, e := range sess.oauth.all() {
		switch {
		case strings.HasSuffix(e.Path, "/protocol/openid-connect/token"):
			tokenReqs++
			if !e.HasResource || !e.HasPKCE || e.HasTenant {
				t.Fatalf("token request: resource=%v code_verifier=%v tenant=%v", e.HasResource, e.HasPKCE, e.HasTenant)
			}
		default:
			meta = append(meta, e.Method+" "+e.Path+" -> "+e.Status)
			if e.HasTenant || e.HasAuth {
				t.Fatal("metadata request carried a tenant selector or credentials")
			}
		}
	}
	wantAlias := "/.well-known/oauth-authorization-server/auth/realms/wslab-" + s.envID
	if !slices.Contains(meta, "GET /.well-known/oauth-protected-resource/mcp -> 200 OK") || !slices.Contains(meta, "GET "+wantAlias+" -> 200 OK") || tokenReqs != 1 {
		t.Fatalf("discovery path: %v token requests=%d", meta, tokenReqs)
	}
	milestone(t, "3 discovery through the entry: %s", strings.Join(meta, "; "))

	a := sess.authURL
	if a.Get("endpoint") != s.id.Issuer+"/protocol/openid-connect/auth" || a.Get("client_id") != s.id.MCPClientID || a.Get("redirect_uri") != s.id.MCPRedirectURI ||
		a.Get("response_type") != "code" || a.Get("code_challenge_method") != "S256" || a.Get("has_challenge") != "true" || a.Get("has_state") != "true" ||
		a.Get("resource") != s.id.MCPResource || !sess.cbIss {
		t.Fatalf("authorization request: %v callback iss=%v", a, sess.cbIss)
	}
	tok := sess.token(t)
	c := claims(t, tok)
	if c["iss"] != s.id.Issuer || c["azp"] != s.id.MCPClientID || !slices.Contains(audiences(c), s.id.MCPResource) || slices.Contains(audiences(c), s.id.APIAudience) {
		t.Fatalf("token claims: iss ok=%v azp=%v aud=%v", c["iss"] == s.id.Issuer, c["azp"], audiences(c))
	}
	sc := strings.Fields(c["scope"].(string))
	if !slices.Contains(sc, scopeRead) || !slices.Contains(sc, scopeSensitive) || slices.Contains(sc, "offline_access") {
		t.Fatalf("token scopes %v", sc)
	}
	milestone(t, "4 browser Code+PKCE: endpoint=%s client_id=%s redirect_uri=%s code_challenge_method=S256 state=present resource(auth)=%s resource(token)=present code_verifier(token)=present callback iss=present+validated; token iss=%s azp=%s aud=%v scopes=%v",
		a.Get("endpoint"), a.Get("client_id"), a.Get("redirect_uri"), a.Get("resource"), c["iss"], c["azp"], audiences(c), sc)

	// 5. Modern discover handshake, no legacy fallback, no session/GET stream.
	ir := sess.cs.InitializeResult()
	if ir == nil || ir.ProtocolVersion != protocolVersion {
		t.Fatalf("negotiated protocol %v", ir)
	}
	var rpcs []string
	for _, e := range sess.mcpRec.all() {
		if e.Method != http.MethodPost || e.Path != "/mcp" || e.RPC == "initialize" || e.SessionID != "" {
			t.Fatalf("non-profile exchange: %s %s rpc=%s session=%v", e.Method, e.Path, e.RPC, e.SessionID != "")
		}
		if e.Status == "200 OK" && !strings.HasPrefix(e.ContentType, "application/json") {
			t.Fatalf("%s response content type %q", e.RPC, e.ContentType)
		}
		rpcs = append(rpcs, e.RPC+"="+strings.Fields(e.Status)[0])
	}
	if !slices.Contains(rpcs, "server/discover=200") {
		t.Fatalf("no successful server/discover: %v", rpcs)
	}
	milestone(t, "5 handshake: %v; negotiated protocol=%s server=%s/%s; no initialize, no session id, no GET stream, JSON responses",
		rpcs, ir.ProtocolVersion, ir.ServerInfo.Name, ir.ServerInfo.Version)

	// 6. List and validate published schemas against the canonical files.
	lt, err := sess.cs.ListTools(ctx(t), nil)
	if err != nil || len(lt.Tools) != 1 || lt.Tools[0].Name != contracts.ToolContactsGet {
		t.Fatalf("tools/list: %v %v", err, lt)
	}
	tool := lt.Tools[0]
	for name, published := range map[string]any{"contacts_get.input.schema.json": tool.InputSchema, "contacts_get.output.schema.json": tool.OutputSchema} {
		want, err := contracts.Schema(contracts.MCP(), name)
		if err != nil {
			t.Fatal(err)
		}
		got := normalize(t, published)
		if !reflect.DeepEqual(got, normalize(t, want)) {
			t.Fatalf("published %s differs from the canonical file", name)
		}
	}
	if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || !tool.Annotations.IdempotentHint {
		t.Fatal("tool annotations")
	}
	for _, e := range sess.mcpRec.all() {
		if e.RPC == "tools/list" && (e.Version != protocolVersion || e.McpMethod != "tools/list") {
			t.Fatalf("tools/list headers: version=%q method=%q", e.Version, e.McpMethod)
		}
	}
	milestone(t, "6 tools/list: [contacts_get]; published input/output schemas equal contracts/mcp files; annotations readOnly+idempotent")

	// 7. Real call and authorized projection, checked against the schema.
	res, err := sess.cs.CallTool(ctx(t), &mcp.CallToolParams{Name: "contacts_get", Arguments: map[string]any{"contactId": contactAViewer}})
	if err != nil || res.IsError {
		t.Fatalf("tools/call: err=%v isError=%v", err, res != nil && res.IsError)
	}
	out := normalize(t, res.StructuredContent)
	om := out.(map[string]any)
	if om["contactId"] != contactAViewer || om["displayName"] == nil || om["email"] == nil {
		t.Fatalf("projection keys %v", keys(om))
	}
	var text map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &text); err != nil || !reflect.DeepEqual(text, om) {
		t.Fatal("text content is not the same authorized object as structuredContent")
	}
	validate(t, "contacts_get.output.schema.json", om)
	for _, e := range sess.mcpRec.all() {
		if e.RPC == "tools/call" && (e.McpName != "contacts_get" || e.McpMethod != "tools/call" || e.Version != protocolVersion) {
			t.Fatalf("tools/call headers: name=%q method=%q version=%q", e.McpName, e.McpMethod, e.Version)
		}
	}
	milestone(t, "7 tools/call contacts_get: isError=false keys=%v (email present: sensitive scope + membership); text == structuredContent; output schema valid; Mcp-Method/Mcp-Name/MCP-Protocol-Version headers agree", keys(om))

	// Denial through the same session: inaccessible contact is concealed.
	res, err = sess.cs.CallTool(ctx(t), &mcp.CallToolParams{Name: "contacts_get", Arguments: map[string]any{"contactId": contactB}})
	if err != nil || !res.IsError || res.StructuredContent != nil || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, `"contact_not_found"`) {
		t.Fatal("foreign-tenant contact was not concealed")
	}
	milestone(t, "7 foreign-tenant contact -> isError=true contact_not_found, no structuredContent")
	milestone(t, "8 journey complete in %s; callback listener closed", time.Since(start).Round(time.Millisecond))
}

func normalize(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func validate(t *testing.T, name string, v any) {
	t.Helper()
	raw, err := contracts.Schema(contracts.MCP(), name)
	if err != nil {
		t.Fatal(err)
	}
	var sch jsonschema.Schema
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, &sch); err != nil {
		t.Fatal(err)
	}
	r, err := sch.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(v); err != nil {
		t.Fatalf("%s: instance invalid", name)
	}
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
