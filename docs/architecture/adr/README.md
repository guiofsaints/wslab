# Architecture decision register

**Status:** entries 0001-0012 are selected for study implementation. RDV2-WS-P01 (2026-12-05) added dated **Amendment A1** sections that separate selected, implemented and locally verified behavior; original text and rationale are preserved. ADR-0013 is accepted for the foundation with its validation implemented and lifecycle automation planned. These records are not proof of deployed cloud behavior.

**Reading the amendments.** Dated amendments name the delivery increment that introduced them (`RDV2-WS-PNN`) and cite its acceptance gates, status and evidence. Those construction-phase documents (prompts, acceptance matrix, execution status, evidence index, evidence folders) were removed from the active tree when the repository was consolidated into the Walking Skeleton; they stay retrievable from Git history, at the parent of the commit that removed them (`git log --diff-filter=D -1 -- docs/execution/status.md`). The decisions and constraints themselves are unchanged; the current behavior is described in the [architecture](../overview.md), [development](../../engineering/development.md) and [operations](../../operations/README.md) guides.

| ADR | Selected decision |
| --- | --- |
| [ADR-0001](0001-private-disposable-study.md) | Create a new private, disposable owner-only study with guarded destruction. |
| [ADR-0002](0002-monorepo-typescript-and-boundaries.md) | Use Go ports/adapters plus pnpm/Next.js web, explicit capability boundaries and four deployables. |
| [ADR-0003](0003-gcp-runtime-and-managed-boundary.md) | Use fixed single-zone GKE capacity with managed cloud primitives and self-hosted tools. |
| [ADR-0004](0004-local-tls-and-identity.md) | Preserve trusted localhost TLS, canonical OIDC identity, and application authorization. |
| [ADR-0005](0005-shared-api-mcp-contracts.md) | Share authorized use cases across API and actual MCP adapters. |
| [ADR-0006](0006-durable-workflow-and-outbox.md) | Combine Temporal coordination with transactional outbox delivery and boundary-specific deduplication. |
| [ADR-0007](0007-selective-scale-to-zero.md) | Scale only the outbox dispatcher to zero while coordination stays available. |
| [ADR-0008](0008-otel-audit-and-usage.md) | Use development LGTM telemetry and separate durable audit/usage records. |
| [ADR-0009](0009-release-and-gitops.md) | Publish immutable releases and deploy or roll back through Git desired state. |
| [ADR-0010](0010-data-and-recovery.md) | Use one PostgreSQL instance with separate databases and a bounded logical restore exercise. |
| [ADR-0011](0011-bounded-maestro-and-trust.md) | Bound live Vertex execution and preserve independent human approval and trust checks. |
| [ADR-0012](0012-iac-lifecycle-and-portability.md) | Assign resource ownership, guard lifecycle operations, and defer portability claims until tested. |
| [ADR-0013](0013-environment-identity-and-lifecycle.md) | Permanent main plus ephemeral preview/staging, stable environment IDs, a validated non-secret environment record and positive database ownership. |
| [ADR-0014](0014-repository-conventions-and-release-governance.md) | Conventional Commits with required scope and `Refs:` trailer, `<type>/rdv2-ws-pNN-...` branches, Keep a Changelog, one coordinated SemVer product version, linear integration without merge or squash commits (A2: fast-forward keeps SHAs, GitHub rebase merge creates new ones), enforced by commitlint, `make check-conventions` and CI (RDV2-WS-P02). |
| [ADR-0015](0015-cloud-study-target-topology-and-public-access.md) | Applied (RDV2-WS-P07, 2026-12-09): run the cloud study in the existing project `tmp-site` (`791811745515`) as RDV2-owned resources only, with the fixed one-node GKE envelope, a delegated `rdv2.tmp.site` zone and authenticated public HTTPS for the tool UIs (platform Keycloak SSO; A1: user name and password only and no IAP on the Keycloak admin host, by owner decision), keyless CI and workload identity, a durable admission ledger and guarded RDV2-only disposal. |

### P01 amendments (A1, 2026-12-05)

| ADR | Change recorded | Implemented in P01 |
| --- | --- | --- |
| 0001 | Existing `rdv2-lab` repository (renamed `guiofsaints/wslab` on 2026-12-11) replaces "create `rdv2`"; local-first sequence; personal laboratory ownership and later organizational migration; ephemeral disposal vs study deletion | Local entry and CA only; no GCP |
| 0002 | Actual one-module/one-workspace topology, pins, command layer and enforced package boundaries | Yes (local) |
| 0004 | Actual mkcert trust path, single selected environment at the canonical origin, planned per-environment issuer convention | Trust path yes; identity no (P02) |
| 0005 | OAS 3.0.3 kept (owner decision); RFC 9110/9457 profile, generation, runtime validation, reserved routes | Yes for operational endpoints; no MCP |
| 0008 | Initial OTel resources/export/propagation; LGTM and audit/usage remain later | Initialization only |
| 0009 | Promotion path, descriptor and proposed strategies; runtime-only frontend configuration | Validation only; no CI/registry/controller |
| 0010 | Per-environment database inventory replaces "four databases"; migration/readiness ownership; recovery deferred | Migration/readiness yes; recovery no |
| 0012 | Ephemeral vs permanent ownership via ADR-0013; portability seams | Contract only |
| 0003, 0006, 0007, 0011 | Consequence notes (shared capacity, scoped workflow/outbox, KEDA-owned dispatcher scaling, study-wide live limit) | None |

### P02 amendments (A2, 2026-12-06)

| ADR | Change recorded | Implemented in P02 |
| --- | --- | --- |
| 0004 | Per-environment Keycloak (realm `rdv2-<env>`, client `rdv2-web-<env>`, audience `rdv2-api-<env>`), own identity database/role, fixed hostname under `/auth`, entry publishes only realm and resource paths, lazy JWKS over verified TLS, keycloak-js in memory | Yes (local `local-dev` and fresh `local-verify`) |
| 0005 | Contract 0.2.0 (`/api/v1/auth/config`, `/api/v1/me`, `/api/v1/contacts/{contactId}`), `401`/`503`/`400`/`403`/`404` semantics, omitted sensitive field, shared capability facade | Yes (HTTP only; MCP P03) |
| 0009 | A2 repository conventions and release governance (see ADR-0014) | Local and CI validation; remote enforcement blocked (plan/permissions) |

### P04 amendments (2026-12-06)

| ADR | Change recorded | Implemented in P04 |
| --- | --- | --- |
| 0004 | A4: journey actions, MCP optional scopes, web-only human approval, current authority intersected with the recorded ceiling | Yes (local) |
| 0005 | A4: contract 0.3.0 follow-up/execution routes and MCP tools `followups_request`, `executions_get` | Yes (local) |
| 0006 | A2: per-environment Temporal 1.32.2 + PostgreSQL 16.16, leased/fenced outbox, durable deduplication, reconciliation | Yes (local); shared-cloud topology P07/P08 |
| 0008 | A2: durable transition events and attempt reservations, correlation, web span redaction | Foundation only (P05 ledger) |
| 0010 | A2: actual two-server database inventory per environment | Inventory yes; recovery no (local recovery: P06 A3) |
| 0011 | A2: deterministic provider, durable 3/3/6 budgets, fixed 90-second preparation deadline | Yes (mock only) |
| 0013 | A2: workflow/outbox scope implemented; engine ownership markers and isolation limits | Yes (local) |

### P05 amendments (2026-12-07)

| ADR | Change recorded | Implemented in P05 |
| --- | --- | --- |
| 0005 | A5: contract 0.4.0, `GET /api/v1/usage`, `usage:read`, `costPerSuccess`, `vertex` mode label | Yes (HTTP; no MCP usage tool) |
| 0008 | A3: official LGTM bundle, one log route per component, finite labels, durable audit/usage independent of telemetry, three dashboards | Yes (local) |
| 0011 | A3: input/output reservations, append-only usage ledger, single live permit with uncertainty, trusted ToolInvoker, Vertex adapter | Yes (local, mock journey; live Vertex not executed) |

### P06 amendments (2026-12-08)

| ADR | Change recorded | Implemented in P06 |
| --- | --- | --- |
| 0009 | A4: offline preview/staging/main rendering, local candidate (OCI layouts, inventory), staging acceptance and promotion eligibility; local-only images never publication-ready | Yes (local; verified with the genuine main candidate on `e34ea63`) |
| 0010 | A3: coordinated backup at verified writer quiescence (PostgreSQL 18.7 and 16.16), isolated restore check with a restored Temporal server | Yes (local; GCP backups P07+) |
| 0013 | A3: durable local lifecycle ledger and events, kind/runtime-target independence, local defaults, finite admission, access selector, guarded teardown | Yes (local; verified, genuine main realized on `e34ea63`) |

### P07 amendments (2026-12-09, ADR-0015)

ADR-0015 records these changes to earlier decisions; the earlier ADR texts are kept as written and are read through it.

| ADR | Change recorded | Implemented in P07 |
| --- | --- | --- |
| 0001 | The owner's existing project `tmp-site` replaces a new dedicated `rdv2` project; disposal removes RDV2-owned resources, never the project, billing or the parent domain | Applied in `tmp-site`; target lock and guards on every command; `destroy-plan` passes its policy, `destroy-study` not run |
| 0003 | Envelope unchanged; public tool access through one external Gateway, certificate map and Cloud Armor policy | Applied (one node `e2-standard-8`, one edge address) |
| 0004 | Cloud tool identity: platform Keycloak realm `rdv2-ops` (groups; password-only login and a public admin host since ADR-0015 A1), Argo CD/Grafana/Temporal UI by OIDC; the local localhost profile is kept | Applied; IAP on the admin host is off by owner decision |
| 0009 | Keyless main-only candidate publication (immutable `main-<sha12>`, SBOM and provenance, registry read-back); promotion stays P08 | Workflow; first run after integration |
| 0012 | OpenTofu owns cloud primitives, Argo CD owns Kubernetes desired state, ESO owns secret values, Cloud DNS child zone owned by OpenTofu; review policies for apply and destroy | Code and tests |
| 0013 | Cloud admission: durable ledger object with generation preconditions; one preview and one staging slot beside main and restore | Code and tests; ledger object readable at generation 0, no reservation yet |

**Numbering:** ADR-0013 took the next free number and stays as is. **Provenance correction (2026-12-05, owner review of `4ade523`):** the claim that ADRs 0013-0016 (API governance), `docs/architecture/api-governance.md` and an OpenAPI 3.1.2 profile are required has no source in this repository, in the owner documents imported as baseline `29afc61`, or in the RDV2-WS-P01 prompt, which assigns API governance to ADR-0005 and the contract documents. It first entered the repository in new text of `6458c5b`, attributed to agent "project instructions" kept outside the repository. It is not an open owner question. This ADR keeps its number; nothing is renumbered and no placeholder is created. If an authentic external source appears, its decisions are reconciled through a new ADR at that time.

## Why earlier defaults changed

The later owner-only, disposable scope supersedes the broader production-oriented managed-PostgreSQL preference for this delivery. It also replaces separately operated production telemetry backends with development LGTM, and public Gateway API/Envoy/certificate-management defaults with the private trusted-TLS entry. These reductions retain required behavior while accepting downtime and limited recovery; they do not recommend the study topology for customers.

Dapr and Crossplane remain deferred implementation alternatives, not unmet business requirements. Temporal covers the selected durable workflow; explicit bootstrap/OpenTofu covers the selected infrastructure. Revisit those tools only when a documented need justifies them.

Record subsequent changes in an ADR with rationale, consequences, affected gates, and supersession links. Preserve this decision history and update the [study profile](../../platform/gcp-study-profile.md) and traceability consistently.
