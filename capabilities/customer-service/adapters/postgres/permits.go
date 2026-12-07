package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// RDV2-WS-P05-CORRECTIONS F01/F04: the evidence-bound resolution of an
// uncertain live permit.

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// LivePermitCase reads the recorded state a resolution is decided on.
func (f Followups) LivePermitCase(ctx context.Context, env, executionID string) (ports.PermitCase, error) {
	if !domain.ValidUUID(executionID) {
		return ports.PermitCase{}, domain.ErrExecutionNotFound
	}
	return permitCase(ctx, f.Pool, env, executionID)
}

func permitCase(ctx context.Context, q querier, env, executionID string) (ports.PermitCase, error) {
	var c ports.PermitCase
	err := q.QueryRow(ctx, `SELECT e.tenant_id::text, e.state, e.subject_id, e.request_hash, e.workflow_id,
		coalesce(e.workflow_run_id, ''),
		EXISTS (SELECT 1 FROM rdv2_foundation.live_binding b JOIN rdv2_foundation.environment_ownership o
		          ON o.environment_id = b.live_environment_id AND o.repository_key = b.repository_key
		        WHERE o.environment_kind = 'main' AND b.live_environment_id = e.environment_id)
		FROM `+schema+`.executions e WHERE e.environment_id = $1 AND e.execution_id = $2`, env, executionID).
		Scan(&c.TenantID, &c.ExecutionState, &c.SubjectID, &c.RequestHash, &c.WorkflowID, &c.WorkflowRunID, &c.Bound)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, domain.ErrExecutionNotFound
	}
	if err != nil {
		return c, err
	}
	var p ports.LivePermit
	var res, by *string
	err = q.QueryRow(ctx, `SELECT generation, environment_id, execution_id::text, state, acquired_at, blocked_at, released_at,
		resolution, resolved_by FROM `+schema+`.live_permits WHERE execution_id = $1`, executionID).
		Scan(&p.Generation, &p.EnvironmentID, &p.ExecutionID, &p.State, &p.AcquiredAt, &p.BlockedAt, &p.ReleasedAt, &res, &by)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return c, err
	default:
		if res != nil {
			p.Resolution = *res
		}
		if by != nil {
			p.ResolvedBy = *by
		}
		c.Permit = &p
	}
	rows, err := q.Query(ctx, `SELECT a.ordinal, a.state, a.dispatch_tracked, coalesce(a.dispatch_process, ''), a.dispatch_confirmed_at,
		a.deadline, CASE WHEN a.state IN ('succeeded', 'failed') THEN 'owner_recorded'
		  WHEN EXISTS (SELECT 1 FROM `+schema+`.usage_events u WHERE u.execution_id = a.execution_id AND u.attempt_kind = 'model'
		    AND u.attempt_ordinal = a.ordinal AND u.observation = 'late') THEN 'late' ELSE 'none' END
		FROM `+schema+`.attempts a WHERE a.execution_id = $1 AND a.kind = 'model' ORDER BY a.ordinal`, executionID)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var d ports.Dispatch
		if err := rows.Scan(&d.Ordinal, &d.State, &d.Tracked, &d.Process, &d.ConfirmedAt, &d.Deadline, &d.Completion); err != nil {
			return c, err
		}
		c.Dispatches = append(c.Dispatches, d)
	}
	return c, rows.Err()
}

var (
	actorPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	evidenceRefPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:/._#@=+-]{0,199}$`)
	closedEngine       = []string{"WORKFLOW_EXECUTION_STATUS_COMPLETED", "WORKFLOW_EXECUTION_STATUS_FAILED",
		"WORKFLOW_EXECUTION_STATUS_CANCELED", "WORKFLOW_EXECUTION_STATUS_TERMINATED", "WORKFLOW_EXECUTION_STATUS_TIMED_OUT"}
)

// resolutionEvidence is the bounded record of one resolution, kept in
// three parts by origin: what the database and the engine show (machine:
// the store's own reads plus the engine status the worker procedure
// verified against the execution's run), the retirement observed on the
// operator's host (a Docker snapshot matched by the worker procedure to the
// recorded dispatch identities) and what the operator asserted
// (unverified).
type resolutionEvidence struct {
	Version int `json:"version"`
	Machine struct {
		Environment    string             `json:"environment"`
		Binding        string             `json:"binding"`
		Execution      string             `json:"execution"`
		ExecutionState string             `json:"executionState"`
		Generation     int64              `json:"generation"`
		BlockedAt      *time.Time         `json:"blockedAt"`
		WorkflowRunID  string             `json:"workflowRunId"`
		EngineStatus   string             `json:"engineStatus"`
		Required       string             `json:"requiredResolution"`
		Dispatches     []evidenceDispatch `json:"dispatches"`
	} `json:"machine"`
	Retirement struct {
		ObservedOn string                 `json:"observedOn"`
		Facts      []ports.RetirementFact `json:"facts"`
	} `json:"retirement"`
	Operator struct {
		EvidenceRef string `json:"evidenceRef,omitempty"`
		Verified    bool   `json:"verified"`
	} `json:"operator"`
}

type evidenceDispatch struct {
	Ordinal     int        `json:"ordinal"`
	State       string     `json:"state"`
	Process     string     `json:"process,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	Deadline    time.Time  `json:"deadline"`
	Completion  string     `json:"completion"`
}

// ResolveLivePermit releases an uncertain permit once, in one transaction,
// only when every recorded fact allows it: the exact environment (the
// registered live binding), execution and generation; a terminal execution
// whose bound engine run the caller verified closed; every process that
// confirmed a dispatch proven retired; and the completion evidence the
// attempts require (RequiredResolution). Still-reserved model attempts are
// fenced as unknown (their reservations stay spent, their deadlines are
// kept). Nothing is ever released by deadline expiry, a database restart,
// the terminal row or a later generation alone, and there is no force
// option. An identical repeat is accepted as already_resolved; a different
// one is refused.
func (f Followups) ResolveLivePermit(ctx context.Context, rq ports.PermitResolution) (string, error) {
	switch {
	case !domain.ValidUUID(rq.ExecutionID):
		return "", domain.Refuse("invalid_execution")
	case len(rq.Note) < 8 || len(rq.Note) > 240:
		return "", domain.Refuse("invalid_note")
	case !actorPattern.MatchString(rq.Actor):
		return "", domain.Refuse("invalid_operator")
	case rq.EvidenceRef != "" && !evidenceRefPattern.MatchString(rq.EvidenceRef):
		return "", domain.Refuse("invalid_evidence_ref")
	case !slices.Contains([]string{ports.ResolutionKnownCompletion, ports.ResolutionProviderEvidence,
		ports.ResolutionRetiredWithoutSend}, rq.Resolution):
		return "", domain.Refuse("unsupported_resolution")
	case rq.Resolution == ports.ResolutionProviderEvidence && rq.EvidenceRef == "":
		return "", domain.Refuse("evidence_ref_required")
	}
	outcome := "released"
	err := f.inTx(ctx, "resolve_live_permit", func(tx pgx.Tx) error {
		var tenant string
		if err := tx.QueryRow(ctx, `SELECT tenant_id::text FROM `+schema+`.executions WHERE environment_id = $1 AND execution_id = $2`,
			rq.EnvironmentID, rq.ExecutionID).Scan(&tenant); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.Refuse("execution_absent")
			}
			return err
		}
		r, err := lock(ctx, tx, rq.EnvironmentID, tenant, rq.ExecutionID)
		if err != nil {
			return err
		}
		var gen int64
		var state string
		var res, by, ref *string
		var blocked *time.Time
		if err := tx.QueryRow(ctx, `SELECT generation, state, resolution, resolved_by, resolution_evidence->'operator'->>'evidenceRef',
			blocked_at FROM `+schema+`.live_permits WHERE execution_id = $1 FOR UPDATE`, rq.ExecutionID).
			Scan(&gen, &state, &res, &by, &ref, &blocked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.Refuse("no_permit")
			}
			return err
		}
		c, err := permitCase(ctx, tx, rq.EnvironmentID, rq.ExecutionID)
		if err != nil {
			return err
		}
		switch {
		case !c.Bound:
			return domain.Refuse("binding_mismatch")
		case gen != rq.Generation:
			return domain.Refuse("generation_mismatch")
		case state == "released":
			if res != nil && *res == rq.Resolution && by != nil && *by == rq.Actor && deref(ref) == rq.EvidenceRef {
				outcome = "already_resolved"
				return nil
			}
			return domain.Refuse("already_resolved_differently")
		case state != "uncertain" || blocked == nil:
			return domain.Refuse("permit_not_uncertain")
		case !domain.Terminal(r.State):
			return domain.Refuse("execution_open")
		case c.WorkflowRunID == "" || c.WorkflowRunID != rq.WorkflowRunID:
			return domain.Refuse("workflow_run_mismatch")
		case !slices.Contains(closedEngine, rq.EngineStatus):
			return domain.Refuse("engine_open")
		}
		required := c.RequiredResolution()
		if required == "" {
			return domain.Refuse("dispatch_untracked")
		}
		var ev resolutionEvidence
		ev.Version = 1
		m := &ev.Machine
		m.Environment, m.Binding, m.Execution, m.ExecutionState = rq.EnvironmentID, "main", rq.ExecutionID, r.State
		m.Generation, m.BlockedAt, m.WorkflowRunID, m.EngineStatus, m.Required = gen, blocked, c.WorkflowRunID, rq.EngineStatus, required
		ev.Retirement.ObservedOn = "operator_host"
		processes := map[string]bool{}
		for _, d := range c.Dispatches {
			m.Dispatches = append(m.Dispatches, evidenceDispatch{Ordinal: d.Ordinal, State: d.State, Process: d.Process,
				ConfirmedAt: d.ConfirmedAt, Deadline: d.Deadline, Completion: d.Completion})
			if d.Process != "" {
				processes[d.Process] = true
			}
		}
		// Exactly the confirming processes, each proven retired by an
		// observation made after the permit became uncertain (an earlier
		// observation cannot show what the process did since).
		facts := map[string]ports.RetirementFact{}
		for _, x := range rq.Retired {
			if !processes[x.Process] {
				return domain.Refuse("retirement_fact_unexpected")
			}
			facts[x.Process] = x
		}
		for p := range processes {
			x, ok := facts[p]
			if !ok {
				return domain.Refuse("retirement_fact_missing")
			}
			if !x.Retired {
				return domain.Refuse("dispatch_not_retired")
			}
			if x.ObservedAt == nil || !x.ObservedAt.After(*blocked) {
				return domain.Refuse("retirement_observed_before_block")
			}
			ev.Retirement.Facts = append(ev.Retirement.Facts, x)
		}
		slices.SortFunc(ev.Retirement.Facts, func(a, b ports.RetirementFact) int {
			if a.Process < b.Process {
				return -1
			}
			return 1
		})
		if rq.Resolution != required {
			return domain.Refuse("resolution_requires_" + required)
		}
		ev.Operator.EvidenceRef = rq.EvidenceRef
		now, err := clock(ctx, tx)
		if err != nil {
			return err
		}
		if err := f.fenceReserved(ctx, tx, r, "model", now, "permit_resolved", "fenced when the uncertain live permit was resolved"); err != nil {
			return err
		}
		b, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE `+schema+`.live_permits SET state = 'released', released_at = $2, resolution = $3,
			resolution_note = $4, resolved_by = $5, resolution_evidence = $6::jsonb WHERE execution_id = $1 AND state = 'uncertain'`,
			rq.ExecutionID, now, rq.Resolution, rq.Note, rq.Actor, string(b)); err != nil {
			return err
		}
		return f.addEvent(ctx, tx, r, event{actorKind: "operator", actorSubject: rq.Actor, action: "live.permit.resolved",
			outcome: rq.Resolution}, "", "")
	})
	if err != nil {
		return "", err
	}
	return outcome, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
