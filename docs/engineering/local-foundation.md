# Local foundation guide

**Status:** implemented and verified locally by RDV2-WS-P01 (see [evidence index](../execution/evidence-index.md)); identity was added by RDV2-WS-P02, the MCP endpoint by RDV2-WS-P03 (`make test-mcp`), the durable journey by RDV2-WS-P04 and bounded Maestro accounting with the LGTM observability bundle by RDV2-WS-P05. RDV2-WS-P06 adds lifecycle-managed preview/staging/main environments, the access selector, coordinated backup with an isolated restore check, local candidates and the consolidated acceptance harness: **implemented, final acceptance pending** (see [Lifecycle, access and recovery](#lifecycle-access-and-recovery-p06)). Cloud and live inference are not part of this stack.

## Stack

```mermaid
flowchart LR
  B[Browser] -- "https://localhost:8443 (mkcert CA)" --> E[entry: Nginx 1.30.3]
  E -- "/health/*, /version, /api*, /mcp*, /auth*, /.well-known/*" --> A[api: Go chi]
  E -- "everything else" --> W[web: Next standalone]
  A -- "pgx, runtime principal" --> P[(postgres 18.7: rdv2_app)]
  M[migrate: one-shot] -- "advisory lock, migrator principal" --> P
  A -- "OTLP/HTTP (traces, metrics, logs)" --> C[otel-collector: grafana/otel-lgtm]
  W -- "OTLP/HTTP (traces)" --> C
  W -. "stdout via Docker fluentd driver" .-> C
  E -. "access log via Docker fluentd driver" .-> C
```

All services share one Compose project `rdv2-<env-id>` (`platform/local/compose.yaml`). Published ports bind loopback only: the entry (`127.0.0.1:8443`) and, since P05, Grafana (`127.0.0.1:3300`) and the collector's Fluent Forward receiver (`127.0.0.1:24224`, used by Docker's log driver on the host). **Since P06** several environments run at once: the entry publishes nothing, the access selector container `rdv2-access` publishes `127.0.0.1:8443` for the one selected environment, and each environment gets its own Grafana port (from 3300) and Fluent Forward port (from 24224); `make status` prints them. The browser calls the Go API directly through the entry using relative same-origin paths; Next never proxies API calls and holds no database access.

| Service | Image | Notes |
| --- | --- | --- |
| `entry` | `rdv2-entry:<release>` (official Nginx, uid 101) | TLS 1.2/1.3 and HTTP/2; leaf certificate mounted read-only; JSON access log without query strings or headers |
| `api` | `rdv2-api:<release>` (distroless, nonroot) | `api healthcheck` probes `/health/ready` from loopback; graceful shutdown 10s; telemetry flush ≤ 5s |
| `web` | `rdv2-web:<release>` (Node 24, `USER node`) | Next standalone `server.js`; telemetry only when runtime identity is provided |
| `migrate` | `rdv2-api:<release>` (`migrate` binary) | Profile `migrate`; run by `make up`/`make migrate` before the API starts |
| `postgres` | `postgres:18.7-alpine3.23` | Volume `rdv2-<env-id>_pgdata`; init script creates roles, database and environment marker |
| `otel-collector` | `grafana/otel-lgtm:0.42.0` (pinned digest) | Collector, Tempo, Loki, Prometheus and Grafana in one container (P05); data in `artifacts/private/environments/<id>/observability/`, trace file export kept at `.../otel/traces.jsonl` (appended across collector restarts; it grows until the private directory is cleaned); see [observability](../platform/observability-and-finops.md#implemented-locally-in-rdv2-ws-p05-2026-12-07) |
| `tester` | `golang:1.26.11-alpine3.23` | Profile `tools`; runs integration tests on the private network with the host module cache read-only |

## Routes at the entry

Exact (`=`) and prefix (`^~`) locations make routing independent of block order.

| Path | Upstream | Behavior (P02) |
| --- | --- | --- |
| `/health/live`, `/health/ready`, `/version` | API | Contract operations, `GET` only, `Cache-Control: no-store` |
| `/api/v1/auth/config` | API | Public runtime identity configuration |
| `/api/v1/me`, `/api/v1/contacts/{contactId}` | API | Bearer access token required (`401` challenge, `503` if keys unavailable) |
| other `/api`, `/api/…`, `/health/…` | API | `404` problem `not_found` |
| `/auth/realms/…`, `/auth/resources/…` | Keycloak | Discovery, JWKS, login, token and logout endpoints of the environment realm; login-page resources |
| `/auth/realms/master/…`, `/auth/admin/…`, `/auth`, other `/auth/…` | API | `404` problem `reserved_route_not_implemented` (administration is never published) |
| `/mcp` | API (MCP adapter, RDV2-WS-P03) | MCP Streamable HTTP, `POST` only (`405 Allow: POST` otherwise), bearer MCP token, RFC 6750 challenge naming the protected-resource metadata; unbuffered; 1 MiB edge ceiling answered as a problem document |
| `/.well-known/oauth-protected-resource/mcp`, `/.well-known/oauth-authorization-server/auth/realms/rdv2-<env>` | API | Public MCP protected-resource metadata and the RFC 8414 alias of the selected realm's metadata (RDV2-WS-P03) |
| other `/mcp/…`, other `/.well-known/…` | API | `404` problem (`reserved_route_not_implemented`, or `not_found` for the OIDC-insertion path and other realms) |
| `/login/callback` | Next | keycloak-js callback page |
| everything else (including `/mcpx`) | Next | Status page with sign-in and contact read, static assets, `robots.txt` (`Disallow: /`) |

Unsupported methods on API operations return `405` with `Allow: GET`. Every API error is `application/problem+json` (RFC 9457) with a stable `code`.

## Trust the local CA

`make bootstrap` runs mkcert v1.4.4 through `go run` with `CAROOT=artifacts/private/ca`:

- `rootCA.pem`: public CA certificate. The only file a client should trust.
- `rootCA-key.pem`: CA private key, mode 0600. Never copy it into an image, a container, a chat or Git.
- `artifacts/private/tls/entry.pem`, `entry-key.pem`: leaf for `localhost`, `127.0.0.1`, `::1`, `rdv2-entry.rdv2.svc.cluster.local`, `entry`; the only key mounted into Nginx.

`make trust` runs `mkcert -install`, which changes trust stores of **the machine that runs the command** (system store and, on Linux, the NSS database used by Chrome/Firefox). Undo it on the same machine, scoped to this project's CA only. A bare `mkcert -uninstall` uses mkcert's default CAROOT and can remove a different CA:

```bash
# 1. Confirm the identity of the CA that will be removed (subject, fingerprint).
openssl x509 -in artifacts/private/ca/rootCA.pem -noout -subject -fingerprint -sha256
# 2. Remove exactly that CA from the trust stores.
CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall
```

`-uninstall` removes trust-store entries only; the CA files, including the private key, stay in `artifacts/private/ca/` until their own approved cleanup.

**Windows host with WSL 2.** Browsers on Windows use the Windows store, not WSL's:

1. In Windows, open `\\wsl$\<distro>\<path-to-repo>\artifacts\private\ca\rootCA.pem` (copy it to a Windows folder if needed).
2. Run `certmgr.msc` (current user), then *Trusted Root Certification Authorities → Certificates → All Tasks → Import*, and select `rootCA.pem`. Alternatively in PowerShell: `Import-Certificate -FilePath .\rootCA.pem -CertStoreLocation Cert:\CurrentUser\Root`.
3. Restart the browser and open `https://localhost:8443`. WSL 2 forwards Windows `localhost` to the Linux loopback binding by default (`localhostForwarding`); with Docker Desktop the port is published on Windows directly. This step was not exercised in P01 (no Windows host was available to the agent).

Command-line clients: `curl --cacert artifacts/private/ca/rootCA.pem …`; Node `NODE_EXTRA_CA_CERTS=artifacts/private/ca/rootCA.pem`; Go tests load the file into `RootCAs`. Never use `-k`, `NODE_TLS_REJECT_UNAUTHORIZED=0`, `ignoreHTTPSErrors` or certificate-error browser flags.

## Environment selection and identity

`ENV=<id>` selects `config/environments/<id>.yaml` (`rdv2.environment/v1`, see [ADR-0013](../architecture/adr/0013-environment-identity-and-lifecycle.md)). `ops/rdv2ctl validate-env` checks it before any runtime command; `rdv2ctl runtime-env` renders the Compose inputs. Committed records:

| ID | Purpose |
| --- | --- |
| `local-dev` | Day-to-day local environment |
| `local-verify` | Fresh task-owned storage for acceptance reruns (separate project, volume and secrets) |
| `examples/{main,preview,staging}.yaml` | Templates for future cloud environments (`status: template`, not runnable) |

**Lifecycle-managed IDs (P06).** An `ENV` without a committed record must be a preview (`pv-<slug>-<hash10>`), staging (`stg-<12 hex>`) or `main` environment owned by this checkout's lifecycle ledger; its record and release binding come from the active immutable realization under `artifacts/private/lifecycle/realizations/`. Such an environment changes only through `make env-reconcile`: `make up`, `make migrate` and `make seed` refuse it. Every command reads the release bound to the selected environment (`artifacts/private/environments/<id>/binding.env` for a committed record, rebound to the current build only by `make up`, `make migrate` or `make seed`), never the newest build.

Per-environment private material lives under `artifacts/private/environments/<id>/` (secrets generated once with `openssl rand`, `instance.env` with the bootstrap event ID, rendered `compose.env`, collector output, E2E screenshots). `make up` never regenerates an existing value.

**Build identity.** `make build` computes a content digest over the source inputs (excluding `.git/` and `artifacts/`), so uncommitted code is identified truthfully: `releaseId = local-<first 12 hex of the digest>`, plus `sourceRevision` (HEAD or absent when unborn), `sourceState` (`clean`, `dirty`, `unborn`) and the built ref `RDV2_SOURCE_REF` (`refs/heads/<branch>`, or `detached` for an exact-commit checkout; also the `dev.rdv2.source.ref` image label and shown by `make status`). A branch name outside letters, digits and `. _ / -` is refused before the build: Git accepts names with shell syntax that the branch policy never produces. The `rdv2ctl source-id` output and `build.env` are read as data (only the expected keys, values assigned literally), never evaluated or sourced. Local environment records declare `source.ref: from-build` because they select a profile, not an artifact origin ([ADR-0013 A1](../architecture/adr/0013-environment-identity-and-lifecycle.md)). The values are compiled into the Go binaries and passed to Next at runtime. `artifacts/private/build/build.env` records them with the local Docker image IDs, which are not registry digests. `make build` builds the api, web, entry and worker images (the dispatcher runs the worker image). Since P06 a clean build is also retained once as `artifacts/private/build/releases/<release>.env`, the input of lifecycle events; a rebuild of the same release ID from another ref, revision or source state is refused before any tag moves. When a clean release is already retained and its four tags still resolve to the retained image IDs, `make build` reuses them and rebuilds nothing: BuildKit attaches a provenance attestation (invocation ID and timestamps) to each image index, so a rebuild of identical content gets new image IDs and would move the tags under the environments bound to the release.

**Runtime identity.** `/version` returns environment, release, source, configuration and contract identity plus `schemaVersion`, the schema version the running build expects. `/health/ready` reports the observed schema version after a real query. The web page reads both through the generated client; no environment value is compiled into the browser bundle.

## Identity and the reference contact read (P02)

`make up ENV=<id>` provisions the environment's Keycloak database and role (idempotent; also on storage created by P01), migrates the application database and starts Keycloak, API, web and entry. It does not create the realm. Then:

```bash
make seed ENV=local-dev                 # realm rdv2-local-dev, client, audience mapper, 4 users, memberships, contacts
make seed ENV=local-dev SEED_FOREIGN=1  # additionally the identity-only realm rdv2-local-foreign (P02-A09 test)
```

`make seed` is safe to rerun: it creates only what is missing, verifies existing objects and reports an incompatible state instead of rewriting it. It never recreates a realm, resets a password, or reinstates a membership or action that was changed on purpose.

**Fixture passwords** are generated once by `make bootstrap ENV=<id>` (or by `make up` when they are missing) into `artifacts/private/environments/<env>/identity-fixtures/<username>` (owner-only 0700 directory; files 0644 so the read-only container mount can read them, as for the other local secrets; ignored by Git). Read them locally when you sign in; never paste them into chats, issues or evidence. Users: `tenant-a-operator` (reads every tenant A contact with email), `tenant-a-viewer` (only its assigned contact, without email), `tenant-b-operator` (tenant B only), `multi-tenant-operator` (memberships in both tenants: choose the tenant in the selector; reads email only in tenant B).

**Demonstration:** open <https://localhost:8443>, choose *Sign in*, log in as `tenant-a-operator`, keep the suggested contact identifier and choose *Read contact* (name and email). Sign out, log in as `tenant-a-viewer`: the same contact shows no email, and `c0a00002-0000-4000-8000-000000000002` or `c0b00001-0000-4000-8000-000000000001` return "Contact not found or not available to you." As `tenant-b-operator`, tenant A contacts return the same message. Tokens live only in the page's memory: a reload signs you out locally and *Sign in* returns through the Keycloak SSO session.

**Telemetry lookup:** API spans `GET /api/v1/contacts/{contactId}`, `customer_service.GetContact` (`rdv2.authz.outcome` = `allowed`, `not_found`, `action_forbidden`, `tenant_selection_required`, …) and `db.customer_service.get_contact` carry the environment and release resource attributes; `rdv2.auth.outcome` records `authenticated`, `missing`, `invalid` or `unavailable`. No subject, tenant, email or token is exported. Example: `jq -c '.resourceSpans[].scopeSpans[].spans[] | select(.name=="customer_service.GetContact") | .attributes' artifacts/private/environments/local-dev/otel/traces.jsonl`.

**Acceptance procedure:** `ops/evidence/p02-evidence.sh <env-id>` (see the [evidence index](../execution/evidence-index.md)).

## Database ownership, migrations and readiness

- Roles: `rdv2_migrator` owns the database and applies migrations; `rdv2_app_runtime` can only connect, use the schemas and read what readiness needs.
- `make migrate ENV=<id>` (also run by `make up`) holds advisory lock `0x7264763270303100` for the whole operation, waits at most `RDV2_MIGRATION_LOCK_WAIT` (default 60s), validates the target (ownership row, or for first bootstrap the `rdv2:environment=<id>` marker on an empty database), applies ordered goose migrations and writes the immutable ownership row once. A foreign or non-adoptable database fails before any change. There is no automatic down migration.
- `/health/ready` (2s budget, runtime principal) returns `503` with `database_unavailable`, `schema_absent`, `schema_incompatible`, `ownership_missing` or `ownership_mismatch`. `/health/live` never touches the database.

## Telemetry

| Attribute | API | Web |
| --- | --- | --- |
| `service.name` | `rdv2-api` | `rdv2-web` |
| `service.namespace` | `rdv2.<env-id>` (distinguishes environments) | same |
| `service.instance.id` | random per process | random UUID per process |
| `service.version` | release ID | release ID |
| `deployment.environment.name` | tier: `development` (local, preview), `staging`, `production` (main) | same |
| `rdv2.environment.id`, `rdv2.runtime.target`, `rdv2.release.id`, `rdv2.source.revision` | project attributes (not OTel standards) | same |

Both runtimes export OTLP/HTTP to the collector with 1s batching, 3s export timeout and bounded retry, propagate W3C `traceparent`, report export failures as structured warnings and flush on SIGTERM within a bounded time. The API's loopback container healthcheck is excluded from tracing and access logs. Go logs are JSON with `trace_id`/`span_id`. No request bodies, headers, query strings, credentials or tenant data are recorded; the collector also deletes HTTP header attributes. Metric labels with branch/request/tenant IDs are not used.

**Since P05** the Go processes also export metrics and logs (one log route each: the `otelslog` bridge), the web and entry containers forward stdout through Docker's `fluentd` log driver, and Grafana shows three provisioned dashboards (folder RDV2) at `http://127.0.0.1:3300` (since P06 the environment's allocated port, printed by `make status`) as user `rdv2-admin` with the password in `artifacts/private/environments/<id>/secrets/grafana_admin_password` (never printed). Backends are queried through Grafana or inside the container (`./ops/rdv2.sh compose exec -T otel-collector curl -s ...`); none is published.

## Durable follow-up journey (P04)

`make up` also starts the environment's workflow engine: its own PostgreSQL 16.16 (`temporal-postgres`), guarded role/database provisioning, the pinned schema job, the Temporal server (`temporal`, no published port), the namespace job (`rdv2-<env>`, 72-hour retention) and then `worker` and `dispatcher`. The engine, worker and dispatcher are on the internal `workflow` network; the API, web and entry are not. `make seed` applies the `p04-journey` grant set once.

Demonstration (deterministic `mock` provider; the effect is an internal follow-up row, nothing is sent):

1. Sign in at `https://localhost:8443` as `tenant-a-operator`, keep the fixture contact, set "Due in minutes" and press **Request follow-up**.
2. The panel polls the execution: `requested` → `awaiting_approval` with the immutable proposal and its approval deadline (publication + 300 s).
3. **Approve** (or **Reject**). Approved executions become `scheduled` and then `succeeded` at the due time with a follow-up ID; without a decision the execution ends `expired` after 300 s.
4. Over MCP, a client with `followups:request executions:read` calls `followups_request` and polls `executions_get`; the decision is still made in the web.
5. To open or resume a known execution (for example one requested over MCP, or after a reload or a new login), paste its ID into **Open an execution by ID**. The ID grants nothing: the API shows it only to a member of its tenant with `executions:read`, and answers `execution_not_found` otherwise. It is kept in page memory only, never in the URL or browser storage.

Inspection and recovery:

- `make status ENV=<id>` ends with a bounded `journey` line: outbox backlog, open executions by finding and the executions that need reconciliation. The full read-only diagnostic is `./ops/rdv2.sh compose run --rm --no-deps -T worker diagnose` (at most 200 open executions, `truncated` reported). Findings: `start_queued` (start not delivered yet), `active_run`, `unbound_active_run` (the workflow records its own run), `closed_run` / `unbound_closed_run` (action `reconcile`), `unexpected_status` (action `inspect`: an open run that is not running, for example paused), `unverifiable` (action `inspect`: missing, ambiguous or mismatched engine evidence, or the engine is unavailable). The report is the only output on standard output; logs go to standard error.
- `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` looks the execution up by its exact ID in the environment and prints one outcome: `terminal_unchanged`, `recorded_workflow_finalization_failed` (once; repeating it gives `terminal_unchanged`), or a refusal with a non-zero exit and nothing changed: `absent`, `start_queued`, `active_run`, `unexpected_status`, `unverifiable`. For an execution whose start was delivered without a recorded run it first records the single matching run (`"binding":"recorded"`).
- Logs and engine view: `make logs ENV=<id> SERVICE=worker` (or `dispatcher`, `temporal`), `./ops/rdv2.sh compose --profile tools run --rm --no-deps temporal-cli workflow describe -w rdv2:<env>:followup:<execution-id>`.

## Lifecycle, access and recovery (P06)

Implemented on the P06 branch; the final fresh and retained acceptance runs passed on `064735e`. Staging and main are observed in a disposable fixture until the integration, so P06 is not `verified` yet. Decisions: [ADR-0013 A3](../architecture/adr/0013-environment-identity-and-lifecycle.md#amendment-a3--rdv2-ws-p06-2026-12-08-local-lifecycle-ledger-access-and-teardown) (lifecycle, access, teardown), [ADR-0010 A3](../architecture/adr/0010-data-and-recovery.md#amendment-a3--rdv2-ws-p06-2026-12-08-coordinated-local-backup-and-isolated-restore-check) (backup/restore) and [ADR-0009 A4](../architecture/adr/0009-release-and-gitops.md#amendment-a4--rdv2-ws-p06-2026-12-08-offline-rendering-local-candidate-and-promotion-eligibility) (candidate, rendering). Every runtime here uses the deterministic `mock` model.

**Access.** `make access ENV=<id>` points `https://localhost:8443` at a running environment and verifies its `/version` (environment and release); every other environment keeps running privately. `make up` selects its environment only when nothing running is selected, otherwise it prints that the entry stays with the other one. `make smoke` and the `make test-*` suites refuse to run while the entry selects another environment. Tokens of one environment are refused by another: sign in again after switching.

**Admission.** A new full runtime (`make up` or a lifecycle create) is refused before anything is created when `RDV2_MAX_RUNTIMES` runtimes (default 3) already run on the Docker daemon or less than 2 GiB of memory is available (`MemAvailable`). Stop one with `make down ENV=<id>` or dispose of one.

**Lifecycle events.** Previews, staging and local main are driven by trusted local events (`rdv2.lifecycle-event/v1`, strict JSON) recorded in the ledger `artifacts/private/lifecycle/`. To open a preview of a branch: commit, run `make build` on that clean checkout (the build is retained), write the event and apply it:

```json
{"schema": "rdv2.lifecycle-event/v1", "eventId": "open-feat-example-1", "type": "open",
 "repositoryKey": "github:1485075807", "ref": "refs/heads/feat/example",
 "revision": "<40-hex commit of the clean build>", "release": "local-<12 hex>", "occurredAt": "2026-12-08T12:00:00Z"}
```

```bash
make env-reconcile EVENT=open.json     # decision: create; the preview id is pv-<slug>-<hash10>
go run ./ops/rdv2ctl env-id -repository-key github:1485075807 -ref refs/heads/feat/example   # the same id, derived
make access ENV=pv-<slug>-<hash10>
```

A `push` carries the new revision and release and `expectedGeneration` (the generation it updates); `close`, `merge` and `branch_delete` carry no release and tear the preview down; `reopen` (with a release) is accepted only after a verified teardown. `candidate`/`dispose` (staging `stg-<12 hex>`) and `promote` (`main`) take `ref: refs/heads/main` and a verified local candidate. A repeated event ID changes nothing; a stale generation, a late push after close or a foreign repository key is rejected with a recorded reason.

| Command | Effect |
| --- | --- |
| `make env-reconcile EVENT=<file> [TTL=<duration> GRACE=<duration>]` | Apply one event (TTL/GRACE are explicit test overrides, recorded); without `EVENT`, resume interrupted operations |
| `make env-expire [EXPIRE_LOOP=1]` | Expiry runner over the persisted deadlines (preview 168h after the last update + 24h grace, staging 72h + 12h; main never expires) |
| `make env-teardown-plan ENV=<id>` | Read-only plan: incarnation, owned resources, resources left in place, retention destination |
| `make env-teardown ENV=<id> [REASON=<text>]` | Guarded teardown of an owned preview/staging: fence, drain, stop writers, export and validate evidence to `artifacts/private/lifecycle/retained/<id>/i<n>/`, remove only resources whose recorded identity matches; `main`, committed records and unowned IDs are refused before any change |
| `go run ./ops/rdv2ctl lifecycle status [-id <id>]` | Ledger state as JSON (phase, incarnation, generation, release, expiry, residuals) |
| `make backup ENV=<id>` | Coordinated backup of the four databases at verified writer quiescence to `artifacts/private/backups/<id>/<bk-id>/`; restores the prior service state |
| `make restore-check BACKUP=artifacts/private/backups/<id>/<bk-id>` | Isolated restore into temporary PostgreSQL 18/16 and Temporal containers, verified, then disposed |
| `go run ./ops/rdv2ctl candidate create\|verify\|accept\|revoke\|eligible -release <id>` | Local candidate of a clean `main`-source build (`artifacts/private/candidates/<release>/`) |
| `make render-deployment [OUT=<dir>]`, `make check-deployment` | Offline Kubernetes render and validation ([deployment rendering](../platform/deployment-rendering.md)) |

Exit codes of the lifecycle and candidate commands: 4 recorded rejection, 75 admission refused (retry later), 1 other error, 2 usage. `go run` reports every failure as 1; the make targets run the built `artifacts/private/bin/rdv2ctl` and keep the codes.

Teardown never removes shared CA material, the source, the ledger and its realizations, retained evidence, images, build bindings or candidates, and uses no prune. `make down` stays non-destructive for every environment.

## Checks

| Command | What it proves |
| --- | --- |
| `make check` | gofmt, `go vet`, golangci-lint, unit/contract/architecture tests, govulncheck, record/proposal validation, Prettier, ESLint, `tsc`, web boundary, generated drift. All steps run; any failure fails the command. |
| `make check-generated` | Two isolated regenerations agree, and the committed outputs are neither modified, missing nor accompanied by unexpected files in declared output directories |
| `make smoke` | Edge behavior with a TLS client that trusts only the project CA |
| `make test-integration` | Migration lock contention, bounded lock wait, ownership rejection, readiness reasons; databases named `rdv2_it_<random>` are created and dropped by the tests |
| `make test-entry` | The built entry image in front of an echo upstream (separate Compose project `rdv2-entrytest`, no published port): forged `Forwarded`/`X-Forwarded-*`/`X-Real-IP` are replaced or removed and `traceparent` passes on every location |
| `make test-e2e` | Chrome (Playwright channel `chrome`) loads the page with certificate verification on; a negative control proves a name outside the SANs is rejected |
| `make test-mcp` | Real MCP client journeys (P03 profile) including the P04 follow-up journey through the live engine |
| `make test-maestro` | P05 bounded Maestro: budget, deterministic-provider and Vertex-adapter unit tests (local transport fixtures, no network), the P05 integration tests (live permit, last-slot contention, ledger, tool authority, decision audit, retained-row migration, usage read, database outage before reservation; since RDV2-WS-P05-CORRECTIONS the cross-process stale-owner, recovery, permit-procedure, dispatch-guard and due-time-wait tests with separate claimant OS processes and a counting local transport) and, on the selected environment, a real worker SIGKILL and an application-database outage after a model reservation. Stops and restarts that environment's worker and database; about 5 minutes |
| `make live-permit` / `make resolve-live-permit` | RDV2-WS-P05-CORRECTIONS: read the live permit case of one execution, and the evidence-bound release of an uncertain permit (no force option). Procedure and findings: [runbook](../operations/runbooks.md#resolving-an-uncertain-live-permit) |
| `make test-observability` | P05 telemetry: exporter bound/drop/unsampled unit tests, then on the selected environment real traces/logs/metrics for a known journey, the three dashboards' queries, a collector outage across API and worker restarts plus an unsampled journey, and a marker/cardinality scan. Stops and restarts that environment's collector, API and worker; about 5 minutes. Queries and answers go to `artifacts/private/environments/<id>/observability-tests/` |
| `make test-workflows` | P04 workflow suite against the selected environment: worker replacement, engine restart, database outage + reconciliation, redelivery, real 300-second expiry, history replay, sentinel scan, isolation probe (`RDV2_PEER_PROJECT=<project>` adds the cross-environment probe), and the corrective cases: reconcile refused for active runs, a start delivered without a recorded run, and crashes held at the test barriers after an accepted start (dispatcher) and after the effect commit (worker). It stops and restarts services of that environment only; about 12 minutes |
| `make test-lifecycle` | P06 lifecycle boundary tests (deterministic clock, fake effects, `ops/rdv2ctl` shell boundary), then the lifecycle scenario of the P06 harness on real Docker resources inside a disposable fixture clone; needs a committed tree |
| `make test-local-acceptance [MODE=fresh\|retained]` | P06 consolidated acceptance (`ops/evidence/p06-evidence.sh`); inputs and modes in the [harness guide](agent-harness.md#local-acceptance-harness-rdv2-ws-p06) |
| `make check-deployment` | Offline render of preview/staging/main and validation against the pinned Kubernetes/KEDA schemas and policies |

`ops/evidence/p05-evidence.sh <env-id> [--self-test]` records the P05 procedure: the P04 steps (migration 00005, grant set `p05-usage` and the new ledger/permit tables are the documented additions) plus `make test-maestro`, `make test-observability`, a check that every investigation query returned data, and the built release identity in the source freeze. Its redaction step scans the service logs followed from `make up` to the `down` of step 17 (including containers the suites recreate) and captured again at the end (a follower that stopped early or saw no line of a service, and a failed or empty capture, fail), the raw bytes of the run's trace export and the evidence files, and fails on a missing secret value or an unreadable source. `ops/evidence/p04-evidence.sh <env-id> [--self-test]` records the P04 procedure (retained upgrade or fresh start, workflow boundary, all regression suites, workflow suite, `down` preservation, redaction). It starts only from a committed source tree (exit 97 otherwise; `artifacts/` excluded). A fresh start is accepted only when a successful volume query finds no application volume for the environment (a failed query fails the step with the storage state `unknown`, never `absent`); upgrade differences must be the documented additions (migrations 00003/00004 strictly appended, each once and in order, the `p04-journey` grants as exact tenant/user/action rows from `database/seeds/p02-fixtures.json`, the exact 00004 constraint definitions, the documented MCP scopes); every execution and outbox command recorded before `down` must still exist after `up`, and every execution that was terminal must keep its state, events and effect; the run ends (exit 98) if the script or source changes while it runs, checked before each step and before the verdict. Corrective runs write to `RDV2_EVIDENCE_ROOT=artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections`. `ops/evidence/p01-evidence.sh <env-id>` reruns the whole P01 procedure, including the entry header check, database outage, collector outage, port guard, restart persistence and unsupported-principal rejection, and writes sanitized evidence to `${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P01}/<env-id>/`. Each scenario returns nonzero on a failed operation or assertion and still restores what it stopped. `ops/evidence/p01-evidence.sh <env-id> --self-test` injects failures (TLS transport error, unexpected status, unrelated failure of the other environment, failed restart operation, changed persisted snapshot) and passes only when each one is detected.

## Extension path

1. Change the contract in `contracts/http/openapi.yaml` (OAS 3.0.3, problem responses, `additionalProperties: false`).
2. `make generate`; implement the new strict-server method in `apps/api/internal/httpapi` against a port defined in `internal/platform` or, from P02, in a capability package. Adapters implement ports; the HTTP adapter must not import database code (enforced by `tests/architecture`).
3. SQL changes: add a numbered goose migration under `database/migrations` and queries under `database/sqlc`; regenerate.
4. Web: call the operation through `@rdv2/api-client` from a Client Component with a relative path; never add `NEXT_PUBLIC_*` environment values or Next route handlers under `app/api`.
5. MCP (when the operation is also a tool): follow the [capability playbook](playbooks/capability-api-mcp.md). Add the tool's input/output schemas, fixtures and `contracts/mcp/profile.json` entry; register the tool name constant, its `ToolPolicy` entry and the new path in `OpenAPIPaths` (and `CommandPaths` for a `POST`) in `contracts/check.go`; register the tool in `apps/api/internal/mcpapi` against the capability's public facade; update the tests that pin the `tools/list` result.
6. Add unit/contract tests, extend `tests/smoke` for edge behavior, then verify: `make check`, `make build`, `make up ENV=<id>`, `make seed ENV=<id>`, `make access ENV=<id>` (when another environment holds the entry), `make smoke ENV=<id>`, `make test-e2e ENV=<id>` and `make test-mcp ENV=<id>`. A single live test runs with `ENV=<id> ./ops/rdv2.sh test-mcp -run '^TestName$'`.

The RDV2-WS-P06 capability-extension drill followed these steps from a clean checkout and added `GET /api/v1/contacts/{contactId}/card` plus the MCP tool `contacts_card` over one capability use case; patch, commands and telemetry are in [`artifacts/evidence/v0.1.0/RDV2-WS-P06/extension-drill/`](../../artifacts/evidence/v0.1.0/RDV2-WS-P06/extension-drill/SUMMARY.md).

## Troubleshooting

| Symptom | Cause and action |
| --- | --- |
| `127.0.0.1:8443 is already in use by … (not the RDV2 access selector)` | A process other than the access selector `rdv2-access` holds the port (before P06 the message was `port 8443 is published by another runtime`). Stop that process yourself; the port is never reassigned and foreign listeners are never terminated. |
| `https://localhost:8443 stays selected for <other>` (from `make up`) or `https://localhost:8443 is not selected for <id>` | Another running environment holds the entry (P06). Run `make access ENV=<id>`; the other environment keeps running privately. |
| `make down` leaves the network `<project>_default` (Compose reports it is still in use) | The access selector `rdv2-access` is still attached to the stopped environment. Run `make access ENV=<other running id>` before `make down`, or start the environment again; the network is removed by the next `down` after access moves. |
| `admission refused` (`rdv2ctl` exit 75) / `not started: admission refused` | `RDV2_MAX_RUNTIMES` runtimes (default 3) already run or less than 2 GiB is available. `make down ENV=<other>` or dispose of a preview, then retry. |
| `<id> is lifecycle-managed: …` (from `make up`, `migrate` or `seed`) | `make up`, `make migrate` and `make seed` do not act on previews, staging or local main; send a lifecycle event instead. |
| `<id> is under backup maintenance` | A backup was interrupted. `make backup ENV=<id>` first restores the recorded service state, then run it again for a new backup. |
| `release local-… was built from another source` or `… is a clean build of the same content from another source` (from `make build`) | The same content was already built from another ref, revision or source state: retained in this checkout, or present as a clean image in the shared Docker daemon (another worktree, clone or the acceptance fixture), where an environment may be bound to it. No tag moves. Rebuild from that source, or change the content; a dirty image may be replaced. |
| Browser shows a certificate warning | The CA is not trusted on the machine running the browser: `make trust` (Linux/macOS) or the Windows import above. Do not click through. |
| Docker Hub `429` during build | Configure a registry mirror for the Docker daemon (digests are pinned, so content is unchanged). |
| `release local-… was retained with different images; refusing to rebind it` (from `make build`) | The retained release's images are missing or a tag was moved, so the release was rebuilt; a rebuild never reproduces the image IDs (provenance attestation). The retained binding is kept. Environments bound to the release keep running on their images; tear them down with `make env-teardown` (it does not need the release tags), or change the content to get a new release. |
| Builds fail TLS behind an intercepting proxy | Pass the proxy CA as a BuildKit secret: `RDV2_BUILD_EXTRA_CA=/path/to/ca.pem make build`. It is used only for dependency download and is not stored in the images. |
| `govulncheck: fetching vulnerabilities … Forbidden` | The network blocks `vuln.go.dev`; run `make check` where it is reachable. |
| `environment record … is invalid: isolation.database principals must be …` | `rdv2.environment/v1` supports only `rdv2_app_runtime` and `rdv2_migrator`, the roles the migrations grant to ([ADR-0013](../architecture/adr/0013-environment-identity-and-lifecycle.md#data-ownership)). |
| Readiness `503 ownership_mismatch` | The volume belongs to another environment. Select the right `ENV`; never relabel data. |

## Cleanup inventory (manual, owner-approved only)

`make down` keeps everything below. Removing any of it is a deliberate manual step. The only exception (P06) is the guarded teardown of a lifecycle-managed preview or staging (`make env-teardown`, `make env-expire` or a close/merge/branch-deletion/dispose event), which removes that incarnation's own containers, networks, volumes and private directory after its evidence export is validated:

- Docker volumes `rdv2-<env-id>_pgdata` and `rdv2-<env-id>_temporaldata`, images `rdv2-{api,web,entry,worker}:<release>`, build cache.
- `artifacts/private/` (CA, leaf, secrets, instance records, collector output, screenshots, build records; since P06 also the lifecycle ledger with realizations and retained teardown evidence, backups, restore records, candidates and the built `bin/rdv2ctl`).
- The access selector container `rdv2-access` (stopped by removing it; no data).
- Trust-store entries added by `make trust`: the scoped, identity-checked `CAROOT=artifacts/private/ca … -uninstall` in [Trust the local CA](#trust-the-local-ca), never a bare `mkcert -uninstall`.
- `node_modules/`, `apps/web/.next/`, `tests/e2e/test-results/`.
