package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"unicode/utf8"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// MaxBodyBytes bounds every request body (contracts/http/openapi.yaml).
const MaxBodyBytes = 65536

var errUnauthenticated = errors.New("unauthenticated request reached a protected handler")

// commandProblem maps journey errors to the contract's problem codes. The
// boolean is false for an unexpected dependency error.
func commandProblem(err error) (httpgen.Problem, bool) {
	switch {
	case errors.Is(err, customerservice.ErrInvalidInput), errors.Is(err, customerservice.ErrInvalidContactID):
		return problem(400, codeInvalidRequest, "Invalid request"), true
	case errors.Is(err, customerservice.ErrTenantSelectionRequired):
		return problem(400, "tenant_selection_required", "Tenant selection required"), true
	case errors.Is(err, customerservice.ErrActionForbidden):
		return problem(403, "action_forbidden", "Action not permitted"), true
	case errors.Is(err, customerservice.ErrApprovalClient):
		return problem(403, "approval_client_required", "Decisions require the registered browser client"), true
	case errors.Is(err, customerservice.ErrContactNotFound):
		return problem(404, "contact_not_found", "Contact not found"), true
	case errors.Is(err, customerservice.ErrExecutionNotFound):
		return problem(404, "execution_not_found", "Execution not found"), true
	case errors.Is(err, customerservice.ErrIdempotencyConflict):
		return problem(409, "idempotency_conflict", "Request identifier already used with different content"), true
	case errors.Is(err, customerservice.ErrDecisionConflict):
		return problem(409, "decision_conflict", "Another decision was already accepted"), true
	case errors.Is(err, customerservice.ErrRevisionConflict):
		return problem(409, "revision_conflict", "Proposal revision does not match"), true
	case errors.Is(err, customerservice.ErrApprovalExpired):
		return problem(409, "approval_expired", "Approval window has closed"), true
	case errors.Is(err, customerservice.ErrNotAwaitingDecision):
		return problem(409, "execution_not_awaiting_decision", "Execution is not awaiting a decision"), true
	case errors.Is(err, customerservice.ErrDueAtOutOfRange):
		return problem(422, "due_at_out_of_range", "Due time is outside the accepted window"), true
	}
	return httpgen.Problem{}, false
}

func unavailable() httpgen.Problem {
	return problem(503, "service_unavailable", "Service temporarily unavailable")
}

func accepted(a customerservice.ExecutionAccepted) httpgen.AcceptedJSONResponse {
	loc := a.StatusURL
	return httpgen.AcceptedJSONResponse{
		Body:    httpgen.ExecutionAccepted{ExecutionId: a.ExecutionID, State: httpgen.ExecutionState(a.State), StatusUrl: a.StatusURL},
		Headers: httpgen.AcceptedResponseHeaders{Location: &loc},
	}
}

// RequestFollowup accepts a durable follow-up request.
func (s *Server) RequestFollowup(ctx context.Context, req httpgen.RequestFollowupRequestObject) (httpgen.RequestFollowupResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errUnauthenticated
	}
	if req.Body == nil {
		return httpgen.RequestFollowup400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: problem(400, codeInvalidRequest, "Invalid request")}}, nil
	}
	a, err := s.Identity.Contacts.RequestFollowup(ctx, ac, customerservice.FollowupRequest{
		ContactID: req.Body.ContactId, Instruction: req.Body.Instruction, DueAt: req.Body.DueAt, RequestID: req.Body.RequestId})
	if err == nil {
		return httpgen.RequestFollowup202JSONResponse{AcceptedJSONResponse: accepted(a)}, nil
	}
	p, known := commandProblem(err)
	if !known {
		s.dependencyError(ctx, "requestFollowup", err)
		return httpgen.RequestFollowup503ApplicationProblemPlusJSONResponse{ServiceUnavailableApplicationProblemPlusJSONResponse: httpgen.ServiceUnavailableApplicationProblemPlusJSONResponse{Body: unavailable()}}, nil
	}
	switch p.Status {
	case 400:
		return httpgen.RequestFollowup400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 403:
		return httpgen.RequestFollowup403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: httpgen.ForbiddenApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 404:
		return httpgen.RequestFollowup404ApplicationProblemPlusJSONResponse{Body: p}, nil
	case 409:
		return httpgen.RequestFollowup409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: httpgen.ConflictApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 422:
		return httpgen.RequestFollowup422ApplicationProblemPlusJSONResponse{UnprocessableApplicationProblemPlusJSONResponse: httpgen.UnprocessableApplicationProblemPlusJSONResponse{Body: p}}, nil
	}
	return nil, err
}

// GetExecution returns the authorized execution projection.
func (s *Server) GetExecution(ctx context.Context, req httpgen.GetExecutionRequestObject) (httpgen.GetExecutionResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errUnauthenticated
	}
	v, err := s.Identity.Contacts.GetExecution(ctx, ac, req.ExecutionId)
	if err == nil {
		return httpgen.GetExecution200JSONResponse{Body: ExecutionViewOf(v)}, nil
	}
	p, known := commandProblem(err)
	if !known {
		s.dependencyError(ctx, "getExecution", err)
		return httpgen.GetExecution503ApplicationProblemPlusJSONResponse{ServiceUnavailableApplicationProblemPlusJSONResponse: httpgen.ServiceUnavailableApplicationProblemPlusJSONResponse{Body: unavailable()}}, nil
	}
	switch p.Status {
	case 400:
		return httpgen.GetExecution400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 403:
		return httpgen.GetExecution403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: httpgen.ForbiddenApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 404:
		return httpgen.GetExecution404ApplicationProblemPlusJSONResponse{ExecutionNotFoundApplicationProblemPlusJSONResponse: httpgen.ExecutionNotFoundApplicationProblemPlusJSONResponse{Body: p}}, nil
	}
	return nil, err
}

// DecideFollowup records the human decision on the exact proposal revision.
func (s *Server) DecideFollowup(ctx context.Context, req httpgen.DecideFollowupRequestObject) (httpgen.DecideFollowupResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errUnauthenticated
	}
	if req.Body == nil {
		return httpgen.DecideFollowup400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: problem(400, codeInvalidRequest, "Invalid request")}}, nil
	}
	a, err := s.Identity.Contacts.DecideFollowup(ctx, ac, customerservice.FollowupDecision{ExecutionID: req.ExecutionId,
		ProposalRevision: int(req.Body.ProposalRevision), Decision: string(req.Body.Decision), RequestID: req.Body.RequestId})
	if err == nil {
		return httpgen.DecideFollowup202JSONResponse{AcceptedJSONResponse: accepted(a)}, nil
	}
	p, known := commandProblem(err)
	if !known {
		s.dependencyError(ctx, "decideFollowup", err)
		return httpgen.DecideFollowup503ApplicationProblemPlusJSONResponse{ServiceUnavailableApplicationProblemPlusJSONResponse: httpgen.ServiceUnavailableApplicationProblemPlusJSONResponse{Body: unavailable()}}, nil
	}
	switch p.Status {
	case 400:
		return httpgen.DecideFollowup400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 403:
		return httpgen.DecideFollowup403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: httpgen.ForbiddenApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 404:
		return httpgen.DecideFollowup404ApplicationProblemPlusJSONResponse{ExecutionNotFoundApplicationProblemPlusJSONResponse: httpgen.ExecutionNotFoundApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 409:
		return httpgen.DecideFollowup409ApplicationProblemPlusJSONResponse{ConflictApplicationProblemPlusJSONResponse: httpgen.ConflictApplicationProblemPlusJSONResponse{Body: p}}, nil
	}
	return nil, err
}

// ExecutionViewOf maps the capability projection to the contract type. It
// is shared with the MCP adapter so both surfaces return the same shape.
func ExecutionViewOf(v customerservice.ExecutionView) httpgen.ExecutionView {
	out := httpgen.ExecutionView{
		ExecutionId: v.ExecutionID, EnvironmentId: v.EnvironmentID, ContactId: v.ContactID,
		State: httpgen.ExecutionState(v.State), DueAt: v.DueAt.UTC(), CreatedAt: v.CreatedAt.UTC(),
		AllowedActions:  make([]httpgen.Decision, 0, len(v.AllowedActions)),
		Agent:           httpgen.AgentInfo{Definition: v.AgentDefinition, ModelMode: httpgen.AgentInfoModelMode(v.ModelMode), Provider: v.Provider},
		WorkflowVersion: v.WorkflowVersion,
	}
	for _, a := range v.AllowedActions {
		out.AllowedActions = append(out.AllowedActions, httpgen.Decision(a))
	}
	if v.ErrorCode != "" {
		c := httpgen.ExecutionErrorCode(v.ErrorCode)
		out.ErrorCode = &c
	}
	if v.Proposal != nil {
		out.Proposal = &httpgen.Proposal{Revision: int32(v.Proposal.Revision), Content: v.Proposal.Content, ContentHash: v.Proposal.ContentHash, //nolint:gosec // revision is 1
			CreatedAt: v.Proposal.CreatedAt.UTC(), ApprovalExpiresAt: v.Proposal.ApprovalExpiresAt.UTC()}
	}
	if v.Decision != nil {
		out.Decision = &httpgen.DecisionView{Decision: httpgen.Decision(v.Decision.Decision), ProposalRevision: int32(v.Decision.Revision), //nolint:gosec // revision is 1
			DecidedAt: v.Decision.DecidedAt.UTC()}
	}
	if v.FollowupID != "" {
		id := v.FollowupID
		out.FollowupId = &id
	}
	if v.TraceID != "" {
		t := v.TraceID
		out.TraceId = &t
	}
	return out
}

// limitBody enforces the contract's body bound and UTF-8 validity before
// JSON decoding or schema validation, for every request that has a body.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody || r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if r.ContentLength > MaxBodyBytes {
			writeProblem(w, http.StatusBadRequest, codeInvalidRequest, "Invalid request", nil)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, MaxBodyBytes+1))
		_ = r.Body.Close()
		if err != nil || len(b) > MaxBodyBytes || !utf8.Valid(b) {
			writeProblem(w, http.StatusBadRequest, codeInvalidRequest, "Invalid request", nil)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		r.ContentLength = int64(len(b))
		next.ServeHTTP(w, r)
	})
}

var (
	commandPathFollowups = regexp.MustCompile(`^/api/v1/followups$`)
	commandPathDecision  = regexp.MustCompile(`^/api/v1/executions/[^/]+/decision$`)
)

// allowFor names the single method each published path accepts.
func allowFor(path string) string {
	if commandPathFollowups.MatchString(path) || commandPathDecision.MatchString(path) {
		return http.MethodPost
	}
	return http.MethodGet
}
