# RDV2 laboratory foundation (`rdv2-lab`)

Reusable technical foundation for the RDV2 proposal: a Go API (ports and adapters), a Next.js web app, PostgreSQL, an Nginx TLS entry and OpenTelemetry, run locally with Docker Compose. It is a private, personal laboratory with synthetic data only. It is **not** the commercial product, and nothing here is production-ready.

| | |
| --- | --- |
| Repository | <https://github.com/guiofsaints/rdv2-lab> (immutable key `github:1485075807`) |
| Go module | `github.com/guiofsaints/rdv2-lab` |
| Current increment | `RDV2-WS-P07` — GCP foundation and release machinery: every gate has evidence (2026-12-09 19:05 -03:00, required checks `PASS`, cloud lifecycle probe on `tmp-site` included) and P07 is declared `verified` once the owner reviews and integrates `feat/rdv2-ws-p07-cloud-env-records`. Earlier text: `implemented` and applied in the owner's existing project `tmp-site` on 2026-12-09 (one fixed GKE node, GitOps platform, tool UIs over authenticated public HTTPS under `rdv2.tmp.site`); independently reviewed and corrected; integrated into `main` with the owner's approval (PR #15, #16 and #17; `main` `0c3d0d9`), every Argo CD Application follows `main`, the scanned candidate `main-b825505bf6f3` is published, and `https://main.rdv2.tmp.site` serves the owner's static page (with one branch page environment); the cloud environment records, deployable renders, cloud lifecycle and Vertex AI model selection are on `feat/rdv2-ws-p07-cloud-env-records` for review; not `verified` until its cloud lifecycle probe runs and it is integrated, and no application is deployed there yet (P08) ([status](docs/execution/status.md), [operator procedure](docs/operations/runbooks.md#9-cloud-study-operator-procedure-rdv2-ws-p07), [ADR-0015](docs/architecture/adr/0015-cloud-study-target-topology-and-public-access.md)). Earlier text: `RDV2-WS-P06` — local acceptance and ephemeral lifecycle, `verified` locally and integrated into `main` (`cd22c8f`, 2026-12-08); P01–P05 are `verified` and integrated, the model is the deterministic `mock`, and P07–P08 (private GCP and remote acceptance) are `planned` ([roadmap status report](artifacts/evidence/v0.1.0/RELATORIO-ESTADO-ROADMAP-2026-12-08.md), pt-BR). Earlier text: `RDV2-WS-P06` is `verified` locally and integrated into `main` (`e34ea63`, 2026-12-08): final fresh and retained acceptance runs passed on `064735e`, and the genuine main-derived candidate was staged, accepted and promoted into the local main on `e34ea63` ([status](docs/execution/status.md)). |
| Runtime | The application runs on local Docker Compose only. The cloud study holds the platform foundation (cluster, GitOps, identity, observability, the `main` data tier); no application deployment, published image or model inference exists there yet. |
| Entry | `https://localhost:8443` (one selected environment at a time) |

## What P01 provides

- `GET /health/live`, `GET /health/ready` (real schema/ownership query, `503` problem with a safe reason) and `GET /version` (environment, release and source identity) from a Go API generated from [`contracts/http/openapi.yaml`](contracts/http/openapi.yaml) (OpenAPI 3.0.3).
- A Next.js status page that calls the API from the browser through the generated TypeScript client, same origin.
- Ordered goose migrations under a PostgreSQL advisory lock, with positive environment ownership of the database.
- Production images for API (distroless), web (Next standalone) and entry (Nginx), trusted local TLS with a project-local CA.
- OpenTelemetry traces from the API and the Next runtime to a local collector, with W3C `traceparent` propagation through Nginx (the collector became the LGTM bundle in P05).
- A validated environment record (`config/environments/`), proposed deployment and release descriptors, and a discoverable `make` command contract.

## What P02 adds

- Keycloak 26.8.2 per environment with its own PostgreSQL database, realm `rdv2-<env>`, browser client `rdv2-web-<env>` (Authorization Code + PKCE S256) and API audience `rdv2-api-<env>`, published only under `/auth/realms/` and `/auth/resources/`.
- Go bearer-token validation and server-owned tenancy (memberships, actions, record scope) read from PostgreSQL on every request.
- The first reference capability, `capabilities/customer-service`, with one shared `GetContact` operation behind `GET /api/v1/contacts/{contactId}`, plus `GET /api/v1/me` and the public `GET /api/v1/auth/config` (contract 0.2.0).
- Browser sign-in with keycloak-js (tokens in memory only) and a contact read on the status page; `make seed` for the synthetic identities and data.
- A real MCP endpoint at `https://localhost:8443/mcp` (RDV2-WS-P03): the read-only tool `contacts_get` over the same capability, official MCP Go SDK 1.9.0 (protocol `2026-07-28`), OAuth Authorization Code + PKCE with the pre-registered client `rdv2-mcp-cli-<env>`, protected-resource metadata and an RFC 8414 alias; canonical contract in [`contracts/mcp/`](contracts/mcp/README.md).

## What P04 adds

- A durable follow-up journey on the `customer-service` capability: `POST /api/v1/followups`, `GET /api/v1/executions/{executionId}`, `POST /api/v1/executions/{executionId}/decision` (contract `0.3.0`) and the MCP tools `followups_request` / `executions_get`. The deterministic `mock-followup@1` provider prepares one immutable proposal; only a human in the web app approves or rejects within 300 seconds; an approved execution creates one internal follow-up at its due time. No live model and nothing is sent outside the platform.
- An environment-owned workflow engine: Temporal Server 1.32.2 with its own PostgreSQL 16.16 on internal networks, the `worker` and the leased/fenced outbox `dispatcher`.
- `make test-workflows ENV=<id>`, `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` and `ops/evidence/p04-evidence.sh`. See [the local guide](docs/engineering/local-foundation.md#durable-follow-up-journey-p04).

## What P05 adds

- Bounded Maestro accounting: durable input/output reservations next to the 3/3/6 attempt limits, an append-only usage ledger, one study-wide live permit (registered `main` only), a trusted tool invoker and a Vertex adapter on the Google Gen AI SDK verified only against local transport fixtures (**live Vertex not executed**; local journeys stay `mock`).
- `GET /api/v1/usage` (contract `0.4.0`, action `usage:read`) with cost status and cost per success, and a usage section in the web execution panel.
- The official `grafana/otel-lgtm` bundle: traces in Tempo, logs from every component in Loki, metrics in Prometheus, three provisioned Grafana dashboards on `127.0.0.1:3300`.
- `make test-maestro ENV=<id>`, `make test-observability ENV=<id>` and `ops/evidence/p05-evidence.sh`. See [the local guide](docs/engineering/local-foundation.md#checks) and [observability](docs/platform/observability-and-finops.md#implemented-locally-in-rdv2-ws-p05-2026-12-07).

## What P06 adds

Implemented, not verified: the final fresh and retained acceptance runs are pending.

- Several full environments at once: `make access ENV=<id>` points `https://localhost:8443` at one running environment through the `rdv2-access` selector; the others keep running privately on their own Grafana/Fluent ports.
- A local ephemeral lifecycle for preview, staging and main: trusted events through `make env-reconcile EVENT=<file>`, persisted expiry (`make env-expire`), and guarded teardown (`make env-teardown-plan ENV=<id>`, `make env-teardown ENV=<id>`) that exports and validates evidence, then removes only resources the environment provably owns.
- `make backup ENV=<id>` (coordinated dump of every database at verified quiescence) and `make restore-check BACKUP=<backup directory>` (isolated restore, verification, disposal of the temporary targets only).
- A verified local candidate with promotion eligibility checks, and offline deployment rendering (`make render-deployment`, `make check-deployment`).
- `make test-lifecycle` and `make test-local-acceptance [MODE=fresh|retained]`. See [lifecycle, access and recovery](docs/engineering/local-foundation.md#lifecycle-access-and-recovery-p06) and the [harness guide](docs/engineering/agent-harness.md#local-acceptance-harness-rdv2-ws-p06).

## Prerequisites

Linux, macOS or WSL 2 with: Docker Engine with the Docker Compose plugin (`docker compose`; verified with Engine 29.9.3 and Compose 5.7.1), Go 1.26.12, Node 24.23.0 (Corepack enables pnpm 10.34.9), GNU Make, `curl`, `jq`, `openssl`. Linux browsers additionally need `certutil` (`libnss3-tools`) for `make trust`. No cloud account or credential is required.

## Onboarding sequence

Copy and run from the repository root. `local-dev` is the committed local environment record.

```bash
corepack enable                      # pnpm version comes from package.json
make doctor                          # versions, Docker, CA, port 8443 (no cloud calls)
make hooks                           # repository-local commit-msg/pre-push hooks; run once per clone before the first commit
make bootstrap ENV=local-dev         # locked deps, project CA + leaf cert, local secrets (never overwritten)
make trust                           # explicit: adds the project CA to this machine's trust stores
make check                           # contracts, formatting, lint, tests, vuln scan, records, boundaries, generated drift
make build                           # api/web/entry/worker images (the dispatcher runs from worker); records source identity (nothing published)
make up ENV=local-dev                # postgres -> identity storage -> serialized migration -> keycloak/api/web/entry -> trusted readiness
make seed ENV=local-dev SEED_FOREIGN=1  # realm, browser + MCP clients, MCP scopes, 4 users, memberships, contacts; + foreign realm (idempotent)
make status ENV=local-dev
make access ENV=local-dev            # point https://localhost:8443 at local-dev (no-op when already selected)
make smoke ENV=local-dev             # TLS-verified edge checks and negative routes
make test-integration ENV=local-dev  # migrations, readiness, tenant policy, pool reuse, identity DB isolation
make test-entry ENV=local-dev        # entry trust-header policy against an echo upstream
make test-e2e ENV=local-dev          # Chrome: status page, real Keycloak login, contact reads, logout/refresh, foreign realm
make test-mcp ENV=local-dev          # real MCP SDK client: discovery, Chrome login with PKCE, discover/list/call, negative matrix
```

`make up` selects the environment for `https://localhost:8443` only when no running environment is selected. If another environment already holds it, run `make access ENV=local-dev` first; `make smoke`, `test-e2e`, `test-mcp` and the other entry-based suites refuse to run against an environment that is not selected.

`make test-mcp` runs on the host: the test process, Chrome and the OAuth callback listener on `127.0.0.1:8765` share the host network, so `localhost:8443` is the published entry for all three. Port 8765 must be free; the test stops (and never kills a listener) if it is not.

Then open <https://localhost:8443>. The page shows readiness and the identity returned by `/version`; *Sign in* uses the real Keycloak login. Fixture passwords are in `artifacts/private/environments/local-dev/identity-fixtures/` (never commit or share them). See the [demonstration](docs/engineering/local-foundation.md#identity-and-the-reference-contact-read-p02).

```bash
curl --cacert artifacts/private/ca/rootCA.pem https://localhost:8443/version
make logs ENV=local-dev SERVICE=api TAIL=50
make down ENV=local-dev              # stops containers; keeps volumes, secrets, certificates and evidence
```

Before `make down` of the environment that holds `https://localhost:8443`, run `make access ENV=<other running id>` if another environment should keep serving it. The `rdv2-access` selector stays attached to the stopped environment's `<project>_default` network otherwise, so that network is left in place until access moves or the environment is started again.

**Windows with WSL 2:** run the commands inside WSL. A Windows browser does not read the WSL trust store: import `artifacts/private/ca/rootCA.pem` (public certificate only, never `rootCA-key.pem`) into the current user's *Trusted Root Certification Authorities* store and restart the browser. See [local foundation guide](docs/engineering/local-foundation.md#trust-the-local-ca).

**Restricted networks:** `make check` runs `govulncheck`, which needs `https://vuln.go.dev`. If your network blocks it, the check fails and names that step; it is never skipped.

## Commands

`make help` lists every target. Environment-dependent targets require `ENV=<id>` naming a validated record; nothing falls back to a folder name or a cloud CLI default. Make delegates to [`ops/rdv2.sh`](ops/rdv2.sh), which runs native Go, pnpm, Docker Compose and mkcert commands you can also call directly. `ENV=<id> ./ops/rdv2.sh compose <args>` passes through to Compose for the selected environment.

No target publishes images, calls a cloud API or deploys anything. No target deletes volumes or private material, with two guarded exceptions since P06: the teardown of an owned, lifecycle-managed preview or staging environment (after its evidence is exported and validated; `main`, developer records and unowned resources are refused), and the disposal of the temporary targets that `make restore-check` created.

## Repository layout

| Path | Contents |
| --- | --- |
| `apps/api` | Go composition roots (`cmd/api`, `cmd/migrate`), HTTP adapter, generated server (`internal/httpgen`) |
| `apps/web` | Next.js App Router app (standalone output) and its OTel instrumentation hook |
| `packages/ui`, `packages/api-client` | Shared UI components (Base UI + Tailwind) and the generated OpenAPI client |
| `internal/platform` | Environment/deployment/release records, build identity, telemetry, database adapter, readiness port |
| `database` | goose migrations and sqlc queries |
| `contracts/http` | Canonical OpenAPI 3.0.3 contract |
| `config` | Environment records, proposed deployment configuration, version lock record |
| `platform/entry`, `platform/local` | Nginx entry image; Compose stack, Postgres init, collector config |
| `ops` | Command layer, `rdv2ctl` validator, evidence procedure |
| `tests` | Smoke (edge), integration (database), architecture and E2E (Playwright) suites |
| `docs` | Architecture, ADRs, delivery plan, execution status and evidence index |
| `artifacts/evidence` | Sanitized evidence per prompt and environment; `artifacts/private` is ignored and holds keys and secrets |

## Extending

Add an operation by changing the contract first: edit `contracts/http/openapi.yaml`, run `make generate`, implement the use case once behind the capability's public facade (`capabilities/<name>/public.go`), call it from the generated strict-server method in `apps/api/internal/httpapi`, and from the web through `@rdv2/api-client`. To expose it to agents too, add the MCP tool contract under `contracts/mcp/`, register it in `contracts/check.go` and `apps/api/internal/mcpapi`, and call the same facade. `make check` fails on contract, generated drift and dependency-rule violations. Steps and verification: [local foundation guide](docs/engineering/local-foundation.md#extension-path) and the [capability playbook](docs/engineering/playbooks/capability-api-mcp.md); the P06 extension drill is a worked example.

## Documentation

- [Roadmap](ROADMAP.md) and [agent instructions](AGENTS.md)
- [Contributing](CONTRIBUTING.md) (branches, commits, CHANGELOG, releases; enforced by `make check-conventions`) and the [changelog](CHANGELOG.md)
- [Local foundation guide](docs/engineering/local-foundation.md): stack, routes, trust, identity, telemetry, troubleshooting
- [Architecture decisions](docs/architecture/adr/README.md), including [ADR-0013 environment lifecycle](docs/architecture/adr/0013-environment-identity-and-lifecycle.md)
- [Execution status](docs/execution/status.md) and [evidence index](docs/execution/evidence-index.md)
- [Version lock record](config/versions.lock.yaml)
