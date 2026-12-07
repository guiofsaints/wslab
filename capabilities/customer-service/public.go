// Package customerservice is the public facade of the customer-service
// reference capability (RDV2-WS-P02). Adapters depend on this facade only;
// its application package never imports it. RDV2-WS-P04 adds the durable
// follow-up journey: RequestFollowup, GetExecution and DecideFollowup for the
// HTTP/MCP adapters, and the Worker operations used only by trusted workflow
// activities and the outbox dispatcher (never public operations).
package customerservice

import (
	"context"
	"errors"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/application"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// AuthContext is the trusted, server-constructed invocation context.
type AuthContext = authz.AuthContext

// ContactView is the authorized contact projection (application type, not a
// wire DTO). Email is nil when the caller may not receive it.
type ContactView = application.ContactView

// Service is the capability's public interface.
type Service interface {
	GetContact(ctx context.Context, auth AuthContext, contactID string) (ContactView, error)
	RequestFollowup(ctx context.Context, auth AuthContext, input FollowupRequest) (ExecutionAccepted, error)
	GetExecution(ctx context.Context, auth AuthContext, executionID string) (ExecutionView, error)
	DecideFollowup(ctx context.Context, auth AuthContext, input FollowupDecision) (ExecutionAccepted, error)
	GetUsage(ctx context.Context, auth AuthContext, filter UsageFilter) (UsageSummary, error)
}

// Application types of the follow-up journey (not wire DTOs).
type (
	FollowupRequest   = application.FollowupRequest
	FollowupDecision  = application.FollowupDecision
	ExecutionAccepted = application.ExecutionAccepted
	ExecutionView     = application.ExecutionView
	ProposalView      = application.ProposalView
	DecisionView      = application.DecisionView
	// RDV2-WS-P05 usage read.
	UsageFilter    = application.UsageFilter
	UsageSummary   = application.UsageSummary
	UsageExecution = application.UsageExecution
	UsageTotal     = application.UsageTotal
	UsageCost      = application.UsageCost
	// ExecutionRef is the validated reference carried by workflow inputs and
	// outbox payloads.
	ExecutionRef = ports.ExecutionRef
	// StepResult is the bounded result of a worker operation.
	StepResult = application.StepResult
	// Execution is the persisted execution (operator diagnostics).
	Execution = ports.Execution
	// Recovery is an execution with its start command's delivery status.
	Recovery = ports.Recovery
	// Live permit recovery (RDV2-WS-P05-CORRECTIONS).
	PermitCase       = ports.PermitCase
	Dispatch         = ports.Dispatch
	PermitResolution = ports.PermitResolution
	RetirementFact   = ports.RetirementFact
	// Journey configures the follow-up operations.
	Journey = application.Journey
	// StartPayload and DecisionPayload are the outbox payloads (version 1).
	StartPayload    = application.StartPayload
	DecisionPayload = application.DecisionPayload
)

// Worker is the trusted, worker-facing facade used by workflow activities
// and the dispatcher. It is not exposed through HTTP or MCP.
type Worker interface {
	LoadExecution(ctx context.Context, ref ExecutionRef) (StepResult, error)
	PrepareProposal(ctx context.Context, ref ExecutionRef) (StepResult, error)
	ResolveDecisionOrExpire(ctx context.Context, ref ExecutionRef) (StepResult, error)
	CompleteFollowup(ctx context.Context, ref ExecutionRef) (StepResult, error)
	RecordFailure(ctx context.Context, ref ExecutionRef, code string) (StepResult, error)
	RecordWorkflowRun(ctx context.Context, ref ExecutionRef, workflowID, runID string) error
	ExecutionForRecovery(ctx context.Context, executionID string) (Recovery, error)
	OpenExecutions(ctx context.Context, limit int) ([]Recovery, error)
	LivePermitCase(ctx context.Context, executionID string) (PermitCase, error)
	ResolveLivePermit(ctx context.Context, r PermitResolution) (string, error)
}

// Step outcomes and states shared with the workflow adapter.
const (
	OutcomePending   = application.OutcomePending
	OutcomeApproved  = application.OutcomeApproved
	StateRequested   = domain.StateRequested
	StateRunning     = domain.StateRunning
	StateSucceeded   = domain.StateSucceeded
	StateRejected    = domain.StateRejected
	StateExpired     = domain.StateExpired
	StateFailed      = domain.StateFailed
	StateScheduled   = domain.StateScheduled
	StateAwaiting    = domain.StateAwaitingApproval
	ErrorStartFailed = domain.ErrorStartDeliveryFailed
	// ErrorCompletionFailed and ErrorFinalizationFailed are guarded failure codes.
	ErrorCompletionFailed   = domain.ErrorCompletionFailed
	ErrorPreparationFailed  = domain.ErrorPreparationFailed
	ErrorFinalizationFailed = domain.ErrorWorkflowFinalizationFailed
)

// Terminal reports whether an execution state is final.
func Terminal(state string) bool { return domain.Terminal(state) }

// WorkflowID derives rdv2:<env>:followup:<execution>.
func WorkflowID(env, executionID string) string { return application.WorkflowID(env, executionID) }

// Errors returned by Service.
var (
	ErrContactNotFound         = application.ErrContactNotFound
	ErrActionForbidden         = application.ErrActionForbidden
	ErrTenantSelectionRequired = application.ErrTenantSelectionRequired
	ErrInvalidContactID        = application.ErrInvalidContactID
	ErrInvalidInput            = application.ErrInvalidInput
	ErrExecutionNotFound       = application.ErrExecutionNotFound
	ErrIdempotencyConflict     = application.ErrIdempotencyConflict
	ErrDecisionConflict        = application.ErrDecisionConflict
	ErrRevisionConflict        = application.ErrRevisionConflict
	ErrApprovalExpired         = application.ErrApprovalExpired
	ErrNotAwaitingDecision     = application.ErrNotAwaitingDecision
	ErrDueAtOutOfRange         = application.ErrDueAtOutOfRange
	ErrApprovalClient          = application.ErrApprovalClient
	ErrNonRetryable            = application.ErrNonRetryable
	// ErrPermitRefused matches every refused permit resolution.
	ErrPermitRefused = domain.ErrPermitRefused
)

// PermitFinding is the bounded finding of a refused permit resolution, or "".
func PermitFinding(err error) string {
	var r *domain.PermitRefusal
	if errors.As(err, &r) {
		return r.Finding
	}
	return ""
}

// New wires the contact-only service with its outbound ports (manual composition).
func New(authority ports.Authority, contacts ports.Contacts) Service {
	return application.Service{Authority: authority, Contacts: contacts}
}

// Capability is the full service: public operations plus the worker facade.
type Capability interface {
	Service
	Worker
}

// NewWithJourney wires the service with the durable follow-up journey.
func NewWithJourney(authority ports.Authority, contacts ports.Contacts, journey Journey) Capability {
	return application.Service{Authority: authority, Contacts: contacts, Journey: &journey}
}
