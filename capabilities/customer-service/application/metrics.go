package application

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// Operational metrics of the bounded journey (RDV2-WS-P05). Labels are
// finite (mode, kind, outcome, code); identifiers never become labels.
// Billable totals come from the durable ledger, not from these counters:
// metric export may be lost without changing accounting.
var (
	meter        = otel.Meter("github.com/guiofsaints/rdv2-lab/capabilities/customer-service")
	modelCalls   metric.Int64Counter
	modelLatency metric.Float64Histogram
	stepResults  metric.Int64Counter
	approvalWait metric.Float64Histogram
)

func init() {
	modelCalls, _ = meter.Int64Counter("rdv2.maestro.model.calls", metric.WithDescription("Model calls by mode and classified outcome"))
	modelLatency, _ = meter.Float64Histogram("rdv2.maestro.model.duration", metric.WithUnit("s"),
		metric.WithDescription("Model call latency"), metric.WithExplicitBucketBoundaries(0.005, 0.05, 0.25, 1, 2.5, 5, 10, 30))
	stepResults, _ = meter.Int64Counter("rdv2.journey.steps",
		metric.WithDescription("Worker journey operations by resulting state or bounded error code (budget stops, revocations, expiries)"))
	approvalWait, _ = meter.Float64Histogram("rdv2.journey.approval.wait", metric.WithUnit("s"),
		metric.WithDescription("Time from proposal to accepted human decision (database clock)"),
		metric.WithExplicitBucketBoundaries(1, 5, 15, 30, 60, 120, 180, 240, 300))
}

// recordApprovalWait observes one accepted (not replayed) decision.
func recordApprovalWait(ctx context.Context, decision string, d time.Duration) {
	if d < 0 {
		d = 0
	}
	approvalWait.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("rdv2.decision", decision)))
}

// stepSpan opens the span of one worker operation (a new root per activity
// attempt; no span outlives an activity or the human wait). The execution
// ID is a span attribute for correlation, never a metric label. The
// returned function ends the span and counts the result.
func stepSpan(ctx context.Context, op string, ref ports.ExecutionRef) (context.Context, func(StepResult, error)) {
	ctx, sp := tracer.Start(ctx, "customer_service."+op, trace.WithAttributes(attribute.String("rdv2.execution.id", ref.ExecutionID)))
	return ctx, func(r StepResult, err error) {
		sp.SetAttributes(attribute.String("rdv2.execution.state", r.State), attribute.String("rdv2.error.code", r.ErrorCode))
		if err != nil {
			sp.SetStatus(codes.Error, "step error")
		}
		recordStep(ctx, op, r, err)
		sp.End()
	}
}

// recordStep counts one worker operation's result: the resulting state and
// error code, or "error" (retried by the workflow engine).
func recordStep(ctx context.Context, op string, r StepResult, err error) {
	state, code := r.State, r.ErrorCode
	if err != nil {
		state, code = "error", ""
	}
	stepResults.Add(ctx, 1, metric.WithAttributes(attribute.String("rdv2.operation", op), attribute.String("rdv2.execution.state", state),
		attribute.String("rdv2.error.code", code)))
}

func recordModelCall(ctx context.Context, mode, outcome string, d time.Duration) {
	attrs := metric.WithAttributes(attribute.String("rdv2.model.mode", mode), attribute.String("rdv2.outcome", outcome))
	modelCalls.Add(ctx, 1, attrs)
	modelLatency.Record(ctx, d.Seconds(), attrs)
}
