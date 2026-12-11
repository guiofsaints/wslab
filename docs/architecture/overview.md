# Architecture

wslab is a Walking Skeleton: the thinnest end-to-end slice that exercises every architectural layer of a product, from the browser and an MCP client to durable workflows, data, delivery and operations. One synthetic reference journey (request, approve and record a customer-service follow-up) demonstrates the layers. It is not a commercial product, a full CRM or a builder platform, and nothing here carries an availability commitment.

This guide defines the boundaries. Decisions and their rationale are in the [ADRs](adr/README.md); detailed references are [contracts](contracts.md), [identity and security](identity-and-security.md), [Maestro and workflows](maestro-and-workflows.md) and the [technology stack](technology-stack.md).

## System topology

```mermaid
flowchart TB
    Browser["Browser"] --> Entry
    MCPClient["MCP client"] --> Entry
    subgraph Env["One environment (local Compose project or Kubernetes namespace)"]
        Entry["entry: Nginx TLS + routing"]
        Entry --> Web["web: Next.js (presentation only)"]
        Entry --> API["api: Go HTTP + MCP adapters"]
        Entry --> IdP["Keycloak (realm per environment)"]
        API --> Cap["capability: customer-service (application services)"]
        Cap --> AppDB[("PostgreSQL wslab_app")]
        AppDB -- "transactional outbox" --> Dispatcher["dispatcher (0..1, KEDA in cloud)"]
        Dispatcher --> Temporal["Temporal server"]
        Temporal --> Worker["worker: workflows, Maestro"]
        Worker --> Cap
        Worker --> Model["model adapter: deterministic mock | Vertex AI"]
        Temporal --> WfDB[("PostgreSQL temporal, temporal_visibility")]
    end
    API -. OTLP .-> LGTM["OpenTelemetry LGTM (Grafana, Tempo, Loki, Prometheus)"]
    Worker -. OTLP .-> LGTM
    Web -. OTLP .-> LGTM
```

The same topology runs locally (Docker Compose, `https://localhost:8443`) and in the private cloud study (one GKE node, Argo CD, `https://<env>.wslab.tmp.site`). Every environment owns its databases, realm, Temporal namespace, secrets and telemetry identity ([ADR-0013](adr/0013-environment-identity-and-lifecycle.md)).

## Layers

| Layer | Location | Responsibility |
| --- | --- | --- |
| Applications | `apps/` | Composition roots and deployables. They wire capabilities and adapters; they hold no business rules. |
| Capabilities | `capabilities/<name>/` | Product-domain modules: `domain/` (pure rules), `application/` (use cases, policy orchestration), `ports/` (outbound interfaces), `adapters/` (PostgreSQL/sqlc, Temporal) and `public.go` (the facade other code may import). |
| Building blocks | `internal/platform/` | Reusable Go mechanisms with no product vocabulary: identity, authorization context, database, outbox, telemetry, Maestro (bounded model/tool runtime), environment/deployment/release records, lifecycle engine, cloud guards. |
| Shared JS/TS | `packages/` | `@wslab/ui` (shadcn/ui-style components, Tailwind) and `@wslab/api-client` (generated OpenAPI types + openapi-fetch). |
| Runtime agents | `agents/` | Versioned agent definitions: prompt, tool allowlist, budgets (`agents/followup-assistant`). |
| Contracts | `contracts/` | Canonical, language-neutral interfaces: OpenAPI 3.0.3 for HTTP, JSON Schema 2020-12 tool schemas and the pinned profile for MCP, plus the mapping checks. |

A request flows inward: an inbound adapter (HTTP handler generated from OpenAPI, or MCP tool) authenticates, builds a server-derived authorization context and calls the capability facade. The application service enforces tenant and action authorization, runs the use case and, when durable work is needed, writes the business row and its outbox command in one transaction. The dispatcher delivers the command to Temporal; the worker runs the workflow and calls the same facade in process.

**A capability is not a microservice.** `customer-service` is a module of the single Go module. It is deployed inside `api` and `worker`, and could be split later because its public facade, ports and contracts are already explicit. Splitting is a deployment decision, not a prerequisite for adding a capability.

## Deployable units

| Unit | Source | Image | Notes |
| --- | --- | --- | --- |
| api | `apps/api/cmd/api` (+ `cmd/migrate`) | `wslab-api` (distroless) | HTTP and MCP adapters; the migrator is a one-shot job from the same image |
| web | `apps/web` | `wslab-web` (Next.js standalone) | Presentation only; calls the API from the browser through `@wslab/api-client` |
| entry | `platform/entry` | `wslab-entry` (Nginx) | TLS and explicit routing of API, MCP, identity and health paths before the web catch-all |
| worker | `apps/worker/cmd/worker` | `wslab-worker` | Temporal workflows, activities, Maestro |
| dispatcher | `apps/worker/cmd/dispatcher` | `wslab-worker` (other entrypoint) | Leased, fenced outbox delivery; scaled 0..1 by KEDA in the cloud |

Third-party runtimes per environment: PostgreSQL 18.7 (application and identity databases), PostgreSQL 16.16 (Temporal), Keycloak, Temporal server, the `grafana/otel-lgtm` bundle. Exact versions and digests are pinned in [`config/versions.lock.yaml`](../../config/versions.lock.yaml).

## State owners

| State | Owner | Change path |
| --- | --- | --- |
| Application data (`identity`, `customer_service`, `runtime`, `integration`, `governance` schemas) | Capability migrations in `database/migrations`, applied by one serialized migrator under an advisory lock | Forward-only goose migrations; no automatic down migration |
| Workflow history | Temporal (environment namespace) | Workflow code versioning; history is the orchestration record, PostgreSQL rows are the read model |
| Identity (realm, clients, users) | Keycloak per environment | `ops/wslabseed` / `make seed` (idempotent, synthetic users only) |
| Audit and usage ledger | `governance` schema, written by application services | Durable, deduplicated; never derived from sampled telemetry |
| Cloud resources | OpenTofu (`infra/gcp/study`), state in a guarded GCS bucket | Reviewed saved plan, `make infra-plan` / `infra-apply` |
| Kubernetes desired state | Git (`platform/gcp-study/`), reconciled by Argo CD | Reviewed change on `main`; ephemeral environments on the `wslab-env-state` branch written by the lifecycle engine |
| Environment lifecycle (previews, staging, admission) | Lifecycle engine (`internal/platform/lifecycle`, `ops/wslabinfra`) with a single-writer ledger | Trusted events only (local: `make env-reconcile`; cloud: the `env-poller`) |
| Release identity | Immutable `wslab.release/v1alpha1` descriptors per candidate | Published by CI from `main`; promotion changes `config/deployment/render-inputs/cloud/main.yaml` |

## Dependency rules

1. Composition roots wire capability facades and adapters. Business decisions stay out of process startup.
2. Domain code imports no HTTP, MCP, Temporal, database driver, OTel exporter, generated DTO or cloud SDK.
3. Application services depend on domain types and ports; adapters implement ports with manual constructor wiring.
4. HTTP and MCP map wire data into the same application commands. The worker calls the facade in process, not over HTTP.
5. Cross-capability access goes through public facades or explicit projections. Deep imports into another capability and writes to its tables are forbidden.
6. Browser code holds no database, worker, privileged identity or provider credentials. Next.js adds no alternative authorization path (no BFF, authenticated SSR or authorization-bearing Server Actions).
7. Reusable mechanisms go to `internal/platform` (Go) or `packages/` (JS/TS); neither is a shared business-entity model.
8. Provider specifics (GCP, Vertex, Kubernetes) stay in adapters, `infra/`, `platform/` and `ops/`.

`tests/architecture` enforces the import rules; `make check-generated` enforces that generated code matches the contracts.

## Contracts

`contracts/http/openapi.yaml` is authoritative for HTTP payloads, status codes and errors (RFC 9457 problem documents). oapi-codegen generates the Go strict server (`apps/api/internal/httpgen`), openapi-typescript the TypeScript types (`packages/api-client/src/schema.gen.ts`), and sqlc the query layer (`dbgen/`). MCP tools (`contracts/mcp/`) reference canonical JSON Schemas, record explicit transformations from the HTTP operation they share a use case with, and are checked for field, bound, enum and error parity by `contracts/check.go`. Generated files are never edited by hand. Details: [contracts](contracts.md), [ADR-0005](adr/0005-shared-api-mcp-contracts.md).

## Consistency and failure behavior

- An execution and its `workflow.start` outbox command are committed in one transaction; the dispatcher starts the workflow with a stable ID derived from the execution and rejects duplicates even after the workflow closed.
- An approval decision and its `workflow.decision` command are committed together; the persisted deadline and transactional arbitration decide between a late decision and expiry.
- Model and tool attempts are reserved durably before they run (bounded budgets, one live permit); retries cannot exceed the budget.
- Delivery is at least once; the business effect is committed once by a unique execution key. Exactly-once external side effects are not claimed.

## Delivery and runtime lifecycle

```mermaid
flowchart LR
    Dev["Local: make up / checks"] --> PR["Pull request into main"]
    PR -- "env-poller + publish-preview" --> Preview["Ephemeral preview pv-*"]
    PR -- "fast-forward integration" --> Main["main commit"]
    Main -- "publish-candidate (CI)" --> Cand["Immutable candidate main-sha12 (scanned, digests)"]
    Cand -- "env-poller" --> Stg["Ephemeral staging stg-sha12"]
    Stg -- "acceptance record" --> Promo["Reviewed promotion change on main"]
    Promo -- "Argo CD sync, same digests" --> Prod["Permanent main environment"]
    Prod -- "reviewed change to an earlier accepted descriptor" --> Prod
```

OpenTofu owns cloud resources (network, cluster, registry, buckets, secrets containers, IAM). Argo CD reconciles Kubernetes desired state from Git. KEDA only scales the dispatcher between zero and one from the outbox backlog; it does not deploy anything. The `env-poller` on the operator device turns GitHub state into lifecycle events for previews and staging; promotion and rollback of `main` are reviewed Git changes. See the [operations guide](../operations/README.md).

## Known limits

One node and one PostgreSQL server per environment are shared failure boundaries. Logical backup and an isolated restore check are not point-in-time recovery or disaster recovery. The development LGTM bundle is not production monitoring. The first cloud deployment does not prove portability to another provider: OCI images, OIDC, MCP, OTLP, PostgreSQL and the contracts are the portability seams; GCP specifics live in `infra/`, `platform/gcp-study/` and adapters.
