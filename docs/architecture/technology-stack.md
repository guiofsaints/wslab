# wslab Foundation Technology Stack

**Status:** selected and implemented. The owner selected Go with ports and adapters for the backend, pnpm for the monorepo, and Next.js, React, shadcn/ui and Tailwind CSS for the frontend; the complementary choices below are the study defaults. Exact versions are in [`config/versions.lock.yaml`](../../config/versions.lock.yaml) and the native manifests.

This foundation enables people and agents to build the product later. The reference capability and UI demonstrate the engineering path; they are not a commercial MVP. There is no fixed delivery timeline. Technical documents, code and comments are English; owner-facing reports and conversation are pt-BR.

## Application and repository baseline

| Area | Selection | Purpose and boundary |
| --- | --- | --- |
| Backend language | Go | API/MCP, application services, Maestro, Temporal worker and outbox dispatcher |
| Architecture | Ports and adapters, organized by capability | Domain/application code does not depend on transport, persistence or provider SDKs |
| Go dependencies | One root `go.mod` and `go.sum` | Native Go dependency management; introduce `go.work` only if separate modules become necessary |
| Monorepo web/tooling | pnpm workspaces, one pnpm lockfile | Owns JS/TS packages, not Go dependencies |
| Command interface | Existing Makefile and versioned scripts | Invokes native Go and pnpm commands; no custom build platform |
| HTTP | `net/http` + chi | Routing, middleware and standard Go HTTP integration |
| HTTP contracts | OpenAPI 3.0.3 + oapi-codegen | Versioned contract and generated Go wire types/strict handlers; add explicit validation and authentication |
| Web client | openapi-typescript + openapi-fetch | Generated TypeScript types and a typed HTTP client in `packages/api-client` |
| Web runtime | Next.js App Router + React + TypeScript | Presentation and app shell; Go owns business use cases, authorization and persistence |
| UI | shadcn/ui + Tailwind CSS | Components and design tokens owned in `packages/ui`; choose Base UI primitives consistently for this new project |
| Browser authentication | Keycloak + keycloak-js wrapper | Public client, Authorization Code + PKCE S256, tokens in memory |
| MCP | Official MCP Go SDK | Actual authenticated MCP client/server behavior for the selected released SDK and protocol profile |

pnpm and Go Modules coexist. A `package.json` script may invoke a Go command, but it does not replace `go.mod` or `go.sum`. Start without Turborepo or Nx. Add task caching only after measured build/CI friction justifies it; inspect shadcn scaffolds because their monorepo template may introduce Turborepo.

Keep Node for Next.js and permitted tooling. Existing `ops/*.ts` scripts can remain TypeScript: choosing Go for the backend does not require rewriting every operational script. Enforce both language toolchains in CI.

## Data, workflows and agents

| Area | Selection | Purpose and boundary |
| --- | --- | --- |
| Relational data | Self-hosted PostgreSQL | The existing single-instance study profile, separate databases and credentials |
| Go database access | pgx/pgxpool + sqlc | Explicit SQL and generated typed access within adapters; no SQL types leak into domain interfaces |
| Application migrations | goose | One dedicated migration job with an explicit PostgreSQL lock; separate from Temporal schema tooling |
| Durable execution | Temporal Server + Temporal Go SDK | Approval waits, timers, workflow recovery and activity retries |
| Delivery bridge | PostgreSQL transactional outbox | Execution and command committed atomically; leased delivery with stable identities |
| Agent harness | Small application-owned Go Maestro | Versioned definitions, model/tool ports, bounded attempts, approvals, evaluation fixtures and usage records |
| Initial live model | Google Gen AI Go SDK against the supported Google Cloud model endpoint | Provider adapter behind a model port, workload identity/ADC, exact supported model selected at preflight |
| Test model | Deterministic in-process adapter | Repeatable tests, clearly distinguished from real model evidence |

Implemented: Temporal Server `1.32.2` with Go SDK `v1.52.0` on a separate per-environment PostgreSQL `16.16` (the application PostgreSQL `18.7` is outside Temporal's documented test range and is not used by the engine), the outbox dispatcher, the deterministic model and the bounded Vertex AI adapter ([ADR-0011 A3](adr/0011-bounded-maestro-and-trust.md)); see [ADR-0006 A2](adr/0006-durable-workflow-and-outbox.md) and [versions](../../config/versions.lock.yaml).

Temporal controls durable sequencing; model, database and network calls run in activities. The harness controls model/tool permissions, budgets and the proposal boundary. These roles must not become two competing workflow engines.

Generated database rows and HTTP DTOs remain adapter types. Map them to application commands/results. Use explicit constructors for dependency injection; do not add Fx/Dig or a generic repository framework for the reference capability.

## Contract ownership

`contracts/http/openapi.yaml` owns the HTTP wire contract. Generate Go adapters and TypeScript client types from the same file and reject generated-code drift in CI. OpenAPI does not own internal domain types.

MCP tool definitions refer to the relevant canonical request/result shape and document any intentional mapping under `contracts/mcp/`. The Go SDK can infer or accept explicit tool schemas, but inference alone does not guarantee preservation of OpenAPI constraints. Test required/optional/null fields, enums, bounds and safe output projection using shared positive and negative fixtures. Do not build a universal OpenAPI-to-JSON-Schema converter for three demonstration tools.

HTTP and MCP call the same public capability service. MCP permissions do not grant human approval. The pinned protocol profile determines discovery, negotiation and lifecycle; do not require an `initialize` handshake for a profile that does not use it.

## Identity, web and edge

Retain the canonical origin and issuer in [identity and security](identity-and-security.md). The initial authenticated Next experience uses Client Components and calls the Go API with the browser access token. Go validates issuer, audience, membership and resource/action policy. Do not add Auth.js, a second OIDC browser library or authenticated SSR/Server Actions to this profile.

Use a separate Nginx sidecar image in the web pod for TLS and routing. Next runs its own standalone Node process. Route `/api`, `/mcp`, OAuth metadata, `/auth`, health and version paths explicitly before forwarding ordinary web requests to Next. Preserve streaming and trusted internal backchannels. Neither Next route handlers nor the edge bypass Go authorization.

The Next image must include its required `public` and `.next/static` assets and the correct monorepo tracing root. Prefer same-origin relative API paths. Treat `NEXT_PUBLIC_*` values as build-time values; do not assume pod environment changes rewrite an already-built browser bundle. No authenticated data cache may mix subjects or tenants.

Keycloak handles identity; the Go application handles authorization. Start with application policies and tested tenant/resource checks. OpenFGA, OPA or another policy service require a demonstrated authorization problem before adoption.

## Platform and operations

| Area | Selection | Scope |
| --- | --- | --- |
| Local runtime | Docker Compose | Reproducible application and tool services |
| Initial cloud | GKE Standard | Existing one-node private study envelope; Next and Nginx must fit inside it |
| IaC | OpenTofu | Foundation resources after explicit CLI bootstrap |
| Cluster configuration | Helm for upstream tools; Kustomize for application/environment overlays | Argo owns declared desired state; no competing reconcilers |
| CI | GitHub Actions | Go and pnpm checks, builds, contract generation checks and scoped publication |
| Images | Artifact Registry | Immutable digests in release descriptors |
| Delivery | Argo CD | GitOps sync and rollback through compatible desired state |
| Secrets | Secret Manager + External Secrets Operator | Scoped identities, no secrets in Git |
| Cloud identity | Workload Identity Federation | Workloads and CI use short-lived access |
| Selective scaling | KEDA PostgreSQL scaler | Dispatcher 0..1; Temporal worker and core tools remain available |
| Backup/state storage | GCS | IaC state and study backups, exported before guarded destruction |
| Telemetry | OpenTelemetry Go, Next instrumentation, OTLP collector | Propagation, redaction, shutdown and bounded cardinality |
| Logs | Go `log/slog` and structured web logs | Correlated with execution/trace; configure actual ingestion, not only stdout output |
| Telemetry backend | Self-hosted Grafana OTel development bundle | Grafana, metrics, logs and traces for the study; not the production topology |
| FinOps | Bounded inventory, dated rates and persistent usage ledger | Infrastructure and model costs remain visible; no invented spending approval |

Kubernetes/GitOps is retained because it is part of the platform proposal to demonstrate. It remains the largest operational commitment in this foundation. The language change does not require Kafka, Redis or another cluster.

## Verification and contributor experience

| Concern | Initial tooling |
| --- | --- |
| Go correctness | `testing`, `httptest`, focused race checks and Temporal Go test suite |
| PostgreSQL integration | Testcontainers for Go where an isolated database is required; Compose for the full journey |
| Go quality | gofmt, go vet, golangci-lint and govulncheck with pinned compatible versions |
| Web quality | TypeScript, ESLint and Prettier |
| Web tests | Vitest + React Testing Library for suitable units/components; Playwright for the real browser journey |
| Contracts | OpenAPI validation, deterministic code generation and HTTP/MCP parity fixtures |
| Container/repository hygiene | Pinned image and action versions, secret scanning, container scanning and sanitized evidence |
| Adoption | `make help`, documented bootstrap, one runnable local/cloud example and a repeatable capability-extension procedure |

Do not require redundant tests that mirror generated code. Prove critical boundaries, authorization, idempotency, recovery and protocol interoperability. The foundation is ready when another person or agent can use the path with documented inputs and retained evidence.

## Deferred until justified

- Turborepo/Nx: measured task-graph/cache need.
- TanStack Query, React Hook Form or Zod: repeated client-state/form needs; do not introduce a second business-contract authority.
- Storybook: sustained component-library development beyond the small reference UI.
- Redis, Kafka, RabbitMQ or NATS: concrete caching, streaming or messaging requirements not met by the current design.
- Dapr, Crossplane, service mesh, Knative and a full API-management product: platform needs with explicit ownership and operational justification.
- Auth.js/BFF/authenticated SSR: a separate session, token propagation, cache and CSRF design.
- OpenFGA/OPA, a vector database, full builders and production HA: later product or reliability requirements.

## Primary references

- [Go Modules](https://go.dev/doc/modules/managing-dependencies) and [pnpm workspaces](https://pnpm.io/workspaces).
- [chi](https://github.com/go-chi/chi), [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) and [OpenAPI TypeScript](https://openapi-ts.dev/).
- [sqlc with pgx](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html) and [goose provider/locking](https://pressly.github.io/goose/documentation/provider/).
- [MCP Go lifecycle](https://go.sdk.modelcontextprotocol.io/protocol/) and [tool schemas](https://go.sdk.modelcontextprotocol.io/server/).
- [Temporal Go workflows](https://docs.temporal.io/develop/go/workflows/basics) and [Google Gen AI Go](https://github.com/googleapis/go-genai).
- [Next self-hosting](https://nextjs.org/docs/app/guides/self-hosting), [standalone output](https://nextjs.org/docs/app/api-reference/config/next-config-js/output) and [testing](https://nextjs.org/docs/app/guides/testing).
- [shadcn monorepo](https://ui.shadcn.com/docs/monorepo), [Base UI default](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default) and [Tailwind with Next](https://tailwindcss.com/docs/installation/framework-guides/nextjs).
- [Keycloak browser adapter](https://www.keycloak.org/securing-apps/javascript-adapter), [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/instrumentation/), [Testcontainers Go](https://golang.testcontainers.org/) and [golangci-lint](https://golangci-lint.run/).

Pin exact released versions and record actual compatibility evidence under [the version policy](../reference/version-policy.md). Tool documentation establishes capabilities, not proof that this wslab integration already works.
