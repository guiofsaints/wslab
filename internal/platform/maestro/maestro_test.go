package maestro

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDeterministicProviderIsStableAndNeverEchoes(t *testing.T) {
	in := ModelInput{PromptVersion: "followup-prompt@1", Instruction: "secret synthetic instruction",
		Context: map[string]string{"contact.displayName": "Ada (synthetic)"}, MaxOutputTokens: 512}
	a, err := Deterministic{}.Generate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Deterministic{}.Generate(context.Background(), in)
	if a.Text != b.Text || a.RequestID != b.RequestID || a.Units != b.Units || a.Provider != DeterministicProviderID ||
		a.Units <= 0 || a.Units > 512 || a.Usage.Source != SourceSynthetic || *a.Usage.OutputUnits != a.Units || a.Usage.InputUnits != nil {
		t.Fatalf("not deterministic or unbounded: %+v %+v", a, b)
	}
	if strings.Contains(a.Text, "secret") || !strings.Contains(a.Text, "Ada (synthetic)") {
		t.Fatalf("output: %q", a.Text)
	}
	in.Instruction = "another instruction"
	if c, _ := (Deterministic{}).Generate(context.Background(), in); c.Text == a.Text {
		t.Fatal("instruction digest not reflected")
	}
	if _, err := (Deterministic{}).Generate(context.Background(), ModelInput{MaxOutputTokens: 512}); !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("missing tool context: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Deterministic{}).Generate(ctx, in); err == nil {
		t.Fatal("canceled context")
	}
}

func TestInputUpperBoundCoversAssembledBytes(t *testing.T) {
	in := ModelInput{Prompt: "p", Instruction: strings.Repeat("é", 4000), Context: map[string]string{"contact.displayName": "Ada"}}
	got := InputUpperBound(in)
	want := 1 + 8000 + InputOverheadUnits + len("contact.displayName") + 3 + 4
	if got != want {
		t.Fatalf("bound = %d, want %d", got, want)
	}
	in.MaxInputUnits, in.MaxOutputTokens = got-1, 512
	in.Context["contact.displayName"] = "Ada"
	if _, err := (Deterministic{}).Generate(context.Background(), in); !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("input above its reservation: %v", err)
	}
}

func ptr(v int) *int { return &v }

func TestRateCardEstimateIsExactAndPartialWhenUnknown(t *testing.T) {
	r := RateCard{Version: "fixture-rate@2026-12-07", Currency: "USD", Model: "fixture", AsOf: "2026-12-07", Source: "https://example.invalid/fixture",
		InputPerMillion: 300_000, OutputPerMillion: 2_500_000, ReasoningPerMillion: 2_500_000, CachedPerMillion: 75_000}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	// 1,000 input (200 cached) + 500 output + 100 reasoning:
	// 800*0.3 = 240, 200*0.075 = 15, 500*2.5 = 1250, 100*2.5 = 250 micro-USD.
	m, st := r.Estimate(Usage{InputUnits: ptr(1000), OutputUnits: ptr(500), ReasoningUnits: ptr(100), CachedInputUnits: ptr(200)})
	if st != CostEstimated || m != 1755 {
		t.Fatalf("estimate = %d %s, want 1755 estimated", m, st)
	}
	// Half-up rounding per dimension: 1 input unit * 0.3 = 0.3 -> 0; 2 output * 2.5 = 5.
	if m, _ := r.Estimate(Usage{InputUnits: ptr(1), OutputUnits: ptr(2)}); m != 5 {
		t.Fatalf("rounding: %d", m)
	}
	if m, _ := r.Estimate(Usage{InputUnits: ptr(2), OutputUnits: ptr(0)}); m != 1 {
		t.Fatalf("half-up rounding of 0.6: %d", m)
	}
	if _, st := r.Estimate(Usage{InputUnits: ptr(10)}); st != CostUnknown {
		t.Fatalf("missing output must be unknown, got %s", st)
	}
	if (RateCard{Version: "Bad Version"}).Validate() == nil {
		t.Fatal("invalid rate card accepted")
	}
}

func TestClassifyIsConservative(t *testing.T) {
	for err, want := range map[error]string{
		context.DeadlineExceeded:    OutcomeUnknown,
		context.Canceled:            OutcomeUnknown,
		errors.New("anything else"): OutcomeUnknown,
		ErrInvalidOutput:            OutcomeFailed,
		&CallError{Outcome: OutcomeFailed, Code: "rate_limited"}: OutcomeFailed,
	} {
		if got, _, _, _ := Classify(err); got != want {
			t.Fatalf("%v -> %s, want %s", err, got, want)
		}
	}
}
