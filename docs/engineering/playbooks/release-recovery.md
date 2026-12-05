# Playbook — Release, Roll Back, and Restore

**Use when:** publishing an application/configuration/agent change or exercising recovery.

**Read:** [release and recovery](../../platform/release-and-recovery.md), [runbooks](../../operations/runbooks.md), [acceptance](../../delivery/acceptance.md).

1. Identify the current release and the intended code/schema/agent/tool changes.
2. Verify compatibility and focused tests/evaluations. Build once and record immutable digests.
3. Publish using the scoped identity and update Git desired state. Apply one serialized migration job when needed.
4. Observe actual deployment state and run the authenticated reference smoke; distinguish accepted deployment from verified behavior.
5. To roll back, select a compatible descriptor, revert desired state in Git, observe reconciliation and rerun smoke.
6. To rehearse data recovery, quiesce the stated writers, make protected dumps, restore into the separate bounded target and verify data/schema.
7. Remove the temporary restore target, resume the study, and retain sanitized evidence.

Never treat code rollback as reversal of external effects, mix incompatible schema versions, let Argo prune the database accidentally, or overwrite the live database to prove a restore.
