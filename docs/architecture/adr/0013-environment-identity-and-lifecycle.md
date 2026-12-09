# ADR-0013: Environment identity and lifecycle contract

**Status:** Accepted for the foundation (RDV2-WS-P01, 2026-12-05). The record format, naming rules and validation are **implemented and verified locally** (see [P01 evidence](../../execution/evidence-index.md)). Lifecycle automation (create/update/expire/teardown), cloud realization and the proposed TTL values remain **planned** for P06/P07/P08. **Update 2026-12-08 (RDV2-WS-P06):** the local lifecycle, the kind/runtime-target separation and the P06 local defaults are **implemented locally, not yet verified** ([Amendment A3](#amendment-a3--rdv2-ws-p06-2026-12-08-local-lifecycle-ledger-access-and-teardown)); cloud realization stays with P07/P08. **Update 2026-12-09 (RDV2-WS-P07):** materialized cloud records and the operator-driven cloud realization of the lifecycle for page environments ([Amendment A4](#amendment-a4--rdv2-ws-p07-2026-12-09-materialized-cloud-records-and-the-cloud-realization-of-the-lifecycle)); application environments and automatic events stay with P08.

**Numbering note:** this is the next free number in the checkout and it is kept.

**Provenance correction (2026-12-05, owner review of `4ade523`):** the claim that ADRs 0013-0016 (API governance), `docs/architecture/api-governance.md` and an OpenAPI 3.1.2 profile are required has no source in this repository, in the owner documents imported as baseline `29afc61`, or in the RDV2-WS-P01 prompt, which assigns API governance to ADR-0005 and the contract documents. It first entered the repository in new text of `6458c5b`, attributed to agent "project instructions" kept outside the repository. It is not an open owner question. This ADR keeps its number; nothing is renumbered and no placeholder is created. If an authentic external source appears, its decisions are reconciled through a new ADR at that time.

## Context

The [roadmap](../../../ROADMAP.md#4-environment-and-branch-lifecycle) requires that `main` is the only permanent environment line, that branch previews and staging candidates are ephemeral, and that every runtime can positively identify its environment, release and data before acting. P01 is the first executable increment and must define this contract before any second environment or cloud target exists. [ADR-0012](0012-iac-lifecycle-and-portability.md) assigns resource ownership but did not distinguish permanent from ephemeral environments.

## Decision

### Profiles

| Kind | Source and identity | Lifetime | Protection |
| --- | --- | --- | --- |
| `main` | `refs/heads/main` of the immutable repository key; ID `main` | Permanent; the laboratory's final promotion destination (`production` tier). Not corporate production, no SLA. | `permanent`: no expiry, never `ephemeral`, cannot be selected by ephemeral teardown |
| `preview` | A trusted non-main ref of this repository; stable across commits | Ephemeral; finite TTL and grace required | `none` |
| `staging` | An immutable candidate built once from a specific main revision | Ephemeral per candidate; finite TTL and grace required | `none` |
| `local` | Compose realization of a selected profile on a developer machine | Developer-controlled; not a cloud environment | `developer-controlled` |

No long-lived `develop`, `staging` or `production` Git branches represent stages. Staging-per-candidate is the roadmap default adopted here, not an earlier owner decision.

### Identity

- Repository identity is the immutable key `github:<numeric repository id>` (`github:1485075807`), separate from the mutable `owner/name`, so an organizational move does not change environment identity.
- Preview ID: `pv-<slug>-<suffix>`, where `slug` is the normalized ref (≤ 40 chars) and `suffix` is the first 10 hex digits of `sha256(repositoryKey + "\n" + ref)`. Commits never change the ID; refs that normalize to the same slug get different suffixes. Implemented in `internal/platform/environment/naming.go`, tested for stability and collisions.
- Staging ID: `stg-<first 12 hex of the candidate's main revision>`; templates use `stg-pending` because no candidate exists yet.
- Local ID: `local-<name>`. Compose project `rdv2-<id>`; volumes, networks and secret directories are project-scoped (no global `container_name`).
- IDs are validated against a strict pattern before they are used as Compose, database, filesystem or namespace names; ref text is never interpolated into shell or SQL.

### Record

`rdv2.environment/v1` (`config/environments/*.yaml`) is the single non-secret record consumed by `make`/Compose rendering and by the API at startup. It has `status: template` (validation fixture with explicit `pending` values) or `status: materialized` (runnable). The schema covers identity, release, runtime, isolation, lifecycle, observability and model sections; parts implemented later carry `status: not_implemented` plus their planned scope value instead of fake data. Strict parsing rejects unknown fields. `ops/rdv2ctl validate-env` and Go tests enforce the invariants (main protection, finite ephemeral expiry ≤ 720h with grace ≤ TTL, fixed entry `https://localhost:8443`, tier per kind, model `none/not_executed`).

Instance data that must not change on rerun (the bootstrap event ID) is materialized once in ignored private storage (`artifacts/private/environments/<id>/instance.env`), never in the committed record.

### Data ownership

Each environment owns its application database. The local init script marks a new database with the comment `rdv2:environment=<id>`. The migration runner holds a PostgreSQL advisory lock for the whole operation and, before mutating anything:

- with an existing ownership row, requires an exact match of ID, kind and repository key;
- without the ownership table, accepts only a marked database with no foreign relations (first bootstrap), and refuses a foreign marker (`target mismatch`) or an unmarked/non-empty database (`not adoptable`);
- writes the immutable ownership row once after the migrations (an UPDATE trigger rejects changes).

Readiness, run as the least-privileged runtime principal, reports `ownership_missing`/`ownership_mismatch` as not ready.

**Supported principals (closeout correction, 2026-12-05):** the versioned migrations grant privileges to the fixed roles `rdv2_app_runtime` and `rdv2_migrator`. `rdv2.environment/v1` therefore accepts only those names in `isolation.database.runtimePrincipal`/`migrationPrincipal`; any other value is rejected at record validation, before a container, volume or private file is created. Per-environment isolation in P01 comes from one database server per environment. A shared database server (several environments on one cluster) would need per-environment principal names, which requires a new migration that grants to the selected principal and an ADR on how existing environments adopt it; that is not designed yet.

### Proposed lifecycle values (not active)

The examples carry **proposed laboratory defaults** so validation has finite values to check: preview TTL 168h after the last update with 24h grace; staging TTL 72h with 12h grace; evidence retained 2160h outside the environment. Rationale: a week covers a normal review cycle for one person, three days covers candidate acceptance, and 90 days keeps evidence through the v0.1.0 gate. They are not an owner-approved cost policy, no scheduler exists, and P06 must confirm or replace them before enabling automation.

### Promotion path

`main revision → build once → immutable candidate → ephemeral staging acceptance → permanent main/production`, promoting unchanged digests and never databases (`rdv2.release/v1alpha1`, `releases/examples/`). Retained acceptance evidence and eligible candidate/rollback artifacts outlive staging disposal.

## Alternatives

- Environment ID from the commit SHA: breaks stable preview identity and makes every push a new environment.
- Name prefix as main protection: a stale or malicious event could match it; kind plus immutable ownership is required.
- A generic provisioning framework or controller now: no second environment exists in P01; validation of the contract is the bounded need.

## Consequences

- Scheduling, duplicate/stale event handling, reopen, partial-cleanup retries and teardown verification are P06 work; P01 only validates names and records.
- Multiple concurrent runtimes and environment switching at one origin are P06 acceptance; P01 runs one selected environment at `https://localhost:8443`, and `make up` refuses to start a second one on that port.
- Per-environment identity (Keycloak realm/client/audience) and workflow scope (Temporal namespace/queues) are recorded as planned scope values; namespaces are not access control and need P02/P04 authorization tests. These are environment scopes, not product tenants.
- Adding environments must not multiply the study-wide live-model limit of one ([ADR-0011](0011-bounded-maestro-and-trust.md)).

## Verification

P01: `go test ./internal/platform/environment/...` (valid examples, 13 invalid fixtures including main-as-ephemeral, infinite expiry and foreign entry), `make check` (record validation), `make test-integration` (ownership mismatch, non-adoptable database, immutability), restart persistence of the ownership row. Lifecycle automation is verified in P06/P08.

## Sources

- [ROADMAP §4-5](../../../ROADMAP.md)
- [Kubernetes multi-tenancy](https://kubernetes.io/docs/concepts/security/multi-tenancy/)
- [Temporal namespaces](https://docs.temporal.io/namespaces)
- [PostgreSQL advisory locks](https://www.postgresql.org/docs/current/explicit-locking.html#ADVISORY-LOCKS)

## Amendment A1 — RDV2-WS-P02-A (2026-12-06): local source provenance

**Finding.** The materialized local records declared `source.ref: refs/heads/main` although a local record is a profile selected with `ENV=<id>` and runs whatever `make build` produced. The original P02 runtime evidence (release `local-99be1dfe1b71`, source `629dd90`) was built from the P02 work branch, which `main` did not contain; the build recorded no ref at all. Creating `main` later did not make the label true. This is a provenance error only; issuer/audience separation and database ownership were unaffected.

**Correction.** Local records (`kind: local`) declare `source.ref: from-build` like `source.revision`: the record selects the environment profile and states that artifact origin comes from the build. `make build` records the ref actually built next to the commit, as `RDV2_SOURCE_REF` in `artifacts/private/build/build.env` and the `dev.rdv2.source.ref` label on every image: `refs/heads/<branch>` for a branch checkout or `detached` for an exact-commit checkout (for example CI); it is never inferred from the commit. `make status` prints it. The source revision remains the authoritative identity, with the content digest for `dirty` sources. `from-build` is rejected for any other kind: `main`, `preview` and `staging` records keep their real refs (`refs/heads/main` for `main` and staging candidates). Environment IDs, tenancy, databases and ownership are unchanged.

**Verification.** `go test ./internal/platform/environment/` (new invalid fixture `main-from-build-ref.yaml`), `go test ./ops/rdv2ctl/` (work-branch, work-branch-also-on-`main` and detached checkouts), and the smoke check `TestBuildRecordsItsSourceRef` (record, `build.env` and image labels agree).

## Amendment A2 — RDV2-WS-P04 (2026-12-06): workflow scope realized locally

The planned `isolation.workflow` and `isolation.outbox` values are now `implemented` for every local record (config version `2026-12-06.3`): namespace `rdv2-<env>`, task queue `rdv2-<env>-followups-v1`, frontend `temporal:7233`, retention 72 hours. The parser rejects a namespace or queue that does not derive from the environment ID, a local record that is not `implemented`, and a model block other than `mock` / `deterministic` / `mock-followup@1` when the workflow is implemented. `rdv2ctl runtime-env` exports the workflow scope to the runtime.

Each local environment owns its engine database volume (`<project>_temporaldata`), roles (`temporal_schema`, `temporal_runtime`), databases marked `rdv2:workflow-environment=<env>` and private networks. Provisioning refuses a database marked for another environment and a runtime role that holds `CREATE`. The local isolation evidence proves the selected Docker network and application boundary only: it is not resistance to the Docker administrator and not shared-engine authorization, which stays a P07/P08 decision.

## Amendment A3 — RDV2-WS-P06 (2026-12-08): local lifecycle, ledger, access and teardown

**Status:** implemented locally on `feat/rdv2-ws-p06-local-acceptance-lifecycle` (`de877db`..`064735e`); the final fresh and retained acceptance runs passed on `064735e`. Every staging/main observation so far comes from a disposable fixture (repository key `github:0`, a fixture-main that is never RDV2 main), until the integration; after the integration of PR #12 (`main` `e34ea63`) the genuine staging `stg-e34ea638c030` and the genuine local main (`github:1485075807`) were realized and main's teardown refused (P06-PI-01..07, [post-integration evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P06/post-integration/SUMMARY.md)); verified locally 2026-12-08.

**Kind and runtime target are independent.** `runtime.target: local` is valid for `preview`, `staging` and `main` as well as `local`; the Compose project is `rdv2-<id>`, or `rdv2-<scope>--<id>` for an isolated test scope (fixture or onboarding) so its daemon-wide names never coincide with a real environment. Workflow/outbox scopes may be `implemented` on any materialized local-target record. Developer records (`config/environments/<id>.yaml`, `kind: local`, `source.ref: from-build`) keep working unchanged. Preview, staging and main records are not committed: the lifecycle engine writes them as immutable realizations. Local main has ID `main`, kind `main`, protection `permanent`, no expiry and the `production` tier label with `runtime.target: local`; that label is not a remote production claim. Every P06 runtime, local main included, uses the deterministic `mock` provider, and test barriers are ignored on main.

**Ledger.** `internal/platform/lifecycle` and `rdv2ctl lifecycle` keep the control state in `artifacts/private/lifecycle/`, outside every environment deletion root: `envs/<id>.json` (`rdv2.lifecycle-state/v1`), the append-only `journal.jsonl`, `alloc.json` (ports and access selection), `maintenance/` (backup records, [ADR-0010 A3](0010-data-and-recovery.md#amendment-a3--rdv2-ws-p06-2026-12-08-coordinated-local-backup-and-isolated-restore-check)), `realizations/<id>/i<incarnation>-g<generation>/{environment.yaml,binding.env,realization.json}` (read-only, written once) and `retained/<id>/i<incarnation>/`. Writes are atomic and durable (temporary file, fsync, rename, directory fsync); environment mutations are serialized by an exclusive `flock` on `ledger.lock`, allocations by `alloc.lock`. The ledger is checkout-local and records its workspace ID: an environment owned by another workspace is refused, and a create refuses to adopt containers or networks with another owner token, volumes without the incarnation's containers, or a private directory without its owner marker. Names, prefixes and labels (`dev.rdv2.owner.workspace`, `dev.rdv2.owner.token`) are checks; ownership is the ledger record of a resource with the same type, name and identity (container/network owner token, volume creation time, directory owner marker).

**Event contract.** `rdv2.lifecycle-event/v1` is strict JSON (unknown fields fail): `schema`, `eventId`, `type`, `repositoryKey`, `ref`, `revision`, `release` (a retained clean build `local-<12 hex>`), `expectedGeneration`, `incarnation`, `occurredAt`. Types: `open`, `push`, `close`, `merge`, `branch_delete`, `reopen` address the preview `PreviewID(repositoryKey, ref)` of a non-main ref; `candidate` and `dispose` address staging `stg-<first 12 hex of the main revision>`; `promote` addresses `main`; `expire` is generated only by the expiry runner from persisted deadlines. A pure decision function returns `create`, `update`, `teardown`, `none` or `reject` with a recorded reason. Arrival order is never source order: an update names the generation it was based on. A duplicate event ID is `none` (no effect, no secret rotation, reseed or deadline change); a stale generation or incarnation, a foreign repository key or a pending operation is rejected; a late `open`/`push` cannot resurrect a tombstone; `reopen` is accepted only after verified teardown with no residual and creates a new incarnation with a new owner token and fresh private state; a staging incarnation stays bound to one candidate. `rdv2ctl` exits 4 for a recorded rejection, 75 for an admission refusal (retry later), 1 for other errors and 2 for usage errors.

**Transitions.** `creating`, `active`, `updating`, `draining`, `teardown_blocked`, `deleted`. Accepted intent is persisted before any effect and every completed step is persisted, so a restarted process resumes from the last step (`make env-reconcile` without `EVENT`, or the next event for that environment) and never repeats a completed create. Destructive steps re-check that the persisted operation, incarnation and generation are unchanged.

**Realization binding.** Each accepted generation gets its own immutable realization (record, release binding, Compose project, owner token, private paths); an update writes a new one and moves the active binding. Status, Compose passthrough, `down` and teardown read the bound realization, never the newest global build, and never create missing private state. `make up`, `make migrate` and `make seed` refuse a lifecycle-managed target; only its create materializes credentials and seeds, and an update never rotates or reseeds.

**P06 local rehearsal defaults.** The proposed values above are adopted for local rehearsal only; cloud policy stays unresolved until P07.

| Kind | Expiry | Grace | Retained evidence |
| --- | --- | --- | --- |
| Preview | 168h after the last accepted update | 24h | at least 2160h, outside disposable storage |
| Staging | 72h for its candidate incarnation | 12h | at least 2160h; candidate and acceptance records are kept outside the runtime |
| Main (and legacy `local` records) | none; never torn down by the lifecycle | not applicable | protected independently |

Explicit shorter values (`TTL=`, `GRACE=`) are for tests and are recorded in the state. A newer accepted update sets a new deadline; a duplicate does not. The expiry runner (`make env-expire [EXPIRE_LOOP=1]`) works from persisted deadlines, binds each expiry to the incarnation and generation that set it, and skips an environment under backup maintenance.

**Finite admission.** A new full runtime (lifecycle create or `make up`) is refused, before anything is created, when the Docker daemon already runs `RDV2_MAX_RUNTIMES` runtimes (default 3) or less than 2 GiB of `MemAvailable` remains.

**Access selector and ports.** The environment entry publishes no host port. One container, `rdv2-access` (pinned `nginx-unprivileged`, `stream` TCP passthrough, `worker_connections 4096`), publishes `127.0.0.1:8443` and forwards TLS end to end to the selected environment's entry over that environment's private network; the selection is recorded in its labels, so every checkout on the daemon sees it. `make access ENV=<id>` switches it and verifies `/version` (environment and release); the other runtimes keep running privately. A listener on 8443 that is not the selector is never replaced. `make up` takes the entry only when nothing running is selected, and commands that act through the entry (`smoke`, `test-*`) refuse unless it selects their environment. Grafana (from 3300) and Fluent Forward (from 24224) ports are allocated per environment on `127.0.0.1`; a port bound by any container, running or stopped, or by a listener is never allocated, and each environment's `fluentd` log driver targets its own receiver. Issuers, realms, clients, audiences and Temporal routing stay per environment.

**Teardown guards.** `make env-teardown-plan ENV=<id>` is read-only. Close, merge, branch deletion, dispose, expiry and `make env-teardown ENV=<id>` converge on one sequence: fence (remove the access selector if it targets the environment; stop entry, web and API), drain within the grace (bounded) and record executions left waiting, stop writers, export and validate retained evidence (read back, parsed, checksummed, ownership row naming the environment), then delete only the resources whose recorded identity still matches. Anything else is left in place and reported; residuals end in `teardown_blocked` and a retry removes only what remains. A completed teardown frees the port allocation and keeps a tombstone per incarnation. `main`, `local` records, unknown IDs and environments of another workspace are refused before any mutation. Shared CA material, source, the ledger and realizations, retained evidence, images and build bindings, and candidate/rollback artifacts are never removed; no prune or image deletion is used. An evidence/registry garbage collector is a later obligation.

**Limits.** Local event injection proves the local adapter only, not GitHub webhook or ApplicationSet delivery. Separate local services, networks and application checks are not resistance to the Docker administrator and not a shared-engine authorizer; shared-service authorization remains P07/P08.

**Verification (final runs `run-20261208T194000Z-fresh` and `run-20261208T204842Z-retained` on `064735e`).** `make test-lifecycle` (deterministic-clock and fake-effect tests of `internal/platform/lifecycle`, `internal/platform/environment` and `ops/rdv2ctl`, then the harness lifecycle scenario on real Docker resources in the fixture) and `make test-local-acceptance MODE=fresh|retained` map these rules to gates P06-A03..A14 ([acceptance](../../delivery/acceptance.md#rdv2-ws-p06-local-gates-p06-a01a26)).

## Amendment A4 — RDV2-WS-P07 (2026-12-09): materialized cloud records and the cloud realization of the lifecycle

- A materialized `gke` record has its namespace `implemented`, a public entry `https://<id>.rdv2.tmp.site` (`environment.CloudEntry`) and a private entry `https://rdv2-entry.rdv2-<id>.svc.cluster.local:8443` (`environment.ClusterEntry`) for JWKS; identity and workflow must be `implemented`. Validation refuses a cloud entry on `localhost` or on another environment's host, JWKS through the public edge or another namespace, a planned namespace and unimplemented identity. The study's records are `config/environments/cloud/{main,staging,preview}.yaml`; local records are unchanged.
- The lifecycle engine gains `Adopt` (ownership of an admitted, observed page environment, release `page-<12 hex>`), and the effects interface gets a cloud implementation (`internal/platform/cloud/envfx.go`). The engine's ledger and its single-writer lock stay on the operator device; cloud admission is the shared generation-conditional ledger. Details, limits and the remaining P08 work: [ADR-0015 Amendment A4](0015-cloud-study-target-topology-and-public-access.md#amendment-a4--rdv2-ws-p07-2026-12-09-cloud-environment-profile-page-environments-cloud-lifecycle-and-live-model-selection).
