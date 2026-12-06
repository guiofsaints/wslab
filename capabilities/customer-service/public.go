// Package customerservice is the public facade of the customer-service
// reference capability (RDV2-WS-P02). Adapters depend on this facade only;
// its application package never imports it. Only GetContact is implemented:
// follow-up, execution and decision operations belong to later prompts.
package customerservice

import (
	"context"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/application"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// AuthContext is the trusted, server-constructed invocation context.
type AuthContext = authz.AuthContext

// ContactView is the authorized contact projection (application type, not a
// wire DTO). Email is nil when the caller may not receive it.
type ContactView = application.ContactView

// Service is the capability's public interface.
type Service interface {
	GetContact(ctx context.Context, auth AuthContext, contactID string) (ContactView, error)
}

// Errors returned by Service.
var (
	ErrContactNotFound         = application.ErrContactNotFound
	ErrActionForbidden         = application.ErrActionForbidden
	ErrTenantSelectionRequired = application.ErrTenantSelectionRequired
	ErrInvalidContactID        = application.ErrInvalidContactID
)

// New wires the service with its outbound ports (manual composition).
func New(authority ports.Authority, contacts ports.Contacts) Service {
	return application.Service{Authority: authority, Contacts: contacts}
}
