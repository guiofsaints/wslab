package vertex_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/auth"

	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro/vertex"
)

// RDV2-WS-P05 P05-A06: the real Google Gen AI SDK, constructed by the same
// New used by the worker composition, against a controlled local transport
// and fake static credentials. No request leaves the process, no ADC lookup
// happens and no live inference is executed. Sends are counted at the
// transport, below the SDK and the auth layer: counting Generate() calls
// would not prove the absence of SDK retries or continuations.

type wire struct {
	mu       sync.Mutex
	requests []captured
	reply    func(r *http.Request, n int) (*http.Response, error)
}

type captured struct {
	method, url, auth string
	body              map[string]any
}

func (w *wire) RoundTrip(r *http.Request) (*http.Response, error) {
	var body map[string]any
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}
	w.mu.Lock()
	w.requests = append(w.requests, captured{method: r.Method, url: r.URL.String(), auth: r.Header.Get("Authorization"), body: body})
	n := len(w.requests)
	w.mu.Unlock()
	return w.reply(r, n)
}

func (w *wire) sends() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.requests)
}

type staticToken struct{}

func (staticToken) Token(context.Context) (*auth.Token, error) {
	return &auth.Token{Value: "fake-test-token", Type: "Bearer", Expiry: time.Now().Add(time.Hour)}, nil
}

func jsonResp(r *http.Request, status int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(b)), Request: r}
}

func okBody(text string, usage bool, extra map[string]any) map[string]any {
	cand := map[string]any{"content": map[string]any{"role": "model", "parts": []any{map[string]any{"text": text}}}, "finishReason": "STOP"}
	for k, v := range extra {
		cand[k] = v
	}
	out := map[string]any{"candidates": []any{cand}, "responseId": "resp-123", "modelVersion": "fixture"}
	if usage {
		out["usageMetadata"] = map[string]any{"promptTokenCount": 120, "candidatesTokenCount": 40, "thoughtsTokenCount": 0, "totalTokenCount": 160}
	}
	return out
}

var cfg = vertex.Config{Project: "rdv2-study-fixture", Location: "us-central1", Model: "fixture-model-001", ProviderID: "vertex-fixture@1"}

func newProvider(t *testing.T, w *wire) *vertex.Provider {
	t.Helper()
	// Hostile ambient configuration must not change backend, endpoint,
	// API version, project or credentials.
	t.Setenv("GOOGLE_VERTEX_BASE_URL", "https://attacker.invalid/")
	t.Setenv("GOOGLE_GENAI_API_VERSION", "v1beta1")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "other-project")
	t.Setenv("GOOGLE_CLOUD_LOCATION", "europe-west4")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "false")
	t.Setenv("GOOGLE_API_KEY", "ambient-key-must-not-be-used")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/nonexistent/adc.json")
	p, err := vertex.New(context.Background(), cfg, vertex.Deps{
		Credentials: auth.NewCredentials(&auth.CredentialsOptions{TokenProvider: staticToken{}}),
		Transport:   w,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func input() maestro.ModelInput {
	in := maestro.ModelInput{PromptVersion: "followup-prompt@2", Prompt: "fixed prompt", Instruction: "synthetic instruction",
		Context: map[string]string{"contact.displayName": "Ada (synthetic)"}, MaxOutputTokens: 512}
	in.MaxInputUnits = maestro.InputUpperBound(in)
	return in
}

func TestGenerateWireAndConfiguration(t *testing.T) {
	w := &wire{reply: func(r *http.Request, _ int) (*http.Response, error) {
		return jsonResp(r, 200, okBody("A follow-up.", true, nil)), nil
	}}
	p := newProvider(t, w)
	res, err := p.Generate(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	if w.sends() != 1 {
		t.Fatalf("sends = %d, want 1", w.sends())
	}
	got := w.requests[0]
	want := "https://us-central1-aiplatform.googleapis.com/v1/projects/rdv2-study-fixture/locations/us-central1/publishers/google/models/fixture-model-001:generateContent"
	if got.method != http.MethodPost || got.url != want {
		t.Fatalf("request %s %s, want POST %s", got.method, got.url, want)
	}
	if got.auth != "Bearer fake-test-token" {
		t.Fatalf("authorization header not from the injected credentials: %q", got.auth)
	}
	gc, _ := got.body["generationConfig"].(map[string]any)
	if gc["maxOutputTokens"] != float64(512) || gc["candidateCount"] != float64(1) {
		t.Fatalf("generation config: %v", gc)
	}
	if _, ok := got.body["tools"]; ok {
		t.Fatal("tools were declared")
	}
	tc, _ := gc["thinkingConfig"].(map[string]any)
	if tc["includeThoughts"] == true {
		t.Fatalf("thought capture enabled: %v", tc)
	}
	if res.Text != "A follow-up." || res.RequestID != "resp-123" || res.Provider != "vertex-fixture@1" {
		t.Fatalf("result: %+v", res)
	}
	u := res.Usage
	if u.Source != maestro.SourceProviderReported || *u.InputUnits != 120 || *u.OutputUnits != 40 || *u.ReasoningUnits != 0 {
		t.Fatalf("usage: %+v", u)
	}
}

func TestGenerateUsageAbsentIsUnknownNotZero(t *testing.T) {
	w := &wire{reply: func(r *http.Request, _ int) (*http.Response, error) {
		return jsonResp(r, 200, okBody("ok", false, nil)), nil
	}}
	res, err := newProvider(t, w).Generate(context.Background(), input())
	if err != nil || res.Usage.Source != maestro.SourceNotReported || res.Usage.InputUnits != nil || res.Usage.OutputUnits != nil {
		t.Fatalf("usage without metadata must be not_reported with nil quantities: %+v %v", res.Usage, err)
	}
}

func TestGenerateFailureMatrixSendsExactlyOnce(t *testing.T) {
	cases := []struct {
		name    string
		reply   func(r *http.Request, n int) (*http.Response, error)
		ctx     func() (context.Context, context.CancelFunc)
		outcome string
		code    string
		sends   int
	}{
		{name: "429", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 429, map[string]any{"error": map[string]any{"code": 429, "message": "quota", "status": "RESOURCE_EXHAUSTED"}}), nil
		}, outcome: maestro.OutcomeFailed, code: "rate_limited", sends: 1},
		{name: "503", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 503, map[string]any{"error": map[string]any{"code": 503, "message": "unavailable", "status": "UNAVAILABLE"}}), nil
		}, outcome: maestro.OutcomeFailed, code: "provider_5xx", sends: 1},
		{name: "redirect is not followed", reply: func(r *http.Request, _ int) (*http.Response, error) {
			resp := jsonResp(r, 307, map[string]any{})
			resp.Header.Set("Location", "https://elsewhere.invalid/")
			return resp, nil
		}, outcome: maestro.OutcomeFailed, code: "redirect_refused", sends: 1},
		{name: "malformed body", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader("{not json")), Request: r}, nil
		}, outcome: maestro.OutcomeUnknown, code: "transport", sends: 1},
		{name: "function call output", reply: func(r *http.Request, _ int) (*http.Response, error) {
			b := okBody("", true, nil)
			b["candidates"].([]any)[0].(map[string]any)["content"] = map[string]any{"role": "model",
				"parts": []any{map[string]any{"functionCall": map[string]any{"name": "followups_approve", "args": map[string]any{}}}}}
			return jsonResp(r, 200, b), nil
		}, outcome: maestro.OutcomeFailed, code: "unsupported_function_call", sends: 1},
		{name: "truncated output", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 200, okBody("partial", true, map[string]any{"finishReason": "MAX_TOKENS"})), nil
		}, outcome: maestro.OutcomeFailed, code: "truncated", sends: 1},
		{name: "continuation token is never followed", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 200, okBody("partial", true, map[string]any{"finishReason": "", "continuationToken": "Y29udA=="})), nil
		}, outcome: maestro.OutcomeFailed, code: "invalid_output", sends: 1},
		{name: "timeout after simulated acceptance", reply: func(r *http.Request, _ int) (*http.Response, error) {
			<-r.Context().Done() // the provider accepted the request and never answers in time
			return nil, r.Context().Err()
		}, ctx: func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 150*time.Millisecond)
		},
			outcome: maestro.OutcomeUnknown, code: "timeout", sends: 1},
		{name: "response lost after send", reply: func(r *http.Request, _ int) (*http.Response, error) {
			return nil, errors.New("connection reset by peer")
		}, outcome: maestro.OutcomeUnknown, code: "transport", sends: 1},
		{name: "cancelled before send", reply: func(r *http.Request, _ int) (*http.Response, error) {
			t.Error("a cancelled call reached the transport")
			return nil, errors.New("unreachable")
		}, ctx: func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, func() {}
		}, outcome: maestro.OutcomeFailed, code: "not_sent", sends: 0},
		{name: "cancelled in flight", reply: func(r *http.Request, _ int) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}, ctx: func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(100*time.Millisecond, cancel)
			return ctx, cancel
		}, outcome: maestro.OutcomeUnknown, code: "canceled", sends: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := &wire{reply: c.reply}
			p := newProvider(t, w)
			ctx, cancel := context.Background(), context.CancelFunc(func() {})
			if c.ctx != nil {
				ctx, cancel = c.ctx()
			}
			defer cancel()
			_, err := p.Generate(ctx, input())
			outcome, code, _, _ := maestro.Classify(err)
			if err == nil || outcome != c.outcome || code != c.code {
				t.Fatalf("err=%v outcome=%s code=%s, want %s/%s", err, outcome, code, c.outcome, c.code)
			}
			if w.sends() != c.sends {
				t.Fatalf("transmitted requests = %d, want %d", w.sends(), c.sends)
			}
			if strings.Contains(err.Error(), "quota") || strings.Contains(err.Error(), "unavailable") {
				t.Fatalf("provider text leaked into the error: %v", err)
			}
		})
	}
}

func TestGenerateRefusesOversizedInputBeforeSending(t *testing.T) {
	w := &wire{reply: func(r *http.Request, _ int) (*http.Response, error) {
		return jsonResp(r, 200, okBody("x", true, nil)), nil
	}}
	in := input()
	in.MaxInputUnits = 10
	if _, err := newProvider(t, w).Generate(context.Background(), in); !errors.Is(err, maestro.ErrInputTooLarge) || w.sends() != 0 {
		t.Fatalf("err=%v sends=%d", err, w.sends())
	}
}

// A multi-region goes to its regional endpoint host, never the global host or
// a region-prefixed host, whatever the ambient configuration says.
func TestGenerateMultiRegionEndpoint(t *testing.T) {
	for loc, host := range map[string]string{"us": "aiplatform.us.rep.googleapis.com", "eu": "aiplatform.eu.rep.googleapis.com"} {
		w := &wire{reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 200, okBody("A follow-up.", true, nil)), nil
		}}
		t.Setenv("GOOGLE_VERTEX_BASE_URL", "https://attacker.invalid/")
		t.Setenv("GOOGLE_CLOUD_LOCATION", "global")
		c := cfg
		c.Location = loc
		p, err := vertex.New(context.Background(), c, vertex.Deps{
			Credentials: auth.NewCredentials(&auth.CredentialsOptions{TokenProvider: staticToken{}}),
			Transport:   w,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Generate(context.Background(), input()); err != nil {
			t.Fatal(err)
		}
		want := "https://" + host + "/v1/projects/rdv2-study-fixture/locations/" + loc +
			"/publishers/google/models/fixture-model-001:generateContent"
		if w.sends() != 1 || w.requests[0].url != want {
			t.Fatalf("%s: sends=%d url=%s, want %s", loc, w.sends(), w.requests[0].url, want)
		}
	}
}

func TestConfigMustBeExplicit(t *testing.T) {
	for _, c := range []vertex.Config{
		{Location: "us-central1", Model: "m", ProviderID: "p"},
		{Project: "rdv2-study-fixture", Location: "global", Model: "m", ProviderID: "p"},
		{Project: "rdv2-study-fixture", Location: "asia", Model: "m", ProviderID: "p"},
		{Project: "rdv2-study-fixture", Location: "US", Model: "m", ProviderID: "p"},
		{Project: "rdv2-study-fixture", Location: "us-central1", ProviderID: "p"},
		{Project: "rdv2-study-fixture", Location: "us-central1", Model: "m"},
	} {
		if err := c.Validate(); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}

// Gemini 3 and later models take the recommended thinking level, Gemini 2.x
// the zero budget; never both (the API refuses a request with both).
func TestGenerateThinkingPerModelGeneration(t *testing.T) {
	for _, c := range []struct {
		model, level string
		budget       any
	}{
		{"gemini-3.5-flash-lite", "MINIMAL", nil},
		{"gemini-2.5-flash-lite", "", float64(0)},
	} {
		w := &wire{reply: func(r *http.Request, _ int) (*http.Response, error) {
			return jsonResp(r, 200, okBody("A follow-up.", true, nil)), nil
		}}
		mc := cfg
		mc.Model = c.model
		p, err := vertex.New(context.Background(), mc, vertex.Deps{
			Credentials: auth.NewCredentials(&auth.CredentialsOptions{TokenProvider: staticToken{}}),
			Transport:   w,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Generate(context.Background(), input()); err != nil {
			t.Fatal(err)
		}
		gc, _ := w.requests[0].body["generationConfig"].(map[string]any)
		tc, _ := gc["thinkingConfig"].(map[string]any)
		level, _ := tc["thinkingLevel"].(string)
		if level != c.level || tc["thinkingBudget"] != c.budget || tc["includeThoughts"] == true {
			t.Errorf("%s: thinking config %v, want level %q and budget %v", c.model, tc, c.level, c.budget)
		}
	}
}
