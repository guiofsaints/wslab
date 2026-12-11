-- WSLAB-P05: bounded Maestro accounting, study-wide live admission and the
-- durable usage ledger. Additive only: 00003/00004 are unchanged; their
-- immutability triggers stay in force and the new guards below add to them.
--
-- * executions pin the model identity, budget/configuration version, prompt
--   version, tool allowlist and rate version, and reserve aggregate input
--   units (monotonic) next to the existing output reservation;
-- * attempts gain the `unknown` provider outcome, a per-attempt input
--   reservation and the optional provider request ID;
-- * usage_events is the immutable, deduplicated ledger: one row per
--   (attempt, observation); trace IDs are never accounting keys;
-- * live_binding (singleton, operator-written) and live_permits (one active
--   permit at most, enforced by a unique partial index) implement the
--   study-wide single live execution in the registered main database;
-- * execution_events record the release and agent identity of each event.
--
-- Historical P04 attempts are back-filled into the ledger from stored values
-- only (synthetic units, reserved output), labelled `migration_backfill`.

-- +goose Up

-- 1. Operator usage read action (label only; grants stay in rows).
ALTER TABLE wslab_tenancy.membership_actions DROP CONSTRAINT membership_actions_action_check;
ALTER TABLE wslab_tenancy.membership_actions ADD CONSTRAINT membership_actions_action_check CHECK (
    action IN ('contacts:read', 'contacts:read-sensitive', 'followups:request', 'executions:read', 'followups:approve',
               'usage:read'));

-- 2. Executions: pinned model/budget/rate identity and aggregate input units.
ALTER TABLE wslab_customer_service.executions DROP CONSTRAINT executions_model_mode_check;
ALTER TABLE wslab_customer_service.executions
    ADD CONSTRAINT executions_model_mode_check CHECK (model_mode IN ('mock', 'vertex')),
    ADD COLUMN model_id             text    NULL CHECK (model_id ~ '^[a-z0-9][a-z0-9.@_-]{0,63}$'),
    -- followup-budget@1: the P04 limits (no input reservation);
    -- followup-budget@2: adds the aggregate input reservation.
    ADD COLUMN budget_version       text    NOT NULL DEFAULT 'followup-budget@1'
        CHECK (budget_version IN ('followup-budget@1', 'followup-budget@2')),
    ADD COLUMN prompt_version       text    NULL CHECK (length(prompt_version) BETWEEN 1 AND 64),
    ADD COLUMN tool_allowlist       text[]  NULL,
    -- NULL: no rate card applies (mock) or none is registered (unknown cost).
    ADD COLUMN rate_version         text    NULL CHECK (length(rate_version) BETWEEN 1 AND 64),
    ADD COLUMN input_units_reserved integer NOT NULL DEFAULT 0 CHECK (input_units_reserved BETWEEN 0 AND 55296),
    ADD CONSTRAINT executions_vertex_model_check CHECK (model_mode <> 'vertex' OR model_id IS NOT NULL);

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_execution_accounting() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.model_id, NEW.budget_version, NEW.prompt_version, NEW.tool_allowlist, NEW.rate_version)
       IS DISTINCT FROM (OLD.model_id, OLD.budget_version, OLD.prompt_version, OLD.tool_allowlist, OLD.rate_version) THEN
        RAISE EXCEPTION 'wslab: execution model, budget and rate identity is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.input_units_reserved < OLD.input_units_reserved THEN
        RAISE EXCEPTION 'wslab: attempt counters never decrease' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER executions_guard_accounting BEFORE UPDATE ON wslab_customer_service.executions
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_execution_accounting();

-- 3. Attempts: unknown provider outcome, input reservation, provider request.
ALTER TABLE wslab_customer_service.attempts DROP CONSTRAINT attempts_state_check;
ALTER TABLE wslab_customer_service.attempts
    ADD CONSTRAINT attempts_state_check CHECK (state IN ('reserved', 'succeeded', 'failed', 'unknown')),
    ADD COLUMN reserved_input_units integer NOT NULL DEFAULT 0 CHECK (reserved_input_units BETWEEN 0 AND 18432),
    ADD COLUMN provider_request_id  text    NULL CHECK (provider_request_id ~ '^[A-Za-z0-9._:-]{1,128}$');

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_attempt_accounting() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.reserved_input_units IS DISTINCT FROM OLD.reserved_input_units THEN
        RAISE EXCEPTION 'wslab: an attempt reservation is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER attempts_guard_accounting BEFORE UPDATE ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_attempt_accounting();

-- 4. Durable usage ledger. One row per (attempt, observation):
--    reserved   written with the reservation, before any invocation;
--    completed  the classified outcome (succeeded, failed or unknown);
--    late       a truthful response that arrived after the attempt was fenced;
--    reconciled later attributable knowledge about the same attempt.
--    Every row describes the same logical attempt; none is another charge.
CREATE TABLE wslab_customer_service.usage_events (
    usage_event_id        uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id        text        NOT NULL,
    tenant_id             uuid        NOT NULL,
    execution_id          uuid        NOT NULL,
    attempt_kind          text        NOT NULL CHECK (attempt_kind IN ('model', 'tool')),
    attempt_ordinal       integer     NOT NULL CHECK (attempt_ordinal BETWEEN 1 AND 3),
    observation           text        NOT NULL CHECK (observation IN ('reserved', 'completed', 'late', 'reconciled')),
    origin                text        NOT NULL CHECK (origin IN ('runtime', 'migration_backfill', 'operator')),
    outcome               text        NOT NULL CHECK (outcome IN ('reserved', 'succeeded', 'failed', 'unknown')),
    model_mode            text        NOT NULL CHECK (model_mode IN ('mock', 'vertex')),
    provider              text        NOT NULL CHECK (length(provider) BETWEEN 1 AND 64),
    model_id              text        NULL,
    budget_version        text        NOT NULL,
    tool                  text        NULL CHECK (tool ~ '^[a-z][a-z0-9_.]{1,47}$'),
    provider_request_id   text        NULL CHECK (provider_request_id ~ '^[A-Za-z0-9._:-]{1,128}$'),
    quantity_source       text        NOT NULL CHECK (quantity_source IN
                              ('reserved_only', 'synthetic', 'provider_reported', 'not_reported', 'not_applicable')),
    reserved_input_units  integer     NOT NULL DEFAULT 0 CHECK (reserved_input_units BETWEEN 0 AND 18432),
    reserved_output_units integer     NOT NULL DEFAULT 0 CHECK (reserved_output_units BETWEEN 0 AND 512),
    input_units           integer     NULL CHECK (input_units >= 0),
    output_units          integer     NULL CHECK (output_units >= 0),
    reasoning_units       integer     NULL CHECK (reasoning_units >= 0),
    cached_input_units    integer     NULL CHECK (cached_input_units >= 0),
    rate_version          text        NULL,
    currency              text        NULL CHECK (currency ~ '^[A-Z]{3}$'),
    -- Exact integer amount in millionths of the currency unit.
    amount_micros         bigint      NULL CHECK (amount_micros >= 0),
    cost_status           text        NOT NULL CHECK (cost_status IN ('not_applicable', 'estimated', 'unknown', 'reconciled')),
    note                  text        NULL CHECK (length(note) <= 160),
    recorded_at           timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (execution_id, attempt_kind, attempt_ordinal, observation),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    FOREIGN KEY (execution_id, attempt_kind, attempt_ordinal)
        REFERENCES wslab_customer_service.attempts (execution_id, kind, ordinal),
    -- Synthetic units exist only for the deterministic provider, which has no price.
    CHECK (quantity_source <> 'synthetic' OR model_mode = 'mock'),
    CHECK (model_mode <> 'mock' OR cost_status = 'not_applicable'),
    CHECK ((amount_micros IS NOT NULL) = (cost_status IN ('estimated', 'reconciled'))),
    CHECK (amount_micros IS NULL OR (currency IS NOT NULL AND rate_version IS NOT NULL)),
    CHECK ((observation = 'reserved') = (outcome = 'reserved'))
);
CREATE INDEX usage_events_window_idx ON wslab_customer_service.usage_events (environment_id, tenant_id, recorded_at);
CREATE TRIGGER usage_events_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.usage_events
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
-- Row triggers do not see TRUNCATE; the ledger refuses it too (also for
-- the owning migrator).
CREATE TRIGGER usage_events_no_truncate BEFORE TRUNCATE ON wslab_customer_service.usage_events
    FOR EACH STATEMENT EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- Historical attempts (P04, deterministic `mock`): stored values only.
INSERT INTO wslab_customer_service.usage_events
    (environment_id, tenant_id, execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode,
     provider, model_id, budget_version, tool, quantity_source, reserved_output_units, cost_status, note, recorded_at)
SELECT a.environment_id, a.tenant_id, a.execution_id, a.kind, a.ordinal, 'reserved', 'migration_backfill', 'reserved',
       e.model_mode, e.provider, e.model_id, e.budget_version, CASE WHEN a.kind = 'tool' THEN 'contacts.read' END,
       'reserved_only', a.reserved_output_tokens, 'not_applicable', 'historical attempt reservation (back-filled)', a.reserved_at
FROM wslab_customer_service.attempts a
JOIN wslab_customer_service.executions e ON e.execution_id = a.execution_id
ON CONFLICT (execution_id, attempt_kind, attempt_ordinal, observation) DO NOTHING;
INSERT INTO wslab_customer_service.usage_events
    (environment_id, tenant_id, execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode,
     provider, model_id, budget_version, tool, quantity_source, reserved_output_units, output_units, cost_status, note,
     recorded_at)
SELECT a.environment_id, a.tenant_id, a.execution_id, a.kind, a.ordinal, 'completed', 'migration_backfill', a.state,
       e.model_mode, e.provider, e.model_id, e.budget_version, CASE WHEN a.kind = 'tool' THEN 'contacts.read' END,
       CASE WHEN a.kind = 'tool' THEN 'not_applicable' WHEN a.synthetic_units IS NULL THEN 'not_reported' ELSE 'synthetic' END,
       a.reserved_output_tokens, CASE WHEN a.kind = 'model' THEN a.synthetic_units END, 'not_applicable',
       'historical attempt outcome (back-filled)', a.completed_at
FROM wslab_customer_service.attempts a
JOIN wslab_customer_service.executions e ON e.execution_id = a.execution_id
WHERE a.state <> 'reserved'
ON CONFLICT (execution_id, attempt_kind, attempt_ordinal, observation) DO NOTHING;

-- 5. Study-wide live admission. The binding is written by the operator (not
--    the runtime principal) in the registered main database only; the
--    runtime may acquire, block and release permits but never rebind.
CREATE TABLE wslab_foundation.live_binding (
    singleton           boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    repository_key      text        NOT NULL,
    live_environment_id text        NOT NULL CHECK (live_environment_id = 'main'),
    registered_by       text        NOT NULL CHECK (length(registered_by) BETWEEN 1 AND 64),
    registered_at       timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TRIGGER live_binding_immutable BEFORE UPDATE OR DELETE ON wslab_foundation.live_binding
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();

CREATE TABLE wslab_customer_service.live_permits (
    generation      bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    environment_id  text        NOT NULL,
    tenant_id       uuid        NOT NULL,
    execution_id    uuid        NOT NULL UNIQUE,
    state           text        NOT NULL CHECK (state IN ('held', 'uncertain', 'released')),
    acquired_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    blocked_at      timestamptz NULL,
    released_at     timestamptz NULL,
    resolution      text        NULL CHECK (resolution IN ('known_completion', 'provider_evidence', 'simulated_completion',
                                                           'retired_without_send')),
    resolution_note text        NULL CHECK (length(resolution_note) BETWEEN 8 AND 240),
    resolved_by     text        NULL CHECK (length(resolved_by) BETWEEN 1 AND 64),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    CHECK ((state = 'released') = (released_at IS NOT NULL)),
    CHECK ((resolution IS NULL) = (resolution_note IS NULL) AND (resolution IS NULL) = (resolved_by IS NULL))
);
-- At most one live execution in the study: held or blocked by uncertainty.
CREATE UNIQUE INDEX live_permits_one_active ON wslab_customer_service.live_permits ((true))
    WHERE state IN ('held', 'uncertain');

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_live_permit() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.generation, NEW.environment_id, NEW.tenant_id, NEW.execution_id, NEW.acquired_at)
       IS DISTINCT FROM (OLD.generation, OLD.environment_id, OLD.tenant_id, OLD.execution_id, OLD.acquired_at) THEN
        RAISE EXCEPTION 'wslab: live permit identity is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.state = 'released' THEN
        RAISE EXCEPTION 'wslab: a released live permit is final' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.state = 'uncertain' AND NEW.state = 'held' THEN
        RAISE EXCEPTION 'wslab: an uncertain live permit is never re-armed' USING ERRCODE = 'insufficient_privilege';
    END IF;
    -- Uncertainty is cleared only by an attributable resolution.
    IF OLD.state = 'uncertain' AND NEW.state = 'released' AND NEW.resolution IS NULL THEN
        RAISE EXCEPTION 'wslab: an uncertain live permit needs a recorded resolution' USING ERRCODE = 'insufficient_privilege';
    END IF;
    -- Every release, including the normal one, needs a terminal execution.
    IF NEW.state = 'released' AND NOT EXISTS (SELECT 1 FROM wslab_customer_service.executions e
            WHERE e.execution_id = NEW.execution_id AND e.state IN ('succeeded', 'rejected', 'expired', 'failed')) THEN
        RAISE EXCEPTION 'wslab: a live permit is released only after a terminal execution' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.state = 'released' AND EXISTS (SELECT 1 FROM wslab_customer_service.attempts a
            WHERE a.execution_id = NEW.execution_id AND a.kind = 'model' AND a.state = 'reserved') THEN
        RAISE EXCEPTION 'wslab: a live permit is never released while a model attempt is unresolved' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER live_permits_guard BEFORE UPDATE ON wslab_customer_service.live_permits
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_live_permit();
CREATE TRIGGER live_permits_no_delete BEFORE DELETE ON wslab_customer_service.live_permits
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
CREATE TRIGGER live_permits_no_truncate BEFORE TRUNCATE ON wslab_customer_service.live_permits
    FOR EACH STATEMENT EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- 6. Audit identity of each transition/denial event.
ALTER TABLE wslab_customer_service.execution_events
    ADD COLUMN release_id       text NULL CHECK (release_id ~ '^[a-z0-9][a-z0-9.-]{0,63}$'),
    ADD COLUMN agent_definition text NULL CHECK (length(agent_definition) BETWEEN 1 AND 64);

-- 7. Least privilege for the shared runtime principal.
GRANT UPDATE (input_units_reserved) ON wslab_customer_service.executions TO wslab_app_runtime;
GRANT UPDATE (provider_request_id) ON wslab_customer_service.attempts TO wslab_app_runtime;
GRANT SELECT, INSERT ON wslab_customer_service.usage_events TO wslab_app_runtime;
GRANT SELECT ON wslab_foundation.live_binding TO wslab_app_runtime;
GRANT SELECT, INSERT ON wslab_customer_service.live_permits TO wslab_app_runtime;
GRANT UPDATE (state, blocked_at, released_at, resolution, resolution_note, resolved_by)
    ON wslab_customer_service.live_permits TO wslab_app_runtime;

-- +goose Down
REVOKE UPDATE (provider_request_id) ON wslab_customer_service.attempts FROM wslab_app_runtime;
REVOKE UPDATE (input_units_reserved) ON wslab_customer_service.executions FROM wslab_app_runtime;
ALTER TABLE wslab_customer_service.execution_events DROP COLUMN agent_definition, DROP COLUMN release_id;
DROP TABLE wslab_customer_service.live_permits;
DROP FUNCTION wslab_customer_service.guard_live_permit();
DROP TABLE wslab_foundation.live_binding;
DROP TABLE wslab_customer_service.usage_events;
DROP TRIGGER attempts_guard_accounting ON wslab_customer_service.attempts;
DROP FUNCTION wslab_customer_service.guard_attempt_accounting();
ALTER TABLE wslab_customer_service.attempts DROP CONSTRAINT attempts_state_check,
    DROP COLUMN provider_request_id, DROP COLUMN reserved_input_units;
ALTER TABLE wslab_customer_service.attempts ADD CONSTRAINT attempts_state_check CHECK (state IN ('reserved', 'succeeded', 'failed'));
DROP TRIGGER executions_guard_accounting ON wslab_customer_service.executions;
DROP FUNCTION wslab_customer_service.guard_execution_accounting();
ALTER TABLE wslab_customer_service.executions DROP CONSTRAINT executions_vertex_model_check,
    DROP CONSTRAINT executions_model_mode_check, DROP COLUMN input_units_reserved, DROP COLUMN rate_version,
    DROP COLUMN tool_allowlist, DROP COLUMN prompt_version, DROP COLUMN budget_version, DROP COLUMN model_id;
ALTER TABLE wslab_customer_service.executions ADD CONSTRAINT executions_model_mode_check CHECK (model_mode = 'mock');
DELETE FROM wslab_tenancy.seed_grant_sets WHERE grant_set = 'p05-usage';
DELETE FROM wslab_tenancy.membership_actions WHERE action = 'usage:read';
ALTER TABLE wslab_tenancy.membership_actions DROP CONSTRAINT membership_actions_action_check;
ALTER TABLE wslab_tenancy.membership_actions ADD CONSTRAINT membership_actions_action_check CHECK (
    action IN ('contacts:read', 'contacts:read-sensitive', 'followups:request', 'executions:read', 'followups:approve'));
