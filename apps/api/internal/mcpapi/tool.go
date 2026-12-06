package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/contracts"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

var tracer = otel.Tracer("github.com/guiofsaints/rdv2-lab/apps/api/internal/mcpapi")

// contactsGetInput is the typed view of contracts/mcp/contacts_get.input.schema.json.
type contactsGetInput struct {
	ContactID string `json:"contactId"`
}

// contactView is the typed view of contracts/mcp/contacts_get.output.schema.json.
// Email is omitted (never null) when absent.
type contactView struct {
	ContactID   string  `json:"contactId"`
	DisplayName string  `json:"displayName"`
	Email       *string `json:"email,omitempty"`
}

// toolError is the safe tool execution error (tool-error.schema.json). Its
// Error text is its JSON form, so the SDK's error content is the contract.
type toolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e toolError) Error() string {
	b, _ := json.Marshal(e)
	return string(b)
}

func (a *Adapter) toolErr(code string) toolError {
	return toolError{Code: code, Message: a.profile.Errors[code]}
}

// contactsGet maps the shared capability operation to MCP. It runs only
// after the SDK validated the arguments against the canonical input schema.
func (a *Adapter) contactsGet(ctx context.Context, _ *mcp.CallToolRequest, in contactsGetInput) (*mcp.CallToolResult, contactView, error) {
	inv, ok := invocationFrom(ctx)
	if !ok {
		return nil, contactView{}, a.toolErr("internal_error")
	}
	v, err := a.deps.Contacts.GetContact(ctx, inv.ac, in.ContactID)
	switch {
	case err == nil:
		out := contactView{ContactID: v.ContactID, DisplayName: v.DisplayName, Email: v.Email}
		if b, _ := json.Marshal(out); len(b) > a.profile.Limits.MaxResultBytes {
			return nil, contactView{}, a.toolErr("internal_error")
		}
		return nil, out, nil
	case errors.Is(err, customerservice.ErrContactNotFound):
		return nil, contactView{}, a.toolErr("contact_not_found")
	case errors.Is(err, customerservice.ErrActionForbidden):
		return nil, contactView{}, a.toolErr("action_forbidden")
	case errors.Is(err, customerservice.ErrTenantSelectionRequired):
		return nil, contactView{}, a.toolErr("tenant_selection_required")
	case errors.Is(err, customerservice.ErrInvalidContactID):
		return nil, contactView{}, a.toolErr("invalid_request")
	default:
		a.deps.Logger.ErrorContext(ctx, "dependency error", "operation", "mcp.contacts_get", "error_kind", errorKind(err))
		return nil, contactView{}, a.toolErr("internal_error")
	}
}

func errorKind(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "dependency"
	}
}

// middleware wraps SDK dispatch for every received method: per-request tool
// filtering for tools/list, sanitized results for tools/call, and bounded
// telemetry. Protocol framing, version agreement and header checks stay in
// the SDK.
func (a *Adapter) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		start := time.Now()
		ctx, span := tracer.Start(ctx, "mcp "+method)
		defer span.End()
		tool := ""
		if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok {
			tool = "unknown"
			if _, known := contracts.ToolPolicy[p.Name]; known {
				tool = p.Name
			}
		}
		span.SetAttributes(attribute.String("rpc.system", "mcp"), attribute.String("rdv2.mcp.method", method))
		if tool != "" {
			span.SetAttributes(attribute.String("rdv2.mcp.tool", tool))
		}
		var (
			res     mcp.Result
			err     error
			outcome string
		)
		switch method {
		case "tools/list":
			res, err = next(ctx, method, req)
			if err == nil {
				res, outcome, err = a.filterTools(ctx, res)
			}
		case "tools/call":
			res, err = next(ctx, method, req)
			res, outcome, err = a.sanitizeCall(res, err)
		default:
			res, err = next(ctx, method, req)
		}
		if outcome == "" {
			outcome = "ok"
			if err != nil {
				outcome = "protocol_error"
			}
		}
		if err != nil {
			err = sanitizeProtocolError(err)
		}
		span.SetAttributes(attribute.String("rdv2.mcp.outcome", outcome))
		if outcome == "internal_error" {
			span.SetStatus(codes.Error, "internal error")
		}
		a.deps.Logger.InfoContext(ctx, "mcp request", "method", method, "tool", tool, "outcome", outcome,
			"duration_ms", time.Since(start).Milliseconds())
		return res, err
	}
}

// filterTools returns a copy of the list holding only the tools whose
// pinned actions the caller's current authority resolves to (followups_request
// also needs contacts:read, as the capability does). No selection, several
// memberships without a selector or an unauthorized selector yield an empty
// list; a store failure is a protocol error, never an empty success. Every
// tool is still re-authorized on each call: hiding it is not access control.
func (a *Adapter) filterTools(ctx context.Context, res mcp.Result) (mcp.Result, string, error) {
	lr, ok := res.(*mcp.ListToolsResult)
	inv, ok2 := invocationFrom(ctx)
	if !ok || !ok2 {
		return nil, "internal_error", errInternal
	}
	var m authz.Membership
	resolved := false
	m, err := a.deps.Authority.Resolve(ctx, inv.ac)
	switch {
	case err == nil:
		resolved = true
	case errors.Is(err, authz.ErrNoTenant), errors.Is(err, authz.ErrTenantSelectionRequired):
	default:
		a.deps.Logger.ErrorContext(ctx, "dependency error", "operation", "mcp.tools/list", "error_kind", errorKind(err))
		return nil, "internal_error", errInternal
	}
	out := *lr
	out.Tools = []*mcp.Tool{}
	for _, t := range lr.Tools {
		pol, known := contracts.ToolPolicy[t.Name]
		if !resolved || !known || !m.Has(pol.Action) {
			continue
		}
		if t.Name == contracts.ToolFollowupsRequest && !m.Has(authz.ActionContactsRead) {
			continue
		}
		out.Tools = append(out.Tools, t)
	}
	if len(out.Tools) > 0 {
		return &out, "listed", nil
	}
	return &out, "filtered", nil
}

var errInternal = &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "Internal error"}

// sanitizeCall keeps approved tool errors, replaces any other tool error
// (SDK argument validation or decoding text can echo input) with
// invalid_request, and maps unexpected failures to a generic protocol error.
func (a *Adapter) sanitizeCall(res mcp.Result, err error) (mcp.Result, string, error) {
	if err != nil {
		var werr *jsonrpc.Error
		if errors.As(err, &werr) && werr.Code != jsonrpc.CodeInternalError {
			return nil, "protocol_error", err
		}
		return nil, "internal_error", errInternal
	}
	cr, ok := res.(*mcp.CallToolResult)
	if !ok || cr == nil {
		return nil, "internal_error", errInternal
	}
	if !cr.IsError {
		return cr, "allowed", nil
	}
	var te toolError
	if !errors.As(cr.GetError(), &te) || a.profile.Errors[te.Code] != te.Message {
		te = a.toolErr("invalid_request")
	}
	safe := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: te.Error()}}, IsError: true}
	return safe, te.Code, nil
}

// sanitizeProtocolError keeps the JSON-RPC code and data the protocol
// requires and replaces free-form messages, which can echo request input.
func sanitizeProtocolError(err error) error {
	var werr *jsonrpc.Error
	if !errors.As(err, &werr) {
		return errInternal
	}
	msg := "Internal error"
	switch werr.Code {
	case jsonrpc.CodeInvalidParams:
		msg = "Invalid params"
	case jsonrpc.CodeMethodNotFound:
		msg = "Method not found"
	case jsonrpc.CodeInvalidRequest:
		msg = "Invalid request"
	case mcp.CodeUnsupportedProtocolVersion:
		msg = "Unsupported protocol version"
	}
	return &jsonrpc.Error{Code: werr.Code, Message: msg, Data: werr.Data}
}
