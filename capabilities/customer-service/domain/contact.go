// Package domain holds the customer-service capability's pure rules: which
// record a membership may see and which fields it may receive. No transport,
// token, driver or generated types.
package domain

import "github.com/guiofsaints/rdv2-lab/internal/platform/authz"

// Contact is a stored synthetic contact, already scoped to one tenant.
type Contact struct {
	ID              string
	DisplayName     string
	Email           string
	AssignedSubject string
}

// View is the authorized projection returned to callers. Email is nil unless
// the caller holds contacts:read-sensitive; it is then omitted on the wire.
type View struct {
	ContactID   string
	DisplayName string
	Email       *string
}

// CanRead reports whether the membership may read contacts at all.
func CanRead(m authz.Membership) bool { return m.Has(authz.ActionContactsRead) }

// AssigneeFilter returns the subject a record must be assigned to under the
// membership's record scope, or "" when every tenant record is visible.
func AssigneeFilter(m authz.Membership, subject string) string {
	if m.RecordScope == authz.ScopeAll {
		return ""
	}
	return subject // assigned scope, and any unknown scope, fail closed
}

// Visible re-checks record scope on a loaded row (defense in depth).
func Visible(m authz.Membership, subject string, c Contact) bool {
	f := AssigneeFilter(m, subject)
	return f == "" || c.AssignedSubject == f
}

// Project applies field policy before anything is serialized or logged.
func Project(m authz.Membership, c Contact) View {
	v := View{ContactID: c.ID, DisplayName: c.DisplayName}
	if m.Has(authz.ActionContactsReadSensitive) {
		email := c.Email
		v.Email = &email
	}
	return v
}
