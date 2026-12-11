# Observability and FinOps

## Three separate records

| Record | Purpose | Storage behavior |
| --- | --- | --- |
| Telemetry | Diagnose behavior, latency, failures and queues | May be sampled; bounded retention |
| Audit | Establish who requested, approved and executed which action | Durable product records; no trace-sampling dependency |
| Usage ledger | Measure model/tool consumption and attributed cost | Durable, deduplicated events; estimates distinguished from reconciled cost |

Implement all three. Do not use sampled traces as a billing or authorization ledger.

## Study backend

Use the official Grafana OpenTelemetry development bundle as one self-hosted deployment for the study. Pin a released image digest, inspect its exact backend composition, and use its included Collector, metrics, log, trace and visualization services. Disable optional privileged eBPF/host instrumentation. Provision dashboards as code and replace default administrative credentials.

This image is explicitly intended for development, demonstrations and testing. A persistent volume does not make it a production observability deployment. The production roadmap replaces it with an appropriately sized supported topology.

Use the study profile's 10 GiB telemetry PVC and short configured retention, initially 24 hours where the selected backend supports it. Verify the actual retention settings; do not assume one environment variable controls every backend. Keep log volume and payload sizes bounded. Export selected evidence locally before deleting the project.

## Instrumentation contract

Initialize the Go OTel SDK in the API, worker and dispatcher composition roots before constructing instrumented clients/servers. Use the selected Go HTTP, database and Temporal integrations plus explicit application spans; keep exporters out of capability domain code. Initialize Next server instrumentation through its supported instrumentation entry point before handling requests. Export both runtimes' OTLP to the private collector and flush on graceful shutdown. Emit structured logs with trace/execution correlation and no raw authorization headers or prompts.

Give Next and the Nginx entry separate service identities and record both image versions. Nginx access/error logs and its probes must remain distinguishable from Next rendering and Go request handling. Browser OTLP export is not a mandatory dependency: do not expose the collector or credentials to the browser. Correlate the reference journey through its Go API traces and execution IDs, with Next server spans for the actual page requests. Do not fabricate a single continuous browser-to-worker trace where no browser instrumentation exists.

Common resource attributes: `service.name`, `service.version`, environment, deployment/release ID. Execution attributes: execution ID, agent version, workflow identity, tool name/version, model/provider, attempt, bounded outcome/error code. Use current supported semantic conventions and record their version.

Propagate context through HTTP and the outbox into workflow activities. Long-lived waits use linked spans and execution correlation rather than a single permanently open span. Never treat baggage as a trusted tenant authorization source.

Capture:

- API request rate, latency and error classes.
- Outbox pending/inflight/dead counts and oldest undelivered age.
- Dispatcher replicas, claims, retries and delivery latency.
- Workflow state transitions, approval/timer waits and activity failures.
- Model latency, real request attempts, input/output usage and budget stops.
- Business success, rejection, expiry, failure and human intervention.

Avoid putting tenant, execution or user IDs into every metric label. Use traces/audit/ledger queries for high-cardinality investigations.

## Health semantics

Liveness means the process is functioning; it must not restart the whole application because a model provider is unavailable. API readiness verifies its required database/schema path. It may still accept durable commands into the outbox while Temporal is temporarily unavailable. Worker readiness verifies its registration/connection path. A dispatcher at zero replicas is an expected state, not an incident by itself.

The one-replica web pod has independent private probes for the Next process and Nginx sidecar; its readiness requires both containers to be ready. Public `/health/live`, `/health/ready` and `/version` remain routed to Go and must not be reused as the containers' own liveness checks. Exercise a Next failure and an entry failure separately so an API success cannot hide a broken web surface.

Create three small dashboards:

1. **Reference journey:** requests, state outcomes, latency, model calls and approval waits.
2. **Platform health:** service readiness, outbox age/dead rows, worker status, restarts and resource use available from the selected collection profile.
3. **Study cost and usage:** configured infrastructure estimate, model/tool usage events, estimation status and bounded activity.

At least one dashboard panel, one trace query and one log query must return data from a known remote execution. An empty dashboard does not pass.

## Cost controls

The owner supplied no numeric cost ceiling. Before apply, record a current region-specific estimate for the fixed profile: VM, GKE management, disks, NAT/IP, registry/storage, expected egress and expected model calls. Show the hourly baseline and usage-based rates with date, currency, source and assumptions. Track cumulative estimated or actual cost from observed resource uptime and measured consumption; do not assume a fixed study duration. Do not invent exact prices or describe an estimate as owner-approved.

Enforce the profile's single node, single cluster, PVC caps, dispatcher maximum of one, short retention, and bounded model concurrency/calls/tokens. Do not purchase commitments or reservations. Do not assume billing free credits are available or cover compute.

Include the aggregate Next Node and Nginx sidecar requests, limits and observed consumption in the existing web workload's resource inventory. The frontend migration does not add an allowed replica or expand node capacity. Preserve separate container attribution while avoiding double-counting the shared pod or node cost.

Apply ownership/environment labels to resources. Keep a generated inventory linking resources to their provisioning owner and teardown path.

If a numeric alert amount and permissions are available, create an explicitly project-scoped budget and verify its configuration. Otherwise mark the alert item conditional, not silently completed. Alerts-only budgets do not enforce a universal cap; service-specific spend-cap features must be evaluated separately rather than assumed to cover GKE.

Billing export and OpenCost integration are optional follow-ons outside the agreed study scope. Actual billing can lag; mark current charts as estimated or pending actual records with timestamps. FinOps acceptance requires the bounded inventory, dated estimate and real product usage. A fully reconciled monthly cloud bill remains a later capability and is not a prerequisite for completing this study.

## Usage ledger

Use a stable usage-event key and provider request identity when available. Record provider/model, model configuration version, input/output units, attempt, execution, rate-table source/version, currency, cost estimate and reconciliation state. Record uncertain timed-out attempts explicitly. A retry that makes a new paid call is a new consumption attempt; repeated ingestion of one response is not.

Display mock usage separately from live-provider usage. Do not manufacture paid cost for the mock adapter. Price charged to a customer remains outside this study.

Measure cost per successful reference outcome as an analysis metric, including failed attempts. The business claim of superior efficiency remains a hypothesis for later evaluations.

Technical instrumentation configuration, dashboard definitions and code comments are written in English. Analysis and delivery reports addressed to Gui are written in pt-BR, including report files; retain quoted metric names, commands and raw evidence unchanged.

## Implemented locally in RDV2-WS-P05 (2026-12-07)

Decision record: [ADR-0008 A3](../architecture/adr/0008-otel-audit-and-usage.md); usage and budgets: [ADR-0011 A3](../architecture/adr/0011-bounded-maestro-and-trust.md). Evidence: [P05 evidence](../execution/evidence-index.md). Local Docker; the cloud study stack follows in [its own section](#cloud-study-stack-rdv2-ws-p08).

**Bundle and settings.** `grafana/otel-lgtm:0.42.0` (digest in `config/versions.lock.yaml`) runs as the `otel-collector` service with the configuration in `platform/local/observability/`:

| Component | Setting |
| --- | --- |
| Collector 0.166.0 | OTLP/HTTP `:4318` (internal only), Fluent Forward on `127.0.0.1` (`24224` for the first environment; P06 allocates one port per environment, see `make status`); `memory_limiter` 256 MiB (spike 64 MiB); `attributes/redact` drops credential-shaped and header attributes; batch 512 / max 2,048; exporters with queue 1,000 and 60 s retry; trace file export kept for the P01-P04 tests |
| Tempo 3.1.1 | block retention 24 h (`TEMPO_EXTRA_ARGS`) |
| Loki 3.7.11 | `retention_period: 24h` with compactor retention; OTLP index labels `service.name`, `service.namespace`, `deployment.environment(.name)` only |
| Prometheus 3.16 | `--storage.tsdb.retention.time=24h`; promoted resource attributes: service name, namespace, version, deployment environment |
| Grafana 13.3.2 | `127.0.0.1:3300` for the first environment (P06: one allocated port per environment, shown by `make status`), user `rdv2-admin`, password from the environment secret `grafana_admin_password`; anonymous access, sign-up, plugin pre-installation and update checks disabled |
| Go SDKs | trace and log batch queues 2,048, metric interval 10 s, export timeout 3 s, retry window 10 s; export errors counted in `rdv2.telemetry.export.errors` |

Observed on `local-p05-verify` after the suites: collector container about 480 MiB RSS; data directory about 15 MiB Tempo, 2 MiB Prometheus, 1 MiB Loki and 75 MiB Pyroscope (bundled, unused, cannot be disabled without changing the image's start script). Docker volumes have no quota; these are measurements, not limits.

**Log routes.** API, worker and dispatcher: `otelslog` bridge (OTLP); stdout JSON stays local. Web (Next) and entry (Nginx): Docker `fluentd` log driver, async and non-blocking, to Fluent Forward; the collector sets `service.name` from the tag and the environment identity from its own environment. Records carry `rdv2.log.route` (`fluentd-forward`) so a duplicate route is detectable.

**Correlation.** API spans of the request carry `rdv2.execution.id` once the execution is authorized, and its request trace ID is stored on the execution row. Dispatcher deliveries (`outbox.deliver`), worker operations (`customer_service.prepare`, `.resolve`, `.complete`, `.fail`), tool calls (`maestro.tool.invoke`) and model calls (`maestro.model.generate`) are new root spans per attempt with the same attribute; no span stays open across the approval wait and no trace context crosses the outbox. Go logs carry `execution_id` as structured metadata. Resource attributes use semantic conventions v1.40.0 plus the `rdv2.*` project attributes; no GenAI content or prompt is captured.

**Dashboards.** Folder RDV2 (provisioned from `platform/local/observability/dashboards/`, not editable in the UI): *Reference journey* (route rates/latency, executions by state, worker operations, model latency/attempts, approval wait, decisions, traces and logs of one execution), *Platform health* (running processes, outbox backlog/dead/oldest age, dispatcher results/latency, worker step errors, Go heap/goroutines, export errors, collector queues, warnings), *Study cost and usage* (attempts and units by mode, uncertain and unreported attempts, cost status, live permit, budget stops; cloud infrastructure and billing are not in it: the operator's read-only inventory estimates them at list prices). The dispatcher projects the durable values (outbox backlog, executions by state, usage ledger, live permit) from PostgreSQL, and in the cloud it scales to zero (KEDA), so those instant panels read `last_over_time(...[$__range])`: the dispatcher's last projection in the dashboard's time range, not "No data" while it sleeps.

**Investigating one execution.** With an execution ID: `SELECT trace_id FROM rdv2_customer_service.executions` for the request trace; TraceQL `{ span.rdv2.execution.id = "<id>" }` for dispatcher/worker/tool/model spans; LogQL `{service_namespace="rdv2.<env>"} | execution_id="<id>"` (Go) and `{service_namespace="rdv2.<env>", service_name="rdv2-entry"} |= "<id>"` (entry); then `execution_events` and `usage_events` for the durable audit and usage, and `GET /api/v1/usage?executionId=<id>` for the authorized read. `make test-observability` records every query and its answer.

**Cost per success.** `GET /api/v1/usage?from=&to=` returns, per model mode, `costPerSuccess` for the window's cohort: every attempt cost (failed attempts and failed executions included) divided by the succeeded executions; `undefined` without successes, `partial`/`unknown` when a price or quantity is missing or the cohort is truncated, `not_applicable` for mock. No rate table is configured, so no estimated or known cost exists in P05.

**Degraded telemetry.** With the collector stopped, journeys, audit, usage and effects continue; processes keep a local log copy and count export errors; telemetry produced during the outage beyond the bounded retry is lost and not replayed. Unsampled caller contexts are honored and export nothing.

## Cloud study stack (RDV2-WS-P08)

The study's shared bundle (`platform/gcp-study/components/observability/`, Application `rdv2-observability`) runs the same image with the local processing, retention and dashboards, from `config.yaml`: ConfigMap `lgtm-config` (the collector, Prometheus, Loki and dashboard-provider files) and `lgtm-dashboards` (the three RDV2 dashboards), mounted over the bundle's defaults; Tempo and Prometheus keep 24 hours through `TEMPO_EXTRA_ARGS` and `PROMETHEUS_EXTRA_ARGS`. The Prometheus, Loki and dashboard files and the dashboards are byte copies of `platform/local/observability/`; the collector has the local processors on the same pipelines and drops the local-only routes (no Fluent Forward receiver, no fixture trace file), and also accepts OTLP/gRPC on `:4317`. `TestCloudObservabilityIsTheLocalStack` checks the copies, the processors and the pod template's `dev.rdv2.observability/config-sha256`, which restarts the bundle when the configuration changes (its files are mounted with `subPath`).

Differences from local: OTLP is reachable only from namespaces labelled `rdv2.dev/telemetry=true` (every rendered environment); web and entry stdout logs stay in the cluster's own logging instead of Loki; Grafana is public at `https://grafana.rdv2.tmp.site` with operator SSO only (no login form, no basic auth). Queries for an investigation are the local ones with `service_namespace="rdv2.<environment id>"`, run against the backends in the pod (`kubectl -n rdv2-observability port-forward deploy/lgtm 3100 3200 9090`) or in Grafana.

## Sources

- [Official development bundle](https://github.com/grafana/docker-otel-lgtm)
- [OTel sensitive-data handling](https://opentelemetry.io/docs/security/handling-sensitive-data/)
- [OpenTelemetry Go instrumentation](https://opentelemetry.io/docs/languages/go/instrumentation/)
- [Next.js OpenTelemetry instrumentation](https://nextjs.org/docs/app/guides/open-telemetry)
- [Next.js self-hosting](https://nextjs.org/docs/app/guides/self-hosting)
- [GenAI semantic conventions](https://github.com/open-telemetry/semantic-conventions-genai)
- [GCP budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets)
- [GKE pricing](https://cloud.google.com/kubernetes-engine/pricing)
- [FinOps unit economics](https://www.finops.org/framework/capabilities/unit-economics/)
