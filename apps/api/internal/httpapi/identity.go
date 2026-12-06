package httpapi

import (
	"context"
	"errors"
	"log/slog"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// MembershipReader lists a caller's current memberships (authz.Authority).
type MembershipReader interface {
	Memberships(ctx context.Context, ac authz.AuthContext) ([]authz.Membership, error)
}

// Identity holds the P02 identity and capability dependencies of Server.
type Identity struct {
	// Config is the public identity configuration of this environment.
	Config httpgen.AuthConfig
	// Memberships serves the self-view.
	Memberships MembershipReader
	// Contacts is the customer-service facade shared by every adapter.
	Contacts customerservice.Service
	// UpperBounds maps an allowed client to the actions it may ever exercise.
	UpperBounds map[string][]string
	// Logger receives sanitized dependency failures.
	Logger *slog.Logger
}

func problem(status int, code, title string) httpgen.Problem {
	return httpgen.Problem{Type: problemType(code), Title: title, Status: status, Code: code}
}

// authContext builds the trusted invocation context from the verified
// principal. The selector is only a request among the caller's memberships.
func (s *Server) authContext(ctx context.Context, selector *httpgen.TenantSelector) (authz.AuthContext, bool) {
	p, ok := principalFrom(ctx)
	if !ok {
		return authz.AuthContext{}, false
	}
	sel := ""
	if selector != nil {
		sel = *selector
	}
	return authz.NewAuthContext(p.Subject, p.ClientID, sel, s.Identity.UpperBounds[p.ClientID]), true
}

func (s *Server) dependencyError(ctx context.Context, op string, err error) {
	if s.Identity.Logger != nil {
		s.Identity.Logger.ErrorContext(ctx, "dependency error", "operation", op, "error_kind", errorKind(err))
	}
}

// errorKind keeps logs free of SQL text, parameters and payloads.
func errorKind(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "dependency"
	}
}

// GetAuthConfig returns the public identity configuration.
func (s *Server) GetAuthConfig(context.Context, httpgen.GetAuthConfigRequestObject) (httpgen.GetAuthConfigResponseObject, error) {
	return httpgen.GetAuthConfig200JSONResponse{Body: s.Identity.Config}, nil
}

// GetMe returns the verified subject and its current memberships.
func (s *Server) GetMe(ctx context.Context, req httpgen.GetMeRequestObject) (httpgen.GetMeResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errors.New("unauthenticated request reached a protected handler")
	}
	ms, err := s.Identity.Memberships.Memberships(ctx, ac)
	if err != nil {
		s.dependencyError(ctx, "getMe", err)
		return nil, err
	}
	out := httpgen.Me{SubjectId: ac.Subject(), Memberships: make([]httpgen.Membership, 0, len(ms))}
	for _, m := range ms {
		acts := make([]httpgen.Action, 0, len(m.Actions))
		for _, a := range m.Actions {
			acts = append(acts, httpgen.Action(a))
		}
		out.Memberships = append(out.Memberships, httpgen.Membership{TenantId: m.TenantID, Actions: acts})
	}
	sel, err := authz.Select(ms, ac.Selector())
	switch {
	case err == nil:
		id := sel.TenantID
		out.SelectedTenantId = &id
	case ac.Selector() != "":
		return httpgen.GetMe403ApplicationProblemPlusJSONResponse{Body: problem(403, "tenant_forbidden", "Tenant not available to the caller")}, nil
	}
	return httpgen.GetMe200JSONResponse{Body: out}, nil
}

// GetContact maps the shared capability operation to HTTP.
func (s *Server) GetContact(ctx context.Context, req httpgen.GetContactRequestObject) (httpgen.GetContactResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errors.New("unauthenticated request reached a protected handler")
	}
	v, err := s.Identity.Contacts.GetContact(ctx, ac, req.ContactId)
	switch {
	case err == nil:
		return httpgen.GetContact200JSONResponse{Body: httpgen.ContactView{ContactId: v.ContactID, DisplayName: v.DisplayName, Email: v.Email}}, nil
	case errors.Is(err, customerservice.ErrContactNotFound):
		return httpgen.GetContact404ApplicationProblemPlusJSONResponse{Body: problem(404, "contact_not_found", "Contact not found")}, nil
	case errors.Is(err, customerservice.ErrActionForbidden):
		return httpgen.GetContact403ApplicationProblemPlusJSONResponse{Body: problem(403, "action_forbidden", "Action not permitted")}, nil
	case errors.Is(err, customerservice.ErrTenantSelectionRequired):
		return httpgen.GetContact400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: problem(400, "tenant_selection_required", "Tenant selection required")}}, nil
	case errors.Is(err, customerservice.ErrInvalidContactID):
		return httpgen.GetContact400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: problem(400, codeInvalidRequest, "Invalid request")}}, nil
	default:
		s.dependencyError(ctx, "getContact", err)
		return nil, err
	}
}
