package application

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Operational metrics of the bounded journey (RDV2-WS-P05). Labels are
// finite (mode, kind, outcome, code); identifiers never become labels.
// Billable totals come from the durable ledger, not from these counters:
// metric export may be lost without changing accounting.
var (
	meter        = otel.Meter("github.com/guiofsaints/rdv2-lab/capabilities/customer-service")
	modelCalls   metric.Int64Counter
	modelLatency metric.Float64Histogram
)

func init() {
	modelCalls, _ = meter.Int64Counter("rdv2.maestro.model.calls", metric.WithDescription("Model calls by mode and classified outcome"))
	modelLatency, _ = meter.Float64Histogram("rdv2.maestro.model.duration", metric.WithUnit("s"),
		metric.WithDescription("Model call latency"), metric.WithExplicitBucketBoundaries(0.005, 0.05, 0.25, 1, 2.5, 5, 10, 30))
}

func recordModelCall(ctx context.Context, mode, outcome string, d time.Duration) {
	attrs := metric.WithAttributes(attribute.String("rdv2.model.mode", mode), attribute.String("rdv2.outcome", outcome))
	modelCalls.Add(ctx, 1, attrs)
	modelLatency.Record(ctx, d.Seconds(), attrs)
}
