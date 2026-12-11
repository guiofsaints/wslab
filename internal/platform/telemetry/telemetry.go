// Package telemetry initializes OpenTelemetry tracing, metrics and logs
// (OTLP/HTTP export to the environment's collector, W3C Trace Context
// propagation, bounded queues, export timeouts and shutdown) and structured
// slog logging correlated with trace/span IDs. WSLAB-P05 adds the metric
// and log signals: Go logs reach the collector through the otelslog bridge
// (one route; stdout stays a local diagnostic copy that is not forwarded).
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	rtmetrics "runtime/metrics"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
)

// Identity is the resource identity of one running process.
type Identity struct {
	ServiceName      string // component, e.g. wslab-api
	ServiceNamespace string // wslab.<environment-id>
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

// Provider owns the tracer, meter and logger providers and their bounded
// shutdown.
type Provider struct {
	tp         *sdktrace.TracerProvider
	mp         *sdkmetric.MeterProvider
	lp         *sdklog.LoggerProvider
	InstanceID string
	service    string
}

// Export bounds shared by the three signals. A collector outage drops
// telemetry after these bounds; it never blocks or fails business work.
const (
	maxQueue       = 2048
	metricInterval = 10 * time.Second
)

// NewInstanceID returns a random per-process service.instance.id.
func NewInstanceID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Resource builds the OTel resource. wslab.* attributes are project
// conventions, not OTel semantic conventions.
func Resource(id Identity, instanceID string) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{
		semconv.ServiceName(id.ServiceName),
		semconv.ServiceNamespace(id.ServiceNamespace),
		semconv.ServiceInstanceID(instanceID),
		semconv.ServiceVersion(id.ServiceVersion),
		semconv.DeploymentEnvironmentName(id.DeploymentTier),
		attribute.String("wslab.environment.id", id.EnvironmentID),
		attribute.String("wslab.runtime.target", id.RuntimeTarget),
		attribute.String("wslab.release.id", id.ReleaseID),
	}
	if id.SourceRevision != "" {
		attrs = append(attrs, attribute.String("wslab.source.revision", id.SourceRevision))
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
			sdktrace.WithMaxQueueSize(maxQueue),
		),
	)
	ii, mi, me := 500*time.Millisecond, 2*time.Second, cfg.MaxRetry
	mexp, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpointURL(cfg.Endpoint+"/v1/metrics"),
		otlpmetrichttp.WithTimeout(cfg.ExportTimeout),
		otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{Enabled: true, InitialInterval: ii, MaxInterval: mi, MaxElapsedTime: me}),
	)
	if err != nil {
		return nil, fmt.Errorf("telemetry metric exporter: %w", err)
	}
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(mexp, sdkmetric.WithInterval(metricInterval), sdkmetric.WithTimeout(cfg.ExportTimeout))))
	lexp, err := otlploghttp.New(ctx,
		otlploghttp.WithEndpointURL(cfg.Endpoint+"/v1/logs"),
		otlploghttp.WithTimeout(cfg.ExportTimeout),
		otlploghttp.WithRetry(otlploghttp.RetryConfig{Enabled: true, InitialInterval: ii, MaxInterval: mi, MaxElapsedTime: me}),
	)
	if err != nil {
		return nil, fmt.Errorf("telemetry log exporter: %w", err)
	}
	lp := sdklog.NewLoggerProvider(sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(lexp, sdklog.WithMaxQueueSize(maxQueue), sdklog.WithExportInterval(time.Second),
			sdklog.WithExportTimeout(cfg.ExportTimeout))))
	if err := registerProcess(mp); err != nil {
		return nil, fmt.Errorf("telemetry process metrics: %w", err)
	}
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return &Provider{tp: tp, mp: mp, lp: lp, InstanceID: instanceID, service: id.ServiceName}, nil
}

// registerProcess adds the bounded process measurements the platform
// health dashboard shows (no host or container metrics are collected).
func registerProcess(mp metric.MeterProvider) error {
	m := mp.Meter("github.com/guiofsaints/wslab/internal/platform/telemetry")
	started := time.Now()
	up, err := m.Float64ObservableGauge("wslab.process.uptime", metric.WithUnit("s"), metric.WithDescription("Seconds since the process started telemetry"))
	if err != nil {
		return err
	}
	heap, err := m.Int64ObservableGauge("wslab.process.memory.heap", metric.WithUnit("By"), metric.WithDescription("Go heap bytes in live and unswept objects"))
	if err != nil {
		return err
	}
	gor, err := m.Int64ObservableGauge("wslab.process.goroutines", metric.WithDescription("Live goroutines"))
	if err != nil {
		return err
	}
	samples := []rtmetrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/sched/goroutines:goroutines"}}
	_, err = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		rtmetrics.Read(samples)
		o.ObserveFloat64(up, time.Since(started).Seconds())
		if samples[0].Value.Kind() == rtmetrics.KindUint64 {
			o.ObserveInt64(heap, int64(samples[0].Value.Uint64()))
		}
		if samples[1].Value.Kind() == rtmetrics.KindUint64 {
			o.ObserveInt64(gor, int64(samples[1].Value.Uint64()))
		}
		return nil
	}, up, heap, gor)
	return err
}

// Shutdown flushes and stops the providers within the context deadline.
func (p *Provider) Shutdown(ctx context.Context) error {
	return errors.Join(p.tp.Shutdown(ctx), p.mp.Shutdown(ctx), p.lp.Shutdown(ctx))
}

// Logger returns the process logger: every record goes to w (JSON, local
// diagnostics) and to the collector through the otelslog bridge, which
// carries the trace context of ctx. Callers must not log secrets.
func (p *Provider) Logger(w io.Writer, level slog.Level, attrs ...any) *slog.Logger {
	local := traceHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})}
	bridge := otelslog.NewHandler(p.service, otelslog.WithLoggerProvider(p.lp))
	return slog.New(fanout{local, levelHandler{bridge, level}}).With(attrs...)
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
// collector) to the structured log and to the wslab.telemetry.export.errors
// counter, so a failed export is visible instead of silently looking like
// success. It never affects request handling.
func ReportErrorsTo(logger *slog.Logger) {
	errs, _ := otel.Meter("github.com/guiofsaints/wslab/internal/platform/telemetry").Int64Counter("wslab.telemetry.export.errors",
		metric.WithDescription("OpenTelemetry SDK export errors reported by this process (telemetry may have been dropped)"))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		errs.Add(context.Background(), 1)
		logger.Warn("telemetry export error", "error", err.Error())
	}))
}

// fanout sends each record to every handler that is enabled for it.
type fanout []slog.Handler

func (f fanout) Enabled(ctx context.Context, l slog.Level) bool {
	for _, h := range f {
		if h.Enabled(ctx, l) {
			return true
		}
	}
	return false
}

func (f fanout) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range f {
		if h.Enabled(ctx, r.Level) {
			errs = append(errs, h.Handle(ctx, r.Clone()))
		}
	}
	return errors.Join(errs...)
}

func (f fanout) WithAttrs(a []slog.Attr) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithAttrs(a)
	}
	return out
}

func (f fanout) WithGroup(n string) slog.Handler {
	out := make(fanout, len(f))
	for i, h := range f {
		out[i] = h.WithGroup(n)
	}
	return out
}

// levelHandler applies the process log level to a handler without one.
type levelHandler struct {
	slog.Handler
	level slog.Level
}

func (h levelHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.level && h.Handler.Enabled(ctx, l)
}
func (h levelHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return levelHandler{h.Handler.WithAttrs(a), h.level}
}
func (h levelHandler) WithGroup(n string) slog.Handler {
	return levelHandler{h.Handler.WithGroup(n), h.level}
}
