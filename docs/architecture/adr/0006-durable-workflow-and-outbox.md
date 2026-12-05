# ADR-0006: Durable Workflow and Transactional Outbox

**Status:** Selected for study implementation; not yet implemented or verified.

## Context

The reference journey must survive worker restarts, approval waits and duplicate delivery without losing committed business intentions.

## Decision

Use one self-hosted Temporal engine with an available workflow worker. Commit business changes and outbox records in the same PostgreSQL transaction. A dedicated dispatcher delivers workflow starts and signals; KEDA scales this dispatcher from zero to one using the PostgreSQL outbox. Temporal workers are not the zero-replica demonstration.

Carry stable command/event identifiers through retries. A stable Temporal workflow ID alone is insufficient. Explicitly configure closed-workflow ID reuse as `REJECT_DUPLICATE` and running-workflow conflict as `FAIL`. Treat a known-existing response as idempotent success only after verifying the recorded execution, tenant and canonical request hash; a mismatched request is a conflict.

Maintain durable PostgreSQL deduplication records for requests, events and side effects beyond Temporal history retention. Check those records before redelivery can create or signal work. Late delivery after completion must resolve to the recorded terminal execution, not create another workflow. Deduplicate signals and business effects at their respective boundaries; do not claim global exactly-once delivery. Put nondeterministic work in activities.

History contains opaque references and bounded execution data, never tokens or provider secrets. Recheck current authorization after waiting and before the protected action. Activity retries must obey the durable execution budget and preparation deadline in [ADR-0011](0011-bounded-maestro-and-trust.md).

## Alternatives

Dapr Workflow is valid, but operating two engines is unnecessary. A bare queue would require implementing durable coordination separately.

## Consequences

The always-on coordination layer has a baseline cost. Delivery acknowledgments and workflow compatibility become explicit operational responsibilities.

## Verification

Exercise crash/retry, duplicate signals, worker restart, approval/timer behavior and dispatcher zero-to-one activation under [acceptance](../../delivery/acceptance.md). Redeliver a start and signal after workflow completion and verify no new execution or side effect. Also verify rejection of a reused identifier with another tenant/request hash and persistence of deduplication after Temporal history is unavailable.

## Revisit

Reassess topology and worker scaling after measured workload and recovery requirements change.

## Sources

- [Temporal self-hosting](https://docs.temporal.io/self-hosted-guide)
- [KEDA PostgreSQL scaler](https://keda.sh/docs/latest/scalers/postgresql/)

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

Consequence noted in P01: workflow namespaces/queues and outbox scopes must be environment-scoped (recorded as planned scope values in the environment record), and namespace names are not access control. Nothing in this ADR was implemented in P01.
