# RDV2 — v0.1.0 Walking Skeleton Roadmap

**Target release:** `v0.1.0`  
**Updated:** 2026-12-08 · America/Sao_Paulo  
**Delivery method:** Guided Engineering  
**Roadmap status:** Scope defined for refinement; implementation and verification are not certified by this document.  
**Delivery order:** Local foundation → complete local acceptance → private GCP deployment → remote acceptance.  
**Lifecycle rule:** `main` is the only permanent line. Every non-main branch environment is ephemeral.

## 1. Outcome and scope

Deliver a functional, reproducible walking skeleton that demonstrates how people and engineering agents can build, test, observe, release, operate, and extend RDV2. The deliverable is the reusable technical foundation and its evidence. Commercial product implementation follows later with the product teams.

Use one small synthetic customer-service capability to exercise the platform: authenticate, read an authorized contact, request a follow-up, prepare a bounded proposal, obtain an independent human decision, wait durably when required, and persist one internal follow-up record. The example must exercise real boundaries and persistence; it does not send external messages or implement a CRM.

The foundation includes Go ports and adapters, a pnpm/Next.js web workspace, language-neutral HTTP/MCP contracts, identity and authorization, PostgreSQL, Temporal and transactional outbox, a bounded Maestro, OpenTelemetry, durable audit/usage records, ephemeral environments, immutable releases, configurable deployment, rollback, logical restore, and a guarded study lifecycle.

`production` identifies the final promotion destination of this private study. Its name does not imply production customers, HA, an SLA, a public endpoint, or an approved larger infrastructure budget.

**Current deliverable (original wording, superseded by the updates below):** this roadmap only. The owner will request refinement and definition of the first execution prompt afterward. The previously drafted P01 is preliminary and must be reconciled with this roadmap before execution; it is not the current executable specification.

**Update 2026-12-05:** the refined [RDV2-WS-P01 revision 1.0](prompts/RDV2-WS-P01.md) was executed locally; see [execution status](docs/execution/status.md) and the [evidence index](docs/execution/evidence-index.md). P02-P08 remain planned.

**Update 2026-12-05 (P01 closeout):** RDV2-WS-P01 is `verified` after the corrective review RDV2-WS-P01-CLOSEOUT; P01 is not refined again from scratch. Next step: the owner creates `main` from the final verified P01 head and makes it the default branch, then requests refinement of RDV2-WS-P02. P02 has not started.

**Update 2026-12-05 (-03:00), RDV2-WS-P02:** identity, authorization and the first reference capability are `implemented` locally with evidence for every product criterion (fresh and retained storage); P02 is not `verified` until the `govulncheck` sub-check passes on an unrestricted network and remote enforcement of the conventions is activated or accepted as a recorded gap. `main` still does not exist. P03 has not started. See [status](docs/execution/status.md).

**Update 2026-12-06 (-03:00), RDV2-WS-P02-A:** the review findings were corrected and P02 is `verified`: complete `make check` on the corrected source (run 47629333594), runtime evidence on retained and upgraded storage, and the owner deferred server-side enforcement of the conventions (GitHub Pro later). `main` exists and holds P01, P02 and P02-A (`471170f`, PR #1). P03 has not started.

**Update 2026-12-08 (-03:00), RDV2-WS-P06:** P03, P04 and P05 (with their corrections) are `verified` in their local scope and integrated into `main` (P05 at `014b06f`; `main` `07b0c4a`). RDV2-WS-P06 is `implemented` on `feat/rdv2-ws-p06-local-acceptance-lifecycle`: the final fresh and retained acceptance runs, the onboarding/extension drill and the hosted complete `make check` passed on `064735e`; staging/main were observed in a disposable fixture, so the genuine-main observations and the local acceptance gate (§3.1) waited for the authorized integration. **Later on 2026-12-08:** PR #12 was integrated (`main` `e34ea63`) and the genuine-main observations passed on `e34ea63`; RDV2-WS-P06 is `verified` in its local scope, and P07 can start once the owner supplies its inputs. PR #13 (post-integration record and two harness fixes) followed (`main` `cd22c8f`), and the P06 cleanup is done. The finite TTL, grace and retention values P06 uses ([ADR-0013 A3](docs/architecture/adr/0013-environment-identity-and-lifecycle.md#amendment-a3--rdv2-ws-p06-2026-12-08-local-lifecycle-ledger-access-and-teardown)) are local rehearsal defaults, not owner-approved durations for the remote lifecycle (§4). See [status](docs/execution/status.md).

## 2. Guided Engineering agreement

For this project, Guided Engineering is an evidence-driven delivery process with explicit context, decisions, bounded prompts, implementation, verification, and review. It is a project working convention, not a claim of compliance with an external certification or methodology.

### 2.1 Delivery loop

1. **Recover context:** inspect the actual checkout, applicable instructions, execution status, source documents, prior evidence, and owner changes.
2. **Refine the next outcome:** define the smallest useful increment, dependencies, assumptions, affected contracts/ADRs, and acceptance evidence.
3. **Resolve decisions:** distinguish owner requirements, existing architectural decisions, new implementation defaults, and unresolved external inputs. Record material decisions before their dependent implementation.
4. **Author the execution prompt:** specify objective, scope, exclusions, files/interfaces, implementation tasks, verification commands, evidence, stop conditions, and handoff.
5. **Implement and verify:** use dependency-ready parallel work with one writer for each shared contract, lockfile, and IaC state. Check important behavior as it is introduced.
6. **Report and review:** produce a pt-BR report, update status and evidence, and decide whether a focused correction or the next prompt is warranted.

The macro roadmap has eight stable prompt IDs. A large step may be split into child prompts during refinement, such as `RDV2-WS-P04-A`, without renumbering the parent or weakening its gate. Prompt revisions retain the ID and record their revision and changed assumptions.

### 2.2 Language, state, and evidence

- Code, comments, technical documentation, and execution prompts are English. Owner-facing conversation, assessments, and report artifacts are pt-BR.
- Use `planned`, `in_progress`, `implemented`, `verified`, `blocked`, and `deferred` accurately. Implemented behavior becomes verified only with reproducible evidence.
- Every report records prompt/revision, date and timezone, source commit or dirty-tree identity, environment ID/kind, runtime target, release/digests, model mode, commands/results, limitations, and next action.
- Keep local and GCP evidence distinct; keep deterministic-model and live-Vertex evidence distinct. A locally rendered Kubernetes manifest is not evidence of controller behavior.
- Evidence belongs under `artifacts/evidence/v0.1.0/<prompt-id>/<environment-id>/`; private exports, credentials, and secret-bearing diagnostics remain ignored and protected separately.
- Maintain `docs/execution/status.md`, `docs/execution/evidence-index.md`, the delivery plan, and affected specifications. Preserve existing requirement and acceptance IDs when found in the checkout.
- The owner reviews each execution report before requesting refinement of the next prompt. This roadmap does not execute or pre-approve a sequence of unseen prompts.

No fixed delivery duration is imposed. Progress depends on completed evidence and resolved dependencies.

## 3. Eight-step prompt roadmap

All rows are initially `planned`. The table specifies outcomes and gates; detailed execution prompts will be authored later.

**State on 2026-12-09 (19:05 -03:00):** every RDV2-WS-P07 gate has evidence (required checks `PASS`, cloud lifecycle probe on `tmp-site` included); P07 is declared `verified` once the owner reviews and integrates `feat/rdv2-ws-p07-cloud-env-records`. **Earlier state, 2026-12-09 (-03:00):** RDV2-WS-P07 is `implemented` and applied in the existing project `tmp-site` ([ADR-0015](docs/architecture/adr/0015-cloud-study-target-topology-and-public-access.md) replaces the new-project and private-only wording of this roadmap for the cloud phase); it is independently reviewed and corrected, integrated into `main` with the owner's approval ([PR #15](https://github.com/guiofsaints/rdv2-lab/pull/15), `5caf451`) has published scanned main-derived candidates (`main-b825505bf6f3` after PR #16), and serves the owner's page on `main` and a branch page environment; the cloud environment definitions, the cloud lifecycle realization and the live-model selection are implemented on `feat/rdv2-ws-p07-cloud-env-records`, but it is not `verified` until the cloud lifecycle probe (P07-A20) runs and the owner reviews that branch; P08 is `planned`, and v0.1.0 is not complete ([status](docs/execution/status.md)). **Earlier state, 2026-12-08 (-03:00):** P01–P06 are `verified` in their local scope and integrated into `main` (`cd22c8f`), so the local acceptance gate (§3.1) is met; P07 and P08 are `planned` and wait for the owner's cloud inputs; v0.1.0 is not complete. Details: [roadmap status report](artifacts/evidence/v0.1.0/RELATORIO-ESTADO-ROADMAP-2026-12-08.md) (pt-BR).

| Prompt ID | Scope | Key points | Exit gate | Depends on |
| --- | --- | --- | --- | --- |
| **RDV2-WS-P01** | **Executable local foundation and environment contract** | Inspect/reconcile the baseline; pin released compatible dependencies; establish one Go module plus pnpm workspaces; run Next, Go API, PostgreSQL/migrations, and Nginx over trusted local TLS; generate minimal OAS contracts and clients; establish environment/release identity, OTel initialization, and local command discoverability. Define the main/ephemeral/staging lifecycle contract and proposed deployment configuration without provisioning GCP. | Reproducible local build/start/check/smoke; real database/schema readiness; browser-to-API access; environment/version visible; deterministic generation; affected ADR decisions recorded. | Available project sources and local runtime. |
| **RDV2-WS-P02** | **Identity, authorization, and the first reference capability** | Real Keycloak Code + PKCE; browser tokens in memory; Go-owned membership/action/record/field policy; PostgreSQL-backed contact read; shared capability facade; synthetic operator/viewer/foreign-tenant identities; environment-specific identity configuration and early telemetry correlation. | Real login and authorized contact read; invalid token, wrong environment/tenant, forbidden record, and sensitive-field negatives; no business-rule duplication in Next. | P01. |
| **RDV2-WS-P03** | **Real MCP and enforceable API/edge contracts** | Released official Go MCP SDK; pinned client/protocol profile; Streamable HTTP; protected-resource/OAuth metadata through the TLS entry; registered PKCE client; `contacts_get` over the same application service; API/MCP schema mapping, safe errors, policy parity, and generation/lint checks. | A real MCP client discovers, authenticates, negotiates the selected profile, lists/calls the tool, and receives correct denials; metadata never falls through to Next HTML. | P02. |
| **RDV2-WS-P04** | **Durable reference journey** | Transactional execution/outbox and decision/outbox; dispatcher leases and deduplication; Temporal workflow and activities; worker; immutable proposal and persisted deadlines; independent human approval; scheduled internal effect; deterministic ModelProvider; `followups_request` and `executions_get`; environment-scoped workflow routing. Durable budget/attempt boundaries begin here. | Request → proposal → approval/rejection/expiry → terminal result; one persisted effect; restart while waiting succeeds; duplicate/conflicting commands are handled; cross-environment processing is denied. | P03. |
| **RDV2-WS-P05** | **Bounded Maestro, OTel, audit/usage, and failure behavior** | Complete durable attempt/token/call limits and live-adapter wiring; global live concurrency policy; model/tool allowlist; OTel Collector/LGTM ingestion, logs/metrics/traces and environment/release correlation; durable audit/usage; retry/crash/deadline/revocation tests; provider uncertainty recorded honestly. Local gates use deterministic inference. | Limits survive retries/restarts; late signals respect database decision time; revoked authority prevents the effect; a known execution is investigable; telemetry failure does not erase audit/usage. Live evidence remains a later gate. | P04; instrumentation evolves from P01 onward. |
| **RDV2-WS-P06** | **Complete local acceptance and ephemeral lifecycle** | Consolidate browser and MCP E2E; run isolated branch environments locally; prove identity/data/workflow separation; implement lifecycle create/update/expire/teardown with evidence retention; rehearse ephemeral staging and permanent main profiles; isolated logical restore; validate release/deployment configuration and rendered manifests; repeat onboarding and demonstrate the capability-extension path. | Local acceptance gate passes; two branch environments can be distinguished and isolated; closing/expiring one removes only its resources; main survives; restore is verified; reproducible release candidate and documented cloud prerequisites exist. | P05. |
| **RDV2-WS-P07** | **Private GCP foundation and release machinery** | Resolve the exact new study project/owner/billing/region and full resource profile; private repository/CI; OpenTofu bootstrap; fixed GKE envelope; Artifact Registry; CI/workload federation; Secret Manager/ESO; Argo CD environment lifecycle and promotion definitions; scoped secrets/networking/quotas; published immutable images; capacity and rollout admission. Bootstrap the platform without claiming application acceptance. | Exact ownership/inventory recorded; rendered and actual resources fit the envelope; only scoped identities exist; release digests and provenance are available; ephemeral/main protections and deployment policies are configured; application release remains gated. | P06 local gate; cloud inputs and reconciled environment/capacity ADRs. |
| **RDV2-WS-P08** | **Remote lifecycle, promotion, and v0.1.0 acceptance** | Exercise a real ephemeral branch environment; validate a main-derived candidate in ephemeral staging; promote the same candidate digests to permanent main/production; demonstrate configurable rollout and failed-rollout recovery; live Vertex; KEDA dispatcher activation; remote browser/MCP E2E; compatible GitOps rollback; isolated restore; automatic preview/staging cleanup; resource/cost inventory and guarded project teardown procedure. | All mandatory local and remote evidence linked; staging→production digests match; supported strategies work; ephemeral resources disappear without harming main; live inference, KEDA, rollback, restore, and repeatable access pass. Only then close/tag v0.1.0. | P07 and the approved candidate/evidence set. |

### 3.1 Phase boundaries

- **Foundation gate:** P01 establishes executable local behavior; it does not claim the business journey is complete.
- **Local acceptance gate:** P06 must pass before study-project creation, paid cloud provisioning, registry publication to GCP, or remote application deployment. External blockers must not stop useful local work.
- **Cloud foundation gate:** P07 establishes the exact private target and delivery machinery. Infrastructure readiness is separate from application acceptance.
- **Release gate:** P08 adds real cloud, live-model, rollout/scaling, recovery, and lifecycle evidence. A deterministic local demo alone cannot close v0.1.0.

## 4. Environment and branch lifecycle

### 4.1 Main is the only permanent environment line

**Owner requirement:** every non-main branch environment is ephemeral; only `main` is permanent.

**Explicit topology default for refinement:** the permanent `main` environment is the study's `production` destination. `staging` is temporary for a release candidate derived from `main`. This preserves a single permanent environment while providing both staging validation and production promotion. This staging lifetime is a roadmap default, not a claim that the owner previously selected it.

Do not create long-lived `develop`, `staging`, or `production` Git branches to represent deployment stages. Environment stage and Git branch are different fields.

| Environment | Purpose and source | Lifetime | Data and promotion behavior |
| --- | --- | --- | --- |
| **Local workspace** | Run the selected main/branch/candidate profile with Compose. | Developer-controlled runtime; it is not an extra permanent cloud environment. | Task-owned volumes and secrets; deterministic model by default; local cleanup follows the selected profile and workspace instructions. |
| **Branch preview** | Validate a trusted non-main branch/PR of the new private repository. | Ephemeral; create/update on selected branch events and remove on merge, PR close, branch deletion, or configured expiry. | Independent synthetic application data and identity/workflow scope; never copy preview data into main. |
| **Staging candidate** | Validate an immutable candidate built from a specific `main` revision. | Ephemeral per candidate; remove after promotion, rejection, or configured expiry. | Fresh controlled synthetic data; promote the approved artifact, not the database. |
| **Main / production** | Hold the last successfully promoted release from `main`. | Permanent across ordinary commits, promotions, preview closure, and TTL sweeps. | Preserve its own application state across compatible releases; deletion requires the explicit study/main lifecycle operation. |

A branch preview's identity is stable across new commits. Derive a safe name with a collision-resistant suffix from repository/ref or PR identity; record the deployed commit separately. Two refs that normalize to the same slug must remain different environments.

A merge may create a different commit from the preview build. Build and verify that main-derived candidate once; staging and production then use those exact digests. Do not assert artifact identity across unrelated rebuilds.

### 4.2 Environment contract

Define a validated, non-secret environment record before wiring multiple environments. At minimum record:

| Concern | Required information |
| --- | --- |
| Identity | Environment ID, kind, immutable ownership record, source repository/ref, source revision, lifecycle state, and runtime target. |
| Release | Release ID, component digests, configuration version, contract/migration/workflow/agent versions. |
| Runtime | Compose project or Kubernetes namespace, service routes, resource profile, deployment-strategy profile, and access selection. |
| Isolation | Application database/user references, issuer/client settings, workflow namespace/queues, outbox/scaler scope, and secret references. |
| Lifecycle | Creation/update event identity, finite expiry policy for ephemeral profiles, teardown state, evidence-retention location, and permanent-main protection. |
| Observability/model | OTel resource identity, collector destination, model mode, budget profile, and permitted live-inference scope. |

`study` remains the infrastructure/resource envelope; it is not a substitute for distinguishing branch, staging, and production. Never derive the cloud target from the CLI's implicit current project.

### 4.3 Isolation requirements

Environment isolation and tenant authorization are separate controls; both are mandatory.

- Application data and credentials are scoped per environment. Migrations/seeds must positively identify their target and leave other environments unchanged.
- Identity must reject a valid token issued for a different environment. A realm per environment is a possible shared-Keycloak design; it is different from a realm per product tenant.
- Workflow namespaces/queues, client authorization, execution identities, signals, outbox leases, and scaler credentials must be scoped consistently. In self-hosted Temporal, namespace naming alone does not enforce access permissions; shared-service authorization must be designed and tested. See the [Temporal namespace documentation](https://docs.temporal.io/namespaces).
- Kubernetes namespaces require accompanying identity, network, and resource controls. Define and verify RBAC, service identities, NetworkPolicy, quotas, and explicit shared-service access according to the [Kubernetes isolation model](https://kubernetes.io/docs/concepts/security/multi-tenancy/).
- Local Compose project names, networks, volumes, secret paths, and initialization records must not collide between branches. Cross-tenant pooled-connection tests remain required within each environment.

The proposed capacity approach is shared platform services with separately scoped application runtimes/data. Final sharing choices require an ADR and isolation evidence. Shared PostgreSQL, Keycloak, Temporal, or telemetry introduces shared failure and maintenance boundaries; a branch preview does not independently validate upgrades to those shared services.

Preserve the existing one-project, one-zonal-cluster, one-fixed-node study envelope unless the owner explicitly changes it. Account for platform services, permanent main, active previews/staging, rollout overlap, storage, and restore capacity. Configure finite concurrency limits and reject or queue requests that do not fit; never expand the node pool silently.

### 4.4 Access and trust

Retain `https://localhost:8443` as the selected private entry. The proposed baseline exposes one selected environment at a time through an explicit access command; other runtimes may still exist privately. Display and check environment ID, runtime target, source revision, and release before accepting evidence.

Environment-specific issuers, registered clients/redirects, protected-resource metadata, trusted JWKS connections, and allowed audiences must be reconciled with ADR-0004. Switching environment must not silently reuse an authenticated context from another environment. Simultaneous browser origins require a separate explicit URL/trust design rather than accidental port reassignment.

### 4.5 Ephemeral teardown is part of the feature

Automatic disposal of owned preview/staging resources is part of the ephemeral-environment requirement. Routine teardown must not ask for a new approval for every branch. Destruction of main, shared infrastructure, the GCP study project, source repositories, or retained evidence is outside that routine lifecycle.

The lifecycle must:

1. Reconcile event identity and ownership; distinguish an update, merge/close/delete, expiry, and intentional reopen.
2. Stop accepting new work for the expiring environment; terminate or drain outstanding work according to a bounded recorded policy, including delayed workflows and model attempts.
3. Export the required sanitized acceptance/audit summary and cleanup inventory to retention outside that environment.
4. Remove only owned ephemeral workloads, credentials, identity/workflow resources, and synthetic data according to the declared inventory and dependency order. Shared persistence may retain bounded engine history under its retention policy; document it and ensure no active workload or credential remains accidentally usable.
5. Verify residual resources and record success or partial failure. Retry idempotently without broadening the target; an orphaned environment must remain visible and actionable.

Main protection uses immutable kind/ownership checks, not only a name prefix. Duplicate close events, stale TTL jobs, and commits arriving after PR closure must not delete main or recreate a closed preview without a valid reopen/create event.

Configure finite TTL/grace/retention values before enabling the lifecycle; do not invent an owner-approved duration. Test expiry and partial cleanup failures. Review Argo finalizers/prune ownership deliberately: [ApplicationSet deletion behavior](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Application-Deletion/) can cascade to managed resources.

## 5. Configurable deployment and promotion

### 5.1 Minimum supported strategy set

**Roadmap implementation default:** support and verify `RollingUpdate` and `Recreate` for eligible HTTP workloads, with versioned configuration per environment and workload. These are native Kubernetes Deployment strategies; see [Kubernetes Deployments](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/).

Configuration must actually affect the rendered deployment and observed rollout. Unsupported modes and incompatible parameters fail validation; they do not silently fall back. Canary and blue-green remain deferred under the current ADR-0009; adding them requires a decision covering controller, traffic routing, capacity, analysis, promotion, and rollback.

| Workload | Required deployment policy |
| --- | --- |
| API and web/entry | Select the supported strategy; validate readiness, replicas, surge/unavailability, termination, timeout, and transient capacity. Demonstrate both strategies on a representative HTTP workload. |
| Temporal worker | Preserve one worker replica per active environment, `maxSurge: 0`, `maxUnavailable: 1`, at most one concurrent activity, graceful replacement, and durable attempt/effect claims. Generic rollout configuration cannot bypass these constraints. |
| Outbox dispatcher | Preserve leases, redelivery safety, and environment ownership during replacement. Compose keeps it available; GKE/KEDA demonstrates 0→1 and return to 0 from the actual backlog. |
| Migrations and stateful tools | Use their dedicated serialization/compatibility procedures. An application rollout strategy does not define database restore or safe tool upgrades. |

With multiple environments, one worker per environment must not multiply the study's permitted live-model concurrency. Keep the study-wide live slot bounded to one. The proposed default enables live Vertex only in the explicitly selected main acceptance path; preview/staging use deterministic inference. Any alternate live path must share the same durable serialization/budget controls.

`Recreate` admits an interruption. A rolling update on constrained capacity does not imply zero downtime. Replica/strategy settings do not replace durable application-level exclusion.

### 5.2 Promotion contract

The permanent path is **main revision → immutable candidate → ephemeral staging acceptance → main/production promotion**. Branch previews provide earlier feedback and are disposed of independently.

Promote a release descriptor containing source revision, immutable API/web/entry/worker/dispatcher digests, migration/schema compatibility, workflow and agent versions, contract versions, environment configuration references, and linked evidence. Configuration and secret references may differ by environment; application images are not rebuilt solely to promote them.

Successful staging acceptance is recorded outside the ephemeral environment. Staging shutdown or TTL expiry alone does not invalidate that completed acceptance or require the environment to remain running; promotion validates the retained descriptor, exact digests, evidence, and applicable promotion-policy conditions. Protect approved candidate artifacts and releases required for rollback from preview/candidate cleanup and registry garbage collection while they remain eligible or retained by policy.

Next public configuration must support this artifact policy. Same-origin relative routes or an explicitly designed safe runtime configuration mechanism must avoid baking environment-specific values into a browser bundle that requires rebuilding for each stage.

Argo CD owns cluster desired state; OpenTofu owns its declared cloud foundation resources. Define ownership for replicas managed by KEDA to avoid competing reconciliation. Product agents receive no authority to promote releases or administer infrastructure.

### 5.3 Rollout and rollback proof

P06 validates configuration and manifests locally. P08 proves actual controller behavior with two identifiable compatible revisions, including an intentionally non-ready candidate. A failed rollout must block promotion, preserve diagnostic evidence, and restore a known-compatible desired state.

Rollback follows Git desired state and Argo synchronization, consistent with ADR-0009 and [Argo CD automated-sync behavior](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/). Verify the restored digest/configuration and an in-flight workflow. An image rollback does not reverse committed data; require compatible migrations and replay-compatible workflow history for the tested release pair.

## 6. OpenTelemetry and operational evidence

OpenTelemetry starts in P01 and expands with each boundary; P05 completes the investigation path. Instrument API, MCP, dispatcher, worker/activities, model/tool calls, and relevant Next runtime boundaries. Carry trace context or explicit span links across asynchronous work together with durable execution/command identifiers.

| Resource/correlation field | Purpose |
| --- | --- |
| `service.name`, `service.namespace`, `service.instance.id` | Component and runtime identity under a documented project convention. |
| `service.version` | Actual deployed component version. |
| `deployment.environment.name` | Standard deployment tier: development for local/branch, staging for candidate validation, production for main. |
| `rdv2.environment.id` | Proposed custom attribute distinguishing individual previews/candidates and main. |
| `rdv2.source.revision`, release/execution/command/attempt IDs | Proposed project correlation fields for source, release, workflow, delivery, and bounded attempts. |

The `rdv2.*` names are project proposals, not standard OTel attributes. Environment tier alone does not establish unique service identity; align resources and queries with the [OTel deployment semantic conventions](https://opentelemetry.io/docs/specs/semconv/resource/deployment-environment/).

Required evidence includes actual logs, metrics, and traces in the configured OTel/LGTM backend; a known journey found in the correct environment/release; and failures that can be diagnosed without secrets or raw sensitive payloads. Bound cardinality and avoid arbitrary branch/execution/tenant identifiers as unrestricted metric labels.

Keep durable audit and usage in PostgreSQL independently of telemetry sampling/availability. Track actor/tenant/environment, decision revision, attempts, provider/model, usage quantities, and price/configuration provenance. Distinguish measured usage, estimates, and reconciled costs. A long approval wait does not require keeping a single span open; stable correlation must survive restarts.

The self-hosted LGTM bundle remains the selected study backend. Instrumentation portability does not turn that backend into a production observability commitment.

## 7. Preserved architectural and protocol baseline

| Area | Required baseline |
| --- | --- |
| Application organization | Go with ports and adapters by capability; one root module initially; explicit constructor wiring; public capability services used by HTTP, MCP, and trusted worker adapters. |
| Web/tooling | pnpm workspaces; Next App Router/React/TypeScript/shadcn/Base UI/Tailwind; Next presentation with Go-owned authorization/persistence. No extra build orchestrator without measured need. |
| HTTP and edge | Canonical OAS 3.0.3, oapi-codegen, openapi-typescript/openapi-fetch, runtime validation, explicit Nginx route priority, bounded requests, and safe errors. Keep standards independent of the backend language. |
| MCP | Released official Go SDK, recorded protocol/client compatibility, real PKCE/discovery/tool interoperability, explicit schema mapping and parity. No human-approval tool for the product agent/MCP automation client. |
| Identity | Keycloak Code + PKCE S256, in-memory browser tokens, exact issuer/audience validation, trusted TLS/JWKS, server-derived membership and resource/action/field authorization. |
| Data | PostgreSQL through pgx/sqlc adapters; ordered goose migrations under a verified database lock; environment-aware inventory and separate tool ownership. |
| Durability | Temporal SDK workflow primitives; I/O in activities; execution/outbox and decision/outbox atomicity; stable identities, leases, and deduplication surviving engine-history expiry. |
| Human decision | Immutable proposal revision; persisted 300-second approval deadline; database arbitration of decision/expiry; accepted-before-deadline decisions remain valid if their signals arrive late; current authority rechecked before effects. |
| Maestro | Versioned allowlist/prompt/definition; model-neutral port; deterministic and live modes; maximum 3 model calls, 3 tool calls, 6 steps, 512 output tokens/call, 4,000 input characters, 30-second model call timeout, and one durable 90-second preparation deadline across retries/restarts. |
| Cloud | New private disposable GCP study; fixed GKE profile; Artifact Registry, GCS, Secret Manager/ESO; scoped CI/workload federation; no service-account key shortcut. |
| Delivery/recovery | GitHub Actions, immutable descriptors, Argo CD, configurable eligible rollouts, compatible rollback, coordinated logical backup/isolated restore, and exact-project teardown guards. |

Before the first business contract is finalized, the applicable ADR must declare its normative HTTP/OAuth/MCP profile, error schema, media types, headers, validation/status behavior, compatibility policy, idempotency semantics, and automated checks. [Standards.REST](https://standards.rest/) is a reference index; verify underlying normative specifications and their current replacements rather than treating every entry as an automatically adopted requirement.

Use [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110) for the HTTP semantics profile and the applicable OAuth/MCP specifications for authentication. Evaluate and record the error-format decision against [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) and security requirements against [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700); do not label these unresolved project choices as historical approvals. Retain [OAS 3.0.3](https://spec.openapis.org/oas/v3.0.3) from the supplied baseline until an explicit ADR changes it. Earlier assistant suggestions of another OAS version do not silently supersede the attached decision.

## 8. Acceptance and traceability

The following are new roadmap-level acceptance IDs. Map them to existing repository acceptance IDs when available; do not replace or fabricate historical IDs.

| Acceptance ID | Required proof | Owning prompts |
| --- | --- | --- |
| **WS-A01** | Reproducible local onboarding, pinned dependencies, production-build web/API images, trusted TLS, live/ready/version, and recovery from database unavailability. | P01, P06 |
| **WS-A02** | Canonical HTTP contract, repeatable Go/TS generation without drift including untracked generated files, standards policy, runtime validation, and package boundaries. | P01–P03 |
| **WS-A03** | Real browser PKCE; invalid token and cross-environment/tenant/action/record/field denials; pooled-connection isolation. | P02, P06, P08 |
| **WS-A04** | Real MCP discovery/authentication/profile agreement/list/call; HTTP/MCP parity; unsafe metadata fallback and self-approval denied. | P03–P06, P08 |
| **WS-A05** | Durable approved/rejected/expired reference journey; one internal effect; duplicate starts/decisions after completion; restart, stale revision, delayed signal, and revocation cases. | P04–P06, P08 |
| **WS-A06** | Durable Maestro reservations and preparation deadline; bounded retries/unknown outcomes; study-wide live limit; deterministic and live evidence separated. | P04–P06, P08 |
| **WS-A07** | Correlated real OTel logs/metrics/traces by environment/release; bounded/redacted telemetry; audit/usage remain available after collector failure or sampling. | P01–P06, P08 |
| **WS-A08** | Stable branch identity; two isolated local previews; cross-environment data/identity/workflow tests; automatic close/expiry cleanup; idempotent partial-failure recovery; permanent main and retained evidence untouched. | P01–P06, P07–P08 |
| **WS-A09** | Ephemeral staging from a main candidate; unchanged application digests promoted to permanent main/production even after staging disposal when policy permits; acceptance evidence and eligible candidate/rollback artifacts survive cleanup and registry GC; production state is preserved. | P06–P08 |
| **WS-A10** | Strategy configuration validation and actual RollingUpdate/Recreate behavior on an eligible workload; worker constraints preserved; failed rollout blocked and compatible GitOps rollback demonstrated. | P06–P08 |
| **WS-A11** | Exact private GCP target, bounded aggregate/transient capacity, scoped secrets/network/identities, live Vertex, and genuine KEDA backlog activation/recovery/return to zero. | P07–P08 |
| **WS-A12** | Coordinated logical backup and isolated restore of the actual environment/tool database inventory; representative records verified; teardown procedure preserves required exports/source/evidence. | P06, P08 |
| **WS-A13** | Documented repeatable capability-extension path, truthful status, ADR updates, version/resource/cost inventory, and complete reproducible owner handoff. | P01–P08 |

Local acceptance requires the local portions of WS-A01–WS-A10, WS-A12, and WS-A13. Kubernetes rollout/KEDA and cloud/live portions remain explicitly pending until remote acceptance. All applicable portions must pass before v0.1.0 closes; no `deferred` entry may conceal a mandatory missing gate.

Owner decision 2026-12-10 (RDV2-WS-P08, 17:08 and 17:12 -03:00): the remote MCP client journey on the cloud environments (the P08 portion of WS-A04; P08-A10 and the MCP parts of P08-A09/A29) is removed from the v0.1.0 scope. WS-A04 stands on its local evidence (P03–P06); in the cloud only the MCP endpoint's unauthenticated challenge and its protected-resource metadata are observed. v0.1.0 therefore claims no remote MCP client journey. Every other P08 gate, FinOps and OpenTelemetry included, stays mandatory.

## 9. Decisions and source gaps to resolve during refinement

The latest owner instructions override conflicting earlier execution sequencing and environment assumptions. This roadmap identifies affected decisions; it does not silently rewrite the supplied ADR history.

| Decision area | Required resolution before dependent work | Affected records |
| --- | --- | --- |
| Environment model and lifecycle | Main/production permanent; branch previews ephemeral; proposed staging-per-candidate; naming, ownership, finite TTL/retention, deletion guards, and supported event/reopen behavior. | New environment/lifecycle ADR; ADR-0001, ADR-0012. |
| Shared services and capacity | Which services are shared, enforced access isolation, aggregate worker/live limits, preview/staging admission, storage and rollout/restore headroom. | ADR-0003, ADR-0006, ADR-0007, ADR-0011. |
| Per-environment identity and access | Issuers/realms/clients/audiences, canonical selected localhost entry, environment switching, internal DNS/JWKS and MCP discovery. | ADR-0004, ADR-0005. |
| Release strategies and promotion | Supported strategy matrix, failure policy, same-digest staging→production promotion, source provenance, workflow/schema compatibility, and reconciler ownership. | ADR-0009 and a new deployment/promotion ADR if needed. |
| Telemetry and accounting | Environment identity and cardinality, shared-backend scope, durable audit/usage, retained cleanup evidence, and live-mode accounting. | ADR-0008, ADR-0011. |
| Database inventory and recovery | Replace the fixed four-database assumption with the actual per-environment/shared-service inventory; define maintenance boundaries and isolated restoration. | ADR-0010. |
| Protocol governance | Preserve selected OAS version; record normative RFC/MCP profile, error/header/media-type policy, schema transformations, contract/version checks, and future-language compatibility. | ADR-0005; contract and version-policy documents. |

Allocate new ADR numbers from the actual repository registry during refinement. Material changes must carry rationale, consequences, affected gates, and supersession links.

The supplied snapshot references documents that were not included in that selection: execution status/evidence, implementation plan, acceptance/traceability, engineering harness/playbooks, version policy, full GCP study profile, and recovery runbook. Search the real checkout before declaring them absent. If they are unavailable, derive only bounded necessary material from known requirements, record the gap, and recover/concretize the cloud/resource/recovery specifications before their respective operations.

## 10. Scope boundaries

The walking skeleton demonstrates extension and operation of the foundation. Full CRM/product features, an App Builder, arbitrary customer-code execution, broad connector coverage, commercial billing, production HA/PITR/SLA, a second-cloud migration, universal MCP-client compatibility, and advanced canary/blue-green traffic management remain outside v0.1.0 unless the owner explicitly changes scope.

Keep the chosen study stack. Do not introduce Redis, Kafka, Dapr, Crossplane, a service mesh, a policy platform, or Kubernetes locally merely to make the architecture appear complete. Add a component only to satisfy a demonstrated requirement and an explicit decision.

The project supports guarded eventual disposal. Ephemeral environment teardown is an operational feature; deleting the permanent main environment or the study project after acceptance is a separate explicit action. Local source, GitHub history, retained reports, and required recovery exports remain available.

## 11. Reference register

### Project sources

The supplied baseline consists of `AGENTS.md`, `PROJECT_INPUTS.md`, the main `README.md`, `docs/architecture/{technology-stack,monorepo,overview,contracts,identity-and-security,maestro-and-workflows}.md`, and ADR-0001 through ADR-0012. The snapshot copies have numeric prefixes; those prefixes are not the intended repository paths.

This roadmap carries forward their selected stack and verification requirements, adds the latest environment/deployment scope, and preserves the owner's local-first sequence. Earlier planning artifacts are supporting history; this document governs the next prompt refinement where their scopes differ.

### Primary technical references

References were reviewed on 2026-12-05. At implementation time, pin released versions and use their matching documentation; these links establish capabilities, not RDV2 verification.

- [Kubernetes deployment strategies](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/).
- [Kubernetes namespace and multi-tenancy controls](https://kubernetes.io/docs/concepts/security/multi-tenancy/).
- [Argo CD automatic synchronization and rollback constraints](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/).
- [ApplicationSet pruning and resource deletion](https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Application-Deletion/).
- [Temporal namespaces and self-hosted authorization](https://docs.temporal.io/namespaces).
- [OpenTelemetry deployment environment semantics](https://opentelemetry.io/docs/specs/semconv/resource/deployment-environment/).
- [OpenAPI 3.0.3](https://spec.openapis.org/oas/v3.0.3).
- [HTTP semantics — RFC 9110](https://www.rfc-editor.org/rfc/rfc9110).
- [HTTP Problem Details — RFC 9457](https://www.rfc-editor.org/rfc/rfc9457).
- [OAuth security BCP — RFC 9700](https://www.rfc-editor.org/rfc/rfc9700).
- [Standards.REST reference index](https://standards.rest/).

**Next action:** refine `RDV2-WS-P01` against this roadmap, the actual checkout, and the reconciled environment/contract decisions when the owner requests it. Do not execute the earlier P01 draft or provision infrastructure from this roadmap alone.
