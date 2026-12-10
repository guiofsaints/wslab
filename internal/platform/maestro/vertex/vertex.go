// Package vertex is the live ModelProvider adapter (RDV2-WS-P05, ADR-0011
// A3): one bounded, non-streaming generation per reserved model attempt
// through the official Google Gen AI Go SDK on the Vertex AI backend.
//
// Every SDK default that could add, redirect or repeat a request is pinned
// explicitly: backend, project, location, base URL and API version come only
// from the application's configuration (never from GOOGLE_* variables or a
// CLI's current project); SDK HTTP retries are off (one attempt), automatic
// continuation is off, no tools are declared, one candidate is requested,
// content/thought capture is off and HTTP redirects are refused. SDK types
// never leave this package.
package vertex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/auth"
	"cloud.google.com/go/auth/credentials"
	"cloud.google.com/go/auth/httptransport"
	"google.golang.org/genai"

	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
)

// APIVersion is the pinned Vertex AI API version.
const APIVersion = "v1"

// Config is the application-owned model configuration. Nothing here comes
// from a request or from model output.
type Config struct {
	Project  string // explicit GCP project ID of the study
	Location string // explicit region (us-central1) or jurisdiction (us, eu)
	Model    string // explicit model ID
	// ProviderID is the versioned provider identity recorded with results.
	ProviderID string
}

// locationPattern accepts a region or a multi-region that keeps ML
// processing inside one jurisdiction; the global endpoint has no such bound
// and is refused.
var (
	projectPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	locationPattern = regexp.MustCompile(`^(?:[a-z]+-[a-z]+[0-9]|us|eu)$`)
	modelPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9.@_-]{0,63}$`)
)

// Validate rejects a configuration that is not fully explicit.
func (c Config) Validate() error {
	if !projectPattern.MatchString(c.Project) || !locationPattern.MatchString(c.Location) || !modelPattern.MatchString(c.Model) ||
		c.ProviderID == "" {
		return errors.New("vertex: explicit project, regional or multi-region location, model and provider identity are required")
	}
	return nil
}

// Endpoint is the base URL that serves a validated location: a region at
// https://<region>-aiplatform.googleapis.com/, a multi-region at its regional
// endpoint https://aiplatform.<us|eu>.rep.googleapis.com/. Gemini 3 models
// may be served only at a multi-region or the global endpoint.
func Endpoint(location string) string {
	if location == "us" || location == "eu" {
		return "https://aiplatform." + location + ".rep.googleapis.com/"
	}
	return "https://" + location + "-aiplatform.googleapis.com/"
}

// Deps are injection points for tests only. In production both are nil:
// credentials come from Application Default Credentials locally or workload
// identity remotely (never a key file), over a fresh HTTP transport.
type Deps struct {
	Credentials *auth.Credentials
	Transport   http.RoundTripper
}

// Provider is the live adapter. It never retries: each Generate is one
// transmitted request at most.
type Provider struct {
	client *genai.Client
	cfg    Config
}

// New builds the adapter with the explicit configuration.
func New(ctx context.Context, cfg Config, deps Deps) (*Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	creds := deps.Credentials
	if creds == nil {
		var err error
		creds, err = credentials.DetectDefault(&credentials.DetectOptions{Scopes: []string{"https://www.googleapis.com/auth/cloud-platform"}})
		if err != nil {
			return nil, errors.New("vertex: application default credentials are not available")
		}
	}
	base := deps.Transport
	if base == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = 30 * time.Second
		base = t
	}
	hc, err := httptransport.NewClient(&httptransport.Options{Credentials: creds, BaseRoundTripper: base, DisableTelemetry: true})
	if err != nil {
		return nil, fmt.Errorf("vertex: http client: %w", err)
	}
	// A redirect would resubmit the generation elsewhere: refuse it.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:    genai.BackendVertexAI,
		Project:    cfg.Project,
		Location:   cfg.Location,
		HTTPClient: hc,
		HTTPOptions: genai.HTTPOptions{
			BaseURL:      Endpoint(cfg.Location),
			APIVersion:   APIVersion,
			RetryOptions: &genai.HTTPRetryOptions{Attempts: genai.Ptr[int32](1)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("vertex: client: %w", err)
	}
	return &Provider{client: client, cfg: cfg}, nil
}

// Generate sends one bounded request and classifies the result.
func (p *Provider) Generate(ctx context.Context, in maestro.ModelInput) (maestro.ModelResult, error) {
	if in.MaxOutputTokens <= 0 || in.MaxOutputTokens > 512 || in.MaxInputUnits <= 0 {
		return maestro.ModelResult{}, maestro.ErrInvalidOutput
	}
	if maestro.InputUpperBound(in) > in.MaxInputUnits {
		return maestro.ModelResult{}, maestro.ErrInputTooLarge
	}
	if err := ctx.Err(); err != nil {
		// Nothing was sent: a known failure, not an unknown outcome.
		return maestro.ModelResult{}, &maestro.CallError{Outcome: maestro.OutcomeFailed, Code: "not_sent",
			Usage: maestro.Usage{Source: maestro.SourceNotReported}}
	}
	cfg := &genai.GenerateContentConfig{
		SystemInstruction:     genai.NewContentFromText(in.Prompt, genai.RoleUser),
		MaxOutputTokens:       int32(in.MaxOutputTokens),
		CandidateCount:        1,
		ThinkingConfig:        thinking(p.cfg.Model),
		AutomaticContinuation: genai.Ptr(false),
		HTTPOptions:           &genai.HTTPOptions{RetryOptions: &genai.HTTPRetryOptions{Attempts: genai.Ptr[int32](1)}},
	}
	resp, err := p.client.Models.GenerateContent(ctx, p.cfg.Model, []*genai.Content{genai.NewContentFromText(userText(in), genai.RoleUser)}, cfg)
	if err != nil {
		return maestro.ModelResult{}, classify(err)
	}
	usage := usageOf(resp)
	text, code := validate(resp)
	if code != "" {
		return maestro.ModelResult{}, &maestro.CallError{Outcome: maestro.OutcomeFailed, Code: code, RequestID: safeID(resp.ResponseID), Usage: usage}
	}
	return maestro.ModelResult{Text: text, Provider: p.cfg.ProviderID, RequestID: safeID(resp.ResponseID), Usage: usage}, nil
}

// thinking keeps model reasoning to the least the model allows, inside the
// same output bound, and never returns thoughts. Gemini 2.x takes a zero
// budget; later models take a thinking level, where the provider recommends
// the level over the legacy budget and MINIMAL is the smallest one (it does
// not promise that no thinking happens, so its tokens stay within
// maxOutputTokens and are recorded as reasoning units).
func thinking(model string) *genai.ThinkingConfig {
	if strings.HasPrefix(model, "gemini-2.") {
		return &genai.ThinkingConfig{IncludeThoughts: false, ThinkingBudget: genai.Ptr[int32](0)}
	}
	return &genai.ThinkingConfig{IncludeThoughts: false, ThinkingLevel: genai.ThinkingLevelMinimal}
}

// userText assembles the user turn: the instruction and the authorized,
// bounded facts in a stable order.
func userText(in maestro.ModelInput) string {
	keys := make([]string, 0, len(in.Context))
	for k := range in.Context {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteString("Instruction:\n")
	b.WriteString(in.Instruction)
	b.WriteString("\n\nFacts:\n")
	for _, k := range keys {
		b.WriteString(k + ": " + in.Context[k] + "\n")
	}
	return b.String()
}

// validate accepts exactly one finished text candidate and nothing else:
// function calls, executable code, truncation and safety blocks fail.
func validate(resp *genai.GenerateContentResponse) (string, string) {
	if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
		return "", "blocked"
	}
	if len(resp.Candidates) != 1 || resp.Candidates[0] == nil || resp.Candidates[0].Content == nil {
		return "", "invalid_output"
	}
	c := resp.Candidates[0]
	switch c.FinishReason {
	case genai.FinishReasonStop:
	case genai.FinishReasonMaxTokens:
		return "", "truncated"
	case genai.FinishReasonSafety, genai.FinishReasonProhibitedContent, genai.FinishReasonBlocklist, genai.FinishReasonSPII:
		return "", "blocked"
	default:
		return "", "invalid_output"
	}
	var b strings.Builder
	for _, part := range c.Content.Parts {
		switch {
		case part == nil, part.Thought:
			continue
		case part.FunctionCall != nil, part.ExecutableCode != nil, part.ToolCall != nil:
			return "", "unsupported_function_call"
		}
		b.WriteString(part.Text)
	}
	text := b.String()
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" {
		return "", "invalid_output"
	}
	return text, ""
}

// usageOf maps provider-reported usage. Absent metadata is not reported
// (unknown), never zero; with metadata present, zero values are reported.
func usageOf(resp *genai.GenerateContentResponse) maestro.Usage {
	m := resp.UsageMetadata
	if m == nil {
		return maestro.Usage{Source: maestro.SourceNotReported}
	}
	in := int(m.PromptTokenCount) + int(m.ToolUsePromptTokenCount)
	out := int(m.CandidatesTokenCount)
	thoughts := int(m.ThoughtsTokenCount)
	cached := int(m.CachedContentTokenCount)
	return maestro.Usage{Source: maestro.SourceProviderReported, InputUnits: &in, OutputUnits: &out, ReasoningUnits: &thoughts,
		CachedInputUnits: &cached}
}

// classify maps SDK/transport errors to a safe outcome. An HTTP error
// response is a known failure; a context deadline, cancellation or any
// transport error leaves the provider outcome unknown.
func classify(err error) error {
	var api genai.APIError
	if errors.As(err, &api) {
		code := "provider_error"
		switch {
		case api.Code == http.StatusTooManyRequests:
			code = "rate_limited"
		case api.Code >= 500:
			code = "provider_5xx"
		case api.Code >= 400:
			code = "provider_4xx"
		case api.Code >= 300:
			code = "redirect_refused"
		}
		return &maestro.CallError{Outcome: maestro.OutcomeFailed, Code: code, Usage: maestro.Usage{Source: maestro.SourceNotReported}}
	}
	code := "transport"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code = "timeout"
	case errors.Is(err, context.Canceled):
		code = "canceled"
	}
	return &maestro.CallError{Outcome: maestro.OutcomeUnknown, Code: code, Usage: maestro.Usage{Source: maestro.SourceNotReported}}
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// safeID keeps a provider response ID only when it is a bounded token.
func safeID(id string) string {
	if idPattern.MatchString(id) {
		return id
	}
	return ""
}
