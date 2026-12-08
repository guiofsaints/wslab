# rdv2 Walking Skeleton Implementation Plan

> **For agentic workers:** Execute this plan task by task. Use independent implementation/review agents where available, or native execution with a final independent review. This portable project does not require an installed agent plugin. Checkboxes track actual work, not intent.

**Goal:** Deploy and verify the private disposable `rdv2` study in a new GCP project as soon as practical without sacrificing quality. There is no fixed delivery duration or deadline; completion depends on verified acceptance gates.

**Architecture:** A polyglot monorepo supplies a Next.js web runtime with an Nginx sidecar, Go API/MCP with ports and adapters, a warm Temporal Go worker and a zero-capable PostgreSQL outbox dispatcher. A single-node private GKE study hosts the applications, Keycloak, PostgreSQL, Temporal, Argo CD and a development telemetry bundle; the owner accesses them through authenticated local tunnels with trusted localhost TLS.

**Tech stack:** Go Modules, pnpm workspaces, Next.js/React/TypeScript/shadcn/ui/Tailwind, chi, OpenAPI/oapi-codegen, openapi-typescript/openapi-fetch, pgx/sqlc/goose, official MCP Go SDK, Temporal Go, PostgreSQL, Keycloak, OTel, Docker Compose, OpenTofu, GKE, KEDA, Secret Manager/ESO, GitHub Actions, Artifact Registry and Argo CD. See [the stack](../architecture/technology-stack.md).

**Spec:** [Architecture](../architecture/overview.md), [contracts](../architecture/contracts.md), [study profile](../platform/gcp-study-profile.md), [acceptance](acceptance.md).

## Global constraints

- New project/repository `rdv2`; exact generated GCP ID is authoritative.
- Single human owner, synthetic data only, no public application endpoint.
- One fixed `e2-standard-8` GKE node; no node autoscaling or upgrade surge nodes.
- TLS origin `https://localhost:8443`; issuer and audience checks remain enabled.
- Self-hosted PostgreSQL and development observability are study-only choices.
- Temporal coordinates durable work; PostgreSQL outbox bridges committed commands; only the dispatcher scales 0..1.
- Three model calls, three tool calls, six steps, 512 output tokens/call, 4000 input characters, a persisted 90-second preparation wall-clock deadline including retries/restarts, 300 approval-wait seconds, one live execution at a time. Limits apply across the entire execution, not per activity attempt.
- The owner supplied no numeric spending ceiling. Estimate the bounded profile before apply; never label a fabricated amount approved.
- No arbitrary customer code, live CRM integrations, full builders, second cloud, HA certification or commercial billing.
- Do not automatically delete the project after implementation.
- Record exact released versions before implementation and pin artifacts/digests.

## Review focus

1. **Cloud target confusion:** all mutations and teardown use the exact newly created project ID/number, not a CLI default. Covered by T00/T02/T10 guard tests.
2. **Loopback versus pod network:** trusted internal JWKS/MCP addresses preserve the canonical issuer and HTTPS checks. Covered by T03/T04.
3. **Permission changes during a wait:** revocation, stale proposal revision and agent self-approval fail without an effect. Covered by T05.
4. **Crash between delivery and acknowledgement:** duplicate workflow starts/signals do not duplicate the business record; inflight leases remain visible to scaling. Covered by T05/T08.
5. **Misleading success evidence:** live versus mock, local versus GCP, backup versus restore, and deployed versus verified remain distinct. Covered by T08/T09/T10.

## Dependency-driven execution and parallelism

| Phase | Main outcome | Advancement condition |
| --- | --- | --- |
| Resolve and establish | Inputs, bounded cost estimate, version lock and repository/contracts; launch cloud bootstrap | Required inputs and interfaces are explicit; unresolved access is recorded |
| Build the first slice | Foundation/tools and local authenticated vertical slice in parallel | Private entry, identity and capability contracts work in their recorded environments |
| Integrate remote execution | Private GCP web/API/MCP deployment, durable execution and live model | The remote reference journey works with the required authority and runtime limits |
| Complete operations | UI, telemetry, usage, CI/GitOps and selective zero activation | Operational behavior has targeted evidence and integrates with the same journey |
| Prove recovery and acceptance | Mandatory remote gates, rollback and restore | All mandatory checks pass with reproducible evidence |
| Finalize handoff | Resolve concrete findings, verify documentation and deliver owner access | Acceptance status, resource inventory and handoff are complete and truthful |

Start each dependency-ready task promptly. Check authentication, cloud permissions, quota, model access and risky integrations early so blockers are discovered before downstream work depends on them. Continue independent useful work while a blocker is unresolved. These phases define dependencies and exit conditions, not durations. Do not set a delivery deadline or weaken a gate to finish sooner.

Operational timeouts, approval expiry, retry limits and other runtime controls remain required; they do not set a project delivery duration.

One agent may own application/contracts while another owns foundation/platform. A third may work on UI or tests after contracts are fixed. Shared contracts, lockfiles, GitOps state and each IaC state have one writer at a time.

T03 has two branches: **T03-L**, local tools/CA/Compose, depends only on T01; **T03-G**, GCP tools/GitOps, depends on T02. Local T04/T05 work proceeds from T03-L without waiting for cloud access. The branches converge for remote verification. Since both profiles use `localhost:8443`, switch the owned listener explicitly and verify the environment identity before collecting evidence.

## Mapping to the prompt roadmap (2026-12-05)

The [roadmap](../../ROADMAP.md#3-eight-step-prompt-roadmap) now sequences delivery as prompts P01-P08, local-first. The tasks below remain the detailed backlog; they are mapped, not renumbered. Checkboxes are left as written because no task is fully complete.

| Prompt | Covers from this plan | State |
| --- | --- | --- |
| RDV2-WS-P01 | T00 (local version lock only: `config/versions.lock.yaml`), T01 partially (existing repository `rdv2-lab` instead of a new `rdv2`; Go module, pnpm workspace, command contract, OpenAPI operational contract, generation and drift checks, Compose, Dockerfiles, Nginx entry, package-boundary tests), T03-L partially (project CA, trusted TLS, local Compose stack), plus the environment/lifecycle contract of [ADR-0013](../architecture/adr/0013-environment-identity-and-lifecycle.md) and initial OTel | Verified 2026-12-05 (after RDV2-WS-P01-CLOSEOUT); local acceptance in the [evidence index](../execution/evidence-index.md) |
| RDV2-WS-P02 | T03-L identity part (Keycloak per environment, trusted JWKS), T04 partially (customer-service capability with `GetContact` only, contract 0.2.0, browser login, tenant/action/record/field policy), repository conventions (ADR-0014) | Verified 2026-12-06: complete `make check` passed externally on `1b6d40c` (run 47629333594) and server-side enforcement of the conventions was deferred by the owner as a recorded gap; integrated into `main` the same day ([evidence](../execution/evidence-index.md)) |
| RDV2-WS-P03 | T04 MCP adapter (`contacts_get`, official Go SDK, per-environment MCP OAuth client/scopes/audience, canonical MCP contracts, real-client suite `make test-mcp`) | Verified 2026-12-06 locally and integrated into `main` at `cfe26c7` (PR #5) |
| RDV2-WS-P04 | T05 durable reference journey locally: request → immutable proposal → web approval/rejection/expiry → scheduled internal follow-up; transactional outbox, dispatcher, Temporal 1.32.2 engine per environment, `FollowupWorkflow@1`, contract 0.3.0 (HTTP `followups`/`executions`, MCP `followups_request`/`executions_get`), deterministic `mock` model only, `make test-workflows` and `make reconcile-execution` | State and gate evidence in [status](../execution/status.md) and the [evidence index](../execution/evidence-index.md); KEDA scale-to-zero, live inference and remote gates stay later work |
| RDV2-WS-P05 | T05 bounds (aggregate token reservations, fenced attempts, study-wide live permit, trusted tool invoker, Vertex adapter verified only against local fixtures) and T06 locally (append-only usage ledger, `GET /api/v1/usage`, local `grafana/otel-lgtm` bundle with three dashboards, `make test-maestro`, `make test-observability`) | Implemented and integrated 2026-12-07 (`main` `2428e3a`, PR #8) with the deterministic `mock` model; live Vertex not executed, GCP not deployed. Local verification reopened the same day for A09, A10, A23, A25 and A26 (review findings F01-F04) and restored by RDV2-WS-P05-CORRECTIONS (P05-C01..C10 verified on `6de8264`, and on `15bfe1f` after the owner review of PR #10 reopened F01/F04 and F03; integrated with [PR #10](https://github.com/guiofsaints/rdv2-lab/pull/10) and the PR #9 record at `main` `014b06f` on 2026-12-08, where the complete `make check` passed again) |
| RDV2-WS-P06 | Local acceptance, ephemeral lifecycle, restore rehearsal: T05/T07 locally (lifecycle ledger with preview/staging/main kinds, access selector, finite admission, guarded teardown, verified local candidate and promotion eligibility, offline deployment rendering) and T09 locally (coordinated backup of every inventoried database and isolated restore check); acceptance harness `make test-local-acceptance` | `planned` until 2026-12-08; `in_progress` since 2026-12-08: implemented on `feat/rdv2-ws-p06-local-acceptance-lifecycle` from `main` `07b0c4a` (`dbb2e37`..`064735e`); final fresh and retained runs, hosted complete `make check` and the onboarding/extension drill passed; `verified` since 2026-12-08: integrated through PR #12 (`main` `e34ea63`) and the genuine-main candidate observations passed on `e34ea63` ([gates](acceptance.md#rdv2-ws-p06-local-gates-p06-a01a26)) |
| P07-P08 | T00 cloud inputs/cost, T02, T03-G, T07-T10 | planned; P07 waits for the owner's cloud inputs (2026-12-08; [roadmap status report](../../artifacts/evidence/v0.1.0/RELATORIO-ESTADO-ROADMAP-2026-12-08.md)) |

Differences recorded by P01: T01's MCP contracts, capability skeleton, worker/dispatcher entrypoints, CODEOWNERS and failing operational stubs were not created, because the P01 prompt limits scope to the operational foundation and forbids advertising unimplemented deploy/promote/destroy commands. `config/environments/study.yaml` is replaced by per-environment records under `config/environments/`.

---

### T00 — Resolve inputs, cost envelope and versions

**Files:** `config/environments/study.yaml`, `config/versions.lock.yaml`, `ops/preflight.ts`, ignored `artifacts/private/bootstrap-record.json`, execution status.

**Consumes:** [Project inputs](../../PROJECT_INPUTS.md), local CLI sessions, study profile.

**Produces:** validated non-secret configuration, exact ownership target, regional cost estimate, explicit tool/model version record.

- [ ] Inspect Docker, Git, `gh`, `gcloud`, OpenTofu, `kubectl`, Helm, Go, Node/pnpm, selected generators and local shell. Install missing tools only through the host's supported path; do not claim access before checking it.
- [ ] Inspect the authenticated user, billing/project-creation permissions, organization constraints and quotas. Resolve only genuine ambiguity with the owner.
- [ ] Generate the unique project ID and exact repository owner. Refuse to overwrite an existing repository or apply to an unrelated project.
- [ ] Verify the fixed region/zone candidate, model availability and complete regional cost estimate, including NAT and disks. Record absence of an owner numeric cap accurately.
- [ ] Select supported released versions; record SDK APIs, images/charts and digests. Run a tiny MCP Go/Temporal Go SDK import/build smoke before committing to examples.
- [ ] Implement `make preflight` to reject an unresolved/foreign target or incomplete input needed by the next operation without exposing credentials.
- [ ] Record the start timestamp as audit metadata, decisions and remaining access gates. Commit non-secret configuration/docs.

**Verification:** preflight prints sanitized readiness/blocked states; target-guard tests reject a different project ID. Gates: FIN-01 input, PLT-01 input.

### T01 — Create repository, command contract and capability skeleton

**Files:** root pnpm package/lockfile/Makefile, `go.mod`, `go.sum`, `.gitignore`, workspace configuration, paths in [monorepo spec](../architecture/monorepo.md), `contracts/http/openapi.yaml`, `contracts/mcp/`, `capabilities/customer-service/public.go`, `.github/CODEOWNERS`.

**Consumes:** T00 versions and [contract signatures](../architecture/contracts.md).

**Produces:** typed public interfaces, dependency boundaries, Docker build context, portable agent workflow.

- [ ] Create the local repository and new private GitHub remote through `gh`; verify owner/name/visibility.
- [ ] Scaffold the Next web entrypoint, Nginx sidecar and three Go application entrypoints with focused packages. Include minimal process health and version/environment identity for the API; readiness must stay unready until required wiring/migrations exist. Copy and retain this documentation package.
- [ ] Define canonical OpenAPI wire contracts, separate Go application types/public interfaces and error codes before adapters diverge. Generate HTTP Go DTOs and the TS client; document MCP schema mappings and parity fixtures.
- [ ] Add import restrictions preventing browser-to-server imports and deep capability imports.
- [ ] Implement `make help`, `make check`, and the target stubs that fail clearly until implemented. Never make a placeholder target exit successfully as if it deployed.
- [ ] Create Docker Compose configuration and pinned application/tool Dockerfiles; keep local secrets and build artifacts ignored.
- [ ] Run Go and pnpm build/type/import/schema checks, deterministic generator drift checks and secret scanning. Commit the base structure and verify DX-01/DX-02.

**Verification:** `make check` passes implemented checks; unimplemented operational targets explicitly fail; no secrets/state in tracked files.

### T02 — Bootstrap the new GCP foundation

**Files:** `infra/bootstrap/`, `infra/gcp/study/`, `ops/infra-plan.ts`, `ops/infra-apply.ts`, bootstrap ownership record.

**Consumes:** T00 target, billing access and bounded estimate. Can run in parallel with T01 application work.

**Produces:** project, state/backend, APIs, private network/NAT, GKE, registry, buckets, secret containers and scoped workload/CI identity resources.

- [ ] Implement idempotent CLI bootstrap for the new project, billing linkage, required APIs and state bucket. Record bootstrap ownership explicitly.
- [ ] Implement OpenTofu foundation with one owner per resource. Separate cluster creation from Helm/Kubernetes installation.
- [ ] Pin zone, one fixed node, disk sizes, no surge nodes, no public application load balancers, and bounded resource labels.
- [ ] Use `make infra-plan`; review exact project IDs, costs, resource counts and destructive actions. Resolve actual approval/access gates only.
- [ ] Apply the authorized new-study plan; obtain IAM-authenticated cluster access through the supported DNS endpoint.
- [ ] Run a second plan and inventory. Investigate unexpected replacements rather than hiding drift.
- [ ] Record PLT-01/PLT-02 and update estimated versus observed provisioned resources.

**Verification:** real GCP resources match the finite profile; no resources are created in another project; repeat plan is stable.

### T03 — Bootstrap private tools, secrets and localhost TLS

**Files:** `platform/base/`, `platform/environments/study/`, `platform/local/`, `ops/access.ts`, `ops/bootstrap-secrets.ts`, TLS proxy configuration.

**Consumes:** T01 for T03-L local setup; T01 and T02 for T03-G remote setup. Do not block local authentication work on cloud creation.

**Produces:** private PostgreSQL, Keycloak, Temporal, OTel backend, Argo CD, ESO and KEDA; trusted owner access.

**T03-L:** run PostgreSQL, Keycloak, Temporal, the telemetry bundle and the TLS entry in Compose using ignored local secrets. It requires no Secret Manager, GKE, ESO or Argo access. **T03-G:** install the equivalent remote services and cloud integrations after T02. Mark results for each branch independently.

- [ ] Create a project-specific local CA and leaf certificate with the specified SANs. Complete any genuine OS/browser trust handoff; never upload the root private key.
- [ ] Securely seed Secret Manager values and namespace-scoped ESO references. Verify a workload cannot read unrelated secrets.
- [ ] Deploy PostgreSQL with the four databases/users and declared PVC. Initialize Temporal schemas with the matching server release.
- [ ] Deploy Keycloak, the single Temporal Server and the development telemetry bundle with explicit study limits and private services.
- [ ] Bootstrap Argo CD with a read-only repository deploy key, then hand off owned manifests to GitOps. Install KEDA without scaling the warm workflow worker.
- [ ] Implement the TLS entry and `make access`, binding only loopback with explicit local/GCP profile and port-collision checks. Test the canonical Keycloak issuer and internal trusted JWKS now; configure protected-resource/discovery routing before Next page routing. The real MCP challenge/metadata/client proof is completed in T04 after its adapter exists.
- [ ] Verify tool readiness and private console access; record PLT-03/PLT-04/PLT-05. Keep privilege/secret-bearing bootstrap output out of evidence.

**Verification:** HTTPS verifies without bypass, metadata has the expected issuer, no workload public endpoint exists, each required tool is privately usable.

### T04 — Implement the capability, authentication and API/MCP parity

**Files:** `database/migrations/`, `database/seeds/`, capability Go use cases/ports/adapters, `internal/platform/identity/`, `apps/api/internal/httpgen/`, API/MCP adapters, `tests/integration/authz_test.go`, `tests/integration/contracts_test.go`, `tests/e2e/mcp_client_test.go`.

**Consumes:** T01 schemas and T03-L database/Keycloak for local work; T03-G for remote verification, plus contract/identity specifications.

**Produces:** authorized command/query interfaces, tenant/record/field policy, genuine MCP server/client interaction.

- [ ] Write negative tests for invalid token, wrong tenant, missing action, unassigned record and hidden sensitive field. Confirm they fail before implementation.
- [ ] Implement pgx/sqlc database adapters, goose SQL migrations in one explicitly locked job, and idempotent synthetic seeds; map real seeded Keycloak subject IDs into server-owned memberships.
- [ ] Implement JWT verification, tenant selection, action/record/field policy and public capability services.
- [ ] Implement chi HTTP routes with explicit request/authentication validation and MCP Go tools over the same Go services. Publish protected-resource metadata and configure the pre-registered PKCE test client.
- [ ] Implement execution creation + outbox insertion atomically; exact same-key/payload requests return the same execution, mismatches return conflict.
- [ ] Run the real MCP client through trusted HTTPS, the selected protocol discovery/negotiation lifecycle, listing and an authenticated tool call. Record selected protocol/SDK versions.
- [ ] Run `make up` and targeted integration checks locally, then deploy an initial authenticated private GCP slice. Record DX-03, SEC-01/02, WS-02 and MCP-01 when actually verified.

**Verification:** local and remote results are recorded separately; a custom JSON endpoint is never substituted for MCP.

### T05 — Implement durable Maestro and zero-capable outbox dispatch

**Files:** `agents/followup-assistant/`, `internal/platform/maestro/`, `apps/worker/`, `apps/dispatcher/`, outbox/usage/audit migrations, KEDA manifests, `tests/integration/durable_flow_test.go`, `tests/integration/idempotency_test.go`.

**Consumes:** T04 capability/context/outbox, T03 Temporal and provider identity.

**Produces:** bounded live/mock providers, immutable proposal/approval flow, durable wait/timer, visible and recoverable outbox leases.

- [ ] Write tests for duplicate starts/signals including retry after workflow closure, stale/conflicting approvals, accepted-before-deadline decisions delivered late, expiry/rejection, revoked membership, limits and worker restart.
- [ ] Implement dispatcher claim/lease/retry/dead-command handling; use stable IDs, explicit closed-workflow `REJECT_DUPLICATE`, running-conflict handling and identity verification. Retain database deduplication beyond workflow history.
- [ ] Implement the Temporal Go workflow and activities using deterministic SDK APIs and its test suite. Keep model calls and I/O outside deterministic workflow code; persist opaque references rather than credentials.
- [ ] Implement the versioned Maestro and providers with atomic durable attempt reservations, a persisted preparation deadline and bounds covering Temporal/provider retries. Configure one worker with maxSurge zero, maxUnavailable one and one concurrent activity. Crash during a model call and prove the budget cannot reset.
- [ ] Persist immutable proposals with authoritative approval deadlines. Implement transactional decision/expiry arbitration used by both signal and timeout paths. Persist audit/usage, re-check authority before effects and commit one follow-up per execution.
- [ ] Configure KEDA's PostgreSQL trigger with read-only aggregate backlog access, pending+inflight visibility, `minReplicaCount: 0`, `maxReplicaCount: 1`, short documented polling and conservative cooldown.
- [ ] Verify local failure cases and a real remote model invocation. Exercise zero-to-active delivery using a real persisted command, not manual scaling.
- [ ] Record AI-01/02, SEC-03, RUN-01/02/03 and SCL-01 with exact local/remote evidence.

**Verification:** the worker resumes the same execution after restart; duplicate deliveries create one effect; an agent cannot approve; live model use and automatic dispatcher activation are observed.

### T06 — Complete the owner UI, health, telemetry and FinOps views

**Files:** `apps/web/app/`, `packages/ui/`, `packages/api-client/`, `internal/platform/telemetry/`, `platform/entry/`, dashboard provisioning, `ops/verify.ts`, relevant browser and telemetry tests.

**Consumes:** T04 contracts and T05 execution/usage semantics. UI skeleton and OTel initialization can begin earlier in parallel.

**Produces:** one clear operator journey and queryable operational evidence.

- [ ] Implement the design's login, tenant selection, request, proposal/revision, approval, progress, result and safe-error states in Next Client Components with keycloak-js and the generated API client. No authenticated SSR/BFF or business logic in Server Actions.
- [ ] Show study/synthetic-data status and live/mock mode. Avoid infrastructure jargon in ordinary user actions.
- [ ] Implement correct Go liveness/readiness/version endpoints plus Next and Nginx process readiness and graceful termination. Verify the actual standalone image, static assets, public configuration and private edge routes.
- [ ] Propagate execution/trace context through API, outbox and activities; redact payloads and protect metric cardinality.
- [ ] Provision the three small dashboards and usage summary from real records. Test retries/unknown provider cost without inventing precision.
- [ ] Run one known remote journey and query its trace, logs, metrics, audit and usage. Record WS-01, OBS-01/02/03 and FIN-02.

**Verification:** a populated dashboard and correlation queries reference the same remote execution; no secrets leak into telemetry/evidence.

### T07 — Prove CI publication, release descriptors and GitOps delivery

**Files:** `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `releases/`, deployment-state manifests, publication/promotion scripts.

**Consumes:** T01/02 repository/registry/federation and deployable applications.

**Produces:** build-once immutable release and observed GitOps deployment.

- [ ] Implement Go and pnpm CI checks for contracts, generated-code drift, targeted tests, type/import rules, secret scanning and image build. Record Next and Nginx sidecar digests separately. Keep privileged publication out of untrusted PR execution.
- [ ] Configure and test scoped GitHub OIDC federation using actual supported repository claims. Do not print the raw token.
- [ ] Publish images by digest, write a release descriptor and commit desired-state changes without creating a build/promotion loop.
- [ ] Prove release-candidate-to-stable promotion of identical artifacts: the stable version resolves to the same registry manifest digests that its `-rc.N` candidate was validated with, without a rebuild (see the [release playbook](../engineering/playbooks/release-recovery.md) and ROADMAP P08). The RDV2-WS-P02-A release checks validate version order and release preparation only; they are not this evidence. (Acceptance requirement recorded 2026-12-06, RDV2-WS-P02 post-verification closeout.)
- [ ] Observe Argo sync and actual running image digests. Run authenticated smoke on the release.
- [ ] Record REL-01. If a real access gate blocks CI, retain local deployment evidence but leave this gate blocked.

### T08 — Run the integrated remote acceptance pass

**Files:** `ops/verify.ts`, targeted verification scripts, `artifacts/evidence/`, evidence index.

**Consumes:** T03..T07 integrated deployment.

**Produces:** a pt-BR acceptance report with reproducible results and specific failures; code/comments/technical documentation remain English.

- [ ] Run `make verify` against the explicit GCP study configuration.
- [ ] Exercise the browser and real MCP journeys with the seeded identities, including tenant/field/record/action denials.
- [ ] Observe real Vertex inference, usage accounting and limits; keep mock tests separately labeled.
- [ ] Kill/restart the application worker during a durable wait; continue the same execution. Exercise a short real future timer.
- [ ] Observe dispatcher zero, real enqueue, automatic activation, completion and return to zero; test an inflight lease/retry case.
- [ ] Verify private exposure, health semantics, signal correlation, resource envelope and stable infrastructure plan.
- [ ] Fix concrete failures; avoid unrelated refactoring or optional tools. Update each acceptance row truthfully.

### T09 — Rehearse rollback and logical recovery

**Files:** `ops/rollback.ts`, `ops/backup.ts`, `ops/restore-check.ts`, release descriptors, private backup storage, sanitized results.

**Consumes:** verified release A, a compatible release B, self-hosted study database.

**Produces:** REL-02 and REC-01 evidence without destroying the live study.

- [ ] Deploy B with a small reversible application/configuration difference and compatible schema.
- [ ] Use `make rollback` to revert Git desired state to A. Observe actual digests and rerun the authenticated journey.
- [ ] Enter recorded maintenance mode: prevent Argo/KEDA from undoing the pause, stop application/migration writers plus Keycloak and Temporal Server, verify quiescence, then dump all four databases. Restore prior controller/replica state in dependency order even after a failed backup.
- [ ] Use `make restore-check` to create the single bounded temporary target, recreate roles/grants, restore and verify expected synthetic data/schema.
- [ ] Resume live workloads and delete only the temporary restore target after evidence collection. Do not replace or delete the live database.
- [ ] Record elapsed recovery observations and exact limitations; do not label the logical test HA/PITR or production disaster recovery.

### T10 — Finalize handoff and safe destruction capability

**Files:** `ops/destroy-plan.ts`, `ops/destroy-study.ts`, README/runbooks/status, evidence index, final report and inventory.

**Consumes:** all prior results and exact project ownership record.

**Produces:** owner-usable study, guarded lifecycle, truthful final status.

- [ ] Test teardown guards against a wrong project ID/number using non-destructive tests.
- [ ] Run `make destroy-plan` and export sanitized code/release/evidence inventory outside GCP. Keep secret-bearing private state/dumps separate.
- [ ] Verify the final deletion command requires the exact owned project, revokes only the recorded study GitHub deploy key, preserves the repository/local files and does not execute during normal verification.
- [ ] Review requirement coverage, all relative doc links and status/evidence consistency.
- [ ] Record start/completion timestamps as audit metadata. Use `VERIFIED` only if every mandatory gate passes and the handoff is complete; use `PARTIAL-BLOCKED` for missing mandatory gates. Elapsed implementation time does not determine acceptance.
- [ ] Prove the documented onboarding and capability-extension path. Deliver a pt-BR report with repository URL, project ID, access command, release, cost inventory, evidence, foundation-demo instructions and teardown procedure. Leave the environment running for owner review.

## Stop-expansion rule

Keep work within the selected study scope. Add a platform component only when it is necessary for a required outcome or to resolve a concrete failing gate; handle any scope expansion explicitly. Once all mandatory gates and the final review pass, complete the handoff promptly. Avoid speculative refactoring, unnecessary re-verification and optional feature expansion. Business roadmap items remain in [the product roadmap](../product/product-roadmap.md).
