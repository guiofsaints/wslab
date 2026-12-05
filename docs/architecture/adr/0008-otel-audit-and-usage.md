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
