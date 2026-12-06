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

## Amendment A2 — RDV2-WS-P04 (2026-12-06): local durable journey

**Implemented and verified locally** (see [P04 evidence](../../execution/evidence-index.md)); remote/shared-cloud topology is not decided here.

- **Engine and pins.** Temporal Server `1.32.2` (`temporalio/server@sha256:7bf69188…0e670`), matching `temporalio/admin-tools:1.32.2` (`sha256:4a95866e…a754`) for `temporal-sql-tool` and the CLI, Go SDK `go.temporal.io/sdk v1.52.0`. The engine's persistence and visibility use a **separate, environment-owned PostgreSQL `16.16`** (`postgres:16.16-alpine3.23@sha256:9cd3f3bf…adcedfa06`), inside the major versions Temporal documents as tested; the application/Keycloak PostgreSQL `18.7` is unchanged and is not used by the engine. Schemas are set up and updated by a pinned schema job (schema role), separately from goose; the engine runs with a DML-only runtime role.
- **Topology per local environment.** Engine, worker, dispatcher and scoped tooling share an internal `workflow` network; the engine and its database share an internal `workflow-db` network. The API, web, entry and Keycloak are on neither, so they cannot reach the engine; no engine port is published. gRPC on the internal network is **plaintext**; mTLS and namespace authorization are P07/P08 obligations for any shared engine.
- **Names.** Namespace `rdv2-<env>` (72-hour retention, verified by the namespace job), task queue `rdv2-<env>-followups-v1`, workflow type `FollowupWorkflow@1`, signal `followup.decision.v1`, workflow ID `rdv2:<env>:followup:<execution-id>`. Start options: `REJECT_DUPLICATE` and `FAIL`, already-started surfaced and accepted only after the recorded identity (memo request hash, execution, tenant) matches.
- **Outbox.** The API writes PostgreSQL only. `integration.outbox` rows (`workflow.start`, `workflow.decision`) commit with the business change; the dispatcher claims due rows of its own environment with `FOR UPDATE SKIP LOCKED`, a 30-second lease (owner, generation, database clock), spends one attempt per claim, never sends under a lease with less than the 5-second call budget left, acknowledges only under the exact lease, backs off 1 s doubling to 30 s, and makes a command dead after 10 attempts or a permanent mismatch. A dead start records `start_delivery_failed` while the row is held. Delivered/dead rows are final (trigger).
- **Durable deduplication.** Request/decision command ledgers, the decision-per-execution and effect-per-execution uniqueness and the terminal-state trigger live in PostgreSQL and outlive the 72-hour history: a redelivered start or signal after completion resolves to the recorded terminal result without a new run or effect.
- **Workflow.** Activities only (no SQL, network, wall clock or randomness in workflow code); the signal is a wake-up and its payload is never trusted; the database resolver arbitrates decision vs expiry. When the workflow cannot record its safe failure (database outage beyond retries), it fails with `ProjectionReconciliationRequired` and `make reconcile-execution` closes the projection after verifying the recorded run is closed.
- **Not done in P04.** KEDA/zero-to-one dispatcher scaling, workflow retry policies, Signal-With-Start, Continue-As-New, Updates, schedules and child workflows.

## Amendment A3 — RDV2-WS-P04-CORRECTIONS (2026-12-06): start acknowledgment and recovery

The review of PR #6 reopened A2's verified claim (findings F01, F02, F06). A2 stays as the record of the first implementation; these rules replace the parts they name. Evidence: [P04 corrections](../../execution/evidence-index.md).

- **Acknowledge a start only after binding its run.** The dispatcher records the run the engine accepted in `executions.workflow_run_id` before acknowledging `workflow.start`: the run of a new start, or the `RunId` of an already-started error after an exact describe of that run matches workflow ID, type, task queue and memo request hash. A recorded run is never overwritten; an execution with a recorded run is never started again. If binding fails, the command is not acknowledged and is retried.
- **A dead start that already took effect is delivered.** When a start's attempts are spent, the dead handler (still holding the row) looks for the execution's run (a strongly consistent describe of the workflow ID, plus a listing that refuses any second run); if exactly one matching run exists it records that run and the command becomes `delivered` (`outbox.ErrSettled`); only when there is verifiably no run does it record `start_delivery_failed`. An unreachable engine leaves the row for a later claim with no further attempt limit: recording a failure the engine may contradict would be worse than waiting (correctness over liveness), and the open row stays visible as `outboxOpen` in `worker diagnose` and `make status`.
- **Reconcile by exact ID and typed status.** `make reconcile-execution` loads the execution by its ID inside the trusted environment (no position in a list), leaves terminal executions unchanged without consulting the engine, refuses a queued start, an unverifiable or mismatched run, a running run (`active_run`) and any other status that is not completed, failed, canceled, terminated or timed out (`unexpected_status`, for example paused), and otherwise records `workflow_finalization_failed` once. An execution whose start was delivered without a recorded run (the state F02 produced) is repaired from the engine's record of its workflow ID when that run has the expected identity and no other run is listed. `worker diagnose` is bounded (200, truncation reported) and recommends `reconcile` exactly when reconcile would act.
