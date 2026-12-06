# Monorepo, Packages, and Dependency Rules

## Language and build decisions

Use Go for the backend, with ports and adapters around explicit capability application services. Use Next.js App Router, React, TypeScript, shadcn/ui and Tailwind CSS for the web interface. The foundation contains reference examples that demonstrate the path for future product teams; it does not implement the commercial product.

Keep one root `go.mod` and `go.sum` initially. All Go application entrypoints and shared Go packages belong to that module. pnpm workspaces manage the web application, UI/client packages and JavaScript/TypeScript tooling; pnpm does not resolve Go modules. Pin compatible released toolchains and dependencies during preflight. Commit `pnpm-lock.yaml`, `go.mod`, `go.sum`, generator configuration and the version record. Add `go.work` only if separately owned/released Go modules become necessary.

Use the root Makefile as a thin cross-language command interface. Do not add Turborepo, Nx or a custom build orchestrator to this baseline. Operational scripts under `ops/` may remain TypeScript: choosing Go for backend workloads does not require rewriting repository tooling.

## Application and data stack

Use `net/http` with chi for HTTP routing, the official MCP Go SDK for the MCP adapter, and the Temporal Go SDK for workflows and activities. Use `google.golang.org/genai` behind the live-model adapter and Go OpenTelemetry SDKs for explicit instrumentation. Provider, transport and workflow SDK types do not become domain types.

Use PostgreSQL through outbound adapters using pgx and sqlc-generated SQL access. Keep application migrations in ordered SQL files, executed by goose through one serialized migration Job with a database lock. Verify the selected goose integration's locking behavior; Kubernetes Job parallelism alone is not a cross-process database lock. Keycloak and Temporal retain their own version-matched schema tools and databases.

Use Next.js standalone output in a self-hosted Node image. The separate Nginx entry in `platform/entry/` owns TLS and route dispatch. Next serves the web experience; it does not become a second business backend. For this study, browser Client Components use the registered public OIDC client with Code + PKCE and in-memory tokens to call the Go API. Authenticated SSR, a BFF session store and authorization-bearing Server Actions are outside this slice. The Go application remains the authority for tenant/resource permissions.

## Target repository layout

The following are paths to create. This handoff currently contains specifications only.

| Path | Responsibility |
| --- | --- |
| `go.mod`, `go.sum` | One root Go module and dependency checksums |
| `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml` | Frontend/tooling workspaces and pinned JavaScript dependencies |
| `Makefile` | Discoverable cross-language commands over native tools and versioned scripts |
| `apps/web/` | Next.js App Router, React/TypeScript UI and standalone Node image |
| `apps/api/` | Go composition root, HTTP/MCP inbound adapters and health endpoints |
| `apps/api/internal/httpgen/` | Generated OpenAPI Go wire DTOs and strict chi handler contracts |
| `apps/worker/` | Go composition roots (RDV2-WS-P04): `cmd/worker` (Temporal workflow registration, activity wiring, `diagnose`, `reconcile`) and `cmd/dispatcher` (outbox lease/delivery loop); one image, process health on 127.0.0.1 |
| `capabilities/customer-service/adapters/temporal/` | Workflow, activities and start/signal deliverer; the only production package importing the Temporal SDK besides `apps/worker` |
| `internal/platform/outbox/` | Environment-scoped leased/fenced outbox store and dispatcher loop |
| `capabilities/customer-service/public.go` | Approved public application interface/facade and exposed application types |
| `capabilities/customer-service/domain/` | Pure domain rules and values |
| `capabilities/customer-service/application/` | Use cases, application commands/results and policy orchestration |
| `capabilities/customer-service/ports/` | Outbound interfaces required by the use cases |
| `capabilities/customer-service/adapters/` | Implementations such as pgx/sqlc repositories; no competing business rules |
| `internal/platform/identity/` | Trusted identity verification and server-derived authorization context |
| `internal/platform/database/` | Connections, transactions and migration wiring |
| `internal/platform/telemetry/` | OTel initialization, propagation, redaction and shutdown |
| `internal/platform/maestro/` | Bounded orchestration, model/tool ports and provider adapters |
| `internal/platform/testsupport/` | Synthetic identities, deterministic model adapter and fixtures |
| `agents/followup-assistant/` | Versioned definition, prompts, allowlist, budgets and evaluation cases |
| `contracts/http/openapi.yaml` | Canonical OpenAPI 3.0.3 HTTP/wire contract |
| `contracts/mcp/` | Tool contract metadata, canonical schema references and explicit transformations |
| `packages/api-client/` | openapi-typescript generated types and openapi-fetch client integration |
| `packages/ui/` | Shared shadcn/ui-based components, Tailwind styling and design tokens |
| `database/migrations/`, `database/seeds/` | Ordered application SQL migrations and idempotent synthetic seeds |
| `infra/bootstrap/`, `infra/gcp/study/` | Scoped CLI bootstrap and OpenTofu cloud foundation |
| `platform/entry/` | Nginx TLS entry and explicit API/MCP/Keycloak/Next routing |
| `platform/base/`, `platform/environments/study/` | Pinned tool configuration and GitOps desired state |
| `platform/local/` | Docker Compose and local adaptations |
| `config/environments/`, `config/versions.lock.yaml` | Non-secret environment inputs and exact tool/image/SDK versions |
| `releases/` | Release descriptors linking image/config/schema/agent versions |
| `ops/` | Bootstrap, access, build/deploy, verification, recovery and teardown scripts |
| `tests/integration/` | Go integration tests for authorization, SQL, outbox and durable execution |
| `tests/e2e/` | Browser acceptance journeys (Playwright), including the login helper the MCP suite drives |
| `tests/mcp/` | Real MCP-client acceptance journey and negative matrix (Go, official SDK client, tag `mcp`; RDV2-WS-P03); with tag `workflows`, the P04 workflow suite (`make test-workflows`) |
| `docs/`, `prompts/` | Technical documentation and implementation prompts in English |
| `artifacts/evidence/` | Sanitized results; owner-facing narrative reports in pt-BR |
| `artifacts/private/` | Ignored credentials, state and private exports |
| `.github/workflows/`, `.github/CODEOWNERS` | CI/release workflows and declared code ownership |

Go unit tests live beside the packages they test. The real MCP client may use the selected official Go SDK or another explicitly versioned client; protocol interoperability, not a shared language, determines acceptance. Browser/component tests remain in the pnpm toolchain.

## Dependency rules

1. Composition roots wire public capability services and adapters. Keep business decisions out of process startup.
2. Domain code has no dependencies on HTTP/chi, MCP, Temporal, PostgreSQL drivers, OTel exporters, generated transport DTOs or cloud SDKs.
3. Application services depend on domain types and required ports. Adapters implement those ports; manual constructor wiring is sufficient.
4. The capability root exposes a public facade/interface and approved application types. Its application package must not import that facade package, avoiding circular dependencies.
5. HTTP and MCP map wire data into the same application commands. A trusted worker may invoke the same public service in process; it does not need an internal HTTP hop.
6. Cross-capability access uses approved public contracts or explicit projections. Deep imports and direct writes to another capability's tables are forbidden.
7. Browser code has no database, worker, privileged identity or provider credentials. Next Server Components do not introduce an alternate authorization path.
8. Reusable Go mechanisms belong under `internal/platform`; browser/client/UI packages belong under `packages/`. Neither location is a shared business-entity dumping ground.

Go's root `internal` boundary controls access from outside the allowed import tree; it does not by itself prohibit one sibling capability from importing another's internals. Enforce the important dependency rules with one focused import/architecture check plus language-native checks.

## Contract source of truth

`contracts/http/openapi.yaml`, using OpenAPI 3.0.3, is authoritative for external HTTP payloads, path parameters, status codes and wire field names. Generate Go wire DTOs and strict chi handler interfaces with oapi-codegen. Strict generation is not complete request or authorization validation: add explicit request/schema validation and enforce domain and permission checks in the application service.

Generate TypeScript types with openapi-typescript and use openapi-fetch in `packages/api-client`. Generated artifacts are never edited by hand. A reproducible generation command and CI drift check keep Go and TypeScript aligned. TypeScript types do not replace runtime validation of untrusted data.

MCP tools expose meaningful capability actions. Use the official Go SDK's supported schema facilities to map or derive tool schemas from the generated wire DTOs where compatible. Each tool must record its canonical input/output schema references and any explicit transformation in `contracts/mcp/`. Do not assume a universal OpenAPI-to-MCP converter or identical JSON Schema dialects. Validate the selected MCP schema with the SDK and test parity for field names, required/optional/null behavior, bounds, enums, errors and returned sensitive fields.

Application commands and domain types remain independent of generated HTTP DTOs. Transport adapters translate at the boundary; the business use case does not accept an OpenAPI request object or MCP SDK request.

## Docker, access and local portability

Create separate multi-stage images for Go applications and Next. Copy all required standalone Next assets, including static/public assets, into the runtime image. Pin image digests, use non-root processes and target the GKE node architecture. Keep the entry proxy separate from the Next application image.

Nginx routes `/api/`, `/mcp`, protected-resource metadata, health/version and Keycloak paths explicitly before web routing; unrecognized well-known metadata URLs must not return a Next HTML page. Preserve the canonical `https://localhost:8443` origin and trusted internal addresses. Keep browser tokens in memory, not in localStorage or server-rendered page output.

Docker Compose uses the same database, identity, workflow and telemetry technologies. It keeps the dispatcher running locally; automatic zero-to-one activation is verified with GKE/KEDA. Support Linux/macOS or WSL2, detect the shell and Docker context, and document platform-specific prerequisites.

## Command discoverability and checks

`make help` must explain targets and environment selection. Commands call Go tools for backend builds/tests, pnpm for web/tooling and versioned scripts for operations. Local startup, cloud deployment and destruction remain separate commands. `make check` must cover both languages, contract regeneration drift and focused capability-boundary checks. See [the engineering harness](../engineering/agent-harness.md).

## Sources

- [Go dependency management](https://go.dev/doc/modules/managing-dependencies)
- [pnpm workspaces](https://pnpm.io/workspaces)
- [Next.js self-hosting](https://nextjs.org/docs/app/guides/self-hosting)
- [Official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)
- [OpenAPI TypeScript and client tooling](https://openapi-ts.dev/)
- [Version policy](../reference/version-policy.md)
