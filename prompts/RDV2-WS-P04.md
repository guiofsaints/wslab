# RDV2-WS-P04 — Durable Reference Journey

| Field | Value |
| --- | --- |
| Prompt ID | `RDV2-WS-P04` |
| Revision | `1.0` |
| Prepared | 2026-12-06 · America/Sao_Paulo |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Status | Refined execution specification; P04 implementation and acceptance remain unverified |
| Target | Local increment toward the `v0.1.0` walking skeleton |
| Dependency | P03 verified locally and integrated; inspect the actual checkout before execution |
| Repository / module | `guiofsaints/rdv2-lab` / `github.com/guiofsaints/rdv2-lab` |
| Inspected `main` | `cfe26c737be7ecb099e7f27b58cddfbe873bfe25` |
| Intended repository file | `prompts/RDV2-WS-P04.md` |
| Suggested work branch | `feat/rdv2-ws-p04-durable-journey`; validate against the current conventions |
| Model mode | `mock`: deterministic, explicitly labeled, no paid inference |
| Primary roadmap coverage | Local P04 portions of `WS-A05` and `WS-A06`; extends `WS-A04` and contributes to `WS-A03`, `WS-A07`, `WS-A08`, `WS-A13` |
| Next increment | P05, only after P04 evidence and owner review; do not start automatically |

## 1. Assignment and working agreement

Act as the lead/principal engineer responsible for context recovery, bounded architecture decisions, implementation, verification, and explanation. Implement one durable synthetic customer-service journey:

**Request → immutable proposal → authorized human approval, rejection, or expiry → scheduled internal follow-up or a safe terminal result.**

HTTP and MCP invoke the same application services. PostgreSQL owns business records, authorization, command identities, deadlines, decisions, attempt reservations, and effect uniqueness. Temporal owns durable orchestration, delivery of activities, waits, and timers. The dispatcher bridges committed outbox commands to Temporal.

This file is an execution prompt for a subsequent implementation run. Preparing or reviewing it does not execute P04, certify acceptance, integrate a branch, or authorize P05.

Follow the project loop: recover context → state assumptions and decisions → plan with checks → implement → inspect failures and fix causes → verify → report. Guided Engineering is the project's working convention; no additional methodology plugin is required.

Write code, comments, technical documentation, prompts, ADRs, commit messages, and CHANGELOG entries in English. Write owner-facing conversation, assessments, and report artifacts in pt-BR. Keep identifiers and sanitized evidence unchanged. Apply these rules to delegated work.

Before editing, give a concise pt-BR assessment separating observed facts, assumptions, selected defaults, and unresolved inputs. Explain material tradeoffs. Use a short plan with a concrete verification for each step. Resolve uncertainty from the checkout and primary sources first. Ask only when a missing input changes scope, authority, ownership, a destructive action, or an architectural decision that contradicts an accepted requirement. Pause that dependent operation and continue independent authorized work.

Keep the implementation small: one capability, one workflow type, two outbox command kinds, one deterministic provider, ordinary Temporal activities/signals/timers, and a small web journey. Every changed line must trace to this prompt or a directly affected contract. Preserve adjacent working code and pre-existing changes. Assign one writer to shared contracts, dependency locks, database migrations, and the environment under test.

## 2. Recover the actual baseline

### 2.1 Facts established during refinement

The repository and the P03 external closeout report were inspected on 2026-12-06. Recheck live state at execution time; historical observations are not assumptions about the new machine.

| Area | Observed fact / required treatment |
| --- | --- |
| Integration | PR #5 is merged. `main` was read back at `cfe26c737be7ecb099e7f27b58cddfbe873bfe25`. Integration was a normal fast-forward from `9a33641` at 13:40:23 -03:00. The report records the green main-push run `47674459796`. Preserve this baseline and inspect intervening changes. |
| Verification identity | P03's complete `make check` passed on implementation source `d4ae023` in run `47672750401`. Later `2c46258`/`cfe26c7` changes were documentation/evidence. Distinguish source under test, helper-workflow commit, checked PR head, and integrated head. |
| Status drift | `docs/execution/status.md` still describes P03 integration as pending. Correct the current summary from PR/readback evidence; preserve historical log entries. Do not ask again for P03 integration. |
| Cleanup | The external `RELATORIO-P03.md` §10 records owner approval at 14:04 -03:00 and completed cleanup of the listed worktrees/temporary paths. Branches, volumes, images, and evidence were retained. Do not reopen that decision or assume retained resources exist in a new container. |
| Existing capability | `capabilities/customer-service/public.go` implements `GetContact` only, with a Go-owned current membership/action/record/field policy. `authz.AuthContext` has private fields and defensive copies; preserve that design. |
| HTTP / MCP | OAS `3.0.3`; HTTP contract `0.2.0`. MCP Go SDK `v1.9.0`, protocol `2026-07-28`, stateless Streamable HTTP, JSON responses, `server/discover`. `contacts_get` is the only implemented tool. These are inherited decisions. |
| Local environment | `rdv2.environment/v1` records, repository key `github:1485075807`, environment-owned Compose stack and PostgreSQL server, protected ownership marker/row, one selected entry `https://localhost:8443`. Workflow/outbox entries are still `not_implemented`. |
| Current persistence | Application/Keycloak use pinned PostgreSQL `18.7`. Keycloak's database is `rdv2_identity`; inspect actual database inventory rather than copying an older fixed inventory. |
| New dependencies | Temporal server/Go SDK/schema tools are intentionally absent from the current version lock. P04 must select, pin, and verify them before claiming a real runtime. |
| Governance | ADR-0014 A2 governs integration. Server-side required checks/branch protection remain owner-deferred pending GitHub Pro; local checks and CI exist. Do not change this accepted deferral or claim remote enforcement. |
| Closed provenance issue | The old unsourced “API-governance ADRs 0013–0016 / OAS 3.1.2” claim is closed. Preserve the legitimate environment ADR-0013 and governance ADR-0014; do not invent missing ADRs or renumber them. |
| Cloud / release | No GCP application deployment or `v0.1.0` release is completed. P04 neither provisions cloud nor closes the release. |

### 2.2 Required reading and source precedence

Read applicable root/nested instructions and these actual paths before dependent changes:

- `AGENTS.md`, `ROADMAP.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`.
- `docs/execution/{status,evidence-index}.md`; P03 report/evidence; the external P03 report's integration/cleanup additions when available.
- `prompts/RDV2-WS-P03.md` and the P01/P02 closeout sections needed to understand existing safeguards.
- `docs/delivery/{implementation-plan,acceptance,traceability,risks-and-decisions}.md`.
- `docs/architecture/{contracts,identity-and-security,maestro-and-workflows,monorepo,technology-stack}.md`.
- ADRs `0004`, `0005`, `0006`, `0007`, `0008`, `0010`, `0011`, `0013`, `0014` and their amendments/index.
- `docs/engineering/agent-harness.md`, `docs/engineering/playbooks/{capability-api-mcp,evidence-handoff,repository-conventions}.md`, `docs/reference/version-policy.md`.
- `config/versions.lock.yaml`, `config/environments/`, `contracts/{http,mcp}/`, `contracts/check.go`.
- `Makefile`, `ops/rdv2.sh`, `ops/rdv2ctl/`, `ops/rdv2seed/`, `ops/evidence/p03-evidence.sh`.
- Actual capability/authz/database/environment code, migrations, Compose configuration, web session lifecycle, and HTTP/MCP/browser/integration tests.

Source precedence: latest owner instruction → applicable project instructions and accepted/amended decisions → verified implementation/evidence → roadmap and older planning sketches → external examples. External documentation explains technology; it does not override project authorization or contracts.

Inventory branch, HEAD, dirty changes, worktrees, running Compose projects, owned volumes, image/source labels, available resources, and the selected environment. Preserve other work. A reconstructed P03 fixture must be labeled as reconstructed, never called the original retained volume.

### 2.3 Repository workflow

Before branch/commit/push work, read `.agents/skills/rdv2-repository-workflow/SKILL.md`, `.agents/skills/committing-with-commitlint/SKILL.md`, `config/repository-conventions.json`, and ADR-0014 including A2.

Use valid branch names, repository-local hooks, allowed commit scopes, full commit-message checks, and `Refs: RDV2-WS-P04`. Add a substantive `Unreleased` CHANGELOG entry. Preserve source-ref safety, all-commit checks, event-specific CHANGELOG ranges, and build provenance.

When executing this prompt, finish authorized implementation, checks, documentation, and a reviewable branch/PR under that workflow. Integrating P04 into `main` requires authorization for this change under ADR-0014 A2; prior PR approvals do not apply automatically. Ask only after the exact checked result is reviewable. No force push, history rewrite, hook bypass, release tag, image publication, or destructive cleanup is authorized by this prompt.

## 3. Scope and explicit implementation decisions

### 3.1 Included / deferred boundary

| P04 must deliver | Remains in later prompts |
| --- | --- |
| Three new shared operations: request, execution read, web decision; two new MCP tools | Additional CRM features, connectors, notifications, generic agent builder |
| Real PostgreSQL transactions/outbox, dispatcher, real Temporal server/worker | KEDA scaling and cloud controller behavior |
| Immutable proposal, DB-clock deadlines, one accepted decision, durable due-time wait | Proposal editing/regeneration UI, multi-stage approvals, mandatory second-human approval |
| Deterministic `ModelProvider` through durable attempt/step/deadline controls | Live Vertex/GenAI adapter, paid usage evidence, study-wide live semaphore across environments |
| Minimal durable transition/audit events and attempt records needed to prove this slice | Complete audit/usage product, `GET /usage`, rate tables, full LGTM dashboards and collector-failure acceptance |
| Local failure injection, restart, duplicate/conflict and environment boundary tests | P06 complete lifecycle/switching/restore, P07 infrastructure, P08 remote/live/rollout acceptance |
| Narrow fixes for relevant inherited warnings and truthful documentation | Unrelated refactors, dependency upgrades, or rebuilding repository governance |

Do not defer the P04 safety primitives to P05. Attempt reservations, deadlines, replay-safe proposal persistence, approval arbitration, current authority before the effect, and effect uniqueness must already work here. P05 expands accounting, provider paths, observability, and the failure matrix around this foundation.

### 3.2 Selected defaults for this prompt

These are bounded implementation choices for P04, not claims about prior owner decisions. Record material choices as amendments before dependent implementation.

| Concern | Selected default |
| --- | --- |
| Journey | A fixed authorized contact read followed by one deterministic proposal generation; no open-ended autonomous loop |
| Business effect | One internal follow-up row referencing the approved revision; no external message/email/CRM write |
| Orchestration | One `FollowupWorkflow` using ordinary activities, decision signals, and durable timers |
| Temporal integration | API writes PostgreSQL only; a separate dispatcher calls Temporal; a separate worker runs activities |
| Local topology | Dedicated real Temporal engine per local environment, with environment-owned private workflow network and persistence |
| Namespace | `rdv2-<environment-id>`, completing the existing planned environment record |
| Task queue | `rdv2-<environment-id>-followups-v1` |
| Workflow ID | `rdv2:<environment-id>:followup:<execution-id>` |
| Workflow type / decision signal | Versioned workflow contract `FollowupWorkflow` / `followup.decision.v1` |
| Closed / running ID policy | Explicit `REJECT_DUPLICATE` / `FAIL`; surface an already-started error and verify identity |
| Human boundary | Authorized live user of `rdv2-web-<env>`; requester may be the same person; MCP/product agent/service actor cannot approve |
| Proposal revisions | One immutable revision for this increment; no in-place edits or regeneration endpoint |
| Initial `dueAt` | Accept a valid past/present value as “eligible immediately after approval”; future value must be within 24 hours of first DB acceptance |
| Model / agent | `mock`; versioned deterministic provider and `agents/followup-assistant/` definition; versions captured per execution |
| Delivery semantics | At-least-once delivery with durable request/event/effect deduplication; no global exactly-once claim |
| Local history retention | 72 hours for Temporal history; PostgreSQL deduplication/business records retained for the environment's study lifecycle |
| Local execution | One worker process and one concurrently executing activity; finite retries plus durable claims remain mandatory |

Preserve the fixed selected public origin and the P03 MCP profile. Extend the record parser explicitly; do not create an independent environment registry or introduce global default routing. Do not enable workflow retry policies, Signal-With-Start, Continue-As-New, Temporal Updates, Nexus, schedules, child workflows, or a second workflow engine merely for this slice.

### 3.3 Dependency and database compatibility gate

Researched release candidates as of this refinement are Temporal Server `v1.32.2` and official Go SDK `go.temporal.io/sdk v1.52.0`. They are published releases; their combination is still subject to the execution-time integration gate. Preserve Go `1.26.11` and the inherited MCP/Next/PostgreSQL application pins.

Before adding the runtime:

1. Verify the tagged SDK/server requirements, Go compatibility, advisories relevant to the chosen versions, and the exact official APIs used.
2. Resolve actual server and matching `temporalio/admin-tools` image tags; pin immutable digests and record their release provenance. Matching schema-tool/server versions are required. Do not invent tags or digests.
3. Verify PostgreSQL compatibility using primary documentation and the selected release. The retrieved test matrix documents PostgreSQL through major 16; it does not establish PostgreSQL 18 coverage. A `postgres12` plugin name or broad “12+” wording is insufficient proof of the exact combination.
4. The conservative local default is an additional environment-owned PostgreSQL `16.16` instance for Temporal persistence/visibility, with an exact verified image/digest. Keep existing application/Keycloak PostgreSQL `18.7` unchanged. Reusing PG18 requires stronger documented compatibility evidence plus the same runtime tests and an explicit recorded decision.
5. Initialize engine persistence and visibility schemas with the matched Temporal tooling, separately from application goose migrations. Bootstrap scoped namespace/routing idempotently. Keep engine/schema credentials separate from application and Keycloak roles.
6. Prove schema setup, server/worker readiness, start, signal, durable timer, and restart using the pinned combination. An SDK compile or `start-dev` process does not satisfy this gate.

Amend ADR-0006/ADR-0013 and the version/inventory documents to describe the local topology. It does not choose a multiplied cloud topology. Shared-cloud Temporal and its namespace authentication/authorization remain an explicit P07/P08 decision/gate within the existing study envelope.

If a candidate cannot be retrieved or fails compatibility, capture the error, select a supported released alternative only with a documented focused rationale, update the pins/contracts, and rerun affected gates. Never silently downgrade existing databases or claim a tested pairing from release dates alone.

## 4. Public contracts and shared application boundary

### 4.1 Surfaces

| Surface | Operation / authorization | Required behavior |
| --- | --- | --- |
| `POST /api/v1/followups` | `RequestFollowup`; `followups:request` and authorized contact context | Atomically accept request + start outbox; return `202` |
| `GET /api/v1/executions/{executionId}` | `GetExecution`; `executions:read` plus current tenant/resource policy | Return bounded application projection from PostgreSQL, independent of Temporal availability |
| `POST /api/v1/executions/{executionId}/decision` | `DecideFollowup`; registered web client, live user, `followups:approve` | Accept exact proposal revision and persist decision + outbox atomically |
| MCP `followups_request` | Same `RequestFollowup` service | Same validation, authority, idempotency and accepted execution |
| MCP `executions_get` | Same `GetExecution` service | Same visibility, safe state/result and errors |
| Existing `contacts_get` / contact HTTP read | Existing `GetContact` service | Preserve policy, field filtering and P03 behavior |

Keep `capabilities/customer-service/public.go` as the facade. Extend its existing `Service` with these application signatures, reusing `authz.AuthContext`:

```go
RequestFollowup(ctx context.Context, auth AuthContext, input FollowupRequest) (ExecutionAccepted, error)
GetExecution(ctx context.Context, auth AuthContext, executionID string) (ExecutionView, error)
DecideFollowup(ctx context.Context, auth AuthContext, input FollowupDecision) (ExecutionAccepted, error)
```

Use existing constructor/composition conventions. Add the minimum internal worker-facing facade/ports for `PrepareProposal`, `ResolveDecisionOrExpire`, `CompleteFollowup`, and guarded failure recording. They accept a validated execution reference and load persisted delegation; they are not public HTTP/MCP operations. Workflow adapters import the capability facade, not its repository implementation.

Define bounded application types before generated HTTP/MCP types. Domain/application/ports must not import Temporal, MCP, chi, OpenAPI-generated DTOs, pgx, or provider SDK objects. Preserve architecture checks.

### 4.2 Wire data and runtime validation

Canonical `FollowupRequest` fields are `contactId`, `instruction`, `dueAt`, `requestId`. Canonical decision body fields are `proposalRevision`, `decision`, `requestId`; the route provides `executionId`. Do not allow an independently conflicting body execution ID.

- IDs use the inherited canonical UUID format/validation. `requestId` is client-generated, retained across retries of the same command.
- `instruction` is 1–4,000 Unicode code points, valid UTF-8, at most 16,000 decoded UTF-8 bytes. Preserve instruction content exactly for semantic hashing; do not trim/normalize silently.
- Keep the P03 65,536-byte request envelope and 16,384-byte MCP result envelope. Validate serialized output against its byte bound, including JSON escaping.
- `dueAt` is RFC 3339 with an explicit timezone, normalized to UTC before storage/hash comparison. Accept at most six fractional-second digits, matching PostgreSQL microsecond precision, and reject finer precision rather than silently changing the instant. Shared fixtures cover equivalent offsets, a six-digit database round trip, and rejection of seven-or-more-digit fractions. Future values are at most 24 hours from the first acceptance clock. A past value never bypasses approval; it only removes the later scheduling wait.
- A duplicate of an already accepted request is compared to its stored canonical values; do not invalidate it by recomputing first-request relative-time rules against a later clock.
- `proposalRevision` is a positive integer; `decision` is exactly `approve` or `reject`.
- Missing/null/wrong-type fields, unknown properties, invalid dates/IDs, oversize inputs, and forged authority/routing/budget fields must have explicit rejected fixtures.
- No caller may submit `AuthContext`, subject/client/actor identity, granted actions, budget counters, model mode, namespace/queue, environment identity, deadlines, or an approval flag as authority. The validated tenant-selector header remains a selector, not a grant.

Preserve these wire states:

`requested`, `running`, `awaiting_approval`, `scheduled`, `succeeded`, `rejected`, `expired`, `failed`.

Use `failed` plus a stable safe error code for budget exhaustion, preparation expiry, revoked authority, and unrecoverable delivery/preparation failures. Do not introduce transport states such as `budget_exhausted` without a deliberate contract change.

`ExecutionAccepted` contains `executionId`, current `state`, and same-origin `statusUrl`. Both first acceptance and authorized exact replay return `202` with the same execution ID and `Location` pointing to that status resource. `202` confirms acceptance, not completed effect.

`ExecutionView` includes state, a safe error code when applicable, immutable proposal revision/content when authorized, approval deadline, accepted decision, allowed next actions, due time, resulting internal follow-up ID when successful, agent/model versions and mode, and trace correlation. Specify required/optional fields and bounds in canonical schemas. Omit absent fields consistently; do not expose raw instructions by default, internal claims, raw provider responses, stack traces, credentials, or hidden reasoning.

### 4.3 Idempotency identity and safe errors

Selected public request namespace: `(environment, tenant, operation, requestId)`. Persist the initiating subject, canonical request hash/version, execution ID, and original delegated ceiling with the command. Use a database unique constraint for arbitration.

Canonical hash material is versioned and explicit: operation, trusted environment/tenant/subject, normalized IDs/UTC due time, and exact decoded instruction. HTTP formatting, JSON property order, equivalent date offsets, and transport client type do not change a command's business identity. A retry through another authorized adapter by the same subject reuses the original execution and cannot widen its recorded delegation.

Authenticate and authorize before disclosing an existing command/result. Same scoped key and same canonical command return the original execution without new outbox, provider attempt, or effect. Changed content or another subject under the same scoped key is a conflict without leaking the other execution. Separate authorized tenants may use the same client UUID in their own namespace; that never permits reuse of another tenant's execution/workflow identity.

Decision command identity additionally binds execution, revision, decision, and verified deciding subject. The first valid decision wins. An identical replay returns the recorded decision/execution, including after the deadline or completion, without another outbox row. Repeated equivalent decisions under a new request ID may return the existing accepted decision only for the same authorized subject/revision/outcome. Atomically bind that new command key/hash to the existing decision in the durable command ledger, without creating another decision or outbox row; reusing that key with different content must then conflict. Test a new key replaying approval, followed by that same key attempting rejection: `409`, with unchanged decision/outbox. Different outcome, subject, or revision is `409` and does not replace the accepted decision.

Maintain inherited error ordering and concealment:

| Condition | HTTP / MCP treatment |
| --- | --- |
| Missing/invalid authentication or wrong issuer/audience | Existing `401` challenge/auth behavior; never successful tool data |
| Multiple memberships without selector | Existing `400 tenant_selection_required` |
| Authenticated caller lacks required action | `403 action_forbidden` before record-specific disclosure |
| Absent/inaccessible tenant execution/contact or record | `404` with a safe resource error |
| Malformed wire/schema input | Existing `400` / SDK invalid-parameters behavior |
| Valid shape but invalid business input | `422` with a stable safe code |
| Idempotency/decision/revision/terminal-state conflict | `409` with a stable safe code |
| Dependency temporarily unavailable | Existing safe `503` policy; not `401` or a false acceptance before commit |
| Unexpected fault | Sanitized `500` / tool error; no SQL, payload, token, or stack leak |

Extend the existing RFC 9457 problem model and `contracts/mcp/tool-error.schema.json` deliberately. MCP execution errors use the P03 `isError: true` convention; do not place an error in success `structuredContent`. Unknown/invalid tool arguments remain protocol errors according to the pinned SDK. Document exact new codes in schemas, fixtures and mapping tables.

### 4.4 MCP and identity extensions

Retain the P03 SDK, discovery lifecycle, OAuth Code + PKCE S256, resource audience, no-store policy, origin protection, entry routes, and TLS verification.

Extend environment validation/seed/client metadata with `followups:request` and `executions:read` as explicit optional MCP scopes alongside inherited scopes; request needed scopes for the P04 client journey. No `followups:approve` scope, approval tool, service credential, DCR, experimental OAuth feature, or alternate protocol profile.

Seed the new application actions for the existing synthetic operators; keep viewer write/approval denied and preserve multi-tenant fixtures. Scope grant is a client ceiling; current PostgreSQL membership/action/resource checks still decide access.

Publish canonical input/output/fixture files for both new tools in `contracts/mcp/` and extend `profile.json`/the mapper checks. `followups_request` is not read-only; it is idempotent only under the documented command key. `executions_get` is read-only. Tool hints do not grant permissions. Filter listing as supported and authorize every invocation, including direct calls to an unlisted tool.

Use the real SDK client and real browser PKCE flow in acceptance. Token injection is only a focused negative-test technique, not interoperability evidence.

## 5. Persistence and state-machine invariants

Use the existing per-environment application database, goose migrations, ownership checks, native pgx/sqlc conventions, and least-privileged principals. Allocate migration numbers from the checkout. Add new migrations; do not rewrite migrations already applied by P01–P03.

### 5.1 Minimum durable records

Choose table/schema names consistent with existing code, except the specified `integration.outbox`. Do not create a generic event-sourcing framework. The following durable information is mandatory:

| Record | Minimum invariant |
| --- | --- |
| Execution / request identity | Environment, tenant, subject/client, canonical request/hash version, contact/due time, initial authority ceiling, state/version, agent/model/workflow versions, preparation timing, safe failure/result |
| Proposal | Execution + positive revision, bounded content, content hash, versioned model/agent provenance, creation time, fixed `approval_expires_at`; immutable |
| Decision | One accepted decision per proposal, command identity/hash, deciding user/client, exact revision, database acceptance time, outcome; immutable |
| Attempt / budget | Execution/kind/ordinal, step identity, reserved allowance, owner/fencing identity, state, start/deadline, safe outcome or persisted result reference; unknown attempts remain spent |
| Effect | Internal follow-up with unique execution identity and the approved proposal revision/content reference |
| Transition/audit | Stable event identity, execution, environment/tenant, actor/client, action, revision, DB time and safe outcome; persisted with the corresponding business transition |
| Outbox | Transactional `workflow.start` or `workflow.decision` commands; durable leases, attempts and delivery outcome |

Use foreign keys and unique constraints that prevent mismatched environment/tenant/execution/revision associations. Every row/query is tenant/environment-bound even when physical database isolation already applies. Ensure database runtime permissions cannot change immutable proposal/decision content; test the chosen constraint/trigger/privilege enforcement.

No token is the durable delegation. Persist validated identity identifiers, the initiating effective action ceiling, resource/contact scope, agent allowlist/version, and the separate approval record. Never widen the original ceiling from later permissions.

### 5.2 Required transaction boundaries

1. **Request acceptance:** authenticate/authorize; arbitrate idempotency; insert execution, durable request identity, initial transition event, and one `workflow.start` outbox row in one transaction. Commit before returning `202`.
2. **Preparation start/reservation:** set first preparation start/deadline exactly once; reserve a durable attempt before its invocation. No provider/tool call occurs before reservation commits.
3. **Proposal publication:** persist validated bounded proposal, immutable revision, creation/expiry time and transition to `awaiting_approval` atomically. Re-entry returns the same stored revision/deadline. Before first publication, recheck attempt ownership and the preparation deadline using the DB clock under the publication lock; a stale/late completion cannot publish even if its provider call began in time.
4. **Decision acceptance:** under the arbitration rule in §6, insert accepted revision-bound decision, transition/audit event and one `workflow.decision` outbox row atomically.
5. **Effect completion:** under the execution lock and current authorization checks, persist or retrieve the one effect and set `succeeded`/result/audit atomically.

A rollback at any boundary leaves no half-intention. Outbox insertion failure is not successful business acceptance. A crash after commit is handled by durable lookup/replay; it is not a reason to create another command.

### 5.3 Monotonic state transitions

| Current state | Allowed transition / reason |
| --- | --- |
| `requested` | `running` when preparation is acquired; `failed` for a guarded unrecoverable start/preparation failure |
| `running` | `awaiting_approval` when the immutable proposal commits; `failed` for bounded preparation failure |
| `awaiting_approval` | `scheduled` for approved work; `rejected` or `expired` from the authoritative resolver; `failed` for a proven policy/failure outcome |
| `scheduled` | `succeeded` when the internal effect commits; `failed` if current authority/policy no longer permits it or bounded completion fails |
| Any terminal state | Return its existing outcome; never reopen, regenerate proposal, apply another decision, or create another effect |

For immediate approved work, `scheduled` may be brief. No second approval-expiry timer applies after an approval was accepted in time. Waiting for `dueAt` is independent of preparation and approval deadlines.

Guard transitions with row locks or conditional state/version updates. A delayed activity, duplicate timer/signal, delivery error, or stale failure handler must never regress state or overwrite committed success. The business effect and terminal application projection agree even if Temporal completion acknowledgment is lost.

## 6. Immutable proposal and human decision arbitration

### 6.1 Meaning of independent approval

An independent approval is a separate authenticated, authorized web-client command against the exact persisted proposal. It is independent of product-agent/MCP authority. It does not require a second human subject in this single-owner study.

Require a verified user actor and registered `rdv2-web-<env>` client in addition to current `followups:approve` and resource policy. A forged `clientId`/`actorKind` field or token from the MCP client cannot pass. Extend the existing immutable auth context narrowly if a verified client/actor accessor is needed; do not replace it with caller-controlled fields.

The same synthetic operator may request through MCP and later approve through the web. The model cannot approve, choose another tenant, mutate the proposal or its deadline, grant actions, or call infrastructure/shell/network tools.

### 6.2 Arbitration algorithm

Both the decision endpoint and internal `ResolveDecisionOrExpire` operation use the same database row/lock order and transition rules. Signals contain only notification references.

1. Acquire the execution/proposal arbitration lock and validate environment/tenant/revision.
2. If a terminal outcome or accepted decision already exists, resolve its identity/replay/conflict before considering a new deadline.
3. Sample authoritative database wall-clock time **after acquiring the lock**, e.g. a separate `SELECT clock_timestamp()` on the transaction. Do not use transaction-start `now()`/`CURRENT_TIMESTAMP` for this comparison; lock waits can cross the deadline.
4. Accept a new valid decision only when sampled `accepted_at < approval_expires_at`. Equality is expired. Use that same sampled instant in the accepted record.
5. Persist decision + outbox only on successful commit. The acceptance instant is the DB arbitration instant of that subsequently committed transaction, not browser click time, request arrival, signal time, or a claimed client timestamp.
6. The timeout resolver first reads any committed accepted decision under the same lock. An in-time accepted decision wins even if commit or signal delivery is observed after the deadline. A rolled-back decision wins nothing.
7. With no accepted decision and DB time at/after the deadline, atomically establish `expired` and its audit event. Otherwise return `pending` plus the remaining wait/deadline; do not expire early or spin on repeated already-fired timers.

Keep lock transactions short and free of network/model calls. `SKIP LOCKED` is appropriate for outbox claiming, not for skipping the specific proposal being arbitrated.

Duplicate identical decisions, changed request payloads, concurrent approve/reject, stale revisions, a transaction that starts before expiry but acquires its lock after expiry, and an in-time decision whose signal is deliberately delayed must all have focused tests.

### 6.3 Revalidate authority before the effect

After approval and any due-time wait, reconstruct trusted execution context from persisted identity/delegation, then check current initiating membership, permitted actions, contact/resource scope, initial ceiling, and the captured agent allowlist. Also verify that the accepted web approval is still authorized under the approving user's current permission/resource scope.

A later promotion must not broaden a pending execution. A revocation committed before the effect's authorization/commit boundary must prevent the effect. Evaluate permission/resource facts within the final transaction or use a concrete compatible locking/version rule; document the linearization point when a revocation races the commit. Do not retain a permissive in-memory policy snapshot across the wait.

Expired initiating access tokens and closed browsers do not cancel accepted work. Token expiration is distinct from current membership/action revocation. No token is stored or refreshed by the workflow.

## 7. Dispatcher, leases, and durable deduplication

### 7.1 Outbox and delivery profile

`integration.outbox` includes at least:

`id`, `environment_id`, `tenant_id`, `execution_id`, `kind`, `payload_version`, `payload`, `status`, `attempts`, `lease_until`, `available_at`, `created_at`, `delivered_at`, `last_error_code`, and an enforceable lease-owner/token or monotonically increasing generation.

Kinds are exactly `workflow.start` and `workflow.decision`. Statuses are exactly `pending`, `inflight`, `delivered`, `dead`. Payloads contain opaque references and bounded validated metadata, never bearer tokens, instruction/proposal bodies, or provider credentials.

Selected local defaults: claim one command at a time; poll interval 1 second; lease 30 seconds; individual Temporal RPC timeout 5 seconds; at most 10 persisted delivery attempts; exponential retry from 1 second capped at 30 seconds. Record these as a single small study delivery profile, not a general retry framework. A test profile may shorten timing but must be visibly separate from default-runtime evidence.

1. Transactionally claim due pending rows or reclaim expired inflight leases using `FOR UPDATE SKIP LOCKED`, environment predicates, persisted attempt increment and a new ownership token.
2. Commit the short claim transaction.
3. Verify command/execution/routing identity and current lease ownership/validity immediately before delivery outside the transaction. If the lease is already expired or lacks the RPC time allowance, return to safe reclaim rather than send under it. Stable command identity still makes an unavoidable process-pause/RPC overlap safe.
4. Acknowledge, reschedule, or dead-letter only with matching ownership, inflight state, and an unexpired lease checked against DB time. A reclaimed or expired lease fences out a stale dispatcher.
5. Recover expired leases after a process crash. No reset of attempts on restart. Permanent malformed/mismatched commands become visible safe failures; transient errors use finite retry.
6. Before exhausting an uncertain delivery, reconcile against the durable execution/command result. Already committed success must remain success.
7. A start command that cannot be delivered may produce a guarded `failed` business outcome, which also prevents a late worker from applying an effect. A dead decision-delivery row must not overwrite an accepted decision; the workflow's deadline resolver still loads that committed decision. Surface delivery failure separately.

Do not hold database locks while waiting on Temporal. Do not mark delivered before the RPC outcome/known-result check. Acknowledgment loss after a successful RPC must be safe.

The backlog view/query counts pending and inflight commands, including leased work and scheduled retry backlog. Keep dead count/age inspectable separately. KEDA, scaler credentials and zero replicas are later work; P04 runs its dispatcher continuously.

### 7.2 Start identity, retention, and signal semantics

Start options explicitly set closed-ID reuse rejection and running-ID conflict failure. Inspect the pinned Go SDK's `WorkflowExecutionErrorWhenAlreadyStarted` behavior so an existing workflow is not silently accepted without validation.

On an already-existing response, verify the expected execution, environment, tenant, canonical request hash/version, workflow ID and recorded run identity. Inspect trusted engine start metadata when needed to bind an initially ambiguous response; use the canonical start payload and durable mapping. A mismatched identity is a conflict, not successful dispatch.

PostgreSQL is the deduplication authority beyond engine history retention:

- Before every start delivery, inspect durable command/execution identity and terminal state.
- A valid terminal execution is resolved without issuing another start, even if engine history has disappeared.
- Retain immutable execution/request/event/effect records for the study lifecycle.
- Deduplicate decision commands at the workflow/application boundary. Signals wake the resolver; their contents never grant approval.
- Deliver a decision with `SignalWorkflow` against the recorded execution/run. No Signal-With-Start fallback.
- A missing engine run for a nonterminal execution is a bounded delivery/recovery failure. Do not silently allocate a new execution or run and reset limits.
- Redelivered valid commands after completion resolve to the recorded terminal result. Invalid/mismatched commands are denied even when the named execution is terminal.

Use injected post-acceptance crashes to prove real duplicate RPC safety. Use a port-level history-unavailable fixture to prove terminal deduplication without deleting real history or waiting 72 hours; identify that evidence separately from real runtime tests.

## 8. Temporal workflow, activities, and durable budget foundation

### 8.1 Workflow implementation

Use official `go.temporal.io/sdk`. Keep the workflow in a focused adapter package beneath the capability; keep `apps/worker` a composition root.

Workflow logic uses SDK time, channels/selectors, timers, and replay-aware logging. No SQL, model/HTTP/MCP calls, native sleeps/goroutines, wall-clock calls, random UUID generation, or unsorted map iteration in workflow code. External work is in ordinary activities using `context.Context`.

The workflow's bounded input is a versioned reference carrying environment, tenant, execution, initiating subject, agent/workflow version, and command/request identity hash where needed for verified start deduplication. A decision signal carries command ID, decision-record ID and proposal revision, bound to that execution. Never serialize either Go context, credentials, full contact records, instruction, proposal text, provider results or hidden reasoning in history. Activities return IDs, state, revision, timing and bounded safe outcomes.

Sequence:

1. Load/validate execution and its original delegation via an activity; return recorded terminal result if already terminal.
2. Prepare and persist the immutable proposal through the bounded application preparation service.
3. Wait for `followup.decision.v1` or the persisted approval deadline using SDK primitives.
4. On either path call the same `ResolveDecisionOrExpire` activity; ignore/deduplicate invalid or irrelevant notifications without accepting them as authority.
5. For `pending`, wait for the authoritative remaining interval; for rejection/expiry, return the persisted zero-effect result.
6. For approved work, persist/reuse `scheduled` and wait until the original `dueAt` if still future. Replays/retries do not compute a fresh due time.
7. Call the protected completion activity. It rechecks DB time and authority, returns a still-pending due time if needed, or commits/retrieves the one effect/result.
8. Resolve bounded failures through guarded application failure recording. A later failure cannot downgrade committed success.

The 90-second preparation deadline is not a workflow-execution timeout. Approval and due-time waits are separate. Do not impose a short workflow timeout that abandons a scheduled execution without a truthful durable outcome.

### 8.2 Activity retries and overlap

Define explicit finite `RetryPolicy` and relevant `StartToCloseTimeout`/`ScheduleToCloseTimeout` for every activity class; do not inherit unlimited retry defaults. Use non-retryable typed failures for invalid input, permission denial, stale decisions, expired preparation, and exhausted budget. Database/transient engine errors may retry within documented bounds.

Use at most three attempts for a preparation activity and at most five for short DB-only resolver/completion activities as the local profile. Timeouts must fit the actual operation: provider invocation ≤30 seconds and remaining preparation time; DB-only work uses a bounded short operation timeout. Retry bookkeeping never replaces the separate durable model/tool counts.

A timed-out activity may still be running. Honor cancellation, bound downstream calls, and use durable claims/fencing to prevent a stale attempt from committing a proposal, refunding budget, or overwriting a later attempt. A single process and activity concurrency of one do not prove distributed exclusion.

Keep workflow history replay-compatible. Pin agent/prompt/workflow versions at request acceptance; do not hot-reload an in-progress execution. Include a focused replay check against a sanitized real history produced by the final workflow when practical with the pinned SDK.

**Failure-finalization outage:** if the database stays unavailable through the finite retries for both normal work and guarded failure recording, finish the engine run with a safe typed `projection_reconciliation_required` failure carrying only the execution reference and reason. Preserve that inspectable engine evidence; do not claim a persisted application terminal result. Once the database is reachable, `make status` must expose the closed-run/nonterminal-projection discrepancy for known executions through a bounded operator diagnostic.

Provide `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` as a narrowly scoped local administrative recovery command through the existing command layer. It verifies environment/ownership and the recorded engine run's terminal identity, then locks the execution. It returns an already committed terminal/effect result unchanged; otherwise it records a safe `failed` outcome such as `workflow_finalization_failed` and its audit event, without creating an effect, changing an accepted decision, starting a run, or resetting budgets/deadlines. An active, mismatched or unverifiable run is refused. Use the same application transition logic, no public endpoint or continuous reconciliation service. Repeat invocation is idempotent. Verify a database outage that outlasts failure-finalization retries, recovery, and this command; label the period before reconciliation honestly.

### 8.3 ModelProvider and attempt accounting

Implement provider-neutral `ModelProvider.Generate(ctx, ModelInput) (ModelResult, error)` in `internal/platform/maestro`, with a deterministic adapter and explicit bounded types. Define the trusted `ToolInvoker` only for the registered contact-read operation; it invokes the capability's public application service in process. Do not add an internal HTTP hop.

The fixed P04 path uses authorized non-sensitive contact fields and produces bounded synthetic follow-up content. Model output is validated before proposal publication. The model cannot change contact, environment, tenant, due time, approval policy, allowed tools, budgets or authority. Keep any test fault behavior in isolated test fixtures, never a public bypass parameter.

Persist the following inherited defaults:

| Limit | P04 value / rule |
| --- | --- |
| User instruction | 1–4,000 Unicode code points |
| Model attempts | At most 3 per execution, including failed/uncertain attempts |
| Tool attempts | At most 3 per execution |
| Combined model/tool steps | At most 6 |
| Model output allowance | At most 512 tokens per call; deterministic fixture units are explicitly synthetic |
| Model call timeout | At most 30 seconds and remaining preparation time |
| Preparation deadline | First preparation DB time +90 seconds, persisted once |
| Human decision deadline | Proposal publication DB time +300 seconds, persisted once |
| Worker activity concurrency | 1 in the selected local worker process |

Atomically reserve the attempt/step/output allowance and claim ownership **before** calling the provider/tool. Execution-wide counters and the first deadline survive every activity retry and process restart. Persist successful bounded results so retries reuse them without another call or charge.

A crash after reservation consumes the reserved attempt even if invocation outcome is unknown. Never refund an uncertain attempt. A new physical retry needs a new ordinal/reservation and remaining time; the same attempt is not invoked twice. A stale completion cannot replace the winner. Stop with a safe `failed` reason when counts or preparation time are exhausted.

Record a conservative per-call output reservation and synthetic mock usage/result identity here. P05 completes live tokenizer/cost/rate-table accounting and global live concurrency. P04 must not claim measured paid tokens/cost, a distributed study-wide live limit, or live-model quality from deterministic fixtures. No provider SDK is needed for this increment.

### 8.4 Internal effect uniqueness

Enforce a database unique key on the environment/execution business-effect identity. Do not implement uniqueness as an unguarded “SELECT then INSERT”.

Inside the protected final transaction, resolve terminal state, verify the accepted immutable revision/current authority/due time, and insert or retrieve the internal follow-up. An existing effect must match the expected execution and approved revision/content identity. Persist success, result reference, and transition/audit together.

Crash after commit but before activity completion acknowledgment must return the same effect on retry. If success already committed, a later revocation prevents future work but cannot retroactively relabel that committed effect as absent. For rejected/expired/denied executions, the persisted effect count is zero.

## 9. Environment enforcement and runtime integration

### 9.1 Local isolation contract

Extend `rdv2.environment/v1` deliberately with concrete implemented workflow/outbox/model fields, validation, tests and configuration version. Keep `source.ref: from-build` for local profiles and actual image source labels. Keep preview identity stable across commits, only main permanent, and examples for later staging/main honest.

Derive namespace/queue/workflow ID from trusted configuration as specified in §3.2. Include environment identity in commands, rows, activities, telemetry, and validated execution references. A payload-supplied identity cannot override runtime configuration or database ownership.

The selected physical local boundary is:

- One environment-owned engine and its PostgreSQL persistence/visibility service.
- A private internal Compose workflow network with only the engine, worker, dispatcher and scoped bootstrap/test tooling.
- No published gRPC/admin/UI port, host network, shared external workflow network, Docker socket mount or privileged application container.
- API/web cannot access the workflow frontend; they need application database/service paths only.
- Separate DB roles/secrets for Temporal schema and runtime use; application runtime/migrator/Keycloak identities cannot administer engine persistence.
- Worker/dispatcher validate environment/routing/database ownership before claiming/polling. No global default namespace/queue.
- An environment B fixture can run headless private infrastructure for negative probes while only environment A owns `127.0.0.1:8443`.

Test a probe from A's actual worker/dispatcher network against B's resolved frontend address, not only its DNS name. Also prove wrong-environment payloads/commands, database credentials/ownership, namespace/queue configuration and tenant references fail before protected processing.

Namespace naming alone is not authorization. These tests prove the selected local network/application boundary, not resistance to the trusted Docker administrator and not shared-engine/cloud authorization. P06/P07/P08 must reconcile any shared topology and repeat isolation evidence with real namespace authorization.

### 9.2 Lifecycle, readiness, and source identity

Extend `make build` and release/source descriptors to include worker/dispatcher images with the same exact source identity and release as API/web/entry. No ad-hoc untracked images used for the accepted journey.

Extend the existing command path rather than a parallel orchestrator:

- `bootstrap` creates needed environment secrets once, without replacing existing passwords or ownership.
- `up` applies application migrations and separate Temporal schema/bootstrap work in safe serialized order, then waits for the workload's real readiness.
- API readiness reflects ability to validate/commit/serve application work. A temporary Temporal outage can leave API acceptance/read available through the outbox; surface degraded delivery without lying that the worker is ready.
- Worker/dispatcher readiness checks their actual database/schema/routing/engine requirements. Process liveness does not depend on model or Temporal availability.
- `status` identifies environment, source/release, namespace/queue, model mode, component readiness and bounded outbox/dead status.
- `down` stops containers and preserves all volumes, secrets, evidence and engine history. No `down -v` or automatic resource deletion.

Verify a P03→P04 retained-data upgrade and a fresh environment. Provision new engine resources explicitly even when PostgreSQL init directories no longer run on an existing volume. Re-running startup/seed/migrations must preserve P03 data, users, clients, ownership and existing grants except intentional additive changes.

## 10. Web journey, observability, and inherited findings

### 10.1 Minimal browser experience

Extend the existing authenticated web shell using the generated API client and existing components/session machinery:

1. Select an authorized synthetic contact, enter instruction and due time, submit one command with a stable UUID.
2. Display execution state, environment and `mock` mode.
3. Show the exact immutable proposal, due time and approval deadline, with explicit copy that the action creates an internal study follow-up.
4. Offer approve/reject only when the server returns allowed next actions; submit exact revision and a stable decision command UUID.
5. Display scheduled/terminal result and the resulting follow-up ID when successful.

Use bounded polling of `GET /executions` with backoff/visibility/unmount cancellation as needed; no SSE/WebSocket infrastructure. Preserve the P02-A session epoch/retirement behavior: logout, tenant change and unmount invalidate pending responses, clear private execution/proposal state, and prevent late responses reappearing. A transport retry/double click keeps the same command identity; changing the draft creates a new command.

The web UI is not an authorization boundary. It must not execute business workflows in Next, store bearer tokens in browser storage, use authenticated SSR/Server Actions/BFF, or persist instruction/approval credentials in URLs. Reload/re-login can fetch the same authorized execution; closing the browser must not lose work.

### 10.2 Minimal correlation and durable evidence

Extend existing structured logging/OTel instrumentation with environment/release, execution, workflow/run, command and attempt correlation. Use bounded label values; execution/tenant identifiers are not unbounded metric label dimensions. Workflow replay must not duplicate business audit/usage records.

Capture minimal durable transition/audit/attempt events at their transaction boundaries. They must be useful when traces are absent, but full audit/usage APIs, dashboards and P05 failure acceptance remain later. Propagate trace identifiers through a whitelisted bounded context only; no token or arbitrary baggage in outbox/history.

No instructions, proposal/contact content, sensitive fields, auth headers, refresh tokens, client secrets, CA keys or raw provider responses in logs/traces/history/evidence. Safe summaries may contain synthetic opaque IDs and bounded codes.

### 10.3 Carry forward and fix actual warnings

| Inherited item | P04 handling |
| --- | --- |
| P03 F01 API query leakage | Fixed in `d0adfdb`. Preserve its regression test and scan; do not relabel it unresolved. |
| P03 F02 web query residual | The external report says web instrumentation still records query strings even though normal OAuth uses fragments. Reproduce with a synthetic marker, then apply the smallest web telemetry redaction fix relevant to the extended journey. Verify exported attribute values and span names as applicable. Changing only the test URL is insufficient. |
| P03 W01 transient discovery `503` | Preserve the bounded readiness wait for metadata/entry replacement. A bare rerun without diagnosis is not proof that a race is fixed. |
| Sandbox `vuln.go.dev` restriction | A new full check needs evidence for the final source on a permitted runner. The P03 green check does not certify new P04 code. Do not disable vulnerability scanning. |
| Stale current status and global workflow examples | Correct the current P03 integration/cleanup summary and replace active global `rdv2-study` routing examples with the explicit P04 environment derivation, preserving historical notes. |
| Temporal/PG18 compatibility uncertainty | Resolve the explicit gate in §3.3; do not weaken readiness, schema checks or version pins. |

Record findings with reproduction, root cause, changed paths, before/after checks, and residual scope. Do not “fix” unrelated historical issues or suppress warnings with blanket ignores.

## 11. Implementation sequence and file ownership

Before coding, reconcile this file map with the actual checkout. Existing paths below were observed; new package/file names are proposed responsibilities, not claims that files already exist. Keep one writer per shared contract/lock/migration; delegate independent review or disjoint implementations after interface agreement.

| Area | Existing paths to extend | New bounded responsibilities |
| --- | --- | --- |
| Application contract | `capabilities/customer-service/{public.go,application/,domain/,ports/,adapters/postgres/}` | Request/read/decision, durable execution/proposal/effect, worker-facing operations and transaction ports |
| Identity | `internal/platform/authz/`, `internal/platform/database/`, `ops/rdv2seed/` | Verified web-client/actor checks, current authority and durable delegation ceiling |
| Durable model harness | New `internal/platform/maestro/` and `agents/followup-assistant/` | Provider-neutral types, deterministic adapter, versioned fixed preparation and durable reservations |
| Temporal | New capability Temporal adapter and `apps/worker/` | One workflow, activity adapters, composition/main, nonroot image |
| Outbox | New `internal/platform/outbox/` and `apps/dispatcher/` | Concrete leased command delivery; reuse capability-facing validation, no generic message bus |
| Public adapters | `apps/api/internal/{httpapi,mcpapi}/` and API composition | Thin request/read/decision mapping; two new MCP tools |
| Schemas / generation | `contracts/http/openapi.yaml`, `contracts/mcp/`, `contracts/check.go`, `packages/api-client/`, `sqlc.yaml` | Canonical DTOs/schema mappings/fixtures and generated outputs |
| Data | Actual `database/` migrations/queries and DB adapter paths | Additive ownership-safe migrations, deduplication/lease/fencing constraints, minimal transition records |
| Local runtime | `platform/local/compose.yaml`, new `platform/local/temporal/`, `config/environments/`, `config/versions.lock.yaml` | Private engine/persistence, matched schema/bootstrap jobs, actual routing/secret references |
| Web | `apps/web/app/` session/client components; `apps/web/instrumentation.node.ts` | Small execution/proposal/decision UI, polling lifecycle, narrow query redaction |
| Checks / evidence | `Makefile`, `ops/rdv2.sh`, `ops/evidence/`, `tests/{integration,mcp,e2e}/` | New workflow gate, durable tests, fault/restart scripts and sanitization |
| Documentation | Affected architecture/ADRs, delivery/status/evidence, version/command guides, `CHANGELOG.md` | Exact implemented state, commands, limits, failure evidence and handoff |

### T01 — Reconcile baseline, contracts, and runtime decisions

- [ ] Read/record actual source/status/resources, distinguish historical and current observations, and preserve other work.
- [ ] Record the selected local topology, routing, dependency/PG compatibility, authority boundary and state transitions in affected ADR amendments.
- [ ] Extend canonical schemas/fixture/error definitions and agree on application/worker interfaces before parallel coding.
- [ ] Define new environment/model fields and dependency pins; validate records and generate deterministic clients.
- [ ] Verify: inherited `make check-contracts`, `make check-generated` and environment tests; declared topology/version matrix has no invented digest or unsupported success claim.

**Gate:** an implementation-ready contract and source/version identity, with P03 behavior preserved.

### T02 — Durable application transactions and authorization

- [ ] Add targeted failing integration tests for atomic request/outbox, duplicate/conflict, immutable proposal, decision/outbox rollback, deadline lock race and final-effect uniqueness.
- [ ] Implement additive migrations, repository queries/transactions, facade methods and narrow auth-context accessors.
- [ ] Implement the shared decision/expiry arbitration and guarded state transitions.
- [ ] Verify: real PostgreSQL integration tests plus retained/fresh migration and tenant/resource/field denials; no partial write survives rollback.

**Gate:** business persistence and policy remain correct without relying on a running Temporal process.

### T03 — Bounded deterministic proposal preparation

- [ ] Define versioned deterministic agent/provider input/output and the registered in-process contact read.
- [ ] Write focused tests for reservation-before-call, crash/unknown attempt, result reuse, stale completion, count exhaustion and one persistent 90-second deadline.
- [ ] Implement the fixed preparation path with durable claims/counters/results and immutable proposal publication.
- [ ] Verify: tests prove no renewed budget/deadline or regenerated published proposal after retry/restart; all evidence is labeled `mock`.

**Gate:** preparation is bounded and repeatable through durable state, not process memory.

### T04 — Real Temporal runtime and workflow worker

- [ ] Bootstrap the pinned real server/persistence/visibility/namespace on the isolated local profile.
- [ ] Implement ordinary activities and the deterministic workflow; explicitly set retry/timeouts/ID policies.
- [ ] Verify: SDK workflow tests for approve/reject/expire/schedule, authoritative resolver on both signal/timer paths, and real server smoke for the selected version/database pair.
- [ ] Verify: source-identical worker image, readiness and sanitized history; no business network/SQL/model work in workflow code.

**Gate:** real durable orchestration with application-owned state and no unsafe workflow replay effects.

### T05 — Leased dispatcher and delivery crash recovery

- [ ] Write failures for lease reclaim/fencing, attempts cap, out-of-order notifications, already-started identity mismatch, terminal history-unavailable dedup and post-RPC/pre-ack crash.
- [ ] Implement concrete start/signal delivery with short DB claim transactions and bounded RPCs; test lease expiry before sending as well as stale acknowledgment.
- [ ] Integrate worker/dispatcher build/up/status/readiness and real database/routing ownership guards.
- [ ] Verify: duplicate delivery produces one workflow/effect; stale lease owner cannot acknowledge; dead backlog is visible; API accepts durably during engine outage when the database is healthy.

**Gate:** no committed request/decision depends on an in-memory send, and redelivery cannot replay business effects.

### T06 — HTTP/MCP/browser journey and relevant redaction fix

- [ ] Implement thin HTTP/MCP adapters, additive scopes/grants and generated client mappings.
- [ ] Implement the small browser flow while preserving auth/session lifecycle.
- [ ] Reproduce and fix the web query redaction residual; keep API redaction tests.
- [ ] Verify: real PKCE MCP request/read, web approval, parity/negative fixtures, double-click/lost-response idempotency, logout/tenant-switch races and leak scan.

**Gate:** a person and a real MCP client can exercise the same durable application journey with enforced approval.

### T07 — Fault, restart, isolation, and regression evidence

- [ ] Run controlled fault tests and collect row counts/identities/clock/claim observations at exact crash boundaries, including DB outage through failure finalization and bounded administrative reconciliation after recovery.
- [ ] Perform actual worker termination/replacement during approval and future scheduling; perform engine restart with its persistence preserved.
- [ ] Prove local environment A/B network/data/routing denial with the B fixture headless.
- [ ] Run the default 300-second approval expiry once against the real local engine, with nonblocking polling; use SDK time-skipping for the broader fast race matrix.
- [ ] Run the retained P03 upgrade and fresh P04 procedures, existing regressions and final full checks; fix causes and rerun affected gates.

**Gate:** mandatory P04 acceptance rows have reproducible evidence on the final implementation source.

### T08 — Documentation, independent review, and handoff

- [ ] Review the complete diff for spec coverage, permission boundaries, complexity, stale docs, and orphaned additions; obtain an independent review focused on the five risks below.
- [ ] Fix in-scope findings and rerun the tests whose evidence changed; do not restart unrelated phases.
- [ ] Update status/evidence/traceability/ADRs/version inventory, command guide, capability-extension playbook and CHANGELOG.
- [ ] Produce `RELATORIO-P04.md` in pt-BR, a reviewable branch/PR and exact resource/cleanup inventory; preserve all evidence.
- [ ] Report P04 state accurately; leave integration/cleanup for their actual authorization and P05 unstarted.

**Review focus:** decision-vs-expiry lock race; stale lease/attempt owner; effect committed but acknowledgment lost; foreign environment/actor authority; session/telemetry leakage. Each is owned by explicit tests above and acceptance rows below.

## 12. Verification commands and acceptance matrix

### 12.1 Command contract

Existing commands must retain their meaning. Add these bounded P04 entries:

| Command / script | Status before P04 | Required responsibility |
| --- | --- | --- |
| `make test-workflows ENV=<id>` | New | Real Temporal + application durable journey/fault/isolation suite with explicit environment selection |
| `ops/evidence/p04-evidence.sh <env-id>` | New | Ordered checks, sanitized artifacts/command manifest, readiness waits, reliable nonzero propagation |
| `ops/evidence/p04-evidence.sh --self-test` | New | Prove an injected child-command failure cannot be reported as success |
| `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` | New | Idempotent operator recovery of one verified closed run with an unreconciled application projection; no new run/effect/budget |

Use the existing `test-integration`, `test-mcp` and `test-e2e` targets for their respective boundaries. Document whether controlled restart tests require the new workflow target exclusively. Fault injection must be test-scoped and unavailable from production/public request inputs.

After implementation, the discoverable verification path includes:

```bash
make doctor
make check-conventions
make check-contracts
make generate
make check-generated
make check
make build
make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
make status ENV=local-dev
make smoke ENV=local-dev
make test-entry ENV=local-dev
make test-integration ENV=local-dev
make test-mcp ENV=local-dev
make test-workflows ENV=local-dev
make test-e2e ENV=local-dev
ops/evidence/p04-evidence.sh --self-test
ops/evidence/p04-evidence.sh local-dev
```

This is the command contract, not a requirement to run every long suite twice. Let the evidence script compose the necessary targets once; record standalone reruns only for a concrete failure/fix. Repeat required fresh-storage coverage on a task-owned materialized profile such as `local-p04-verify`. The command wrapper must reject unknown/mismatched environments before mutation.

Perform focused `go test -race` where concurrency/claims are exercised and supported. Do not add meaningless tests for formatting or reversible docs changes. Schema negatives, real transactions, restart boundaries and concurrent commands are the priority.

If local `make check` cannot reach `vuln.go.dev`, preserve the failed diagnostic and run the complete check for the exact final implementation SHA on a permitted runner using the established source-check workflow. Record the source SHA separately from the helper SHA and link the actual job/exit result. A green conventions-only workflow is insufficient. Any later executable change invalidates affected old evidence; later documentation-only changes are described precisely.

### 12.2 Mandatory P04 acceptance

Use stable IDs `P04-A01` through `P04-A24`. Map them to existing roadmap/repository IDs; do not rename or close the later remote/live obligations of those IDs.

| ID | Required proof | Minimum observable result / evidence |
| --- | --- | --- |
| P04-A01 | Baseline, decisions, pins and provenance | Actual baseline/dirty identity; P03 integrated; current status corrected; ADR choices; exact server/SDK/schema-tool/database images and source-identical new components |
| P04-A02 | Canonical contracts and parity | New HTTP/MCP schemas/fixtures/clients pass; generated missing/extra/changed files detected; Unicode/null/date/enum/size/error/field parity; inherited MCP profile unchanged |
| P04-A03 | Request atomicity and idempotency | Fault before commit leaves neither execution nor outbox; concurrent/equivalent HTTP/MCP replay returns one execution/start command; changed payload/subject conflicts safely |
| P04-A04 | Scoped lease and stale acknowledgment | Pending claim, expired lease reclaim, no knowingly expired-lease send, persisted attempts, stale/expired-owner ack denied; bounded backoff/dead result and correct pending+inflight backlog |
| P04-A05 | Real start delivery and identity | Crash after Temporal accepts but before acknowledgment recovers; already-started matching identity succeeds idempotently; mismatched identity fails; explicit reuse/conflict options verified |
| P04-A06 | Durable terminal deduplication | Duplicate start/signal after completion returns existing terminal result; history-unavailable adapter test makes no new start; deduplication persists independently of engine retention |
| P04-A07 | Immutable proposal and deadlines | Published content/revision/hash/agent/model identity and expiry unchanged by replay/restart; mutation rejected; DB proposal deadline is exactly publication time +300 seconds |
| P04-A08 | Human authority boundary | Registered authorized web user can decide; MCP/service/model and forged identity cannot; requester may approve through web; no approval MCP tool/scope |
| P04-A09 | Decision atomicity/idempotency/conflict | Decision+outbox both or neither; identical replay no duplicate; a new replay key remains durably bound; concurrent approve/reject gives one winner; conflicting request/revision cannot overwrite it |
| P04-A10 | Deadline arbitration | In-time DB decision wins with delayed signal; no-decision expiry wins at equality; lock acquired after deadline cannot accept even if transaction began earlier; timer cannot overwrite committed decision |
| P04-A11 | Approved journey and one effect | HTTP request/web decision and real MCP request/web decision lead to one persisted follow-up bound to approved revision; DB success/result/audit atomic; `202` and status link accurate |
| P04-A12 | Rejection and real expiry | Reject ends `rejected` with zero effect; default 300-second expiry runs against real engine and ends `expired` with zero effect; accelerated tests identified separately |
| P04-A13 | Real approval-wait restart | Terminate worker while `awaiting_approval`; replacement resumes same execution/run/proposal/deadline, accepts valid decision and completes once |
| P04-A14 | Scheduled wait and engine recovery | Future due time creates no early effect; worker replacement and actual engine restart preserve waiting execution; same due time resumes; past accepted due time runs only after approval |
| P04-A15 | Effect/finalization crash and recovery | Fault after effect/success commit but before acknowledgment returns the same follow-up ID, count one, and no success regression. DB outage through failure-recording exhaustion is visible; after DB recovery, scoped reconciliation is idempotent and neither creates an effect/run nor resets budget |
| P04-A16 | Current authority and record scope | Initiator/approver revocation before effect blocks it; later grants do not widen original ceiling; viewer, foreign tenant, unassigned record and pooled-context negatives remain denied |
| P04-A17 | Durable attempt budgets | Reservation precedes invocation; unknown spent attempt not refunded; result reused; stale completion fenced; 3 model/3 tool/6 total bounds survive retries/restarts |
| P04-A18 | Preparation time and deterministic workflow | First 90-second deadline never shifts; exhausted/expired preparation fails with no proposal/effect; bounded activity timeouts; workflow determinism/replay and no network calls from workflow code |
| P04-A19 | Enforced local environment isolation | A workload cannot connect to B's resolved engine address or claim/read B's data; forged B payload/namespace/queue denied before business writes; local scope stated honestly |
| P04-A20 | Real client/browser contract | Real P03-profile PKCE/discovery/list/call for all three tools; execution polling; stable IDs after lost response/double click; logout/tenant change discard late private responses |
| P04-A21 | History/telemetry and inherited findings | No secret/sensitive sentinel in workflow/history/log/exported span names/attributes/evidence; API redaction preserved; web query residual reproduced/fixed; minimal persisted transitions/attempts inspectable |
| P04-A22 | Fresh/retained lifecycle and regressions | P03 data/identity/ownership survives additive upgrade; fresh environment starts; reruns idempotent; P01–P03 smoke/entry/integration/MCP/browser regressions pass; `down` preserves data/history |
| P04-A23 | Complete final-source checks | Full `make check` exit 0 for final implementation identity, meaningful race/fault tests, script failure-propagation self-test; expected failures distinguished from command failures |
| P04-A24 | Documentation, review and recoverable handoff | All mandatory evidence indexed; findings resolved or accurately blocking; current docs/ADRs/CHANGELOG match behavior; pt-BR report; exact cleanup inventory; no automatic main integration/P05/cloud/release |

Primary mapping: `P04-A03..A16` → `WS-A05`/`RUN-01..03`/`SEC-03`; `A17..A18` → local `WS-A06`/`AI-02`; `A02,A08,A20` → `WS-A04`/`WS-02`/`MCP-01`; `A16,A19` → local `WS-A03,WS-A08`/`SEC-02`; `A21` → P04 foundations for `WS-A07`; `A01,A22..A24` → `WS-A13`/`DX-02,DX-03,DOC-01`. These mappings do not certify remote `WS-01`, live `AI-01`, full `FIN-02`, scaling `SCL-01` or P06/P08 obligations.

### 12.3 Failure / warning loop and stop conditions

For every failed command or warning:

1. Record exact command, source identity, environment, exit status and sanitized relevant output.
2. Classify expected negative assertion, product defect, test/harness defect, transient readiness, dependency incompatibility or external restriction.
3. For defects, reproduce with a focused failing check; fix the responsible boundary; rerun affected checks and regressions. Never weaken TLS, authorization, schema, deduplication, budget or evidence requirements.
4. For transient readiness, use a bounded explicit condition; repeated blind retries do not establish a fix.
5. Preserve before/after evidence and truthfully update status.

Stop only the dependent operation for an unknown/destructive target, unresolved conflict with accepted authority/architecture, unavailable required released dependency/runner, real access denial, observed data/ownership mismatch, or a mandatory failed gate. Continue useful independent local work.

Do not mark `verified` with skipped/blocked mandatory P04 rows. Timeouts and retry limits are runtime safety policies, not a project delivery deadline. Once required gates pass, stop optional expansion and finish the handoff.

## 13. Evidence, documentation, and final report

Store sanitized reproducible evidence under:

`artifacts/evidence/v0.1.0/RDV2-WS-P04/<environment-id>/`

Use a separate repository/check directory within that prompt root for source-wide checks. Keep private raw logs, tokens and secret-bearing history ignored/protected; sanitize before indexing. Do not delete earlier evidence to make a new scan pass.

Each evidence manifest/report records prompt ID/revision, date/timezone, repository/source/dirty identity, environment ID/kind/runtime, actual component digests/release, contract/schema/workflow/agent/provider versions, `mock` mode, commands/results and limitations. For each crash test, record the injected boundary, pre/post row identities/counts, durable deadlines/attempt counters, engine run ID, and observed recovery. A unit mock, real local runtime and remote evidence are distinct categories.

Update current portions of:

- `docs/execution/{status,evidence-index}.md`.
- `docs/delivery/{implementation-plan,acceptance,traceability,risks-and-decisions}.md`.
- Affected ADR-0004/0005/0006/0008/0010/0011/0013 and their index; ADR-0014 only if an actual governance issue requires it.
- `docs/architecture/{contracts,identity-and-security,maestro-and-workflows,technology-stack,monorepo}.md` where behavior changed.
- `config/versions.lock.yaml`, version-policy/source register, command/local-runtime guide and capability-extension/evidence playbooks.
- `README.md` and `CHANGELOG.md` where the new local journey is advertised.

Preserve existing ADR numbers and requirement IDs. Allocate any new ADR from the actual registry only when amendments cannot clearly express a material decision. Mark P04 implementation/verification separately from later P05–P08 behavior. Record actual engine database inventory and the deferred cloud-consolidation decision instead of claiming a fixed four-database architecture.

Deliver a pt-BR `RELATORIO-P04.md` covering:

1. Outcome and explicit implemented/verified/blocked/deferred state.
2. Actual baseline, branch/PR, final implementation/check/hand-off SHAs, source provenance and versions.
3. Architecture decisions, tradeoffs and P04/P05 boundary.
4. Acceptance table A01–A24 with command/result/evidence links.
5. Reproduced findings/warnings, root causes, corrections and remaining limitations.
6. Exact browser/MCP demonstration and inspection commands; clearly labeled deterministic model and internal effect.
7. Running/stopped processes, owned databases/volumes/images/networks, active worktrees and resource inventory.
8. Exact cleanup candidates with path/purpose/estimated size, separated from evidence/source/reusable assets.
9. Next action: review/integration decision for this checked result, cleanup decision when applicable, then later P05 refinement.

Ask for cleanup approval only after the work is delivered and reviewable, citing the applicable AGENTS cleanup rule. Preserve branches, volumes, evidence and pre-existing resources unless specifically approved. Never run `git clean`, `reset --hard`, worktree removal, volume deletion, recursive cleanup or image pruning under a generic P04 completion step.

The final handoff must stand on its own in pt-BR. It must not claim live inference, GCP acceptance, mandatory shared-engine authorization, full observability/accounting, release closure, or unexecuted tests.

## 14. Source and reference register

Sources were consulted during refinement on 2026-12-06. Repository paths below are canonical paths; numbered filenames in an attachment snapshot are not repository locations. Recheck moving documentation against the pinned version during execution.

### 14.1 Project sources and provenance

| Ref | Source / path / address | Use |
| --- | --- | --- |
| P1 | `ROADMAP.md` §§2–4, 8–10; [inspected revision](https://github.com/guiofsaints/rdv2-lab/blob/cfe26c737be7ecb099e7f27b58cddfbe873bfe25/ROADMAP.md) | Guided Engineering, P04/P05 boundary, environment and acceptance rules |
| P2 | `AGENTS.md`; `docs/engineering/agent-harness.md` | Authority, language, evidence, surgical work and cleanup |
| P3 | [PR #5](https://github.com/guiofsaints/rdv2-lab/pull/5); [integrated commit](https://github.com/guiofsaints/rdv2-lab/commit/cfe26c737be7ecb099e7f27b58cddfbe873bfe25) | Verified P03 integration baseline |
| P4 | `artifacts/evidence/v0.1.0/RDV2-WS-P03/RELATORIO-P03.md`; external owner-provided `RELATORIO-P03.md` §§9–10 | Findings, integration and completed approved cleanup; external amendments are later than Git status |
| P5 | [P03 complete check](https://github.com/guiofsaints/rdv2-lab/actions/runs/47672750401); [main push](https://github.com/guiofsaints/rdv2-lab/actions/runs/47674459796) | Historical source-specific check provenance, not P04 verification |
| P6 | `prompts/RDV2-WS-P03.md`; `docs/execution/{status,evidence-index}.md` | Established prompt convention and evidence recovery |
| P7 | `docs/architecture/contracts.md`; `contracts/http/openapi.yaml`; `contracts/mcp/{README.md,profile.json,tool-error.schema.json}` | Public operations, wire states, errors and actual P03 profile |
| P8 | `docs/architecture/identity-and-security.md`; ADR-0004/0005 amendments; `internal/platform/authz/authz.go` | Current identity, immutable auth context and approval boundary |
| P9 | `docs/architecture/adr/0006-durable-workflow-and-outbox.md`; `maestro-and-workflows.md` | Transactional outbox, decision arbitration, workflow/retention contract |
| P10 | `docs/architecture/adr/0011-bounded-maestro-and-trust.md` | Durable 3/3/6, 512-token, 30/90/300-second bounds |
| P11 | `docs/architecture/adr/0013-environment-identity-and-lifecycle.md`; `config/environments/local-dev.yaml` | Actual environment naming, per-environment DB, ownership and planned workflow fields |
| P12 | ADR-0014 A2; `CONTRIBUTING.md`; repository-workflow/commitlint skills | Checked integration, commit and CHANGELOG conventions |
| P13 | `config/versions.lock.yaml`; `Makefile`; `platform/local/compose.yaml` | Current versions, compatibility warning, real commands and private entry |
| P14 | `docs/delivery/{acceptance,traceability}.md`; ADR-0008/0010; actual database inventory | Existing IDs, P04 accounting foundation and later recovery obligations |

### 14.2 Temporal and PostgreSQL primary references

| Ref | URL | Applied point |
| --- | --- | --- |
| T1 | [https://github.com/temporalio/sdk-go/releases/tag/v1.52.0](https://github.com/temporalio/sdk-go/releases/tag/v1.52.0) | Published SDK candidate; use tagged APIs |
| T2 | [https://github.com/temporalio/sdk-go/blob/v1.52.0/go.mod](https://github.com/temporalio/sdk-go/blob/v1.52.0/go.mod) | Go/dependency requirements for the chosen SDK |
| T3 | [https://github.com/temporalio/temporal/releases/tag/v1.32.2](https://github.com/temporalio/temporal/releases/tag/v1.32.2) | Published server candidate and release caveats |
| T4 | [https://github.com/temporalio/temporal/blob/v1.32.2/go.mod](https://github.com/temporalio/temporal/blob/v1.32.2/go.mod) | Server/tool build requirements |
| T5 | [https://docs.temporal.io/self-hosted-guide/small-deployment](https://docs.temporal.io/self-hosted-guide/small-deployment) | Real small server, PostgreSQL, matching admin-tools/schema initialization |
| T6 | [https://docs.temporal.io/temporal-service/persistence](https://docs.temporal.io/temporal-service/persistence) | Documented tested database matrix; PG18 coverage must not be inferred |
| T7 | [https://docs.temporal.io/self-hosted-guide/visibility/postgresql](https://docs.temporal.io/self-hosted-guide/visibility/postgresql) | SQL visibility/schema/plugin configuration |
| T8 | [https://www.postgresql.org/docs/release/16.16/](https://www.postgresql.org/docs/release/16.16/) | Released PG16 patch candidate for separate engine persistence |
| T9 | [https://docs.temporal.io/develop/go/workflows/basics](https://docs.temporal.io/develop/go/workflows/basics) | Deterministic workflow boundaries and serialization |
| T10 | [https://docs.temporal.io/develop/go/workflows/message-passing](https://docs.temporal.io/develop/go/workflows/message-passing) | Signals, message handling and separation from synchronous business authorization |
| T11 | [https://docs.temporal.io/develop/go/workflows/timers](https://docs.temporal.io/develop/go/workflows/timers) | Durable timer primitives |
| T12 | [https://docs.temporal.io/develop/go/activities/timeouts](https://docs.temporal.io/develop/go/activities/timeouts) | Activity timeout configuration |
| T13 | [https://docs.temporal.io/encyclopedia/retry-policies](https://docs.temporal.io/encyclopedia/retry-policies) | Retry defaults and explicit finite policy |
| T14 | [https://docs.temporal.io/encyclopedia/detecting-activity-failures](https://docs.temporal.io/encyclopedia/detecting-activity-failures) | A timed-out activity can continue; retries can overlap |
| T15 | [https://pkg.go.dev/go.temporal.io/sdk@v1.52.0/client](https://pkg.go.dev/go.temporal.io/sdk@v1.52.0/client) | Start options, already-started behavior, workflow reuse/conflict settings |
| T16 | [https://docs.temporal.io/develop/go/best-practices/testing-suite](https://docs.temporal.io/develop/go/best-practices/testing-suite) | Workflow tests, time skipping, mocks and integration/replay distinctions |
| T17 | [https://docs.temporal.io/namespaces](https://docs.temporal.io/namespaces) | Namespace scope; shared self-hosted namespace access needs authorization |
| T18 | [https://docs.temporal.io/self-hosted-guide/security](https://docs.temporal.io/self-hosted-guide/security) | Network restrictions, optional authentication/authorizer mechanisms |
| D1 | [https://www.postgresql.org/docs/18/explicit-locking.html](https://www.postgresql.org/docs/18/explicit-locking.html) | Row locks and transaction arbitration in the existing application DB |
| D2 | [https://www.postgresql.org/docs/18/sql-select.html](https://www.postgresql.org/docs/18/sql-select.html) | `FOR UPDATE SKIP LOCKED` for queue-like claiming, not approval arbitration |
| D3 | [https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT) | Transaction-start time versus actual clock time after acquiring a lock |
| D4 | [https://www.postgresql.org/docs/18/ddl-constraints.html](https://www.postgresql.org/docs/18/ddl-constraints.html) | Durable unique/foreign-key invariants |
| D5 | [https://www.postgresql.org/docs/18/sql-insert.html](https://www.postgresql.org/docs/18/sql-insert.html) | Conflict-safe insertion of one effect/command |

The DB-lock acceptance rule, lease fencing and dedicated-local-engine choice are project design decisions derived from these requirements and technology properties. They are not quoted vendor guarantees of exactly-once effects or production isolation.

### 14.3 Inherited HTTP/MCP/tooling references

| Ref | URL | Applied point |
| --- | --- | --- |
| C1 | [https://standards.rest/](https://standards.rest/) | Standards discovery index; use current normative RFCs, not old linked replacements as an automatic policy |
| C2 | [https://www.rfc-editor.org/rfc/rfc9110.html](https://www.rfc-editor.org/rfc/rfc9110.html) | HTTP semantics, accepted commands, status/resources and methods |
| C3 | [https://www.rfc-editor.org/rfc/rfc9457.html](https://www.rfc-editor.org/rfc/rfc9457.html) | Safe HTTP problem details |
| C4 | [https://spec.openapis.org/oas/v3.0.3](https://spec.openapis.org/oas/v3.0.3) | Existing canonical HTTP schema version; no P04 OAS upgrade |
| C5 | [https://github.com/modelcontextprotocol/go-sdk/tree/v1.9.0](https://github.com/modelcontextprotocol/go-sdk/tree/v1.9.0) | Inherited released SDK implementation |
| C6 | [https://modelcontextprotocol.io/specification/2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28) | Inherited P03 protocol profile; follow its actual lifecycle |
| C7 | [https://www.keycloak.org/securing-apps/javascript-adapter](https://www.keycloak.org/securing-apps/javascript-adapter) | Browser token/session behavior and PKCE |
| C8 | [https://github.com/oapi-codegen/oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) | Existing Go generation tooling |
| C9 | [https://openapi-ts.dev/](https://openapi-ts.dev/) | Existing TypeScript schema/client tooling |

Keep the source register aligned with final selected pins. A broken example URL, moving `latest` page, plugin installation, release announcement or successful compile is not proof that a required P04 gate passed.