-- Owner review of WSLAB-P05-CORRECTIONS (PR #10, F01/F04 reopened): data
-- correction for the attempts reserved while the schema was at 6. Additive
-- only: 00003-00007 are unchanged.
--
-- While 00006 was applied and 00007 not yet, the default of
-- dispatch_tracked was true. A worker built before 00006 (P05, 2428e3a)
-- omits the column and its dispatch confirmation records nothing, so its
-- reservation read as tracked with no confirmed dispatch: the resolution
-- procedure would require retired_without_send and could release the permit
-- although that worker may have sent. The database cannot tell such a row
-- from a reservation of the current runtime that is not yet confirmed, so
-- every unresolved model attempt without a recorded dispatch becomes
-- untracked. Both readings fail closed: the permit is refused
-- (dispatch_untracked) and needs an owner decision, and a current worker
-- holding such a reservation is fenced at confirmation (it requires a
-- tracked attempt) and does not send. Attempts with a recorded dispatch or a
-- known outcome are unchanged.
--
-- The guards of 00003 (a completed or unknown attempt is immutable) and
-- 00006 (the flag is immutable) stay in force for every other writer (the
-- runtime principal has no privilege on the column); they are suspended
-- only inside this migration's transaction, for this one column.

-- +goose Up
ALTER TABLE wslab_customer_service.attempts DISABLE TRIGGER attempts_guard, DISABLE TRIGGER attempts_guard_dispatch;
UPDATE wslab_customer_service.attempts SET dispatch_tracked = false
WHERE kind = 'model' AND dispatch_tracked AND dispatch_process IS NULL AND state IN ('reserved', 'unknown');
ALTER TABLE wslab_customer_service.attempts ENABLE TRIGGER attempts_guard, ENABLE TRIGGER attempts_guard_dispatch;

-- +goose Down
-- Data correction only: re-tracking these attempts would let a resolution
-- treat a possibly sent attempt as unsent, so Down leaves them untracked.
SELECT 1;
