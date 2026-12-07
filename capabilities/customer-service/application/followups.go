package application

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
)

// Journey configures the durable follow-up journey (RDV2-WS-P04). Every
// value comes from trusted configuration, never from a request.
type Journey struct {
	Store ports.Followups
	// EnvironmentID is the selected environment; it is part of every row,
	// command identity and workflow reference.
	EnvironmentID string
	// ApproverClientID is the registered browser client allowed to decide.
	ApproverClientID string
	// Agent pins: definition ref, prompt version, provider and workflow.
	AgentDefinition, PromptVersion, Provider, WorkflowVersion string
	// Model is the provider used by the preparation step.
	Model maestro.ModelProvider
	// ModelMode (mock or vertex) and ModelID are pinned on each accepted
	// execution with BudgetVersion, the prompt and the tool allowlist.
	ModelMode, ModelID string
	// Prompt is the versioned prompt text sent to a live provider.
	Prompt string
	// Rates prices live observations; nil means cost unknown (never zero).
	Rates *maestro.RateCard
	// BeforeDispatch is a test-only crash/pause boundary after the final
	// local authorization and before transport (nil in production).
	BeforeDispatch func(ctx context.Context, executionID string)
	// DispatchProcess is this process's identity (procid), recorded with
	// every live dispatch it confirms; live dispatch is refused without it.
	DispatchProcess string
}

// FollowupRequest is the application input of RequestFollowup.
type FollowupRequest struct {
	ContactID   string
	Instruction string
	DueAt       string
	RequestID   string
}

// FollowupDecision is the application input of DecideFollowup.
type FollowupDecision struct {
	ExecutionID      string
	ProposalRevision int
	Decision         string
	RequestID        string
}

// ExecutionAccepted is the result of an accepted or replayed command.
type ExecutionAccepted struct {
	ExecutionID string
	State       string
	StatusURL   string
}

// ProposalView, DecisionView and ExecutionView are bounded projections.
type ProposalView struct {
	Revision                     int
	Content, ContentHash         string
	CreatedAt, ApprovalExpiresAt time.Time
}

// DecisionView is the accepted decision.
type DecisionView struct {
	Decision  string
	Revision  int
	DecidedAt time.Time
}

// ExecutionView is the authorized execution projection.
type ExecutionView struct {
	ExecutionID, EnvironmentID, ContactID, State, ErrorCode string
	DueAt, CreatedAt                                        time.Time
	Proposal                                                *ProposalView
	Decision                                                *DecisionView
	AllowedActions                                          []string
	FollowupID                                              string
	AgentDefinition, ModelMode, Provider, WorkflowVersion   string
	TraceID                                                 string
}

// Errors of the journey (aliases of the domain sentinels).
var (
	ErrInvalidInput        = domain.ErrInvalidFollowup
	ErrExecutionNotFound   = domain.ErrExecutionNotFound
	ErrIdempotencyConflict = domain.ErrIdempotencyConflict
	ErrDecisionConflict    = domain.ErrDecisionConflict
	ErrRevisionConflict    = domain.ErrRevisionConflict
	ErrApprovalExpired     = domain.ErrApprovalExpired
	ErrNotAwaitingDecision = domain.ErrNotAwaitingDecision
	ErrDueAtOutOfRange     = domain.ErrDueAtOutOfRange
	ErrApprovalClient      = domain.ErrApprovalClient
	ErrJourneyUnavailable  = errors.New("follow-up journey not configured")
)

// StartPayload is the bounded workflow.start outbox payload (version 1).
type StartPayload struct {
	Version         int                `json:"version"`
	Ref             ports.ExecutionRef `json:"ref"`
	WorkflowID      string             `json:"workflowId"`
	AgentDefinition string             `json:"agentDefinition"`
	WorkflowVersion string             `json:"workflowVersion"`
	TraceID         string             `json:"traceId,omitempty"`
}

// DecisionPayload is the bounded workflow.decision outbox payload. It is a
// notification reference only: the resolver reads the decision from the
// database, so the payload can never grant approval.
type DecisionPayload struct {
	Version    int                `json:"version"`
	Ref        ports.ExecutionRef `json:"ref"`
	WorkflowID string             `json:"workflowId"`
	RunID      string             `json:"runId,omitempty"`
	DecisionID string             `json:"decisionId"`
	CommandID  string             `json:"commandId"`
	Revision   int                `json:"proposalRevision"`
}

// WorkflowID derives the stable workflow identity rdv2:<env>:followup:<execution>.
func WorkflowID(env, executionID string) string { return "rdv2:" + env + ":followup:" + executionID }

// StatusURL is the same-origin status resource of an execution.
func StatusURL(executionID string) string { return "/api/v1/executions/" + executionID }

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func traceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.TraceID().IsValid() {
		return sc.TraceID().String()
	}
	return ""
}

func (s Service) journey() (Journey, error) {
	if s.Journey == nil || s.Journey.Store == nil {
		return Journey{}, ErrJourneyUnavailable
	}
	return *s.Journey, nil
}

// resolveFor resolves current authority and requires every action, before
// any record-specific lookup.
func (s Service) resolveFor(ctx context.Context, ac authz.AuthContext, actions ...string) (authz.Membership, error) {
	m, err := s.Authority.Resolve(ctx, ac)
	switch {
	case errors.Is(err, authz.ErrTenantSelectionRequired):
		return m, ErrTenantSelectionRequired
	case errors.Is(err, authz.ErrNoTenant):
		return m, ErrActionForbidden
	case err != nil:
		return m, err
	}
	for _, a := range actions {
		if !m.Has(a) {
			return m, ErrActionForbidden
		}
	}
	return m, nil
}

// contactVisible applies the contact record policy for the membership.
func (s Service) contactVisible(ctx context.Context, m authz.Membership, subject, contactID string) (bool, error) {
	c, found, err := s.Contacts.GetContact(ctx, m.TenantID, contactID, domain.AssigneeFilter(m, subject))
	if err != nil {
		return false, err
	}
	return found && domain.Visible(m, subject, c), nil
}

func span(ctx context.Context, name string) (context.Context, func(*error)) {
	ctx, sp := tracer.Start(ctx, "customer_service."+name)
	return ctx, func(err *error) {
		sp.SetAttributes(attribute.String("rdv2.authz.outcome", journeyOutcome(*err)))
		if journeyOutcome(*err) == "error" {
			sp.SetStatus(codes.Error, "dependency error")
		}
		sp.End()
	}
}

// RequestFollowup authorizes and durably accepts one follow-up request.
func (s Service) RequestFollowup(ctx context.Context, ac authz.AuthContext, in FollowupRequest) (out ExecutionAccepted, err error) {
	ctx, end := span(ctx, "RequestFollowup")
	defer end(&err)
	j, err := s.journey()
	if err != nil {
		return out, err
	}
	if !domain.ValidUUID(in.ContactID) || !domain.ValidUUID(in.RequestID) || !domain.ValidInstruction(in.Instruction) {
		return out, ErrInvalidInput
	}
	due, err := domain.ParseDueAt(in.DueAt)
	if err != nil {
		return out, ErrInvalidInput
	}
	m, err := s.resolveFor(ctx, ac, authz.ActionFollowupsRequest, authz.ActionContactsRead)
	if err != nil {
		return out, err
	}
	ok, err := s.contactVisible(ctx, m, ac.Subject(), in.ContactID)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, ErrContactNotFound
	}
	execID := newID()
	hash := domain.RequestHash(j.EnvironmentID, m.TenantID, ac.Subject(), in.ContactID, due, in.Instruction)
	ref := ports.ExecutionRef{EnvironmentID: j.EnvironmentID, TenantID: m.TenantID, ExecutionID: execID, SubjectID: ac.Subject(), RequestHash: hash}
	wf := WorkflowID(j.EnvironmentID, execID)
	tid := traceID(ctx)
	payload, _ := json.Marshal(StartPayload{Version: 1, Ref: ref, WorkflowID: wf, AgentDefinition: j.AgentDefinition,
		WorkflowVersion: j.WorkflowVersion, TraceID: tid})
	acc, err := j.Store.AcceptRequest(ctx, ports.NewExecution{
		ExecutionID: execID, RequestID: in.RequestID, EnvironmentID: j.EnvironmentID, TenantID: m.TenantID,
		SubjectID: ac.Subject(), ClientID: ac.ClientID(), ContactID: in.ContactID, Instruction: in.Instruction, DueAt: due,
		RequestHash: hash, Delegation: domain.Delegation{Actions: slices.Clone(m.Actions), RecordScope: m.RecordScope},
		AgentDefinition: j.AgentDefinition, Provider: j.Provider, WorkflowVersion: j.WorkflowVersion, WorkflowID: wf,
		TraceID: tid, StartPayload: payload, ModelMode: j.mode(), ModelID: j.ModelID, BudgetVersion: domain.BudgetVersion,
		PromptVersion: j.PromptVersion, ToolAllowlist: slices.Clone(domain.AgentTools), RateVersion: j.rateVersion(),
	})
	if err != nil {
		return out, err
	}
	correlate(ctx, acc.ExecutionID)
	return ExecutionAccepted{ExecutionID: acc.ExecutionID, State: acc.State, StatusURL: StatusURL(acc.ExecutionID)}, nil
}

// correlate tags the current span with an authorized execution ID (trace
// correlation only; never a metric label).
func correlate(ctx context.Context, executionID string) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("rdv2.execution.id", executionID))
}

// GetExecution returns the authorized execution projection from PostgreSQL.
func (s Service) GetExecution(ctx context.Context, ac authz.AuthContext, executionID string) (out ExecutionView, err error) {
	ctx, end := span(ctx, "GetExecution")
	defer end(&err)
	j, err := s.journey()
	if err != nil {
		return out, err
	}
	if !domain.ValidUUID(executionID) {
		return out, ErrInvalidInput
	}
	m, err := s.resolveFor(ctx, ac, authz.ActionExecutionsRead)
	if err != nil {
		return out, err
	}
	e, err := j.Store.Load(ctx, j.EnvironmentID, m.TenantID, executionID)
	if err != nil {
		return out, err
	}
	ok, err := s.contactVisible(ctx, m, ac.Subject(), e.ContactID)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, ErrExecutionNotFound
	}
	correlate(ctx, e.ExecutionID)
	return view(e, m, ac, j), nil
}

func view(e ports.Execution, m authz.Membership, ac authz.AuthContext, j Journey) ExecutionView {
	v := ExecutionView{ExecutionID: e.ExecutionID, EnvironmentID: e.EnvironmentID, ContactID: e.ContactID, State: e.State,
		ErrorCode: e.ErrorCode, DueAt: e.DueAt, CreatedAt: e.CreatedAt, FollowupID: e.FollowupID, AllowedActions: []string{},
		AgentDefinition: e.AgentDefinition, ModelMode: e.ModelMode, Provider: e.Provider, WorkflowVersion: e.WorkflowVersion,
		TraceID: e.TraceID}
	if p := e.Proposal; p != nil {
		v.Proposal = &ProposalView{Revision: p.Revision, Content: p.Content, ContentHash: p.ContentHash, CreatedAt: p.CreatedAt,
			ApprovalExpiresAt: p.ApprovalExpiresAt}
		if e.State == domain.StateAwaitingApproval && e.Decision == nil && e.Now.Before(p.ApprovalExpiresAt) &&
			m.Has(authz.ActionFollowupsApprove) && ac.ClientID() == j.ApproverClientID {
			v.AllowedActions = []string{domain.DecisionApprove, domain.DecisionReject}
		}
	}
	if d := e.Decision; d != nil {
		v.Decision = &DecisionView{Decision: d.Outcome, Revision: d.Revision, DecidedAt: d.AcceptedAt}
	}
	return v
}

// DecideFollowup records the human decision on the exact proposal revision.
func (s Service) DecideFollowup(ctx context.Context, ac authz.AuthContext, in FollowupDecision) (out ExecutionAccepted, err error) {
	ctx, end := span(ctx, "DecideFollowup")
	defer end(&err)
	j, err := s.journey()
	if err != nil {
		return out, err
	}
	if !domain.ValidUUID(in.ExecutionID) || !domain.ValidUUID(in.RequestID) || in.ProposalRevision < 1 ||
		(in.Decision != domain.DecisionApprove && in.Decision != domain.DecisionReject) {
		return out, ErrInvalidInput
	}
	m, err := s.resolveFor(ctx, ac, authz.ActionFollowupsApprove)
	if err != nil {
		if errors.Is(err, ErrActionForbidden) {
			s.auditDenial(ctx, j, ac, in.ExecutionID, "action_forbidden")
		}
		return out, err
	}
	// Only a live user of the registered browser client may decide: the
	// product agent, the MCP client or a service credential never can.
	if j.ApproverClientID == "" || ac.ClientID() != j.ApproverClientID {
		s.auditDenial(ctx, j, ac, in.ExecutionID, "approval_client")
		return out, ErrApprovalClient
	}
	e, err := j.Store.Load(ctx, j.EnvironmentID, m.TenantID, in.ExecutionID)
	if err != nil {
		return out, err
	}
	ok, err := s.contactVisible(ctx, m, ac.Subject(), e.ContactID)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, ErrExecutionNotFound
	}
	correlate(ctx, e.ExecutionID)
	ref := ports.ExecutionRef{EnvironmentID: e.EnvironmentID, TenantID: e.TenantID, ExecutionID: e.ExecutionID,
		SubjectID: e.SubjectID, RequestHash: e.RequestHash}
	decisionID := newID()
	acc, err := j.Store.Decide(ctx, ports.NewDecision{
		DecisionID: decisionID, RequestID: in.RequestID, EnvironmentID: j.EnvironmentID, TenantID: m.TenantID,
		ExecutionID: in.ExecutionID, SubjectID: ac.Subject(), ClientID: ac.ClientID(), Revision: in.ProposalRevision,
		Decision: in.Decision, RequestHash: domain.DecisionHash(j.EnvironmentID, m.TenantID, ac.Subject(), in.ExecutionID, in.ProposalRevision, in.Decision),
		DecisionPayload: func(workflowID, runID string) []byte {
			b, _ := json.Marshal(DecisionPayload{Version: 1, Ref: ref, WorkflowID: workflowID, RunID: runID,
				DecisionID: decisionID, CommandID: in.RequestID, Revision: in.ProposalRevision})
			return b
		},
	})
	if reason := denialReason(err); reason != "" {
		s.auditDenial(ctx, j, ac, in.ExecutionID, reason)
	}
	if err != nil {
		return out, err
	}
	if !acc.Replayed && e.Proposal != nil {
		recordApprovalWait(ctx, in.Decision, e.Now.Sub(e.Proposal.CreatedAt))
	}
	return ExecutionAccepted{ExecutionID: acc.ExecutionID, State: acc.State, StatusURL: StatusURL(acc.ExecutionID)}, nil
}

// denialReason maps a decision rejected by arbitration to its audit reason.
func denialReason(err error) string {
	switch {
	case errors.Is(err, ErrApprovalExpired):
		return "approval_expired"
	case errors.Is(err, ErrRevisionConflict):
		return "revision_conflict"
	case errors.Is(err, ErrDecisionConflict):
		return "decision_conflict"
	case errors.Is(err, ErrNotAwaitingDecision):
		return "not_awaiting_decision"
	}
	return ""
}

// auditDenial durably records a denied decision, in its own transaction,
// only when the execution resolves safely inside the caller's environment,
// tenant and visible scope (an active membership with executions:read or
// followups:approve, and the contact visible to the caller). Otherwise it
// records nothing: no fabricated attribution, no event on a foreign
// execution, no disclosure of its existence. Audit unavailability never
// turns a denial into success; it is reported to the trace.
func (s Service) auditDenial(ctx context.Context, j Journey, ac authz.AuthContext, executionID, reason string) {
	m, err := s.Authority.Resolve(ctx, ac)
	if err != nil || (!m.Has(authz.ActionExecutionsRead) && !m.Has(authz.ActionFollowupsApprove)) {
		return
	}
	e, err := j.Store.Load(ctx, j.EnvironmentID, m.TenantID, executionID)
	if err != nil {
		return
	}
	if ok, err := s.contactVisible(ctx, m, ac.Subject(), e.ContactID); err != nil || !ok {
		return
	}
	if err := j.Store.RecordDenial(ctx, j.EnvironmentID, m.TenantID, executionID, ac.Subject(), ac.ClientID(), reason); err != nil {
		trace.SpanFromContext(ctx).AddEvent("rdv2.audit.denial_not_recorded")
	}
}

func journeyOutcome(err error) string {
	switch {
	case err == nil:
		return "allowed"
	case errors.Is(err, ErrExecutionNotFound), errors.Is(err, ErrContactNotFound):
		return "not_found"
	case errors.Is(err, ErrActionForbidden), errors.Is(err, ErrApprovalClient):
		return "action_forbidden"
	case errors.Is(err, ErrTenantSelectionRequired):
		return "tenant_selection_required"
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrDueAtOutOfRange):
		return "invalid_input"
	case errors.Is(err, ErrIdempotencyConflict), errors.Is(err, ErrDecisionConflict), errors.Is(err, ErrRevisionConflict),
		errors.Is(err, ErrApprovalExpired), errors.Is(err, ErrNotAwaitingDecision):
		return "conflict"
	default:
		return "error"
	}
}

// ---------------------------------------------------------------------------
// Worker-facing operations. They accept a validated execution reference,
// load the persisted delegation and never trust workflow input for authority.
// ---------------------------------------------------------------------------

// Step outcomes returned to the workflow.
const (
	OutcomePending  = "pending"
	OutcomeApproved = "approved"
)

// StepResult is the bounded result of a worker operation.
type StepResult struct {
	State      string    `json:"state"`
	Outcome    string    `json:"outcome,omitempty"`
	ErrorCode  string    `json:"errorCode,omitempty"`
	Revision   int       `json:"revision,omitempty"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	DueAt      time.Time `json:"dueAt,omitzero"`
	FollowupID string    `json:"followupId,omitempty"`
}

// ErrNonRetryable marks worker errors that retries cannot fix.
var ErrNonRetryable = errors.New("non-retryable")

func nonRetryable(err error) error { return fmt.Errorf("%w: %w", ErrNonRetryable, err) }

func classify(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrReferenceMismatch), errors.Is(err, domain.ErrExecutionNotFound),
		errors.Is(err, domain.ErrNotAwaitingDecision):
		return nonRetryable(err)
	}
	return err
}

func (j Journey) checkRef(ref ports.ExecutionRef) error {
	if ref.EnvironmentID != j.EnvironmentID || !domain.ValidUUID(ref.ExecutionID) || !domain.ValidUUID(ref.TenantID) ||
		ref.SubjectID == "" || ref.RequestHash == "" {
		return nonRetryable(domain.ErrReferenceMismatch)
	}
	return nil
}

// LoadExecution validates the reference and returns the current state.
func (s Service) LoadExecution(ctx context.Context, ref ports.ExecutionRef) (StepResult, error) {
	j, err := s.journey()
	if err != nil {
		return StepResult{}, err
	}
	if err := j.checkRef(ref); err != nil {
		return StepResult{}, err
	}
	e, err := j.Store.LoadRef(ctx, ref)
	if err != nil {
		return StepResult{}, classify(err)
	}
	if e.AgentDefinition != j.AgentDefinition || e.WorkflowVersion != j.WorkflowVersion {
		// No hot reload: this worker does not serve another pinned version.
		return StepResult{}, nonRetryable(domain.ErrReferenceMismatch)
	}
	r := StepResult{State: e.State, ErrorCode: e.ErrorCode, DueAt: e.DueAt, FollowupID: e.FollowupID}
	if e.Proposal != nil {
		r.Revision, r.ExpiresAt = e.Proposal.Revision, e.Proposal.ApprovalExpiresAt
	}
	return r, nil
}

// delegatedAuth reconstructs the trusted context of the execution from its
// persisted delegation, intersected with the agent's tool allowlist.
func delegatedAuth(e ports.Execution) authz.AuthContext {
	var bound []string
	for _, a := range domain.AgentTools {
		if slices.Contains(e.Delegation.Actions, a) {
			bound = append(bound, a)
		}
	}
	return authz.NewAuthContext(e.SubjectID, e.ClientID, e.TenantID, bound)
}

// PrepareProposal runs the fixed, bounded preparation path: one authorized
// contact read through the trusted ToolInvoker and one model call, each
// reserved durably (attempt, step, input/output units, usage observation)
// before invocation, then the immutable proposal publication. A live
// execution holds its study-wide permit from StartPreparation on.
func (s Service) PrepareProposal(ctx context.Context, ref ports.ExecutionRef) (out StepResult, err error) {
	ctx, end := stepSpan(ctx, "prepare", ref)
	defer func() { end(out, err) }()
	j, err := s.journey()
	if err != nil {
		return StepResult{}, err
	}
	if err := j.checkRef(ref); err != nil {
		return StepResult{}, err
	}
	e, err := j.Store.StartPreparation(ctx, ref)
	if err != nil {
		return StepResult{}, classify(err)
	}
	if done, r := preparedOrTerminal(e); done {
		return r, nil
	}
	if e.ModelMode != j.mode() || (e.ModelMode == domain.ModeVertex && e.ModelID != j.ModelID) {
		// This worker serves another model configuration: never widen or
		// swap the pinned one of an accepted execution.
		return StepResult{}, nonRetryable(domain.ErrReferenceMismatch)
	}
	// Step 1: registered tool (contact read), result reused when present
	// (a changed contact is never re-read once a result is persisted).
	facts := map[string]string{}
	if a, err := j.Store.SucceededAttempt(ctx, ref, "tool"); err != nil {
		return StepResult{}, err
	} else if a != nil {
		if err := json.Unmarshal(a.Result, &facts); err != nil {
			return StepResult{}, err
		}
	} else {
		att, err := j.Store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "tool", Owner: newID(), Tool: "contacts.read"})
		if err != nil {
			return s.afterReserve(ctx, j, ref, err)
		}
		callCtx, cancel := context.WithDeadline(ctx, att.Deadline)
		callCtx, sp := tracer.Start(callCtx, "maestro.tool.invoke", trace.WithAttributes(attribute.String("rdv2.tool.name", toolContactsRead),
			attribute.Int("rdv2.attempt.ordinal", att.Ordinal)))
		res, terr := s.Tools(e).Invoke(callCtx, delegatedAuth(e), maestro.ToolCall{Name: toolContactsRead, ContactID: e.ContactID,
			Fields: []string{"displayName"}})
		sp.SetAttributes(attribute.String("rdv2.outcome", journeyOutcome(terr)))
		sp.End()
		cancel()
		if terr != nil {
			_ = j.Store.CompleteAttempt(ctx, ref, att, ports.AttemptOutcome{State: domain.AttemptFailed, Code: journeyOutcome(terr)})
			if errors.Is(terr, ErrContactNotFound) || errors.Is(terr, ErrActionForbidden) || errors.Is(terr, maestro.ErrToolDenied) {
				return s.failWith(ctx, j, ref, domain.ErrorAuthorityRevoked)
			}
			return StepResult{}, terr
		}
		facts = res.Facts
		b, _ := json.Marshal(facts)
		if err := j.Store.CompleteAttempt(ctx, ref, att, ports.AttemptOutcome{State: domain.AttemptSucceeded, Code: "ok", Result: b}); err != nil {
			return StepResult{}, err
		}
	}
	// Step 2: model call, result reused when present (no new provider call).
	var winner ports.Attempt
	var content string
	if a, err := j.Store.SucceededAttempt(ctx, ref, "model"); err != nil {
		return StepResult{}, err
	} else if a != nil {
		var res struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(a.Result, &res); err != nil {
			return StepResult{}, err
		}
		winner, content = *a, res.Text
	} else {
		in := maestro.ModelInput{PromptVersion: j.PromptVersion, Prompt: j.Prompt, Instruction: e.Instruction, Context: facts,
			MaxOutputTokens: domain.MaxOutputTokens}
		in.MaxInputUnits = maestro.InputUpperBound(in)
		att, err := j.Store.ReserveAttempt(ctx, ref, ports.Reservation{Kind: "model", Owner: newID(), OutputUnits: domain.MaxOutputTokens,
			InputUnits: in.MaxInputUnits})
		if err != nil {
			return s.afterReserve(ctx, j, ref, err)
		}
		if e.ModelMode == domain.ModeVertex {
			if err := j.Store.ConfirmDispatch(ctx, ref, att, j.DispatchProcess); err != nil {
				return s.afterReserve(ctx, j, ref, err)
			}
		}
		if j.BeforeDispatch != nil {
			j.BeforeDispatch(ctx, ref.ExecutionID)
		}
		// The call deadline is min(30 s, remaining preparation time), both
		// persisted in the attempt deadline by the reservation.
		callCtx, cancel := context.WithDeadline(ctx, att.Deadline)
		started := time.Now()
		callCtx, sp := tracer.Start(callCtx, "maestro.model.generate", trace.WithAttributes(attribute.String("rdv2.model.mode", e.ModelMode),
			attribute.Int("rdv2.attempt.ordinal", att.Ordinal)))
		res, merr := j.Model.Generate(callCtx, in)
		cancel()
		if merr == nil && !validProposal(res.Text) {
			merr = &maestro.CallError{Outcome: maestro.OutcomeFailed, Code: "invalid_output", RequestID: res.RequestID, Usage: res.Usage}
		}
		o := ports.AttemptOutcome{State: domain.AttemptSucceeded, Code: "ok", RequestID: res.RequestID, Usage: res.Usage}
		if merr != nil {
			var code string
			o.State, code, o.Usage, o.RequestID = maestro.Classify(merr)
			o.Code = code
		}
		j.price(&o)
		recordModelCall(ctx, e.ModelMode, o.State, time.Since(started))
		sp.SetAttributes(attribute.String("rdv2.outcome", o.State))
		sp.End()
		if merr == nil {
			b, _ := json.Marshal(map[string]string{"text": res.Text, "provider": res.Provider, "requestId": res.RequestID})
			o.Result = b
		}
		cerr := j.Store.CompleteAttempt(ctx, ref, att, o)
		if cerr != nil && !errors.Is(cerr, domain.ErrStaleAttempt) {
			return StepResult{}, cerr
		}
		if overReserved(o.Usage, att, in) {
			// The provider reported more than the conservative bound: keep
			// the observation and stop further attempts.
			return s.failWith(ctx, j, ref, domain.ErrorBudgetExhausted)
		}
		if errors.Is(cerr, domain.ErrStaleAttempt) {
			// Fenced (deadline passed or superseded): the persisted outcome
			// decides; a late result never publishes a proposal.
			return s.LoadExecution(ctx, ref)
		}
		if merr != nil {
			if e.ModelMode == domain.ModeVertex && o.State == domain.AttemptUnknown {
				// Live uncertainty: no further call; the terminal transition
				// blocks the permit until an attributable resolution.
				return s.failWith(ctx, j, ref, domain.ErrorPreparationFailed)
			}
			return StepResult{}, merr
		}
		winner, content = att, res.Text
	}
	p, err := j.Store.PublishProposal(ctx, ref, winner, content)
	if errors.Is(err, domain.ErrPreparationExhausted) {
		return s.LoadExecution(ctx, ref)
	}
	if err != nil {
		return StepResult{}, classify(err)
	}
	return StepResult{State: domain.StateAwaitingApproval, Revision: p.Revision, ExpiresAt: p.ApprovalExpiresAt, DueAt: e.DueAt}, nil
}

// overReserved reports provider-reported usage above the reservation.
func overReserved(u maestro.Usage, a ports.Attempt, in maestro.ModelInput) bool {
	if u.Source != maestro.SourceProviderReported {
		return false
	}
	out := 0
	if u.OutputUnits != nil {
		out += *u.OutputUnits
	}
	if u.ReasoningUnits != nil {
		out += *u.ReasoningUnits
	}
	return (u.InputUnits != nil && *u.InputUnits > in.MaxInputUnits) || out > in.MaxOutputTokens
}

// price fills the cost of one observation from the pinned rate card:
// not applicable in mode mock, unknown without a rate card or quantities.
func (j Journey) price(o *ports.AttemptOutcome) {
	switch {
	case j.ModelMode == domain.ModeMock:
		o.CostStatus = maestro.CostNotApplicable
	case j.Rates == nil:
		o.CostStatus = maestro.CostUnknown
	default:
		amount, status := j.Rates.Estimate(o.Usage)
		o.CostStatus, o.RateVersion, o.Currency = status, j.Rates.Version, j.Rates.Currency
		if status == maestro.CostEstimated {
			o.AmountMicros = &amount
		} else {
			o.RateVersion, o.Currency = "", ""
		}
	}
}

func preparedOrTerminal(e ports.Execution) (bool, StepResult) {
	r := StepResult{State: e.State, ErrorCode: e.ErrorCode, DueAt: e.DueAt, FollowupID: e.FollowupID}
	if e.Proposal != nil {
		r.Revision, r.ExpiresAt = e.Proposal.Revision, e.Proposal.ApprovalExpiresAt
		return true, r
	}
	return domain.Terminal(e.State), r
}

func validProposal(s string) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= 1 && n <= domain.MaxProposalRunes
}

func (s Service) afterReserve(ctx context.Context, j Journey, ref ports.ExecutionRef, err error) (StepResult, error) {
	switch {
	case errors.Is(err, domain.ErrPreparationExhausted), errors.Is(err, domain.ErrStaleAttempt):
		// The bound was enforced durably; report the persisted outcome.
		return s.LoadExecution(ctx, ref)
	case errors.Is(err, domain.ErrAttemptUnresolved), errors.Is(err, domain.ErrLivePermit), errors.Is(err, domain.ErrDispatchFenced):
		// A live execution with an unresolved provider attempt (or without
		// its permit) issues no new call: fail it; the permit stays blocked.
		return s.failWith(ctx, j, ref, domain.ErrorPreparationFailed)
	}
	return StepResult{}, classify(err)
}

func (s Service) failWith(ctx context.Context, j Journey, ref ports.ExecutionRef, code string) (StepResult, error) {
	if _, err := j.Store.RecordFailure(ctx, ref, code, "system"); err != nil {
		return StepResult{}, err
	}
	return s.LoadExecution(ctx, ref)
}

// ResolveDecisionOrExpire runs the authoritative resolver (both the signal
// and the timer path call it).
func (s Service) ResolveDecisionOrExpire(ctx context.Context, ref ports.ExecutionRef) (out StepResult, err error) {
	ctx, end := stepSpan(ctx, "resolve", ref)
	defer func() { end(out, err) }()
	j, err := s.journey()
	if err != nil {
		return StepResult{}, err
	}
	if err := j.checkRef(ref); err != nil {
		return StepResult{}, err
	}
	r, err := j.Store.ResolveDecisionOrExpire(ctx, ref)
	if err != nil {
		return StepResult{}, classify(err)
	}
	return StepResult{State: r.State, Outcome: r.Outcome, ExpiresAt: r.ExpiresAt, DueAt: r.DueAt}, nil
}

// CompleteFollowup rechecks the due time and current authority and commits
// or retrieves the one internal follow-up.
func (s Service) CompleteFollowup(ctx context.Context, ref ports.ExecutionRef) (out StepResult, err error) {
	ctx, end := stepSpan(ctx, "complete", ref)
	defer func() { end(out, err) }()
	j, err := s.journey()
	if err != nil {
		return StepResult{}, err
	}
	if err := j.checkRef(ref); err != nil {
		return StepResult{}, err
	}
	c, err := j.Store.CompleteFollowup(ctx, ref, newID(), func(f ports.EffectFacts) bool {
		return f.InitiatorOK && f.ApproverOK && f.AgentDefinition == j.AgentDefinition &&
			domain.EffectAllowed(f.Initiator, f.Ceiling, f.InitiatorSubject, f.ContactAssignee) &&
			domain.ApprovalStillValid(f.Approver, f.ApproverSubject, f.ContactAssignee)
	})
	if err != nil {
		return StepResult{}, classify(err)
	}
	return StepResult{State: c.State, Outcome: c.Outcome, ErrorCode: c.ErrorCode, FollowupID: c.FollowupID, DueAt: c.DueAt}, nil
}

// RecordFailure establishes a guarded safe failure (never over success).
func (s Service) RecordFailure(ctx context.Context, ref ports.ExecutionRef, code string) (out StepResult, err error) {
	ctx, end := stepSpan(ctx, "fail", ref)
	defer func() { end(out, err) }()
	j, err := s.journey()
	if err != nil {
		return StepResult{}, err
	}
	if err := j.checkRef(ref); err != nil {
		return StepResult{}, err
	}
	if !slices.Contains(domain.FailureCodes, code) {
		return StepResult{}, nonRetryable(fmt.Errorf("unknown failure code"))
	}
	if _, err := j.Store.RecordFailure(ctx, ref, code, "system"); err != nil {
		return StepResult{}, classify(err)
	}
	return s.LoadExecution(ctx, ref)
}

// RecordWorkflowRun binds the started engine run to the execution once.
func (s Service) RecordWorkflowRun(ctx context.Context, ref ports.ExecutionRef, workflowID, runID string) error {
	j, err := s.journey()
	if err != nil {
		return err
	}
	if err := j.checkRef(ref); err != nil {
		return err
	}
	if workflowID != WorkflowID(j.EnvironmentID, ref.ExecutionID) {
		return nonRetryable(domain.ErrReferenceMismatch)
	}
	return classify(j.Store.RecordWorkflowRun(ctx, ref, workflowID, runID))
}

// ExecutionForRecovery loads one execution of this environment by its exact
// ID, in any state (operator recovery and start delivery).
func (s Service) ExecutionForRecovery(ctx context.Context, executionID string) (ports.Recovery, error) {
	j, err := s.journey()
	if err != nil {
		return ports.Recovery{}, err
	}
	return j.Store.FindForRecovery(ctx, j.EnvironmentID, executionID)
}

// LivePermitCase reads the live permit, engine binding and model attempts
// of one execution of this environment (operator recovery, read-only).
func (s Service) LivePermitCase(ctx context.Context, executionID string) (ports.PermitCase, error) {
	j, err := s.journey()
	if err != nil {
		return ports.PermitCase{}, err
	}
	return j.Store.LivePermitCase(ctx, j.EnvironmentID, executionID)
}

// ResolveLivePermit applies an operator resolution of an uncertain permit
// of this environment with the facts the recovery procedure verified (see
// ports.Followups.ResolveLivePermit).
func (s Service) ResolveLivePermit(ctx context.Context, r ports.PermitResolution) (string, error) {
	j, err := s.journey()
	if err != nil {
		return "", err
	}
	r.EnvironmentID = j.EnvironmentID
	return j.Store.ResolveLivePermit(ctx, r)
}

// OpenExecutions lists up to limit nonterminal executions of this
// environment, bound to an engine run or not.
func (s Service) OpenExecutions(ctx context.Context, limit int) ([]ports.Recovery, error) {
	j, err := s.journey()
	if err != nil {
		return nil, err
	}
	return j.Store.OpenExecutions(ctx, j.EnvironmentID, limit)
}

func (j Journey) mode() string {
	if j.ModelMode == "" {
		return domain.ModeMock
	}
	return j.ModelMode
}

func (j Journey) rateVersion() string {
	if j.Rates == nil || j.mode() == domain.ModeMock {
		return ""
	}
	return j.Rates.Version
}
