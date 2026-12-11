// Command wslabseed idempotently provisions the WSLAB-P02 identity fixtures
// of the selected local environment: the environment realm, its public
// browser client and audience mapper, three synthetic users, and the
// matching server-owned tenancy and contact rows.
//
// It runs inside the Compose `tester` container (`make seed ENV=<id>`) and
// talks to Keycloak's admin API over the private network with the bootstrap
// service client. Existing objects are verified, never silently rewritten:
// passwords are set only when a user is created, memberships are inserted
// only when absent (a suspended or edited membership is never reinstated),
// and a changed identity binding is reported as an incompatible state.
//
// WSLAB-P03 adds, in the same realm, the public pre-registered MCP client
// wslab-mcp-cli-<env> (Authorization Code + PKCE S256, exact loopback
// redirect, no secret, no other grant, no offline access), its dedicated MCP
// audience mapper, and the two business client scopes, attached to that
// client only as optional scopes. The browser client is not touched.
//
// `-foreign` additionally provisions the identity-only realm of a second
// environment (P02-A09), with its own browser and MCP clients. It has no
// tenancy or contact data.
//
// Nothing secret is printed: no passwords, tokens or admin credentials.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/database"
	"github.com/guiofsaints/wslab/internal/platform/environment"
)

type fixtures struct {
	Tenants []struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	} `json:"tenants"`
	Users       []user `json:"users"`
	Memberships []struct {
		TenantID    string   `json:"tenantId"`
		Username    string   `json:"username"`
		RecordScope string   `json:"recordScope"`
		Actions     []string `json:"actions"`
	} `json:"memberships"`
	// GrantSets are additive action sets applied once per membership and
	// recorded in wslab_tenancy.seed_grant_sets (WSLAB-P04): they reach
	// memberships created by an earlier seed without rewriting them, and a
	// set already applied (then possibly edited on purpose) is not reapplied.
	GrantSets []struct {
		Name   string `json:"name"`
		Grants []struct {
			TenantID string   `json:"tenantId"`
			Username string   `json:"username"`
			Actions  []string `json:"actions"`
		} `json:"grants"`
	} `json:"grantSets"`
	Contacts []struct {
		TenantID    string `json:"tenantId"`
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		Assignee    string `json:"assignee"`
	} `json:"contacts"`
	Foreign struct {
		EnvironmentID string `json:"environmentId"`
		Users         []user `json:"users"`
	} `json:"foreign"`
}

type user struct {
	Username  string `json:"username"`
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

func main() {
	fixturePath := flag.String("fixtures", "database/seeds/p02-fixtures.json", "fixture file")
	foreign := flag.Bool("foreign", false, "also provision the identity-only foreign-environment realm (A09)")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := run(ctx, *fixturePath, *foreign); err != nil {
		fmt.Fprintln(os.Stderr, "seed failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, fixturePath string, foreign bool) error {
	env, err := environment.Load(mustEnv("WSLAB_ENVIRONMENT_FILE"))
	if err != nil {
		return err
	}
	if err := env.Runnable(); err != nil {
		return err
	}
	id := env.Isolation.Identity
	if id.Status != "implemented" {
		return errors.New("environment identity is not implemented")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		return err
	}
	var fx fixtures
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&fx); err != nil {
		return fmt.Errorf("fixtures: %w", err)
	}

	kc, err := newAdmin(ctx)
	if err != nil {
		return err
	}
	pwDir := mustEnv("WSLAB_FIXTURE_PASSWORD_DIR")
	origin := env.Runtime.Entry

	if err := kc.ensureRealm(ctx, id.Realm); err != nil {
		return err
	}
	if err := kc.ensureClient(ctx, id.Realm, id.BrowserClientID, id.APIAudience, origin); err != nil {
		return err
	}
	if err := kc.disableAccountConsole(ctx, id.Realm); err != nil {
		return err
	}
	if err := kc.ensureMCPClient(ctx, id.Realm, id.MCPClientID, id.MCPResource, id.MCPRedirectURI); err != nil {
		return err
	}
	subjects := map[string]string{}
	for _, u := range fx.Users {
		sub, err := kc.ensureUser(ctx, id.Realm, u, pwDir)
		if err != nil {
			return err
		}
		subjects[u.Username] = sub
	}
	fmt.Printf("keycloak: realm %s, client %s (audience %s), %d users ready\n", id.Realm, id.BrowserClientID, id.APIAudience, len(subjects))

	if foreign {
		fe := fx.Foreign.EnvironmentID
		if fe == "" || fe == env.ID {
			return errors.New("foreign environment must differ from the selected environment")
		}
		realm, client, aud := "wslab-"+fe, "wslab-web-"+fe, "wslab-api-"+fe
		if err := kc.ensureRealm(ctx, realm); err != nil {
			return err
		}
		if err := kc.ensureClient(ctx, realm, client, aud, origin); err != nil {
			return err
		}
		if err := kc.disableAccountConsole(ctx, realm); err != nil {
			return err
		}
		// Same canonical MCP resource URL, different issuer, keys and client:
		// the selected environment must still refuse these tokens.
		if err := kc.ensureMCPClient(ctx, realm, "wslab-mcp-cli-"+fe, id.MCPResource, id.MCPRedirectURI); err != nil {
			return err
		}
		for _, u := range fx.Foreign.Users {
			if _, err := kc.ensureUser(ctx, realm, u, pwDir); err != nil {
				return err
			}
		}
		fmt.Printf("keycloak: foreign identity-only realm %s, client %s (audience %s) ready\n", realm, client, aud)
	}
	return seedDatabase(ctx, env, fx, subjects)
}

func mustEnv(name string) string {
	v := os.Getenv(name)
	if v == "" {
		fmt.Fprintln(os.Stderr, "seed failed:", name, "is required")
		os.Exit(2)
	}
	return v
}

// ---- Keycloak admin API ----

type admin struct {
	base  string
	http  *http.Client
	token string
}

func newAdmin(ctx context.Context) (*admin, error) {
	base := strings.TrimRight(mustEnv("WSLAB_KEYCLOAK_ADMIN_URL"), "/")
	secret, err := os.ReadFile(mustEnv("WSLAB_KEYCLOAK_BOOTSTRAP_SECRET_FILE"))
	if err != nil {
		return nil, errors.New("bootstrap client secret not readable")
	}
	a := &admin{base: base, http: &http.Client{Timeout: 15 * time.Second}}
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {mustEnv("WSLAB_KEYCLOAK_BOOTSTRAP_CLIENT_ID")},
		"client_secret": {strings.TrimSpace(string(secret))},
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	// Keycloak may still be starting; retry within a bounded window.
	deadline := time.Now().Add(90 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/realms/master/protocol/openid-connect/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := a.http.Do(req)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && json.Unmarshal(body, &tok) == nil && tok.AccessToken != "" {
				a.token = tok.AccessToken
				return a, nil
			}
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusBadRequest {
				return nil, fmt.Errorf("keycloak admin authentication rejected (status %d)", resp.StatusCode)
			}
		}
		if time.Now().After(deadline) {
			return nil, errors.New("keycloak admin API not reachable within 90s")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

// do sends one admin request. Response bodies are never printed on error,
// since they can echo request content.
func (a *admin) do(ctx context.Context, method, path string, in, out any) (int, http.Header, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+"/admin"+path, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", method, path, errors.Unwrap(err))
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if out != nil && resp.StatusCode/100 == 2 && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			return resp.StatusCode, resp.Header, fmt.Errorf("%s %s: decode: %w", method, path, err)
		}
	}
	return resp.StatusCode, resp.Header, nil
}

func (a *admin) ensureRealm(ctx context.Context, realm string) error {
	var got map[string]any
	status, _, err := a.do(ctx, http.MethodGet, "/realms/"+url.PathEscape(realm), nil, &got)
	if err != nil {
		return err
	}
	want := map[string]any{
		"realm":                        realm,
		"enabled":                      true,
		"sslRequired":                  "external",
		"registrationAllowed":          false,
		"resetPasswordAllowed":         false,
		"rememberMe":                   false,
		"loginWithEmailAllowed":        false,
		"duplicateEmailsAllowed":       false,
		"bruteForceProtected":          true,
		"accessTokenLifespan":          float64(300),
		"ssoSessionIdleTimeout":        float64(1800),
		"ssoSessionMaxLifespan":        float64(36000),
		"revokeRefreshToken":           true,
		"refreshTokenMaxReuse":         float64(0),
		"defaultSignatureAlgorithm":    "RS256",
		"organizationsEnabled":         false,
		"adminEventsEnabled":           false,
		"eventsEnabled":                false,
		"verifiableCredentialsEnabled": false,
	}
	switch status {
	case http.StatusNotFound:
		if s, _, err := a.do(ctx, http.MethodPost, "/realms", want, nil); err != nil || s != http.StatusCreated {
			return fmt.Errorf("create realm %s: status %d %v", realm, s, err)
		}
		fmt.Printf("keycloak: created realm %s\n", realm)
		return nil
	case http.StatusOK:
		return compare("realm "+realm, got, want)
	default:
		return fmt.Errorf("read realm %s: status %d", realm, status)
	}
}

const audienceMapper = "wslab-api-audience"

func (a *admin) ensureClient(ctx context.Context, realm, clientID, audience, origin string) error {
	want := map[string]any{
		"clientId":                  clientID,
		"enabled":                   true,
		"protocol":                  "openid-connect",
		"publicClient":              true,
		"standardFlowEnabled":       true,
		"implicitFlowEnabled":       false,
		"directAccessGrantsEnabled": false,
		"serviceAccountsEnabled":    false,
		"frontchannelLogout":        true,
		"redirectUris":              []any{origin + environment.LoginCallbackPath},
		"webOrigins":                []any{origin},
		"attributes": map[string]any{
			"pkce.code.challenge.method":                "S256",
			"post.logout.redirect.uris":                 origin + environment.PostLogoutPath,
			"oauth2.device.authorization.grant.enabled": "false",
			"oidc.ciba.grant.enabled":                   "false",
		},
	}
	mapper := map[string]any{
		"name":           audienceMapper,
		"protocol":       "openid-connect",
		"protocolMapper": "oidc-audience-mapper",
		"config": map[string]any{
			"included.custom.audience":  audience,
			"access.token.claim":        "true",
			"id.token.claim":            "false",
			"introspection.token.claim": "true",
		},
	}
	path := "/realms/" + url.PathEscape(realm) + "/clients"
	var found []map[string]any
	if s, _, err := a.do(ctx, http.MethodGet, path+"?clientId="+url.QueryEscape(clientID), nil, &found); err != nil || s != http.StatusOK {
		return fmt.Errorf("list clients: status %d %v", s, err)
	}
	if len(found) == 0 {
		create := maps(want)
		create["protocolMappers"] = []any{mapper}
		if s, _, err := a.do(ctx, http.MethodPost, path, create, nil); err != nil || s != http.StatusCreated {
			return fmt.Errorf("create client %s: status %d %v", clientID, s, err)
		}
		fmt.Printf("keycloak: created client %s in %s\n", clientID, realm)
		return nil
	}
	got := found[0]
	if err := compare("client "+clientID, got, want); err != nil {
		return err
	}
	mappers, _ := got["protocolMappers"].([]any)
	for _, m := range mappers {
		mm, _ := m.(map[string]any)
		if mm["name"] == audienceMapper {
			return compare("client "+clientID+" audience mapper", mm, mapper)
		}
	}
	return fmt.Errorf("incompatible state: client %s exists without the %s mapper", clientID, audienceMapper)
}

// Business OAuth scopes of the MCP client (WSLAB-P03). They bound what the
// client may request; database memberships still decide every permission.
var mcpScopes = []string{"contacts:read", "contacts:read-sensitive", "followups:request", "executions:read"}

// additiveMCPScopes (WSLAB-P04) are attached as optional scopes to an MCP
// client created by an earlier seed; every other client property is still
// verified, never rewritten. followups:approve is never an MCP scope.
var additiveMCPScopes = []string{"followups:request", "executions:read"}

const mcpAudienceMapper = "wslab-mcp-audience"

// ensureScope creates or verifies a realm client scope that is emitted in
// the access token's scope claim and is never a realm default.
func (a *admin) ensureScope(ctx context.Context, realm, name string) (string, error) {
	path := "/realms/" + url.PathEscape(realm) + "/client-scopes"
	want := map[string]any{
		"name":     name,
		"protocol": "openid-connect",
		"attributes": map[string]any{
			"include.in.token.scope":    "true",
			"display.on.consent.screen": "false",
		},
	}
	find := func() (map[string]any, error) {
		var all []map[string]any
		if s, _, err := a.do(ctx, http.MethodGet, path, nil, &all); err != nil || s != http.StatusOK {
			return nil, fmt.Errorf("list client scopes: status %d %v", s, err)
		}
		for _, cs := range all {
			if cs["name"] == name {
				return cs, nil
			}
		}
		return nil, nil
	}
	got, err := find()
	if err != nil {
		return "", err
	}
	if got == nil {
		create := maps(want)
		create["description"] = "WSLAB MCP business scope (bounds the client; grants no permission)"
		if s, _, err := a.do(ctx, http.MethodPost, path, create, nil); err != nil || s != http.StatusCreated {
			return "", fmt.Errorf("create client scope %s: status %d %v", name, s, err)
		}
		fmt.Printf("keycloak: created client scope %s in %s\n", name, realm)
		if got, err = find(); err != nil || got == nil {
			return "", fmt.Errorf("client scope %s not readable after creation", name)
		}
	} else if err := compare("client scope "+name, got, want); err != nil {
		return "", err
	}
	// Never a realm default: browser and other clients must not gain it.
	for _, kind := range []string{"default-default-client-scopes", "default-optional-client-scopes"} {
		var defaults []map[string]any
		if s, _, err := a.do(ctx, http.MethodGet, "/realms/"+url.PathEscape(realm)+"/"+kind, nil, &defaults); err != nil || s != http.StatusOK {
			return "", fmt.Errorf("list %s: status %d %v", kind, s, err)
		}
		for _, d := range defaults {
			if d["name"] == name {
				return "", fmt.Errorf("incompatible state: client scope %s is a realm %s entry", name, kind)
			}
		}
	}
	id, _ := got["id"].(string)
	return id, nil
}

// ensureMCPClient creates or verifies the public MCP client: Authorization
// Code with enforced PKCE S256, the exact loopback redirect, no secret, no
// implicit/password/service-account/device/CIBA grant, no web origins, the
// dedicated MCP audience mapper, the business scopes as optional scopes and
// no offline_access. An existing client is verified, never rewritten.
func (a *admin) ensureMCPClient(ctx context.Context, realm, clientID, resource, redirect string) error {
	scopeIDs := map[string]string{}
	for _, name := range mcpScopes {
		id, err := a.ensureScope(ctx, realm, name)
		if err != nil {
			return err
		}
		scopeIDs[name] = id
	}
	want := map[string]any{
		"clientId":                  clientID,
		"enabled":                   true,
		"protocol":                  "openid-connect",
		"publicClient":              true,
		"bearerOnly":                false,
		"consentRequired":           false,
		"standardFlowEnabled":       true,
		"implicitFlowEnabled":       false,
		"directAccessGrantsEnabled": false,
		"serviceAccountsEnabled":    false,
		"redirectUris":              []any{redirect},
		"webOrigins":                []any{},
		"attributes": map[string]any{
			"pkce.code.challenge.method":                "S256",
			"oauth2.device.authorization.grant.enabled": "false",
			"oidc.ciba.grant.enabled":                   "false",
			"standard.token.exchange.enabled":           "false",
		},
	}
	mapper := map[string]any{
		"name":           mcpAudienceMapper,
		"protocol":       "openid-connect",
		"protocolMapper": "oidc-audience-mapper",
		"config": map[string]any{
			"included.custom.audience":  resource,
			"access.token.claim":        "true",
			"id.token.claim":            "false",
			"introspection.token.claim": "true",
		},
	}
	path := "/realms/" + url.PathEscape(realm) + "/clients"
	var found []map[string]any
	if s, _, err := a.do(ctx, http.MethodGet, path+"?clientId="+url.QueryEscape(clientID), nil, &found); err != nil || s != http.StatusOK {
		return fmt.Errorf("list clients: status %d %v", s, err)
	}
	created := false
	if len(found) == 0 {
		create := maps(want)
		create["protocolMappers"] = []any{mapper}
		if s, _, err := a.do(ctx, http.MethodPost, path, create, nil); err != nil || s != http.StatusCreated {
			return fmt.Errorf("create client %s: status %d %v", clientID, s, err)
		}
		fmt.Printf("keycloak: created MCP client %s in %s\n", clientID, realm)
		created = true
		if s, _, err := a.do(ctx, http.MethodGet, path+"?clientId="+url.QueryEscape(clientID), nil, &found); err != nil || s != http.StatusOK || len(found) != 1 {
			return fmt.Errorf("read back client %s: status %d %v", clientID, s, err)
		}
	}
	got := found[0]
	if err := compare("client "+clientID, got, want); err != nil {
		return err
	}
	if _, has := got["secret"]; has && got["publicClient"] != true {
		return fmt.Errorf("incompatible state: client %s has a secret", clientID)
	}
	var mm map[string]any
	mappers, _ := got["protocolMappers"].([]any)
	for _, m := range mappers {
		if x, _ := m.(map[string]any); x["name"] == mcpAudienceMapper {
			mm = x
		}
	}
	if mm == nil {
		return fmt.Errorf("incompatible state: client %s exists without the %s mapper", clientID, mcpAudienceMapper)
	}
	if err := compare("client "+clientID+" audience mapper", mm, mapper); err != nil {
		return err
	}
	uuid, _ := got["id"].(string)
	cpath := path + "/" + url.PathEscape(uuid)
	list := func(kind string) (map[string]string, error) {
		var scopes []map[string]any
		if s, _, err := a.do(ctx, http.MethodGet, cpath+"/"+kind, nil, &scopes); err != nil || s != http.StatusOK {
			return nil, fmt.Errorf("list %s of %s: status %d %v", kind, clientID, s, err)
		}
		out := map[string]string{}
		for _, sc := range scopes {
			n, _ := sc["name"].(string)
			id, _ := sc["id"].(string)
			out[n] = id
		}
		return out, nil
	}
	optional, err := list("optional-client-scopes")
	if err != nil {
		return err
	}
	if created {
		// New client only: attach the business scopes as optional scopes and
		// detach Keycloak's default offline_access optional scope.
		for _, name := range mcpScopes {
			if _, ok := optional[name]; !ok {
				if s, _, err := a.do(ctx, http.MethodPut, cpath+"/optional-client-scopes/"+url.PathEscape(scopeIDs[name]), nil, nil); err != nil || s != http.StatusNoContent {
					return fmt.Errorf("attach optional scope %s to %s: status %d %v", name, clientID, s, err)
				}
			}
		}
		if id, ok := optional["offline_access"]; ok {
			if s, _, err := a.do(ctx, http.MethodDelete, cpath+"/optional-client-scopes/"+url.PathEscape(id), nil, nil); err != nil || s != http.StatusNoContent {
				return fmt.Errorf("detach offline_access from %s: status %d %v", clientID, s, err)
			}
		}
		if optional, err = list("optional-client-scopes"); err != nil {
			return err
		}
	}
	if !created {
		added := false
		for _, name := range additiveMCPScopes {
			if _, ok := optional[name]; !ok {
				if s, _, err := a.do(ctx, http.MethodPut, cpath+"/optional-client-scopes/"+url.PathEscape(scopeIDs[name]), nil, nil); err != nil || s != http.StatusNoContent {
					return fmt.Errorf("attach optional scope %s to %s: status %d %v", name, clientID, s, err)
				}
				fmt.Printf("keycloak: attached optional scope %s to existing MCP client %s\n", name, clientID)
				added = true
			}
		}
		if added {
			if optional, err = list("optional-client-scopes"); err != nil {
				return err
			}
		}
	}
	defaults, err := list("default-client-scopes")
	if err != nil {
		return err
	}
	for _, name := range mcpScopes {
		if _, ok := optional[name]; !ok {
			return fmt.Errorf("incompatible state: client %s lacks optional scope %s", clientID, name)
		}
		if _, ok := defaults[name]; ok {
			return fmt.Errorf("incompatible state: %s is a default scope of %s (must be optional)", name, clientID)
		}
	}
	_, offOpt := optional["offline_access"]
	_, offDef := defaults["offline_access"]
	if offOpt || offDef {
		return fmt.Errorf("incompatible state: client %s allows offline_access", clientID)
	}
	// Redacted, non-secret read-back for evidence.
	fmt.Printf("keycloak: MCP client %s in %s verified: public=true pkce=S256 redirect=%s standardFlow=true implicit=false password=false serviceAccount=false device=false ciba=false audience=%s optionalScopes=%v offlineAccess=false\n",
		clientID, realm, redirect, resource, mcpScopes)
	return nil
}

// disableAccountConsole turns off Keycloak's self-service account clients:
// fixture users must not change their own credentials or profile outside
// the seed, and the foundation publishes no account UI.
func (a *admin) disableAccountConsole(ctx context.Context, realm string) error {
	path := "/realms/" + url.PathEscape(realm) + "/clients"
	for _, clientID := range []string{"account-console", "account"} {
		var found []map[string]any
		if s, _, err := a.do(ctx, http.MethodGet, path+"?clientId="+clientID, nil, &found); err != nil || s != http.StatusOK {
			return fmt.Errorf("list clients: status %d %v", s, err)
		}
		if len(found) != 1 || found[0]["enabled"] == false {
			continue
		}
		c := found[0]
		c["enabled"] = false
		id, _ := c["id"].(string)
		if s, _, err := a.do(ctx, http.MethodPut, path+"/"+url.PathEscape(id), c, nil); err != nil || s != http.StatusNoContent {
			return fmt.Errorf("disable %s in %s: status %d %v", clientID, realm, s, err)
		}
		fmt.Printf("keycloak: disabled self-service client %s in %s\n", clientID, realm)
	}
	return nil
}

func maps(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// compare checks that every wanted key has the wanted value in got (nested
// maps compared key by key). Extra keys in got are Keycloak defaults.
func compare(what string, got, want map[string]any) error {
	for k, w := range want {
		g, ok := got[k]
		if wm, isMap := w.(map[string]any); isMap {
			gm, _ := g.(map[string]any)
			if err := compare(what+"."+k, gm, wm); err != nil {
				return err
			}
			continue
		}
		if !ok || !reflect.DeepEqual(g, w) {
			return fmt.Errorf("incompatible state: %s.%s is %v, want %v (fix manually or recreate the environment)", what, k, g, w)
		}
	}
	return nil
}

func (a *admin) ensureUser(ctx context.Context, realm string, u user, pwDir string) (string, error) {
	path := "/realms/" + url.PathEscape(realm) + "/users"
	var found []map[string]any
	if s, _, err := a.do(ctx, http.MethodGet, path+"?exact=true&username="+url.QueryEscape(u.Username), nil, &found); err != nil || s != http.StatusOK {
		return "", fmt.Errorf("find user %s: status %d %v", u.Username, s, err)
	}
	pwFile := filepath.Join(pwDir, u.Username)
	pw, pwErr := os.ReadFile(pwFile)
	if len(found) == 0 {
		if pwErr != nil || len(strings.TrimSpace(string(pw))) < 16 {
			return "", fmt.Errorf("fixture password for %s missing under the private fixture directory (run `make up` to generate it)", u.Username)
		}
		rep := map[string]any{
			"username": u.Username, "email": u.Email, "firstName": u.FirstName, "lastName": u.LastName,
			"enabled": true, "emailVerified": true, "requiredActions": []any{},
			"credentials": []any{map[string]any{"type": "password", "value": strings.TrimSpace(string(pw)), "temporary": false}},
		}
		s, hdr, err := a.do(ctx, http.MethodPost, path, rep, nil)
		if err != nil || s != http.StatusCreated {
			return "", fmt.Errorf("create user %s: status %d %v", u.Username, s, err)
		}
		loc := hdr.Get("Location")
		sub := loc[strings.LastIndex(loc, "/")+1:]
		if sub == "" {
			return "", fmt.Errorf("create user %s: no subject returned", u.Username)
		}
		fmt.Printf("keycloak: created user %s in %s\n", u.Username, realm)
		return sub, nil
	}
	if pwErr != nil {
		return "", fmt.Errorf("incompatible state: user %s exists in %s but its private fixture password is missing; the password is never reset automatically", u.Username, realm)
	}
	got := found[0]
	if got["enabled"] != true || got["email"] != u.Email {
		return "", fmt.Errorf("incompatible state: user %s in %s is disabled or its email changed", u.Username, realm)
	}
	sub, _ := got["id"].(string)
	if sub == "" {
		return "", fmt.Errorf("user %s has no id", u.Username)
	}
	return sub, nil
}

// ---- Application database ----

func seedDatabase(ctx context.Context, env *environment.Record, fx fixtures, subjects map[string]string) error {
	// The cloud seed (ops/gcp/env-seed.sh) reaches the environment's
	// database through a loopback port-forward on another port.
	port := 5432
	if v := os.Getenv("WSLAB_TEST_DB_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("WSLAB_TEST_DB_PORT %q is not a port", v)
		}
		port = p
	}
	conn := database.ConnConfig{
		Host: mustEnv("WSLAB_TEST_DB_HOST"), Port: port, Database: env.Isolation.Database.Name,
		User: mustEnv("WSLAB_TEST_MIGRATOR_USER"), PasswordFile: mustEnv("WSLAB_TEST_MIGRATOR_PASSWORD_FILE"),
		StatementTimeout: 10 * time.Second, ConnectTimeout: 3 * time.Second, MaxConns: 2,
	}
	pool, err := database.NewPool(ctx, conn)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Write only into the database owned by the selected environment at the
	// expected schema version.
	expected, err := migrations.ExpectedVersion()
	if err != nil {
		return err
	}
	rc := &database.ReadinessChecker{Pool: pool, Want: database.Identity{
		EnvironmentID: env.ID, EnvironmentKind: string(env.Kind), RepositoryKey: env.Owner.RepositoryKey,
	}, ExpectedVersion: expected, Timeout: 5 * time.Second}
	if res := rc.Check(ctx); !res.Ready {
		return fmt.Errorf("application database not ready for seeding: %s (run `make up` first)", res.Reason)
	}

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return seedTx(ctx, tx, fx, subjects) })
}

func seedTx(ctx context.Context, tx pgx.Tx, fx fixtures, subjects map[string]string) error {
	var created, verified int
	for _, t := range fx.Tenants {
		tag, err := tx.Exec(ctx, `INSERT INTO wslab_tenancy.tenants (tenant_id, display_name) VALUES ($1, $2) ON CONFLICT (tenant_id) DO NOTHING`, t.ID, t.DisplayName)
		if err != nil {
			return fmt.Errorf("tenant %s: %w", t.ID, sanitize(err))
		}
		created += int(tag.RowsAffected())
	}
	for _, m := range fx.Memberships {
		sub := subjects[m.Username]
		if sub == "" {
			return fmt.Errorf("membership for unknown user %s", m.Username)
		}
		tag, err := tx.Exec(ctx, `INSERT INTO wslab_tenancy.memberships (tenant_id, subject_id, status, record_scope)
			VALUES ($1, $2, 'active', $3) ON CONFLICT (tenant_id, subject_id) DO NOTHING`, m.TenantID, sub, m.RecordScope)
		if err != nil {
			return fmt.Errorf("membership %s/%s: %w", m.TenantID, m.Username, sanitize(err))
		}
		if tag.RowsAffected() == 1 {
			// Actions are granted only with a new membership; an existing
			// membership (possibly edited or suspended on purpose) is kept.
			for _, act := range m.Actions {
				if _, err := tx.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions (tenant_id, subject_id, action) VALUES ($1, $2, $3)`, m.TenantID, sub, act); err != nil {
					return fmt.Errorf("membership action %s: %w", act, sanitize(err))
				}
			}
			created++
			continue
		}
		var status, scope string
		var acts []string
		err = tx.QueryRow(ctx, `SELECT m.status, m.record_scope,
			coalesce(array_agg(a.action ORDER BY a.action) FILTER (WHERE a.action IS NOT NULL), '{}')
			FROM wslab_tenancy.memberships m LEFT JOIN wslab_tenancy.membership_actions a USING (tenant_id, subject_id)
			WHERE m.tenant_id = $1 AND m.subject_id = $2 GROUP BY m.status, m.record_scope`, m.TenantID, sub).Scan(&status, &scope, &acts)
		if err != nil {
			return fmt.Errorf("membership %s/%s: %w", m.TenantID, m.Username, sanitize(err))
		}
		want := slices.Clone(m.Actions)
		slices.Sort(want)
		// After a grant set the membership also holds its additive actions.
		withGrants := slices.Clone(m.Actions)
		for _, gs := range fx.GrantSets {
			for _, g := range gs.Grants {
				if g.TenantID == m.TenantID && g.Username == m.Username {
					withGrants = append(withGrants, g.Actions...)
				}
			}
		}
		slices.Sort(withGrants)
		withGrants = slices.Compact(withGrants)
		if status != "active" || scope != m.RecordScope || (!slices.Equal(acts, want) && !slices.Equal(acts, withGrants)) {
			fmt.Printf("warning: membership %s/%s differs from the fixture (status=%s scope=%s actions=%v); kept as is\n", m.TenantID, m.Username, status, scope, acts)
		}
		verified++
	}
	for _, gs := range fx.GrantSets {
		for _, g := range gs.Grants {
			sub := subjects[g.Username]
			if sub == "" {
				return fmt.Errorf("grant set %s for unknown user %s", gs.Name, g.Username)
			}
			tag, err := tx.Exec(ctx, `INSERT INTO wslab_tenancy.seed_grant_sets (tenant_id, subject_id, grant_set)
				VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, g.TenantID, sub, gs.Name)
			if err != nil {
				return fmt.Errorf("grant set %s %s/%s: %w", gs.Name, g.TenantID, g.Username, sanitize(err))
			}
			if tag.RowsAffected() == 0 {
				verified++
				continue
			}
			for _, act := range g.Actions {
				if _, err := tx.Exec(ctx, `INSERT INTO wslab_tenancy.membership_actions (tenant_id, subject_id, action)
					VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, g.TenantID, sub, act); err != nil {
					return fmt.Errorf("grant set %s action %s: %w", gs.Name, act, sanitize(err))
				}
			}
			fmt.Printf("database: grant set %s applied to %s/%s: %v\n", gs.Name, g.TenantID, g.Username, g.Actions)
			created++
		}
	}
	for _, c := range fx.Contacts {
		sub := subjects[c.Assignee]
		tag, err := tx.Exec(ctx, `INSERT INTO wslab_customer_service.contacts (tenant_id, contact_id, display_name, email, assigned_subject_id)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (tenant_id, contact_id) DO NOTHING`, c.TenantID, c.ID, c.DisplayName, c.Email, sub)
		if err != nil {
			return fmt.Errorf("contact %s: %w", c.ID, sanitize(err))
		}
		if tag.RowsAffected() == 1 {
			created++
			continue
		}
		var tenant, assignee string
		if err := tx.QueryRow(ctx, `SELECT tenant_id::text, assigned_subject_id FROM wslab_customer_service.contacts WHERE contact_id = $1`, c.ID).Scan(&tenant, &assignee); err != nil {
			return fmt.Errorf("contact %s: %w", c.ID, sanitize(err))
		}
		if tenant != c.TenantID || assignee != sub {
			return fmt.Errorf("incompatible state: contact %s is bound to a different tenant or subject than the current identity fixtures", c.ID)
		}
		verified++
	}
	fmt.Printf("database: %d rows created, %d existing rows verified\n", created, verified)
	return nil
}

// sanitize drops driver detail that could echo parameter values.
func sanitize(err error) error {
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return fmt.Errorf("sqlstate %s", pgErr.SQLState())
	}
	return errors.New("database error")
}
