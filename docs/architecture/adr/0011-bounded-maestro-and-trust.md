# ADR-0011: Bounded Maestro and Explicit Trust

**Status:** Selected for study implementation; not yet implemented or verified.

## Context

The study must demonstrate live agent behavior while keeping execution predictable, inspectable and distinct from engineering automation.

## Decision

Implement a versioned Maestro definition with one GA Vertex AI model adapter authenticated through ADC/workload identity. Select and record the available model during preflight. Keep deterministic mocks in a separate test mode.

Enforce study defaults across the entire execution: at most three model calls, three tool calls and six steps; 512 output tokens per model call; 4,000 user-input characters; approval TTL of 300 seconds. These limits do not reset on activity retry, worker restart or process crash. They are study limits, not business prices or production service commitments.

Persist an absolute 90-second `PREPARATION` wall-clock deadline at the first preparation start. It includes restarts and retry backoff; later approval/timer waiting is excluded. Restarting preparation never grants another 90 seconds.

Before each provider/tool call, atomically reserve an attempt and validate/decrement the remaining durable execution budget. An attempt whose paid outcome is unknown consumes its reservation. Retried outbound calls require another reservation. Disable hidden provider-SDK retries or account for every wire attempt; in-memory counters are insufficient.

Configure one application-worker replica, `maxSurge: 0`, `maxUnavailable: 1` and at most one concurrent activity. Use a durable claim/semaphore wherever parallel paths, retries or replacement overlap could bypass serialization; replica count is not a distributed lock.

Allow only registered tools. Trusted use cases may execute through `DomainToolInvoker`; no mandatory internal HTTP hop is required. The model cannot approve its own action, execute arbitrary tenant code or receive infrastructure administration credentials. Follow the separate [engineering harness](../../engineering/agent-harness.md).

## Alternatives

An unrestricted loop or generic agent builder expands both failure modes and delivery scope.

## Consequences

Budget exhaustion and approval expiry are explicit terminal outcomes. Model output remains untrusted until validated and authorized.

## Verification

Demonstrate live inference, bounded failure, denied self-approval and separate mock evidence under [acceptance](../../delivery/acceptance.md). Crash after reserving an attempt, inject provider/activity retries and verify aggregate limits remain enforced. Verify that backoff and restarts cannot extend the preparation deadline or refund unknown paid attempts.

## Revisit

Change limits only with quality, cost and latency evidence.

## Sources

- [Vertex AI authentication](https://cloud.google.com/vertex-ai/generative-ai/docs/start/gcp-auth)

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

Consequence noted in P01: adding environments must not multiply the study-wide live-model limit of one; the environment record carries model mode `none`/`not_executed` and the proposed worker constraints cannot be overridden. No inference was executed in P01.

## Amendment A2 — RDV2-WS-P04 (2026-12-06): durable budgets with a deterministic provider

The `followup-assistant@1` definition (`agents/followup-assistant/`) runs a fixed path: one authorized contact read, then one call to the deterministic provider `mock-followup@1` (mode `mock`; no live inference). Budgets are durable per execution: at most 3 model attempts, 3 tool attempts and 6 steps, reserved in PostgreSQL before each invocation, never refunded when the outcome is unknown, fenced by owner token and attempt deadline, and reused when a result was persisted. The first 90-second preparation deadline is fixed at the first start and never shifts. The tool read is bounded by the delegation recorded at acceptance (actions and record scope). Model output cannot grant authority: the published proposal is immutable and only a human decision through the web client authorizes the effect.

## Amendment A3 — RDV2-WS-P05 (2026-12-07): bounded accounting, live admission and the Vertex adapter

**Budgets (`followup-budget@2`).** Each model attempt reserves, before invocation and in the same transaction as its attempt row, its output limit (512, so at most 1,536 per execution) and a conservative upper bound of its assembled input (`maestro.InputUpperBound`: prompt, instruction, tool facts and framing; at most 18,432 units per attempt and 55,296 per execution). A request whose bound exceeds the remaining allowance is refused before the adapter is called. Counters are monotonic and checked by guard triggers. The call timeout is `min(30 s, remaining preparation time)` and comes from the persisted attempt deadline; a restart, backoff or lock wait never extends the 90-second preparation deadline. A result that arrives after its attempt was fenced (deadline passed or superseded) is recorded as a `late` observation and never publishes a proposal.

**Ledger.** `rdv2_customer_service.usage_events` is append-only (row and statement triggers, no runtime `UPDATE`/`DELETE`/`TRUNCATE`) and deduplicated by `(attempt, observation)` with the observations `reserved`, `completed`, `late` and `reconciled`. Quantities keep their source: `synthetic` (deterministic provider, never priced), `provider_reported`, `reserved_only`, `not_reported` or `not_applicable` (tools). Unknown quantities and costs stay absent, never zero. Cost is `not_applicable` for mock, `estimated` only from a configured rate version, otherwise `unknown`; no rate is configured in P05. P04 attempts were back-filled from stored values only (`migration_backfill`).

**Single live execution.** A `vertex` execution is admitted only in the environment named by the operator-written `rdv2_foundation.live_binding` row (the registered `main` database; the runtime cannot write it). Admission inserts the one active row of `rdv2_customer_service.live_permits` (unique partial index); a competitor fails fast with `live_busy` and calls nothing. The permit is held through approval and the `dueAt` wait and released once, with the terminal state, unless a dispatch outcome is unknown: then it becomes `uncertain` and blocks every later admission until an attributable resolution is recorded. A dispatch is confirmed durably before the transport is used. (The resolution rule and the operator procedure are replaced by Amendment A4.)

**Trusted tools.** The worker calls the contact read only through a `ToolInvoker` that re-evaluates the current shared policy and the pinned allowlist (`contacts.read`) with the delegation recorded at acceptance; model output cannot name a tool, widen arguments or approve.

**Vertex adapter.** `internal/platform/maestro/vertex` uses `google.golang.org/genai` v1.80.0 with backend, project, location, API version and base URL set explicitly (environment variables cannot redirect it), one request per attempt (no SDK retries, no automatic function calling or continuation, redirects refused) and the output limit as `MaxOutputTokens`. Thinking is held to the least the model allows and thoughts are never returned: a zero thinking budget for Gemini 2.x, and from Gemini 3 the provider's recommended `thinkingLevel: MINIMAL` (RDV2-WS-P08, for `gemini-3.5-flash-lite`; the API refuses a budget and a level together, and MINIMAL does not promise zero thinking, so its tokens stay inside the output limit and are recorded as reasoning units). Only `apps/worker/internal/runtime` may import it (architecture test). It is verified against a controlled local transport with a fake token source: success, 429/5xx, malformed output, timeout and cancellation, with exact send counts. **Live Vertex was not executed**; no GCP project exists.

Implemented and verified locally in deterministic mode; see the [P05 evidence](../../execution/evidence-index.md). Verification of the live-admission and recovery claims (P05-A09/A10) was reopened on 2026-12-07 by the P05 review (findings F01, F02, F04).

## Amendment A4 — RDV2-WS-P05-CORRECTIONS (2026-12-07): retirement before release

**Context.** The P05 review (F01, F04) showed that a terminal execution and an elapsed attempt deadline did not prove that the owner which had passed its final local authorization could no longer send: a paused owner could resume after another execution was admitted. A deadline, a database restart, a terminal row or a later permit generation is not evidence that a process stopped.

**Decision.** Migration `00006` records, in the same transaction as the final local authorization (`ConfirmDispatch`) and on the database clock, the identity of the dispatching process (`host/pid/start-time`, written once, only while the attempt is reserved and its deadline open; `00007`, after the independent review, refuses an identity at insert, takes the confirmation time from the database clock and makes an attempt tracked only when the current runtime says so). Attempts reserved before `00006`, or by a worker built before it that still runs during the upgrade, are untracked: whether and by whom they were sent is unknown, and the procedure refuses their permit (`dispatch_untracked`). An uncertain permit is released only by the operator procedure in the [runbook](../../operations/runbooks.md#resolving-an-uncertain-live-permit), which verifies binding, environment, execution, generation and the execution's own closed engine run, requires every confirmed dispatch process to be proven retired by an observation made after the permit became uncertain (locally a `docker inspect` snapshot taken on the operator's host: container removed, stopped, or restarted after the confirmation; running, paused and restarting are refused) and accepts only the resolution the recorded attempts require: `retired_without_send` (no confirmed dispatch), `known_completion` (every confirmed attempt has a recorded completion) or `provider_evidence` (otherwise, with a bounded operator reference recorded as unverified). `simulated_completion` is removed: deterministic fixtures simulate processes and runs only inside tests and never through a runtime path. The permit keeps the resolution, operator, note and a bounded evidence document that separates by origin the database and engine facts, the host retirement observation and the operator's reference; the store re-reads every database fact itself, while the engine status and the retirement observation are supplied by the worker procedure (the store's resolution method is not a public surface); reservations and unknown outcomes are not rewritten. There is no force option and no public surface.

Held permits are never released while a model attempt of the execution is reserved or unknown (database guard, `00007`).

`00008` (owner review of the corrections, 2026-12-07) closes the upgrade window between `00006` and `00007`: while the schema was at 6, `dispatch_tracked` defaulted to true, so a reservation by a worker built before `00006` read as tracked with no confirmed dispatch and would have required `retired_without_send`. The database cannot tell such a row from an unconfirmed reservation of the current runtime, so `00008` makes every reserved or unknown model attempt without a recorded dispatch untracked. Both readings fail closed: the permit is refused (`dispatch_untracked`) and a current worker holding such a reservation is fenced at confirmation, which requires a tracked attempt. Its Down leaves the attempts untracked.

**Consequences.** Recovery after an unknown outcome needs the dispatching container to be replaced or stopped, which the local `make up` does. The Docker retirement source is local to one engine; a cloud runtime (P07) needs its own retirement source for its workload identity (for example a terminated pod UID) before live use. Verified locally with separate OS processes and a counting local transport (`make test-maestro`); no live permit was resolved.
