# ADR-0008: Separate Telemetry, Audit and Usage Records

**Status:** Selected for study implementation; not yet implemented or verified.

## Context

Operational investigation, authorization accountability and consumption accounting need different durability and sampling behavior.

## Decision

Instrument application, worker, model and tool boundaries with OpenTelemetry. Use the self-hosted LGTM development bundle for this disposable study, with bounded resources and retention. It does not establish a production observability topology.

Maintain separate PostgreSQL audit and usage records. Audit identifies the actor, tenant, action, resource and decision. Usage records provider operation identifiers, quantities, rate/configuration provenance and whether cost is estimated or reconciled. Deduplicate usage independently of trace collection.

Correlate signals with execution, command and release identifiers. Keep secrets and sensitive payloads out of telemetry; control metric cardinality. Record infrastructure estimates separately from application usage and actual provider billing.

## Alternatives

Using sampled traces as the billing or audit ledger risks incomplete records. A distributed production monitoring stack exceeds the study's scope.

## Consequences

Observability remains replaceable through standard instrumentation. Durable accounting requires its own schema, checks and retention policy.

## Verification

Find a known execution in telemetry, inspect its audit/usage entries and verify that trace loss does not remove consumption evidence. Follow [acceptance](../../delivery/acceptance.md).

## Revisit

Replace the development bundle before production reliability or retention commitments.

## Sources

- [LGTM development bundle](https://github.com/grafana/docker-otel-lgtm)
- [OTel sensitive-data handling](https://opentelemetry.io/docs/security/handling-sensitive-data/)

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Initial proof (P01, local only):** the Go API and the Next standalone Node runtime initialize OpenTelemetry tracing with OTLP/HTTP export, W3C Trace Context propagation, bounded batch/export timeouts and retry, structured error reporting and a bounded flush on shutdown. Resources carry `service.name`, `service.namespace` (`rdv2.<env-id>`), a per-process `service.instance.id`, `service.version` (release ID), `deployment.environment.name` (tier: `development` for local/preview, `staging`, `production` for main) and the project attributes `rdv2.environment.id`, `rdv2.runtime.target`, `rdv2.release.id` and `rdv2.source.revision` when known. Go `slog` JSON logs carry `trace_id`/`span_id`.

The receiver is a pinned OpenTelemetry Collector fixture with debug and file exporters; it is not the LGTM bundle, which remains the P05 destination. Durable audit and usage records are **not implemented** (P04/P05); trace loss cannot remove them because they do not exist yet. Verified in [P01 evidence](../../execution/evidence-index.md).

## Amendment A2 — RDV2-WS-P04 (2026-12-06): minimal durable transitions and redaction

Each execution transition writes a row in `rdv2_customer_service.execution_events` in the same transaction, and each model/tool attempt is a durable reservation in `rdv2_customer_service.attempts` (outcome, owner, deadline); these are the P04 foundation for audit/usage, not the P05 accounting ledger. Worker, dispatcher and API logs carry environment/release, execution, workflow/run, outbox and attempt identifiers and bounded error categories; execution and tenant identifiers are not metric labels. The web runtime now exports spans through a redacting exporter that removes query strings and fragments from span names and URL attributes (P03 residual F02). Workflow history holds only the execution reference and step results, never the instruction or proposal content.
