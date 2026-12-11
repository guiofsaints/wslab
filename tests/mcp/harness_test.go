//go:build mcp

// Package mcplive is the WSLAB-P03 real MCP client suite. It runs on the
// host against the selected environment's trusted entry
// (https://localhost:8443) with the official MCP Go SDK client, completes
// OAuth Authorization Code + PKCE S256 in a real browser (Playwright, the
// existing login fixtures) and a loopback callback on 127.0.0.1:8765, and
// asserts the MCP negative/parity matrix.
//
// Topology: this test process, the browser and the callback listener all run
// on the same host, so `localhost:8443` (the published entry) and
// `127.0.0.1:8765` (the callback) are the same addresses for all three.
//
// Tokens, codes, PKCE verifiers, state values, passwords and callback query
// strings stay in this process's memory (the browser returns an intercepted
// redirect through a private pipe). Only allowlisted milestones are logged.
package mcplive

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

const (
	protocolVersion = "2026-07-28"
	tenantA         = "0a000000-0000-4000-8000-00000000000a"
	tenantB         = "0b000000-0000-4000-8000-00000000000b"
	contactAViewer  = "c0a00001-0000-4000-8000-000000000001"
	contactAOther   = "c0a00002-0000-4000-8000-000000000002"
	contactB        = "c0b00001-0000-4000-8000-000000000001"
	contactAbsent   = "c0a0ffff-0000-4000-8000-00000000ffff"
	scopeRead       = "contacts:read"
	scopeSensitive  = "contacts:read-sensitive"
)

// foreignEnv is the second environment whose genuine tokens the selected
// one must refuse. Locally it is the identity-only realm `local-foreign` on
// the same entry (`make seed SEED_FOREIGN=1`); against a cloud environment
// (WSLAB-P08, ops/gcp/remote-journeys.sh) it is another running
// environment on its own host, named by WSLAB_FOREIGN_ENV.
var foreignEnv = envOr("WSLAB_FOREIGN_ENV", "local-foreign")

// cloudPostgres is the application database pod of a cloud environment
// (the wslab-postgres StatefulSet of the rendered stack).
const cloudPostgres = "wslab-postgres-0"

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type stack struct {
	entry, envID, pwDir, otelFile, project, out string
	ca                                          *x509.CertPool
	caFile                                      string
	id                                          environment.Identity
	// The foreign environment's public entry, the fixture user signed in
	// there and that user's password directory (defaults: this entry,
	// foreign-operator, this environment's fixtures).
	foreignEntry, foreignPersona, foreignPwDir string
}

var (
	loadOnce sync.Once
	loaded   stack
	loadErr  error
)

func load(t *testing.T) stack {
	t.Helper()
	if os.Getenv("WSLAB_ENTRY_URL") == "" {
		t.Skip("WSLAB_ENTRY_URL not set: run through `make test-mcp ENV=<id>`")
	}
	loadOnce.Do(func() {
		s := stack{
			entry:    strings.TrimRight(os.Getenv("WSLAB_ENTRY_URL"), "/"),
			envID:    os.Getenv("WSLAB_ENV_ID"),
			pwDir:    os.Getenv("WSLAB_FIXTURE_PASSWORD_DIR"),
			otelFile: os.Getenv("WSLAB_OTEL_FILE"),
			project:  os.Getenv("WSLAB_COMPOSE_PROJECT"),
			out:      os.Getenv("WSLAB_MCP_OUT"),
			caFile:   os.Getenv("WSLAB_CA_FILE"),
		}
		s.foreignEntry = strings.TrimRight(envOr("WSLAB_FOREIGN_ENTRY_URL", s.entry), "/")
		s.foreignPersona = envOr("WSLAB_FOREIGN_PERSONA", "foreign-operator")
		s.foreignPwDir = envOr("WSLAB_FOREIGN_PASSWORD_DIR", s.pwDir)
		// A cloud entry serves a publicly trusted certificate: without
		// WSLAB_CA_FILE the system roots are the only trust (never none).
		if s.caFile == "" {
			pool, err := x509.SystemCertPool()
			if err != nil {
				loadErr = err
				return
			}
			s.ca = pool
		} else {
			pem, err := os.ReadFile(s.caFile)
			if err != nil {
				loadErr = err
				return
			}
			s.ca = x509.NewCertPool()
			if !s.ca.AppendCertsFromPEM(pem) {
				loadErr = errors.New("CA file has no certificates")
				return
			}
		}
		rec, err := environment.Load(os.Getenv("WSLAB_ENV_FILE"))
		if err != nil {
			loadErr = err
			return
		}
		s.id = rec.Isolation.Identity
		if s.id.MCPResource != s.entry+"/mcp" || s.id.MCPClientID != "wslab-mcp-cli-"+s.envID {
			loadErr = fmt.Errorf("environment record MCP identity does not match the selected entry/environment")
			return
		}
		loaded = s
	})
	if loadErr != nil {
		t.Fatalf("load: %v", loadErr)
	}
	return loaded
}

// client trusts exactly the project CA, never uses a proxy (loopback entry)
// and never follows redirects. wrap optionally decorates its transport.
func (s stack) client(wrap func(http.RoundTripper) http.RoundTripper) *http.Client {
	var rt http.RoundTripper = &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: s.ca, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2: true,
		Proxy:             nil,
	}
	if wrap != nil {
		rt = wrap(rt)
	}
	return &http.Client{
		Timeout:       15 * time.Second,
		Transport:     rt,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (s stack) issuer(env string) string {
	if env == foreignEnv {
		return s.foreignEntry + "/auth/realms/wslab-" + env
	}
	return s.entry + "/auth/realms/wslab-" + env
}

// resource is the MCP resource a grant's tokens are requested for: the
// MCP endpoint of the environment that issues them.
func (s stack) resource(env string) string {
	if env == foreignEnv {
		return s.foreignEntry + "/mcp"
	}
	return s.id.MCPResource
}

// passwords is the fixture password directory of a grant's user.
func (s stack) passwords(env string) string {
	if env == foreignEnv {
		return s.foreignPwDir
	}
	return s.pwDir
}

// ---------------------------------------------------------------- milestones

// Sanitized, allowlisted milestones: composed only from constants, statuses,
// booleans and public identifiers. Written to WSLAB_MCP_OUT/milestones.txt.
var (
	milestoneMu sync.Mutex
	milestones  []string
)

func milestone(t *testing.T, format string, args ...any) {
	t.Helper()
	line := fmt.Sprintf("%s %s: %s", time.Now().UTC().Format(time.RFC3339), t.Name(), fmt.Sprintf(format, args...))
	milestoneMu.Lock()
	milestones = append(milestones, line)
	milestoneMu.Unlock()
	t.Log(line)
}

// secrets are credential values seen during the run, kept in memory only so
// the final leak scan can prove they were never written anywhere.
var (
	secretMu sync.Mutex
	secrets  []string
)

func remember(vals ...string) {
	secretMu.Lock()
	defer secretMu.Unlock()
	for _, v := range vals {
		if len(v) >= 16 {
			secrets = append(secrets, v)
		}
	}
}

// runStart and otelOffset bound the leak scan to what this run produced.
var (
	runStart   time.Time
	otelOffset int64
)

func TestMain(m *testing.M) {
	runStart = time.Now().Add(-time.Second)
	if fi, err := os.Stat(os.Getenv("WSLAB_OTEL_FILE")); err == nil {
		otelOffset = fi.Size()
	}
	rc := m.Run()
	if out := os.Getenv("WSLAB_MCP_OUT"); out != "" && len(milestones) > 0 {
		// F03: a milestone file that was not written fails the run.
		if err := os.WriteFile(filepath.Join(out, "milestones.txt"), []byte(strings.Join(milestones, "\n")+"\n"), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "milestones: %v\n", err)
			rc = max(rc, 1)
		}
	}
	os.Exit(rc)
}

// ---------------------------------------------------------------- browser

// browser drives the real Keycloak login page through tests/e2e/mcp-browser-login.mjs.
// With intercept, the redirect to `until` is answered inside the browser and
// its URL comes back through a private pipe (fd 3), never stdout. Windows
// cannot pass an extra descriptor to a child (os/exec ExtraFiles), so there
// the helper writes the URL to a new file in the test's own temporary
// directory instead (WSLAB_BROWSER_CAPTURE_FILE), which is read and removed.
func (s stack) browser(t *testing.T, authURL, persona, pwDir, until string, intercept bool) string {
	t.Helper()
	paceLogin()
	req, _ := json.Marshal(map[string]any{"url": authURL, "persona": persona, "until": until, "intercept": intercept})
	cmd := exec.Command("node", "mcp-browser-login.mjs")
	cmd.Dir = filepath.Join("..", "e2e")
	cmd.Env = append(os.Environ(), "WSLAB_FIXTURE_PASSWORD_DIR="+pwDir)
	cmd.Stdin = bytes.NewReader(req)
	var outBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &outBuf
	var captured []byte
	if runtime.GOOS == "windows" {
		capture := filepath.Join(t.TempDir(), "redirect")
		cmd.Env = append(cmd.Env, "WSLAB_BROWSER_CAPTURE_FILE="+capture)
		if err := cmd.Start(); err != nil {
			t.Fatalf("browser helper: %v", err)
		}
		err := cmd.Wait()
		t.Logf("browser (%s): %s", persona, strings.TrimSpace(outBuf.String()))
		if err != nil {
			t.Fatalf("browser login for %s did not reach the redirect: %v", persona, err)
		}
		captured, _ = os.ReadFile(capture) // absent without intercept
		_ = os.Remove(capture)
		return strings.TrimSpace(string(captured))
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.ExtraFiles = []*os.File{pw}
	if err := cmd.Start(); err != nil {
		t.Fatalf("browser helper: %v", err)
	}
	_ = pw.Close() // the child holds its own copy
	captured, _ = io.ReadAll(pr)
	_ = pr.Close()
	err = cmd.Wait()
	t.Logf("browser (%s): %s", persona, strings.TrimSpace(outBuf.String()))
	if err != nil {
		t.Fatalf("browser login for %s did not reach the redirect: %v", persona, err)
	}
	return strings.TrimSpace(string(captured))
}

// lastLogin paces browser logins: the study edge bans a client IP that sends
// more than 30 login or token requests a minute (infra/gcp/study/edge.tf,
// priority 1000), so a remote run from one operator IP keeps at least
// WSLAB_LOGIN_INTERVAL_MS between logins (ops/gcp/remote-journeys.sh sets it).
var (
	loginMu   sync.Mutex
	lastLogin time.Time
)

func paceLogin() {
	loginMu.Lock()
	defer loginMu.Unlock()
	ms, _ := strconv.Atoi(os.Getenv("WSLAB_LOGIN_INTERVAL_MS"))
	if wait := time.Until(lastLogin.Add(time.Duration(ms) * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	lastLogin = time.Now()
}

// ---------------------------------------------------------------- callback

// callback is the loopback redirect listener: 127.0.0.1 only, opened for one
// authorization and closed afterwards. A port collision stops the test
// clearly; an unknown listener is never killed.
type callback struct {
	srv  *http.Server
	got  chan url.Values
	done chan struct{}
}

func (s stack) listenCallback(t *testing.T) *callback {
	t.Helper()
	u, err := url.Parse(s.id.MCPRedirectURI)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatalf("redirect URI is not a 127.0.0.1 loopback URI")
	}
	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		t.Fatalf("callback port %s is in use (%v): stop that listener; it is not killed by this test", u.Host, err)
	}
	cb := &callback{got: make(chan url.Values, 1), done: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc(u.Path, func(w http.ResponseWriter, r *http.Request) {
		select {
		case cb.got <- r.URL.Query():
		default:
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, "WSLAB MCP authorization response received. You can close this window.\n")
	})
	cb.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = cb.srv.Serve(ln); close(cb.done) }()
	return cb
}

func (cb *callback) wait(t *testing.T) url.Values {
	t.Helper()
	select {
	case q := <-cb.got:
		return q
	case <-time.After(30 * time.Second):
		t.Fatal("no authorization response on the loopback callback")
		return nil
	}
}

func (cb *callback) close() {
	_ = cb.srv.Close()
	<-cb.done
}

// ---------------------------------------------------------------- manual OAuth

// pkce returns a fresh verifier and its S256 challenge.
func pkce() (verifier, challenge string) {
	verifier = rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

type grant struct {
	env, clientID, redirect, persona string
	scopes                           []string
	// openid adds the OIDC scope (the web client's normal request).
	openid bool
	// fragment returns the response in the URL fragment, as the web client
	// does, so the authorization code never reaches the web server.
	fragment bool
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	ID      string `json:"id_token"`
	Scope   string `json:"scope"`
}

// authURL builds an authorization request for g. challenge="" omits PKCE.
func (s stack) authURL(g grant, state, challenge string, resource bool) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {g.clientID},
		"redirect_uri":  {g.redirect},
		"state":         {state},
	}
	scopes := g.scopes
	if g.openid {
		scopes = append([]string{"openid"}, scopes...)
	}
	if len(scopes) > 0 {
		q.Set("scope", strings.Join(scopes, " "))
	}
	if challenge != "" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	}
	if resource {
		q.Set("resource", s.resource(g.env))
	}
	if g.fragment {
		q.Set("response_mode", "fragment")
	}
	return s.issuer(g.env) + "/protocol/openid-connect/auth?" + q.Encode()
}

// code runs the real browser authorization for g and returns the
// authorization response parameters.
func (s stack) code(t *testing.T, g grant, state, challenge string, resource bool) url.Values {
	t.Helper()
	au := s.authURL(g, state, challenge, resource)
	if strings.HasPrefix(g.redirect, "http://127.0.0.1") {
		cb := s.listenCallback(t)
		defer cb.close()
		s.browser(t, au, g.persona, s.passwords(g.env), g.redirect, false)
		return cb.wait(t)
	}
	got := s.browser(t, au, g.persona, s.passwords(g.env), g.redirect, true)
	u, err := url.Parse(got)
	if err != nil || got == "" {
		t.Fatal("no intercepted redirect")
	}
	if g.fragment {
		q, _ := url.ParseQuery(u.Fragment)
		return q
	}
	return u.Query()
}

// exchange redeems a code at the realm's token endpoint (public client).
func (s stack) exchange(env string, g grant, code, verifier string, resource bool) (int, tokens, map[string]any) {
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {g.redirect},
		"client_id":    {g.clientID},
	}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	if resource {
		form.Set("resource", s.resource(env))
	}
	resp, err := s.client(nil).PostForm(s.issuer(env)+"/protocol/openid-connect/token", form)
	if err != nil {
		return 0, tokens{}, nil
	}
	defer func() { _ = resp.Body.Close() }() // fully read below
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tk tokens
	var raw map[string]any
	_ = json.Unmarshal(body, &tk)
	_ = json.Unmarshal(body, &raw)
	remember(tk.Access, tk.Refresh, tk.ID)
	return resp.StatusCode, tk, raw
}

// token obtains a real token through the browser with PKCE S256.
func (s stack) token(t *testing.T, g grant, resource bool) tokens {
	t.Helper()
	verifier, challenge := pkce()
	state := rand.Text()
	q := s.code(t, g, state, challenge, resource)
	remember(q.Get("code"), verifier, state)
	if q.Get("state") != state || q.Get("iss") != s.issuer(g.env) || q.Get("code") == "" {
		t.Fatalf("authorization response: state ok=%v iss ok=%v code present=%v error=%q",
			q.Get("state") == state, q.Get("iss") == s.issuer(g.env), q.Get("code") != "", q.Get("error"))
	}
	status, tk, _ := s.exchange(g.env, g, q.Get("code"), verifier, resource)
	if status != http.StatusOK || tk.Access == "" {
		t.Fatalf("token exchange for %s/%s: %d", g.clientID, g.persona, status)
	}
	return tk
}

func (s stack) mcpGrant(persona string, scopes ...string) grant {
	return grant{env: s.envID, clientID: s.id.MCPClientID, redirect: s.id.MCPRedirectURI, persona: persona, scopes: scopes}
}

func (s stack) webGrant(persona string) grant {
	return grant{env: s.envID, clientID: s.id.BrowserClientID, redirect: s.entry + "/login/callback", persona: persona, openid: true, fragment: true}
}

// claims decodes a JWT payload for assertions on public claims only; the
// signature is verified by the server under test (and by identity.Verifier
// where a test needs it).
func claims(t *testing.T, jwt string) map[string]any {
	t.Helper()
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatal("not a JWT")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func audiences(c map[string]any) []string {
	switch a := c["aud"].(type) {
	case string:
		return []string{a}
	case []any:
		out := make([]string, 0, len(a))
		for _, v := range a {
			s, _ := v.(string)
			out = append(out, s)
		}
		return out
	}
	return nil
}

// ---------------------------------------------------------------- raw MCP

// raw sends one JSON-RPC request to /mcp with the profile's headers.
// hdr entries override (empty value deletes) the defaults.
type rawResp struct {
	status int
	header http.Header
	body   []byte
	rpc    struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int             `json:"code"`
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		} `json:"error"`
	}
}

func meta() map[string]any {
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion":    protocolVersion,
		"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "wslab-mcp-probe", "version": "1"},
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	}
}

func (s stack) raw(t *testing.T, method string, token string, body any, hdr map[string]string) rawResp {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		buf, _ := json.Marshal(b)
		rd = bytes.NewReader(buf)
	}
	req, _ := http.NewRequest(method, s.entry+"/mcp", rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocolVersion)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := s.client(nil).Do(req)
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	defer func() { _ = resp.Body.Close() }() // fully read below
	var r rawResp
	r.status, r.header = resp.StatusCode, resp.Header
	r.body, _ = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = json.Unmarshal(r.body, &r.rpc)
	return r
}

func rpc(method string, params map[string]any) map[string]any {
	if params == nil {
		params = map[string]any{}
	}
	if _, ok := params["_meta"]; !ok {
		params["_meta"] = meta()
	}
	return map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
}

func callHeaders(tool string, extra map[string]string) map[string]string {
	h := map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": tool}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

// call invokes contacts_get over raw HTTP and returns the HTTP status, the
// tool error code ("" on success) and the structured content.
func (s stack) call(t *testing.T, token, tenant, contactID string) (int, string, map[string]any) {
	t.Helper()
	h := callHeaders("contacts_get", nil)
	if tenant != "" {
		h["X-Wslab-Tenant"] = tenant
	}
	r := s.raw(t, http.MethodPost, token, rpc("tools/call", map[string]any{"name": "contacts_get", "arguments": map[string]any{"contactId": contactID}}), h)
	if r.status != http.StatusOK || r.rpc.Error != nil {
		return r.status, "", nil
	}
	var res struct {
		IsError    bool              `json:"isError"`
		Content    []json.RawMessage `json:"content"`
		Structured map[string]any    `json:"structuredContent"`
	}
	if err := json.Unmarshal(r.rpc.Result, &res); err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		var c struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(res.Content[0], &c)
		var te struct{ Code, Message string }
		if err := json.Unmarshal([]byte(c.Text), &te); err != nil || te.Code == "" {
			t.Fatalf("tool error is not the safe error object")
		}
		if res.Structured != nil {
			t.Fatal("tool error carries success structuredContent")
		}
		return r.status, te.Code, nil
	}
	return r.status, "", res.Structured
}

// listTools returns the names listed for token/tenant over raw HTTP.
func (s stack) listTools(t *testing.T, token, tenant string) ([]string, rawResp) {
	t.Helper()
	h := map[string]string{"Mcp-Method": "tools/list"}
	if tenant != "" {
		h["X-Wslab-Tenant"] = tenant
	}
	r := s.raw(t, http.MethodPost, token, rpc("tools/list", nil), h)
	if r.status != http.StatusOK || r.rpc.Error != nil {
		return nil, r
	}
	var res struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(r.rpc.Result, &res); err != nil || !bytes.Contains(r.rpc.Result, []byte(`"tools":[`)) {
		t.Fatalf("tools/list result is not a tools array")
	}
	names := []string{}
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	return names, r
}

// apiContact reads a contact through the HTTP API with a real API token.
func (s stack) apiContact(t *testing.T, token, tenant, id string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, s.entry+"/api/v1/contacts/"+id, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if tenant != "" {
		req.Header.Set("X-Wslab-Tenant", tenant)
	}
	resp, err := s.client(nil).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }() // fully read below
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// compose runs the selected environment's compose passthrough.
func compose(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("bash", append([]string{"ops/wslab.sh", "compose"}, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compose %s: %v", args[0], err)
	}
	return string(out)
}

// sql runs a fixed statement on the application database as the superuser
// (test fixture control only): through Compose locally, and in a cloud
// environment (WSLAB_KUBE_NAMESPACE) in its PostgreSQL pod with kubectl,
// whose credentials and target the operator selected (KUBECONFIG).
func sql(t *testing.T, stmt string) string {
	t.Helper()
	psql := []string{"psql", "-U", "postgres", "-d", "wslab_app", "-v", "ON_ERROR_STOP=1", "-qXAtc", stmt}
	ns := os.Getenv("WSLAB_KUBE_NAMESPACE")
	if ns == "" {
		return strings.TrimSpace(compose(t, append([]string{"exec", "-T", "postgres"}, psql...)...))
	}
	cmd := exec.Command(envOr("WSLAB_KUBECTL", "kubectl"), append([]string{"exec", "-n", ns, cloudPostgres, "-c", "postgres", "--"}, psql...)...) //nolint:gosec // fixed statements of this suite
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("kubectl exec psql in %s: %v (%s)", ns, err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out))
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	return c
}
