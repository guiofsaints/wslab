# RDV2-WS-P02 — Identity, Authorization, and the First Reference Capability

| Field | Value |
| --- | --- |
| Prompt ID | `RDV2-WS-P02` |
| Revision | `1.0` |
| Prepared | 2026-12-05 · America/Sao_Paulo |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Status | Refined execution specification; P02 implementation and acceptance remain unverified |
| Target | Local increment toward the `v0.1.0` walking skeleton |
| Dependency | P01, verified in the inspected repository; revalidate ancestry and intervening changes |
| Repository / module | `guiofsaints/rdv2-lab` / `github.com/guiofsaints/rdv2-lab` |
| Inspected repository head | `304864cefbc0a9138ed7a353f62e09048b1359ef` |
| Intended file | `prompts/RDV2-WS-P02.md` |
| Additional owner requirement | Correct and enforce commit, branch, CHANGELOG, CONTRIBUTING, skill, and release conventions; record the policy in an ADR |
| Primary roadmap coverage | Local P02 contribution to `WS-A03`; supporting `WS-A02`, `WS-A07`, `WS-A08`, `WS-A13` |
| Next increment | P03, after P02 evidence and owner review; do not start it automatically |

## 1. Assignment and working agreement

Act as the lead/principal engineer responsible for recovering context, making bounded decisions, implementing, verifying, and explaining this increment. Deliver real browser authentication and an authorized PostgreSQL-backed contact read, with a shared Go capability ready for P03. First establish the repository conventions requested by the owner so every new branch and commit in this work follows an enforceable standard.

Use the project's loop: recover context → state assumptions and decisions → plan with checks → implement the bounded increment → inspect failures and correct them → verify → report evidence. Guided Engineering is the project's working convention, not an external certification or a requirement to install a particular agent plugin.

Write code, comments, technical documents, prompts, commit messages, branch names, CONTRIBUTING, CHANGELOG, ADRs, and release notes in English. Write owner-facing conversation, assessments, and report artifacts in pt-BR. Preserve code identifiers and sanitized raw evidence. Apply these rules to delegated work.

Before edits, give a short pt-BR assessment of observed facts, assumptions, significant trade-offs, and the verification plan. Resolve questions from the checkout and authoritative sources first. Ask only when a missing input changes architecture, authority, resource ownership, or a destructive operation; stop that dependent operation and continue independent authorized work. Do not repeatedly ask for permission already granted.

Keep changes surgical. Reuse existing constructors, command wrappers, HTTP/problem handling, generated clients, trust setup, and telemetry. Do not build a policy framework, generic identity platform, custom release engine, or speculative extension mechanism. Every changed line must implement P02, the owner's repository-convention correction, or a directly affected contract. Fix introduced errors and warnings; do not suppress failures to obtain a green report.

## 2. Starting facts, source precedence, and preflight

### 2.1 Facts verified during prompt refinement

These observations come from the actual repository at the inspected head, not only the older attachments. Recheck them if the repository advances.

| Area | Observed state and implication |
| --- | --- |
| P01 | `docs/execution/status.md` records `verified`; F01–F04 and A01–A13 are closed. P02 has not started. |
| Complete check | GitHub Actions run `47582551395` ran `make check` successfully on source `4ade52374031c1f3c30112370f8c38935ef9ffc7`. The workflow itself is on helper commit `06bf3ce7d9ebc93aa88023e9facf1c5b2592710f`; do not confuse the workflow SHA with the tested SHA. |
| Final P01 head | `304864c` adds documentation/evidence to `4ade523`; the inspected comparison contains no runtime/configuration/lockfile changes. Preserve that evidence; do not reopen P01 solely because an older conversation still showed the scanner blocked. |
| Scanner access | The previous sandbox could not access `vuln.go.dev`. The successful external run closed P01, but does not verify new P02 code or dependencies. |
| Git branches | Default branch was `p01/local-foundation`; `main` did not yet exist. Helper branch `verification/p01-check-4ade523` is not an application baseline. Reinspect refs before choosing the P02 base. |
| Existing conventions | No `CONTRIBUTING.md`, `CHANGELOG.md`, commitlint configuration, versioned hooks, or baseline `.github/` workflow was present. Published P01 commit subjects were not Conventional Commits. |
| Skills | `docs/engineering/skill-catalog.md` defines portable playbooks. `skills-lock.json` records external skill origins; it does not establish that their files are installed. |
| Identity | ADR-0004 Amendment A1 already selects a realm/client/audience per environment for P02. `local-dev` carries the planned realm `rdv2-local-dev`. These are environment scopes, not product tenants. |
| HTTP | ADR-0005 Amendment A1 already selects OAS 3.0.3, RFC 9110, RFC 9457 problems, runtime validation, and deterministic Go/TypeScript generation. Preserve them. |
| Provenance correction | The unsupported claims about API-governance ADRs 0013–0016, `api-governance.md`, and mandatory OAS 3.1.2 were closed. Keep the legitimate ADR-0013; do not reopen the owner question, renumber it, or invent missing ADRs. |
| Data | One PostgreSQL server per selected local environment; application principals are exactly `rdv2_app_runtime` and `rdv2_migrator`. PostgreSQL is pinned to 18.7. |
| Trust | Browser trust was exercised in the execution environment. The owner's Windows browser trust path was not exercised; do not claim otherwise. |

The attachment named `README.md` (`20-README.md` in the supplied snapshot) is the ADR register, whose canonical path is `docs/architecture/adr/README.md`. It is not the repository root README. Current checkout amendments supersede stale snapshot wording within their recorded scope.

### 2.2 Read and inspect before changing files

Read applicable `AGENTS.md`, then `docs/execution/status.md`, the current delivery-plan task, `ROADMAP.md`, the P01 prompt/closeout/evidence, and the architecture sources in §13. Read the actual Makefile, `ops/rdv2.sh`, environment validator and record, HTTP contract, dependency locks, migrations, Compose, Nginx, and relevant tests. Read the skill catalog and only the playbooks/skills needed for the active task.

Record the actual checkout path, repository identity, branch/ref, HEAD, dirty-tree identity, existing owner changes, Docker context, selected environment, running services, retained volumes, and ownership of port 8443. Never print credentials while inspecting configuration. Use the existing checkout; do not overwrite an unrelated repository or reset it to the inspected SHA.

Verify that the selected base contains the verified P01 changes. Prefer verified `main` if the owner has established it. Otherwise use the verified P01 descendant as the local P02 base and record that choice. A missing Git branch named `main` does not mean the application environment is missing, and creating a Git ref does not deploy or promote anything. Preserve the owner's pending default-branch decision unless its change is already authorized in the execution session.

Plan the work in small steps, each with a check. Keep one writer for shared contracts, lockfiles, environment schema, governance configuration, and common command wrappers. Parallelize independent reviews or non-overlapping implementation only after interfaces are settled.

## 3. Mandatory repository conventions and correction

This section is part of P02 acceptance, not optional housekeeping. The external standards are Conventional Commits 1.0.0, Keep a Changelog 1.1.0, and Semantic Versioning 2.0.0. Branch naming, required scopes, traceability footers, and adoption rules below are explicit RDV2 choices; do not present them as requirements of those external standards.

### 3.1 Authoritative documents and ADR

Create `CONTRIBUTING.md` as the authoritative contributor-facing policy. Link it from `AGENTS.md`, README, the skill catalog, and the relevant engineering playbooks. Include setup, branch/commit rules, change/ADR expectations, generated-file rules, required commands, PR/review process, CHANGELOG, release boundaries, evidence, and the prohibition on bypassing mandatory checks.

Create an ADR titled **Repository conventions and release governance**, using the next genuinely free number in the current ADR register. At the inspected head ADR-0013 is occupied; do not hard-code an assumed replacement. Cover the problem, external standards versus local rules, adoption baseline, historical deviations, enforcement layers, skills, merge policy, version/tag/changelog policy, and consequences. Use the existing ADR format: `NNNN-kebab-case-title.md`, matching `ADR-NNNN` heading, date/status, context, decision, alternatives, consequences, verification, and references. Keep decision acceptance separate from implementation verification; never renumber published decisions. Amend ADR-0009 by reference for release conventions while preserving build-once promotion, immutable digests, migration compatibility, and GitOps ownership. Update the register and directly affected execution documents.

Use one machine-readable rule/configuration source where practical. CONTRIBUTING and the skill wrapper should reference it; avoid separate regexes or type lists that drift between hooks, local checks, and CI.

### 3.2 Every new commit must comply

Require this form, including a meaningful scope:

```text
<type>(<scope>)[!]: <imperative English description>

[body explaining the reason and material consequence]

[BREAKING CHANGE: compatibility impact and migration guidance]
Refs: RDV2-WS-P02
```

- Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- Initial scope vocabulary: `repo`, `identity`, `authorization`, `contacts`, `api`, `web`, `contracts`, `database`, `platform`, `observability`, `security`, `docs`, `release`. Changes to that vocabulary update the authoritative policy and fixtures together.
- Header length: at most 100 characters. No empty description or trailing period. Use a specific, imperative description; English/semantic quality remains a review responsibility where a parser cannot establish it.
- Every new commit has a `Refs:` trailer naming its real Guided Engineering prompt ID; child IDs retain their parent association. Do not manufacture issue numbers.
- Mark incompatible behavior with `!` and an explanatory `BREAKING CHANGE:` footer. This project intentionally requires both for clarity; Conventional Commits itself permits either indicator.
- Keep commits coherent and reviewable. Do not mix unrelated cleanup into an identity change. Include directly affected tests/docs and generated changes with the source change that requires them.
- The rule applies to humans, agents, bots, revert/release commits, and any final squash or merge message. Configure commitlint with `defaultIgnores: false`; no blanket exemptions for merge, revert, version-only, fixup, or automated messages.
- Temporary `WIP`, `fixup!`, and `squash!` commits are not compliant commits under this policy. Prepare coherent commits directly. Do not use `--no-verify`, disable hooks, or silence lint to proceed.

Examples:

```text
chore(repo): enforce contribution and release conventions
feat(identity): add environment-scoped browser login
feat(contacts): authorize PostgreSQL contact reads
fix(authorization): reject unassigned contact access
ci(repo): validate every introduced commit and branch
```

The examples show headers only; actual commits also need the required trailer and any applicable breaking-change explanation.

### 3.3 Every new branch must comply

`main` is the only permanent integration branch. All work branches use:

```text
<type>/rdv2-ws-pNN[-child]-<short-kebab-case-description>
```

The lowercase branch type uses the commit type vocabulary. Prompt IDs are lowercase in branch names and uppercase in `Refs:` trailers. A child is one lowercase letter when a child prompt actually exists. Keep the entire branch name at most 100 characters and also validate it with `git check-ref-format --branch`.

Project regex, in addition to Git's own validation:

```regex
^(main|(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)/rdv2-ws-p[0-9]{2}(-[a-z])?-[a-z0-9]+(-[a-z0-9]+)*)$
```

Use `feat/rdv2-ws-p02-identity-authorization` for this increment. Examples of other compliant work branches are `ci/rdv2-ws-p01-check-4ade523` and `chore/rdv2-ws-p08-release-v0-1-0`. Branch type describes the principal purpose; individual commits still use the type appropriate to each change.

No long-lived `develop`, `staging`, or `production` branch, username-only branch, `p02/...`, `verification/...`, or arbitrary bot naming exemption. Configure automation to generate compliant refs before introducing it. Release candidates use tags and descriptors, not a new permanent release branch. Naming never grants cloud access or determines environment ownership by itself.

### 3.4 Correct the current state without falsifying history

Inventory actual local/remote branches, their full tips, open PRs/worktrees, and the published commit range. Record the adoption baseline; the inspected candidate is `304864cefbc0a9138ed7a353f62e09048b1359ef`, but reconcile any newer owner changes before fixing it in configuration.

All commits introduced after adoption, including the governance implementation commit itself, must comply. Preserve existing published commit OIDs and evidence. Do not amend, rebase, filter, or force-push published P01 history merely to change subjects. Record its exact historical nonconformities; do not report that history as compliant.

For the initial P02 branch only, apply this prompt's policy directly and validate the name before creation; the new skill wrapper does not exist yet. Before the first commit, create and explicitly read the repository workflow wrapper, resolve/read the pinned commitlint skill, set up the local feedback hook, and validate the complete intended message. Subsequent Git operations use that documented workflow. Do not advance the legacy nonconforming branches with new work. Prepare a concrete ref-migration map for `p01/local-foundation` and the one-off verification branch, preserving their exact SHAs and attribution. Where the execution session already authorizes branch/default-branch housekeeping, perform the safe migration and verify links/PR targets. Otherwise preserve the exact legacy refs as frozen migration items and identify the pending operation. Never silently delete a branch, helper workflow, evidence, or a runtime because its name is old.

A historical exception must identify an exact pre-adoption ref and frozen SHA; a prefix-wide or permanent bypass is forbidden. Any new commit on that ref fails policy. Report historical exceptions and remote activation status separately from compliant new work; never claim every extant branch follows the rule while exceptions remain.

### 3.5 CHANGELOG and release contract

Create `CHANGELOG.md` in English with `## [Unreleased]` first, followed by real released versions in reverse chronological order when any are verified to exist. Use nonempty `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security` sections as applicable. Write notable outcomes and compatibility notes for readers; do not dump `git log` or execution reports into it.

Reconstruct P01's notable delivered changes from its evidence under `Unreleased`, then add P02 changes as implemented. Apply changelog requirements to the reviewed increment/range, not as duplicate bullets for every commit: `feat`, `fix`, `perf`, a breaking marker, or public-contract/migration/environment/operational behavior changes require a relevant `Unreleased` update. Pure tests, formatting, or editorial changes can record an explicit no-entry rationale in the PR/report. The checker enforces this declared mechanical rule and a substantive entry change; whitespace-only edits do not satisfy it. Review verifies the entry's relevance rather than pretending a parser understands all user impact. Do not label planned work as delivered, invent a release date/tag, or create a released `0.1.0` section merely because it is the roadmap target. Inspect actual tags as well as GitHub releases. When there is no previous release, use a valid history link instead of inventing a `v0.0.0` comparison base.

Document this release policy in CONTRIBUTING and the release/recovery playbook:

| Concern | Required policy |
| --- | --- |
| Product version | One coordinated RDV2 release under SemVer 2.0.0; no independent package releases in this skeleton. `v0.1.0` remains the target until the complete roadmap gates pass. |
| Initial development | Before the first actual release, changes accumulate in `Unreleased`; a `feat` commit does not automatically publish or change the agreed target. After an initial `0.x` release, compatible fixes use a patch increment and new functionality/incompatible changes use the next minor with explicit migration notes. This `0.x` mapping is a project policy. |
| Stable API | From `1.0.0`, use normal SemVer patch/minor/major compatibility rules. Breaking-change markers remain mandatory before 1.0 as well. |
| Tags | Immutable annotated `vX.Y.Z` tags; candidates use `vX.Y.Z-rc.N`, starting at 1. Never move/reuse a published tag. Sign when an existing signing setup/policy supports it; do not invent credentials or silently claim signatures. |
| Distinct identities | Product SemVer, local `releaseId`, source SHA/content digest, contract/config/schema versions, prompt revision, and OCI digest have different purposes. Preserve P01's `local-<content-digest-prefix>` build identity. Do not replace every version field with `0.1.0`. |
| Candidate and promotion | Build once from an attributable main revision; validate the immutable candidate in ephemeral staging; promote the same application digests to permanent main/production. Keep candidate build provenance when assigning a stable release reference. No rebuild solely to change environment or replace an embedded prerelease label. |
| Preparation and publication | Before building, freeze the intended version/changelog text and source commit. After building, assemble the final descriptor from the observed image digests and that source SHA; no invented pre-build digests. Record descriptor/configuration commits separately from artifact source. The stable tag points to the explicitly accepted artifact-source commit. A later change to version/changelog/source included in that candidate requires a new candidate and applicable verification. Publish only after mandatory acceptance and existing owner release authority. |
| Rollback | Restore a known compatible descriptor/digest; a rollback does not rewind committed data, rewrite a release, or delete a changelog entry. |

P02 implements the policy, validation fixtures, and a read-only release validation/dry-run path. Actual image publication, cloud deployment, live staging/promotion, and the final `v0.1.0` release stay in P07/P08. Do not introduce both semantic-release and Changesets, or a custom release orchestrator, merely to document the process.

### 3.6 Skills and contributor workflow

Retain the portable playbooks as canonical procedures. Add `docs/engineering/playbooks/repository-conventions.md` covering branch creation, complete commit preparation, all-commit validation, changelog impact, review, and release checks. Extend `release-recovery.md` with the policy above rather than replacing its operational constraints.

Add a small repository-owned `.agents/skills/rdv2-repository-workflow/SKILL.md` wrapper, with valid `name`/`description` frontmatter, directing agents to the authoritative CONTRIBUTING, ADR, playbook, and check commands. Do not duplicate the entire policy inside the wrapper. Test explicit loading from the repository; do not assume every agent auto-discovers `.agents/skills`. `AGENTS.md` must require this procedure before any branch, commit, merge, tag, or release work.

Use the official **committing-with-commitlint** skill from `conventional-changelog/commitlint`, source path `skills/committing-with-commitlint/SKILL.md`. Inspect it, resolve an immutable upstream commit, preserve attribution/license, and record its actual source/path/hash through the existing lock convention. Add it repository-locally or as an explicitly resolvable pinned catalog entry. Do not execute a floating `master` download from an example or claim that a lock entry alone makes the skill available. Verify that an agent can actually read the pinned content. Project rules override a more permissive upstream example.

For P02 engineering, load the relevant existing capability/API, evidence/handoff, and observability playbooks. Existing pinned `golang-pro`, `docker-compose-patterns`, `docker-build-strategies`, `otel-go`, React, and PostgreSQL skills may support the specific task when their real content is available. Do not install the whole catalog, personal/global skills, Temporal, or Terraform material to complete this increment. Record which skill/procedure was used and for which operation.

### 3.7 Enforcement, not documentation alone

Pin compatible released `@commitlint/cli` and `@commitlint/config-conventional` in the root pnpm workspace. Use a small maintained configuration plus thin repository scripts for branch, range, and changelog/release checks. Add no second package manager or standalone Go module.

Implement a dedicated `make check-conventions` and include it in `make check`. It validates the real work-branch name, every introduced commit, required trailers/scopes/breaking markers, and applicable changelog rules. Provide explicit `BASE_REF`, `HEAD_REF`, and `BRANCH_NAME` inputs for reproducibility, but derive and verify the authoritative CI range from the actual event/base/head ancestry and recorded adoption boundary. Contributor-supplied overrides cannot narrow it to a compliant suffix, `HEAD..HEAD`, or an unrelated base. Enumerate the checked SHAs and exclude only the recorded pre-adoption history. Inspect ancestry and fetch missing history safely; missing refs, a truncated range, or an unexplained empty range must fail. Before the first governance commit exists, explicitly validate its complete intended message and branch; an empty history range is not evidence that a new commit passed.

Install repository-local `commit-msg` and `pre-push` feedback hooks through an explicit documented setup step. Preserve any existing hooks and do not change global Git configuration. Hooks are helpful feedback, not the authoritative merge gate.

Add a small validation-only GitHub Actions workflow for `push` and `pull_request`, with actions pinned by full SHA, frozen pnpm install, read-only token permissions, and no cloud credentials or deployment. Check the actual PR head branch, not `refs/pull/.../merge` or the literal string `HEAD`. Validate all introduced commits, not only the most recent commit or PR title. Include every change and actor; no broad path filter or bot exemption. Handle first pushes explicitly using the trusted adoption/base ancestry rather than a zero event SHA. Avoid executing untrusted branch/title/message text as shell code. The existing one-off P01 scanner workflow is not this policy.

Set the integration branch's `repository-conventions` status check as required when the target exists and repository permissions allow the already requested governance correction. Inspect current rules/settings first and preserve unrelated protection. If activation is prevented by a real permission, plan, or unresolved target, retain the tested files and report the exact enforcement gap; do not describe a green workflow or a hook as server-enforced protection. Prepare concrete settings/targets before asking for any genuinely missing administrative action.

Use rebase-only integration for this skeleton and require linear history on the integration target where settings can be activated. Disable merge-commit and squash integration there: a green PR-head check cannot validate a message edited later in GitHub's merge dialog. Preserve each validated complete message/trailer during rebase integration and check the resulting pushed range as well; the resulting commit SHAs may differ, so record their actual identity. This does not authorize rebasing already integrated P01 history. A future squash/merge mode needs an explicit policy and enforceable final-message verification before enablement. No merge or publication occurs merely because this prompt exists.

Required negative fixtures: invalid branch; valid branch; invalid type/scope/trailer; malformed breaking marker; invalid commit between valid commits; merge/revert/version-only messages not silently ignored; detached CI head with a valid/invalid source branch; missing history or an artificially truncated/empty range; invalid release/candidate version; and a release-visible change without its required changelog entry. Demonstrate the gate fails for each invalid case, including a hook-bypass simulation rejected by the authoritative checker. Run invalid-message/ref/range and bypass fixtures only in isolated test repositories or in-memory fixtures; never create noncompliant history or disable hooks in the actual RDV2 checkout to test the checker.

## 4. P02 product outcome and scope

A person opens the selected local environment through trusted TLS, logs into the real Keycloak browser flow, sees current membership/actions, and reads a synthetic contact through Go from PostgreSQL. An operator receives the permitted sensitive field; a viewer receives only its assigned record without that field; a foreign-tenant identity cannot read another tenant's contact. Invalid tokens and valid foreign-environment tokens are rejected.

Implement only:

- Real Keycloak with persistent PostgreSQL storage and environment-specific realm, browser client, API audience, discovery, and trusted JWKS.
- A small `keycloak-js` browser integration using Authorization Code + PKCE S256, tokens in memory, and runtime public configuration.
- `GET /api/v1/me`, `GET /api/v1/contacts/{id}`, and the minimal public auth-configuration endpoint specified below.
- Shared Go membership/action/record/field policy, current PostgreSQL-backed membership/grants and contacts, and the public `GetContact` facade.
- Three synthetic user identities, deterministic policy fixtures, real integration/browser negatives, and early redacted telemetry correlation.
- The repository convention correction in §3 and the affected source/documentation/evidence updates.

| Keep outside this increment | Owning increment |
| --- | --- |
| Real MCP SDK, protected-resource metadata interoperability, registered MCP client, tool negotiation/list/call and transport parity | P03 |
| Follow-up writes, executions, outbox, Temporal, worker, human decisions, scheduling | P04 |
| Complete Maestro limits, LGTM investigation, durable audit/usage | P05 |
| Concurrent preview environments, lifecycle controller/expiry/teardown, full restore and promotion-manifest acceptance | P06 |
| GCP provisioning, image registry publication, cloud CI federation, Argo deployment | P07 |
| Remote acceptance, live inference, rollout/scaling, stable release and final promotion | P08 |

The narrowly scoped conventions CI is an explicit owner-requested addition to P02; it does not move the cloud/release pipeline into this increment. No CRM CRUD, tenant administration UI, user-management product, Auth.js/BFF, authenticated SSR, authorization-bearing Server Actions, OPA/OpenFGA, Redis, or local Kubernetes.

## 5. Environment identity, Keycloak, and browser configuration

### 5.1 Materialize the existing environment decision

Preserve `rdv2.environment/v1`, strict validation, explicit `ENV`, canonical entry `https://localhost:8443`, ownership checks, and main/ephemeral lifecycle semantics. Extend the record minimally so identity is concrete; do not mark workflow/outbox/model work implemented.

The realm rule follows ADR-0004 A1. The exact client/audience names and callback below are **P02 implementation defaults**, to record before dependent code:

| Value | Rule / `local-dev` example |
| --- | --- |
| Realm | `rdv2-<environment-id>` / `rdv2-local-dev` |
| Browser client | `rdv2-web-<environment-id>` / `rdv2-web-local-dev` |
| API audience | `rdv2-api-<environment-id>` / `rdv2-api-local-dev` |
| Keycloak public base | `https://localhost:8443/auth` |
| Expected issuer | `https://localhost:8443/auth/realms/rdv2-local-dev` |
| Discovery | Expected issuer + `/.well-known/openid-configuration` |
| Public JWKS | Expected issuer + `/protocol/openid-connect/certs` |
| Internal JWKS connection | Configured trusted entry URL, for example `https://entry:8443/auth/realms/rdv2-local-dev/protocol/openid-connect/certs`; preserve the external expected issuer |
| Login callback | Exactly `https://localhost:8443/login/callback` |
| Allowed origin | Exactly `https://localhost:8443` |
| Post-logout redirect | Exactly `https://localhost:8443/` |

Use one realm for all product tenants of one environment. A realm per tenant is prohibited. No wildcard redirect/origin, request-derived issuer, or environment authorization based only on a browser header. Update the active identity/contract documents that still display `/realms/rdv2` without an environment qualifier; preserve historical ADR text with clear amendments.

### 5.2 Keycloak provisioning and compatibility

Select a supported released Keycloak server and compatible `keycloak-js`; pin exact package versions/image digest and sources in the existing locks/version record. Verify the selected server supports the pinned PostgreSQL 18.x line. Keep the baseline dependency set unless a concrete compatibility issue requires a scoped change. Pin a maintained released Go JWT/JWKS implementation; do not implement cryptography or add a second authentication framework.

Run real Keycloak against a dedicated identity database/role on the selected environment's existing PostgreSQL server. Keep application and identity ownership/credentials separate; Keycloak manages its own schema. Runtime application credentials must not administer Keycloak or access its database; the Keycloak principal must not access application tables or receive cluster-wide administrative grants.

The current PostgreSQL initialization script runs only on fresh storage. Therefore implement a guarded, idempotent identity-database/role provisioning path that also works on retained `local-dev` data. Positively verify the server/environment target before privileged provisioning. Do not wipe volumes, edit an already-applied migration as an upgrade strategy, relax the fixed application-principal contract, or introduce a shared PostgreSQL server across environments.

Bootstrap only the owned realm/client/users. Persist generated development passwords once under ignored private storage with restricted permissions; never commit credentials or print them in reports. Obtain actual stable Keycloak subject IDs and bind application membership to those identities; usernames/email/display names are not authorization keys. A rerun must not duplicate users, rotate passwords, recreate a realm, or silently reinstate a deliberately revoked grant. Detect incompatible existing state and report it precisely.

Do not assume `--import-realm` reconciles an existing realm: startup import skips existing realms. Use the smallest supported scoped create/update/verification procedure and show that rerunning it is safe. Application/browser grants remain Code + PKCE; an administrative bootstrap path does not authorize a password-grant shortcut for acceptance.

### 5.3 TLS edge and startup

Route `/auth` and `/auth/...` deliberately to Keycloak, with matching public hostname and relative path configuration. Keep private HTTP backhaul only behind the trusted TLS entry; publish no extra host port. Preserve the complete trust-header overwrite policy on every new Nginx location, including the F01 inheritance regression.

Discovery must return JSON containing the expected canonical issuer/endpoints through real TLS. Mount only the public CA certificate into Go clients; preserve hostname verification and the existing leaf-key boundary. Do not follow token-provided `jku`/`x5u` URLs or replace issuer validation with the internal connection address.

The current entry waits for a healthy API. Avoid a cycle where the API waits for discovery through an entry that cannot start. Default to constructing the verifier without a required startup backchannel and using bounded lazy JWKS retrieval. Keep process liveness and the existing DB/schema readiness meaning explicit. Startup order is owned database provisioning/migrations → application/Keycloak server and entry availability → `make seed` for realm/client/users/membership → identity smoke for discovery and the login prerequisites. `make up` must not wait for a realm created only by the subsequent seed command. A database-ready API is not itself proof that login works. If another minimal dependency arrangement is selected, document and test it rather than hiding an infinite wait.

Unknown well-known routes and MCP protected-resource metadata retain a deliberate non-HTML reserved response until P03. Do not treat OIDC discovery as proof of MCP interoperability. Update smoke/entry expectations only for routes actually implemented.

### 5.4 Public runtime configuration

Add `GET /api/v1/auth/config` as a documented **public operational endpoint**, with `security: []` in OAS. It returns only `environmentId`, `serverUrl`, `realm`, `issuer`, `clientId`, and `apiAudience`, derived from the validated server configuration. It must not expose internal connection URLs, credentials, signing material, or administration settings. Use `Cache-Control: no-store` and an explicit closed response schema.

This one small endpoint keeps the same built web image usable across environments. Do not bake issuer/client/realm into `NEXT_PUBLIC_*` or make Next a token backchannel. Reuse the relative generated API client, check agreement with `/version`, and initialize browser authentication only after obtaining the selected runtime configuration.

## 6. Go authentication and authorization boundary

### 6.1 Access-token validation

Accept bearer access tokens only from the `Authorization` header on protected business routes. Never accept browser-supplied subject/action context, tokens in query strings, a cookie fallback, or an ID token as API authority.

Validate with the pinned library: allowed signing algorithm; signature from the configured issuer's trusted JWKS; exact issuer; required API audience, supporting the standard string/array forms; required expiration; not-before when present; nonempty subject; and the registered client/token-use profile actually issued by the selected Keycloak version. Document a small bounded clock-skew allowance. Do not blindly assume an RFC 9068 token shape or replace API audience validation with `azp`/client ID validation. The browser client and API resource are distinct.

Configure an explicit Keycloak audience mapper so API access tokens contain the environment's API audience. Do not assume a public browser client's token automatically has that audience. The API audience must not be added to ID tokens as an accidental shortcut. Keep any client allowlist environment-scoped and separate from database-owned business permissions.

Use bounded JWKS timeouts/cache/refresh behavior. Test a key rotation and an unknown key, plus a cold-cache retrieval failure. Reject unverified requests; no fail-open behavior. A known valid cached key may continue normal verification within the documented cache/token rules when the IdP is unavailable. Distinguish an invalid credential (`401`) from an actual inability to validate because the trusted dependency is unavailable (`503`, safe dependency error); neither may return contact data.

Synthetic signer fixtures can isolate signature/issuer/audience/time checks in unit/integration tests. Real Keycloak login and a real foreign-environment token are separate mandatory evidence; fixture signing cannot substitute for them.

### 6.2 Shared capability and current server policy

Expose only the implemented slice of the existing capability contract:

```go
// Application types, not generated wire DTOs or SDK objects.
type Service interface {
    GetContact(ctx context.Context, auth AuthContext, contactID string) (ContactView, error)
}
```

Use `capabilities/customer-service/public.go` as the public facade, with domain/application rules, required outbound ports, and PostgreSQL adapters in their documented directories. Manual wiring is sufficient. Do not add empty follow-up/execution/decision methods, unused repositories, or a generic policy engine.

Only trusted Go code constructs `AuthContext` from verified identity and current server-side authority. Treat it as immutable; never decode it from request JSON/headers or share a mutable action map across requests. The shared use-case path resolves current membership/grants for the invocation and enforces action, record, and field policy itself. Current grants must not widen any validated caller/client/delegation upper bound; effective authority is the intersection. Do not rely solely on HTTP middleware or a stale caller-provided action map, and do not discard a trusted upper bound while refreshing permissions. A future MCP/worker adapter must call the same protected operation; durable delegation itself remains P04.

Keycloak authenticates the subject/client. PostgreSQL and Go own product tenant membership, membership status, allowed actions, and record scope. Token role/tenant claims, selector values, UI visibility, and model output cannot create or widen permissions. A policy change in the database must affect a subsequent request using the same still-valid JWT. This does not claim retroactive cancellation of a request already authorized and in flight.

Use the smallest explicit policy representation: active membership, an action set, and `recordScope` of `all` or `assigned`. The illustrative role names below explain fixtures; do not reproduce a role-to-permission engine in Next or make an unverified JWT role the source of that policy.

### 6.3 Tenant selection and error semantics

The following are P02 defaults that resolve previously underspecified behavior. Record them in the contract/ADR amendment and test them.

- `GET /api/v1/me` returns the verified `subjectId`, current active `memberships` with `tenantId` and `actions`, and `selectedTenantId` (a tenant ID or `null`). With no selector: select the sole active membership; return `null` if there are zero or several. An authenticated user with no membership can receive this empty self-view.
- `X-Rdv2-Tenant` is an optional, bounded membership selector, never authority. For `/me`, an explicitly unauthorized selector returns a generic `403 tenant_forbidden` without revealing whether that tenant exists.
- For contact reads, omission selects the sole active membership. Several memberships without selection return `400 tenant_selection_required`; never choose the first row. No active membership, an unauthorized selected tenant, a foreign-tenant contact, an unassigned record, and a missing contact return the same safe `404 contact_not_found` representation.
- An active member lacking `contacts:read` receives `403 action_forbidden` before any record-specific disclosure. Removing an action is tested separately from revoking membership.
- Missing/invalid bearer authentication receives `401`; malformed wire input receives the contract's `400` validation problem. Preserve `422` for genuine domain validation when applicable rather than adding an unused body-validation framework.
- Preserve RFC 6750 bearer challenges. Missing credentials receive a Bearer challenge without fabricated diagnostic details; an invalid token can use `error="invalid_token"`. Do not mislabel database business permissions as OAuth scopes unless that mapping is explicitly defined.

Use one indistinguishable not-found schema/code/title for inaccessible and absent contacts. This is response-content non-disclosure, not a claim of constant-time execution.

## 7. PostgreSQL model, fixtures, and field projection

Add ordered goose migrations after the actual latest migration. Reuse the existing advisory locking, ownership guard, runtime/migrator separation, schema readiness, sqlc configuration, and pgx conventions. Give the read-only application slice only the new table privileges it requires. Keep bootstrap/seed credentials separate from application runtime.

Persist tenants, stable subject membership/status, action grants, record scope, and contacts with an explicit tenant key and `assigned_subject_id`. Use suitable keys/constraints so fixture assignments belong to the intended tenant. Every contact query is parameterized and tenant-scoped before returning a row; never fetch an unscoped contact and rely on Next to reject it.

Default to explicit SQL tenant predicates and application policy; introducing RLS is not required for this slice. If RLS already exists or is deliberately adopted, preserve it and test transaction-local context, runtime owner/BYPASSRLS behavior, and failure cleanup. Never set persistent session-level tenant state on a pooled connection.

Seed these three identities and three records, using actual Keycloak subjects and synthetic `.test` email addresses:

| Fixture | Membership / policy | Observable behavior |
| --- | --- | --- |
| `tenant-a-operator` | Active Tenant A; `contacts:read`, `contacts:read-sensitive`; `all` | Reads the two A records with email; cannot read B |
| `tenant-a-viewer` | Active Tenant A; `contacts:read`; `assigned` | Reads assigned A record; email is omitted; unassigned A is not found |
| `tenant-b-operator` | Active Tenant B; read + sensitive; `all` | Reads B with email; cannot select/read A |
| Contact A assigned | Tenant A, assigned to viewer A | Distinct synthetic name and email |
| Contact A unassigned | Tenant A, assigned to operator A | Distinct marker; inaccessible to viewer A |
| Contact B | Tenant B, assigned to operator B | Distinct marker to detect pool/UI/cache leakage |

Use stable synthetic UUIDs for contact/tenant fixture IDs unless the current contract already selects a different valid identifier. Verify identity bindings rather than guessing subject IDs from usernames. Add only test-controlled variants for missing action, suspended membership, zero/multiple memberships, and foreign environment. No administration UI or fourth permanent persona is necessary.

`ContactView` and the HTTP response expose `contactId` and `displayName`. `email` is an optional non-null string returned only with `contacts:read-sensitive`. For the viewer, **omit the property entirely**, rather than returning the value and hiding it, setting it to `null`, or returning a masked fragment. Do not expose raw rows, assignments, memberships, or unrelated internal fields. Authorized projection happens before serialization and telemetry.

Provide an explicit guarded `make seed ENV=<id>` if no equivalent exists. It reconciles only owned synthetic fixtures and verifies bindings. Running it twice must not duplicate data or reset credentials/permissions unexpectedly. Tests that mutate grants restore their own changes with bounded cleanup or isolated transactions; a failure must not be concealed by silently reseeding everything.

Prove persistence after an application/Keycloak restart and migration on retained P01 storage. Preserve the immutable foundation ownership row and existing evidence. Use one fresh task-owned target for first-bootstrap verification without removing retained volumes.

## 8. Browser and HTTP contract

### 8.1 Browser implementation

Wrap the official `keycloak-js` adapter behind a small client-only interface. Initialize it once for the mounted application, including React development double effects, and keep all access/refresh/ID tokens in memory. No token persistence in localStorage, sessionStorage, IndexedDB, application cookies, logs, URLs, or Next server state. Keycloak's own SSO cookies and transient state/nonce/PKCE transaction material are different from persisting application tokens; inspect the pinned adapter's behavior rather than writing a test that forbids all browser storage or cookies.

Use the standard Authorization Code flow with PKCE S256 enforced on the client/server, normal state/nonce validation, and exact callback/logout locations. Disable implicit and application password-grant shortcuts. Let the maintained adapter handle protocol details; do not implement OAuth yourself. The callback `/login/callback` must not collide with reserved `/auth` routing. Clean consumed callback parameters and show safe errors without exposing a code/verifier/token.

Before protected API calls, obtain a usable access token through the adapter's refresh mechanism and attach it to the same-origin generated client. Handle concurrent refresh through the adapter/small shared wrapper; avoid a refresh storm or infinite `401` loop. Test refresh success, refresh failure, logout, reload, and canceled/invalid callback state. A reload may obtain a new login through Keycloak SSO; it must not recover a token from application persistence. Logout clears local tokens and sensitive UI state even if the remote logout fails. Do not claim logout instantly invalidates every already issued JWT without a revocation mechanism.

Reuse the status shell and existing UI components. Add only login/logout, current subject/environment, validated tenant selection where needed, a contact identifier input or fixture selector, and a contact read result. Permissions displayed by `/me` are hints for presentation; Go still enforces every request. The existing Next process receives no database/Keycloak-administration credentials and performs no business authorization.

Clear previous contact/user data on logout, user/tenant/environment change, and failed authentication. Fence asynchronous authentication initialization, refresh, `/me`, and contact completions by the current authentication/context generation. A completion started before logout or a context change must not reinstall tokens, restore the previous subject, or repopulate cleared data. Use the adapter and a small wrapper rather than reimplementing OAuth. Use `cache: "no-store"` for protected fetches and `Cache-Control: no-store` on protected responses/errors. Do not add authenticated SSR, RSC payloads, a service-worker cache, or shared response caching for private data.

### 8.2 Canonical contract and adapters

Extend `contracts/http/openapi.yaml` and regenerate Go/TypeScript using the pinned P01 tooling. Define `Me`, `Membership`, `ContactView`, `AuthConfig`, selector/header rules, authentication requirements, errors, null/omission semantics, and closed object shapes. Keep wire fields camelCase and OAS 3.0.3; preserve the established RFC 9457 problem model and URN/type/code pattern.

Use the current runtime validator and safe error mapping. Generated DTOs do not replace authorization or runtime validation. Only the auth-config and existing operational endpoints are public; `/me` and contact reads require the API access token. A bearer security declaration in YAML is not itself a working verifier.

HTTP adapters map validated input into application types and map authorized views/errors back to transport values. Do not serialize sqlc rows, expose `AuthContext` as a client input, or import HTTP/Keycloak/pgx/generated types into capability domain rules. Keep generated outputs deterministic and detect modified, missing, and unexpected files. Direct shared-use-case tests must prove action/record/field policy before P03 attaches MCP.

## 9. Early telemetry and safe evidence

Extend P01's real OTel path to the protected HTTP request, authentication outcome, shared contact operation, and database boundary. Retain environment, runtime, service/release/source identity and W3C trace propagation. Reuse existing `slog` correlation. Show one allowed read and one denial with attributable trace/request correlation in the configured collector output; stdout configuration alone is not export evidence.

A browser login redirect sequence need not become one distributed trace across Keycloak. Record the login outcome and correlate the subsequent API read; do not invent a continuous OAuth trace or install Keycloak tracing solely for this gate. Use a narrowly bounded same-origin trace propagation path if browser spans are added; never propagate bearer tokens or identity claims through baggage.

Do not export Authorization/Cookie headers, passwords, tokens, authorization codes, PKCE verifiers, contact email, request/response payloads, or SQL parameter values. Inspect the actual Nginx and Keycloak logs as well as Go and browser output. Record the callback response mode; if a code can occur in a query, exclude raw query strings and referrer-derived sensitive values from access logs/evidence. Browser callback cleanup happens after the request reaches the edge and is not a log-redaction mechanism. Use stable operation/outcome labels. Do not use arbitrary subject/contact/tenant IDs as metric labels. Project-specific `rdv2.*` attributes remain documented custom attributes, not standard OTel names.

Disable secret-bearing HAR/storage-state/trace capture for login tests, or keep necessary raw diagnostics private/ignored and publish only sanitized evidence. Playwright traces and reports can contain network bodies even when terminal logs look safe. Test redaction with known synthetic sensitive markers; retain only sanitized claims/assertion summaries. Full durable audit/usage and LGTM investigation remain P05 work.

## 10. Implementation sequence and file responsibilities

Follow this order, adapting paths only when the actual checkout has an equivalent implementation. Proposed new files below are not claims that those files already exist.

| Step | Files/interfaces | Deliverable and verification |
| --- | --- | --- |
| **T01 — Recover baseline and establish conventions** | `CONTRIBUTING.md`, `CHANGELOG.md`, next free ADR, `AGENTS.md`, skill catalog/playbooks/wrappers, `commitlint.config.*`, root pnpm manifest/lock, hooks, convention scripts, validation-only CI | Verified adoption/ref inventory; a compliant P02 branch; positive/negative convention checks; mandatory skill loading; no new noncompliant commit. |
| **T02 — Materialize identity and upgrade storage** | `config/environments/`, `internal/platform/environment/`, version record, `platform/local/compose.yaml`, owned identity provisioning under `platform/local/` or `ops/`, `platform/entry/nginx.conf` | Concrete environment identity, owned persistent Keycloak database, exact discovery/audience/client settings; fresh and retained startup; idempotent bootstrap; trusted edge and header tests. |
| **T03 — Implement shared authorization/contact slice** | `database/migrations/`, `database/seeds/`, sqlc queries/config and generated adapters, `internal/platform/identity/`, `capabilities/customer-service/{public.go,domain/,application/,ports/,adapters/}` | Real policy/contacts persistence; current membership/action resolution; `GetContact`; focused failing boundary tests followed by passing minimal implementation. |
| **T04 — Expose HTTP and real browser login** | `contracts/http/openapi.yaml`, `apps/api/internal/{config,httpapi,httpgen}/`, `packages/api-client/`, `apps/web/app/` including callback/client components, existing UI | Deterministic generated contract, real Code+PKCE, operator/viewer/foreign-tenant flows, refresh/logout/reload, safe errors and private-data clearing. |
| **T05 — Prove isolation and correlation** | `tests/integration/`, `tests/e2e/`, `tests/entry/`, `tests/smoke/`, `internal/platform/telemetry/`, minimal evidence helper | Valid foreign-environment denial, targeted JWT cases, pooled connection reuse, policy changes with same JWT, race/cache redaction cases, actual correlated export. |
| **T06 — Final verification, documentation, and handoff** | Makefile/`ops/rdv2.sh`, affected ADRs/contracts/readmes, plan/status/evidence index, pt-BR report | Final source/build identity, required check results and convention audit, truthful matrix, warning resolution, reproducible demo and remaining activation/cleanup items. |

Preserve the existing migration `00001_foundation_ownership.sql`, generated foundation database code, status UI, and P01 regression tests unless a directly required adaptation is documented. Place new contact SQL in the capability adapter boundary where practical; do not refactor the working foundation solely to relocate files.

For each meaningful behavior: state its expected result, add a focused failing test when appropriate, implement the minimum change, and rerun the relevant check. Do not create tests that merely mirror generated code. Review each step's diff against this scope before making its compliant commit.

## 11. Command contract and acceptance

### 11.1 Reuse actual commands; add only the named missing interfaces

The inspected repository already implements the commands below through `ops/rdv2.sh`. Extend their applicable checks and document new targets in `make help`; do not invent a successful invocation.

```bash
make help
make doctor ENV=local-dev
make bootstrap ENV=local-dev
make generate
make check-generated
make check-conventions
make check
make build
make up ENV=local-dev
make seed ENV=local-dev
make status ENV=local-dev
make smoke ENV=local-dev
make test-integration ENV=local-dev
make test-entry ENV=local-dev
make test-e2e ENV=local-dev
```

`check-conventions` and `seed` are P02 additions unless an equivalent appears before execution. Add a read-only `make check-release RELEASE_VERSION=<version>` (or document one existing equivalent) for release-policy/descriptor/changelog validation; exercise it with isolated positive and negative fixtures without creating a tag or release. A template containing `pending` digests must fail a publication-ready check while remaining a valid explicitly labeled template.

Run `make trust` only as needed for the actual browser/client trust path, preserving the existing project CA. `make down ENV=<id>` preserves volumes and credentials. Add narrow auth tests to the existing integration/E2E entry points rather than a new test platform. A short P02 evidence wrapper may orchestrate them and retain individual exit statuses.

Run the final complete `make check` on the actual P02 code/dependencies. If the sandbox still cannot access the official vulnerability database, use an available authorized verification runner on the exact same source; preserve attribution to the tested SHA/content and run configuration. Do not reuse the old P01 success, disable the scanner, weaken TLS, or call a skipped check a pass. A real external access blocker keeps the affected P02 gate blocked while independent work continues.

### 11.2 Acceptance matrix

All criteria are mandatory for their stated scope. These new IDs do not replace historical P01-Axx or roadmap WS-Axx IDs.

| ID | Required observable proof | Main owner |
| --- | --- | --- |
| **P02-A01** | Correct current baseline, verified P01 ancestry, explicit decisions/defaults, real source/version inventory, no fabricated missing ADR question. | T01 |
| **P02-A02** | CONTRIBUTING, CHANGELOG, conventions ADR, catalog/playbook and readable pinned skills agree; every new P02 commit/branch passes; historical deviations are exact and frozen. | T01/T06 |
| **P02-A03** | Local/hooks/CI check valid and invalid branches/messages, every introduced commit, trailers/breaking markers, detached head, missing history and narrowed-range attempts; no default-ignore bypass. Rebase-only/linear-history settings and remote required-check activation are separately evidenced or explicit blockers. | T01/T06 |
| **P02-A04** | SemVer/tag/CHANGELOG/release validation passes its positive fixtures and rejects incompatible/missing/pending cases. No invented release, tag, date, publish, or promotion. | T01/T06 |
| **P02-A05** | Keycloak/database/realm/users and application fixtures work on fresh owned storage and retained P01 storage; rerun/restart retains identities and data, no credential rotation or ownership mutation. | T02/T03 |
| **P02-A06** | Real trusted TLS discovery/login assets/JWKS; expected canonical issuer; forwarded-header regression covers new routes; unknown metadata remains non-HTML; cold startup has no dependency cycle. | T02 |
| **P02-A07** | Real browser Code+PKCE S256 with exact redirect and state/nonce handling; authenticated operator read; refresh success/failure, callback error, logout and reload; no application token persistence. | T04 |
| **P02-A08** | Missing, malformed, wrong-signature, disallowed-algorithm, expired, future-not-before, wrong-issuer, wrong-audience, and ID-token substitution cases are rejected; security checks are independently exercised, not all masked by a bad signature. | T03/T05 |
| **P02-A09** | An unmodified token actually issued by a second Keycloak environment realm is accepted by its own test verifier and rejected by the selected environment API. It never reaches contact authorization as a trusted actor. | T05 |
| **P02-A10** | Operator/viewer/foreign-tenant results follow the fixture table; missing action gives `403`; current membership/action changes affect the next request with the same JWT; `/me` zero/single/multiple/invalid-selector behavior is deterministic. | T03/T05 |
| **P02-A11** | Viewer assigned read is `200` without the email property anywhere in body/DOM; viewer unassigned, missing, foreign-tenant and unauthorized-selector reads have the same safe `404`; operator A cannot read B. | T03/T04 |
| **P02-A12** | Force reuse of a pool connection (`MaxConns=1` or equivalent); alternate A→B→A, an error/cancellation, and absent/invalid context. No tenant authority or data survives incorrectly across requests. | T03/T05 |
| **P02-A13** | Direct `GetContact` invocation through the trusted shared boundary enforces the same action/record/field policy as HTTP; Next holds no database credentials or duplicated business rules. Future MCP methods are not stubbed in. | T03/T04 |
| **P02-A14** | OAS/runtime validation/generated clients agree; repeatable generation catches changed/missing/extra files; RFC 9457 errors/challenges/statuses/omission semantics are validated through the edge. | T04/T06 |
| **P02-A15** | Late auth initialization, refresh, `/me`, or contact responses cannot restore tokens/identity/data after logout or context change; runtime auth config matches `/version` and requires no environment-specific web rebuild. | T04/T05 |
| **P02-A16** | JWKS unknown-key/rotation and bounded cold-cache outage behavior are exercised; an unverified request never succeeds, and dependency failures are safe and recoverable. | T03/T05 |
| **P02-A17** | Actual allowed-read and denial telemetry carries correct environment/release/trace correlation; Nginx/Keycloak/Go/browser evidence contains no token/credential/code/email markers or unbounded identity metric labels. | T05 |
| **P02-A18** | Final production build, `make check`, applicable foundation/integration/entry/E2E checks, runtime-source identity, and fresh/retained verification are attributable and successful. | T06 |
| **P02-A19** | Affected documents/ADRs/status/plan/evidence/CHANGELOG are current; a pt-BR report maps each criterion to commands and evidence, gives a runnable demo, and states remaining limitations/remote activation/migration items accurately. | T06 |

For A09, a small second **identity-only** realm is sufficient; it is not a second full preview environment or a P06 lifecycle implementation. Acquire its token using a real supported Code+PKCE test flow, keep it in memory, verify its own issuer/audience/signature with a test verifier, and present it to the selected API. No test signing key or alternate issuer allowlist may be added to the application runtime verifier. Test wrong issuer and wrong audience independently with controlled signed fixtures as well.

For A18, do not rerun the entire historical P01 sequence without a reason. Preserve valid prior evidence; run the concrete regression checks affected by P02 plus mandatory final checks. A changed dependency or protected route requires new relevant evidence.

### 11.3 Failure and warning loop

Inspect actual stderr/stdout and exit status. Classify findings as introduced/regression, pre-existing unrelated, external dependency, or deliberately deferred work with an owning prompt. Fix P02 and governance failures with the smallest change, rerun the failed check, then rerun only affected regression gates. Preserve the original failure evidence and the corrective result.

Never substitute `tee`, `printf`, or formatter success for the actual command status. Keep bounded restoration after a fault test; restoration errors also fail the scenario. No `|| true`, ignored browser console errors, disabled TLS/JWT validation, fake statuses, suppressed lint, or weakening of tests to satisfy the matrix. Explain any pre-existing warning that remains; it must not conceal an unfulfilled mandatory criterion.

## 12. Evidence, completion, and handoff

Store sanitized evidence under:

```text
artifacts/evidence/v0.1.0/RDV2-WS-P02/<environment-id>/
```

Use a `repository` subdirectory at the prompt evidence root for convention checks that do not execute in a runtime environment. Label its environment/runtime as not applicable. Keep credentials, CA private keys, raw tokens, browser state, and secret-bearing diagnostics under ignored private storage.

The pt-BR report must include:

1. Prompt/revision, date/timezone, actual base/head or dirty-tree identity, repository/ref and changed files with reasons.
2. Environment ID/kind, local target, release/image/source identities, selected versions, and model mode `none/not_executed`.
3. Established decisions versus new P02 defaults; the conventions ADR and affected ADR amendments.
4. Commit/branch policy checks for the complete P02 range, skill sources/loading, legacy ref migration inventory, CI/required-check activation state, and any exact unresolved administrative action.
5. A01–A19 acceptance results with exact commands, exits, sanitized evidence paths, warnings, fixes, and remaining blockers. Keep these distinct from P01 and full-roadmap acceptance.
6. A short demonstration: start/seed, real operator login/read, viewer field/record denial, foreign-tenant denial, logout, and safe telemetry lookup. Give the local private credential-file location without exposing its values.
7. Documentation/CHANGELOG updates, no-release/no-cloud status, and the next concrete action. P03 remains unstarted.

Update `docs/execution/status.md`, `docs/execution/evidence-index.md`, `docs/delivery/implementation-plan.md`, applicable acceptance/traceability, README, CONTRIBUTING, CHANGELOG, architecture/contract documents, version records, ADR register, and used playbooks. Record why a reviewed document required no update when that is relevant. Do not rewrite historical reports to make them match a later success.

Use `planned`, `in_progress`, `implemented`, `verified`, `blocked`, and `deferred` accurately. Mark P02 `verified` only when all applicable mandatory criteria have reproducible evidence. If mandatory remote protection or a necessary ref migration is genuinely blocked, P02 is not `verified`: report implemented/tested product and local-governance portions and the exact remaining gap rather than claiming universal enforcement. Do not turn a deferred item into a hidden pass. Full WS-A03/WS-A07/WS-A08 and `v0.1.0` remain open for their later local/cloud portions.

Keep task-owned temporary resources identifiable. Preserve source, credentials needed to resume, retained volumes, test evidence, and published history. Follow the existing explicit-approval rule for destructive cleanup; report exact candidates after the work, without making optional cleanup a gate for delivering P02. Do not run broad prune/reset/clean commands or delete a branch merely because a replacement exists.

Start by reading current execution status, verifying the base, and reporting the short context/plan. Establish the conventions gate before the first new commit, then execute the bounded identity/contact work and finish with evidence.

## 13. Source and reference register

References were checked during refinement on 2026-12-05. Revalidate version-specific upstream APIs when pinning dependencies. Upstream documentation establishes behavior/guidance, not proof that RDV2 already implements it. All repository paths below are relative to `guiofsaints/rdv2-lab`; numeric snapshot prefixes are not repository paths.

### 13.1 Actual repository and retained history

- Inspected tree: <https://github.com/guiofsaints/rdv2-lab/tree/304864cefbc0a9138ed7a353f62e09048b1359ef>.
- Current-status source: <https://github.com/guiofsaints/rdv2-lab/blob/304864cefbc0a9138ed7a353f62e09048b1359ef/docs/execution/status.md>.
- P01 successful check: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395>.
- P01 check provenance: `artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT/supplementary-review/github-actions-47582551395/README.md`.
- Tested-source/final-head comparison: <https://github.com/guiofsaints/rdv2-lab/compare/4ade52374031c1f3c30112370f8c38935ef9ffc7...304864cefbc0a9138ed7a353f62e09048b1359ef>.
- Parent prompt/history: `prompts/RDV2-WS-P01.md`, `prompts/RDV2-WS-P01-CLOSEOUT.md` when present, P01 execution reports and evidence index. A saved closeout prompt is supporting history if its repository path is absent.

### 13.2 Project requirements and concrete implementation paths

| Source / paths | Relevance |
| --- | --- |
| `AGENTS.md`; `ROADMAP.md` §§2–9; `docs/delivery/implementation-plan.md`; `docs/delivery/acceptance.md` | Guided Engineering, languages, scope, states, local-first sequence, roadmap IDs |
| `docs/architecture/{technology-stack,monorepo,contracts,identity-and-security}.md` | Go/Next boundaries, capability facade, contracts, identity and authorization |
| `docs/architecture/adr/README.md`; ADR-0002; ADR-0004 A1; ADR-0005 A1; ADR-0008; ADR-0009; ADR-0010; ADR-0013 | Stack, current identity/profile decisions, telemetry, immutable releases, data and environment ownership |
| `docs/engineering/skill-catalog.md`; `docs/engineering/playbooks/{capability-api-mcp,evidence-handoff,observability-finops,release-recovery}.md`; `skills-lock.json` | Actual portable procedures and pinned skill provenance |
| `docs/engineering/agent-harness.md`; `docs/engineering/local-foundation.md`; `docs/reference/version-policy.md` | Implemented command subset, trust/setup, dependency version policy |
| `Makefile`; `ops/rdv2.sh`; `ops/evidence/p01-evidence.sh` | Existing command semantics and corrected evidence exit handling |
| `config/environments/local-dev.yaml`; `internal/platform/environment/`; `config/versions.lock.yaml` | Strict environment record, fixed application roles, pinned toolchains/PG18.7 |
| `platform/local/compose.yaml`; `platform/local/postgres/init-environment.sh`; `platform/entry/nginx.conf` | Retained-volume upgrade, startup dependencies, TLS/header/reserved routing |
| `contracts/http/openapi.yaml`; `apps/api/internal/{config,httpapi,httpgen}/`; `packages/api-client/src/{index.ts,schema.gen.ts}` | Existing HTTP/profile/client implementation |
| `database/migrations/00001_foundation_ownership.sql`; `database/sqlc/queries.sql`; `sqlc.yaml`; `internal/platform/database/` | Ownership and migration contract, generated pgx foundation |
| `apps/web/app/{page.tsx,status-panel.tsx}`; `apps/web/instrumentation{,.node}.ts`; `internal/platform/telemetry/telemetry.go` | Existing presentation/runtime configuration and real telemetry foundation |
| `tests/e2e/status.spec.ts`; `tests/entry/headers_test.go`; `tests/integration/{migration,readiness}_test.go`; `tests/smoke/smoke_test.go` | Regression locations to extend without weakening P01 |
| `releases/examples/candidate-template.yaml` | Template status, immutable candidate contract; not a published release |

### 13.3 Standards, guides, tools, and skills

| Reference | URL | Use in this increment |
| --- | --- | --- |
| Conventional Commits 1.0.0 | <https://www.conventionalcommits.org/en/v1.0.0/> | Message structure; project rules add required scope/trailer and bounded vocabulary |
| Keep a Changelog 1.1.0 | <https://keepachangelog.com/en/1.1.0/> | Unreleased, notable changes, release headings/categories |
| SemVer 2.0.0 | <https://semver.org/spec/v2.0.0.html> | Product/candidate versions and immutable version semantics |
| commitlint configuration | <https://commitlint.js.org/reference/configuration.html> | Config, custom rules, disabling default ignores |
| commitlint CI | <https://commitlint.js.org/guides/ci-setup.html> | Complete introduced-commit range; adapt examples to pins/read-only permissions |
| commitlint agent guidance | <https://commitlint.js.org/guides/ai-agents.html> | Skill use and explicit agent instructions |
| Official committing skill | <https://github.com/conventional-changelog/commitlint/blob/master/skills/committing-with-commitlint/SKILL.md> | Discovery URL only; pin an actual immutable commit/path/hash before use |
| Git ref validation | <https://git-scm.com/docs/git-check-ref-format> | Validate names in addition to the RDV2 regex |
| GitHub required checks/rulesets | <https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets> | Server-enforcement capability, permissions and required checks |
| Keycloak browser adapter | <https://www.keycloak.org/securing-apps/javascript-adapter> | Public client, Code/PKCE, memory tokens, refresh/logout and browser constraints |
| Keycloak hostname | <https://www.keycloak.org/server/hostname> | Fixed public URL and trusted backchannel distinction |
| Keycloak reverse proxy | <https://www.keycloak.org/server/reverseproxy> | `/auth` path, proxy headers, TLS termination |
| Keycloak database | <https://www.keycloak.org/server/db> | Server/database compatibility and persistence |
| Keycloak containers | <https://www.keycloak.org/server/containers> | Released image configuration; do not copy floating/example credentials |
| Keycloak import/export | <https://www.keycloak.org/server/importExport> | Existing-realm startup import behavior and safe provisioning |
| Keycloak administration | <https://www.keycloak.org/docs/latest/server_admin/index.html> | Audience mapper and client settings; use the selected release's matching guide |
| OpenID Connect Core | <https://openid.net/specs/openid-connect-core-1_0.html> | Identity, Code flow and token/callback semantics |
| PKCE | <https://www.rfc-editor.org/rfc/rfc7636.html> | S256 authorization-code binding |
| OAuth security BCP | <https://www.rfc-editor.org/rfc/rfc9700.html> | Redirect/PKCE/token security requirements |
| Bearer tokens | <https://www.rfc-editor.org/rfc/rfc6750.html> | Authorization header and authentication challenge semantics |
| JWT BCP | <https://www.rfc-editor.org/rfc/rfc8725.html> | Algorithm/issuer/audience/type validation and untrusted key URLs |
| HTTP semantics / errors | <https://www.rfc-editor.org/rfc/rfc9110.html>; <https://www.rfc-editor.org/rfc/rfc9457.html> | Preserve P01's normative status/media/problem profile |
| OpenAPI 3.0.3 | <https://spec.openapis.org/oas/v3.0.3> | Canonical wire contract; no unapproved 3.1 migration |
| Standards.REST | <https://standards.rest/> | Reference index; the underlying specifications govern |
| Next self-hosting | <https://nextjs.org/docs/app/guides/self-hosting> | Build-time public variables versus runtime configuration |
| PostgreSQL 18 row security | <https://www.postgresql.org/docs/18/ddl-rowsecurity.html> | RLS/owner/bypass limits if RLS is used; explicit predicates remain the minimal default |
| OTel Go / sensitive data | <https://opentelemetry.io/docs/languages/go/instrumentation/>; <https://opentelemetry.io/docs/security/handling-sensitive-data/> | Real propagation/export and data minimization |
| Playwright authentication | <https://playwright.dev/docs/auth> | Browser-context isolation and sensitivity of saved authentication state |

Do not copy an upstream example's floating versions, broad token permissions, disabled validation, release automation, or project-specific exceptions into RDV2 without reconciling them with this prompt and the actual pinned stack.