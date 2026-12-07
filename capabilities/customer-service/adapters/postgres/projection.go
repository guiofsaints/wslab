package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RDV2-WS-P05 operational projection: environment-wide aggregates of the
// durable records for the operator dashboards (Prometheus gauges). It is
// read-only, bounded (GROUP BY over finite label values) and carries no
// tenant, subject, contact, execution or trace identifier. Billable
// truth stays in the ledger; these gauges are observations of it.

// UsageAggregate groups the latest observation of each logical attempt.
type UsageAggregate struct {
	ModelMode, Kind, Outcome, Source, CostStatus string
	Attempts, ReservedIn, ReservedOut            int
	Input, Output                                int // sums of known values only
}

// Snapshot is the operational projection of one environment.
type Snapshot struct {
	Executions map[string]int // by state
	Permits    map[string]int // by state
	Usage      []UsageAggregate
}

// OperationalSnapshot reads the projection of env in one read-only
// transaction.
func (f Followups) OperationalSnapshot(ctx context.Context, env string) (Snapshot, error) {
	out := Snapshot{Executions: map[string]int{}, Permits: map[string]int{}}
	err := pgx.BeginTxFunc(ctx, f.Pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		for q, m := range map[string]map[string]int{
			`SELECT state, count(*) FROM ` + schema + `.executions WHERE environment_id = $1 GROUP BY state`:   out.Executions,
			`SELECT state, count(*) FROM ` + schema + `.live_permits WHERE environment_id = $1 GROUP BY state`: out.Permits,
		} {
			rows, err := tx.Query(ctx, q, env)
			if err != nil {
				return err
			}
			for rows.Next() {
				var k string
				var n int
				if err := rows.Scan(&k, &n); err != nil {
					rows.Close()
					return err
				}
				m[k] = n
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `WITH latest AS (
				SELECT DISTINCT ON (u.execution_id, u.attempt_kind, u.attempt_ordinal) u.*
				FROM `+schema+`.usage_events u WHERE u.environment_id = $1
				ORDER BY u.execution_id, u.attempt_kind, u.attempt_ordinal,
				  CASE u.observation WHEN 'reconciled' THEN 1 WHEN 'late' THEN 2 WHEN 'completed' THEN 3 ELSE 4 END)
			SELECT l.model_mode, l.attempt_kind, l.outcome, l.quantity_source, l.cost_status, count(*),
				coalesce(sum(r.reserved_input_units), 0), coalesce(sum(r.reserved_output_units), 0),
				coalesce(sum(l.input_units), 0), coalesce(sum(l.output_units), 0)
			FROM latest l JOIN `+schema+`.usage_events r ON r.execution_id = l.execution_id AND r.attempt_kind = l.attempt_kind
				AND r.attempt_ordinal = l.attempt_ordinal AND r.observation = 'reserved'
			GROUP BY 1, 2, 3, 4, 5`, env)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a UsageAggregate
			if err := rows.Scan(&a.ModelMode, &a.Kind, &a.Outcome, &a.Source, &a.CostStatus, &a.Attempts, &a.ReservedIn, &a.ReservedOut,
				&a.Input, &a.Output); err != nil {
				return err
			}
			out.Usage = append(out.Usage, a)
		}
		return rows.Err()
	})
	return out, err
}
