-- WSLAB-P05-CORRECTIONS F01/F04: durable dispatch identity and
-- evidence-bound resolution of an uncertain live permit. Additive only:
-- 00003-00005 are unchanged and their guards stay in force.
--
-- * attempts record, at the final local authorization (ConfirmDispatch),
--   the identity "<host>/<pid>/<start>" of the process allowed to send and
--   the database instant of that authorization. Attempts that existed
--   before this migration are `dispatch_tracked = false`: whether and by
--   whom they were dispatched is unknown, so no resolution may treat them
--   as unsent;
-- * live_permits record the evidence of a resolution (machine-checked facts
--   and the operator-supplied reference, bounded JSON), and an uncertain
--   permit is released only with that evidence and never as
--   `simulated_completion` (accepted by 00005 for tests only).

-- +goose Up

-- 1. Dispatch identity, written once while the attempt is reserved.
ALTER TABLE wslab_customer_service.attempts
    ADD COLUMN dispatch_tracked      boolean     NOT NULL DEFAULT false,
    ADD COLUMN dispatch_process      text        NULL
        CHECK (dispatch_process ~ '^[a-z0-9][a-z0-9.-]{0,62}/[0-9]{1,10}/[0-9]{1,20}$'),
    ADD COLUMN dispatch_confirmed_at timestamptz NULL,
    ADD CONSTRAINT attempts_dispatch_pair CHECK ((dispatch_process IS NULL) = (dispatch_confirmed_at IS NULL)),
    ADD CONSTRAINT attempts_dispatch_tracked CHECK (dispatch_tracked OR dispatch_process IS NULL);
-- Rows that existed above are untracked; every later reservation is tracked.
ALTER TABLE wslab_customer_service.attempts ALTER COLUMN dispatch_tracked SET DEFAULT true;

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_attempt_dispatch() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.dispatch_tracked IS DISTINCT FROM OLD.dispatch_tracked THEN
        RAISE EXCEPTION 'wslab: attempt dispatch tracking is immutable' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.dispatch_process IS NOT NULL
       AND (NEW.dispatch_process, NEW.dispatch_confirmed_at) IS DISTINCT FROM (OLD.dispatch_process, OLD.dispatch_confirmed_at) THEN
        RAISE EXCEPTION 'wslab: a dispatch identity is written once' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.dispatch_process IS NULL AND NEW.dispatch_process IS NOT NULL AND (OLD.state <> 'reserved' OR NEW.state <> 'reserved') THEN
        RAISE EXCEPTION 'wslab: only a reserved attempt is confirmed for dispatch' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER attempts_guard_dispatch BEFORE UPDATE ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_attempt_dispatch();

-- 2. Resolution evidence of an uncertain permit.
ALTER TABLE wslab_customer_service.live_permits
    ADD COLUMN resolution_evidence jsonb NULL
        CHECK (resolution_evidence IS NULL
               OR (jsonb_typeof(resolution_evidence) = 'object' AND octet_length(resolution_evidence::text) <= 8192));

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_live_permit_evidence() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state = 'uncertain' AND NEW.state = 'released'
       AND (NEW.resolution_evidence IS NULL OR NEW.resolution = 'simulated_completion') THEN
        RAISE EXCEPTION 'wslab: an uncertain live permit is released only with recorded evidence' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NEW.resolution_evidence IS DISTINCT FROM OLD.resolution_evidence AND NOT (OLD.state = 'uncertain' AND NEW.state = 'released') THEN
        RAISE EXCEPTION 'wslab: resolution evidence is written only with the resolution' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER live_permits_guard_evidence BEFORE UPDATE ON wslab_customer_service.live_permits
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_live_permit_evidence();

-- 3. Least privilege for the shared runtime principal.
GRANT UPDATE (dispatch_process, dispatch_confirmed_at) ON wslab_customer_service.attempts TO wslab_app_runtime;
GRANT UPDATE (resolution_evidence) ON wslab_customer_service.live_permits TO wslab_app_runtime;

-- +goose Down
REVOKE UPDATE (resolution_evidence) ON wslab_customer_service.live_permits FROM wslab_app_runtime;
REVOKE UPDATE (dispatch_process, dispatch_confirmed_at) ON wslab_customer_service.attempts FROM wslab_app_runtime;
DROP TRIGGER live_permits_guard_evidence ON wslab_customer_service.live_permits;
DROP FUNCTION wslab_customer_service.guard_live_permit_evidence();
ALTER TABLE wslab_customer_service.live_permits DROP COLUMN resolution_evidence;
DROP TRIGGER attempts_guard_dispatch ON wslab_customer_service.attempts;
DROP FUNCTION wslab_customer_service.guard_attempt_dispatch();
ALTER TABLE wslab_customer_service.attempts DROP CONSTRAINT attempts_dispatch_tracked, DROP CONSTRAINT attempts_dispatch_pair,
    DROP COLUMN dispatch_confirmed_at, DROP COLUMN dispatch_process, DROP COLUMN dispatch_tracked;
