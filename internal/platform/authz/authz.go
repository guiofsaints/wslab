// Package authz holds the trusted invocation context and the server-side
// tenant authority shared by every capability and adapter (HTTP now, MCP and
// workers later). It is pure: no transport, token or driver types. Keycloak
// authenticates; PostgreSQL (through MembershipSource) authorizes.
package authz

import (
	"context"
	"errors"
	"slices"
)

// Actions known to the foundation. Business permissions live in PostgreSQL;
// these names only label them.
const (
	ActionContactsRead          = "contacts:read"
	ActionContactsReadSensitive = "contacts:read-sensitive"
	// RDV2-WS-P04 follow-up journey.
	ActionFollowupsRequest = "followups:request"
	ActionExecutionsRead   = "executions:read"
	ActionFollowupsApprove = "followups:approve"
	// RDV2-WS-P05 study usage read (operator).
	ActionUsageRead = "usage:read"
)

// Record scopes.
const (
	ScopeAll      = "all"
	ScopeAssigned = "assigned"
)

// Tenant resolution errors.
var (
	// ErrTenantSelectionRequired: several active memberships and no selector.
	ErrTenantSelectionRequired = errors.New("tenant selection required")
	// ErrNoTenant: no active membership, or the selector names a tenant the
	// subject is not an active member of. Callers must not reveal which.
	ErrNoTenant = errors.New("no authorized tenant")
)

// AuthContext is the trusted invocation context. Only server-side Go code
// constructs it, from a verified token subject/client; it is never decoded
// from request JSON or headers. Fields are unexported and copied defensively,
// so a value cannot be widened after construction.
type AuthContext struct {
	subject    string
	clientID   string
	selector   string
	upperBound []string
}

// NewAuthContext binds a verified subject and client to an optional tenant
// selector (a membership choice, never authority) and the caller's upper
// bound of actions (what this client or delegation may ever exercise).
func NewAuthContext(subject, clientID, tenantSelector string, upperBound []string) AuthContext {
	return AuthContext{subject: subject, clientID: clientID, selector: tenantSelector, upperBound: slices.Clone(upperBound)}
}

// Subject returns the verified subject.
func (a AuthContext) Subject() string { return a.subject }

// ClientID returns the verified client (token azp) the context was built
// for. Capabilities use it to require a registered client for an operation
// (the P04 human decision accepts only the environment's browser client).
func (a AuthContext) ClientID() string { return a.clientID }

// UpperBound returns a copy of the caller's action upper bound.
func (a AuthContext) UpperBound() []string { return slices.Clone(a.upperBound) }

// Membership is one current, active tenant membership with the actions it
// grants after intersecting with the caller's upper bound.
type Membership struct {
	TenantID    string
	Actions     []string
	RecordScope string
}

// Has reports whether the membership grants action.
func (m Membership) Has(action string) bool { return slices.Contains(m.Actions, action) }

// MembershipSource reads current active memberships for a subject from the
// system of record on every call.
type MembershipSource interface {
	ActiveMemberships(ctx context.Context, subject string) ([]Membership, error)
}

// Authority resolves current server-side authority for an invocation.
type Authority struct{ Source MembershipSource }

// Memberships returns the subject's active memberships with effective
// actions = granted ∩ upper bound. Granted actions never widen the bound.
func (a Authority) Memberships(ctx context.Context, ac AuthContext) ([]Membership, error) {
	if ac.subject == "" {
		return nil, ErrNoTenant
	}
	ms, err := a.Source.ActiveMemberships(ctx, ac.subject)
	if err != nil {
		return nil, err
	}
	out := make([]Membership, 0, len(ms))
	for _, m := range ms {
		eff := make([]string, 0, len(m.Actions))
		for _, act := range m.Actions {
			if slices.Contains(ac.upperBound, act) {
				eff = append(eff, act)
			}
		}
		slices.Sort(eff)
		out = append(out, Membership{TenantID: m.TenantID, Actions: eff, RecordScope: m.RecordScope})
	}
	return out, nil
}

// Select applies the tenant-selection rule: an explicit selector must name
// an active membership; without one, the sole active membership is used.
func Select(ms []Membership, selector string) (Membership, error) {
	if selector != "" {
		for _, m := range ms {
			if m.TenantID == selector {
				return m, nil
			}
		}
		return Membership{}, ErrNoTenant
	}
	switch len(ms) {
	case 0:
		return Membership{}, ErrNoTenant
	case 1:
		return ms[0], nil
	default:
		return Membership{}, ErrTenantSelectionRequired
	}
}

// Resolve returns the selected membership for this invocation.
func (a Authority) Resolve(ctx context.Context, ac AuthContext) (Membership, error) {
	ms, err := a.Memberships(ctx, ac)
	if err != nil {
		return Membership{}, err
	}
	return Select(ms, ac.selector)
}

// Selector returns the requested tenant selector ("" when absent).
func (a AuthContext) Selector() string { return a.selector }
