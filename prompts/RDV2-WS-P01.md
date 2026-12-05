# RDV2-WS-P01 — Executable Local Foundation and Environment Contract

| Field | Value |
| --- | --- |
| Prompt ID | `RDV2-WS-P01` |
| Revision | `1.0` |
| Prepared | 2026-12-05 · America/Sao_Paulo |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Status | Refined execution specification; implementation and acceptance remain unverified |
| Milestone | Local foundation for the `v0.1.0` walking skeleton |
| Repository | <https://github.com/guiofsaints/rdv2-lab> |
| Go module | `github.com/guiofsaints/rdv2-lab` |
| Intended location | `prompts/RDV2-WS-P01.md` in the actual checkout |
| Runtime for this increment | Local Docker Compose |
| Next prompt | `RDV2-WS-P02`, only after the owner reviews the P01 report |

## 1. Assignment and working agreement

Act as the lead/principal engineer responsible for recovering context, making bounded architectural decisions, implementing, verifying, and explaining this increment. Execute P01 in the local checkout of the repository above. Deliver a reproducible technical foundation that future engineers and agents can extend.

This repository is the owner's laboratory for a proposal intended eventually to move to RD Station's GitHub organization and infrastructure/provider arrangements. It is not an RD Station production repository or an authorization to access corporate resources. Keep the logical product name `rdv2` distinct from the current repository name `rdv2-lab`, personal owner, registry location, cloud project, and credentials. GCP remains the first later study target in the roadmap; the future corporate target and migration timing are not selected here.

Write code, comments, technical documentation, and prompts in English. Write owner-facing conversation, assessments, and report artifacts in pt-BR. Preserve original commands, identifiers, and raw sanitized evidence. Apply these rules to delegated work.

Use the project's Guided Engineering loop: recover context → state assumptions and decisions → plan with checks → implement the bounded increment → verify and correct → report with evidence. This is the project's working convention, not an external certification.

Before changing files, provide a short pt-BR assessment of observed facts, assumptions, meaningful trade-offs, and the plan. Do not request confirmation for reversible work already authorized by this prompt. When an ambiguity changes an architectural requirement, authority, target, data ownership, or destructive behavior, stop that dependent action and ask a specific question. Continue independent useful work.

Apply these implementation rules throughout:

- Keep the smallest implementation that satisfies the acceptance criteria. Do not create speculative abstractions, unused services, empty capability layers, or configuration unrelated to a stated need.
- Preserve user changes and existing conventions. Every changed line must support P01 or reconcile a directly affected contract.
- Fix introduced errors and warnings; inspect real command output. Do not hide failures with ignored exit codes, blanket suppressions, insecure options, or fake evidence.
- For important behavior, define the expected observable result first. Use focused tests for the concrete risk; avoid tests that merely repeat generated code or trivial implementation details.
- Keep one writer for shared contracts, dependency lockfiles, version records, and shared configuration. Parallelize independent research, reviews, or non-overlapping implementation after their dependencies are settled.
- Finish mandatory verification and documentation, then stop optional expansion. Do not start P02 automatically.

## 2. Target, authority, and verified starting context

### 2.1 Repository identity

Use the existing repository, not a new repository named `rdv2`:

- HTTPS clone URL: `https://github.com/guiofsaints/rdv2-lab.git`.
- Expected owner/name: `guiofsaints/rdv2-lab`.
- GitHub repository ID observed during refinement: `1485075807`.
- Metadata observed on 2026-12-05: private, default branch configured as `main`, repository size zero.
- The contents API returned `404` with the explicit message `This repository is empty.` This is an empty-repository observation, not evidence of an authentication failure.

Revalidate these facts at execution time. A configured default branch does not prove that `refs/heads/main` or a first commit exists. An empty clone and an unborn `HEAD` are supported bootstrap states. Do not require a commit-based worktree, a successful `git rev-parse HEAD`, or a clean pre-existing working tree to begin.

Use the local checkout already provided by the owner. If cloning is necessary, use an unoccupied destination and the exact remote above. Verify remote identity before writes. Never overwrite an unrelated directory or rewrite a mismatched `origin` silently. An SSH remote resolving to the same repository is equivalent. Local checkout location is discovered, not hard-coded to the machine used to author this prompt.

The actual repository module path is the path in the metadata table. Future transfer to RD Station may require changing that module path and imports. Document that migration consequence; do not claim that transferring a repository or changing a cloud provider requires no work.

### 2.2 Scope of authorization

This increment authorizes local implementation, local builds, controlled fault tests against task-owned synthetic resources, and necessary documentation updates. Remote publication is not required for P01. Do not create another GitHub repository, publish images, provision GCP, change corporate resources, or deploy remote workloads under this prompt.

The owner’s latest instructions and the local-first ROADMAP sequence supersede older instructions to parallelize cloud setup with application implementation. P06 local acceptance is still required before P07 cloud setup. Do not request billing, organization, project, registry, or live-model credentials as prerequisites for P01.

Local stop/start operations must preserve data by default. Follow applicable workspace instructions for destructive cleanup. Future automatic teardown of owned ephemeral environments is an authorized lifecycle feature to implement in P06; it must not acquire a new human approval requirement for every close/expiry event. Main, shared infrastructure, the study project, source history, and retained evidence remain outside routine ephemeral deletion.

## 3. Recover context before implementation

### 3.1 Read order

1. Applicable `AGENTS.md` files, then `docs/execution/status.md` if present.
2. `ROADMAP.md`, the active P01 entry in `docs/delivery/implementation-plan.md`, existing acceptance/traceability, and previous P01 evidence if any.
3. `README.md`, `PROJECT_INPUTS.md`, architecture documents, ADR register, and relevant ADRs listed in §14.
4. The actual Makefile, `docs/engineering/agent-harness.md`, skill catalog, version policy, source tree, lockfiles, Docker configuration, and generated outputs if present.
5. Relevant installed skill Markdown files located through the repository's catalog or lock metadata. Skills support this prompt; they do not expand its scope or override the owner.

Use `rg --files` and targeted reads before assuming files are absent. Inspect Git status, current branch/ref, remotes, existing processes, and the selected Docker context without printing secrets. Record the starting changes so they remain distinguishable from P01 work.

### 3.2 Known source limitations

The supplied source snapshot contains architectural specifications and the roadmap, not an implemented codebase. The attachment named `README.md` is the **architecture decision register** (`20-README.md` in the snapshot); it is not the repository's root README. Do not copy it to the repository root as an onboarding guide.

The root README, `PROJECT_INPUTS.md`, execution status/evidence index, implementation plan, acceptance/traceability, engineering harness/playbooks, version policy, full GCP study profile, and recovery runbook were referenced but not supplied in this snapshot. Search the real checkout and available project sources first. If they remain absent:

- Record the gap and the sources actually read.
- Create only the minimal P01 onboarding, execution tracking, command, and decision material needed from known requirements.
- Do not fabricate historical requirement IDs, an earlier implementation, approved budgets, a cloud project ID, or a recovery procedure.
- Keep missing cloud/resource/recovery details assigned to their later gates; they do not block useful local foundation work.

`skills-lock.json` records skill origins and commits. It does not prove the associated Markdown files are available locally. Do not install every listed skill or change the lock solely to execute this increment.

### 3.3 Preflight output

Record a compact pt-BR context assessment containing:

| Area | Required observation |
| --- | --- |
| Repository | Exact target/remote, local path, branch/ref, commit if present, dirty/unborn state, existing user changes |
| Runtime | OS/architecture, shell, Docker context/daemon, Compose capabilities, available local resources, port `8443` ownership |
| Toolchains | Actual versions or missing prerequisites; installation path selected for reproducible tooling |
| Trust | Where the owner browser and automated browser run; relevant trust stores, including Windows/WSL boundaries when applicable |
| Sources | Documents found/missing, existing decisions, scope conflicts, source-to-checkout mapping |
| Plan | Small steps with their checks, evidence paths, affected ADRs, concrete blockers if any |

Do not claim Linux, macOS, WSL2, or Windows-browser support without exercising that path. Document supported prerequisites and the path actually verified.

## 4. Outcome, boundaries, and verification plan

### 4.1 Implement and verify now

- One root Go module and pnpm workspaces, with exact released dependency/tool/image selections and lockfiles.
- A Go API using `net/http` and chi, a Next App Router application, a small shared UI package, and a generated TypeScript API client.
- Real PostgreSQL storage, ordered goose migrations with a database lock, and schema-aware application readiness.
- Separate production-runtime images for API, Next standalone, and Nginx, orchestrated locally by Compose.
- Trusted local HTTPS at `https://localhost:8443`, a real browser-to-Go request through Nginx, and visible runtime/environment/release identity.
- Minimal canonical OpenAPI 3.0.3 contracts, deterministic Go/TypeScript generation, and checks for all generated outputs.
- OTel initialization and a small real export/propagation proof, with structured application logs and bounded shutdown.
- A validated environment contract, main/preview/staging lifecycle specification, and a proposed deployment configuration with local validation.
- Discoverable commands, affected ADR decisions, sanitized evidence, and a pt-BR execution report.

### 4.2 Keep later work at its owning prompt

| Later work | Owner |
| --- | --- |
| Keycloak, Code + PKCE, tenant/action/record/field authorization, first contact capability | P02 |
| Real MCP server/client, discovery, protocol negotiation and HTTP/MCP parity | P03 |
| Temporal, worker, dispatcher, outbox, human decisions and durable reference journey | P04 |
| Complete LGTM ingestion/investigation, durable audit/usage and bounded Maestro behavior | P05 |
| Two running previews, full isolation, lifecycle reconciliation/expiry/teardown, restore, deployment manifests and complete local acceptance | P06 |
| Cloud foundation, remote CI/release machinery, registry publication, GCP and GitOps | P07 |
| Remote lifecycle, live inference, actual rollout/promotion/rollback, KEDA and final v0.1.0 acceptance | P08 |

Do not implement business endpoints, authentication stubs that grant access, fake MCP responses, unused SDKs, a product agent, or a lifecycle controller to make the repository look complete. Do not add Kubernetes locally, Turborepo/Nx, a generic plugin framework, a universal OAS-to-MCP converter, another database, Redis, Kafka, Dapr, Crossplane, or a service mesh.

### 4.3 Dependency-ordered plan

Adapt this plan to existing verified work without renumbering the prompt:

1. Recover the baseline and record bounded decisions → verify source/target inventory and explicit scope/ADR reconciliation.
2. Pin toolchains and establish module/workspaces → verify frozen installation and native language checks.
3. Implement environment/release contracts and minimal HTTP schemas → verify valid/invalid fixtures and repeatable generation.
4. Implement PostgreSQL, serialized migrations, API and web shell → verify live/ready/version, migration behavior and production builds.
5. Wire Compose, Nginx, trust and OTel → verify real HTTPS/browser requests, assets, resource identity and actual telemetry export.
6. Run the P01 acceptance matrix, fix failures, update documentation and hand off → verify each mandatory result has reproducible evidence.

## 5. Dependency and repository foundation

### 5.1 Version selection

Resolve versions during execution preflight using released upstream artifacts and their matching documentation. This prompt intentionally does not invent an untested package compatibility matrix. Prefer a supported compatible release line over automatically selecting the newest major.

Record selected and observed versions in `config/versions.lock.yaml` and the existing version-policy location, or a minimal replacement if absent. Include the selection date, authoritative release/documentation URL, compatibility constraints, image architecture/digest where applicable, and observed build/check result.

Cover only P01 dependencies: Go; Node; pnpm; Next/React/TypeScript; Tailwind/shadcn/Base UI; chi; pgx/sqlc/goose; oapi-codegen and its runtime/validation dependencies; openapi-typescript/openapi-fetch; OTel Go/Node components; PostgreSQL/Nginx/Collector/base images; Compose/mkcert; and the check/browser tools actually used. Record later SDKs as future selection work instead of installing them prematurely.

Requirements:

- Exactly one root `go.mod`/`go.sum`. No nested application modules or `go.work` for this increment.
- Exactly one pnpm workspace lockfile. Set an exact `packageManager` version and use `workspace:*` for local JS/TS package dependencies.
- Pin direct dependencies and code generators. Pin externally pulled build/runtime images to immutable digests. For application images built locally, use a unique build reference and verify the actual local image/config identity used by Compose; do not require a registry manifest digest before publication. Do not leave `latest`, floating generator downloads, or pre-release scaffolds in the reproducible path.
- Check the effective Go toolchain. A `go` directive specifies a minimum and a `toolchain` directive is not, by itself, universal exact-version enforcement. Align the actual toolchain and container build with the version record.
- Resolve Next/React, OTel peer dependencies, UI primitives, generated Go code/runtime, Go linters, and PostgreSQL driver/tool compatibility as a set. Inspect installation/build warnings before accepting it.
- Bootstrap may create/update lockfiles once. Subsequent acceptance uses frozen/read-only installation and must not silently rewrite them.
- Match examples to the selected release. `latest` documentation and a repository's default branch are discovery references, not permission to use unreleased APIs.

Here reproducibility means fixed declared inputs, repeatable generation/build/start behavior, and recorded output identity. Bit-for-bit identical OCI layers across rebuilds are not an additional P01 gate. Repeat a build only to resolve a concrete compatibility/reproducibility risk or verify the documented onboarding path.

### 5.2 Minimal structure

Preserve an existing equivalent layout. Otherwise create only paths used by P01:

| Path | Responsibility |
| --- | --- |
| `go.mod`, `go.sum` | Root Go module |
| `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml` | JS/TS workspace and locked dependencies |
| `Makefile`, `ops/` | Thin commands over Go, pnpm and Compose; no custom build platform |
| `apps/api/`, `apps/api/internal/httpgen/` | API composition/adapters and generated wire contracts |
| `apps/web/` | Next App Router shell and standalone runtime image |
| `packages/api-client/`, `packages/ui/` | Generated API types/client and the few shared UI components used |
| `internal/platform/database/`, `internal/platform/telemetry/` | Database and telemetry wiring actually required |
| `database/migrations/` | Ordered SQL migrations; no customer/tenant seeds yet |
| `contracts/http/openapi.yaml` | Canonical operational HTTP contract |
| `platform/local/`, `platform/entry/` | Compose, collector fixture, Nginx and local adaptation |
| `config/environments/`, `config/versions.lock.yaml` | Validated non-secret environment/configuration and version inputs |
| `releases/` | Small versioned release-descriptor contract/example; observed local build identity in evidence |
| `tests/integration/`, `tests/e2e/` | Focused database/contract/browser acceptance |
| `docs/`, `prompts/`, `artifacts/evidence/` | Decisions, instructions, prompt and sanitized results |
| `artifacts/private/` | Ignored local credentials, certificates/keys and private diagnostics |

Do not create empty worker, dispatcher, Maestro, identity, or customer-service implementations. Retain their documented future boundaries. Use manual constructors; avoid a DI container or generic repository layer. Generated SQL/HTTP types stay in adapters. Next has no database credentials or competing backend authorization path.

## 6. Environment and release contract

### 6.1 Lifecycle decisions

Record the following distinctions explicitly in a lifecycle ADR:

| Profile | Source and identity | Lifetime and state |
| --- | --- | --- |
| Branch preview | A trusted non-main ref/PR in this repository; stable identity across commits | Ephemeral; planned close/merge/delete/expiry handling; independent synthetic data |
| Staging candidate | An immutable candidate built from a specific main revision | Ephemeral per candidate; disposed after promotion/rejection/expiry; evidence and eligible artifacts retained externally |
| Main / production | Last successfully promoted main-derived candidate | The only permanent environment line; state persists across compatible releases |
| Local workspace | Compose realization of a selected profile | Developer-controlled runtime, explicitly labeled local; not an additional permanent cloud environment |

Main permanence is an owner requirement. Staging-per-candidate is the explicit ROADMAP default adopted for this refinement, not a historical owner decision. Do not create permanent `develop`, `staging`, or `production` branches.

The word `production` refers to the laboratory's final promotion destination. It does not imply corporate production, customers, HA, an SLA, public access, or approval for a larger resource envelope.

### 6.2 Validated record

Implement one small parser/validator and a versioned non-secret environment schema, using existing repository tooling where available. It must consume the record used by startup and metadata; a documentation-only file disconnected from runtime is insufficient. Keep examples for main, preview, and staging. Use typed records/schema validation, not a generic provisioning framework.

Distinguish proposed templates/validation fixtures from materialized executable records. A fresh repository has no main commit or immutable staging candidate yet. Validate the proposed staging/release shape with explicitly pending references; do not fabricate a SHA/digest or treat a template as a runnable/promotable candidate. The actual local P01 record must use observed runtime/build identity.

At minimum distinguish:

| Concern | Required fields or semantics |
| --- | --- |
| Identity | Schema version, environment ID/kind, immutable owner/repository key, source ref, source revision separately, runtime target |
| Release | Release/build identity, component identity references, config version, contract version, expected schema/migration version |
| Runtime | Explicit Compose project name, selected entry, routes, resource/deployment-profile references; future namespace as planned data |
| Isolation | Application database and principal references, secret references; planned identity/workflow/outbox scopes with explicit implementation status |
| Lifecycle | State, create/update event identity, finite expiry/grace policy for ephemeral examples, main protection, retained-evidence location |
| Observability/model | Service resource identity, OTLP destination reference, model mode/status; P01 performs no inference |

Keep unsupported future parts absent or explicitly `not_implemented`/`not_applicable` under the schema. Never populate fake model/workflow versions, credentials, registry digests, or cloud IDs to satisfy required fields. Preserve existing identifiers where their semantics already fit; normalize status vocabulary in the ADR if needed.

Define concrete, finite TTL/grace/retention values in the examples as **proposed laboratory defaults**, with rationale. They are fixtures for future lifecycle configuration, not an active scheduler or an owner-approved cost policy. P06 must finalize/enable them before automated creation or disposal. Main has no ordinary expiry and cannot be selected by an ephemeral deletion policy.

Separate committed templates from generated runtime records. Materialize instance timestamps/event IDs only when appropriate; rerunning `up` must not silently create a new identity or reset lifecycle timestamps.

### 6.3 Identity and isolation invariants

- Derive preview names from stable repository/ref or PR identity, with a safe bounded slug plus collision-resistant suffix. Do not include the latest commit SHA in the stable environment ID. Record that SHA separately.
- Distinguish refs that normalize to the same slug. Validate names before using them as Compose, database, filesystem, or future namespace identifiers. Never interpolate untrusted ref text into shell/SQL code.
- Scope Compose projects, networks, volumes, secret directories and initialization records. Avoid global `container_name` and globally named volumes that force collisions.
- Before migrations on an initialized database, positively match the selected environment, database and ownership record. A database belonging to another environment must fail target validation. For first bootstrap only, verify that the database is new, empty and created by this task for the selected environment; initialize its ownership once under the migration/initialization lock before permitting application readiness. Do not require the ownership table to predate its creating migration. A pre-existing database with missing/mismatched ownership must not be silently adopted, and a new config file must not overwrite the immutable record.
- Main protection relies on recorded kind and ownership as well as identity; a name prefix alone is insufficient.
- Document duplicate events, stale expiry, closed-ref updates, reopen, partial cleanup retries and retention behavior for P06. Implement only the P01 validation/naming checks, not the controller.
- Keep the canonical selected entry `https://localhost:8443`. P01 runs one selected environment at that origin. Multiple concurrent runtimes/access switching are P06 acceptance, not an excuse to introduce accidental new origins now.

In the future-isolation proposal, distinguish environment scope from product tenancy. A per-environment Keycloak realm/client/audience convention must reject foreign-environment tokens later; it is not a realm per customer tenant. Workflow namespaces/queues and credentials must also be environment scoped, and namespace names alone are not access control. P01 records these decisions without starting Keycloak or Temporal.

Replace the old assumption of exactly four databases with a versioned inventory by actual environment and shared service. P01 creates only its needed application database and accounts. Shared Keycloak/Temporal/telemetry topology, aggregate capacity and full recovery remain later decisions/gates. Preserve the fixed cloud study envelope and the study-wide live-model limit of one; adding environments must not silently multiply paid concurrency.

### 6.4 Release and runtime metadata

Separate environment identity, source identity, build identity and deployed configuration. `/version`, the web status screen, logs/OTel resources and evidence must agree on the non-sensitive fields they expose.

Expose at least `environmentId`, `environmentKind`, `runtimeTarget`, `releaseId`, `sourceRevision`, `sourceState`, `configVersion`, `contractVersion`, and `schemaVersion` using documented camelCase wire names. Expose only component identity data actually known. The schema must define absent revision behavior for an unborn repository.

In `/version`, `schemaVersion` means the database schema version/compatibility expected by the running build, not a claim about the currently connected database. Readiness and its evidence separately report/check the observed schema state after an actual query. Distinguish both from the environment-record format version. This keeps `/version` truthful and available during database failure.

For a dirty or unborn source tree, record a reproducible content identity and a manifest of included source inputs in build evidence; exclude secrets, `.git`, dependencies, caches, outputs and evidence itself. A commit SHA alone does not identify uncommitted code. Do not fabricate a clean commit, a successful Git tag, or a registry digest. Distinguish local Docker image/config IDs from published manifest digests; keep unavailable fields explicitly unavailable.

Release metadata may include source-derived build information, but environment-specific values must be supplied at runtime. Fetch the current status from the Go API through same-origin relative paths. Do not bake environment identity, issuer, API origin or deployment configuration into `NEXT_PUBLIC_*` variables that force a rebuild for promotion.

Record the later promotion contract: main revision → build once → immutable candidate → ephemeral staging acceptance → permanent main/production. Promote unchanged application digests; configuration/secret references may differ. Do not promote databases. Retained acceptance and eligible candidate/rollback artifacts survive staging disposal. P01 validates the descriptor shape and local runtime identity, not actual promotion or registry retention.

### 6.5 Future organizational/provider migration

Keep repository/organization IDs, registry addresses, cloud project/region and credential references in deployment inputs and documentation. Do not spread `guiofsaints` or a future RD Station account through domain code, URLs, schemas or hard-coded credentials. The Go import path is the deliberate current repository binding.

Use the selected portability seams: Go application/ports/adapters, HTTP contracts, PostgreSQL, OIDC, OCI images and OTLP. Record provider-specific ownership and configuration at the boundary. Do not add a multi-provider IaC framework, alternate cloud implementation, transfer automation or corporate account integrations in P01. Actual organizational/provider migration and its evidence are later work.

## 7. Proposed deployment configuration

Create a small versioned proposal and validation fixtures for per-environment/per-workload deployment policy. Label it **proposed Kubernetes deployment behavior, not executed locally**. Compose startup/restart is not proof of Kubernetes rollout behavior.

| Workload | Required policy |
| --- | --- |
| API and web/entry | Select `RollingUpdate` or `Recreate`; declare replicas, readiness, termination, progress deadline and transient capacity assumptions |
| RollingUpdate | Validate `maxSurge`/`maxUnavailable` and reject an ineffective zero/zero combination; capacity headroom must be considered later |
| Recreate | Reject incompatible rolling-update fields; acknowledge its interruption |
| Future Temporal worker | One replica per active environment, `maxSurge: 0`, `maxUnavailable: 1`, at most one concurrent activity, graceful replacement and durable claims |
| Future dispatcher | Preserve leases, redelivery and environment ownership; local Compose available continuously; GKE/KEDA later proves backlog activation and return to zero |
| Migrations/stateful tools | Dedicated serialization and compatibility procedures, not a generic HTTP rollout setting |

Validate the supported names and relevant incompatible combinations with focused fixtures. Unknown modes fail explicitly; no fallback to a different strategy. Canary and blue-green remain out of scope. Keep worker restrictions visible in the schema/proposal so a generic strategy setting cannot override them later.

P06 owns manifest rendering and complete release/configuration validation. P08 owns actual controller behavior, failed rollout, same-digest promotion and compatible GitOps rollback. Do not produce an entire Helm/Kustomize/OpenTofu/GitHub Actions system in P01 merely to validate these fields.

## 8. Minimal HTTP contract, Go API and PostgreSQL

### 8.1 Contract and standards policy

Keep `contracts/http/openapi.yaml` at **OpenAPI 3.0.3**. Define only implemented operational endpoints and reusable response schemas. Do not publish unimplemented business operations in the executable P01 contract.

Use oapi-codegen for Go wire DTOs and strict chi interfaces in `apps/api/internal/httpgen/`. Use openapi-typescript and openapi-fetch in `packages/api-client/`. Application/domain types remain separate from generated transport types; P01 does not need an artificial business domain.

Record the P01 HTTP profile in ADR-0005 or its explicitly linked successor:

- HTTP semantics follow RFC 9110; Standards.REST is a reference index, not a blanket adoption of every listed draft or historical RFC.
- Use JSON success responses. Proposed error default: RFC 9457 Problem Details with `application/problem+json`, safe stable error codes and no internal exception/SQL/credential details. Record adoption and rationale; preserve an existing approved equivalent unless an actual conflict requires owner input.
- Declare response status/media types, cache behavior, supported methods, applicable request limits and validation behavior. Unknown reserved routes return a deliberate JSON error; unsupported methods use the documented `405`/`Allow` behavior. Apply `Cache-Control: no-store` to dynamic operational metadata/readiness.
- Add explicit runtime request validation appropriate to the minimal surface. Strict generated handlers and TS types are not complete request validation. Do not add body schemas or future authentication plumbing just to exercise a validator.
- Preserve the later business status/idempotency/authorization rules in the specifications; do not implement them here. RFC 9700/OAuth/MCP profile completion belongs to P02/P03 before their dependent contracts are finalized.

Create one reproducible generation command. Run Go, TS and any sqlc generation from pinned inputs/tools. Never edit generated files manually. Verify two runs have identical output sets and contents, including additions, deletions and untracked generated files. A plain `git diff --exit-code` is insufficient. Compare a declared output manifest and file contents against isolated regeneration, or use an equivalent complete comparison. In an unborn checkout, intended new generated files may all be untracked; that fact alone is not drift and does not require a commit. Unexpected, missing or modified outputs must still fail the check. Compare only declared task outputs; never clean or reset user changes to make the check pass.

### 8.2 Minimal operational surface

| Route | Required behavior |
| --- | --- |
| `GET /health/live` | `200` while the process can answer; independent of database and collector availability |
| `GET /health/ready` | `200` only when the application database, target ownership and required schema are usable; otherwise bounded safe `503` |
| `GET /version` | Runtime environment/source/release/config identity; independent of DB availability, with truthful missing-value semantics |

Health/version are deliberately unauthenticated operational endpoints behind the private loopback entry. They expose no user data, secrets, connection strings, or privileged configuration. This exception must not create an unauthenticated business route.

Add explicit HTTP/server/query timeouts and graceful shutdown. Do not run migrations implicitly in every API process. A validly configured API must remain diagnosable while DB/schema readiness is false; invalid configuration should fail startup with a useful sanitized error.

### 8.3 Real persistence and migrations

Use PostgreSQL, pgx/pgxpool and sqlc-generated queries where SQL access is implemented. Keep generated rows inside the database adapter. Use a minimal useful migration, such as a foundation metadata/ownership table in the existing runtime schema convention, sufficient to prove expected schema and environment ownership. On the verified fresh-database path in §6.3, create the required schema and initialize ownership once with serialized, idempotent handling; a partial initialization must remain unready and safely recoverable. Subsequent runs validate ownership before changing the schema. Do not create the customer-service product schema early.

Separate bootstrap/migration privileges from the API runtime principal. The API must use its actual least-privileged application credentials for readiness. Secret values live only in ignored local inputs or supported secret mounts; committed examples contain references/placeholders.

Use a dedicated goose runner with an explicit PostgreSQL lock for the entire migration operation. Verify the selected release's mechanism; `Provider` with `WithSessionLocker` and the PostgreSQL session locker is one supported path. Goose does not acquire that lock by default. Keep the lock tied to the proper session; define bounded acquisition/cancellation behavior. One Compose job or `parallelism: 1` alone is not a cross-process lock.

Readiness must execute a real bounded SQL operation using the API's credentials, inspect the required migrated objects and expected compatible schema state, and match the selected environment ownership. `pg_isready`, an open TCP port, pool creation, or `SELECT 1` alone cannot satisfy this gate.

Prove fresh initialization, no-op migration rerun, lock behavior under overlapping runners, and readiness failure for absent/incompatible schema or an incorrect environment target. Preserve migrations and ownership across stop/start. Use a separate task-owned synthetic test database for incompatible-schema/failing-migration cases; do not alter another environment or destroy the working data merely to produce a negative test.

## 9. Web, Compose, Nginx and local trust

### 9.1 Small real web slice

Build an App Router status page using React/TypeScript, Tailwind and the minimal shadcn/Base UI components in `packages/ui`. Show loading, ready, degraded/unreachable states and an accessible refresh action. Display current environment, runtime target, source state/revision and release/configuration information from the API; no hard-coded success panel.

A Client Component must use `packages/api-client` to call the Go endpoints through same-origin HTTPS. A server-only fetch or mock intercept is not browser-to-API evidence. Keep database access, business logic and future authorization out of Next. Do not add Auth.js, a BFF, authenticated SSR or Server Actions.

Use a production standalone image. Verify monorepo tracing includes the workspace packages and copy required `public` and `.next/static` assets into their actual generated locations. Verify the runtime entrypoint path from the built output. Keep secrets and local CA material out of the build context and image layers. Do not accept `next dev` or source bind mounts as the production-build gate.

The standard shadcn monorepo scaffold can introduce Turborepo. Inspect scaffold output and use a minimal manual/workspace setup or remove only tooling introduced by this task that conflicts with the chosen baseline.

### 9.2 Compose behavior

Use the selected explicit Compose project name. Pin images and keep application/API/database/collector ports private on the Compose network. Publish only the selected Nginx entry as `127.0.0.1:8443`; do not expose backend or database host ports merely for tests. Run integration diagnostics on the private network when possible.

Use healthchecks and a bounded startup sequence: database accepting connections → successful serialized migration → application readiness → trusted edge/browser smoke. `depends_on` ordering alone is not readiness. If using `up --wait`, verify the installed Compose behavior for one-shot services and real healthchecks; handle the migration runner explicitly when needed.

Provide production image builds with non-root application/entry processes and correct signal handling. Repeated startup must be idempotent. Stop/restart must preserve application data and environment identity. Detect an occupied canonical port and identify ownership; never terminate an unrelated listener or silently switch ports.

### 9.3 Edge routes

Keep Nginx separate from the Next process/image. Implement exact/prefix route matching deliberately, not merely visual ordering of config blocks:

- `/health/live`, `/health/ready`, `/version` and future `/api` paths route to Go.
- `/mcp`, `/auth` and `/.well-known/` stay reserved for their future adapters/discovery. Until implemented, return a bounded deliberate non-success response, not fake metadata and not Next HTML.
- Ordinary web/static routes reach Next.

Cover `/api` and `/api/`, `/mcp` and its reserved boundary, health/version method behavior, and unknown well-known requests. Avoid upstream references to absent Keycloak/MCP services that prevent Nginx from starting. Overwrite client-supplied forwarded headers used for routing/trust. Preserve the future streaming requirement without implementing a fake streaming endpoint.

### 9.4 Trusted TLS

Use a project-local mkcert CA and the required leaf SANs: `localhost`, required loopback names/addresses, and the actual configured internal entry alias. Preserve/reconcile the baseline internal name `rdv2-entry.rdv2.svc.cluster.local` as a local alias when used; future namespace-specific cloud names belong to the environment contract.

Keep the CA root private key on the owner's machine in an ignored protected directory. Only the leaf key/certificate goes to Nginx; public CA certificates go only to clients needing that trust. Do not commit keys, copy the root key into an image/container, or print secret material.

Detect trust stores separately for the OS, WSL/Linux tools, Windows-host browser, Node and the automated browser actually used. `NODE_EXTRA_CA_CERTS` does not establish Chromium/browser trust. Use the permitted trust installation mechanism; if an OS action is blocked or needs owner interaction, provide the exact blocked step and continue other work. Do not report browser trust as verified until a real browser accepts the certificate normally.

Forbidden acceptance shortcuts include `curl -k`, insecure TLS clients, `NODE_TLS_REJECT_UNAUTHORIZED=0`, Playwright `ignoreHTTPSErrors: true`, certificate-error browser flags, and clicking through a certificate warning.

## 10. Initial OpenTelemetry proof

Initialize OTel early in Go and the relevant Next Node runtime using the selected supported instrumentation hook. Configure an actual provider/exporter, W3C Trace Context propagation, bounded export/retry behavior, redaction and graceful flush/shutdown. Avoid initializing two competing SDKs or pulling server exporters into client bundles.

Use a small pinned local OTLP receiver/Collector with a diagnostic exporter for P01 verification, or reuse an existing compatible local receiver. This is a telemetry fixture, not an additional dashboard platform. Keep it private and omit sensitive bodies/headers. The selected LGTM development backend remains the later P05 destination.

Resource identity must include:

- `service.name`, `service.namespace`, `service.instance.id`, `service.version`;
- `deployment.environment.name` with an explicit tier convention;
- `rdv2.environment.id`, `rdv2.source.revision` when known, and a documented release/runtime correlation convention.

Assign `service.instance.id` to the process/runtime instance actually started; do not bake one shared value into images or reuse it across API and Next. Agreement between UI/API/evidence means agreement on common environment/release fields, not identical component names or instance IDs.

The `rdv2.*` fields are project attributes, not OTel standards. For P01 use runtime target `local` and deployment tier `development`; the profile's lifecycle kind is separate. Document a service namespace convention that distinguishes environments, because deployment tier alone does not change OTel service identity. Do not put arbitrary branch, request, execution or tenant IDs into unrestricted metric labels.

Emit structured Go `slog`/web logs, correlating trace/span IDs where a context exists. Prove at least one real Go HTTP span and a real Next request span reach the local receiver with the expected resource identity. Produce the Next span from an actual request after starting the standalone runtime image; a build/prerender span alone is insufficient. Send a controlled valid `traceparent` through Nginx and verify it is propagated to the Go server span. Verify bounded shutdown/export behavior and that a temporary collector outage does not make database readiness fail or hang requests.

The browser's direct API path is browser → Nginx → Go. Do not invent a Next → Go parent/child trace, add a BFF, or require browser instrumentation solely to manufacture that topology. Next telemetry may be verified independently for the actual page-serving boundary.

P01 proves initialization/export/propagation, not complete WS-A07, a dashboard, durable audit, billing, model telemetry, or logs/metrics/traces across the future business journey.

## 11. Discoverable command contract

Preserve the harness's established names if found. Otherwise adopt the small interface below and document exact arguments in `make help`. Any aliases must map clearly to the same behavior. Environment-dependent commands require a validated explicit selection; do not depend silently on the folder name or CLI's current cloud project.

| Command | Contract |
| --- | --- |
| `make help` | List commands, purposes, local-only scope, environment selection and destructive/non-destructive behavior |
| `make doctor` | Inspect prerequisites, versions, Docker context, trust/port/resource conditions; make no cloud calls or credential demands |
| `make bootstrap` | Install/prepare locked local tooling and ignored local inputs without overwriting existing secrets; expose any permitted trust action clearly |
| `make generate` | Generate declared Go/TS/sqlc outputs using pinned tools |
| `make check-generated` | Detect changed, new, missing and untracked generated outputs; avoid destructive Git operations |
| `make check` | Go formatting/vet/lint/tests and JS/TS formatting/lint/type checks, contract/config validation, generated drift and meaningful package-boundary checks |
| `make build` | Produce the required Go/web/entry runtime images using the declared inputs; no image publication |
| `make up ENV=<id>` | Start the chosen local stack, apply serialized migrations and wait for actual readiness with a finite timeout |
| `make migrate ENV=<id>` | Apply ordered migrations to the positively validated target; no automatic destructive rollback |
| `make status ENV=<id>` | Report selected runtime, services and non-sensitive environment/release/schema identity |
| `make smoke ENV=<id>` | Check trusted edge live/ready/version, identity agreement and negative route behavior |
| `make test-integration ENV=<id>` | Run P01 database/schema/lock/failure/config tests against task-owned synthetic targets |
| `make test-e2e ENV=<id>` | Run the real production-runtime browser path with TLS verification enabled |
| `make logs ENV=<id>` | Inspect bounded logs with documented redaction; do not export secrets into evidence |
| `make down ENV=<id>` | Stop the owned local runtime while preserving volumes, source, secrets and retained evidence |

Keep native Go and pnpm commands visible underneath the Makefile. Use focused existing tooling rather than adding a generic task runner. Do not advertise deploy/promote/destroy as working P01 features.

Publish one copyable onboarding sequence using the actual selected environment ID, from prerequisites/bootstrap to frozen checks, build, startup, smoke and browser verification. It must work without GCP credentials. Correct documentation if command behavior changes.

## 12. P01 acceptance matrix

The IDs below are new **P01-local** IDs. Map to existing repository IDs if present without replacing historical IDs. Each mandatory row requires commands or an equivalent reproducible procedure, observed results and linked evidence. A `blocked` row is not a pass.

| ID | Required proof | Roadmap mapping |
| --- | --- | --- |
| P01-A01 | Exact repository and source state recorded, including valid unborn state; source gaps and scope conflicts resolved or accurately bounded; user changes preserved | WS-A13 |
| P01-A02 | One Go module/pnpm workspace lock; effective toolchain versions recorded; frozen installs/checks succeed; repeatable production-runtime builds need no ad hoc edits or secret-bearing build inputs | WS-A01 |
| P01-A03 | OAS 3.0.3 validates; generated Go handlers/types and TypeScript client compile and are used; two generation runs match; deliberate generated drift, including unexpected/untracked outputs, is detected without rejecting intended new files merely for being uncommitted | WS-A02 |
| P01-A04 | Fresh synthetic DB initializes via real migration; schema/ownership exists; rerun is a no-op; overlapping migrators demonstrate lock serialization or documented bounded lock failure, with exactly one application of the change | WS-A01, WS-A02 |
| P01-A05 | API is live while DB is unavailable; readiness is safe `503` for DB failure, absent/incompatible schema and mismatched environment ownership; readiness recovers to `200` after a valid target is restored | WS-A01 |
| P01-A06 | Production Next/API/Nginx run from images; browser accepts local TLS without bypass, loads required assets and calls Go via generated client through the canonical origin; UI reflects real ready/degraded state | WS-A01, WS-A02 |
| P01-A07 | Only loopback entry is published; reserved/unknown API, auth, MCP and metadata paths never become successful Next HTML; methods, response Content-Type/status and any declared negotiation match the GET-only contract, without adding body/415 plumbing solely for a test | WS-A02 |
| P01-A08 | API/UI/evidence/resource identity agree; dirty/unborn inputs are truthful; environment identity and stored metadata survive stop/start; no fabricated registry digest or cloud execution | WS-A01, WS-A08, WS-A13 |
| P01-A09 | Main/preview/staging examples validate; same ref across commits keeps its ID, colliding slugs remain distinct; invalid ownership/name/expiry and main-as-ephemeral configurations fail before mutation | WS-A08, WS-A09: contract portion only |
| P01-A10 | Proposed deployment examples accept supported eligible modes and reject unknown/incompatible modes and worker-constraint overrides; proposal explicitly leaves rendering/controller proof to later prompts | WS-A10: contract portion only |
| P01-A11 | Real Go HTTP and Next standalone request spans reach a local receiver with expected resources and distinct runtime instance IDs; controlled trace context reaches Go through edge; correlated logs/shutdown are observed; receiver outage remains bounded without falsifying telemetry success | WS-A07: initialization portion only |
| P01-A12 | Documented onboarding/check/build/up/smoke/e2e sequence is rerun from declared inputs and fresh task-owned storage; restart preserves earlier storage; help and instructions match reality; no hidden hand edits or cloud prerequisites | WS-A01, WS-A13 |
| P01-A13 | Changed implementation and affected docs/ADRs are consistent; introduced actionable warnings corrected; all mandatory results, failures, remaining warnings and limitations are recorded in pt-BR | WS-A13 |

For concurrency proof, force or observe actual overlap/lock contention; two quick sequential successes do not prove locking. For fresh-storage proof, create a separate task-owned target instead of deleting existing volumes. Leave any cleanup candidates inventoried for the authorized cleanup procedure.

Use focused package/integration/browser tests. Do not add a comprehensive authorization/MCP/workflow suite in P01. Introduce architecture checks for dependencies that actually exist; describe uncreated capability boundaries without a fake “all capability boundaries verified” claim.

### Failure and warning loop

For every mandatory failure: read the full relevant output, identify the cause, make the smallest justified correction, rerun the affected check, then rerun the integrated check if the change can affect it. Record commands and exit codes rather than describing a test as successful from intent alone.

Inspect dependency resolution, peer warnings, container startup, migration logs, Nginx diagnostics, browser console/network, generation, deprecations and OTel export/shutdown. Fix task-introduced actionable issues. For a pre-existing/upstream warning that cannot be fixed within scope, record origin, impact, evidence and rationale. A warning that invalidates a required behavior or hides an unsafe dependency/configuration cannot be waived into a verified gate.

Do not use global `--force`, broad dependency overrides, suppressed stderr, disabled checks, ignored TLS errors, or skipped mandatory tests to create a green result. The known empty-repository observation is handled as bootstrap context, not “fixed” by creating an unrelated repository or a fake commit.

## 13. ADR reconciliation, evidence and handoff

### 13.1 Required decision reconciliation

Discover the real ADR directory and next available number. Preserve filenames/IDs and historical rationale. Use explicit amendment/supersession links and distinguish selected behavior, implemented behavior and verified behavior. Do not rewrite history to match code.

| Source/decision | P01 reconciliation |
| --- | --- |
| AGENTS / ADR-0001 | Existing personal `rdv2-lab` repository replaces “create rdv2”; local-first sequence overrides parallel cloud setup; laboratory ownership and eventual RD Station migration are explicit |
| ADR-0002 / monorepo / stack | Actual one-module/workspace topology, pinned versions, simple command layer and boundaries |
| ADR-0004 / identity docs | Trusted canonical entry, actual local trust path, selected-environment access and future per-environment issuer/internal-DNS convention |
| ADR-0005 / contracts | Preserved OAS 3.0.3; explicit minimal normative HTTP/error profile, generation/runtime validation and reserved route behavior |
| ADR-0008 | Initial OTel resources/export proof, scope of later LGTM and separate durable audit/usage |
| ADR-0009 | Proposed strategies, immutable candidate/staging/main promotion and runtime frontend configuration; controller behavior still unverified |
| ADR-0010 / overview | Actual per-environment database inventory replaces a universal four-database assumption; P01 readiness/migration ownership only; recovery deferred to its owning gate |
| ADR-0012 and new lifecycle decision | Stable identity, ephemeral vs permanent ownership, finite proposed policy, evidence retention and limits of future organizational/provider portability |
| ADR-0003/0006/0007/0011 and workflow docs | Record future consequences of shared capacity, scoped workflow names, dispatcher behavior and study-wide live limit; implement none of those services here |

The narrow changes must remove active contradictions relevant to P01 while retaining future work as planned. For example, “no automatic study-project deletion” can coexist with automatic ephemeral-environment disposal; document their different targets.

Update affected README, roadmap/status, implementation-plan/evidence index, architecture and harness references. If a document is reviewed but needs no change, state why. Keep P02–P08 statuses planned unless independent pre-existing evidence genuinely supports another state.

### 13.2 Evidence

Use the ROADMAP path:

`artifacts/evidence/v0.1.0/RDV2-WS-P01/<environment-id>/`

Retain a concise pt-BR report and the smallest reproducible sanitized evidence needed to support the matrix. Include:

- Prompt ID/revision and execution date/time/timezone.
- Repository/ref/commit or unborn/dirty state and actual source/build identity.
- Environment ID/kind, runtime target, component identity, configuration/contract/schema versions.
- Effective tool/image/generator versions and relevant reference URLs.
- Commands/procedures, exit codes, observed outputs and acceptance mapping.
- Browser trust/runtime details, screenshot or trace/network evidence as useful, SQL/migration/readiness results, OTel receipts and negative cases.
- Decisions/ADRs, changed files, source gaps, errors fixed, remaining warnings and limitations.
- Model status `not executed` and cloud status `not executed`; no mock/live inference is required by P01.

Keep secrets, CA/private keys, DSNs, tokens, unsanitized diagnostic dumps and private exports out of Git and retained public evidence. Keep evidence outside disposable environment storage. Record transient artifact ownership, purpose and estimated size where useful; do not discard evidence to make the tree clean.

### 13.3 Completion and stop conditions

P01 becomes `verified` only when all P01 acceptance rows pass with evidence. P01 does not fully satisfy the cross-phase WS-A01/02/07/08/09/10/13 requirements, P06 local acceptance, cloud acceptance or the v0.1.0 release gate. Do not tag or close v0.1.0.

If blocked, preserve completed work and record the exact missing prerequisite and affected rows. Examples are an inaccessible correct checkout, unavailable Docker/runtime dependency, a required trust-store operation denied by the environment, or a material unresolved architectural conflict. Do not stop useful independent work because later cloud credentials or corporate destinations are unknown.

The final owner-facing report must be self-contained and in pt-BR, stating:

1. What was implemented and what can now be demonstrated locally.
2. The exact checkout/environment and copyable commands to run and inspect it.
3. The P01 acceptance results with evidence links and actual failures/limitations.
4. The material decisions, trade-offs, source gaps and warnings resolved or remaining.
5. The affected files/ADRs and verified version/build identity.
6. What remains for P02 and the rest of the roadmap, without beginning that work.
7. Any cleanup inventory and permission genuinely required by applicable workspace instructions; do not clean unapproved paths or delay delivery for optional cleanup.

## 14. Source and reference register

Sources were reviewed during prompt refinement on 2026-12-05. They establish requirements and upstream capabilities; they are not RDV2 execution evidence. Revalidate repository state and use documentation for the actual selected release at execution time.

### 14.1 Owner instructions and repository

- Current owner request: refine/create P01 using Guided Engineering; read project/conversation context and external references; include source paths/URLs; inspect and correct errors/warnings.
- Owner requirements: English code/comments/technical docs/prompts; pt-BR reports/conversation; Go ports/adapters; pnpm/Next/React/shadcn/Tailwind; local-first execution; all non-main environments ephemeral; only main permanent.
- Latest repository selection: <https://github.com/guiofsaints/rdv2-lab>.
- Latest ownership clarification: personal proposal laboratory, intended eventually to migrate to RD Station's GitHub and infrastructure/provider arrangements.
- Repository metadata source: <https://api.github.com/repos/guiofsaints/rdv2-lab>.
- Empty-directory observation source: <https://api.github.com/repos/guiofsaints/rdv2-lab/contents>.

### 14.2 Supplied project sources

The authoring snapshot was located at `/workspace/scratch/1ee44fd6d8e9/project_sources/`. Numeric prefixes identify attachment copies, not repository filenames. This path is provenance for this prompt, not a path the local agent must create or depend upon. Discover the real checkout mapping.

| Snapshot file | Expected repository role/path |
| --- | --- |
| `01-skills-lock.json` | `skills-lock.json`; source/version metadata only |
| `02-contracts.md` | `docs/architecture/contracts.md` |
| `03-identity-and-security.md` | `docs/architecture/identity-and-security.md` |
| `04-maestro-and-workflows.md` | `docs/architecture/maestro-and-workflows.md` |
| `05-monorepo.md` | `docs/architecture/monorepo.md` |
| `06-overview.md` | `docs/architecture/overview.md` |
| `07-technology-stack.md` | `docs/architecture/technology-stack.md` |
| `08-0001-private-disposable-study.md` | ADR-0001 in the discovered ADR directory |
| `09-0002-monorepo-typescript-and-boundaries.md` | ADR-0002; legacy filename retained despite its revised Go decision |
| `10-0003-gcp-runtime-and-managed-boundary.md` | ADR-0003 |
| `11-0004-local-tls-and-identity.md` | ADR-0004 |
| `12-0005-shared-api-mcp-contracts.md` | ADR-0005 |
| `13-0006-durable-workflow-and-outbox.md` | ADR-0006 |
| `14-0007-selective-scale-to-zero.md` | ADR-0007 |
| `15-0008-otel-audit-and-usage.md` | ADR-0008 |
| `16-0009-release-and-gitops.md` | ADR-0009 |
| `17-0010-data-and-recovery.md` | ADR-0010 |
| `18-0011-bounded-maestro-and-trust.md` | ADR-0011 |
| `19-0012-iac-lifecycle-and-portability.md` | ADR-0012 |
| `20-README.md` | ADR register; expected under the ADR directory, not the repository root |
| `21-AGENTS.md` | Repository `AGENTS.md` |
| `22-ROADMAP.md` | Root `ROADMAP.md`; especially §§2–9 |

Discover the actual ADR directory before writing links or assigning new ADR numbers; establish and document a minimal location if the empty checkout has none. Do not overwrite a newer checkout document with an attachment snapshot without reconciling the changes.

Referenced-but-not-supplied paths to resolve include `README.md`, `PROJECT_INPUTS.md`, `docs/execution/status.md`, `docs/execution/evidence-index.md`, `docs/delivery/implementation-plan.md`, `docs/delivery/acceptance.md`, `docs/delivery/traceability.md`, `docs/engineering/agent-harness.md`, `docs/engineering/skill-catalog.md`, `docs/reference/version-policy.md`, `docs/platform/gcp-study-profile.md`, and `docs/platform/release-and-recovery.md`.

### 14.3 Primary external references

Use these to resolve the indicated decision; record the exact release-specific references actually applied. Reference URLs containing `latest` or `current` must not be mistaken for a dependency pin.

| Topic | References | Application to P01 |
| --- | --- | --- |
| Go module/toolchain | <https://go.dev/doc/modules/managing-dependencies> · <https://go.dev/doc/toolchain> | Single module, effective toolchain and native dependency management |
| pnpm | <https://pnpm.io/workspaces> · <https://pnpm.io/cli/install> | Workspace resolution and frozen lockfile install |
| Next runtime | <https://nextjs.org/docs/app/guides/self-hosting> · <https://nextjs.org/docs/app/api-reference/config/next-config-js/output> | Standalone image, assets and monorepo tracing |
| Next configuration/boundaries | <https://nextjs.org/docs/app/guides/environment-variables> · <https://nextjs.org/docs/app/getting-started/server-and-client-components> | Runtime identity and real browser API calls |
| UI | <https://ui.shadcn.com/docs/monorepo> · <https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default> · <https://tailwindcss.com/docs/installation/framework-guides/nextjs> | Minimal workspace UI; Base UI selection; avoid unwanted scaffold tooling |
| PostgreSQL/queries | <https://www.postgresql.org/docs/current/app-pg-isready.html> · <https://github.com/jackc/pgx> · <https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html> | Actual SQL/schema readiness and typed adapters |
| Migrations | <https://pressly.github.io/goose/documentation/provider/> | Explicit session locking and release-matched runner behavior |
| Compose | <https://docs.docker.com/compose/how-tos/startup-order/> · <https://docs.docker.com/reference/cli/docker/compose/up/> · <https://docs.docker.com/compose/how-tos/project-name/> | Startup conditions, bounded wait and stable project scope |
| Nginx | <https://nginx.org/en/docs/http/configuring_https_servers.html> · <https://nginx.org/en/docs/http/ngx_http_core_module.html#location> | Trusted TLS and actual route precedence |
| Local/browser trust | <https://github.com/FiloSottile/mkcert> · <https://playwright.dev/docs/api/class-testoptions#test-options-ignore-https-errors> | Separate trust stores and verification without bypass |
| HTTP standards | <https://standards.rest/> · <https://www.rfc-editor.org/rfc/rfc9110> · <https://www.rfc-editor.org/rfc/rfc9457> | Index versus normative specification; semantics and proposed safe errors |
| OpenAPI/tooling | <https://spec.openapis.org/oas/v3.0.3> · <https://github.com/oapi-codegen/oapi-codegen> · <https://openapi-ts.dev/introduction> · <https://openapi-ts.dev/openapi-fetch/> | Selected contract version, explicit runtime validation, typed clients |
| Go/Next OTel | <https://opentelemetry.io/docs/languages/go/instrumentation/> · <https://nextjs.org/docs/app/guides/open-telemetry> · <https://nextjs.org/docs/app/guides/instrumentation> | SDK startup, actual runtime spans and shutdown |
| OTel receiver/identity/propagation | <https://opentelemetry.io/docs/collector/configuration/> · <https://opentelemetry.io/docs/specs/semconv/resource/deployment-environment/> · <https://www.w3.org/TR/trace-context/> | OTLP proof, environment/service distinction and trace context |
| OTel safety / later backend | <https://opentelemetry.io/docs/security/handling-sensitive-data/> · <https://github.com/grafana/docker-otel-lgtm> | Redaction now; selected P05 development backend |
| Future identity/MCP | <https://www.keycloak.org/server/hostname> · <https://www.rfc-editor.org/rfc/rfc9700> · <https://modelcontextprotocol.io/specification/latest/basic/authorization> | Environment identity proposal; P02/P03 must pin the actual released profile |
| Future rollout/GitOps | <https://kubernetes.io/docs/concepts/workloads/controllers/deployment/> · <https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/> | Strategy proposal and later compatible Git desired-state rollback |
| Future isolation/lifecycle | <https://kubernetes.io/docs/concepts/security/multi-tenancy/> · <https://docs.temporal.io/namespaces> · <https://argo-cd.readthedocs.io/en/stable/operator-manual/applicationset/Application-Deletion/> | Scope is not authorization; later cleanup/ownership consequences |

## 15. Start instruction

Begin with the context/preflight assessment and the brief plan with verification steps. Then complete the authorized P01 implementation, verification and documentation without repeated routine confirmation requests. If a genuine blocker remains, report it precisely with completed evidence. End with the pt-BR P01 report and wait for the owner's review before P02.