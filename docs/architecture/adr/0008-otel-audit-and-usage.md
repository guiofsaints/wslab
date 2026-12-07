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

## Amendment A3 — RDV2-WS-P05 (2026-12-07): LGTM, three signals, audit and usage

**Bundle.** The local `otel-collector` service is the official `grafana/otel-lgtm:0.42.0` image pinned by digest (Collector contrib 0.166.0, Tempo 3.1.1, Loki 3.7.11, Prometheus 3.16, Grafana 13.3.2), configured from `platform/local/observability/`. Backends are not published; Grafana listens on `127.0.0.1:3300` with a generated admin secret (`$__file{}`), anonymous access off, plugin pre-installation and update checks off. Retention is 24 hours in Tempo, Loki and Prometheus. The collector keeps the P01 file export of traces for the existing tests. No privileged, host or Docker-socket collector exists; host and container metrics are not collected.

**One log route per component.** Go processes send logs through the `otelslog` bridge (OTLP); their stdout JSON stays a local copy that is not forwarded. The web and entry containers use Docker's `fluentd` log driver (async, non-blocking, 1 MiB buffer) to the collector's Fluent Forward receiver on `127.0.0.1:24224`; a transform sets their `service.name` and environment identity and `rdv2.log.route`. Nginx `syslog` was rejected because Nginx resolves the syslog host at start and would not restart during a collector outage.

**Metrics and labels.** Go processes export request, journey, model, approval-wait, outbox, process and export-error metrics every 10 s; the dispatcher projects outbox, execution, permit and ledger state read-only from PostgreSQL. Labels are finite (route template, operation, state, mode, kind, outcome, bounded error code); execution, tenant, subject, trace and instance identifiers are never metric labels, and `service.instance.id` is neither a metric label nor a Loki index label. Spans of the worker, dispatcher and API carry `rdv2.execution.id` for correlation.

**Audit and usage are durable application state.** Transition, denial, decision and permit events are written to `execution_events` in the protecting transaction, and usage to the ledger ([ADR-0011 A3](0011-bounded-maestro-and-trust.md)). Telemetry loss never changes them: a collector outage across API and worker restarts was verified to leave audit, usage and the effect intact, with export failures bounded (SDK queues of 2,048 items, 3 s export timeout and 10 s retry window; collector exporter queues of 1,000 with a 60 s retry) and counted in `rdv2.telemetry.export.errors`. Dropped telemetry is not replayed.

**Dashboards.** Three provisioned dashboards (reference journey, platform health, study cost and usage) read real series; cloud billing panels state "not provisioned, not measured".

Verified locally; see the [P05 evidence](../../execution/evidence-index.md). Verification of the redaction and cardinality evidence (P05-A23/A25) was reopened on 2026-12-07 by the P05 review (finding F03).

## Amendment A4 — RDV2-WS-P05-CORRECTIONS (2026-12-07): evidence that can fail

The P05 review (F03) found that the live redaction and cardinality checks discarded read and decode errors, so a missing trace export or an error envelope became an empty input and "marker not found" passed on nothing. An absence is now concluded only from evidence that was read: the live checks use `tests/mcp/obsevidence`, which rejects an unreadable or empty export, malformed JSON, error envelopes, missing or null data and unparsable counts, and requires a positive control in every scanned source (the known execution in traces, its Loki records, the request route among metric label values) before an absence counts. Evidence writes propagate write and close errors. Index-label cardinality is read from the Loki series of the test window, because the label-names endpoint also answers from older index periods, and a Tempo search that reaches its result limit fails instead of being read as complete. Allowlists were not widened and nothing is masked before the scan. Deterministic regressions reproduce the earlier false pass and detect a planted marker.
