package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
)

// Followups implements ports.Followups as short, explicitly ordered
// PostgreSQL transactions (RDV2-WS-P04). Lock order is always: command
// ledger lookup (no lock), then the execution row FOR UPDATE, then
// dependent rows. Times that decide deadlines are sampled with
// clock_timestamp() after the execution lock is held, never with the
// transaction-start now(). No transaction waits on a network or model call.
//
// The statements are hand-written pgx rather than sqlc: each method is a
// multi-statement, lock-ordered transaction whose correctness is reviewed as
// one unit (ADR-0006 A2).
type Followups struct {
	Pool *pgxpool.Pool
	// ReleaseID is the running release, recorded with every audit event.
	ReleaseID string
}

var _ ports.Followups = Followups{}

const schema = "rdv2_customer_service"

const execColumns = `e.execution_id::text, e.environment_id, e.tenant_id::text, e.contact_id::text, e.subject_id, e.client_id,
	e.delegated_actions, e.delegated_record_scope, e.instruction, e.due_at, e.request_hash, e.agent_definition, e.provider, e.model_mode,
	e.workflow_version, e.workflow_id, coalesce(e.workflow_run_id, ''), coalesce(e.trace_id, ''), e.state, e.state_version,
	coalesce(e.error_code, ''), e.preparation_deadline, e.model_attempts, e.tool_attempts, e.steps, e.created_at,
	coalesce(e.model_id, ''), e.budget_version, e.input_units_reserved, e.output_tokens_reserved`

type execRow struct {
	ports.Execution
	version int
}

func scanExec(row pgx.Row) (execRow, error) {
	var r execRow
	e := &r.Execution
	err := row.Scan(&e.ExecutionID, &e.EnvironmentID, &e.TenantID, &e.ContactID, &e.SubjectID, &e.ClientID,
		&e.Delegation.Actions, &e.Delegation.RecordScope, &e.Instruction, &e.DueAt, &e.RequestHash, &e.AgentDefinition, &e.Provider, &e.ModelMode,
		&e.WorkflowVersion, &e.WorkflowID, &e.WorkflowRunID, &e.TraceID, &e.State, &r.version,
		&e.ErrorCode, &e.PreparationDeadline, &e.ModelAttempts, &e.ToolAttempts, &e.Steps, &e.CreatedAt,
		&e.ModelID, &e.BudgetVersion, &e.InputUnitsReserved, &e.OutputUnitsReserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, domain.ErrExecutionNotFound
	}
	return r, err
}

func (f Followups) inTx(ctx context.Context, name string, fn func(pgx.Tx) error) error {
	ctx, span := tracer.Start(ctx, "db.customer_service."+name)
	span.SetAttributes(attribute.String("db.system.name", "postgresql"), attribute.String("db.operation.name", "TRANSACTION"))
	defer span.End()
	return pgx.BeginFunc(ctx, f.Pool, fn)
}

func clock(ctx context.Context, q pgx.Tx) (time.Time, error) {
	var t time.Time
	err := q.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t)
	return t, err
}

// lock loads the execution FOR UPDATE inside env/tenant.
func lock(ctx context.Context, tx pgx.Tx, env, tenant, id string) (execRow, error) {
	return scanExec(tx.QueryRow(ctx, `SELECT `+execColumns+` FROM `+schema+`.executions e
		WHERE e.execution_id = $1 AND e.environment_id = $2 AND e.tenant_id = $3 FOR UPDATE`, id, env, tenant))
}

// lockRef locks the execution and verifies the full worker reference.
func lockRef(ctx context.Context, tx pgx.Tx, ref ports.ExecutionRef) (execRow, error) {
	if !domain.ValidUUID(ref.ExecutionID) || !domain.ValidUUID(ref.TenantID) {
		return execRow{}, domain.ErrReferenceMismatch
	}
	r, err := lock(ctx, tx, ref.EnvironmentID, ref.TenantID, ref.ExecutionID)
	if errors.Is(err, domain.ErrExecutionNotFound) {
		return r, domain.ErrReferenceMismatch
	}
	if err == nil && (r.SubjectID != ref.SubjectID || r.RequestHash != ref.RequestHash) {
		return r, domain.ErrReferenceMismatch
	}
	return r, err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type event struct {
	actorKind, actorSubject, clientID, action string
	revision                                  int
	outcome                                   string
}

func (f Followups) addEvent(ctx context.Context, tx pgx.Tx, r execRow, ev event, from, to string) error {
	var rev any
	if ev.revision > 0 {
		rev = ev.revision
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+schema+`.execution_events
		(event_id, environment_id, tenant_id, execution_id, sequence, actor_kind, actor_subject, client_id, action,
		 from_state, to_state, proposal_revision, outcome_code, release_id, agent_definition)
		VALUES (gen_random_uuid(), $1, $2, $3,
		 (SELECT coalesce(max(sequence), 0) + 1 FROM `+schema+`.execution_events WHERE execution_id = $3),
		 $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		r.EnvironmentID, r.TenantID, r.ExecutionID, ev.actorKind, nullable(ev.actorSubject), nullable(ev.clientID), ev.action,
		nullable(from), nullable(to), rev, nullable(ev.outcome), nullable(f.ReleaseID), nullable(r.AgentDefinition))
	return err
}

// transition applies one monotonic state change guarded by the state
// version read under the lock, and records its event in the same transaction.
func (f Followups) transition(ctx context.Context, tx pgx.Tx, r *execRow, to, code string, ev event) error {
	if !domain.CanTransition(r.State, to) {
		return fmt.Errorf("%w: %s -> %s", domain.ErrNotAwaitingDecision, r.State, to)
	}
	tag, err := tx.Exec(ctx, `UPDATE `+schema+`.executions SET state = $1, error_code = $2, state_version = state_version + 1,
		updated_at = clock_timestamp() WHERE execution_id = $3 AND state_version = $4`, to, nullable(code), r.ExecutionID, r.version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("execution changed concurrently")
	}
	from := r.State
	r.State, r.ErrorCode, r.version = to, code, r.version+1
	if ev.outcome == "" {
		ev.outcome = code
	}
	if err := f.addEvent(ctx, tx, *r, ev, from, to); err != nil {
		return err
	}
	if domain.Terminal(to) && r.ModelMode == domain.ModeVertex {
		return f.settlePermit(ctx, tx, *r)
	}
	return nil
}

// settlePermit runs in the transaction that makes a live execution
// terminal: its permit is released exactly once when no model attempt is
// reserved or unknown; otherwise it is blocked as uncertain, keeping live
// admission closed until an attributable resolution (ADR-0011 A3).
func (f Followups) settlePermit(ctx context.Context, tx pgx.Tx, r execRow) error {
	var unresolved bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+schema+`.attempts WHERE execution_id = $1 AND kind = 'model'
		AND state IN ('reserved', 'unknown'))`, r.ExecutionID).Scan(&unresolved); err != nil {
		return err
	}
	q := `UPDATE ` + schema + `.live_permits SET state = 'released', released_at = clock_timestamp()
		WHERE execution_id = $1 AND state = 'held'`
	action := "live.permit.released"
	if unresolved {
		q = `UPDATE ` + schema + `.live_permits SET state = 'uncertain', blocked_at = clock_timestamp()
		WHERE execution_id = $1 AND state = 'held'`
		action = "live.permit.blocked"
	}
	tag, err := tx.Exec(ctx, q, r.ExecutionID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return f.addEvent(ctx, tx, r, event{actorKind: "system", action: action}, "", "")
}

func (f Followups) fail(ctx context.Context, tx pgx.Tx, r *execRow, code, actor string) error {
	return f.transition(ctx, tx, r, domain.StateFailed, code, event{actorKind: actor, action: "execution.failed"})
}

var errRaced = errors.New("command key raced")

type command struct {
	subject, hash, executionID, decisionID string
}

func findCommand(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, env, tenant, op, requestID string) (command, bool, error) {
	var c command
	err := q.QueryRow(ctx, `SELECT subject_id, request_hash, execution_id::text, coalesce(decision_id::text, '')
		FROM `+schema+`.commands WHERE environment_id = $1 AND tenant_id = $2 AND operation = $3 AND request_id = $4`,
		env, tenant, op, requestID).Scan(&c.subject, &c.hash, &c.executionID, &c.decisionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func (f Followups) state(ctx context.Context, id string) (string, error) {
	var s string
	err := f.Pool.QueryRow(ctx, `SELECT state FROM `+schema+`.executions WHERE execution_id = $1`, id).Scan(&s)
	return s, err
}

// replay resolves an existing command key: the same subject and canonical
// hash return the original execution; anything else is a conflict that
// reveals nothing about the other command.
func (f Followups) replay(ctx context.Context, c command, subject, hash string) (ports.Accepted, error) {
	if c.subject != subject || c.hash != hash {
		return ports.Accepted{}, domain.ErrIdempotencyConflict
	}
	st, err := f.state(ctx, c.executionID)
	if err != nil {
		return ports.Accepted{}, err
	}
	return ports.Accepted{ExecutionID: c.executionID, State: st, Replayed: true}, nil
}

// AcceptRequest atomically records the execution, its request identity, the
// first transition event and one workflow.start command.
func (f Followups) AcceptRequest(ctx context.Context, n ports.NewExecution) (ports.Accepted, error) {
	const op = "request_followup"
	var out ports.Accepted
	var existing *command
	err := f.inTx(ctx, "accept_request", func(tx pgx.Tx) error {
		c, found, err := findCommand(ctx, tx, n.EnvironmentID, n.TenantID, op, n.RequestID)
		if err != nil {
			return err
		}
		if found {
			existing = &c
			return nil
		}
		now, err := clock(ctx, tx)
		if err != nil {
			return err
		}
		if !domain.DueAtAcceptable(n.DueAt, now) {
			return domain.ErrDueAtOutOfRange
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+schema+`.executions
			(execution_id, environment_id, tenant_id, contact_id, subject_id, client_id, delegated_actions, delegated_record_scope,
			 instruction, due_at, request_hash, hash_version, agent_definition, provider, model_mode, workflow_version, workflow_id,
			 trace_id, state, model_id, budget_version, prompt_version, tool_allowlist, rate_version)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $18, $15, $16, $17, 'requested',
			 $19, $20, $21, $22, $23)`,
			n.ExecutionID, n.EnvironmentID, n.TenantID, n.ContactID, n.SubjectID, n.ClientID, n.Delegation.Actions,
			n.Delegation.RecordScope, n.Instruction, n.DueAt, n.RequestHash, domain.RequestHashVersion, n.AgentDefinition,
			n.Provider, n.WorkflowVersion, n.WorkflowID, nullable(n.TraceID), n.ModelMode, nullable(n.ModelID), n.BudgetVersion,
			nullable(n.PromptVersion), n.ToolAllowlist, nullable(n.RateVersion)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO `+schema+`.commands
			(environment_id, tenant_id, operation, request_id, subject_id, hash_version, request_hash, execution_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT DO NOTHING`,
			n.EnvironmentID, n.TenantID, op, n.RequestID, n.SubjectID, domain.RequestHashVersion, n.RequestHash, n.ExecutionID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errRaced
		}
		r := execRow{Execution: ports.Execution{ExecutionID: n.ExecutionID, EnvironmentID: n.EnvironmentID, TenantID: n.TenantID,
			AgentDefinition: n.AgentDefinition}}
		if err := f.addEvent(ctx, tx, r, event{actorKind: "user", actorSubject: n.SubjectID, clientID: n.ClientID,
			action: "request.accepted"}, "", domain.StateRequested); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO integration.outbox
			(id, environment_id, tenant_id, execution_id, kind, dedup_key, payload_version, payload, status)
			VALUES (gen_random_uuid(), $1, $2, $3, 'workflow.start', $5, 1, $4, 'pending')`,
			n.EnvironmentID, n.TenantID, n.ExecutionID, n.StartPayload, "start:"+n.ExecutionID); err != nil {
			return err
		}
		out = ports.Accepted{ExecutionID: n.ExecutionID, State: domain.StateRequested}
		return nil
	})
	if errors.Is(err, errRaced) {
		c, found, ferr := findCommand(ctx, f.Pool, n.EnvironmentID, n.TenantID, op, n.RequestID)
		if ferr != nil || !found {
			return ports.Accepted{}, errors.Join(errors.New("command key raced without a winner"), ferr)
		}
		existing, err = &c, nil
	}
	if err != nil {
		return ports.Accepted{}, err
	}
	if existing != nil {
		return f.replay(ctx, *existing, n.SubjectID, n.RequestHash)
	}
	return out, nil
}

func loadDetails(ctx context.Context, q pgx.Tx, r *execRow) error {
	var p ports.Proposal
	err := q.QueryRow(ctx, `SELECT revision, content, content_hash, created_at, approval_expires_at
		FROM `+schema+`.proposals WHERE execution_id = $1 ORDER BY revision DESC LIMIT 1`, r.ExecutionID).
		Scan(&p.Revision, &p.Content, &p.ContentHash, &p.CreatedAt, &p.ApprovalExpiresAt)
	switch {
	case err == nil:
		r.Proposal = &p
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	var d ports.Decision
	err = q.QueryRow(ctx, `SELECT decision_id::text, outcome, subject_id, client_id, proposal_revision, accepted_at
		FROM `+schema+`.decisions WHERE execution_id = $1`, r.ExecutionID).
		Scan(&d.DecisionID, &d.Outcome, &d.SubjectID, &d.ClientID, &d.Revision, &d.AcceptedAt)
	switch {
	case err == nil:
		r.Decision = &d
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	err = q.QueryRow(ctx, `SELECT followup_id::text FROM `+schema+`.followups WHERE execution_id = $1`, r.ExecutionID).Scan(&r.FollowupID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	r.Now, err = clock(ctx, q)
	return err
}

// Load reads the execution projection inside env/tenant.
func (f Followups) Load(ctx context.Context, env, tenantID, executionID string) (ports.Execution, error) {
	var out ports.Execution
	err := f.inTx(ctx, "load_execution", func(tx pgx.Tx) error {
		r, err := scanExec(tx.QueryRow(ctx, `SELECT `+execColumns+` FROM `+schema+`.executions e
			WHERE e.execution_id = $1 AND e.environment_id = $2 AND e.tenant_id = $3`, executionID, env, tenantID))
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		out = r.Execution
		return nil
	})
	return out, err
}

// LoadRef reads the execution after verifying the worker reference.
func (f Followups) LoadRef(ctx context.Context, ref ports.ExecutionRef) (ports.Execution, error) {
	var out ports.Execution
	err := f.inTx(ctx, "load_ref", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		out = r.Execution
		return nil
	})
	return out, err
}

// Decide is the arbitration algorithm of the human decision (§6.2).
func (f Followups) Decide(ctx context.Context, d ports.NewDecision) (ports.Accepted, error) {
	const op = "decide_followup"
	var out ports.Accepted
	var existing *command
	err := f.inTx(ctx, "decide", func(tx pgx.Tx) error {
		c, found, err := findCommand(ctx, tx, d.EnvironmentID, d.TenantID, op, d.RequestID)
		if err != nil {
			return err
		}
		if found {
			existing = &c
			return nil
		}
		// 1. Arbitration lock.
		r, err := lock(ctx, tx, d.EnvironmentID, d.TenantID, d.ExecutionID)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		// 2. An accepted decision is resolved before any deadline.
		if dec := r.Decision; dec != nil {
			if dec.SubjectID != d.SubjectID || dec.Revision != d.Revision || dec.Outcome != d.Decision {
				return domain.ErrDecisionConflict
			}
			tag, err := tx.Exec(ctx, `INSERT INTO `+schema+`.commands
				(environment_id, tenant_id, operation, request_id, subject_id, hash_version, request_hash, execution_id, decision_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT DO NOTHING`,
				d.EnvironmentID, d.TenantID, op, d.RequestID, d.SubjectID, domain.RequestHashVersion, d.RequestHash, d.ExecutionID, dec.DecisionID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return errRaced
			}
			out = ports.Accepted{ExecutionID: r.ExecutionID, State: r.State, Replayed: true}
			return nil
		}
		if r.State != domain.StateAwaitingApproval || r.Proposal == nil {
			if r.State == domain.StateExpired {
				return domain.ErrApprovalExpired
			}
			return domain.ErrNotAwaitingDecision
		}
		if r.Proposal.Revision != d.Revision {
			return domain.ErrRevisionConflict
		}
		// 3-4. Authoritative clock after the lock; equality is expired.
		now, err := clock(ctx, tx)
		if err != nil {
			return err
		}
		if !domain.DecisionWindowOpen(now, r.Proposal.ApprovalExpiresAt) {
			return domain.ErrApprovalExpired
		}
		// 5. Decision, command, transition, event and outbox together.
		if _, err := tx.Exec(ctx, `INSERT INTO `+schema+`.decisions
			(decision_id, environment_id, tenant_id, execution_id, proposal_revision, outcome, subject_id, client_id, request_hash, accepted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			d.DecisionID, d.EnvironmentID, d.TenantID, d.ExecutionID, d.Revision, d.Decision, d.SubjectID, d.ClientID, d.RequestHash, now); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO `+schema+`.commands
			(environment_id, tenant_id, operation, request_id, subject_id, hash_version, request_hash, execution_id, decision_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT DO NOTHING`,
			d.EnvironmentID, d.TenantID, op, d.RequestID, d.SubjectID, domain.RequestHashVersion, d.RequestHash, d.ExecutionID, d.DecisionID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errRaced
		}
		to := domain.StateScheduled
		if d.Decision == domain.DecisionReject {
			to = domain.StateRejected
		}
		if err := f.transition(ctx, tx, &r, to, "", event{actorKind: "user", actorSubject: d.SubjectID, clientID: d.ClientID,
			action: "decision.accepted", revision: d.Revision, outcome: d.Decision}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO integration.outbox
			(id, environment_id, tenant_id, execution_id, kind, dedup_key, payload_version, payload, status)
			VALUES (gen_random_uuid(), $1, $2, $3, 'workflow.decision', $4, 1, $5, 'pending')`,
			d.EnvironmentID, d.TenantID, d.ExecutionID, "decision:"+d.DecisionID, d.DecisionPayload(r.WorkflowID, r.WorkflowRunID)); err != nil {
			return err
		}
		out = ports.Accepted{ExecutionID: r.ExecutionID, State: r.State}
		return nil
	})
	if errors.Is(err, errRaced) {
		c, found, ferr := findCommand(ctx, f.Pool, d.EnvironmentID, d.TenantID, op, d.RequestID)
		if ferr != nil || !found {
			return ports.Accepted{}, errors.Join(errors.New("decision key raced without a winner"), ferr)
		}
		existing, err = &c, nil
	}
	if err != nil {
		return ports.Accepted{}, err
	}
	if existing != nil {
		if existing.executionID != d.ExecutionID {
			return ports.Accepted{}, domain.ErrIdempotencyConflict
		}
		return f.replay(ctx, *existing, d.SubjectID, d.RequestHash)
	}
	return out, nil
}

// StartPreparation persists the preparation start and its 90-second
// deadline exactly once and moves requested -> running. A deadline already
// in the past without a proposal fails the execution (preparation_expired).
func (f Followups) StartPreparation(ctx context.Context, ref ports.ExecutionRef) (ports.Execution, error) {
	var out ports.Execution
	err := f.inTx(ctx, "start_preparation", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		if domain.Terminal(r.State) || r.Proposal != nil {
			out = r.Execution
			return nil
		}
		if r.State == domain.StateRequested && r.ModelMode == domain.ModeVertex {
			// Live admission precedes the preparation deadline and any
			// provider call; a denial fails this execution safely.
			reason, err := admitLive(ctx, tx, r)
			if err != nil {
				return err
			}
			if reason != "" {
				if err := f.addEvent(ctx, tx, r, event{actorKind: "system", action: "live.admission.denied", outcome: reason}, "", ""); err != nil {
					return err
				}
				if err := f.fail(ctx, tx, &r, domain.ErrorPreparationFailed, "system"); err != nil {
					return err
				}
				out = r.Execution
				return nil
			}
			if err := f.addEvent(ctx, tx, r, event{actorKind: "system", action: "live.permit.acquired"}, "", ""); err != nil {
				return err
			}
		}
		if r.State == domain.StateRequested {
			var start, deadline time.Time
			if err := tx.QueryRow(ctx, `UPDATE `+schema+`.executions
				SET preparation_started_at = $2::timestamptz, preparation_deadline = $2::timestamptz + interval '90 seconds', updated_at = clock_timestamp()
				WHERE execution_id = $1 AND preparation_deadline IS NULL
				RETURNING preparation_started_at, preparation_deadline`, r.ExecutionID, r.Now).Scan(&start, &deadline); err != nil {
				return err
			}
			r.PreparationDeadline = &deadline
			if err := f.transition(ctx, tx, &r, domain.StateRunning, "", event{actorKind: "agent", action: "preparation.started"}); err != nil {
				return err
			}
		}
		if r.PreparationDeadline != nil && !r.Now.Before(*r.PreparationDeadline) {
			if err := f.fail(ctx, tx, &r, domain.ErrorPreparationExpired, "system"); err != nil {
				return err
			}
		}
		out = r.Execution
		return nil
	})
	return out, err
}

const attemptColumns = `kind, ordinal, step, owner_token::text, state, deadline, result`

func scanAttempt(row pgx.Row) (ports.Attempt, error) {
	var a ports.Attempt
	err := row.Scan(&a.Kind, &a.Ordinal, &a.Step, &a.Owner, &a.State, &a.Deadline, &a.Result)
	return a, err
}

// SucceededAttempt returns the first successful attempt of kind, whose
// persisted result is reused instead of invoking again.
func (f Followups) SucceededAttempt(ctx context.Context, ref ports.ExecutionRef, kind string) (*ports.Attempt, error) {
	a, err := scanAttempt(f.Pool.QueryRow(ctx, `SELECT `+attemptColumns+` FROM `+schema+`.attempts
		WHERE execution_id = $1 AND environment_id = $2 AND tenant_id = $3 AND kind = $4 AND state = 'succeeded'
		ORDER BY ordinal LIMIT 1`, ref.ExecutionID, ref.EnvironmentID, ref.TenantID, kind))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// admitLive acquires the study-wide live permit for r inside the caller's
// transaction (execution row already locked). It returns a bounded denial
// reason, or "" when the permit is held. The registered binding must name
// this database's own main environment and repository; the unique partial
// index admits one active permit in the study.
func admitLive(ctx context.Context, tx pgx.Tx, r execRow) (string, error) {
	var bound bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM rdv2_foundation.live_binding b
		JOIN rdv2_foundation.environment_ownership o
		  ON o.environment_id = b.live_environment_id AND o.repository_key = b.repository_key
		WHERE o.environment_kind = 'main' AND b.live_environment_id = $1)`, r.EnvironmentID).Scan(&bound); err != nil {
		return "", err
	}
	if !bound {
		return "live_binding_mismatch", nil
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT live_admission`); err != nil {
		return "", err
	}
	// The permit is created in the same transaction that leaves `requested`,
	// so an execution never reaches this insert twice.
	_, err := tx.Exec(ctx, `INSERT INTO `+schema+`.live_permits (environment_id, tenant_id, execution_id, state)
		VALUES ($1, $2, $3, 'held')`, r.EnvironmentID, r.TenantID, r.ExecutionID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "live_permits_one_active" {
		if _, rerr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT live_admission`); rerr != nil {
			return "", rerr
		}
		return "live_busy", nil
	}
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `RELEASE SAVEPOINT live_admission`)
	return "", err
}

// livePermitHeld reports whether r holds an active (held) permit.
func livePermitHeld(ctx context.Context, tx pgx.Tx, r execRow) (bool, error) {
	var held bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+schema+`.live_permits WHERE execution_id = $1 AND state = 'held')`,
		r.ExecutionID).Scan(&held)
	return held, err
}

// ReserveAttempt atomically checks and consumes one attempt, one step and
// the output and input allowances, records the owner and writes the
// `reserved` usage observation, all before any invocation. Reservation
// state that an earlier owner left behind is fenced first: an older
// `reserved` attempt becomes `unknown` (its owner can no longer complete
// it). A live execution never reserves a model attempt while another model
// attempt is reserved or unknown (ErrAttemptUnresolved), and never without
// its held permit. When a bound or the preparation deadline is exhausted
// the execution fails and ErrPreparationExhausted is returned.
func (f Followups) ReserveAttempt(ctx context.Context, ref ports.ExecutionRef, rq ports.Reservation) (ports.Attempt, error) {
	var out ports.Attempt
	var exhausted bool
	kind := rq.Kind
	if kind != "model" && kind != "tool" {
		return out, fmt.Errorf("unknown attempt kind %q", kind)
	}
	err := f.inTx(ctx, "reserve_attempt", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if r.State != domain.StateRunning || r.PreparationDeadline == nil {
			return domain.ErrStaleAttempt
		}
		now, err := clock(ctx, tx)
		if err != nil {
			return err
		}
		live := r.ModelMode == domain.ModeVertex
		if live && kind == "model" {
			var unresolved bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+schema+`.attempts WHERE execution_id = $1 AND kind = 'model'
				AND state IN ('reserved', 'unknown'))`, r.ExecutionID).Scan(&unresolved); err != nil {
				return err
			}
			if unresolved {
				return domain.ErrAttemptUnresolved
			}
			held, err := livePermitHeld(ctx, tx, r)
			if err != nil {
				return err
			}
			if !held {
				return domain.ErrLivePermit
			}
		}
		if err := f.fenceReserved(ctx, tx, r, kind, now, "superseded", "superseded by a later reservation"); err != nil {
			return err
		}
		count, limit := r.ToolAttempts, domain.MaxToolAttempts
		if kind == "model" {
			count, limit = r.ModelAttempts, domain.MaxModelAttempts
		}
		outputUnits, inputUnits := rq.OutputUnits, rq.InputUnits
		if kind != "model" {
			outputUnits, inputUnits = 0, 0
		}
		code := ""
		switch {
		case count >= limit || r.Steps >= domain.MaxSteps:
			code = domain.ErrorBudgetExhausted
		case outputUnits < 0 || outputUnits > domain.MaxOutputTokens || r.OutputUnitsReserved+outputUnits > domain.MaxOutputUnitsTotal,
			inputUnits < 0 || inputUnits > domain.MaxInputUnitsPerAttempt || r.InputUnitsReserved+inputUnits > domain.MaxInputUnitsTotal:
			code = domain.ErrorBudgetExhausted
		case r.PreparationDeadline.Sub(now) < time.Second:
			code = domain.ErrorPreparationExpired
		}
		if code != "" {
			exhausted = true
			return f.fail(ctx, tx, &r, code, "system")
		}
		deadline := now.Add(domain.ModelCallTimeout)
		if r.PreparationDeadline.Before(deadline) {
			deadline = *r.PreparationDeadline
		}
		out = ports.Attempt{Kind: kind, Ordinal: count + 1, Step: r.Steps + 1, Owner: rq.Owner, State: domain.AttemptReserved, Deadline: deadline}
		if _, err := tx.Exec(ctx, `INSERT INTO `+schema+`.attempts
			(environment_id, tenant_id, execution_id, kind, ordinal, step, owner_token, state, reserved_output_tokens, reserved_at, deadline,
			 reserved_input_units, dispatch_tracked)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'reserved', $8, $9, $10, $11, true)`,
			r.EnvironmentID, r.TenantID, r.ExecutionID, kind, out.Ordinal, out.Step, rq.Owner, outputUnits, now, deadline, inputUnits); err != nil {
			return err
		}
		col := "tool_attempts"
		if kind == "model" {
			col = "model_attempts"
		}
		if _, err := tx.Exec(ctx, `UPDATE `+schema+`.executions SET `+col+` = `+col+` + 1, steps = steps + 1,
			output_tokens_reserved = output_tokens_reserved + $2, input_units_reserved = input_units_reserved + $3,
			updated_at = clock_timestamp() WHERE execution_id = $1`, r.ExecutionID, outputUnits, inputUnits); err != nil {
			return err
		}
		return insertUsage(ctx, tx, r, usageRow{kind: kind, ordinal: out.Ordinal, observation: "reserved", origin: "runtime",
			outcome: domain.AttemptReserved, tool: rq.Tool, source: "reserved_only", reservedIn: inputUnits, reservedOut: outputUnits,
			costStatus: costFor(r.ModelMode, "")})
	})
	if err == nil && exhausted {
		err = domain.ErrPreparationExhausted
	}
	return out, err
}

// fenceReserved classifies the execution's earlier `reserved` attempts of
// kind as `unknown`: a new reservation supersedes their owners, whose
// completions then fail the owner/state fence. Their reservations stay
// spent; the `completed` observation records the unknown outcome.
func (f Followups) fenceReserved(ctx context.Context, tx pgx.Tx, r execRow, kind string, now time.Time, code, note string) error {
	rows, err := tx.Query(ctx, `UPDATE `+schema+`.attempts SET state = 'unknown', completed_at = $3, outcome_code = $4
		WHERE execution_id = $1 AND kind = $2 AND state = 'reserved'
		RETURNING ordinal, reserved_input_units, reserved_output_tokens`, r.ExecutionID, kind, now, code)
	if err != nil {
		return err
	}
	type fenced struct{ ordinal, in, out int }
	var all []fenced
	for rows.Next() {
		var x fenced
		if err := rows.Scan(&x.ordinal, &x.in, &x.out); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range all {
		src := "not_reported"
		if kind == "tool" {
			src = "not_applicable"
		}
		if err := insertUsage(ctx, tx, r, usageRow{kind: kind, ordinal: x.ordinal, observation: "completed", origin: "runtime",
			outcome: domain.AttemptUnknown, tool: toolName(kind), source: src, reservedIn: x.in, reservedOut: x.out,
			costStatus: costFor(r.ModelMode, maestro.CostUnknown), note: note}); err != nil {
			return err
		}
	}
	return nil
}

func toolName(kind string) string {
	if kind == "tool" {
		return "contacts.read"
	}
	return ""
}

// costFor is the cost status of an observation: deterministic executions
// have no price; otherwise the given status, unknown by default.
func costFor(mode, status string) string {
	if mode == domain.ModeMock {
		return maestro.CostNotApplicable
	}
	if status == "" {
		return maestro.CostUnknown
	}
	return status
}

type usageRow struct {
	kind                    string
	ordinal                 int
	observation, origin     string
	outcome, tool           string
	requestID, source       string
	reservedIn, reservedOut int
	usage                   maestro.Usage
	costStatus, rate, cur   string
	amount                  *int64
	note                    string
}

// insertUsage writes one ledger observation. A second write of the same
// (attempt, observation) is accepted only when it is identical (replay);
// a different one is a conflict, never a silent overwrite.
func insertUsage(ctx context.Context, tx pgx.Tx, r execRow, u usageRow) error {
	args := []any{r.EnvironmentID, r.TenantID, r.ExecutionID, u.kind, u.ordinal, u.observation, u.origin, u.outcome,
		r.ModelMode, r.Provider, nullable(r.ModelID), r.BudgetVersion, nullable(u.tool), nullable(u.requestID), u.source,
		u.reservedIn, u.reservedOut, u.usage.InputUnits, u.usage.OutputUnits, u.usage.ReasoningUnits, u.usage.CachedInputUnits,
		nullable(u.rate), nullable(u.cur), u.amount, u.costStatus, nullable(u.note)}
	tag, err := tx.Exec(ctx, `INSERT INTO `+schema+`.usage_events
		(environment_id, tenant_id, execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode, provider,
		 model_id, budget_version, tool, provider_request_id, quantity_source, reserved_input_units, reserved_output_units,
		 input_units, output_units, reasoning_units, cached_input_units, rate_version, currency, amount_micros, cost_status, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26)
		ON CONFLICT (execution_id, attempt_kind, attempt_ordinal, observation) DO NOTHING`, args...)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var same bool
	if err := tx.QueryRow(ctx, `SELECT outcome = $5 AND quantity_source = $6 AND input_units IS NOT DISTINCT FROM $7
		AND output_units IS NOT DISTINCT FROM $8 AND reasoning_units IS NOT DISTINCT FROM $9
		AND provider_request_id IS NOT DISTINCT FROM $10 AND amount_micros IS NOT DISTINCT FROM $11
		FROM `+schema+`.usage_events WHERE execution_id = $1 AND attempt_kind = $2 AND attempt_ordinal = $3 AND observation = $4`,
		r.ExecutionID, u.kind, u.ordinal, u.observation, u.outcome, u.source, u.usage.InputUnits, u.usage.OutputUnits,
		u.usage.ReasoningUnits, nullable(u.requestID), u.amount).Scan(&same); err != nil {
		return err
	}
	if !same {
		return domain.ErrConflictingObservation
	}
	return nil
}

// ConfirmDispatch is the last local authorization of a live model attempt,
// immediately before transport: the attempt is still reserved by this
// owner, inside its deadline, and the execution still holds its permit.
// It records the confirming process and the database instant in the same
// transaction (written once). It narrows but cannot close the window
// between this check and the send; that window is why an unresolved
// attempt keeps admission blocked until that process is proven retired
// (RDV2-WS-P05-CORRECTIONS F01).
func (f Followups) ConfirmDispatch(ctx context.Context, ref ports.ExecutionRef, a ports.Attempt, process string) error {
	if _, err := procid.Parse(process); err != nil {
		return fmt.Errorf("%w: no dispatch process identity", domain.ErrDispatchFenced)
	}
	return f.inTx(ctx, "confirm_dispatch", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		held := true
		if r.ModelMode == domain.ModeVertex {
			if held, err = livePermitHeld(ctx, tx, r); err != nil {
				return err
			}
		}
		if !held || r.State != domain.StateRunning {
			return domain.ErrDispatchFenced
		}
		tag, err := tx.Exec(ctx, `UPDATE `+schema+`.attempts SET dispatch_process = $5, dispatch_confirmed_at = clock_timestamp()
			WHERE execution_id = $1 AND kind = $2 AND ordinal = $3 AND owner_token = $4 AND state = 'reserved'
			  AND dispatch_tracked AND dispatch_process IS NULL AND clock_timestamp() < deadline`,
			r.ExecutionID, a.Kind, a.Ordinal, a.Owner, process)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrDispatchFenced
		}
		return nil
	})
}

// CompleteAttempt records an attempt outcome and its `completed` usage
// observation in one transaction, fenced by the owner token and the
// reserved state; success is also fenced by the attempt deadline. A fenced
// completion changes no attempt, proposal or state (ErrStaleAttempt), but a
// response that did arrive is kept as a truthful `late` observation.
func (f Followups) CompleteAttempt(ctx context.Context, ref ports.ExecutionRef, a ports.Attempt, o ports.AttemptOutcome) error {
	switch o.State {
	case domain.AttemptSucceeded, domain.AttemptFailed, domain.AttemptUnknown:
	default:
		return fmt.Errorf("unknown attempt outcome %q", o.State)
	}
	var stale bool
	err := f.inTx(ctx, "complete_attempt", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		cond := ""
		if o.State == domain.AttemptSucceeded {
			cond = ` AND clock_timestamp() < deadline`
		}
		var res any
		if len(o.Result) > 0 {
			res = string(o.Result)
		}
		var units any
		if o.Usage.Source == maestro.SourceSynthetic && o.Usage.OutputUnits != nil {
			units = *o.Usage.OutputUnits
		} else if a.Kind == "tool" || o.State != domain.AttemptSucceeded {
			units = 0
		}
		var reservedIn, reservedOut int
		err = tx.QueryRow(ctx, `UPDATE `+schema+`.attempts SET state = $1, completed_at = clock_timestamp(), outcome_code = $2,
			result = $3::jsonb, synthetic_units = $4, provider_request_id = $11
			WHERE execution_id = $5 AND environment_id = $6 AND tenant_id = $7 AND kind = $8 AND ordinal = $9 AND owner_token = $10
			  AND state = 'reserved'`+cond+`
			RETURNING reserved_input_units, reserved_output_tokens`,
			o.State, nullable(o.Code), res, units, ref.ExecutionID, ref.EnvironmentID, ref.TenantID, a.Kind, a.Ordinal, a.Owner,
			nullable(o.RequestID)).Scan(&reservedIn, &reservedOut)
		observation := "completed"
		if errors.Is(err, pgx.ErrNoRows) {
			stale = true
			// Only a response that actually arrived for this owner's own
			// reservation is worth recording; nothing else is known.
			if o.Usage.Source != maestro.SourceProviderReported && o.Usage.Source != maestro.SourceSynthetic {
				return nil
			}
			if err := tx.QueryRow(ctx, `SELECT reserved_input_units, reserved_output_tokens FROM `+schema+`.attempts
				WHERE execution_id = $1 AND kind = $2 AND ordinal = $3 AND owner_token = $4`,
				r.ExecutionID, a.Kind, a.Ordinal, a.Owner).Scan(&reservedIn, &reservedOut); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil
				}
				return err
			}
			observation = "late"
		} else if err != nil {
			return err
		}
		src := o.Usage.Source
		switch {
		case a.Kind == "tool":
			src = "not_applicable"
		case src == "":
			src = "not_reported"
		}
		return insertUsage(ctx, tx, r, usageRow{kind: a.Kind, ordinal: a.Ordinal, observation: observation, origin: "runtime",
			outcome: o.State, tool: toolName(a.Kind), requestID: o.RequestID, source: src, reservedIn: reservedIn,
			reservedOut: reservedOut, usage: o.Usage, costStatus: costFor(r.ModelMode, o.CostStatus), rate: o.RateVersion,
			cur: o.Currency, amount: o.AmountMicros})
	})
	if err == nil && stale {
		err = domain.ErrStaleAttempt
	}
	return err
}

// PublishProposal persists the one immutable proposal revision and moves
// running -> awaiting_approval. Re-entry returns the stored revision. The
// winning model attempt and the preparation deadline are rechecked with the
// database clock under the lock, so a late completion cannot publish.
func (f Followups) PublishProposal(ctx context.Context, ref ports.ExecutionRef, a ports.Attempt, content string) (ports.Proposal, error) {
	var out ports.Proposal
	var expired bool
	err := f.inTx(ctx, "publish_proposal", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		if r.Proposal != nil {
			out = *r.Proposal
			return nil
		}
		if r.State != domain.StateRunning || r.PreparationDeadline == nil {
			return domain.ErrStaleAttempt
		}
		if !r.Now.Before(*r.PreparationDeadline) {
			expired = true
			return f.fail(ctx, tx, &r, domain.ErrorPreparationExpired, "system")
		}
		var winner int
		err = tx.QueryRow(ctx, `SELECT ordinal FROM `+schema+`.attempts WHERE execution_id = $1 AND kind = 'model'
			AND ordinal = $2 AND owner_token = $3 AND state = 'succeeded'`, r.ExecutionID, a.Ordinal, a.Owner).Scan(&winner)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrStaleAttempt
		}
		if err != nil {
			return err
		}
		out = ports.Proposal{Revision: domain.ProposalRevisionFirst, Content: content, ContentHash: domain.ContentHash(content),
			CreatedAt: r.Now, ApprovalExpiresAt: r.Now.Add(domain.ApprovalWindow)}
		if err := tx.QueryRow(ctx, `INSERT INTO `+schema+`.proposals
			(environment_id, tenant_id, execution_id, revision, content, content_hash, agent_definition, provider, model_attempt,
			 created_at, approval_expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::timestamptz, $10::timestamptz + interval '300 seconds') RETURNING approval_expires_at`,
			r.EnvironmentID, r.TenantID, r.ExecutionID, out.Revision, content, out.ContentHash, r.AgentDefinition, r.Provider,
			winner, r.Now).Scan(&out.ApprovalExpiresAt); err != nil {
			return err
		}
		return f.transition(ctx, tx, &r, domain.StateAwaitingApproval, "", event{actorKind: "agent", action: "proposal.published", revision: out.Revision})
	})
	if err == nil && expired {
		err = domain.ErrPreparationExhausted
	}
	return out, err
}

// ResolveDecisionOrExpire is the authoritative resolver shared by the
// signal and timer paths: a committed decision wins; otherwise the database
// clock at or after the deadline establishes expiry; otherwise pending.
func (f Followups) ResolveDecisionOrExpire(ctx context.Context, ref ports.ExecutionRef) (ports.Resolution, error) {
	var out ports.Resolution
	err := f.inTx(ctx, "resolve_decision", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		out = ports.Resolution{State: r.State, DueAt: r.DueAt}
		if r.Proposal != nil {
			out.ExpiresAt = r.Proposal.ApprovalExpiresAt
		}
		switch {
		case r.Decision != nil && r.Decision.Outcome == domain.DecisionApprove:
			out.Outcome = "approved"
		case r.Decision != nil:
			out.Outcome = domain.StateRejected
		case domain.Terminal(r.State):
			out.Outcome = r.State
		case r.State != domain.StateAwaitingApproval || r.Proposal == nil:
			return domain.ErrNotAwaitingDecision
		case !domain.DecisionWindowOpen(r.Now, r.Proposal.ApprovalExpiresAt):
			if err := f.transition(ctx, tx, &r, domain.StateExpired, "", event{actorKind: "system", action: "approval.expired",
				revision: r.Proposal.Revision}); err != nil {
				return err
			}
			out.Outcome, out.State = domain.StateExpired, r.State
		default:
			out.Outcome = "pending"
		}
		return nil
	})
	return out, err
}

func membership(ctx context.Context, tx pgx.Tx, tenant, subject string) (authz.Membership, bool, error) {
	m := authz.Membership{TenantID: tenant}
	err := tx.QueryRow(ctx, `SELECT m.record_scope,
		coalesce(array_agg(a.action ORDER BY a.action) FILTER (WHERE a.action IS NOT NULL), '{}')::text[]
		FROM rdv2_tenancy.memberships m
		LEFT JOIN rdv2_tenancy.membership_actions a ON a.tenant_id = m.tenant_id AND a.subject_id = m.subject_id
		WHERE m.tenant_id = $1 AND m.subject_id = $2 AND m.status = 'active'
		GROUP BY m.record_scope`, tenant, subject).Scan(&m.RecordScope, &m.Actions)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, false, nil
	}
	return m, err == nil, err
}

// CompleteFollowup is the protected effect: under the execution lock it
// resolves terminal state, waits for the due time, reads current authority
// (the linearization point for revocations) and inserts or retrieves the
// one follow-up, then records success, result and audit together.
func (f Followups) CompleteFollowup(ctx context.Context, ref ports.ExecutionRef, followupID string, allowed func(ports.EffectFacts) bool) (ports.Completion, error) {
	var out ports.Completion
	err := f.inTx(ctx, "complete_followup", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if err := loadDetails(ctx, tx, &r); err != nil {
			return err
		}
		out = ports.Completion{State: r.State, ErrorCode: r.ErrorCode, FollowupID: r.FollowupID, DueAt: r.DueAt}
		switch {
		case r.State == domain.StateSucceeded:
			out.Outcome = domain.StateSucceeded
			return nil
		case domain.Terminal(r.State):
			out.Outcome = r.State
			return nil
		case r.State != domain.StateScheduled || r.Decision == nil || r.Decision.Outcome != domain.DecisionApprove || r.Proposal == nil:
			return domain.ErrNotAwaitingDecision
		case r.Now.Before(r.DueAt):
			out.Outcome = "pending"
			return nil
		}
		facts := ports.EffectFacts{InitiatorSubject: r.SubjectID, ApproverSubject: r.Decision.SubjectID, Ceiling: r.Delegation,
			AgentDefinition: r.AgentDefinition}
		if facts.Initiator, facts.InitiatorOK, err = membership(ctx, tx, r.TenantID, r.SubjectID); err != nil {
			return err
		}
		if facts.Approver, facts.ApproverOK, err = membership(ctx, tx, r.TenantID, r.Decision.SubjectID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT assigned_subject_id FROM `+schema+`.contacts WHERE tenant_id = $1 AND contact_id = $2`,
			r.TenantID, r.ContactID).Scan(&facts.ContactAssignee); err != nil {
			return err
		}
		if !allowed(facts) {
			if err := f.fail(ctx, tx, &r, domain.ErrorAuthorityRevoked, "system"); err != nil {
				return err
			}
			out.Outcome, out.State, out.ErrorCode = r.State, r.State, r.ErrorCode
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+schema+`.followups
			(followup_id, environment_id, tenant_id, execution_id, contact_id, proposal_revision, content_hash, decision_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, clock_timestamp()) ON CONFLICT (environment_id, execution_id) DO NOTHING`,
			followupID, r.EnvironmentID, r.TenantID, r.ExecutionID, r.ContactID, r.Decision.Revision, r.Proposal.ContentHash,
			r.Decision.DecisionID); err != nil {
			return err
		}
		var id, hash string
		var rev int
		if err := tx.QueryRow(ctx, `SELECT followup_id::text, proposal_revision, content_hash FROM `+schema+`.followups
			WHERE environment_id = $1 AND execution_id = $2`, r.EnvironmentID, r.ExecutionID).Scan(&id, &rev, &hash); err != nil {
			return err
		}
		if rev != r.Decision.Revision || hash != r.Proposal.ContentHash {
			return domain.ErrReferenceMismatch
		}
		if err := f.transition(ctx, tx, &r, domain.StateSucceeded, "", event{actorKind: "agent", action: "followup.created",
			revision: rev}); err != nil {
			return err
		}
		out = ports.Completion{Outcome: domain.StateSucceeded, State: r.State, FollowupID: id, DueAt: r.DueAt}
		return nil
	})
	return out, err
}

// RecordFailure establishes a safe failed outcome unless the execution is
// already terminal; it never downgrades a committed success.
func (f Followups) RecordFailure(ctx context.Context, ref ports.ExecutionRef, code, actor string) (string, error) {
	var state string
	err := f.inTx(ctx, "record_failure", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if !domain.Terminal(r.State) {
			if err := f.fail(ctx, tx, &r, code, actor); err != nil {
				return err
			}
		}
		state = r.State
		return nil
	})
	return state, err
}

// RecordWorkflowRun binds the engine run to the execution once.
func (f Followups) RecordWorkflowRun(ctx context.Context, ref ports.ExecutionRef, workflowID, runID string) error {
	return f.inTx(ctx, "record_workflow_run", func(tx pgx.Tx) error {
		r, err := lockRef(ctx, tx, ref)
		if err != nil {
			return err
		}
		if r.WorkflowID != workflowID || (r.WorkflowRunID != "" && r.WorkflowRunID != runID) {
			return domain.ErrReferenceMismatch
		}
		if r.WorkflowRunID == runID {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE `+schema+`.executions SET workflow_run_id = $2, updated_at = clock_timestamp()
			WHERE execution_id = $1 AND workflow_run_id IS NULL`, r.ExecutionID, runID)
		return err
	})
}

// recoveryColumns adds the delivery status of the start command.
const recoveryColumns = execColumns + `, coalesce((SELECT o.status FROM integration.outbox o
	WHERE o.execution_id = e.execution_id AND o.kind = 'workflow.start'), '')`

func scanRecovery(row pgx.Row) (ports.Recovery, error) {
	var r execRow
	var out ports.Recovery
	e := &r.Execution
	err := row.Scan(&e.ExecutionID, &e.EnvironmentID, &e.TenantID, &e.ContactID, &e.SubjectID, &e.ClientID,
		&e.Delegation.Actions, &e.Delegation.RecordScope, &e.Instruction, &e.DueAt, &e.RequestHash, &e.AgentDefinition, &e.Provider, &e.ModelMode,
		&e.WorkflowVersion, &e.WorkflowID, &e.WorkflowRunID, &e.TraceID, &e.State, &r.version,
		&e.ErrorCode, &e.PreparationDeadline, &e.ModelAttempts, &e.ToolAttempts, &e.Steps, &e.CreatedAt,
		&e.ModelID, &e.BudgetVersion, &e.InputUnitsReserved, &e.OutputUnitsReserved, &out.StartCommand)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, domain.ErrExecutionNotFound
	}
	out.Execution = r.Execution
	return out, err
}

// FindForRecovery loads one execution of the environment by its exact ID,
// in any state and with or without a run binding (operator recovery).
func (f Followups) FindForRecovery(ctx context.Context, env, executionID string) (ports.Recovery, error) {
	if !domain.ValidUUID(executionID) {
		return ports.Recovery{}, domain.ErrExecutionNotFound
	}
	return scanRecovery(f.Pool.QueryRow(ctx, `SELECT `+recoveryColumns+` FROM `+schema+`.executions e
		WHERE e.execution_id = $1 AND e.environment_id = $2`, executionID, env))
}

// OpenExecutions lists up to limit nonterminal executions of the environment,
// bound to an engine run or not, oldest first (operator diagnostics).
func (f Followups) OpenExecutions(ctx context.Context, env string, limit int) ([]ports.Recovery, error) {
	rows, err := f.Pool.Query(ctx, `SELECT `+recoveryColumns+` FROM `+schema+`.executions e
		WHERE e.environment_id = $1 AND e.state IN ('requested', 'running', 'awaiting_approval', 'scheduled')
		ORDER BY e.created_at, e.execution_id LIMIT $2`, env, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Recovery
	for rows.Next() {
		r, err := scanRecovery(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
