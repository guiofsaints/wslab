package ports

import (
	"context"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// ExecutionRef is the validated, bounded reference carried by workflow
// inputs and outbox payloads. Every store operation re-checks it against the
// persisted execution before doing anything else.
type ExecutionRef struct {
	EnvironmentID string `json:"environmentId"`
	TenantID      string `json:"tenantId"`
	ExecutionID   string `json:"executionId"`
	SubjectID     string `json:"subjectId"`
	RequestHash   string `json:"requestHash"`
}

// NewExecution is a validated, authorized follow-up request.
type NewExecution struct {
	ExecutionID     string
	RequestID       string
	EnvironmentID   string
	TenantID        string
	SubjectID       string
	ClientID        string
	ContactID       string
	Instruction     string
	DueAt           time.Time
	RequestHash     string
	Delegation      domain.Delegation
	AgentDefinition string
	Provider        string
	WorkflowVersion string
	WorkflowID      string
	TraceID         string
	// StartPayload is the bounded workflow.start outbox payload.
	StartPayload []byte
}

// NewDecision is a validated, authorized decision command.
type NewDecision struct {
	DecisionID    string
	RequestID     string
	EnvironmentID string
	TenantID      string
	ExecutionID   string
	SubjectID     string
	ClientID      string
	Revision      int
	Decision      string
	RequestHash   string
	// DecisionPayload builds the bounded workflow.decision payload once the
	// execution's routing identity is known under the lock.
	DecisionPayload func(workflowID, runID string) []byte
}

// Accepted identifies an accepted (or replayed) command.
type Accepted struct {
	ExecutionID string
	State       string
	Replayed    bool
}

// Execution is the persisted execution with its proposal, decision and effect.
type Execution struct {
	ExecutionID, EnvironmentID, TenantID, ContactID, SubjectID, ClientID string
	// Instruction is loaded for the worker only; projections never map it.
	Instruction                                                       string
	State, ErrorCode                                                  string
	DueAt, CreatedAt                                                  time.Time
	AgentDefinition, Provider, ModelMode, WorkflowVersion, WorkflowID string
	WorkflowRunID, TraceID, RequestHash                               string
	Delegation                                                        domain.Delegation
	PreparationDeadline                                               *time.Time
	ModelAttempts, ToolAttempts, Steps                                int
	Proposal                                                          *Proposal
	Decision                                                          *Decision
	FollowupID                                                        string
	// Now is the database clock sampled by the read.
	Now time.Time
}

// Proposal is the immutable proposal revision.
type Proposal struct {
	Revision          int
	Content           string
	ContentHash       string
	CreatedAt         time.Time
	ApprovalExpiresAt time.Time
}

// Decision is the accepted decision.
type Decision struct {
	DecisionID, Outcome, SubjectID, ClientID string
	Revision                                 int
	AcceptedAt                               time.Time
}

// Attempt is one durable model/tool reservation.
type Attempt struct {
	Kind     string
	Ordinal  int
	Step     int
	Owner    string
	State    string
	Deadline time.Time
	Result   []byte
}

// Resolution is the outcome of the shared decision/expiry resolver.
type Resolution struct {
	// Outcome is pending, approved, rejected, expired or the terminal state.
	Outcome   string
	State     string
	ExpiresAt time.Time
	DueAt     time.Time
}

// Completion is the outcome of the protected effect operation.
type Completion struct {
	// Outcome is succeeded, pending (DueAt in the future) or the terminal state.
	Outcome    string
	State      string
	ErrorCode  string
	FollowupID string
	DueAt      time.Time
}

// EffectFacts are the current authority facts read inside the effect
// transaction (the linearization point for revocations).
type EffectFacts struct {
	Initiator, Approver               authz.Membership
	InitiatorOK, ApproverOK           bool
	InitiatorSubject, ApproverSubject string
	ContactAssignee                   string
	Ceiling                           domain.Delegation
	AgentDefinition                   string
}

// Followups is the capability's durable store. Each method is one or more
// short transactions; none holds a lock across a network or model call.
type Followups interface {
	AcceptRequest(ctx context.Context, n NewExecution) (Accepted, error)
	Load(ctx context.Context, env, tenantID, executionID string) (Execution, error)
	Decide(ctx context.Context, d NewDecision) (Accepted, error)

	// Worker-facing operations (validated reference first).
	LoadRef(ctx context.Context, ref ExecutionRef) (Execution, error)
	StartPreparation(ctx context.Context, ref ExecutionRef) (Execution, error)
	SucceededAttempt(ctx context.Context, ref ExecutionRef, kind string) (*Attempt, error)
	ReserveAttempt(ctx context.Context, ref ExecutionRef, kind, owner string, outputTokens int) (Attempt, error)
	CompleteAttempt(ctx context.Context, ref ExecutionRef, a Attempt, ok bool, outcome string, result []byte, units int) error
	PublishProposal(ctx context.Context, ref ExecutionRef, a Attempt, content string) (Proposal, error)
	ResolveDecisionOrExpire(ctx context.Context, ref ExecutionRef) (Resolution, error)
	CompleteFollowup(ctx context.Context, ref ExecutionRef, followupID string, allowed func(EffectFacts) bool) (Completion, error)
	RecordFailure(ctx context.Context, ref ExecutionRef, code, actor string) (string, error)

	// Delivery-facing operations (dispatcher).
	RecordWorkflowRun(ctx context.Context, ref ExecutionRef, workflowID, runID string) error

	// Operator recovery and diagnostics (exact lookup; bounded listing).
	FindForRecovery(ctx context.Context, env, executionID string) (Recovery, error)
	OpenExecutions(ctx context.Context, env string, limit int) ([]Recovery, error)
}

// Recovery is an execution with the delivery status of its workflow.start
// command: pending, inflight, delivered, dead, or empty when there is none.
type Recovery struct {
	Execution
	StartCommand string
}
