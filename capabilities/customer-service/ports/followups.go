package ports

import (
	"context"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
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
	// Pinned model/budget/rate identity (RDV2-WS-P05): never re-read from a
	// later deployment for this execution.
	ModelMode, ModelID, BudgetVersion, PromptVersion, RateVersion string
	ToolAllowlist                                                 []string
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
	ModelID, BudgetVersion                                            string
	InputUnitsReserved, OutputUnitsReserved                           int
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

// Reservation asks for one attempt slot, one step and its unit allowance.
type Reservation struct {
	Kind, Owner, Tool       string
	OutputUnits, InputUnits int
}

// AttemptOutcome is the classified result of an invocation, written with
// its usage observation in one transaction.
type AttemptOutcome struct {
	// State is succeeded, failed or unknown.
	State, Code string
	Result      []byte
	RequestID   string
	Usage       maestro.Usage
	// Cost of this observation (nil amount: not applicable or unknown).
	CostStatus            string
	AmountMicros          *int64
	RateVersion, Currency string
}

// LivePermit is the study-wide live admission record of one execution.
type LivePermit struct {
	Generation             int64
	EnvironmentID          string
	ExecutionID            string
	State                  string
	AcquiredAt             time.Time
	BlockedAt, ReleasedAt  *time.Time
	Resolution, ResolvedBy string
}

// Dispatch is one live model attempt of an execution as recorded at its
// final local authorization (RDV2-WS-P05-CORRECTIONS F01/F04).
type Dispatch struct {
	Ordinal int
	State   string
	// Tracked is false for attempts reserved before dispatch identities
	// were recorded: whether they were sent is unknown.
	Tracked bool
	// Process is the identity of the process that confirmed the dispatch
	// ("<host>/<pid>/<start>"), empty when the attempt was never confirmed.
	Process     string
	ConfirmedAt *time.Time
	Deadline    time.Time
	// Completion is "owner_recorded" (succeeded or failed by its owner),
	// "late" (a response arrived after the fence) or "none".
	Completion string
}

// Completion values of a Dispatch.
const (
	CompletionOwnerRecorded = "owner_recorded"
	CompletionLate          = "late"
	CompletionNone          = "none"
)

// Permit resolutions accepted for an uncertain permit.
const (
	ResolutionKnownCompletion    = "known_completion"
	ResolutionProviderEvidence   = "provider_evidence"
	ResolutionRetiredWithoutSend = "retired_without_send"
)

// PermitCase is the recorded state an uncertain-permit resolution is
// decided on: the permit (nil when the execution has none), the execution
// and its engine run, and every model attempt.
type PermitCase struct {
	Permit                    *LivePermit
	TenantID, ExecutionState  string
	SubjectID, RequestHash    string
	WorkflowID, WorkflowRunID string
	// Bound reports that the execution's environment is the registered
	// live binding (a main environment of this repository).
	Bound      bool
	Dispatches []Dispatch
}

// RequiredResolution is the only resolution the recorded attempts allow:
// none confirmed for dispatch, no send was ever authorized
// (retired_without_send); every confirmed one has a recorded completion
// (known_completion); otherwise a send may have happened without a known
// result and only provider evidence can resolve it. An untracked attempt
// allows none ("").
func (c PermitCase) RequiredResolution() string {
	confirmed, unknown := 0, 0
	for _, d := range c.Dispatches {
		if !d.Tracked && (d.State == "reserved" || d.State == "unknown") {
			return ""
		}
		if d.Process == "" {
			continue
		}
		confirmed++
		if d.Completion == CompletionNone {
			unknown++
		}
	}
	switch {
	case confirmed == 0:
		return ResolutionRetiredWithoutSend
	case unknown > 0:
		return ResolutionProviderEvidence
	}
	return ResolutionKnownCompletion
}

// RetirementFact is the checked state of one dispatch process: Retired
// only when that process can no longer send (it is gone, or its container
// was stopped or restarted after the dispatch was confirmed).
//
// It is observed outside the database (locally, a Docker snapshot taken on
// the operator's host): ObservedAt is the instant of that observation, and
// the store accepts a fact only when it follows the moment the permit became
// uncertain.
type RetirementFact struct {
	Process    string     `json:"process"`
	Retired    bool       `json:"retired"`
	Source     string     `json:"source"`
	Detail     string     `json:"detail"`
	ObservedAt *time.Time `json:"observedAt"`
}

// PermitResolution is an operator's resolution of an uncertain permit with
// the facts the caller verified: the closed engine run of the execution and
// the retirement of every dispatch process. EvidenceRef is the bounded,
// operator-supplied reference (required for provider_evidence); the store
// records it as unverified.
type PermitResolution struct {
	EnvironmentID, ExecutionID string
	Generation                 int64
	WorkflowRunID              string
	EngineStatus               string
	Resolution                 string
	Retired                    []RetirementFact
	EvidenceRef                string
	Note, Actor                string
}

// UsageQuery is a bounded, tenant-scoped usage read. Exactly one of
// ExecutionID or a [From, To) window is set; AssignedTo limits the read to
// contacts assigned to that subject (record scope "assigned").
type UsageQuery struct {
	EnvironmentID, TenantID string
	ExecutionID             string
	From, To                time.Time
	AssignedTo              string
	Limit                   int
}

// UsageAttempt is the latest knowledge of one logical attempt.
type UsageAttempt struct {
	Kind                       string
	Ordinal                    int
	Outcome, QuantitySource    string
	ReservedInput, ReservedOut int
	Input, Output, Reasoning   *int
	CostStatus, Currency       string
	RateVersion                string
	AmountMicros               *int64
}

// UsageExecution is one execution of a usage read with its attempts.
type UsageExecution struct {
	ExecutionID, State           string
	ModelMode, Provider, ModelID string
	Attempts                     []UsageAttempt
}

// UsageRows is the bounded result of a usage read, in creation order.
type UsageRows struct {
	Executions []UsageExecution
	Truncated  bool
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
	ReserveAttempt(ctx context.Context, ref ExecutionRef, r Reservation) (Attempt, error)
	// ConfirmDispatch is the final local authorization of a live model
	// attempt immediately before transport (fenced by owner and deadline).
	// process is the confirming process's identity, recorded with it.
	ConfirmDispatch(ctx context.Context, ref ExecutionRef, a Attempt, process string) error
	CompleteAttempt(ctx context.Context, ref ExecutionRef, a Attempt, o AttemptOutcome) error
	PublishProposal(ctx context.Context, ref ExecutionRef, a Attempt, content string) (Proposal, error)
	ResolveDecisionOrExpire(ctx context.Context, ref ExecutionRef) (Resolution, error)
	CompleteFollowup(ctx context.Context, ref ExecutionRef, followupID string, allowed func(EffectFacts) bool) (Completion, error)
	RecordFailure(ctx context.Context, ref ExecutionRef, code, actor string) (string, error)

	// Audit of a denied decision on a safely resolved execution in the
	// caller's scope, committed on its own (RDV2-WS-P05).
	RecordDenial(ctx context.Context, env, tenantID, executionID, subject, clientID, reason string) error
	// Usage reads the ledger for one execution or a bounded window.
	Usage(ctx context.Context, q UsageQuery) (UsageRows, error)
	// Live admission diagnostics and the manual, attributable resolution of
	// an uncertain permit (never automatic). ResolveLivePermit returns
	// "released", or "already_resolved" for an identical repeat; any other
	// refusal is a *domain.PermitRefusal and changes nothing.
	LivePermit(ctx context.Context, env, executionID string) (*LivePermit, error)
	LivePermitCase(ctx context.Context, env, executionID string) (PermitCase, error)
	ResolveLivePermit(ctx context.Context, r PermitResolution) (string, error)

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
