// Package application implements the customer-service use cases. Every
// adapter (HTTP now, MCP in P03, workers later) calls these same methods, so
// action, record and field policy is enforced here, not in transports.
package application

import (
	"context"
	"errors"
	"regexp"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// Errors. ErrContactNotFound deliberately covers a missing contact, a
// foreign-tenant contact, an unassigned record, no active membership and an
// unauthorized tenant selector, so callers cannot distinguish them.
var (
	ErrContactNotFound         = errors.New("contact not found")
	ErrActionForbidden         = errors.New("action forbidden")
	ErrTenantSelectionRequired = errors.New("tenant selection required")
	ErrInvalidContactID        = errors.New("invalid contact id")
)

// ContactView is the authorized projection of a contact.
type ContactView = domain.View

// Service implements the capability's public operations.
type Service struct {
	Authority ports.Authority
	Contacts  ports.Contacts
	// Journey enables the RDV2-WS-P04 follow-up operations; nil keeps the
	// P02/P03 contact-only service.
	Journey *Journey
}

var (
	uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	tracer = otel.Tracer("github.com/guiofsaints/rdv2-lab/capabilities/customer-service")
)

// GetContact returns one contact visible to the caller, with only the fields
// the caller may receive. Authority is resolved from current server state on
// every call; nothing from the caller can widen it.
func (s Service) GetContact(ctx context.Context, ac authz.AuthContext, contactID string) (view ContactView, err error) {
	return s.getContact(ctx, ac, contactID, "")
}

// getContact reads a contact; a non-empty ceiling (the record scope recorded
// with a delegation) can only narrow the membership's current scope.
func (s Service) getContact(ctx context.Context, ac authz.AuthContext, contactID, ceiling string) (view ContactView, err error) {
	ctx, span := tracer.Start(ctx, "customer_service.GetContact")
	defer func() {
		span.SetAttributes(attribute.String("rdv2.authz.outcome", outcome(err)))
		if err != nil && outcome(err) == "error" {
			span.SetStatus(codes.Error, "dependency error")
		}
		span.End()
	}()
	if !uuidRe.MatchString(contactID) {
		return ContactView{}, ErrInvalidContactID
	}
	m, err := s.Authority.Resolve(ctx, ac)
	switch {
	case errors.Is(err, authz.ErrTenantSelectionRequired):
		return ContactView{}, ErrTenantSelectionRequired
	case errors.Is(err, authz.ErrNoTenant):
		return ContactView{}, ErrContactNotFound
	case err != nil:
		return ContactView{}, err
	}
	if ceiling == authz.ScopeAssigned {
		m.RecordScope = authz.ScopeAssigned
	}
	// Action check precedes any record-specific lookup or disclosure.
	if !domain.CanRead(m) {
		return ContactView{}, ErrActionForbidden
	}
	c, found, err := s.Contacts.GetContact(ctx, m.TenantID, contactID, domain.AssigneeFilter(m, ac.Subject()))
	if err != nil {
		return ContactView{}, err
	}
	if !found || !domain.Visible(m, ac.Subject(), c) {
		return ContactView{}, ErrContactNotFound
	}
	return domain.Project(m, c), nil
}

// outcome is a bounded label (no identifiers) for telemetry.
func outcome(err error) string {
	switch {
	case err == nil:
		return "allowed"
	case errors.Is(err, ErrContactNotFound):
		return "not_found"
	case errors.Is(err, ErrActionForbidden):
		return "action_forbidden"
	case errors.Is(err, ErrTenantSelectionRequired):
		return "tenant_selection_required"
	case errors.Is(err, ErrInvalidContactID):
		return "invalid_input"
	default:
		return "error"
	}
}
