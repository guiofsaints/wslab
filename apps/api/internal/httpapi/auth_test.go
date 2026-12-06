package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/identity"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

const (
	tenantA, tenantB = "0a000000-0000-4000-8000-00000000000a", "0b000000-0000-4000-8000-00000000000b"
	contactAViewer   = "c0a00001-0000-4000-8000-000000000001"
	contactAOther    = "c0a00002-0000-4000-8000-000000000002"
	contactB         = "c0b00001-0000-4000-8000-000000000001"
	webClient        = "rdv2-web-local-test"
)

// fakeVerifier maps opaque test tokens to outcomes; real JWT validation is
// covered by internal/platform/identity and the live E2E suite.
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, raw string) (identity.Principal, error) {
	switch raw {
	case "tok-op-a", "tok-viewer-a", "tok-op-b", "tok-multi", "tok-none":
		return identity.Principal{Subject: strings.TrimPrefix(raw, "tok-"), ClientID: webClient, Expiry: time.Now().Add(time.Minute)}, nil
	case "tok-unavailable":
		return identity.Principal{}, identity.ErrUnavailable
	}
	return identity.Principal{}, identity.ErrInvalidToken
}

type memberships map[string][]authz.Membership

func (m memberships) ActiveMemberships(_ context.Context, subject string) ([]authz.Membership, error) {
	if subject == "fail" {
		return nil, errors.New("pq: secret sql detail")
	}
	return m[subject], nil
}

type contacts map[string]struct {
	tenant string
	c      domain.Contact
}

func (cs contacts) GetContact(_ context.Context, tenantID, contactID, assignee string) (domain.Contact, bool, error) {
	r, ok := cs[contactID]
	if !ok || r.tenant != tenantID || (assignee != "" && r.c.AssignedSubject != assignee) {
		return domain.Contact{}, false, nil
	}
	return r.c, true, nil
}

func testIdentity() Identity {
	all := []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive}
	ms := memberships{
		"op-a":     {{TenantID: tenantA, Actions: all, RecordScope: authz.ScopeAll}},
		"viewer-a": {{TenantID: tenantA, Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAssigned}},
		"op-b":     {{TenantID: tenantB, Actions: all, RecordScope: authz.ScopeAll}},
		"multi": {
			{TenantID: tenantA, Actions: all, RecordScope: authz.ScopeAll},
			{TenantID: tenantB, Actions: []string{}, RecordScope: authz.ScopeAll},
		},
	}
	cs := contacts{
		contactAViewer: {tenantA, domain.Contact{ID: contactAViewer, DisplayName: "Ada", Email: "ada@tenant-a.test", AssignedSubject: "viewer-a"}},
		contactAOther:  {tenantA, domain.Contact{ID: contactAOther, DisplayName: "Ulysses", Email: "ulysses@tenant-a.test", AssignedSubject: "op-a"}},
		contactB:       {tenantB, domain.Contact{ID: contactB, DisplayName: "Bea", Email: "bea@tenant-b.test", AssignedSubject: "op-b"}},
	}
	authority := authz.Authority{Source: ms}
	return Identity{
		Config: httpgen.AuthConfig{
			EnvironmentId: "local-test", ServerUrl: "https://localhost:8443/auth", Realm: "rdv2-local-test",
			Issuer: "https://localhost:8443/auth/realms/rdv2-local-test", ClientId: webClient, ApiAudience: "rdv2-api-local-test",
		},
		Memberships: authority,
		Contacts:    customerservice.New(authority, cs),
		UpperBounds: map[string][]string{webClient: all},
	}
}

func get(h http.Handler, path string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestAuthConfigIsPublic(t *testing.T) {
	h := newTestRouter(t, readiness.Result{Ready: true})
	rec, body := get(h, "/api/v1/auth/config", nil)
	if rec.Code != 200 || body["realm"] != "rdv2-local-test" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("auth config: %d %v", rec.Code, body)
	}
	if len(body) != 6 {
		t.Fatalf("auth config must expose exactly six public fields: %v", body)
	}
}

func TestAuthenticationBoundary(t *testing.T) {
	h := newTestRouter(t, readiness.Result{Ready: true})
	for _, path := range []string{"/api/v1/me", "/api/v1/contacts/" + contactAViewer} {
		cases := []struct {
			name      string
			hdr       map[string]string
			status    int
			code      string
			challenge string
		}{
			{"missing", nil, 401, "unauthenticated", `Bearer realm="rdv2-local-test"`},
			{"other scheme", map[string]string{"Authorization": "Basic Zm9vOmJhcg=="}, 401, "unauthenticated", `Bearer realm="rdv2-local-test"`},
			{"empty bearer", map[string]string{"Authorization": "Bearer "}, 401, "invalid_token", `Bearer realm="rdv2-local-test", error="invalid_token"`},
			{"invalid", bearer("tok-forged"), 401, "invalid_token", `Bearer realm="rdv2-local-test", error="invalid_token"`},
			{"unavailable", bearer("tok-unavailable"), 503, "identity_unavailable", ""},
			// Authentication precedes parameter validation.
			{"invalid selector unauthenticated", map[string]string{"X-Rdv2-Tenant": "not-a-uuid"}, 401, "unauthenticated", `Bearer realm="rdv2-local-test"`},
		}
		for _, c := range cases {
			rec, body := get(h, path, c.hdr)
			if rec.Code != c.status || body["code"] != c.code || rec.Header().Get("WWW-Authenticate") != c.challenge {
				t.Fatalf("%s %s: %d %v challenge=%q", path, c.name, rec.Code, body, rec.Header().Get("WWW-Authenticate"))
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %s: missing no-store", path, c.name)
			}
		}
	}
	// A token in the query string is never accepted.
	rec, _ := get(h, "/api/v1/me?access_token=tok-op-a", nil)
	if rec.Code != 401 {
		t.Fatalf("query token accepted: %d", rec.Code)
	}
	// Unknown API paths are not authentication-gated: they are plain 404s.
	if rec, body := get(h, "/api/v1/unknown", nil); rec.Code != 404 || body["code"] != "not_found" {
		t.Fatalf("unknown path: %d %v", rec.Code, body)
	}
}

func TestMe(t *testing.T) {
	h := newTestRouter(t, readiness.Result{Ready: true})
	rec, body := get(h, "/api/v1/me", bearer("tok-op-a"))
	if rec.Code != 200 || body["subjectId"] != "op-a" || body["selectedTenantId"] != tenantA {
		t.Fatalf("op-a: %d %v", rec.Code, body)
	}
	rec, body = get(h, "/api/v1/me", bearer("tok-none"))
	if rec.Code != 200 || body["selectedTenantId"] != nil || len(body["memberships"].([]any)) != 0 {
		t.Fatalf("no memberships: %d %v", rec.Code, body)
	}
	rec, body = get(h, "/api/v1/me", bearer("tok-multi"))
	if rec.Code != 200 || body["selectedTenantId"] != nil || len(body["memberships"].([]any)) != 2 {
		t.Fatalf("multi without selector: %d %v", rec.Code, body)
	}
	hdr := bearer("tok-multi")
	hdr["X-Rdv2-Tenant"] = tenantB
	if rec, body = get(h, "/api/v1/me", hdr); rec.Code != 200 || body["selectedTenantId"] != tenantB {
		t.Fatalf("multi with selector: %d %v", rec.Code, body)
	}
	hdr = bearer("tok-op-a")
	hdr["X-Rdv2-Tenant"] = tenantB
	if rec, body = get(h, "/api/v1/me", hdr); rec.Code != 403 || body["code"] != "tenant_forbidden" {
		t.Fatalf("foreign selector: %d %v", rec.Code, body)
	}
	hdr["X-Rdv2-Tenant"] = "NOT-A-UUID"
	if rec, body = get(h, "/api/v1/me", hdr); rec.Code != 400 || body["code"] != "invalid_request" {
		t.Fatalf("malformed selector: %d %v", rec.Code, body)
	}
}

func TestGetContactHTTP(t *testing.T) {
	h := newTestRouter(t, readiness.Result{Ready: true})
	path := func(id string) string { return "/api/v1/contacts/" + id }

	rec, body := get(h, path(contactAViewer), bearer("tok-op-a"))
	if rec.Code != 200 || body["email"] != "ada@tenant-a.test" {
		t.Fatalf("operator: %d %v", rec.Code, body)
	}
	rec, body = get(h, path(contactAViewer), bearer("tok-viewer-a"))
	if _, has := body["email"]; rec.Code != 200 || has || body["displayName"] != "Ada" {
		t.Fatalf("viewer must not receive the email property: %d %s", rec.Code, rec.Body.String())
	}
	// One indistinguishable 404 for every inaccessible case.
	var first string
	hdrB := bearer("tok-op-a")
	hdrB["X-Rdv2-Tenant"] = tenantB
	for i, c := range []struct {
		hdr map[string]string
		id  string
	}{
		{bearer("tok-op-a"), "c0ffffff-0000-4000-8000-000000000009"}, // missing
		{bearer("tok-op-a"), contactB},                               // other tenant
		{bearer("tok-viewer-a"), contactAOther},                      // unassigned
		{bearer("tok-none"), contactAViewer},                         // no membership
		{hdrB, contactB},                                             // unauthorized selector
	} {
		rec, body := get(h, path(c.id), c.hdr)
		if rec.Code != 404 || body["code"] != "contact_not_found" {
			t.Fatalf("case %d: %d %v", i, rec.Code, body)
		}
		if i == 0 {
			first = rec.Body.String()
		} else if rec.Body.String() != first {
			t.Fatalf("case %d: 404 body differs: %q vs %q", i, rec.Body.String(), first)
		}
	}
	if rec, body = get(h, path(contactAViewer), bearer("tok-multi")); rec.Code != 400 || body["code"] != "tenant_selection_required" {
		t.Fatalf("selection required: %d %v", rec.Code, body)
	}
	hdr := bearer("tok-multi")
	hdr["X-Rdv2-Tenant"] = tenantB
	if rec, body = get(h, path(contactB), hdr); rec.Code != 403 || body["code"] != "action_forbidden" {
		t.Fatalf("action forbidden: %d %v", rec.Code, body)
	}
	if rec, body = get(h, path("NOT-A-UUID"), bearer("tok-op-a")); rec.Code != 400 || body["code"] != "invalid_request" {
		t.Fatalf("bad id: %d %v", rec.Code, body)
	}
}
