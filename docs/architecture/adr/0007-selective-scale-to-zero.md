# ADR-0007: Selective scale to zero

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business context](../../product/business-context.md) calls for elastic execution. Identity, durable coordination and observation must remain available to accept and diagnose work.

## Decision

Scale the mandatory transactional-outbox dispatcher from zero to one pod using KEDA's PostgreSQL scaler. Its query counts outstanding pending and in-flight work, including leased records. A lease must not make active work invisible to the activation signal.

Keep the Temporal workflow worker at one replica. PostgreSQL, Temporal Server and other core services stay warm. The [fixed-node profile](../../platform/gcp-study-profile.md) continues billing even when the dispatcher reaches zero. Do not add a Temporal scaler, another queue or Knative to this delivery.

## Alternatives

Keeping every worker warm misses the requested demonstration. Scaling the workflow worker introduces additional timer/version activation risks. HTTP scale-to-zero needs another activation layer.

## Consequences

Dispatcher restarts require leases, expiry recovery and idempotent workflow creation. Scale-to-zero is demonstrated for this workload only. Failed evidence must be reported, not hidden behind a manual replica change.

## Verification

Prove zero-to-one activation, crash after claim, lease recovery, no duplicated business effect and return to zero under [acceptance](../../delivery/acceptance.md).

## Revisit

Expand eligibility after measuring latency and validating additional failure modes.

## Sources

[KEDA PostgreSQL scaler](https://keda.sh/docs/2.21/scalers/postgresql/).

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

Consequence noted in P01: the proposed deployment configuration forbids generic overrides of dispatcher replicas because KEDA owns its scaling (min 0, max 1). Each environment's dispatcher must use environment-scoped leases and scaler credentials. Nothing in this ADR was implemented in P01.
