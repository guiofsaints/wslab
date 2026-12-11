-- WSLAB-P04: durable synthetic follow-up journey. PostgreSQL owns business
-- records, command identities, deadlines, decisions, attempt reservations,
-- effect uniqueness and the transactional outbox; Temporal only orchestrates.
-- Additive only: P01-P03 objects are unchanged except the action allowlist.
--
-- Every row carries environment and tenant identity even though one database
-- serves one environment, and composite foreign keys keep a proposal,
-- decision, attempt, effect, event or outbox command from pointing at an
-- execution of another environment or tenant. Immutable records are
-- protected twice: the runtime principal holds no UPDATE/DELETE privilege on
-- them, and a trigger rejects UPDATE/DELETE for every role.

-- +goose Up

-- 1. Product actions of the P04 journey (labels only; grants stay in rows).
ALTER TABLE wslab_tenancy.membership_actions DROP CONSTRAINT membership_actions_action_check;
ALTER TABLE wslab_tenancy.membership_actions ADD CONSTRAINT membership_actions_action_check CHECK (
    action IN ('contacts:read', 'contacts:read-sensitive', 'followups:request', 'executions:read', 'followups:approve'));

-- Fixture grant sets applied by `make seed` (additive upgrades such as the
-- P04 actions are applied once per membership and never reinstated after a
-- deliberate revocation).
CREATE TABLE wslab_tenancy.seed_grant_sets (
    tenant_id  uuid        NOT NULL,
    subject_id text        NOT NULL,
    grant_set  text        NOT NULL CHECK (grant_set ~ '^[a-z0-9-]{1,32}$'),
    applied_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (tenant_id, subject_id, grant_set),
    FOREIGN KEY (tenant_id, subject_id) REFERENCES wslab_tenancy.memberships (tenant_id, subject_id) ON DELETE CASCADE
);

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.reject_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'wslab: % is immutable', TG_TABLE_NAME USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

-- 2. Execution: request identity, durable delegation ceiling, projection.
CREATE TABLE wslab_customer_service.executions (
    execution_id            uuid        PRIMARY KEY,
    environment_id          text        NOT NULL CHECK (environment_id ~ '^[a-z][a-z0-9-]{1,61}[a-z0-9]$'),
    tenant_id               uuid        NOT NULL,
    contact_id              uuid        NOT NULL,
    subject_id              text        NOT NULL CHECK (length(subject_id) BETWEEN 1 AND 255),
    client_id               text        NOT NULL CHECK (length(client_id) BETWEEN 1 AND 255),
    -- Effective actions and record scope at acceptance: the ceiling that a
    -- later promotion can never widen.
    delegated_actions       text[]      NOT NULL,
    delegated_record_scope  text        NOT NULL CHECK (delegated_record_scope IN ('all', 'assigned')),
    instruction             text        NOT NULL CHECK (char_length(instruction) BETWEEN 1 AND 4000 AND octet_length(instruction) <= 16000),
    due_at                  timestamptz NOT NULL,
    request_hash            text        NOT NULL CHECK (request_hash ~ '^sha256:[0-9a-f]{64}$'),
    hash_version            integer     NOT NULL CHECK (hash_version = 1),
    agent_definition        text        NOT NULL CHECK (length(agent_definition) BETWEEN 1 AND 64),
    provider                text        NOT NULL CHECK (length(provider) BETWEEN 1 AND 64),
    model_mode              text        NOT NULL CHECK (model_mode = 'mock'),
    workflow_version        text        NOT NULL CHECK (length(workflow_version) BETWEEN 1 AND 64),
    workflow_id             text        NOT NULL UNIQUE,
    workflow_run_id         text        NULL CHECK (length(workflow_run_id) BETWEEN 1 AND 128),
    trace_id                text        NULL CHECK (trace_id ~ '^[0-9a-f]{32}$'),
    state                   text        NOT NULL CHECK (state IN ('requested', 'running', 'awaiting_approval', 'scheduled',
                                                              'succeeded', 'rejected', 'expired', 'failed')),
    state_version           integer     NOT NULL DEFAULT 1 CHECK (state_version >= 1),
    error_code              text        NULL CHECK (error_code IN ('budget_exhausted', 'preparation_expired', 'preparation_failed',
                                                    'authority_revoked', 'start_delivery_failed', 'completion_failed',
                                                    'workflow_finalization_failed')),
    preparation_started_at  timestamptz NULL,
    preparation_deadline    timestamptz NULL,
    model_attempts          integer     NOT NULL DEFAULT 0 CHECK (model_attempts BETWEEN 0 AND 3),
    tool_attempts           integer     NOT NULL DEFAULT 0 CHECK (tool_attempts BETWEEN 0 AND 3),
    steps                   integer     NOT NULL DEFAULT 0 CHECK (steps BETWEEN 0 AND 6 AND steps = model_attempts + tool_attempts),
    output_tokens_reserved  integer     NOT NULL DEFAULT 0 CHECK (output_tokens_reserved BETWEEN 0 AND 1536),
    created_at              timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at              timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (environment_id, tenant_id, execution_id),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES wslab_customer_service.contacts (tenant_id, contact_id),
    CHECK ((state = 'failed') = (error_code IS NOT NULL)),
    CHECK ((preparation_started_at IS NULL) = (preparation_deadline IS NULL)),
    CHECK (preparation_deadline IS NULL OR preparation_deadline = preparation_started_at + interval '90 seconds')
);
CREATE INDEX executions_nonterminal_idx ON wslab_customer_service.executions (environment_id, state)
    WHERE state IN ('requested', 'running', 'awaiting_approval', 'scheduled');

-- Identity, request, deadline and routing columns are written once.
-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_execution_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.execution_id, NEW.environment_id, NEW.tenant_id, NEW.contact_id, NEW.subject_id, NEW.client_id,
        NEW.delegated_actions, NEW.delegated_record_scope, NEW.instruction, NEW.due_at, NEW.request_hash,
        NEW.hash_version, NEW.agent_definition, NEW.provider, NEW.model_mode, NEW.workflow_version,
        NEW.workflow_id, NEW.trace_id, NEW.created_at)
       IS DISTINCT FROM
       (OLD.execution_id, OLD.environment_id, OLD.tenant_id, OLD.contact_id, OLD.subject_id, OLD.client_id,
        OLD.delegated_actions, OLD.delegated_record_scope, OLD.instruction, OLD.due_at, OLD.request_hash,
        OLD.hash_version, OLD.agent_definition, OLD.provider, OLD.model_mode, OLD.workflow_version,
        OLD.workflow_id, OLD.trace_id, OLD.created_at) THEN
        RAISE EXCEPTION 'wslab: execution identity is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.preparation_deadline IS NOT NULL AND NEW.preparation_deadline IS DISTINCT FROM OLD.preparation_deadline THEN
        RAISE EXCEPTION 'wslab: preparation deadline is persisted once' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.workflow_run_id IS NOT NULL AND NEW.workflow_run_id IS DISTINCT FROM OLD.workflow_run_id THEN
        RAISE EXCEPTION 'wslab: workflow run is recorded once' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.model_attempts < OLD.model_attempts OR NEW.tool_attempts < OLD.tool_attempts
       OR NEW.output_tokens_reserved < OLD.output_tokens_reserved THEN
        RAISE EXCEPTION 'wslab: attempt counters never decrease' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.state IN ('succeeded', 'rejected', 'expired', 'failed') AND
       (NEW.state, NEW.error_code) IS DISTINCT FROM (OLD.state, OLD.error_code) THEN
        RAISE EXCEPTION 'wslab: terminal executions never change state' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.state_version < OLD.state_version THEN
        RAISE EXCEPTION 'wslab: state version never decreases' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER executions_guard BEFORE UPDATE ON wslab_customer_service.executions
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_execution_update();
CREATE TRIGGER executions_no_delete BEFORE DELETE ON wslab_customer_service.executions
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- 3. Durable command ledger: the public idempotency namespace is
--    (environment, tenant, operation, request_id). A decision replay under a
--    new key binds that key to the existing decision.
CREATE TABLE wslab_customer_service.commands (
    environment_id text        NOT NULL,
    tenant_id      uuid        NOT NULL,
    operation      text        NOT NULL CHECK (operation IN ('request_followup', 'decide_followup')),
    request_id     uuid        NOT NULL,
    subject_id     text        NOT NULL,
    hash_version   integer     NOT NULL CHECK (hash_version = 1),
    request_hash   text        NOT NULL CHECK (request_hash ~ '^sha256:[0-9a-f]{64}$'),
    execution_id   uuid        NOT NULL,
    decision_id    uuid        NULL,
    created_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (environment_id, tenant_id, operation, request_id),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    CHECK ((operation = 'decide_followup') = (decision_id IS NOT NULL))
);

-- 4. Immutable proposal: one revision in this increment, fixed deadline.
CREATE TABLE wslab_customer_service.proposals (
    environment_id      text        NOT NULL,
    tenant_id           uuid        NOT NULL,
    execution_id        uuid        NOT NULL,
    revision            integer     NOT NULL CHECK (revision = 1),
    content             text        NOT NULL CHECK (char_length(content) BETWEEN 1 AND 2000),
    content_hash        text        NOT NULL CHECK (content_hash ~ '^sha256:[0-9a-f]{64}$'),
    agent_definition    text        NOT NULL,
    provider            text        NOT NULL,
    model_attempt       integer     NOT NULL CHECK (model_attempt BETWEEN 1 AND 3),
    created_at          timestamptz NOT NULL,
    approval_expires_at timestamptz NOT NULL,
    PRIMARY KEY (execution_id, revision),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    CHECK (approval_expires_at = created_at + interval '300 seconds')
);

-- 5. Accepted human decision: at most one per execution.
CREATE TABLE wslab_customer_service.decisions (
    decision_id       uuid        PRIMARY KEY,
    environment_id    text        NOT NULL,
    tenant_id         uuid        NOT NULL,
    execution_id      uuid        NOT NULL UNIQUE,
    proposal_revision integer     NOT NULL,
    outcome           text        NOT NULL CHECK (outcome IN ('approve', 'reject')),
    subject_id        text        NOT NULL,
    client_id         text        NOT NULL,
    request_hash      text        NOT NULL CHECK (request_hash ~ '^sha256:[0-9a-f]{64}$'),
    accepted_at       timestamptz NOT NULL,
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    FOREIGN KEY (execution_id, proposal_revision) REFERENCES wslab_customer_service.proposals (execution_id, revision),
    UNIQUE (execution_id, decision_id)
);
-- A command or effect can only name the decision of its own execution.
ALTER TABLE wslab_customer_service.commands
    ADD FOREIGN KEY (execution_id, decision_id) REFERENCES wslab_customer_service.decisions (execution_id, decision_id);

-- 6. Durable attempt reservations (model/tool). A reserved attempt whose
--    outcome is unknown stays spent; completion is fenced by owner token and
--    the attempt deadline.
CREATE TABLE wslab_customer_service.attempts (
    environment_id   text        NOT NULL,
    tenant_id        uuid        NOT NULL,
    execution_id     uuid        NOT NULL,
    kind             text        NOT NULL CHECK (kind IN ('model', 'tool')),
    ordinal          integer     NOT NULL CHECK (ordinal BETWEEN 1 AND 3),
    step             integer     NOT NULL CHECK (step BETWEEN 1 AND 6),
    owner_token      uuid        NOT NULL,
    state            text        NOT NULL CHECK (state IN ('reserved', 'succeeded', 'failed')),
    reserved_output_tokens integer NOT NULL CHECK (reserved_output_tokens BETWEEN 0 AND 512),
    reserved_at      timestamptz NOT NULL,
    deadline         timestamptz NOT NULL,
    completed_at     timestamptz NULL,
    outcome_code     text        NULL CHECK (length(outcome_code) <= 64),
    -- Bounded, non-sensitive result reused on retry (no raw provider body).
    result           jsonb       NULL CHECK (result IS NULL OR octet_length(result::text) <= 4096),
    synthetic_units  integer     NULL CHECK (synthetic_units BETWEEN 0 AND 512),
    PRIMARY KEY (execution_id, kind, ordinal),
    UNIQUE (execution_id, step),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    CHECK ((state = 'reserved') = (completed_at IS NULL))
);
-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_attempt_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state <> 'reserved' THEN
        RAISE EXCEPTION 'wslab: a completed attempt is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF (NEW.environment_id, NEW.tenant_id, NEW.execution_id, NEW.kind, NEW.ordinal, NEW.step, NEW.owner_token,
        NEW.reserved_output_tokens, NEW.reserved_at, NEW.deadline)
       IS DISTINCT FROM
       (OLD.environment_id, OLD.tenant_id, OLD.execution_id, OLD.kind, OLD.ordinal, OLD.step, OLD.owner_token,
        OLD.reserved_output_tokens, OLD.reserved_at, OLD.deadline) THEN
        RAISE EXCEPTION 'wslab: an attempt reservation is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER attempts_guard BEFORE UPDATE ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_attempt_update();
CREATE TRIGGER attempts_no_delete BEFORE DELETE ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- 7. The one internal business effect per execution.
CREATE TABLE wslab_customer_service.followups (
    followup_id       uuid        PRIMARY KEY,
    environment_id    text        NOT NULL,
    tenant_id         uuid        NOT NULL,
    execution_id      uuid        NOT NULL,
    contact_id        uuid        NOT NULL,
    proposal_revision integer     NOT NULL,
    content_hash      text        NOT NULL,
    decision_id       uuid        NOT NULL,
    created_at        timestamptz NOT NULL,
    UNIQUE (environment_id, execution_id),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    FOREIGN KEY (execution_id, proposal_revision) REFERENCES wslab_customer_service.proposals (execution_id, revision),
    FOREIGN KEY (execution_id, decision_id) REFERENCES wslab_customer_service.decisions (execution_id, decision_id)
);

-- 8. Minimal durable transition/audit events, written with each transition.
CREATE TABLE wslab_customer_service.execution_events (
    event_id          uuid        PRIMARY KEY,
    environment_id    text        NOT NULL,
    tenant_id         uuid        NOT NULL,
    execution_id      uuid        NOT NULL,
    sequence          integer     NOT NULL CHECK (sequence >= 1),
    actor_kind        text        NOT NULL CHECK (actor_kind IN ('user', 'agent', 'system', 'operator')),
    actor_subject     text        NULL,
    client_id         text        NULL,
    action            text        NOT NULL CHECK (action ~ '^[a-z][a-z_.]{2,48}$'),
    from_state        text        NULL,
    to_state          text        NULL,
    proposal_revision integer     NULL,
    outcome_code      text        NULL CHECK (length(outcome_code) <= 64),
    occurred_at       timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (execution_id, sequence),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id)
);

CREATE TRIGGER commands_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.commands
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
CREATE TRIGGER proposals_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.proposals
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
CREATE TRIGGER decisions_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.decisions
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
CREATE TRIGGER followups_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.followups
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();
CREATE TRIGGER events_immutable BEFORE UPDATE OR DELETE ON wslab_customer_service.execution_events
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- 9. Transactional outbox, delivered by the leased dispatcher.
CREATE SCHEMA integration;
CREATE TABLE integration.outbox (
    id               uuid        PRIMARY KEY,
    environment_id   text        NOT NULL,
    tenant_id        uuid        NOT NULL,
    execution_id     uuid        NOT NULL,
    kind             text        NOT NULL CHECK (kind IN ('workflow.start', 'workflow.decision')),
    -- start:<execution_id> or decision:<decision_id>: one command per intent.
    dedup_key        text        NOT NULL UNIQUE,
    payload_version  integer     NOT NULL CHECK (payload_version = 1),
    payload          jsonb       NOT NULL CHECK (octet_length(payload::text) <= 2048),
    status           text        NOT NULL CHECK (status IN ('pending', 'inflight', 'delivered', 'dead')),
    attempts         integer     NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 10),
    lease_owner      uuid        NULL,
    lease_generation bigint      NOT NULL DEFAULT 0,
    lease_until      timestamptz NULL,
    available_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    created_at       timestamptz NOT NULL DEFAULT clock_timestamp(),
    delivered_at     timestamptz NULL,
    last_error_code  text        NULL CHECK (last_error_code ~ '^[a-z][a-z0-9_]{2,63}$'),
    FOREIGN KEY (environment_id, tenant_id, execution_id)
        REFERENCES wslab_customer_service.executions (environment_id, tenant_id, execution_id),
    CHECK ((status = 'inflight') = (lease_owner IS NOT NULL AND lease_until IS NOT NULL)),
    CHECK ((status = 'delivered') = (delivered_at IS NOT NULL))
);
CREATE INDEX outbox_due_idx ON integration.outbox (environment_id, available_at) WHERE status IN ('pending', 'inflight');
-- +goose StatementBegin
CREATE FUNCTION integration.guard_outbox_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status IN ('delivered', 'dead') THEN
        RAISE EXCEPTION 'wslab: a delivered or dead outbox command is final' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF (NEW.id, NEW.environment_id, NEW.tenant_id, NEW.execution_id, NEW.kind, NEW.dedup_key, NEW.payload_version,
        NEW.payload, NEW.created_at)
       IS DISTINCT FROM
       (OLD.id, OLD.environment_id, OLD.tenant_id, OLD.execution_id, OLD.kind, OLD.dedup_key, OLD.payload_version,
        OLD.payload, OLD.created_at)
       OR NEW.attempts < OLD.attempts OR NEW.lease_generation < OLD.lease_generation THEN
        RAISE EXCEPTION 'wslab: outbox identity is immutable and counters are monotonic' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER outbox_guard BEFORE UPDATE ON integration.outbox
    FOR EACH ROW EXECUTE FUNCTION integration.guard_outbox_update();
CREATE TRIGGER outbox_no_delete BEFORE DELETE ON integration.outbox
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.reject_mutation();

-- 10. Least privilege for the shared runtime principal (API, worker and
--     dispatcher). Immutable records: SELECT/INSERT only.
GRANT SELECT, INSERT ON wslab_customer_service.executions TO wslab_app_runtime;
GRANT UPDATE (state, state_version, error_code, workflow_run_id, preparation_started_at, preparation_deadline,
              model_attempts, tool_attempts, steps, output_tokens_reserved, updated_at)
    ON wslab_customer_service.executions TO wslab_app_runtime;
GRANT SELECT, INSERT ON wslab_customer_service.commands, wslab_customer_service.proposals,
    wslab_customer_service.decisions, wslab_customer_service.followups, wslab_customer_service.execution_events
    TO wslab_app_runtime;
GRANT SELECT, INSERT ON wslab_customer_service.attempts TO wslab_app_runtime;
GRANT UPDATE (state, completed_at, outcome_code, result, synthetic_units) ON wslab_customer_service.attempts TO wslab_app_runtime;
GRANT USAGE ON SCHEMA integration TO wslab_app_runtime;
GRANT SELECT, INSERT ON integration.outbox TO wslab_app_runtime;
GRANT UPDATE (status, attempts, lease_owner, lease_generation, lease_until, available_at, delivered_at, last_error_code)
    ON integration.outbox TO wslab_app_runtime;

-- +goose Down
DROP SCHEMA integration CASCADE;
DROP TABLE wslab_customer_service.execution_events, wslab_customer_service.followups, wslab_customer_service.attempts,
    wslab_customer_service.commands, wslab_customer_service.decisions, wslab_customer_service.proposals,
    wslab_customer_service.executions;
DROP FUNCTION wslab_customer_service.guard_attempt_update(), wslab_customer_service.guard_execution_update(),
    wslab_customer_service.reject_mutation();
DROP TABLE wslab_tenancy.seed_grant_sets;
DELETE FROM wslab_tenancy.membership_actions WHERE action IN ('followups:request', 'executions:read', 'followups:approve');
ALTER TABLE wslab_tenancy.membership_actions DROP CONSTRAINT membership_actions_action_check;
ALTER TABLE wslab_tenancy.membership_actions ADD CONSTRAINT membership_actions_action_check CHECK (
    action IN ('contacts:read', 'contacts:read-sensitive'));
