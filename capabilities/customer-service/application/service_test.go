package application_test

import (
	"context"
	"errors"
	"testing"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/application"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

const (
	tenantA, tenantB = "0a000000-0000-4000-8000-00000000000a", "0b000000-0000-4000-8000-00000000000b"
	opA, viewerA     = "subject-operator-a", "subject-viewer-a"
	opB              = "subject-operator-b"
	contactAAssigned = "c0a00001-0000-4000-8000-000000000001"
	contactAOther    = "c0a00002-0000-4000-8000-000000000002"
	contactB         = "c0b00001-0000-4000-8000-000000000001"
	missing          = "c0ffffff-0000-4000-8000-000000000009"
)

var allActions = []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive}

// memberships is a mutable in-memory system of record (fresh read per call).
type memberships map[string][]authz.Membership

func (m memberships) ActiveMemberships(_ context.Context, subject string) ([]authz.Membership, error) {
	return m[subject], nil
}

type contactRow struct {
	tenant string
	c      domain.Contact
}

type contacts struct {
	rows  []contactRow
	calls int
}

func (s *contacts) GetContact(_ context.Context, tenantID, contactID, assignee string) (domain.Contact, bool, error) {
	s.calls++
	for _, r := range s.rows {
		if r.tenant == tenantID && r.c.ID == contactID && (assignee == "" || r.c.AssignedSubject == assignee) {
			return r.c, true, nil
		}
	}
	return domain.Contact{}, false, nil
}

func fixture() (memberships, *contacts) {
	ms := memberships{
		opA:     {{TenantID: tenantA, Actions: allActions, RecordScope: authz.ScopeAll}},
		viewerA: {{TenantID: tenantA, Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAssigned}},
		opB:     {{TenantID: tenantB, Actions: allActions, RecordScope: authz.ScopeAll}},
	}
	cs := &contacts{rows: []contactRow{
		{tenantA, domain.Contact{ID: contactAAssigned, DisplayName: "Ada Assigned", Email: "ada@tenant-a.test", AssignedSubject: viewerA}},
		{tenantA, domain.Contact{ID: contactAOther, DisplayName: "Ulysses Unassigned", Email: "ulysses@tenant-a.test", AssignedSubject: opA}},
		{tenantB, domain.Contact{ID: contactB, DisplayName: "Bianca B", Email: "bianca@tenant-b.test", AssignedSubject: opB}},
	}}
	return ms, cs
}

func svc(ms memberships, cs *contacts) customerservice.Service {
	return customerservice.New(authz.Authority{Source: ms}, cs)
}

func ac(subject, selector string) authz.AuthContext {
	return authz.NewAuthContext(subject, "rdv2-web-local-dev", selector, allActions)
}

func TestFixtureMatrix(t *testing.T) {
	ms, cs := fixture()
	s := svc(ms, cs)
	type want struct {
		err       error
		withEmail bool
	}
	cases := []struct {
		name, subject, selector, contact string
		want                             want
	}{
		{"operator A reads assigned A with email", opA, "", contactAAssigned, want{nil, true}},
		{"operator A reads other A with email", opA, "", contactAOther, want{nil, true}},
		{"operator A cannot read B", opA, "", contactB, want{customerservice.ErrContactNotFound, false}},
		{"operator A cannot select tenant B", opA, tenantB, contactB, want{customerservice.ErrContactNotFound, false}},
		{"viewer reads assigned without email", viewerA, "", contactAAssigned, want{nil, false}},
		{"viewer unassigned is not found", viewerA, "", contactAOther, want{customerservice.ErrContactNotFound, false}},
		{"viewer foreign tenant is not found", viewerA, "", contactB, want{customerservice.ErrContactNotFound, false}},
		{"viewer missing is not found", viewerA, "", missing, want{customerservice.ErrContactNotFound, false}},
		{"operator B reads B with email", opB, "", contactB, want{nil, true}},
		{"operator B cannot read A", opB, "", contactAAssigned, want{customerservice.ErrContactNotFound, false}},
		{"unknown subject has no tenant", "nobody", "", contactAAssigned, want{customerservice.ErrContactNotFound, false}},
		{"malformed id", opA, "", "not-a-uuid", want{customerservice.ErrInvalidContactID, false}},
	}
	for _, c := range cases {
		v, err := s.GetContact(context.Background(), ac(c.subject, c.selector), c.contact)
		if !errors.Is(err, c.want.err) {
			t.Errorf("%s: err %v, want %v", c.name, err, c.want.err)
			continue
		}
		if err == nil && (v.Email != nil) != c.want.withEmail {
			t.Errorf("%s: email present=%v, want %v", c.name, v.Email != nil, c.want.withEmail)
		}
		if err != nil && (v != customerservice.ContactView{}) {
			t.Errorf("%s: data returned with error: %+v", c.name, v)
		}
	}
}

func TestActionCheckPrecedesRecordLookup(t *testing.T) {
	ms, cs := fixture()
	ms[viewerA] = []authz.Membership{{TenantID: tenantA, Actions: nil, RecordScope: authz.ScopeAssigned}}
	_, err := svc(ms, cs).GetContact(context.Background(), ac(viewerA, ""), contactAAssigned)
	if !errors.Is(err, customerservice.ErrActionForbidden) || cs.calls != 0 {
		t.Fatalf("want action_forbidden before any lookup; err=%v lookups=%d", err, cs.calls)
	}
}

func TestTenantSelection(t *testing.T) {
	ms, cs := fixture()
	ms[opA] = append(ms[opA], authz.Membership{TenantID: tenantB, Actions: allActions, RecordScope: authz.ScopeAll})
	s := svc(ms, cs)
	if _, err := s.GetContact(context.Background(), ac(opA, ""), contactB); !errors.Is(err, customerservice.ErrTenantSelectionRequired) {
		t.Fatalf("several memberships without selector: %v", err)
	}
	if v, err := s.GetContact(context.Background(), ac(opA, tenantB), contactB); err != nil || v.ContactID != contactB {
		t.Fatalf("explicit selector: %v %v", v, err)
	}
	if _, err := s.GetContact(context.Background(), ac(opA, tenantA), contactB); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("B contact under tenant A selector: %v", err)
	}
}

func TestCurrentPolicyAppliesToTheSameContext(t *testing.T) {
	ms, cs := fixture()
	s := svc(ms, cs)
	same := ac(opA, "") // reused across requests, as with one still-valid JWT
	if v, err := s.GetContact(context.Background(), same, contactAOther); err != nil || v.Email == nil {
		t.Fatalf("baseline: %v %v", v, err)
	}
	ms[opA] = []authz.Membership{{TenantID: tenantA, Actions: []string{authz.ActionContactsRead}, RecordScope: authz.ScopeAll}}
	if v, err := s.GetContact(context.Background(), same, contactAOther); err != nil || v.Email != nil {
		t.Fatalf("sensitive action removed: %v %v", v, err)
	}
	ms[opA] = nil // membership suspended
	if _, err := s.GetContact(context.Background(), same, contactAOther); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("membership revoked: %v", err)
	}
}

func TestGrantsNeverWidenTheCallerUpperBound(t *testing.T) {
	ms, cs := fixture()
	readOnlyClient := authz.NewAuthContext(opA, "rdv2-web-local-dev", "", []string{authz.ActionContactsRead})
	v, err := svc(ms, cs).GetContact(context.Background(), readOnlyClient, contactAOther)
	if err != nil || v.Email != nil {
		t.Fatalf("upper bound without sensitive action must omit email: %v %v", v, err)
	}
	none := authz.NewAuthContext(opA, "rdv2-web-local-dev", "", nil)
	if _, err := svc(ms, cs).GetContact(context.Background(), none, contactAOther); !errors.Is(err, customerservice.ErrActionForbidden) {
		t.Fatalf("empty upper bound: %v", err)
	}
	var zero authz.AuthContext
	if _, err := svc(ms, cs).GetContact(context.Background(), zero, contactAOther); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("absent context: %v", err)
	}
}

// RDV2-WS-P04 review finding: the agent's contact read during preparation
// is bounded by the record scope recorded at request time, even when the
// requester's current membership has since been widened.
func TestDelegatedReadCannotWidenRecordScope(t *testing.T) {
	ms, cs := fixture()
	s := application.Service{Authority: authz.Authority{Source: ms}, Contacts: cs}
	// opA currently holds `all`; the recorded ceiling is `assigned`.
	if _, err := application.GetContactWithCeiling(s, context.Background(), ac(opA, ""), contactAAssigned, authz.ScopeAssigned); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("contact assigned to someone else under an assigned ceiling: %v", err)
	}
	if _, err := application.GetContactWithCeiling(s, context.Background(), ac(opA, ""), contactAOther, authz.ScopeAssigned); err != nil {
		t.Fatalf("own assigned contact under an assigned ceiling: %v", err)
	}
	if _, err := application.GetContactWithCeiling(s, context.Background(), ac(opA, ""), contactAAssigned, authz.ScopeAll); err != nil {
		t.Fatalf("all ceiling: %v", err)
	}
	// A wider ceiling never widens a narrower current scope.
	if _, err := application.GetContactWithCeiling(s, context.Background(), ac(viewerA, ""), contactAOther, authz.ScopeAll); !errors.Is(err, customerservice.ErrContactNotFound) {
		t.Fatalf("viewer with an all ceiling: %v", err)
	}
}
