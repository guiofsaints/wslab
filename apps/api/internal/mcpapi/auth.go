package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/identity"
)

// invocation is the trusted, immutable per-request context. It is built
// here, after the token is verified, and read by the tool and list filter.
type invocation struct {
	ac authz.AuthContext
}

type invocationKey struct{}

func invocationFrom(ctx context.Context) (invocation, bool) {
	v, ok := ctx.Value(invocationKey{}).(invocation)
	return v, ok
}

const tenantHeader = "X-Rdv2-Tenant"

// Same lowercase UUID shape as contracts/http/openapi.yaml#/components/schemas/Uuid.
var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// serveMCP is the explicit protocol boundary: origin, then bearer token,
// then scope, then the trusted invocation context, and only then the SDK.
// Nothing here parses the JSON-RPC body or calls the capability.
func (a *Adapter) serveMCP(w http.ResponseWriter, r *http.Request) {
	span := trace.SpanFromContext(r.Context())
	outcome := func(v string) { span.SetAttributes(attribute.String("rdv2.auth.outcome", v)) }
	// Browsers send Origin; a CLI client normally does not. A present
	// Origin must be exactly the canonical public origin.
	if origins := r.Header.Values("Origin"); len(origins) > 1 || (len(origins) == 1 && origins[0] != a.cfg.PublicOrigin) {
		outcome("origin_forbidden")
		writeProblem(w, http.StatusForbidden, "origin_forbidden", "Origin not allowed", nil)
		return
	}
	required := a.profile.OAuth.RequiredScopes
	challenge := `Bearer resource_metadata="` + a.cfg.PublicOrigin + ResourceMetadataPth + `", scope="` + strings.Join(required, " ") + `"`
	raw, present, ok := bearerToken(r)
	switch {
	case !present:
		outcome("missing")
		writeProblem(w, http.StatusUnauthorized, "unauthenticated", "Authentication required", map[string]string{"WWW-Authenticate": challenge})
		return
	case !ok:
		outcome("invalid")
		writeProblem(w, http.StatusUnauthorized, "invalid_token", "Invalid access token",
			map[string]string{"WWW-Authenticate": `Bearer error="invalid_token", resource_metadata="` + a.cfg.PublicOrigin + ResourceMetadataPth + `"`})
		return
	}
	p, err := a.deps.Verifier.Verify(r.Context(), raw)
	switch {
	case errors.Is(err, identity.ErrUnavailable):
		outcome("unavailable")
		writeProblem(w, http.StatusServiceUnavailable, "identity_unavailable", "Identity provider unavailable", nil)
		return
	case err != nil:
		outcome("invalid")
		writeProblem(w, http.StatusUnauthorized, "invalid_token", "Invalid access token",
			map[string]string{"WWW-Authenticate": `Bearer error="invalid_token", resource_metadata="` + a.cfg.PublicOrigin + ResourceMetadataPth + `"`})
		return
	}
	for _, s := range required {
		if !slices.Contains(p.Scopes, s) {
			outcome("insufficient_scope")
			writeProblem(w, http.StatusForbidden, "insufficient_scope", "Insufficient scope",
				map[string]string{"WWW-Authenticate": `Bearer error="insufficient_scope", ` + strings.TrimPrefix(challenge, "Bearer ")})
			return
		}
	}
	selector := ""
	switch vals := r.Header.Values(tenantHeader); {
	case len(vals) > 1 || (len(vals) == 1 && !uuidRe.MatchString(vals[0])):
		outcome("authenticated")
		writeProblem(w, http.StatusBadRequest, "invalid_request", "Invalid request", nil)
		return
	case len(vals) == 1:
		selector = vals[0]
	}
	outcome("authenticated")
	// JSON decoding silently replaces invalid UTF-8; reject it at the
	// boundary instead (the SDK still enforces the byte limit).
	if r.Body != nil && r.Body != http.NoBody {
		b, err := io.ReadAll(io.LimitReader(r.Body, a.profile.Limits.MaxRequestBytes+1))
		_ = r.Body.Close()
		if err != nil || !utf8.Valid(b) {
			writeProblem(w, http.StatusBadRequest, "invalid_request", "Invalid request", nil)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	inv := invocation{ac: authz.NewAuthContext(p.Subject, p.ClientID, selector, effectiveBound(a.cfg.ClientActions, p.Scopes))}
	a.stream.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), invocationKey{}, inv)))
}

// bearerToken extracts RFC 6750 header credentials only (never query or
// cookie). present reports whether Bearer credentials were sent; ok whether
// they are one well-formed token.
func bearerToken(r *http.Request) (token string, present, ok bool) {
	vals := r.Header.Values("Authorization")
	if len(vals) == 0 {
		return "", false, false
	}
	if len(vals) > 1 {
		return "", true, false
	}
	scheme, tok, found := strings.Cut(vals[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false, false
	}
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t,") {
		return "", true, false
	}
	return tok, true, true
}

// problem is the RFC 9457 body used for HTTP-level MCP boundary failures,
// matching the HTTP adapter's shape (type, title, status, code).
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
}

func writeProblem(w http.ResponseWriter, status int, code, title string, headers map[string]string) {
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{
		Type: "urn:rdv2:problem:" + strings.ReplaceAll(code, "_", "-"), Title: title, Status: status, Code: code,
	})
}
