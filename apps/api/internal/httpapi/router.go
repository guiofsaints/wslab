package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/guiofsaints/wslab/apps/api/internal/httpgen"
)

// Problem codes used outside the generated operations.
const (
	codeNotFound         = "not_found"
	codeReserved         = "reserved_route_not_implemented"
	codeMethodNotAllowed = "method_not_allowed"
	codeInvalidRequest   = "invalid_request"
	codeInternal         = "internal_error"
)

// reservedPrefixes are deliberately closed at the API: unknown paths under
// the MCP endpoint and well-known namespace (only the exact P03 mounts are
// served) and Keycloak's master realm and admin console, which the entry
// never forwards to Keycloak. They return a 404 problem, never Next HTML.
var reservedPrefixes = []string{"/mcp", "/auth", "/.well-known"}

// NewRouter builds the HTTP handler. The OTel handler wraps everything so
// incoming W3C traceparent headers become parents of the server span.
func NewRouter(s *Server, logger *slog.Logger) (http.Handler, error) {
	if s.Verifier == nil {
		return nil, errors.New("httpapi: token verifier is required")
	}
	spec, err := httpgen.GetSpec()
	if err != nil {
		return nil, err
	}
	spec.Servers = nil // routing is same-origin behind the entry; skip host validation

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(noStore)
	r.Use(routeLabel)
	r.Use(accessLog(logger))
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed)
	r.Use(authenticate(protectedOperations(spec), s.Verifier, s.Identity.Config.Realm))
	r.Use(limitBody)
	for pattern, h := range s.Mounts {
		r.Handle(pattern, h)
	}

	validator := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		// Bearer tokens are verified by authenticate before validation; the
		// validator only checks that the declared scheme was satisfied.
		Options: openapi3filter.Options{MultiError: false, AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, _ *http.Request, o nethttpmiddleware.ErrorHandlerOpts) {
			status := o.StatusCode
			if status < 400 || status > 499 {
				status = http.StatusBadRequest
			}
			writeProblem(w, status, codeInvalidRequest, "Invalid request", nil)
		},
	})
	strict := httpgen.NewStrictHandlerWithOptions(s, nil, httpgen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeProblem(w, http.StatusBadRequest, codeInvalidRequest, "Invalid request", nil)
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.ErrorContext(r.Context(), "response error", "error", err.Error())
			writeProblem(w, http.StatusInternalServerError, codeInternal, "Internal error", nil)
		},
	})
	httpgen.HandlerWithOptions(strict, httpgen.ChiServerOptions{
		BaseRouter:  r,
		Middlewares: []httpgen.MiddlewareFunc{validator},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeProblem(w, http.StatusBadRequest, codeInvalidRequest, "Invalid request", nil)
		},
	})

	traced := otelhttp.NewHandler(restoreQuery(r), "http.server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method }),
		otelhttp.WithFilter(func(r *http.Request) bool { return !IsContainerProbe(r) }),
	)
	return hideQueryFromTelemetry(traced), nil
}

// routeLabel adds the matched route template (never the raw path) to the
// request metrics, a finite dimension for rates, latency and errors.
// Unmatched requests are labeled "unmatched".
func routeLabel(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		route := "unmatched"
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			route = rc.RoutePattern()
		}
		if l, ok := otelhttp.LabelerFromContext(r.Context()); ok {
			l.Add(attribute.String("http.route", route))
		}
	})
}

type originalRequestKey struct{}

// hideQueryFromTelemetry keeps query strings out of span attributes
// (url.query / http.target): a client can misplace a credential there even
// though bearer tokens are accepted only from the Authorization header.
// restoreQuery gives the application the original query again.
func hideQueryFromTelemetry(traced http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "" && !strings.Contains(r.RequestURI, "?") {
			traced.ServeHTTP(w, r)
			return
		}
		scrubbed := r.Clone(context.WithValue(r.Context(), originalRequestKey{}, r))
		scrubbed.URL.RawQuery, scrubbed.URL.ForceQuery = "", false
		scrubbed.RequestURI = scrubbed.URL.EscapedPath()
		traced.ServeHTTP(w, scrubbed)
	})
}

func restoreQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if orig, ok := r.Context().Value(originalRequestKey{}).(*http.Request); ok {
			r.URL.RawQuery, r.URL.ForceQuery, r.RequestURI = orig.URL.RawQuery, orig.URL.ForceQuery, orig.RequestURI
		}
		next.ServeHTTP(w, r)
	})
}

// ContainerProbeHeader marks the in-container healthcheck so its periodic
// requests do not flood trace storage. Only loopback callers can use it; a
// request through the entry always arrives from another container.
const ContainerProbeHeader = "X-Wslab-Container-Probe"

// IsContainerProbe reports whether r is the loopback container healthcheck.
func IsContainerProbe(r *http.Request) bool {
	if r.Header.Get(ContainerProbeHeader) != "1" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// noStore applies Cache-Control: no-store to every dynamic operational response.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// accessLog logs one structured line per request (no headers, bodies or
// query strings) and names the server span with the matched route.
func accessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if IsContainerProbe(r) {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			span := trace.SpanFromContext(r.Context())
			span.SetName(r.Method + " " + route)
			span.SetAttributes(attribute.String("http.route", route))
			logger.InfoContext(r.Context(), "http request",
				"method", r.Method, "route", route, "status", ww.Status(),
				"duration_ms", time.Since(start).Milliseconds())
		})
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	for _, p := range reservedPrefixes {
		if r.URL.Path == p || strings.HasPrefix(r.URL.Path, p+"/") {
			writeProblem(w, http.StatusNotFound, codeReserved, "Reserved route not implemented", nil)
			return
		}
	}
	writeProblem(w, http.StatusNotFound, codeNotFound, "Not found", nil)
}

func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	// Each published path has exactly one method (contracts/http/openapi.yaml).
	writeProblem(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "Method not allowed", map[string]string{"Allow": allowFor(r.URL.Path)})
}

func writeProblem(w http.ResponseWriter, status int, code, title string, headers map[string]string) {
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(httpgen.Problem{
		Type:   problemType(code),
		Title:  title,
		Status: status,
		Code:   code,
	})
}

func problemType(code string) string {
	return "urn:wslab:problem:" + strings.ReplaceAll(code, "_", "-")
}
