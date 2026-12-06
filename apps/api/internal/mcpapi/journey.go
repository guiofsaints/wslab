package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/contracts"
)

// followupsRequestInput is the typed view of followups_request.input.schema.json.
type followupsRequestInput struct {
	ContactID   string `json:"contactId"`
	Instruction string `json:"instruction"`
	DueAt       string `json:"dueAt"`
	RequestID   string `json:"requestId"`
}

// executionAccepted is the typed view of followups_request.output.schema.json.
type executionAccepted struct {
	ExecutionID string `json:"executionId"`
	State       string `json:"state"`
	StatusURL   string `json:"statusUrl"`
}

// executionView and its parts are the typed view of
// executions_get.output.schema.json (OpenAPI ExecutionView). Optional
// members are omitted, never null.
type executionView struct {
	ExecutionID     string        `json:"executionId"`
	EnvironmentID   string        `json:"environmentId"`
	ContactID       string        `json:"contactId"`
	State           string        `json:"state"`
	ErrorCode       string        `json:"errorCode,omitempty"`
	DueAt           time.Time     `json:"dueAt"`
	CreatedAt       time.Time     `json:"createdAt"`
	Proposal        *proposalView `json:"proposal,omitempty"`
	Decision        *decisionView `json:"decision,omitempty"`
	AllowedActions  []string      `json:"allowedActions"`
	FollowupID      string        `json:"followupId,omitempty"`
	Agent           agentInfo     `json:"agent"`
	WorkflowVersion string        `json:"workflowVersion"`
	TraceID         string        `json:"traceId,omitempty"`
}

type proposalView struct {
	Revision          int       `json:"revision"`
	Content           string    `json:"content"`
	ContentHash       string    `json:"contentHash"`
	CreatedAt         time.Time `json:"createdAt"`
	ApprovalExpiresAt time.Time `json:"approvalExpiresAt"`
}

type decisionView struct {
	Decision         string    `json:"decision"`
	ProposalRevision int       `json:"proposalRevision"`
	DecidedAt        time.Time `json:"decidedAt"`
}

type agentInfo struct {
	Definition string `json:"definition"`
	ModelMode  string `json:"modelMode"`
	Provider   string `json:"provider"`
}

// viewOf maps the capability projection. MCP never offers a decision:
// approval belongs to the registered browser client.
func viewOf(v customerservice.ExecutionView) executionView {
	out := executionView{ExecutionID: v.ExecutionID, EnvironmentID: v.EnvironmentID, ContactID: v.ContactID, State: v.State,
		ErrorCode: v.ErrorCode, DueAt: v.DueAt.UTC(), CreatedAt: v.CreatedAt.UTC(), AllowedActions: []string{}, FollowupID: v.FollowupID,
		Agent:           agentInfo{Definition: v.AgentDefinition, ModelMode: v.ModelMode, Provider: v.Provider},
		WorkflowVersion: v.WorkflowVersion, TraceID: v.TraceID}
	if p := v.Proposal; p != nil {
		out.Proposal = &proposalView{Revision: p.Revision, Content: p.Content, ContentHash: p.ContentHash,
			CreatedAt: p.CreatedAt.UTC(), ApprovalExpiresAt: p.ApprovalExpiresAt.UTC()}
	}
	if d := v.Decision; d != nil {
		out.Decision = &decisionView{Decision: d.Decision, ProposalRevision: d.Revision, DecidedAt: d.DecidedAt.UTC()}
	}
	return out
}

// executionsGetInput is the typed view of executions_get.input.schema.json.
type executionsGetInput struct {
	ExecutionID string `json:"executionId"`
}

// addJourneyTools registers the P04 tools with the canonical schemas. There
// is deliberately no decision tool: approval belongs to the browser client.
func (a *Adapter) addJourneyTools() error {
	reg := func(name, title, desc string) (*mcp.Tool, error) {
		tool := a.profile.Tools[name]
		in, err := loadSchema(tool.Input)
		if err != nil {
			return nil, err
		}
		out, err := loadSchema(tool.Output)
		if err != nil {
			return nil, err
		}
		ann := tool.Annotations
		destructive, openWorld := ann["destructiveHint"], ann["openWorldHint"]
		return &mcp.Tool{Name: name, Title: title, Description: desc, InputSchema: in, OutputSchema: out,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: ann["readOnlyHint"], DestructiveHint: &destructive,
				IdempotentHint: ann["idempotentHint"], OpenWorldHint: &openWorld}}, nil
	}
	rt, err := reg(contracts.ToolFollowupsRequest, "Request follow-up",
		"Request a synthetic internal follow-up for one contact visible to the caller. Accepted durably and idempotent under requestId; "+
			"a human must approve the generated proposal in the web application before anything is scheduled. Sends nothing outside the platform.")
	if err != nil {
		return err
	}
	mcp.AddTool(a.server, rt, a.followupsRequest)
	gt, err := reg(contracts.ToolExecutionsGet, "Get execution",
		"Read the state of one follow-up execution visible to the caller: proposal, decision and outcome. Never returns the instruction. Read-only.")
	if err != nil {
		return err
	}
	mcp.AddTool(a.server, gt, a.executionsGet)
	return nil
}

// journeyErr maps capability errors to the profile's safe tool errors.
func (a *Adapter) journeyErr(ctx context.Context, op string, err error) toolError {
	switch {
	case errors.Is(err, customerservice.ErrInvalidInput), errors.Is(err, customerservice.ErrInvalidContactID):
		return a.toolErr("invalid_request")
	case errors.Is(err, customerservice.ErrTenantSelectionRequired):
		return a.toolErr("tenant_selection_required")
	case errors.Is(err, customerservice.ErrActionForbidden), errors.Is(err, customerservice.ErrApprovalClient):
		return a.toolErr("action_forbidden")
	case errors.Is(err, customerservice.ErrContactNotFound):
		return a.toolErr("contact_not_found")
	case errors.Is(err, customerservice.ErrExecutionNotFound):
		return a.toolErr("execution_not_found")
	case errors.Is(err, customerservice.ErrIdempotencyConflict):
		return a.toolErr("idempotency_conflict")
	case errors.Is(err, customerservice.ErrDueAtOutOfRange):
		return a.toolErr("due_at_out_of_range")
	}
	a.deps.Logger.ErrorContext(ctx, "dependency error", "operation", op, "error_kind", errorKind(err))
	return a.toolErr("service_unavailable")
}

func (a *Adapter) followupsRequest(ctx context.Context, _ *mcp.CallToolRequest, in followupsRequestInput) (*mcp.CallToolResult, executionAccepted, error) {
	inv, ok := invocationFrom(ctx)
	if !ok {
		return nil, executionAccepted{}, a.toolErr("internal_error")
	}
	r, err := a.deps.Contacts.RequestFollowup(ctx, inv.ac, customerservice.FollowupRequest{
		ContactID: in.ContactID, Instruction: in.Instruction, DueAt: in.DueAt, RequestID: in.RequestID})
	if err != nil {
		return nil, executionAccepted{}, a.journeyErr(ctx, "mcp.followups_request", err)
	}
	return nil, executionAccepted{ExecutionID: r.ExecutionID, State: r.State, StatusURL: r.StatusURL}, nil
}

func (a *Adapter) executionsGet(ctx context.Context, _ *mcp.CallToolRequest, in executionsGetInput) (*mcp.CallToolResult, executionView, error) {
	inv, ok := invocationFrom(ctx)
	if !ok {
		return nil, executionView{}, a.toolErr("internal_error")
	}
	v, err := a.deps.Contacts.GetExecution(ctx, inv.ac, in.ExecutionID)
	if err != nil {
		return nil, executionView{}, a.journeyErr(ctx, "mcp.executions_get", err)
	}
	out := viewOf(v)
	if b, _ := json.Marshal(out); len(b) > a.profile.Limits.MaxResultBytes {
		return nil, executionView{}, a.toolErr("internal_error")
	}
	return nil, out, nil
}
