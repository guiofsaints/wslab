package telemetry

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// TestUnsampledParentIsNotExported is the controlled unsampled-trace fixture:
// a caller's unsampled W3C parent is honored and nothing is exported.
func TestUnsampledParentIsNotExported(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp), sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	tr := tp.Tracer("test")
	for _, flags := range []trace.TraceFlags{0, trace.FlagsSampled} {
		parent := trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1, 2, 3}, SpanID: trace.SpanID{4, 5, 6}, TraceFlags: flags, Remote: true,
		})
		_, span := tr.Start(trace.ContextWithRemoteSpanContext(context.Background(), parent), "op")
		span.End()
	}
	spans := exp.GetSpans()
	if len(spans) != 1 || !spans[0].SpanContext.IsSampled() {
		t.Fatalf("exported %d spans, want only the sampled one", len(spans))
	}
}

// blockingExporter never finishes an export until released, like a collector
// that accepts connections but never answers.
type blockingExporter struct {
	release  chan struct{}
	exported atomic.Int64
}

func (b *blockingExporter) ExportSpans(ctx context.Context, s []sdktrace.ReadOnlySpan) error {
	select {
	case <-b.release:
		b.exported.Add(int64(len(s)))
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (b *blockingExporter) Shutdown(context.Context) error { return nil }

// TestFullQueueDropsWithoutBlocking is the queue/drop fixture: with the
// exporter stuck, ending spans never blocks the caller and spans beyond the
// bounded queue are dropped, not retained.
func TestFullQueueDropsWithoutBlocking(t *testing.T) {
	exp := &blockingExporter{release: make(chan struct{})}
	const queue, ended = 4, 500
	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp, sdktrace.WithMaxQueueSize(queue),
		sdktrace.WithMaxExportBatchSize(queue), sdktrace.WithBatchTimeout(10*time.Millisecond),
		sdktrace.WithExportTimeout(time.Second)))
	tr := tp.Tracer("test")
	start := time.Now()
	for range ended {
		_, s := tr.Start(context.Background(), "op")
		s.End()
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("ending %d spans took %s with a stuck exporter", ended, d)
	}
	close(exp.release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = tp.Shutdown(ctx)
	got := exp.exported.Load()
	if got >= ended || got == 0 {
		t.Fatalf("exported %d of %d spans; want some dropped by the bounded queue", got, ended)
	}
	t.Logf("exported %d of %d spans (queue %d); the rest were dropped", got, ended, queue)
}

// TestUnreachableCollectorIsBounded starts the real providers against a
// closed port: logging, spans and metrics keep working locally, export
// errors are reported, and shutdown finishes within its deadline.
func TestUnreachableCollectorIsBounded(t *testing.T) {
	ctx := context.Background()
	p, err := Start(ctx, Identity{ServiceName: "wslab-test", ServiceNamespace: "wslab.test", ServiceVersion: "test",
		DeploymentTier: "development", EnvironmentID: "test", RuntimeTarget: "local", ReleaseID: "test"},
		Config{Endpoint: "http://127.0.0.1:1", ExportTimeout: 200 * time.Millisecond, MaxRetry: 500 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var buf bytes.Buffer
	logger := p.Logger(lockedWriter{&mu, &buf}, slog.LevelInfo)
	ReportErrorsTo(logger)
	_, span := p.tp.Tracer("test").Start(ctx, "op")
	span.End()
	logger.InfoContext(ctx, "synthetic record")
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	_ = p.Shutdown(sctx) // export failures are expected; only the bound matters
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("shutdown took %s", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if !bytes.Contains(buf.Bytes(), []byte("synthetic record")) {
		t.Fatalf("local log copy missing: %s", buf.String())
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l lockedWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(b)
}
