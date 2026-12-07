package runtime

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"cloud.google.com/go/auth"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro/vertex"
)

type fakeToken struct{}

func (fakeToken) Token(context.Context) (*auth.Token, error) {
	return &auth.Token{Value: "fake-composition-token", Type: "Bearer"}, nil
}

type countingTransport struct {
	sends atomic.Int32
	url   atomic.Value
}

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.sends.Add(1)
	c.url.Store(r.URL.String())
	body := `{"responseId":"resp-composition-1","candidates":[{"content":{"role":"model","parts":[{"text":"Synthetic follow-up."}]},` +
		`"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":4,"totalTokenCount":16}}`
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// P05-A07: the worker composition root selects the provider by the pinned
// environment mode. Mode vertex builds the real Gen AI adapter; here it is
// exercised only through a controlled transport with fake credentials (no
// network, no Google account, no inference cost).
func TestModelProviderComposition(t *testing.T) {
	ctx := context.Background()
	p, err := NewModelProvider(ctx, environment.Model{Mode: "mock", Provider: "mock-followup@1"}, vertex.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(maestro.Deterministic); !ok {
		t.Fatalf("mock mode built %T", p)
	}

	tr := &countingTransport{}
	m := environment.Model{Mode: "vertex", Provider: "vertex-followup@1",
		Vertex: &environment.VertexModel{Project: "rdv2-synthetic-project", Location: "us-central1", Model: "gemini-2.5-flash-lite"}}
	p, err = NewModelProvider(ctx, m, vertex.Deps{Credentials: auth.NewCredentials(&auth.CredentialsOptions{TokenProvider: fakeToken{}}),
		Transport: tr})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*vertex.Provider); !ok {
		t.Fatalf("vertex mode built %T", p)
	}
	res, err := p.Generate(ctx, maestro.ModelInput{Prompt: "Synthetic prompt.", Instruction: "Synthetic instruction.", Context: map[string]string{"displayName": "Synthetic"},
		MaxOutputTokens: 64, MaxInputUnits: 18432})
	if err != nil {
		t.Fatal(err)
	}
	if tr.sends.Load() != 1 || res.Provider != "vertex-followup@1" {
		t.Fatalf("sends %d provider %q", tr.sends.Load(), res.Provider)
	}
	if u, _ := tr.url.Load().(string); !strings.HasPrefix(u, "https://us-central1-aiplatform.googleapis.com/v1/projects/rdv2-synthetic-project/locations/us-central1/") {
		t.Fatalf("unexpected endpoint %q", u)
	}

	if _, err := NewModelProvider(ctx, environment.Model{Mode: "vertex", Provider: "vertex-followup@1"}, vertex.Deps{}); err == nil {
		t.Fatal("vertex without a profile must not build")
	}
	if _, err := NewModelProvider(ctx, environment.Model{Mode: "openai"}, vertex.Deps{}); err == nil {
		t.Fatal("unknown mode must not build")
	}
}
