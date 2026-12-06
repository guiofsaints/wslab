// Package ports declares what the customer-service use cases need from the
// outside world. Implementations live in adapters/ and the platform.
package ports

import (
	"context"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// Authority resolves the caller's current, server-side membership for this
// invocation (implemented by authz.Authority over PostgreSQL).
type Authority interface {
	Resolve(ctx context.Context, ac authz.AuthContext) (authz.Membership, error)
}

// Contacts reads one contact inside one tenant. assignee, when non-empty,
// restricts the read to records assigned to that subject. found is false
// when no such row exists in that tenant.
type Contacts interface {
	GetContact(ctx context.Context, tenantID, contactID, assignee string) (c domain.Contact, found bool, err error)
}
