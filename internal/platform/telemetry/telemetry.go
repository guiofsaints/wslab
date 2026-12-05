// Package telemetry initializes OpenTelemetry tracing (OTLP/HTTP export,
// W3C Trace Context propagation, bounded export and shutdown) and structured
// slog logging correlated with trace/span IDs.
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

// Identity is the resource identity of one running process.
type Identity struct {
	ServiceName      string // component, e.g. rdv2-api
	ServiceNamespace string // rdv2.<environment-id>
	ServiceVersion   string // release ID
	DeploymentTier   string // development | staging | production
	EnvironmentID    string
	RuntimeTarget    string
	SourceRevision   string // empty when unknown (unborn)
	ReleaseID        string
}

// Config bounds exporter behavior.
type Config struct {
	Endpoint      string // OTLP/HTTP base URL, e.g. http://otel-collector:4318
	ExportTimeout time.Duration
	MaxRetry      time.Duration
}

// Provider owns the tracer provider and its bounded shutdown.
type Provider struct {
	tp         *sdktrace.TracerProvider
	InstanceID string
}

// NewInstanceID returns a random per-process service.instance.id.
func NewInstanceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Resource builds the OTel resource. rdv2.* attributes are project
// conventions, not OTel semantic conventions.
func Resource(id Identity, instanceID string) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{
		semconv.ServiceName(id.ServiceName),
		semconv.ServiceNamespace(id.ServiceNamespace),
		semconv.ServiceInstanceID(instanceID),
		semconv.ServiceVersion(id.ServiceVersion),
		semconv.DeploymentEnvironmentName(id.DeploymentTier),
		attribute.String("rdv2.environment.id", id.EnvironmentID),
		attribute.String("rdv2.runtime.target", id.RuntimeTarget),
		attribute.String("rdv2.release.id", id.ReleaseID),
	}
	if id.SourceRevision != "" {
		attrs = append(attrs, attribute.String("rdv2.source.revision", id.SourceRevision))
	}
	return resource.New(context.Background(), resource.WithSchemaURL(semconv.SchemaURL), resource.WithAttributes(attrs...))
}

// Start installs a global tracer provider and W3C propagator. Exporter
// failures never block request handling: spans are batched and dropped when
// the collector is unreachable beyond the bounded retry window.
func Start(ctx context.Context, id Identity, cfg Config) (*Provider, error) {
	instanceID := NewInstanceID()
	res, err := Resource(id, instanceID)
	if err != nil {
		return nil, fmt.Errorf("telemetry resource: %w", err)
	}
	exp, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(cfg.Endpoint+"/v1/traces"),
		otlptracehttp.WithTimeout(cfg.ExportTimeout),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled:         true,
			InitialInterval: 500 * time.Millisecond,
			MaxInterval:     2 * time.Second,
			MaxElapsedTime:  cfg.MaxRetry,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("telemetry exporter: %w", err)
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(exp,
			sdktrace.WithBatchTimeout(time.Second),
			sdktrace.WithExportTimeout(cfg.ExportTimeout),
			sdktrace.WithMaxQueueSize(2048),
		),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return &Provider{tp: tp, InstanceID: instanceID}, nil
}

// Shutdown flushes and stops the provider within the context deadline.
func (p *Provider) Shutdown(ctx context.Context) error {
	return p.tp.Shutdown(ctx)
}

// NewLogger returns a JSON slog logger that adds trace_id/span_id from the
// context and fixed resource attributes. Callers must not log secrets.
func NewLogger(w io.Writer, level slog.Level, attrs ...any) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(traceHandler{h}).With(attrs...)
}

type traceHandler struct{ slog.Handler }

func (h traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h traceHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return traceHandler{h.Handler.WithAttrs(a)}
}
func (h traceHandler) WithGroup(n string) slog.Handler { return traceHandler{h.Handler.WithGroup(n)} }

// ReportErrorsTo routes SDK/exporter errors (for example an unreachable
// collector) to the structured log, so a failed export is visible instead of
// silently looking like success. It never affects request handling.
func ReportErrorsTo(logger *slog.Logger) {
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		logger.Warn("telemetry export error", "error", err.Error())
	}))
}
