# RDV2-WS-P05 — Bounded Maestro, OTel, Audit/Usage, and Failure Behavior

| Field | Value |
| --- | --- |
| Prompt ID | `RDV2-WS-P05` |
| Revision | `1.0` |
| Prepared | 2026-12-07 · America/Sao_Paulo |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Status | Refined execution specification; P05 implementation and acceptance are not certified by this file |
| Target | Local increment toward the `v0.1.0` walking skeleton |
| Dependency | P04 verified locally and integrated; recover its corrections and actual source identities before execution |
| Repository / immutable key | `guiofsaints/rdv2-lab` / `github:1485075807` |
| Inspected `main` | `2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da` |
| Intended repository path | `prompts/RDV2-WS-P05.md` |
| Suggested work branch | `feat/rdv2-ws-p05-bounded-maestro-observability`; validate against current conventions |
| Inference for acceptance | Deterministic `mock`; the real GenAI SDK adapter is exercised through a controlled local transport, without paid inference |
| Primary coverage | Local `WS-A06` and `WS-A07`; preserves/extends `WS-A03`, `WS-A04`, `WS-A05`, and `WS-A13` |
| Next increment | P06, after this increment's evidence and owner review; do not start automatically |

## 1. Assignment and working agreement

Act as the lead/principal engineer responsible for bounded design decisions, implementation, verification, and explanation. Complete the existing Maestro and investigation path so the reference journey is bounded, attributable, and safe across retries, process replacement, delayed delivery, revocation, and telemetry failures.

**Success:** execution budgets survive failures; one study-wide live execution is admitted at most; tools and models remain allowlisted; approval follows the database decision time; revoked authority prevents a pending effect; a known execution can be investigated through real logs, metrics, traces, audit, and usage; loss of telemetry cannot erase durable accounting.

This file is an execution prompt for a subsequent implementation run. Authoring or reviewing it does not implement P05, authorize paid inference, certify remote behavior, integrate a branch, or release `v0.1.0`.

Follow the project loop: recover context → distinguish facts and assumptions → record material decisions → plan with checks → implement → inspect failures and correct causes → verify → report. Guided Engineering is the project's convention, not an external certification or a required methodology plugin.

Write code, comments, technical documentation, prompts, ADRs, commit messages, and CHANGELOG entries in English. Write owner-facing conversation, assessments, and report artifacts in pt-BR. Preserve identifiers and sanitized evidence. Apply the same rule to delegated work.

Before editing, provide a short pt-BR assessment separating observed facts, assumptions, selected defaults, and unresolved inputs. Explain tradeoffs that change behavior. Resolve ordinary uncertainty from the repository and primary documentation first. Ask only when an unresolved input changes authority, ownership, destructive scope, or an accepted architectural decision; pause that dependent operation and continue useful independent work.

Keep changes surgical. Extend the existing capability, ports, reservations, events, and command layer. Do not add a framework or a generic abstraction for one use. Assign one writer to each shared contract, migration sequence, dependency lock, and runtime under test. Stop expanding the suite once the specified risks and required gates are covered.

## 2. Recover and reconcile the baseline

### 2.1 Facts inspected during refinement

These observations were checked against the repository on 2026-12-07. Recheck the actual checkout before executing; do not assume that retained containers or volumes exist on a new machine.

| Area | Observed fact and required treatment |
| --- | --- |
| Integration | PR #6 integrated P04 at `13a66e36f93ce8fae4d9f8a235e6056acb41a030`; PR #7 added its administrative record. Current `main` was read back at `2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da`. Do not request P04 integration again. |
| Runtime evidence | P04 corrective runtime evidence belongs to `cda0c0e257d77c53575bccaf98c7ae0db77c2d41`, release `local-cdcb8777f0ce`. H01 changed the evidence harness at `d07e17ff45668439375eb89f9e6913c4bf00c00b`; complete `make check` passed in run `47734355255`. Later commits are documentation/evidence. Do not claim Temporal/web/migration suites reran on the final administrative head. |
| Existing journey | Real local Temporal, transactional outbox, immutable proposal/decision, DB deadlines, current-authority checks, one internal effect, HTTP/MCP/web journey, restart and reconciliation behavior already exist. P05 completes this foundation. |
| Existing reservations | Migration `00003` already persists model/tool/step counters, `output_tokens_reserved` up to 1,536, per-attempt output reservations up to 512, owner/deadline claims, bounded results, and synthetic mock units. Model input accounting, real provider usage/cost provenance, and global live admission remain incomplete. |
| Existing audit | `rdv2_customer_service.execution_events` already records immutable durable transition events. Extend it and the existing attempt records where appropriate; do not create a second competing transition ledger. |
| Existing wiring | `ModelProvider` and `ToolInvoker` ports exist. Worker composition injects `maestro.Deterministic{}` and rejects non-`mock` mode. Preparation calls contact access directly; complete the trusted `ToolInvoker` wiring without duplicating authorization. |
| Existing tools and contracts | Agent allowlist is `contacts.read`; external MCP exposes `contacts_get`, `followups_request`, and `executions_get`. OAS is `3.0.3`, HTTP contract is `0.3.0`, MCP Go SDK is `v1.9.0`, protocol profile is `2026-07-28`. Preserve their governed mappings. |
| Existing observability | Go/Next tracing and correlated structured logs exist. `platform/local/otel-collector.yaml` is a traces-only debug/file fixture, not queryable LGTM ingestion for all three signals. |
| Dependency pins | Temporal Server `1.32.2`, Go SDK `v1.52.0`, application/identity PostgreSQL `18.7`, and separate engine PostgreSQL `16.16` are inherited. GenAI SDK and LGTM are not yet pinned. Preserve existing compatible pins unless a concrete P05 incompatibility requires a focused change. |
| Governance | Server-side branch protection remains owner-deferred; local hooks/checks and CI are active. This accepted gap is not a new P05 permission question. Never describe a conventions-only CI run as the complete check suite. |
| Cleanup and scope | P04 cleanup remains pending. Preserve its artifacts; this does not block P05. No GCP provisioning, registry publication, live inference, or release is completed by P05. |

Correct the current documentation where this work touches it: the P04 Maestro paragraph incorrectly suggests no token reservation or mock usage exists; distinguish existing output reservation/synthetic units from missing input/live accounting. Update the current status summary for the administrative head without rewriting the historical verification log. Older plan references to creating another repository or early cloud work are superseded by the roadmap.

### 2.2 Required reading

Read applicable root/nested instructions and the following actual repository paths before dependent changes:

- `AGENTS.md`, `ROADMAP.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`.
- `docs/execution/{status,evidence-index}.md`; `prompts/RDV2-WS-P04.md`, `prompts/RDV2-WS-P04-CORRECTIONS.md`, and the P04 corrections report/evidence.
- `docs/delivery/{implementation-plan,acceptance,traceability,risks-and-decisions}.md`.
- `docs/architecture/{contracts,identity-and-security,maestro-and-workflows,technology-stack,monorepo}.md`.
- ADRs `0005`, `0006`, `0008`, `0011`, `0013`, `0014`, their amendments, and the ADR index.
- `docs/platform/observability-and-finops.md`, `docs/engineering/agent-harness.md`, `docs/engineering/skill-catalog.md`, and playbooks `observability-finops`, `capability-api-mcp`, `evidence-handoff`, `repository-conventions`.
- `docs/reference/version-policy.md`, `config/versions.lock.yaml`, `config/environments/`, `agents/followup-assistant/`.
- The files in §11, current migrations including `00003`/`00004`, existing replay fixtures, P04 test barriers, and `ops/evidence/p04-evidence.sh` including its H01 self-tests.

Source precedence: latest owner instruction → applicable project instructions and accepted/amended decisions → verified implementation/evidence → roadmap and older design sketches → external examples. Numeric prefixes in uploaded snapshot filenames are not repository paths. The closed, unsourced “API-governance ADRs 0013–0016 / OAS 3.1.2” issue must not be reopened or used to renumber real ADRs.

Inventory branch, HEAD, dirty changes, worktrees, running Compose projects, volumes, image/source labels, resources, and selected environment. Distinguish retained P04 storage, reconstructed P04 storage, new storage, and unknown state. A failed Docker query is an error, not evidence that storage is absent.

### 2.3 Repository workflow and authority

Before branch/commit/push operations, explicitly read `.agents/skills/rdv2-repository-workflow/SKILL.md`, `.agents/skills/committing-with-commitlint/SKILL.md`, `config/repository-conventions.json`, and ADR-0014 including its amendments.

Validate the branch and full commit messages; use existing allowed scopes and `Refs: RDV2-WS-P05`. Keep hooks active, all-commit validation, event-specific CHANGELOG ranges, frozen build identities, and a substantive `Unreleased` entry.

When executing this prompt, finish authorized implementation, checks, documentation, and a reviewable branch/PR under the repository workflow. Integration into `main` requires authority for this concrete increment under ADR-0014; earlier P04 approvals do not automatically approve P05. Do not interrupt useful implementation to ask for that final decision early. Do not force-push, rewrite published history, bypass hooks, tag a release, publish images, or perform unapproved destructive cleanup.

## 3. Scope and selected defaults

### 3.1 Included and later work

| P05 must deliver locally | Remains outside P05 |
| --- | --- |
| Durable call/step/token reservations, bounded model context, retry/uncertainty behavior, and completed tool/provider wiring | A generic agent builder, autonomous planning loop, multi-agent product runtime, or new business capability |
| Google Gen AI Go adapter compiled and exercised through its real SDK with a controlled local transport | Actual Vertex calls, credential provisioning, model-access certification, provider billing reconciliation |
| One durable live-admission policy, tested with competing processes and environment identities without contacting a provider | General multi-region coordination, automatic distributed failover, multiple live environments |
| Extended audit and a deduplicated usage ledger; planned `GET /api/v1/usage` and a minimal existing-UI summary | Commercial billing, chargebacks, invoicing, broad governance APIs or a full usage product |
| One official LGTM development bundle, actual logs/metrics/traces ingestion, three small provisioned dashboards | Production monitoring topology, managed observability, privileged host/eBPF instrumentation |
| Real local crash/restart, uncertainty, deadline, late-signal, revocation, telemetry-loss and database-failure evidence | P06 full ephemeral lifecycle/restore; P07 infrastructure; P08 remote/live/KEDA/rollout acceptance |
| Affected docs, contracts, new additive migrations, meaningful regression and evidence-harness checks | Unrelated refactors, broad dependency refresh, a replacement workflow engine or local Kubernetes |

`main` remains the only permanent line. Preview and candidate staging remain ephemeral and deterministic. This increment must not implement the whole P06 lifecycle to test a permit or telemetry identity.

### 3.2 Bounded implementation defaults selected by this prompt

These are refinement choices, not claims about earlier owner decisions. Record material changes as dated ADR amendments before dependent implementation.

| Concern | Default |
| --- | --- |
| Reference preparation | Preserve the fixed authorized contact read followed by proposal generation. Exercise retries/budget exhaustion with fixtures, not an invented agent loop. |
| Tool execution | Complete `ToolInvoker` through the capability's trusted public/application boundary; no mandatory internal HTTP/MCP hop. |
| Live path | Only the explicitly registered `main` acceptance path may eventually use `vertex`. Preview/staging/local-dev normal profiles remain `mock`; P05 enables no paid path. |
| Global admission | One study-owned durable admission authority and one active live execution. Reuse PostgreSQL; no Redis, queue service, or distributed lock framework. |
| Live permit lifetime | From admission before preparation through terminal execution, including approval/scheduling waits. This intentionally serializes whole live executions; narrowing it to model calls requires an explicit decision. |
| Uncertain live work | Retain a blocked permit when provider completion or ownership is uncertain. Lease expiry, client timeout, or engine finalization alone does not authorize replacement outbound work. |
| Provider API shape | One bounded non-streaming generation per model attempt through the selected official SDK/API. Automatic function execution, extra candidates, grounding and fallback providers are disabled unless already required by the contract. |
| Usage surface | Implement the existing planned tenant-authorized `GET /api/v1/usage`; keep it bounded and read-only. No new MCP usage or approval tool. |
| Telemetry topology | Use the Collector included in the official LGTM development bundle. Retire the old fixture from the active acceptance path; preserve useful test fixtures without duplicate ingestion. |
| Unavailable cost | Keep an explicit unknown/partial status and provenance. No invented price, cloud bill, owner spending limit, or zero for unknown consumption. |

## 4. Execution plan with verification

Start with a short plan in this form and adapt only the file/task grouping:

1. **Recover baseline and decide contracts** → verify source identities, current invariants, affected gates, and exact dependency/configuration choices.
2. **Extend persistence and accounting** → verify additive migration on retained and fresh storage, atomic reservation, unknown-outcome durability, and deduplication.
3. **Complete Maestro adapters and admission** → verify allowlist/authority, real SDK wire-attempt counting on a local transport, competing processes, and restart fencing.
4. **Complete durable audit/usage read path** → verify transaction behavior, access denials, unknown/estimated values, and UI session isolation.
5. **Connect OTel and LGTM** → verify all three query paths, correct identity, populated dashboards, safe cardinality, and bounded exporter behavior.
6. **Exercise failure and recovery matrix** → verify real local process crashes, DB-clock races, revocation, replay, collector loss, and ledger preservation.
7. **Close evidence and documentation** → run applicable complete checks on an attributable source, review findings, update traceability, and deliver the pt-BR report.

After persistence/types are agreed, provider tests, telemetry provisioning, and contract/UI work can proceed in parallel in disjoint files. Serialize migrations, shared contracts, lockfile updates, and integrated runtime tests. Do not turn internal checkpoints into repeated permission requests.

## 5. Durable Maestro and provider behavior

### 5.1 Preserve the limits and their meanings

| Limit | Required semantics |
| --- | --- |
| Instruction | 1–4,000 Unicode code points, valid UTF-8, at most 16,000 decoded UTF-8 bytes; preserve P04 canonical hashing |
| Model attempts | At most 3 per execution, including new provider attempts after retry |
| Tool attempts | At most 3 per execution; each actual invocation reserves a slot |
| Combined steps | At most 6; preserve the model-plus-tool sum invariant |
| Model output reservation | At most 512 per attempt and at most 1,536 reserved across the three attempts |
| Call timeout | At most 30 seconds and no longer than the remaining preparation deadline |
| Preparation | One persisted absolute 90-second deadline from the first preparation start; retries, backoff, restarts, and permit waiting after that point consume it |
| Approval | Preserve the persisted 300-second deadline for the immutable proposal |
| Live execution | At most one in the study, enforced independently of worker replica counts |

Do not describe 1,536 output tokens as a cap on all billable input, cached, reasoning, or other provider units. Do not describe the mock's character-derived units as measured model tokens. `requestId`, execution ID, activity retry number, durable attempt ID, and provider operation ID are different identities.

Persist agent definition, prompt, model mode/identifier, tool allowlist, budget/configuration version, and relevant rate provenance for the execution. Existing accepted executions keep their original meaning. A new deployment or configuration must not widen an in-flight delegation or reset its budgets. Keep previous definitions/results replayable; change versioned definitions deliberately rather than rewriting their meaning in place.

### 5.2 Reservation, execution, and recovery protocol

Extend the current protocol, preserving durable constraints and fences:

1. Load the positively identified environment/execution and immutable configuration. Reconstruct authority from persisted delegation and current policy. Reject an unsupported model/tool before invoking its adapter.
2. Obtain/validate the execution's live permit when applicable. In a short database transaction lock the execution/claim, sample current database time after relevant lock acquisition, reject terminal/expired/over-budget work, and reserve one distinct attempt with its step and token allowance. Persist the usage reservation/identity in the same authoritative transaction.
3. Commit before outbound I/O. Never hold a business database transaction open across an inference call. Propagate cancellation and use `min(30 seconds, remaining preparation time)` for the model request; bound tool time by the same overall preparation deadline.
4. Use the owner/fencing identity for the invocation and completion path. A second worker cannot invoke the same claimed attempt. A stale worker cannot overwrite a completed attempt, proposal, decision, terminal state, or ledger observation.
5. Persist bounded successful results and the corresponding usage observation before exposing success. Retrying the activity after that commit reuses the result and makes no new provider call. Do not refetch changed contact context when reusing a completed tool result.
6. If a crash or timeout loses the response, preserve the reservation and classify the outcome as uncertain. If another attempt is safe and permitted, it requires another reservation within the original limits/deadline. For live uncertainty, §6 may block all further calls until resolved.
7. On database failure after possible dispatch, leave the durable pre-call record sufficient to identify unresolved consumption; do not report zero usage, refund the attempt, release the live permit, or send again without authorization from the durable recovery policy.

Represent at least: reserved/not known to have completed, known completed, known failed, and unknown provider outcome. Use the smallest compatible schema/projection; do not rename existing states merely for terminology. A local attempt ID always exists; a provider request ID can be absent. A pre-send crash still consumes the reservation unless a specific existing proof permits otherwise; this prompt's conservative default makes no refund.

Validate output before proposal persistence. Invalid/missing/oversized output, unsupported function requests, safety blocks, malformed tool arguments, and policy denials produce bounded safe outcomes. They never trigger an unmetered “repair” generation, reset the definition, or silently switch provider. A late response may add a truthful usage observation, but cannot revive an expired execution or replace an immutable proposal.

Preserve the current result-size limits, including the 4,096-byte stored attempt result and HTTP/MCP envelopes, unless a directly required contract change is documented first. Make provider-error messages safe before they reach persistence, logs, OTel, HTTP, or MCP.

### 5.3 Input, aggregate tokens, and cost reservation

Define a finite versioned context budget covering the system/prompt text, instruction, authorized tool facts, tool descriptors, and any returned context actually sent. The 4,000-character instruction bound alone does not bound the assembled provider input.

Use the selected model's documented token semantics and either a compatible local counter or a documented conservative input upper bound. Choose and record the finite aggregate reservation before enabling a live profile; do not invent an exact tokenizer from character counts. Avoid a remote token-counting dependency in deterministic local gates. If a future provider preflight operation is required, identify and bound it explicitly rather than hiding it outside accounting.

Reserve aggregate input/output units atomically before dispatch. Keep consumed reservations monotonic. Separate reserved units, provider-reported units, synthetic units, unknown quantities, and cost estimates. If measured usage exceeds the assumed bound, preserve the observation and stop further attempts; never truncate the ledger to make an invariant appear satisfied.

Where the selected live profile has reliable published pricing, keep model/region, currency, unit dimensions, effective/as-of date, source URL, rate/configuration version, and rounding rules. Use integer minor units or exact decimal arithmetic for money. Include failed/uncertain attempts in the cost explanation. A priced execution ceiling is a study implementation control, not an owner-approved cloud spending cap.

When pricing or usage is incomplete, return a known subtotal plus an explicit unknown/partial indicator; never present the subtotal as the complete cost. Do not sum currencies or incompatible unit classes. If the selected model's extra billable dimensions cannot be bounded or classified, keep that live profile unavailable and record the missing evidence. This does not excuse an unbounded local implementation.

### 5.4 Allowlist and trusted tool wiring

Wire `ToolInvoker` to the same capability authorization/service boundary used by API/MCP. Keep `contacts.read` as the internal tool identity and document its mapping to external `contacts_get`. Restrict it to the persisted tenant/contact and the execution's permitted field projection.

The model cannot set tenant/subject/auth context, choose another contact or URL, change `dueAt`, approve, write the final effect, run shell/code, add tools/models, or obtain infrastructure credentials. Instructions, model text, tool results, trace baggage, and provider-returned function names are untrusted data. Validate names, bounded arguments, expected step, and current authority before invocation.

Keep the fixed path. An unexpected tool request is rejected safely even if a provider supports automatic tool execution. Do not add a model-driven loop merely to exercise a three-attempt budget. Test unknown tools, `followups:approve`/approval-shaped requests, foreign contacts/tenants, extra fields, oversized arguments, and prompt-injection strings; adapter invocation counts must remain zero for denied requests.

### 5.5 Real adapter wiring, tested without real inference

Implement a provider adapter using a supported released `google.golang.org/genai` version. SDK types stay in adapters/composition roots; extend provider-neutral inputs/results only as required for bounded configuration and truthful usage. Keep the existing deterministic adapter and its explicit `mock` label.

Configure the Vertex backend explicitly, including the selected supported API version and explicit project/location/model. Do not inherit Gemini API defaults or a cloud CLI's current project. Use ADC locally and workload identity remotely when the later gate supplies access; no service-account key file shortcut. Model/endpoint selection is configuration owned by the application, not user/model input. No silent fallback to `mock` when `vertex` fails.

Inspect retry behavior in the exact tagged SDK and HTTP transport. Disable internal model retries/redirect resubmissions where applicable, or demonstrate that every actual generation request obtains a separate durable reservation. Count transmitted requests with a controlled transport; counting calls to `Generate()` is insufficient. Authentication refresh is not a model call, but also needs bounded timeouts and must not unexpectedly contact external services in tests.

The local SDK adapter matrix must cover success, request/usage metadata present and absent, 429, 5xx, malformed response, invalid output, cancellation, timeout after simulated acceptance, and response loss. Prove model/API/configuration, 512-output setting, timeout propagation, no automatic tool execution, and actual request count. Use test-only dependency injection or `httptest`; do not add a user-selectable arbitrary endpoint or a runtime bypass that can be labeled live.

Register the adapter in the actual worker factory and strict environment/config parser. Compile-only dead code does not pass. Test the composition root with the controlled SDK transport and fake credentials; keep normal acceptance profiles deterministic. The report must say **adapter locally verified; live Vertex not executed**. Select/verify the final GA model/access/rate profile before the later authorized live gate; do not assert account availability from public documentation.

## 6. Study-wide live concurrency and uncertainty

One worker replica, `maxSurge: 0`, `maxUnavailable: 1`, and one concurrent activity remain defense-in-depth constraints. They do not serialize replacement workers or separate environments. Preserve them in validation/manifests without claiming Kubernetes controller evidence in P05.

Use one registered authority for the study's live permit. The minimal selected topology allows live only in `main`, with the permit held in its explicitly registered authoritative PostgreSQL database; every live-capable path must validate the study binding and use that same authority. Other environment kinds fail live admission. This avoids adding a coordination service or sharing application data across environments.

Persist a singleton study binding, selected live environment, owning execution, generation/owner identity, lifecycle state, and uncertainty/recovery evidence. Runtime workers may acquire/observe/complete an existing permit under narrow privileges; they may not create another study binding, choose a different authority, or rebind live admission. Local tests use isolated task-owned PostgreSQL fixtures, never a production/main database. Document the future shared-service/lifecycle ownership needed by P06/P07.

Admission precedes preparation/provider invocation. Competing accepted work may fail safely or retry within a finite policy; it cannot obtain a second live slot or an unlimited wait loop. Once preparation begins, its original 90-second deadline continues. Hold the permit through the execution's human approval and scheduled wait; expose this serialized study behavior explicitly.

Worker ownership/leases and live execution admission are distinct. Safe recovery can resume the same admitted execution with a new owner only when an old path cannot issue conflicting work. Fencing protects local writes; it cannot cancel a request already accepted by the provider. It also cannot, by itself, stop a process paused between its final local authorization and the actual transport send. Keep admission blocked while that dispatch path may resume; ownership transfer requires proof that the old path is retired, not merely a higher fencing generation. If completion is uncertain, keep the permit blocked, preserve the spent reservation, and make the intervention requirement visible. A client timeout or expired lease is never proof of provider completion.

Provide a narrow documented administrative recovery procedure, reusing the command layer where possible: verify exact study/environment/execution/generation and terminal engine/application identity, inspect provider evidence where available, then record a justified resolution. Do not add automatic force release. If external completion cannot be established, leave live admission blocked. Purely local fixtures may supply explicit simulated completion evidence; label it as such.

Prove with independent processes/database connections: two claimants for the selected live environment admit one execution; preview/staging and mismatched authority bindings cannot invoke the provider; restart/replacement does not create a second permit; a stale owner cannot complete/release it; uncertainty survives DB/client restarts and does not auto-expire. Also show the normal known-completion path releases the permit exactly once. These are deterministic policy tests, not proof of real provider cancellation.

## 7. Durable audit, usage, and safe read surfaces

### 7.1 Persistence and transaction boundaries

Extend existing `execution_events` and attempts using new ordered goose migrations and sqlc queries. Do not edit applied migrations `00003` or `00004`, disable their invariants, reset retained volumes, or reconstruct past provider usage from traces. Preserve schema ownership validation, migration locking, principal separation, immutability, tenant/environment foreign keys, and effect uniqueness.

Execution audit records must identify the verified environment, tenant, subject/delegated actor/client, execution, action/resource, proposal/decision revision where relevant, database decision time, outcome/reason, and applicable agent/policy/release identity. Keep payloads minimal. Persist transition/effect and required audit atomically. For a denied operation against a safely resolved execution in the caller's scope, persist the denial in a deliberate committed boundary without rolling it back along with the denied mutation. Requests with unverified identity or no safely resolved execution keep the existing safe rejection/security-recording path: never fabricate attribution, attach an event to a foreign execution, or expose its existence. Missing identity stays absent/unverified; this increment does not require a new general audit platform for unauthenticated traffic. Do not create an audit success record for an effect that rolled back.

The usage ledger must identify a stable local event/attempt, environment/tenant/execution, model mode/provider/model/configuration, tool where applicable, attempt ordinal, available provider operation ID, reserved and observed quantities, quantity source/quality, rate/currency provenance, estimated or reconciled amount, and explicit uncertainty. Trace IDs are optional correlation, never primary accounting keys.

Define deduplication at the attempt/observation boundary: the same response or activity replay creates no second usage charge; a genuinely new request is another attempt even when the provider omits its ID. Do not deduplicate unrelated attempts by a nullable provider ID. Reject conflicting observations instead of overwriting the first silently. Later reconciliation adds attributable knowledge about the same attempt, not another logical charge; retain the original uncertainty history.

Historical P04 mock executions remain synthetic with their existing identities and units. If a migration adds ledger entries for them, use only provable stored values, label their historical origin, and test rerun idempotency. Never synthesize provider-reported tokens, rate versions, or a paid amount for them.

Database persistence is required for accounting/effects; telemetry export is not. A failed audit transaction rolls back the protected effect. An unavailable reservation/usage store prevents a new provider attempt. A failed Collector cannot delete or roll back committed audit/usage. State these different failure behaviors in code, tests, and operations documentation.

### 7.2 Contract-first usage endpoint and UI

Implement the already planned `GET /api/v1/usage` through a Go-owned application service and generated TypeScript client. Update `contracts/http/openapi.yaml` first, select the next compatible contract version under current rules, run `make generate`, and extend validation/parity/generation checks. Never hand-edit generated outputs.

Select a finite query/result shape with a bounded time window or execution filter, explicit aggregation dimensions, and bounded results. Define null/unknown/partial versus numeric zero, synthetic versus live quantities, price as-of/source, and completeness in the schema. Do not expose raw prompts, provider response bodies, internal credentials, or unrestricted SQL/filter expressions.

Use an explicit server-owned `usage:read` action as the selected default, granted once to the synthetic operator fixture and never silently reinstated after revocation. Reuse current environment/tenant/resource policy and execution visibility; possession of the action must not expose another tenant's totals or executions. Test operator access, viewer/missing action, foreign tenant/environment, revoked access, invalid filters, and pooled context isolation. Do not give MCP/product agents human-approval authority.

Add a compact usage section to the existing execution/journey experience: model mode, attempts/reservations, synthetic or reported quantities, and known/estimated/unknown cost status. Preserve session epoch handling, late-response invalidation, logout, tenant switching, and safe errors. No separate billing application is needed.

## 8. Database decision time, revocation, and replay

Preserve the P04 transactional resolver used by both signal and timer paths. The durable decision wins according to database acceptance, not signal arrival, a browser clock, or which Temporal selector happens to run first.

- Acquire the required execution/decision locks, then sample database wall-clock time at the acceptance point. PostgreSQL `now()`/`CURRENT_TIMESTAMP` represent transaction start and are not sufficient when lock waits cross expiry; use the existing `clock_timestamp()` approach correctly or demonstrate an equivalent boundary. [R03, R04]
- Accept a new decision only when `decision_time < approval_expires_at`; equality is expired. A prior accepted revision-bound decision remains authoritative when its signal arrives later. An idempotent replay returns that recorded decision without applying the first-acceptance deadline again.
- A timeout resolver must consult committed decisions under the same arbitration before setting expiry. A transaction opened before the deadline but admitted after waiting on the lock is not an on-time decision.
- A late provider response cannot extend preparation or establish a new proposal after the persisted preparation deadline. The accounting observation may still be recorded honestly.
- Before the protected effect, apply the intersection of current membership, current action/resource/field policy, original delegation, and versioned agent allowlist. A later promotion cannot broaden an earlier execution.
- Serialize the relevant authority check and internal effect with the policy mutation boundary. Test revocation committed before effect admission and controlled concurrent revocation/effect ordering; document the transaction linearization, not an impossible promise to reverse already committed effects.

Preserve P04's immutable approved content even if the contact changes later, unique execution effect, canonical request matching, run binding, duplicate start/signal behavior after completion, and `make reconcile-execution` restrictions. Reconciliation cannot start a new run, reset a budget, invent an accepted decision, release an uncertain provider permit, or repeat an effect. Keep workflow code deterministic and replay-compatible; external I/O and telemetry export belong in activities/adapters.

## 9. OTel, LGTM, and investigation

### 9.1 One real ingestion path

Pin a released official Grafana OTel development bundle image by immutable digest and inspect its actual included Collector/backends. Use that Collector for the local acceptance path, with logs, metrics, and traces enabled. Keep Grafana private with non-default credentials; bind any host access only to explicit loopback addresses. Backend APIs/OTLP must not become browser-accessible public endpoints.

Choose and document one log route per component: for Go, a compatible `slog` bridge/OTLP exporter or explicit structured-log forwarding; for Next and Nginx, a supported forwarding/export path that preserves their identities. Prove the records reach Loki. JSON in `docker logs`, trace IDs on stdout, a debug exporter, or a healthy Grafana container is not ingestion evidence. Avoid duplicate export of the same application event.

Configure finite queues, exporter timeouts, retry windows, memory, flush/shutdown duration, and local storage/retention. Record actual settings per backend; the initial target is 24 hours where supported. The planned cloud 10 GiB PVC is not an enforced local Docker volume quota. Measure/report local disk and memory behavior without pretending P07 storage has been provisioned. No lossless-delivery claim or extra broker is required. [R07, R08]

Disable optional privileged host/eBPF instrumentation. Do not mount unrestricted host filesystems or the Docker socket to satisfy a dashboard. Missing host metrics can be explicitly unavailable while application/runtime measurements are populated.

### 9.2 Identity and asynchronous correlation

Preserve the P01 resource conventions:

| Field | Meaning |
| --- | --- |
| `service.name` | Distinct API, worker, dispatcher, Next and entry component identities |
| `service.namespace` | `rdv2.<environment-id>` |
| `service.instance.id` | Per-process/runtime instance identity |
| `service.version` | Existing component release/build identity; do not silently change it to the target product SemVer |
| `deployment.environment.name` | Development/staging/production tier under the environment contract |
| `rdv2.environment.id`, `rdv2.runtime.target` | Exact environment and local/GCP execution target |
| `rdv2.release.id`, `rdv2.source.revision` | Observed release and attributable source |

Execution, command, workflow/run, attempt, agent/prompt version and approved revision belong in safe trace/log correlation and durable records. Tier alone does not identify a preview or candidate. Record the semantic-convention/module versions used; `rdv2.*` names are project attributes. [R09]

Instrument meaningful boundaries: API/MCP handling, durable acceptance/outbox, dispatcher delivery, workflow activities, reservation/admission, tool/model calls, approval/expiry, and final effect. Propagate only a whitelisted bounded trace context or use explicit span links. Never trust baggage as authorization. Do not retain a span across a five-minute human wait or future scheduled effect just to draw a continuous trace.

Initialize providers in composition roots and reuse the existing Next instrumentation entrypoint. Keep exporters/SDK details out of domains. Use Temporal's replay-aware facilities; replay must not increment business usage or duplicate application audit. Do not fabricate browser spans: a browser exporter is not required. Link the request/async journey and show genuine Next page-request traces separately where appropriate.

### 9.3 Metrics, labels, and dashboards

Collect bounded metrics for request rates/latency/errors, outbox pending/inflight/dead counts and oldest age, dispatcher claims/retries/delivery time, workflow outcomes/waits/activity failures, model/tool attempts and latency, budget stops, and telemetry export/drop failures. Keep metrics as operational observations; billable totals come from the durable ledger.

Use finite dimensions such as component, route template, operation, mode, allowed model/tool, and bounded result code. Do not use subject/tenant/contact/execution/command/trace IDs, raw URL paths, request text or free-form errors as metric labels. Keep high-cardinality identifiers out of indexed Loki labels; use safe log fields/structured metadata. Deliberately control environment/release cardinality across ephemeral lifetimes. [R10]

Provision the three small dashboards already specified by the project:

1. **Reference journey:** requests, outcomes, preparation/model latency, attempts, approval waits, and lookup of correlated records.
2. **Platform health:** actual service/process state, outbox backlog/dead rows/age, worker/dispatcher behavior, and available resource measurements.
3. **Study cost and usage:** synthetic and live usage separated, reserved/known/uncertain quantities, estimate provenance, and clear unknowns. Cloud infrastructure/billing panels state not provisioned/not measured; never show invented GCP spend.

Use real series/records; do not hard-code dashboard values to pass a screenshot. If ledger-backed aggregates are needed, use a minimal read-only projection with current policy and bounded queries, not a new export platform. Operational Grafana access is owner administration and does not replace the tenant-authorized usage endpoint.

Include the planned cost-per-success analysis for one explicit execution cohort/window and currency: attributable attempt costs, including failed attempts and failed executions in that cohort, divided by its successful outcomes. With zero successes the result is undefined; with missing quantities/prices it remains partial or unknown. Verify the arithmetic and denominator with labeled fixtures; do not assign paid cost to deterministic mock units or claim actual cloud efficiency.

### 9.4 Investigation, redaction, and degraded telemetry

For a known deterministic journey, retain its environment, release, execution/command/attempt IDs, relevant traces, successful Loki queries, and Prometheus query results in the same time window. Metrics need not carry a per-execution label. Capture the exact query and returned data, not just a screenshot or dashboard URL. Correlate the same execution with PostgreSQL audit/usage and the safe application read model.

Inject synthetic secret/payload markers into instructions, contact fields, token-shaped values and provider error fixtures. Check telemetry, stdout/forwarded logs, API errors, workflow history, and exported evidence for leakage. Required business proposal storage remains governed application data; do not confuse it with permission to export full payloads. Disable content/chain-of-thought capture. Redact at the source and use Collector controls as defense in depth. [R11, R12]

Stop or make the Collector/backend unavailable during a journey, then restart the application/worker and query the durable records. Business behavior, budgets, audit and usage must remain correct; exporter failure must be bounded and diagnosable. Also exercise unsampled traces and queue/drop behavior with controlled fixtures. Document telemetry loss honestly; do not promise replay of signals that were dropped.

Keep health semantics: model/telemetry outage does not fail process liveness; API readiness checks the required DB/schema path; a temporary Temporal outage may leave commands durably queued; worker readiness reflects its actual engine connection/registration. Verify Next and entry health independently so a successful API probe does not hide a failed web component. Do not invent probes or resource metrics that the selected local profile does not implement.

## 10. Verification and acceptance matrix

### 10.1 Evidence levels

Use focused units/property fixtures for parsing, budget arithmetic, rounding, redaction and policy; PostgreSQL integration tests for transactions/locks/deduplication; the real SDK plus local transport for provider wiring; Temporal test suite/replay for orchestration; real Compose processes for crash/restart and end-to-end investigation.

Time skipping and injected clocks accelerate most cases. They do not replace real local kill/restart evidence at the relevant barrier, actual database lock contention, or real queryable LGTM signals. Reuse P04 barriers and fixtures. For safety-critical races, run focused Go `-race` tests where supported and state their actual coverage; do not claim database serialization or the whole containerized integration suite is proven by the race detector.

The independent review must focus on the concrete risks below. Correct in-scope findings and rerun affected checks. Do not require redundant tests of generated code or repeat unrelated expensive suites without a remaining risk or required gate.

### 10.2 P05 acceptance IDs

Every row is mandatory for **local P05** unless it explicitly identifies a later gate. Record command, exit status, tested source/release, environment, mode, expected behavior, observed behavior, and evidence path. One scenario may satisfy several rows if its assertions prove each requirement.

| ID | Required evidence |
| --- | --- |
| P05-A01 | Baseline recovered; P04 source/runtime/harness/integration identities distinguished; current paths and initial failure/warning inventory recorded; no unknown storage treated as fresh. |
| P05-A02 | New migrations pass on fresh storage and retained P04 schema/data; `00003`/`00004` unchanged; existing immutable decisions/effects/attempts preserved; historical mock values not relabeled live. |
| P05-A03 | Fourth model call, fourth tool call, seventh step and excess token reservation denied before adapter invocation; simultaneous last-slot contenders admit one; persisted counters remain monotonic and consistent. |
| P05-A04 | At least one real worker-process crash after reservation/before known completion; restart preserves spent budget, attempt identity, original deadline, and safe uncertainty. |
| P05-A05 | Persisted successful result is reused after activity/worker retry with no new call or usage event; response-loss fixture records unknown outcome; late completion cannot overwrite terminal/proposal state. |
| P05-A06 | Pinned GenAI SDK is constructed by the real composition path; local wire fixtures prove backend/configuration/output limit and exact send counts for success, 429/5xx, malformed output, timeout and cancellation; no external inference/ADC lookup. |
| P05-A07 | Finite aggregate input/context reservation and output limits are enforced; synthetic/reported/reserved/unknown units remain distinct; rate-version/rounding/partial-cost fixtures are correct. |
| P05-A08 | Backoff/restart/lock delay does not extend the persisted 90-second preparation deadline; call timeout uses remaining time; late results do not create a valid new proposal. |
| P05-A09 | Two independent claimant processes admit at most one live execution; wrong environment/authority and preview/staging live settings fail before invocation. A competitor stays denied during `awaiting_approval` and the `dueAt` wait. Release occurs once only after durable terminal state and resolution of all dispatch/provider uncertainty. |
| P05-A10 | Stale owner, lease expiry, restart and simulated accepted-but-unresolved provider work cannot release or duplicate the live slot. Pause an owner after reservation/final local authorization but before transport, attempt takeover/release, then resume it and count actual sends: admission stays blocked while the old path can resume; recovery proves retirement, and no overlapping call is emitted. |
| P05-A11 | Trusted `ToolInvoker` uses current shared policy and the pinned allowlist; unknown tool/model, self-approval, foreign contact/tenant, forged authority, invalid args and injection fixtures invoke no unauthorized operation. |
| P05-A12 | A decision accepted before DB expiry still wins after delayed signal/timer delivery; a transaction blocked past expiry and equality-at-deadline fail; stale/conflicting/idempotent decisions preserve P04 semantics. |
| P05-A13 | Membership/action/resource revocation committed before effect admission yields no effect; controlled concurrent revocation/effect ordering is documented; later grants cannot widen original delegation. |
| P05-A14 | Real approval wait restart, due-time continuation, completed-run redelivery and retained replay history preserve one effect, approved content, run binding and ledger identity; reconciliation creates no new work/budget. |
| P05-A15 | Mutation and audit are atomic; audit failure rolls back the protected effect; a denied execution-associated action has a durable safe outcome where the DB is available. Unverified/unbound requests fabricate no actor/tenant/execution association and cannot modify foreign audit history; no success audit exists for a rolled-back effect. |
| P05-A16 | Usage deduplicates the same observation/replay and counts genuinely new attempts separately; missing provider IDs, unknown outcomes, conflicting observations and later reconciliation remain truthful. |
| P05-A17 | Database outage before reservation permits no call; outage after possible dispatch leaves durable unresolved evidence and blocks unsafe new dispatch; recovery cannot turn unknown into zero. |
| P05-A18 | Contract-first `GET /api/v1/usage` and minimal UI work; operator/viewer/foreign/revoked/invalid-filter cases and session/logout/tenant-switch behavior preserve visibility and unknown/partial values. |
| P05-A19 | LGTM image/config/modules pinned; actual traces in Tempo, logs in Loki and metrics in Prometheus are queryable; no debug/stdout-only substitute or duplicate ingestion. |
| P05-A20 | Known HTTP/web and MCP journeys show correct environment/runtime/release and async correlation through dispatcher/worker/tool/model/effect; Next/entry identities remain distinct; no invented browser trace. |
| P05-A21 | Three provisioned small dashboards contain real local data; outbox failure/age and usage uncertainty visible; known-execution queries and audit/usage joins reproduce the investigation. Cost-per-success fixtures include failed attempts, undefined zero-success denominator, and partial/unknown cost. |
| P05-A22 | Collector/backend outage plus an application/worker restart does not erase audit/usage, refund attempts or corrupt the effect; unsampled/drop scenarios have the same durable outcome; exports/flush terminate within configured bounds. |
| P05-A23 | Payload/secret marker scan and exported-series/label inspection show no leakage or uncontrolled metric/Loki cardinality; no privileged host collector or public OTLP path. |
| P05-A24 | Existing HTTP/MCP identity, contracts, generated-code checks, browser flow, health semantics, P04 fences and affected replay fixtures pass; focused concurrency test coverage is reported accurately. |
| P05-A25 | Evidence harness propagates every failed command/query, detects unknown storage/identity, and rejects mixed-source evidence; source-frozen complete `make check` and mandatory runtime suites pass with documented warning disposition. |
| P05-A26 | Affected docs/ADRs/CHANGELOG/status/traceability and pt-BR report are complete; local P05, remote/live pending, retained resources and cleanup candidates are accurately distinguished. |

Map these new IDs to existing acceptance IDs without renumbering them:

| Existing requirement | P05 contribution and limit |
| --- | --- |
| `WS-A06`, `AI-02` | Durable budgets, adapter accounting, admission and uncertainty locally; live provider behavior remains later. |
| `WS-A07`, `OBS-01..03` | Local ingest, health, dashboards, investigation and telemetry-failure proof; explicitly preserve remote requirements in `OBS-02`. |
| `WS-A05`, `RUN-01..03`, `SEC-03` | Local restart/replay/decision-time/revocation regression; remote timer and restart obligations remain. |
| `WS-A03`, `WS-A04`, `SEC-02`, `MCP-01` | Authorization and contract regressions affected by tool wiring and usage; no universal MCP-client claim. |
| `FIN-02` | Durable usage and cost-provenance semantics with synthetic/provider-response fixtures; actual live usage remains unverified. |
| `WS-A13` | Trustworthy source, docs, evidence and next-step handoff. |
| `AI-01`, `WS-A11` | Live Vertex, GCP and KEDA remain later gates; adapter tests do not satisfy them. |

Do not mark a whole remote/live acceptance row verified from its local P05 contribution. Local P05 may be verified with no real inference, because that is its specified gate.

## 11. Files and command contract

### 11.1 Expected change surface

These are existing locations or explicitly proposed additions. Inspect before editing; do not create duplicate layouts because an old plan used an illustrative path.

| Area | Paths / treatment |
| --- | --- |
| Maestro | `internal/platform/maestro/`, `agents/followup-assistant/`; add provider adapter beneath a suitable existing adapter boundary |
| Capability and data | `capabilities/customer-service/{public.go,application,ports,adapters/postgres,adapters/temporal}`, `database/migrations/`, `database/sqlc/queries.sql`, `capabilities/customer-service/adapters/postgres/queries.sql`; journey SQL also exists in `adapters/postgres/followups.go`; preserve the current layout |
| Worker/dispatcher | `apps/worker/internal/runtime/runtime.go`, `apps/worker/cmd/`; dispatcher is `apps/worker/cmd/dispatcher/main.go`, not a new `apps/dispatcher/` tree |
| Contracts/read surface | `contracts/http/openapi.yaml`, `contracts/mcp/` only where affected, `apps/api/internal/httpapi/`, generated client under `packages/api-client/`, existing `apps/web/` journey |
| Identity/configuration | Existing `authz` policy/action definitions, seed grant-set mechanism, `config/environments/`, version lock and module/workspace locks |
| Telemetry/runtime | `internal/platform/telemetry/`, Next instrumentation, `platform/local/`, `platform/entry/` only for necessary logging/routing/health changes |
| Dashboards | Small provisioned definitions beside platform telemetry configuration; choose/document the path rather than creating a monitoring framework |
| Commands/tests | `Makefile`, `ops/rdv2.sh`, affected `tests/`/Go packages, existing test barriers, proposed `ops/evidence/p05-evidence.sh` |
| Documentation | Affected ADRs, observability/FinOps, Maestro/contracts, version policy, local onboarding, delivery/status/evidence/traceability, CHANGELOG and this prompt |

### 11.2 Verification entrypoints

Preserve current command names. Add only two focused discoverable targets, or use equivalent existing targets with an explicit mapping: `make test-maestro ENV=<id>` for durable budgets/adapters/admission and `make test-observability ENV=<id>` for real ingestion/investigation/failure checks. They must exist before being documented as runnable and must not contact a real model provider.

The implementation run must execute the applicable current commands, in a state-aware sequence:

```bash
make doctor
make bootstrap ENV=local-dev
make hooks
make generate
make check-generated
make check-contracts
make check-conventions
make check
make build
make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
make status ENV=local-dev
make smoke ENV=local-dev
make test-integration ENV=local-dev
make test-entry ENV=local-dev
make test-mcp ENV=local-dev
make test-workflows ENV=local-dev
make test-maestro ENV=local-dev
make test-observability ENV=local-dev
make test-e2e ENV=local-dev
```

Use a validated task-owned fresh environment as well as retained P04 storage for migration/evidence claims; use existing naming and one selected `https://localhost:8443` entry at a time. Do not run disruptive suites concurrently against one environment. Install trust only through the documented procedure when needed; never use insecure TLS flags. `make down` preserves volumes.

Create `ops/evidence/p05-evidence.sh <environment-id>` with a self-test mode consistent with the current harness. Preserve H01's distinction between missing, present and query-failed storage. Capture source/release identity before execution; fail if it changes mid-run. Record command exit codes even through pipes/log capture, validate required queries return expected data, and never treat an empty result as a pass by default.

When local `govulncheck` cannot reach `vuln.go.dev`, preserve the failure and use the existing authorized exact-source hosted check route if available. Record both the helper workflow SHA and the source checked out. Otherwise report the gate as blocked. A green repository-conventions run, skipped scanner, or scanner result from a different source is insufficient. Do not weaken scripts or checks to make a restricted network look successful.

## 12. Errors, warnings, and stop conditions

Maintain a small findings table with ID, command/source, observed error or warning, impact, action, and rerun evidence. Reproduce in-scope failures before fixing them; resolve their causes instead of changing an assertion to accept a weaker invariant. Correct relevant inherited defects exposed by this work and identify unrelated issues without broad cleanup.

Inspect build/lint/test output, migrations, SDK errors, Collector validation/startup, backend startup and query results, data-source provisioning, Temporal worker/replay logs, browser failures, and shutdown. Fix applicable schema/configuration warnings, unsupported components, duplicate instrumentation/export, dropped-queue surprises, and stale paths/version claims. A warning may be documented only with a concrete explanation of why it does not invalidate a required gate; do not suppress it globally.

Version-specific cautions from research:

- Verify Go OTel core, logs API/SDK, bridges, exporters and instrumentation independently; their maturity/version numbers can differ. Do not assert that every component is stable or that all Go logs are beta from a generic page. [R06]
- Current GenAI conventions have moved to their dedicated repository and are evolving. Record the convention/schema used and keep content capture disabled; do not refresh the entire telemetry stack merely because current examples changed. [R12]
- Collector batching/configuration examples can change between releases. Validate with the pinned included binary; resolve applicable duplicate-batching/deprecation warnings rather than copying an old configuration or forcing a newer feature. [R13]

Stop the affected operation for an unknown/mismatched target or ownership record, unsafe migration of existing data, unresolved accepted-decision conflict, inaccessible mandatory validation, real access denial, or required destructive expansion. Never fabricate SDK methods, image digests, model availability, prices, source SHAs, query results, or test success. Continue independent local work and report the exact blocker.

Do not reopen owner-approved governance deferrals or make pending P04 cleanup a prerequisite. Internal engine gRPC plaintext on the isolated Compose network, no KEDA, and the inherited containerized race-test limitation remain explicitly scoped unless this work actually changes and proves them.

## 13. Evidence, handoff, and completion

Keep sanitized evidence under `artifacts/evidence/v0.1.0/RDV2-WS-P05/<environment-id>/`. Keep secrets, credentials, token-bearing browser artifacts, provider keys and raw private diagnostics under ignored protected storage. Audit/usage rows are durable application state; export only the safe fields needed for evidence.

Each evidence manifest/report identifies prompt/revision, timestamp/timezone, repository/base/source SHA or dirty-tree digest, checked source versus helper workflow, images/content digests, local release, environment/kind/runtime target, database/migration version, agent/model/configuration versions, mode, command/exit result and acceptance IDs. Preserve known execution/command/attempt correlation without raw sensitive payloads.

Deliver `RELATORIO-P05.md` in pt-BR with:

1. Outcome: implemented/verified/blocked local P05, with mandatory IDs and exact evidence.
2. Actual base/head/source/build identities and changed files, grouped by why they changed.
3. Decisions and tradeoffs, especially full-execution live serialization, unknown provider work, finite context reservations, and audit-versus-telemetry behavior.
4. Tests executed, initial failures, fixes, remaining warnings/limitations, real process recovery and one reproducible investigation.
5. Model evidence explicitly separated: deterministic journey, local SDK transport tests, actual Vertex **not executed**, GCP **not deployed**.
6. Usage/cost facts with synthetic/known/estimated/unknown distinctions and any unavailable rate/access inputs.
7. Reproduction commands, safe access paths, dashboard/query locations and current process/resource inventory.
8. Documentation/ADR/traceability updates and any required remote/live gate still pending.
9. Exact cleanup candidates with ownership, purpose and size where measurable; separate retained evidence/caches from disposable outputs. No cleanup without the applicable owner authorization.
10. Reviewable branch/PR and the next action. P06 is not automatically started; integration is handled under existing change-specific authority.

Update `docs/execution/status.md`, `docs/execution/evidence-index.md`, the implementation plan, acceptance/traceability, README/onboarding, affected ADRs and architecture/platform documents, version lock, and CHANGELOG. Preserve original acceptance IDs and ADR history; allocate any genuinely new ADR from the actual register. State which reviewed documents needed no changes and why.

**Completion rule:** local P05 is `verified` only when P05-A01..A26 have attributable passing evidence, findings that affect those gates are resolved, and the handoff is complete. A required blocked local check keeps the increment unverified. Later live/GCP evidence remains explicitly pending and does not falsely block an otherwise complete deterministic P05. `v0.1.0` remains unreleased.

## 14. Source register

### 14.1 Project evidence and paths

Repository observations below were inspected at `2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da`. These links freeze the refinement evidence; implementation must inspect current state too.

| Source | Address / canonical path |
| --- | --- |
| Inspected baseline | <https://github.com/guiofsaints/rdv2-lab/tree/2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da> |
| P04 integration and administrative record | <https://github.com/guiofsaints/rdv2-lab/pull/6> · <https://github.com/guiofsaints/rdv2-lab/pull/7> |
| Source-frozen complete H01 check | <https://github.com/guiofsaints/rdv2-lab/actions/runs/47734355255> |
| Status and verification provenance | <https://github.com/guiofsaints/rdv2-lab/blob/2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da/docs/execution/status.md> |
| Guided Engineering / scope | `ROADMAP.md` §§2, 3, 5, 6, 8; `docs/engineering/agent-harness.md`; `prompts/RDV2-WS-P04.md` |
| P04 corrections | `prompts/RDV2-WS-P04-CORRECTIONS.md`; `artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections/RELATORIO-P04-CORRECTIONS.md` |
| Existing reservations and schema | <https://github.com/guiofsaints/rdv2-lab/blob/2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da/database/migrations/00003_durable_followups.sql> · `database/migrations/00004_decision_binding_repair.sql` |
| Durable execution and Maestro | `docs/architecture/adr/0006-durable-workflow-and-outbox.md`; `docs/architecture/adr/0011-bounded-maestro-and-trust.md`; `docs/architecture/maestro-and-workflows.md` |
| Audit/usage/observability | `docs/architecture/adr/0008-otel-audit-and-usage.md`; <https://github.com/guiofsaints/rdv2-lab/blob/2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da/docs/platform/observability-and-finops.md>; `docs/engineering/playbooks/observability-finops.md` |
| Wire contracts and usage operation | `contracts/http/openapi.yaml`; `contracts/mcp/`; `docs/architecture/contracts.md`; ADR-0005 and its amendments |
| Identity and environment | `docs/architecture/identity-and-security.md`; ADR-0013; `config/environments/`; current `internal/platform/authz/` |
| Governance/evidence | `AGENTS.md`; `CONTRIBUTING.md`; ADR-0014 and amendments; `docs/engineering/playbooks/{repository-conventions,evidence-handoff}.md` |
| Runtime and versions | `Makefile`; `ops/rdv2.sh`; `config/versions.lock.yaml`; `go.mod`; `pnpm-lock.yaml`; `apps/worker/internal/runtime/runtime.go` |

### 14.2 Primary external references

Reviewed on 2026-12-07. External sources establish tool semantics; they do not prove RDV2 behavior or grant authority. Use documentation and source for the exact installed release. Live provider access, final GA model choice and billing facts require later environment evidence.

| ID | Source and URL | Use in this increment |
| --- | --- | --- |
| R01 | Google Gen AI Go SDK: <https://github.com/googleapis/go-genai> · <https://pkg.go.dev/google.golang.org/genai> | Official adapter, explicit backend/configuration, transport/retry and usage mapping; inspect the selected tagged implementation. |
| R02 | Temporal activity failures: <https://docs.temporal.io/encyclopedia/detecting-activity-failures> · Go error handling: <https://docs.temporal.io/develop/go/best-practices/error-handling> | Timeouts can overlap attempts; cancellation is cooperative; finite retry/error policy does not replace durable claims. |
| R03 | PostgreSQL 18 date/time functions: <https://www.postgresql.org/docs/18/functions-datetime.html> | Transaction-start time versus actual database decision time after lock waits. |
| R04 | PostgreSQL 18 locking: <https://www.postgresql.org/docs/18/explicit-locking.html> | Transaction/row-lock ordering, concurrent reservations, decision/expiry and revocation/effect serialization. |
| R05 | Temporal Go testing: <https://docs.temporal.io/develop/go/best-practices/testing-suite> | Deterministic tests and replay complement real engine/process crash evidence. |
| R06 | OTel Go: <https://opentelemetry.io/docs/languages/go/> · instrumentation: <https://opentelemetry.io/docs/languages/go/instrumentation/> | Per-component support, providers, logging bridge/export, metrics, tracing and shutdown. |
| R07 | OTel Collector resiliency: <https://opentelemetry.io/docs/collector/resiliency/> | Finite queues/retries, drop behavior and limits of telemetry durability. |
| R08 | Official LGTM development bundle: <https://github.com/grafana/docker-otel-lgtm> | Included Collector/backends, tagged image configuration and development-only scope. |
| R09 | OTel deployment conventions: <https://opentelemetry.io/docs/specs/semconv/resource/deployment-environment/> | Environment tier versus service/namespace identity; retain explicit environment/release correlation. |
| R10 | Loki cardinality: <https://grafana.com/docs/loki/latest/get-started/labels/cardinality/> | Keep execution/trace IDs out of indexed labels. |
| R11 | OTel sensitive-data handling: <https://opentelemetry.io/docs/security/handling-sensitive-data/> | Minimize payloads, redact secrets and verify exported data. |
| R12 | GenAI conventions: <https://github.com/open-telemetry/semantic-conventions-genai> · <https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-spans.md> | Evolving convention versions and opt-in sensitive content; content capture remains disabled. |
| R13 | Collector batching migration guidance: <https://opentelemetry.io/blog/2026/collector-batching-migration/> | Validate configuration/deprecations against the pinned binary; avoid blind copying or unnecessary stack upgrades. |

### 14.3 Revision history

| Revision | Date | Change |
| --- | --- | --- |
| 1.0 | 2026-12-07 | Initial refined P05 prompt based on integrated P04, its corrections and current schema; adds durable accounting/admission, locally tested live-adapter wiring, queryable LGTM, adversarial gates and truthful local/live separation. |