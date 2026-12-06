// Package postgres is the customer-service PostgreSQL adapter. It runs the
// capability's tenant-scoped, parameterized queries with the runtime
// principal and maps generated rows to domain values; it holds no policy.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres/sqlcgen"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// Contacts implements ports.Contacts.
type Contacts struct{ Pool *pgxpool.Pool }

var _ ports.Contacts = Contacts{}

var tracer = otel.Tracer("github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres")

// GetContact reads one contact inside tenantID (never unscoped).
func (c Contacts) GetContact(ctx context.Context, tenantID, contactID, assignee string) (domain.Contact, bool, error) {
	// Database boundary span: operation name only, never SQL parameters.
	ctx, span := tracer.Start(ctx, "db.customer_service.get_contact")
	span.SetAttributes(attribute.String("db.system.name", "postgresql"), attribute.String("db.operation.name", "SELECT"))
	defer span.End()
	var p sqlcgen.GetContactParams
	if p.TenantID.Scan(tenantID) != nil || p.ContactID.Scan(contactID) != nil {
		return domain.Contact{}, false, nil
	}
	if assignee != "" {
		p.AssignedSubjectID = pgtype.Text{String: assignee, Valid: true}
	}
	row, err := sqlcgen.New(c.Pool).GetContact(ctx, p)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Contact{}, false, nil
	}
	if err != nil {
		return domain.Contact{}, false, err
	}
	return domain.Contact{ID: row.ContactID, DisplayName: row.DisplayName, Email: row.Email, AssignedSubject: row.AssignedSubjectID}, true, nil
}
