package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// Execution states (wire values of ExecutionState, RDV2-WS-P04).
const (
	StateRequested        = "requested"
	StateRunning          = "running"
	StateAwaitingApproval = "awaiting_approval"
	StateScheduled        = "scheduled"
	StateSucceeded        = "succeeded"
	StateRejected         = "rejected"
	StateExpired          = "expired"
	StateFailed           = "failed"
)

// Safe failure codes (wire values of ExecutionErrorCode).
const (
	ErrorBudgetExhausted            = "budget_exhausted"
	ErrorPreparationExpired         = "preparation_expired"
	ErrorPreparationFailed          = "preparation_failed"
	ErrorAuthorityRevoked           = "authority_revoked"
	ErrorStartDeliveryFailed        = "start_delivery_failed"
	ErrorCompletionFailed           = "completion_failed"
	ErrorWorkflowFinalizationFailed = "workflow_finalization_failed"
)

// FailureCodes is the closed set of safe failure codes.
var FailureCodes = []string{ErrorBudgetExhausted, ErrorPreparationExpired, ErrorPreparationFailed, ErrorAuthorityRevoked,
	ErrorStartDeliveryFailed, ErrorCompletionFailed, ErrorWorkflowFinalizationFailed}

// Decision outcomes.
const (
	DecisionApprove = "approve"
	DecisionReject  = "reject"
)

// Journey limits (ADR-0011, persisted per execution).
const (
	MaxInstructionRunes   = 4000
	MaxInstructionBytes   = 16000
	MaxDueAhead           = 24 * time.Hour
	PreparationWindow     = 90 * time.Second
	ApprovalWindow        = 300 * time.Second
	MaxModelAttempts      = 3
	MaxToolAttempts       = 3
	MaxSteps              = 6
	MaxOutputTokens       = 512
	ModelCallTimeout      = 30 * time.Second
	MaxProposalRunes      = 2000
	RequestHashVersion    = 1
	ProposalRevisionFirst = 1
	// RDV2-WS-P05 aggregate input reservation (followup-budget@2): each
	// model attempt reserves a conservative upper bound of its assembled
	// input (maestro.InputUpperBound), at most MaxInputUnitsPerAttempt, and
	// at most MaxInputUnitsTotal across the three attempts.
	MaxInputUnitsPerAttempt = 18432
	MaxInputUnitsTotal      = MaxModelAttempts * MaxInputUnitsPerAttempt
	MaxOutputUnitsTotal     = MaxModelAttempts * MaxOutputTokens
	BudgetVersion           = "followup-budget@2"
)

// Model modes and attempt states (RDV2-WS-P05).
const (
	ModeMock   = "mock"
	ModeVertex = "vertex"

	AttemptReserved  = "reserved"
	AttemptSucceeded = "succeeded"
	AttemptFailed    = "failed"
	// AttemptUnknown: the provider may or may not have processed the call.
	// The reservation stays spent and the outcome is never shown as zero.
	AttemptUnknown = "unknown"
)

// Terminal reports whether state is final.
func Terminal(state string) bool {
	switch state {
	case StateSucceeded, StateRejected, StateExpired, StateFailed:
		return true
	}
	return false
}

// transitions is the monotonic state machine of §5.3 (terminal states have
// no successor).
var transitions = map[string][]string{
	StateRequested:        {StateRunning, StateFailed},
	StateRunning:          {StateAwaitingApproval, StateFailed},
	StateAwaitingApproval: {StateScheduled, StateRejected, StateExpired, StateFailed},
	StateScheduled:        {StateSucceeded, StateFailed},
}

// CanTransition reports whether from -> to is allowed.
func CanTransition(from, to string) bool { return slices.Contains(transitions[from], to) }

// ErrInvalidFollowup marks malformed wire-level input (400).
var ErrInvalidFollowup = errors.New("invalid follow-up input")

var (
	uuidPattern  = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	dueAtPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,6})?(Z|[+-][0-9]{2}:[0-9]{2})$`)
)

// ValidUUID reports the canonical lowercase UUID shape shared by the contracts.
func ValidUUID(s string) bool { return uuidPattern.MatchString(s) }

// ValidInstruction checks 1..4000 code points of valid UTF-8 within 16,000
// bytes. The value is never trimmed or normalized.
func ValidInstruction(s string) bool {
	if !utf8.ValidString(s) || len(s) > MaxInstructionBytes {
		return false
	}
	n := utf8.RuneCountInString(s)
	return n >= 1 && n <= MaxInstructionRunes
}

// ParseDueAt parses RFC 3339 with an explicit offset and at most six
// fractional-second digits (PostgreSQL microsecond precision) and returns it
// in UTC. Finer precision is rejected rather than rounded.
func ParseDueAt(s string) (time.Time, error) {
	if len(s) > 32 || !dueAtPattern.MatchString(s) {
		return time.Time{}, ErrInvalidFollowup
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, ErrInvalidFollowup
	}
	return t.UTC(), nil
}

// DueAtAcceptable applies the first-acceptance rule: a past or present value
// is eligible immediately after approval; a future value may be at most 24
// hours after the acceptance clock.
func DueAtAcceptable(due, acceptedAt time.Time) bool { return !due.After(acceptedAt.Add(MaxDueAhead)) }

// DecisionWindowOpen is the arbitration rule: a new decision is accepted
// only when the database instant sampled after the lock is strictly before
// the deadline. Equality is expired.
func DecisionWindowOpen(now, expiresAt time.Time) bool { return now.Before(expiresAt) }

// RequestHash is the versioned canonical identity of a follow-up request:
// operation, trusted environment/tenant/subject, normalized contact and UTC
// due time (microseconds) and the exact decoded instruction. Fields are
// length-prefixed, so no field boundary is ambiguous. Wire formatting,
// property order, equivalent offsets and the client type do not change it.
func RequestHash(env, tenant, subject, contactID string, dueAt time.Time, instruction string) string {
	return hashFields("request_followup", env, tenant, subject, contactID,
		dueAt.UTC().Truncate(time.Microsecond).Format("2006-01-02T15:04:05.000000Z"), instruction)
}

// DecisionHash binds a decision command to the execution, revision, outcome
// and verified deciding subject.
func DecisionHash(env, tenant, subject, executionID string, revision int, decision string) string {
	return hashFields("decide_followup", env, tenant, subject, executionID, strconv.Itoa(revision), decision)
}

// ContentHash identifies immutable proposal content.
func ContentHash(content string) string { return hashFields("proposal", content) }

func hashFields(fields ...string) string {
	h := sha256.New()
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(RequestHashVersion))
	h.Write(n[:])
	for _, f := range fields {
		binary.BigEndian.PutUint64(n[:], uint64(len(f)))
		h.Write(n[:])
		h.Write([]byte(f))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// AgentTools is the tool allowlist captured with every execution; the agent
// can only read the request's own contact through the capability service.
var AgentTools = []string{authz.ActionContactsRead}

// Delegation is the durable authority ceiling recorded at acceptance.
type Delegation struct {
	Actions     []string
	RecordScope string
}

// RequiredRequestActions must be held at acceptance and again before the effect.
var RequiredRequestActions = []string{authz.ActionFollowupsRequest, authz.ActionContactsRead}

// EffectAllowed reports whether the initiator's current membership still
// permits the effect: current actions and scope intersected with the
// original ceiling (a later promotion never widens it). contactAssignee is
// the contact's current assignee; subject is the initiator.
func EffectAllowed(current authz.Membership, ceiling Delegation, subject, contactAssignee string) bool {
	for _, a := range RequiredRequestActions {
		if !current.Has(a) || !slices.Contains(ceiling.Actions, a) {
			return false
		}
	}
	return scopeAllows(current.RecordScope, subject, contactAssignee) && scopeAllows(ceiling.RecordScope, subject, contactAssignee)
}

// ApprovalStillValid reports whether the approving user's current membership
// still allows the accepted approval on this contact.
func ApprovalStillValid(current authz.Membership, approver, contactAssignee string) bool {
	return current.Has(authz.ActionFollowupsApprove) && scopeAllows(current.RecordScope, approver, contactAssignee)
}

func scopeAllows(scope, subject, assignee string) bool {
	return scope == authz.ScopeAll || (scope == authz.ScopeAssigned && assignee == subject)
}

// Errors of the follow-up journey, mapped to stable safe codes by adapters.
var (
	ErrExecutionNotFound    = errors.New("execution not found")
	ErrIdempotencyConflict  = errors.New("idempotency conflict")
	ErrDecisionConflict     = errors.New("decision conflict")
	ErrRevisionConflict     = errors.New("revision conflict")
	ErrApprovalExpired      = errors.New("approval expired")
	ErrNotAwaitingDecision  = errors.New("execution not awaiting decision")
	ErrDueAtOutOfRange      = errors.New("due time out of range")
	ErrApprovalClient       = errors.New("approval requires the registered browser client")
	ErrReferenceMismatch    = errors.New("execution reference mismatch")
	ErrStaleAttempt         = errors.New("stale attempt")
	ErrPreparationExhausted = errors.New("preparation budget or deadline exhausted")
	// RDV2-WS-P05.
	ErrAttemptUnresolved      = errors.New("a provider attempt of this live execution is unresolved")
	ErrDispatchFenced         = errors.New("attempt is no longer authorized for dispatch")
	ErrConflictingObservation = errors.New("conflicting usage observation")
	ErrLivePermit             = errors.New("live permit state does not allow this operation")
	// RDV2-WS-P05-CORRECTIONS.
	ErrPermitRefused = errors.New("live permit resolution refused")
)

// PermitRefusal is a refused permit resolution with its bounded finding
// (for example dispatch_not_retired); it matches ErrPermitRefused.
type PermitRefusal struct{ Finding string }

func (r *PermitRefusal) Error() string        { return ErrPermitRefused.Error() + ": " + r.Finding }
func (r *PermitRefusal) Is(target error) bool { return target == ErrPermitRefused }

// Refuse returns a PermitRefusal with the finding.
func Refuse(finding string) error { return &PermitRefusal{Finding: finding} }
