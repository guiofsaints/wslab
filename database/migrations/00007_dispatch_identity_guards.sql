-- WSLAB-P05-CORRECTIONS independent review of 00006: tighter guards for
-- the dispatch identity and the live permit. Additive only: 00003-00006 are
-- unchanged (00006 was already applied to a task-owned environment).
--
-- * new attempts are untracked unless the runtime says otherwise: a worker
--   built before 00006 that still runs during an upgrade cannot record a
--   dispatch identity, so its attempts must not read as "never sent"
--   (00006 made every later attempt tracked by default). The current
--   runtime sets dispatch_tracked explicitly;
-- * a dispatch identity is never written at insert, and its time is the
--   database clock at the final local authorization, before the attempt
--   deadline;
-- * a held permit is never released while a model attempt of its
--   execution is reserved or has an unknown outcome (00005 checked only
--   reserved attempts; unknown ones are resolved through `uncertain`).

-- +goose Up
ALTER TABLE wslab_customer_service.attempts ALTER COLUMN dispatch_tracked SET DEFAULT false;

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_attempt_dispatch_insert() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.dispatch_process IS NOT NULL OR NEW.dispatch_confirmed_at IS NOT NULL THEN
        RAISE EXCEPTION 'wslab: a dispatch identity is recorded only at confirmation' USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER attempts_guard_dispatch_insert BEFORE INSERT ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_attempt_dispatch_insert();

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_attempt_dispatch_time() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.dispatch_process IS NULL AND NEW.dispatch_process IS NOT NULL THEN
        NEW.dispatch_confirmed_at := clock_timestamp();
        IF NEW.dispatch_confirmed_at >= OLD.deadline THEN
            RAISE EXCEPTION 'wslab: a dispatch is confirmed only before the attempt deadline' USING ERRCODE = 'insufficient_privilege';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- Runs after attempts_guard_dispatch (00006; triggers fire in name order).
CREATE TRIGGER attempts_guard_dispatch_time BEFORE UPDATE ON wslab_customer_service.attempts
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_attempt_dispatch_time();

-- +goose StatementBegin
CREATE FUNCTION wslab_customer_service.guard_live_permit_unknown() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.state = 'held' AND NEW.state = 'released' AND EXISTS (SELECT 1 FROM wslab_customer_service.attempts a
            WHERE a.execution_id = NEW.execution_id AND a.kind = 'model' AND a.state IN ('reserved', 'unknown')) THEN
        RAISE EXCEPTION 'wslab: a live permit with an unknown dispatch outcome is resolved only through uncertain'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER live_permits_guard_unknown BEFORE UPDATE ON wslab_customer_service.live_permits
    FOR EACH ROW EXECUTE FUNCTION wslab_customer_service.guard_live_permit_unknown();

-- +goose Down
DROP TRIGGER live_permits_guard_unknown ON wslab_customer_service.live_permits;
DROP FUNCTION wslab_customer_service.guard_live_permit_unknown();
DROP TRIGGER attempts_guard_dispatch_time ON wslab_customer_service.attempts;
DROP FUNCTION wslab_customer_service.guard_attempt_dispatch_time();
DROP TRIGGER attempts_guard_dispatch_insert ON wslab_customer_service.attempts;
DROP FUNCTION wslab_customer_service.guard_attempt_dispatch_insert();
ALTER TABLE wslab_customer_service.attempts ALTER COLUMN dispatch_tracked SET DEFAULT true;
