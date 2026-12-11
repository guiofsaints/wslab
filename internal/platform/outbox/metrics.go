package outbox

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// WSLAB-P05 dispatcher metrics. Labels are bounded: command kind and a
// fixed result set; never outbox, execution or trace IDs.

var (
	meter      = otel.Meter("github.com/guiofsaints/wslab/internal/platform/outbox")
	tracer     = otel.Tracer("github.com/guiofsaints/wslab/internal/platform/outbox")
	deliveries metric.Int64Counter
	deliveryS  metric.Float64Histogram
)

func init() {
	deliveries, _ = meter.Int64Counter("wslab.outbox.deliveries",
		metric.WithDescription("Outbox delivery results (delivered, retry, dead, settled, ack_rejected, lease_skipped)"))
	deliveryS, _ = meter.Float64Histogram("wslab.outbox.delivery.duration", metric.WithUnit("s"),
		metric.WithDescription("Outbox delivery call latency"), metric.WithExplicitBucketBoundaries(0.01, 0.05, 0.25, 1, 2.5, 5, 10))
}

// startDelivery opens the span of one claimed command; the execution ID is
// a span attribute (trace correlation), never a metric label.
func startDelivery(ctx context.Context, c Command) (context.Context, trace.Span) {
	return tracer.Start(ctx, "outbox.deliver", trace.WithAttributes(attribute.String("wslab.outbox.kind", c.Kind),
		attribute.String("wslab.execution.id", c.ExecutionID), attribute.Int("wslab.outbox.attempt", c.Attempts)))
}

func record(ctx context.Context, kind, result string) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("wslab.outcome", result))
	deliveries.Add(ctx, 1, metric.WithAttributes(attribute.String("wslab.outbox.kind", kind), attribute.String("wslab.outcome", result)))
}

// Status is one environment's outbox state, for the operational gauges.
type Status struct {
	Counts map[string]int // by status
	// OldestOpenAge is the age of the oldest pending/inflight command (0 if none).
	OldestOpenAge time.Duration
}

// Snapshot reads the bounded outbox status of the environment.
func (s Store) Snapshot(ctx context.Context) (Status, error) {
	out := Status{Counts: map[string]int{"pending": 0, "inflight": 0, "delivered": 0, "dead": 0}}
	rows, err := s.Pool.Query(ctx, `SELECT status, count(*) FROM integration.outbox WHERE environment_id = $1 GROUP BY status`, s.EnvironmentID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return out, err
		}
		out.Counts[st] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	var age float64
	err = s.Pool.QueryRow(ctx, `SELECT coalesce(extract(epoch FROM clock_timestamp() - min(created_at)), 0)::float8
		FROM integration.outbox WHERE environment_id = $1 AND status IN ('pending', 'inflight')`, s.EnvironmentID).Scan(&age)
	out.OldestOpenAge = time.Duration(age * float64(time.Second))
	return out, err
}
