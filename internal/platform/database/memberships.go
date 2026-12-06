package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database/dbgen"
)

// Memberships reads current tenant authority from PostgreSQL with the
// runtime principal. It implements authz.MembershipSource; every call is a
// fresh, parameterized query on a pooled connection with no session state.
type Memberships struct{ Pool *pgxpool.Pool }

var _ authz.MembershipSource = Memberships{}

// ActiveMemberships returns the subject's active memberships and actions.
func (m Memberships) ActiveMemberships(ctx context.Context, subject string) ([]authz.Membership, error) {
	rows, err := dbgen.New(m.Pool).ActiveMemberships(ctx, subject)
	if err != nil {
		return nil, err
	}
	out := make([]authz.Membership, 0, len(rows))
	for _, r := range rows {
		out = append(out, authz.Membership{TenantID: r.TenantID, Actions: r.Actions, RecordScope: r.RecordScope})
	}
	return out, nil
}
