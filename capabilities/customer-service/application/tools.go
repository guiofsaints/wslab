package application

import (
	"context"
	"slices"
	"unicode/utf8"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
)

// toolContactsRead is the internal tool identity of the follow-up agent; it
// maps to the external MCP tool `contacts_get` and to authz action
// contacts:read (docs/architecture/maestro-and-workflows.md).
const toolContactsRead = "contacts.read"

// toolFields is the field projection the agent may receive.
var toolFields = []string{"displayName"}

// Tools returns the trusted ToolInvoker bound to one persisted execution
// (RDV2-WS-P05, ADR-0011): it runs in process through the same capability
// authorization as the HTTP and MCP adapters (GetContact), restricted to the
// execution's own tenant and contact, its persisted record-scope ceiling,
// the pinned tool allowlist and the permitted field projection. Tool names,
// arguments and identities in a call are untrusted until validated here.
func (s Service) Tools(e ports.Execution) maestro.ToolInvoker { return toolInvoker{svc: s, exec: e} }

type toolInvoker struct {
	svc  Service
	exec ports.Execution
}

// Invoke validates the call before any read; a denied call performs none.
func (t toolInvoker) Invoke(ctx context.Context, ac authz.AuthContext, call maestro.ToolCall) (maestro.ToolResult, error) {
	if call.Name != toolContactsRead || !slices.Contains(domain.AgentTools, authz.ActionContactsRead) ||
		call.ContactID != t.exec.ContactID || !domain.ValidUUID(call.ContactID) || len(call.Fields) == 0 || len(call.Fields) > len(toolFields) ||
		ac.Subject() != t.exec.SubjectID || !utf8.ValidString(call.ContactID) {
		return maestro.ToolResult{}, maestro.ErrToolDenied
	}
	for _, f := range call.Fields {
		if !slices.Contains(toolFields, f) {
			return maestro.ToolResult{}, maestro.ErrToolDenied
		}
	}
	// Authority is the persisted delegation intersected with the agent
	// allowlist (delegatedAuth) and current membership (GetContact).
	if !slices.Contains(ac.UpperBound(), authz.ActionContactsRead) {
		return maestro.ToolResult{}, maestro.ErrToolDenied
	}
	v, err := t.svc.getContact(ctx, ac, call.ContactID, t.exec.Delegation.RecordScope)
	if err != nil {
		return maestro.ToolResult{}, err
	}
	return maestro.ToolResult{Facts: map[string]string{"contact.displayName": v.DisplayName}}, nil
}
