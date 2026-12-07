// Package maestro holds the provider-neutral types of the bounded agent
// runtime (ADR-0011, RDV2-WS-P04/P05): ModelProvider, the trusted
// ToolInvoker port, the deterministic provider used in mode `mock`, the
// conservative input bound and the rate-card arithmetic. No provider SDK,
// transport or capability type appears here; budgets, reservations,
// admission and deadlines are enforced by the capability around these
// calls, never by the provider.
package maestro

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
)

// ModelInput is the bounded, validated input of one model call.
type ModelInput struct {
	// PromptVersion pins the prompt text (agents/<agent>/prompt.md).
	PromptVersion string
	// Prompt is the versioned system prompt text actually sent.
	Prompt string
	// Instruction is the user's instruction; providers must not echo it.
	Instruction string
	// Context holds bounded, authorized, non-sensitive facts from tools.
	Context map[string]string
	// MaxOutputTokens is the reserved output allowance for this call.
	MaxOutputTokens int
	// MaxInputUnits is the reserved input bound; a provider refuses an
	// assembled input above it instead of sending it.
	MaxInputUnits int
}

// InputOverheadUnits covers message framing and role markers per call.
const InputOverheadUnits = 256

// InputUpperBound is the conservative input reservation of one call: the
// UTF-8 bytes of everything sent (prompt, instruction and context keys and
// values) plus a fixed framing overhead. It is an upper bound of the input
// token count only for tokenizers with byte fallback (at most one token per
// byte), an assumption that must be re-verified for the selected model
// before any live profile is enabled (ADR-0011 A3). It is not a tokenizer.
func InputUpperBound(in ModelInput) int {
	n := len(in.Prompt) + len(in.Instruction) + InputOverheadUnits
	for k, v := range in.Context {
		n += len(k) + len(v) + 4
	}
	return n
}

// Quantity sources of a usage observation (ledger values).
const (
	SourceSynthetic        = "synthetic"
	SourceProviderReported = "provider_reported"
	SourceNotReported      = "not_reported"
)

// Usage is what a provider reported (or the mock synthesized) for one call.
// Nil quantities are unknown, never zero.
type Usage struct {
	Source           string
	InputUnits       *int
	OutputUnits      *int
	ReasoningUnits   *int
	CachedInputUnits *int
}

// ModelResult is the validated output of one model call.
type ModelResult struct {
	Text string
	// Provider is the versioned provider identity (e.g. mock-followup@1).
	Provider string
	// RequestID identifies the provider request when available.
	RequestID string
	// Units is the synthetic output usage of the deterministic provider
	// (kept for P04 compatibility); Usage carries every quantity.
	Units int
	Usage Usage
}

// ModelProvider generates one bounded result. Implementations must not
// retry internally: every wire attempt is reserved by the caller.
type ModelProvider interface {
	Generate(ctx context.Context, in ModelInput) (ModelResult, error)
}

// Call outcomes of a failed model call.
const (
	// OutcomeFailed: the provider answered and nothing billable beyond the
	// reported usage can follow (e.g. 429, a 5xx response, invalid output).
	OutcomeFailed = "failed"
	// OutcomeUnknown: the request may have been processed (timeout after
	// send, lost response, cancellation in flight, transport failure).
	OutcomeUnknown = "unknown"
)

// CallError is a classified, safe model-call failure: Code is a bounded
// label and never carries provider text, prompts or credentials.
type CallError struct {
	Outcome   string
	Code      string
	RequestID string
	Usage     Usage
}

func (e *CallError) Error() string { return "maestro: model call " + e.Outcome + ": " + e.Code }

// ErrInvalidOutput marks a provider result that failed validation.
var ErrInvalidOutput = errors.New("maestro: invalid model output")

// ErrInputTooLarge marks an assembled input above its reservation.
var ErrInputTooLarge = errors.New("maestro: assembled input exceeds its reservation")

// Classify maps a provider error to an attempt outcome and a bounded code.
// Anything unclassified is conservatively unknown.
func Classify(err error) (outcome, code string, usage Usage, requestID string) {
	var ce *CallError
	switch {
	case errors.As(err, &ce):
		return ce.Outcome, ce.Code, ce.Usage, ce.RequestID
	case errors.Is(err, ErrInvalidOutput):
		return OutcomeFailed, "invalid_output", Usage{Source: SourceNotReported}, ""
	case errors.Is(err, ErrInputTooLarge):
		return OutcomeFailed, "input_too_large", Usage{Source: SourceNotReported}, ""
	case errors.Is(err, context.DeadlineExceeded):
		return OutcomeUnknown, "timeout", Usage{Source: SourceNotReported}, ""
	case errors.Is(err, context.Canceled):
		return OutcomeUnknown, "canceled", Usage{Source: SourceNotReported}, ""
	}
	return OutcomeUnknown, "transport", Usage{Source: SourceNotReported}, ""
}

// ToolCall is a request for a registered tool. Every field is untrusted
// until the invoker validates it against the execution's persisted scope.
type ToolCall struct {
	Name      string
	ContactID string
	// Fields is the requested projection; only permitted fields are read.
	Fields []string
}

// ToolResult holds bounded, non-sensitive tool output.
type ToolResult struct {
	Facts map[string]string
}

// ToolInvoker runs a registered tool in process with the trusted
// reconstructed authority of the execution; there is no network hop.
type ToolInvoker interface {
	Invoke(ctx context.Context, auth authz.AuthContext, call ToolCall) (ToolResult, error)
}

// ErrToolDenied marks a tool call refused before any invocation.
var ErrToolDenied = errors.New("maestro: tool call denied")

// DeterministicProviderID is the versioned identity of Deterministic.
const DeterministicProviderID = "mock-followup@1"

// Deterministic is the `mock` provider: a fixed template over the bounded
// context. The instruction contributes only a short digest, so neither the
// proposal nor any log carries the user's text. It performs no I/O; its
// units are synthetic (derived from characters), not measured tokens.
type Deterministic struct{}

// Generate renders the fixed follow-up template.
func (Deterministic) Generate(ctx context.Context, in ModelInput) (ModelResult, error) {
	if err := ctx.Err(); err != nil {
		return ModelResult{}, err
	}
	name := in.Context["contact.displayName"]
	if name == "" || in.MaxOutputTokens <= 0 || !utf8.ValidString(name) {
		return ModelResult{}, ErrInvalidOutput
	}
	if in.MaxInputUnits > 0 && InputUpperBound(in) > in.MaxInputUnits {
		return ModelResult{}, ErrInputTooLarge
	}
	sum := sha256.Sum256([]byte(in.Instruction))
	ref := hex.EncodeToString(sum[:])[:12]
	text := fmt.Sprintf("Internal study follow-up for %s: schedule a check-in task inside the RDV2 study platform "+
		"(request reference %s). No message is sent outside the platform. Generated by %s (deterministic, mode mock, %s).",
		name, ref, DeterministicProviderID, in.PromptVersion)
	units := (utf8.RuneCountInString(text) + 3) / 4
	if units > in.MaxOutputTokens {
		return ModelResult{}, ErrInvalidOutput
	}
	out := units
	return ModelResult{Text: text, Provider: DeterministicProviderID, RequestID: "mock-" + ref, Units: units,
		Usage: Usage{Source: SourceSynthetic, OutputUnits: &out}}, nil
}
