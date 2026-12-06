// Package httpapi is the inbound HTTP adapter: it implements the generated
// strict server interface for the operational, identity and capability endpoints and owns routing,
// RFC 9457 errors, request validation and cache headers.
package httpapi

import (
	"context"
	"net/http"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

// Server implements httpgen.StrictServerInterface.
type Server struct {
	Version    httpgen.VersionInfo
	Readiness  readiness.Checker
	OnNotReady func(ctx context.Context, r readiness.Result)
	// Verifier authenticates protected operations (required).
	Verifier TokenVerifier
	// Identity carries the P02 identity configuration and capability facade.
	Identity Identity
	// Mounts are exact chi route patterns served by other inbound adapters
	// (the P03 MCP endpoint and its discovery documents). They share the
	// recovery, no-store, access-log and tracing middleware, but not the
	// OpenAPI authentication boundary or request validator, which apply
	// only to contract operations; each mount enforces its own boundary.
	Mounts map[string]http.Handler
}

var _ httpgen.StrictServerInterface = (*Server)(nil)

// GetLiveness answers while the process can serve requests.
func (s *Server) GetLiveness(context.Context, httpgen.GetLivenessRequestObject) (httpgen.GetLivenessResponseObject, error) {
	return httpgen.GetLiveness200JSONResponse{Body: httpgen.Liveness{Status: httpgen.Live}}, nil
}

// GetReadiness runs the schema-aware database probe.
func (s *Server) GetReadiness(ctx context.Context, _ httpgen.GetReadinessRequestObject) (httpgen.GetReadinessResponseObject, error) {
	res := s.Readiness.Check(ctx)
	if !res.Ready {
		if s.OnNotReady != nil {
			s.OnNotReady(ctx, res)
		}
		return httpgen.GetReadiness503ApplicationProblemPlusJSONResponse{Body: httpgen.NotReadyProblem{
			Type:   "urn:rdv2:problem:not-ready",
			Title:  "Service not ready",
			Status: 503,
			Code:   "not_ready",
			Reason: httpgen.NotReadyProblemReason(res.Reason),
		}}, nil
	}
	return httpgen.GetReadiness200JSONResponse{Body: httpgen.Readiness{
		Status:                httpgen.Ready,
		EnvironmentId:         s.Version.EnvironmentId,
		ObservedSchemaVersion: res.ObservedVersion,
		ExpectedSchemaVersion: res.ExpectedVersion,
	}}, nil
}

// GetVersion returns runtime identity; it never touches the database.
func (s *Server) GetVersion(context.Context, httpgen.GetVersionRequestObject) (httpgen.GetVersionResponseObject, error) {
	return httpgen.GetVersion200JSONResponse{Body: s.Version}, nil
}
