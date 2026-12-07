package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// RDV2-WS-P05 audit, usage and live-permit operations.

// RecordDenial commits the audit event of a denied decision on its own:
// the caller has already resolved the execution inside its environment,
// tenant and visible scope, so the event never attaches to a foreign
// execution. The denied mutation itself was never attempted here.
func (f Followups) RecordDenial(ctx context.Context, env, tenantID, executionID, subject, clientID, reason string) error {
	return f.inTx(ctx, "record_denial", func(tx pgx.Tx) error {
		r, err := lock(ctx, tx, env, tenantID, executionID)
		if err != nil {
			return err
		}
		return f.addEvent(ctx, tx, r, event{actorKind: "user", actorSubject: subject, clientID: clientID,
			action: "decision.denied", outcome: reason}, "", "")
	})
}

// usageAttempts selects the latest knowledge of each logical attempt:
// reconciled, then late, then completed, then reserved. Quantities and
// cost come from that observation; the reservation always from the
// `reserved` one. Unknown values stay NULL.
const usageAttempts = `
WITH scoped AS (
	SELECT e.execution_id, e.state, e.model_mode, e.provider, e.model_id, e.created_at FROM ` + schema + `.executions e
	JOIN ` + schema + `.contacts c ON c.tenant_id = e.tenant_id AND c.contact_id = e.contact_id
	WHERE e.environment_id = $1 AND e.tenant_id = $2
	  AND ($3::uuid IS NULL OR e.execution_id = $3::uuid)
	  AND ($4::timestamptz IS NULL OR (e.created_at >= $4 AND e.created_at < $5))
	  AND ($6::text IS NULL OR c.assigned_subject_id = $6)
	ORDER BY e.created_at, e.execution_id
	LIMIT $7
), latest AS (
	SELECT DISTINCT ON (u.execution_id, u.attempt_kind, u.attempt_ordinal) u.*
	FROM ` + schema + `.usage_events u JOIN scoped s ON s.execution_id = u.execution_id
	ORDER BY u.execution_id, u.attempt_kind, u.attempt_ordinal,
	  CASE u.observation WHEN 'reconciled' THEN 1 WHEN 'late' THEN 2 WHEN 'completed' THEN 3 ELSE 4 END
)
SELECT s.execution_id::text, s.state, s.model_mode, s.provider, coalesce(s.model_id, ''), coalesce(l.attempt_kind, ''),
	coalesce(l.attempt_ordinal, 0), coalesce(l.outcome, ''),
	coalesce(l.quantity_source, ''),
	coalesce(r.reserved_input_units, 0), coalesce(r.reserved_output_units, 0), l.input_units, l.output_units, l.reasoning_units,
	coalesce(l.cost_status, ''), coalesce(l.currency, ''), coalesce(l.rate_version, ''), l.amount_micros
FROM scoped s
LEFT JOIN latest l ON l.execution_id = s.execution_id
LEFT JOIN ` + schema + `.usage_events r ON r.execution_id = l.execution_id AND r.attempt_kind = l.attempt_kind
	AND r.attempt_ordinal = l.attempt_ordinal AND r.observation = 'reserved'
ORDER BY s.created_at, s.execution_id, l.attempt_kind, l.attempt_ordinal`

// Usage reads the bounded, tenant-scoped ledger projection. Executions are
// limited to q.Limit (+1 to detect truncation); each has at most six attempts.
func (f Followups) Usage(ctx context.Context, q ports.UsageQuery) (ports.UsageRows, error) {
	var out ports.UsageRows
	if q.Limit <= 0 || q.Limit > 200 {
		return out, errors.New("usage limit out of range")
	}
	var id, assigned any
	if q.ExecutionID != "" {
		if !domain.ValidUUID(q.ExecutionID) {
			return out, domain.ErrExecutionNotFound
		}
		id = q.ExecutionID
	}
	var from, to any
	if !q.From.IsZero() {
		from, to = q.From, q.To
	}
	if q.AssignedTo != "" {
		assigned = q.AssignedTo
	}
	err := f.inTx(ctx, "read_usage", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, usageAttempts, q.EnvironmentID, q.TenantID, id, from, to, assigned, q.Limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e ports.UsageExecution
			var a ports.UsageAttempt
			if err := rows.Scan(&e.ExecutionID, &e.State, &e.ModelMode, &e.Provider, &e.ModelID, &a.Kind, &a.Ordinal, &a.Outcome,
				&a.QuantitySource, &a.ReservedInput, &a.ReservedOut, &a.Input, &a.Output, &a.Reasoning, &a.CostStatus, &a.Currency,
				&a.RateVersion, &a.AmountMicros); err != nil {
				return err
			}
			n := len(out.Executions)
			if n == 0 || out.Executions[n-1].ExecutionID != e.ExecutionID {
				if n == q.Limit {
					out.Truncated = true
					continue
				}
				out.Executions = append(out.Executions, e)
				n++
			}
			if a.Kind != "" {
				out.Executions[n-1].Attempts = append(out.Executions[n-1].Attempts, a)
			}
		}
		return rows.Err()
	})
	return out, err
}

// LivePermit returns the permit of one execution of env, or nil.
func (f Followups) LivePermit(ctx context.Context, env, executionID string) (*ports.LivePermit, error) {
	var p ports.LivePermit
	var res, by *string
	err := f.Pool.QueryRow(ctx, `SELECT generation, environment_id, execution_id::text, state, acquired_at, blocked_at, released_at,
		resolution, resolved_by FROM `+schema+`.live_permits WHERE environment_id = $1 AND execution_id = $2`, env, executionID).
		Scan(&p.Generation, &p.EnvironmentID, &p.ExecutionID, &p.State, &p.AcquiredAt, &p.BlockedAt, &p.ReleasedAt, &res, &by)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if res != nil {
		p.Resolution = *res
	}
	if by != nil {
		p.ResolvedBy = *by
	}
	return &p, nil
}

// Resolutions an operator may record for an uncertain permit.
var permitResolutions = map[string]bool{"known_completion": true, "provider_evidence": true, "simulated_completion": true,
	"retired_without_send": true}

// ResolveLivePermit is the manual, attributable release of an uncertain
// permit. It verifies the exact environment, execution and permit
// generation, a terminal execution and an expired deadline for every
// still-reserved model attempt (which it fences as unknown first), then
// records the operator's resolution and evidence note. It never refunds
// a reservation, rewrites an observation or releases a held permit.
func (f Followups) ResolveLivePermit(ctx context.Context, env, executionID string, generation int64, resolution, note, actor string) error {
	if !permitResolutions[resolution] || len(note) < 8 || len(note) > 240 || actor == "" || len(actor) > 64 || !domain.ValidUUID(executionID) {
		return errors.New("resolution, an 8-240 character evidence note and the operator are required")
	}
	return f.inTx(ctx, "resolve_live_permit", func(tx pgx.Tx) error {
		var tenant string
		if err := tx.QueryRow(ctx, `SELECT tenant_id::text FROM `+schema+`.executions WHERE environment_id = $1 AND execution_id = $2`,
			env, executionID).Scan(&tenant); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrExecutionNotFound
			}
			return err
		}
		r, err := lock(ctx, tx, env, tenant, executionID)
		if err != nil {
			return err
		}
		var gen int64
		var state string
		if err := tx.QueryRow(ctx, `SELECT generation, state FROM `+schema+`.live_permits WHERE execution_id = $1 FOR UPDATE`,
			executionID).Scan(&gen, &state); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrLivePermit
			}
			return err
		}
		if gen != generation || state != "uncertain" || !domain.Terminal(r.State) {
			return domain.ErrLivePermit
		}
		now, err := clock(ctx, tx)
		if err != nil {
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+schema+`.attempts WHERE execution_id = $1 AND kind = 'model'
			AND state = 'reserved' AND deadline > $2`, executionID, now).Scan(&open); err != nil {
			return err
		}
		if open > 0 {
			// The owner may still be inside its authorized window.
			return domain.ErrLivePermit
		}
		if err := f.fenceReserved(ctx, tx, r, "model", now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE `+schema+`.live_permits SET state = 'released', released_at = $2, resolution = $3,
			resolution_note = $4, resolved_by = $5 WHERE execution_id = $1 AND state = 'uncertain'`,
			executionID, now, resolution, note, actor); err != nil {
			return err
		}
		return f.addEvent(ctx, tx, r, event{actorKind: "operator", actorSubject: actor, action: "live.permit.resolved",
			outcome: resolution}, "", "")
	})
}
