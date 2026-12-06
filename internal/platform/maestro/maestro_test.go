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
	if a != b || a.Provider != DeterministicProviderID || a.Units <= 0 || a.Units > 512 {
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
