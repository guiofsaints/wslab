package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/guiofsaints/wslab/internal/platform/identity"
)

// Problem codes of the authentication boundary.
const (
	codeUnauthenticated     = "unauthenticated"
	codeInvalidToken        = "invalid_token"
	codeIdentityUnavailable = "identity_unavailable"
)

// TokenVerifier validates a bearer access token (identity.Verifier).
type TokenVerifier interface {
	Verify(ctx context.Context, raw string) (identity.Principal, error)
}

type principalKey struct{}

// principalFrom returns the verified principal placed by authenticate.
func principalFrom(ctx context.Context) (identity.Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(identity.Principal)
	return p, ok
}

// protectedOperation is one contract operation whose effective security
// requires a bearer token.
type protectedOperation struct {
	method string
	path   *regexp.Regexp
}

var pathParam = regexp.MustCompile(`\{[^/{}]+\}`)

// protectedOperations derives the authenticated operations from the
// canonical contract, so the boundary cannot drift from the published
// security requirements. Operation-level `security: []` opts out.
func protectedOperations(spec *openapi3.T) []protectedOperation {
	var out []protectedOperation
	for tmpl, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			sec := spec.Security
			if op.Security != nil {
				sec = *op.Security
			}
			if len(sec) == 0 {
				continue
			}
			segs := strings.Split(tmpl, "/")
			for i, seg := range segs {
				if pathParam.MatchString(seg) && pathParam.FindString(seg) == seg {
					segs[i] = `[^/]+`
				} else {
					segs[i] = regexp.QuoteMeta(seg)
				}
			}
			expr := "^" + strings.Join(segs, "/") + "$"
			out = append(out, protectedOperation{method: method, path: regexp.MustCompile(expr)})
		}
	}
	return out
}

func requiresAuth(ops []protectedOperation, r *http.Request) bool {
	for _, op := range ops {
		if op.method == r.Method && op.path.MatchString(r.URL.Path) {
			return true
		}
	}
	return false
}

// authenticate runs before request validation and routing to handlers, so an
// unauthenticated caller learns nothing from parameter validation. Only the
// Authorization header is read: tokens in query strings or cookies are never
// accepted. Token contents, headers and failure details are not logged.
func authenticate(ops []protectedOperation, v TokenVerifier, realm string) func(http.Handler) http.Handler {
	challenge := `Bearer realm="` + realm + `"`
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !requiresAuth(ops, r) {
				next.ServeHTTP(w, r)
				return
			}
			span := trace.SpanFromContext(r.Context())
			raw, present, ok := bearerToken(r)
			if !present {
				span.SetAttributes(attribute.String("wslab.auth.outcome", "missing"))
				writeProblem(w, http.StatusUnauthorized, codeUnauthenticated, "Authentication required",
					map[string]string{"WWW-Authenticate": challenge})
				return
			}
			if !ok {
				span.SetAttributes(attribute.String("wslab.auth.outcome", "invalid"))
				writeProblem(w, http.StatusUnauthorized, codeInvalidToken, "Invalid access token",
					map[string]string{"WWW-Authenticate": challenge + `, error="invalid_token"`})
				return
			}
			p, err := v.Verify(r.Context(), raw)
			switch {
			case errors.Is(err, identity.ErrUnavailable):
				span.SetAttributes(attribute.String("wslab.auth.outcome", "unavailable"))
				writeProblem(w, http.StatusServiceUnavailable, codeIdentityUnavailable, "Identity provider unavailable", nil)
				return
			case err != nil:
				span.SetAttributes(attribute.String("wslab.auth.outcome", "invalid"))
				writeProblem(w, http.StatusUnauthorized, codeInvalidToken, "Invalid access token",
					map[string]string{"WWW-Authenticate": challenge + `, error="invalid_token"`})
				return
			}
			span.SetAttributes(attribute.String("wslab.auth.outcome", "authenticated"))
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		})
	}
}

// bearerToken extracts the RFC 6750 credentials. present reports whether
// any Authorization credentials were sent; ok whether they are a single
// well-formed Bearer token.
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
		// A different scheme is no bearer credential at all.
		return "", false, false
	}
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.ContainsAny(tok, " \t,") {
		return "", true, false
	}
	return tok, true, true
}
