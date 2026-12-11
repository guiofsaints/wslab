# Development guide

Everything needed to run, change and verify RDV2 on one machine. Local development needs no cloud account or credential and uses the deterministic `mock` model. For the system boundaries read the [architecture](../architecture/overview.md); for cloud delivery read the [operations guide](../operations/README.md).

## Prerequisites

Linux, macOS or Windows with WSL 2, with:

| Tool | Version | Pinned in |
| --- | --- | --- |
| Go | the `go` directive of `go.mod` (1.26.x) | `go.mod` |
| Node.js | 24.23.0 | `package.json` `engines` |
| pnpm | 10.34.9 (through Corepack) | `package.json` `packageManager` |
| Docker Engine + Compose plugin | Engine 29.x, Compose 5.x (`docker compose`) | `config/versions.lock.yaml` records the checked versions |
| GNU Make, `curl`, `jq`, `openssl`, `git` | any current | — |
| `certutil` (`libnss3-tools`) | Linux only, for `make trust` with Chrome/Firefox | — |
| Google Chrome | any current; for `make test-e2e` and `make test-mcp` (Playwright channel `chrome`, not a bundled Chromium) | — |

`make doctor` checks all of them (Google Chrome and `certutil` are reported, not required), the Docker context, the local CA, port `127.0.0.1:8443` and available memory, without network calls to any cloud. A full environment needs about 6 GiB of memory; `make up` refuses to start when less than 2 GiB is available.

## First run

The repository is private: authenticate Git before cloning (for example `gh auth login` and `gh auth setup-git`), otherwise a terminal without a credential prompt, such as WSL with the Windows credential manager, waits forever. From the repository root:

```bash
corepack enable                          # provides the pinned pnpm
make doctor                              # prerequisites
make hooks                               # repository-local commit-msg and pre-push hooks (once per clone)
make bootstrap ENV=local-dev             # locked Go/pnpm deps, project CA + TLS leaf, local secrets (never overwritten)
make trust                               # adds the project CA to this machine's trust stores (explicit)
make build                               # api, web, entry, worker images (local only, nothing published)
make up ENV=local-dev                    # databases -> migration -> identity, workflow engine, api, web, entry -> readiness
make seed ENV=local-dev                  # realm, OAuth clients, 4 synthetic users, memberships, contacts (idempotent)
make status ENV=local-dev                # services, release identity, Grafana port, journey backlog
make smoke ENV=local-dev                 # TLS-verified edge checks
```

Open <https://localhost:8443>, choose *Sign in* and log in as `tenant-a-operator`. Fixture passwords are generated per environment into `artifacts/private/environments/<env>/identity-fixtures/<user>` (ignored by Git; read them locally, never paste them anywhere):

| User | Can do |
| --- | --- |
| `tenant-a-operator` | Read every tenant A contact with email; request and approve follow-ups |
| `tenant-a-viewer` | Read only its assigned contact, without email |
| `tenant-b-operator` | Tenant B only |
| `multi-tenant-operator` | Both tenants; chooses the tenant in the selector |

**Reference journey.** Read the suggested contact, set *Due in minutes*, press **Request follow-up**. The execution moves `requested` → `awaiting_approval` (immutable proposal, 300-second approval deadline) → **Approve** → `scheduled` → `succeeded` at the due time. Without a decision it ends `expired`. An MCP client with `followups:request executions:read` can request the same follow-up through `followups_request` and poll `executions_get`; the decision is always made by a person in the web app.

`make down ENV=local-dev` stops containers and keeps volumes, secrets, certificates and the CA. `make up ENV=local-dev` resumes with the same data. `make down` does not stop the shared access selector `rdv2-access`: it keeps `127.0.0.1:8443` for the stopped environment until `make access ENV=<id>` selects another one or you stop it with `docker stop rdv2-access`.

### Trusting the local CA

`make bootstrap` runs mkcert through `go run` with `CAROOT=artifacts/private/ca`. Trust only `rootCA.pem`; `rootCA-key.pem` never leaves that directory. `make trust` changes the trust stores of the machine that runs it; on Linux and WSL it asks for `sudo`, and browser trust needs `libnss3-tools`. The test suites do not need it: they pass the project CA explicitly. To undo it for this CA only:

```bash
openssl x509 -in artifacts/private/ca/rootCA.pem -noout -subject -fingerprint -sha256
CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall
```

**Windows with WSL 2:** run every command inside WSL. Windows browsers use the Windows store: import `artifacts/private/ca/rootCA.pem` into *Current user → Trusted Root Certification Authorities* (`Import-Certificate -FilePath .\rootCA.pem -CertStoreLocation Cert:\CurrentUser\Root`) and restart the browser.

Command-line clients: `curl --cacert artifacts/private/ca/rootCA.pem https://localhost:8443/version`; Node `NODE_EXTRA_CA_CERTS=artifacts/private/ca/rootCA.pem`. Never disable certificate verification.

## Local runtime

One environment is one Compose project `rdv2-<env>` (`platform/local/compose.yaml`) selected by `ENV=<id>`, a validated record `config/environments/<id>.yaml` (`local-dev` is the committed developer record) or an environment of the local lifecycle ledger. Nothing falls back to a folder name or cloud default.

| Service | Role |
| --- | --- |
| `entry` | Nginx TLS 1.2/1.3; routes `/api`, `/mcp`, `/health`, `/version`, `/auth/realms`, `/.well-known` to their owners before the Next.js catch-all |
| `api`, `migrate` | Go API (HTTP + MCP); one-shot serialized migrator |
| `web` | Next.js standalone |
| `keycloak` | Realm `rdv2-<env>`, browser client (Code + PKCE), MCP client, API audience |
| `worker`, `dispatcher` | Temporal worker with Maestro; outbox dispatcher |
| `temporal`, `temporal-postgres` | Workflow engine and its PostgreSQL 16 |
| `postgres` | PostgreSQL 18: `rdv2_app`, `rdv2_identity` |
| `otel-collector` | `grafana/otel-lgtm`: collector, Tempo, Loki, Prometheus, Grafana |

Published ports bind loopback only. The access selector `rdv2-access` publishes `127.0.0.1:8443` for one running environment at a time: `make access ENV=<id>` moves it; other environments keep running privately. Entry-based suites refuse to run against an environment that is not selected. Grafana is on the environment's own port (from `127.0.0.1:3300`, printed by `make status`), user `rdv2-admin`, password in `artifacts/private/environments/<id>/secrets/grafana_admin_password`.

What persists: Docker volumes `rdv2-<env>_*`, images, and everything under the ignored `artifacts/private/` (CA, TLS leaf, secrets, fixtures, build records, lifecycle ledger, backups). What is disposable: containers (`make down`), `node_modules/`, `apps/web/.next/`, `tests/e2e/test-results/`, and local acceptance output under the ignored `artifacts/evidence/`. No make target deletes volumes or private material, except the guarded teardown of a lifecycle-managed preview or staging and the temporary targets of `make restore-check`.

## Monorepo management

| Concern | Tool |
| --- | --- |
| JS/TS packages and dependencies | pnpm workspaces (`pnpm-workspace.yaml`), one root `pnpm-lock.yaml` |
| Go packages and dependencies | One root Go module `github.com/guiofsaints/rdv2-lab` (`go.mod`, `go.sum`; the module path predates the repository rename to `guiofsaints/wslab` and is kept); no `go.work` |
| Cross-language commands | Root `Makefile` → `ops/rdv2.sh` → native Go, pnpm, Docker Compose and mkcert |
| Local service orchestration | Docker Compose |
| CI, image publication | GitHub Actions (`.github/workflows/`) |
| Cloud provisioning | OpenTofu (`infra/gcp/study`) |
| Runtime reconciliation | Argo CD (`platform/gcp-study/`) |
| Task graph / build cache | None. Make is a command entrypoint, not a dependency graph or cache; Go and pnpm cache their own work. |

pnpm does not manage Go dependencies, and Go does not see JS packages. Workspace packages:

| Package | Path | Depends on |
| --- | --- | --- |
| `rdv2-lab` (root package name, private) | `.` | Prettier, TypeScript, commitlint |
| `@rdv2/web` | `apps/web` | `@rdv2/ui`, `@rdv2/api-client` (`workspace:*`) |
| `@rdv2/ui` | `packages/ui` | — |
| `@rdv2/api-client` | `packages/api-client` | generated from `contracts/http/openapi.yaml` |
| `@rdv2/e2e` | `tests/e2e` | Playwright |

Common commands:

```bash
pnpm install --frozen-lockfile                 # what make bootstrap runs
pnpm -r list --depth -1                        # list workspace packages
pnpm --filter @rdv2/web typecheck              # one package
pnpm --filter @rdv2/web test                   # web unit tests (node --test)
pnpm --filter @rdv2/web lint
pnpm -r --if-present typecheck                 # every package
go list ./...                                  # every Go package of the module
go test ./capabilities/... ./internal/platform/maestro/   # targeted Go tests
go test ./...                                  # all Go unit and architecture tests
```

**Add a workspace package:** create `packages/<name>/package.json` with `"name": "@rdv2/<name>"`, `"private": true` and a `typecheck` script; add `"@rdv2/<name>": "workspace:*"` to the consumer; run `pnpm install` and commit the updated `pnpm-lock.yaml`. Packages under `packages/` hold reusable UI/client code only.

**Add a Go dependency:** `go get <module>@<version>`, `go mod tidy`, commit `go.mod` and `go.sum`, and record the version in `config/versions.lock.yaml` when it is a runtime SDK.

**Shared versus capability-local code:** a mechanism without product vocabulary that two capabilities or apps need goes to `internal/platform/<name>`; everything that names a business concept stays in its capability. Unit tests live beside the code (`*_test.go`, `app/**/*.test.ts`); cross-component tests live in `tests/` (`architecture`, `integration`, `smoke`, `entry`, `mcp`, `e2e`).

## Changing contracts

1. Edit `contracts/http/openapi.yaml` (OpenAPI 3.0.3, problem responses, `additionalProperties: false`).
2. `make generate` regenerates the Go server (`apps/api/internal/httpgen`), sqlc code and `packages/api-client/src/schema.gen.ts` with pinned generators.
3. `make check-contracts` validates OpenAPI, the MCP profile, tool schemas, fixtures and HTTP/MCP parity; `make check-generated` fails if committed outputs differ from two isolated regenerations.

Generated files are never edited by hand.

## Adding or extending a capability

1. Change the contract first (above). For a new MCP tool, add its input/output schemas and fixtures under `contracts/mcp/`, its entry in `contracts/mcp/profile.json`, and register the tool and its HTTP mapping in `contracts/check.go`.
2. Implement the use case once in `capabilities/<name>/application`, exposed through `capabilities/<name>/public.go`, with outbound needs as `ports/` implemented by `adapters/`. Authorization is decided in the application service from the server-derived context.
3. Database changes: a numbered goose migration in `database/migrations` and queries in `database/sqlc`, then `make generate`.
4. Wire thin adapters: the strict-server method in `apps/api/internal/httpapi`, the tool in `apps/api/internal/mcpapi`, both calling the same facade; durable work goes through the outbox and a workflow in `capabilities/<name>/adapters/temporal`.
5. Web: call the operation through `@rdv2/api-client` from a Client Component with a relative path.
6. Tests: unit tests next to the code, denial/isolation cases in `tests/integration`, edge behavior in `tests/smoke`, the real client paths in `tests/mcp` and `tests/e2e`.

A new capability is a new directory under `capabilities/`, wired by the existing composition roots; it does not need a new deployable. The [capability playbook](playbooks/capability-api-mcp.md) lists the review points.

## Inner loop

| Change | Fast check | Full check |
| --- | --- | --- |
| Go package | `go test ./<path>/...` | `make check` |
| Web UI | `pnpm --filter @rdv2/web typecheck && pnpm --filter @rdv2/web test`; `pnpm --filter @rdv2/web dev` serves the UI, but API calls need the entry | `make build && make up ENV=local-dev`, then `make test-e2e ENV=local-dev` |
| Contract | `make generate && make check-contracts` | `make check` |
| Runtime behavior | `make build && make up ENV=local-dev` (rebuilds and restarts what changed), `make smoke ENV=local-dev` | the suites below |

There is no hot reload inside the containers: rebuild with `make build` and restart with `make up`. A build is identified by a content digest of the source (`releaseId local-<12 hex>`, plus revision and `clean`/`dirty` state); `make status` and `/version` show what runs.

**Debugging:** `make logs ENV=<id> SERVICE=api TAIL=200` (JSON logs with `trace_id`), Grafana's provisioned dashboards (platform health, reference journey, cost and usage), Tempo traces by execution, `./ops/rdv2.sh compose run --rm --no-deps -T worker diagnose` for workflow/outbox state and `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` for the one documented recovery case. `ENV=<id> ./ops/rdv2.sh compose <args>` passes through to Compose for the selected environment.

## Checks and test suites

| Command | Scope |
| --- | --- |
| `make check` | Conventions, contracts, gofmt, go vet, golangci-lint, Go unit/contract/architecture tests, govulncheck, record validation, Prettier, ESLint, `tsc`, web boundary, generated drift. Needs `https://vuln.go.dev`; a blocked check fails, it is never skipped |
| `make smoke ENV=<id>` | Edge behavior with a client that trusts only the project CA |
| `make test-integration ENV=<id>` | Migrations, readiness, tenant policy, outbox, recovery on task-owned databases |
| `make test-entry ENV=<id>` | Entry header policy against an echo upstream (separate Compose project) |
| `make test-e2e ENV=<id>` | Chrome through Playwright: login, contact reads, follow-up journey, foreign realm |
| `make test-mcp ENV=<id>` | Official MCP Go SDK client: discovery, OAuth Code + PKCE in a real browser, tools, negative matrix |
| `make test-workflows ENV=<id>` | Worker replacement, engine restart, database outage, redelivery, real 300-second expiry (about 12 min; restarts services) |
| `make test-maestro ENV=<id>` | Budgets, deterministic and Vertex adapters (local transport fixtures), worker crash and database outage (restarts services) |
| `make test-observability ENV=<id>` | Real ingestion, dashboards, collector outage, redaction and cardinality (restarts services) |
| `make test-lifecycle` | Lifecycle engine boundary tests, then lifecycle drills on real Docker resources in a disposable fixture clone |
| `make test-local-acceptance [MODE=fresh\|retained]` | Consolidated local acceptance (below) |
| `make render-deployment`, `make check-deployment` | Offline render and schema/policy validation of the Kubernetes manifests |

`make test-mcp` runs on the host and needs `127.0.0.1:8765` free for the OAuth callback. Chrome must be installed for the browser suites (Playwright channel `chrome`).

### Local acceptance harness

`make test-local-acceptance` runs `ops/evidence/p06-evidence.sh`, the executable acceptance of the local lifecycle, isolation, recovery, candidate and suites. It starts only from a committed tree, fingerprints itself and the source, runs every check of `ops/evidence/p06/manifest.txt` and fails when one is absent, failed or has empty evidence. Output goes to the ignored `artifacts/evidence/` (override with `RDV2_EVIDENCE_ROOT`).

| Mode | Runs | Inputs |
| --- | --- | --- |
| `MODE=fresh` | creates two managed previews from scratch, then every scenario | `RDV2_P06_B_CHECKOUT` (a worktree on a second branch) |
| `MODE=retained` | upgrade of a retained legacy record, recovery, isolation | `RDV2_P06_A`, `RDV2_P06_B`, `RDV2_P06_RETAINED`, `RDV2_P06_BASELINE_CHECKOUT` |
| none | every scenario except `fresh`/`retained` | `RDV2_P06_A`, `RDV2_P06_B` |

`RDV2_MAX_RUNTIMES` (default 4 in the harness) bounds concurrent runtimes; `--scenario <name>` runs a subset labelled partial; `--self-test` checks the accounting. The script and manifest keep the name of the delivery increment that introduced them.

## Local lifecycle, backup and restore

Previews (`pv-<slug>-<hash10>`), staging (`stg-<12 hex>`) and a local `main` are driven by trusted events in `artifacts/private/lifecycle/`:

| Command | Effect |
| --- | --- |
| `make env-reconcile EVENT=<file>` | Apply one `rdv2.lifecycle-event/v1` event (`open`, `push`, `close`, `merge`, `branch_delete`, `reopen`, `candidate`, `dispose`, `promote`); without `EVENT`, resume interrupted operations |
| `make env-expire` | Tear down ephemeral environments whose persisted deadline passed (preview 168h + 24h grace, staging 72h + 12h) |
| `make env-teardown-plan ENV=<id>` / `make env-teardown ENV=<id>` | Read-only plan / guarded teardown: fence, drain, export and validate evidence, remove only owned resources |
| `make backup ENV=<id>` | Coordinated backup of the four databases at verified writer quiescence |
| `make restore-check BACKUP=<dir>` | Restore into temporary PostgreSQL 18/16 and Temporal containers, verify, dispose |
| `go run ./ops/rdv2ctl candidate create\|verify\|accept\|revoke\|eligible -release <id>` | Local candidate of a clean `main` build |

Decisions: [ADR-0013](../architecture/adr/0013-environment-identity-and-lifecycle.md), [ADR-0010](../architecture/adr/0010-data-and-recovery.md), [ADR-0009](../architecture/adr/0009-release-and-gitops.md).

## Troubleshooting

| Symptom | Action |
| --- | --- |
| `127.0.0.1:8443 is already in use by …` | Another process holds the port. Stop it yourself; RDV2 never kills foreign listeners. |
| `https://localhost:8443 is not selected for <id>` | `make access ENV=<id>`. |
| `admission refused` (exit 75) | Too many runtimes or less than 2 GiB free: `make down ENV=<other>` and retry. |
| `<id> is lifecycle-managed` | `up`, `migrate` and `seed` do not act on previews/staging/local main; send a lifecycle event. |
| `release local-… was built from another source` | The same content was built from another ref or state; rebuild from that source or change the content. |
| Browser certificate warning | Trust the CA (`make trust`, or the Windows import). Never click through. |
| Docker Hub `429` | Configure a registry mirror for the Docker daemon (images are pinned by digest). |
| Build TLS errors behind an intercepting proxy | `RDV2_BUILD_EXTRA_CA=/path/to/ca.pem make build` (BuildKit secret, not stored in images). |
| `govulncheck: … Forbidden` | The network blocks `vuln.go.dev`; run `make check` where it is reachable. |
| Readiness `503 ownership_mismatch` | The volume belongs to another environment; select the right `ENV`, never relabel data. |
| `make down` leaves `<project>_default` | The access selector is still attached; `make access ENV=<other>` first. |
