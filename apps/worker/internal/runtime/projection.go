package runtime

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/guiofsaints/wslab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/wslab/internal/platform/outbox"
)

// RegisterProjection publishes the operational projection of the durable
// records as observable gauges (WSLAB-P05): outbox status and oldest open
// age, executions and live permits by state, and ledger aggregates by model
// mode, attempt kind, outcome, quantity source and cost status. One process
// per environment registers it (the dispatcher). Each collection runs
// bounded read-only queries under a 2-second timeout; when the database is
// unavailable the gauges are simply absent for that interval.
func (r *Runtime) RegisterProjection() error {
	m := otel.Meter("github.com/guiofsaints/wslab/apps/worker/projection")
	outboxCmds, err := m.Int64ObservableGauge("wslab.outbox.commands", metric.WithDescription("Outbox commands by status"))
	if err != nil {
		return err
	}
	outboxAge, err := m.Float64ObservableGauge("wslab.outbox.oldest_open_age", metric.WithUnit("s"),
		metric.WithDescription("Age of the oldest pending or inflight outbox command (0 when none)"))
	if err != nil {
		return err
	}
	execs, err := m.Int64ObservableGauge("wslab.executions", metric.WithDescription("Executions by state"))
	if err != nil {
		return err
	}
	permits, err := m.Int64ObservableGauge("wslab.live.permits", metric.WithDescription("Live permits by state"))
	if err != nil {
		return err
	}
	attempts, err := m.Int64ObservableGauge("wslab.usage.attempts",
		metric.WithDescription("Logical attempts by latest observation (ledger projection)"))
	if err != nil {
		return err
	}
	units, err := m.Int64ObservableGauge("wslab.usage.units",
		metric.WithDescription("Ledger units by measure: reserved_input, reserved_output, observed_input, observed_output (observed: known values only)"))
	if err != nil {
		return err
	}
	store := outbox.Store{Pool: r.Pool, EnvironmentID: r.Env.ID}
	ledger := postgres.Followups{Pool: r.Pool}
	_, err = m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if st, err := store.Snapshot(ctx); err == nil {
			for status, n := range st.Counts {
				o.ObserveInt64(outboxCmds, int64(n), metric.WithAttributes(attribute.String("wslab.outbox.status", status)))
			}
			o.ObserveFloat64(outboxAge, st.OldestOpenAge.Seconds())
		}
		snap, err := ledger.OperationalSnapshot(ctx, r.Env.ID)
		if err != nil {
			return nil
		}
		for state, n := range snap.Executions {
			o.ObserveInt64(execs, int64(n), metric.WithAttributes(attribute.String("wslab.execution.state", state)))
		}
		for _, state := range []string{"held", "uncertain", "released"} { // zero is a real observation
			o.ObserveInt64(permits, int64(snap.Permits[state]), metric.WithAttributes(attribute.String("wslab.permit.state", state)))
		}
		for _, a := range snap.Usage {
			base := []attribute.KeyValue{attribute.String("wslab.model.mode", a.ModelMode), attribute.String("wslab.attempt.kind", a.Kind),
				attribute.String("wslab.outcome", a.Outcome), attribute.String("wslab.quantity.source", a.Source),
				attribute.String("wslab.cost.status", a.CostStatus)}
			o.ObserveInt64(attempts, int64(a.Attempts), metric.WithAttributes(base...))
			for measure, v := range map[string]int{"reserved_input": a.ReservedIn, "reserved_output": a.ReservedOut,
				"observed_input": a.Input, "observed_output": a.Output} {
				o.ObserveInt64(units, int64(v), metric.WithAttributes(append(base, attribute.String("wslab.measure", measure))...))
			}
		}
		return nil
	}, outboxCmds, outboxAge, execs, permits, attempts, units)
	return err
}
