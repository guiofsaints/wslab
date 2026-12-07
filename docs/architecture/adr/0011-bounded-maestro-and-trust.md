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

**Single live execution.** A `vertex` execution is admitted only in the environment named by the operator-written `rdv2_foundation.live_binding` row (the registered `main` database; the runtime cannot write it). Admission inserts the one active row of `rdv2_customer_service.live_permits` (unique partial index); a competitor fails fast with `live_busy` and calls nothing. The permit is held through approval and the `dueAt` wait and released once, with the terminal state, unless a dispatch outcome is unknown: then it becomes `uncertain` and blocks every later admission until an attributable resolution (`known_completion`, `provider_evidence`, `simulated_completion` or `retired_without_send`) is recorded through `ResolveLivePermit`. A dispatch is confirmed durably before the transport is used. The operator command for that resolution is not exposed yet: no live environment exists before P07.

**Trusted tools.** The worker calls the contact read only through a `ToolInvoker` that re-evaluates the current shared policy and the pinned allowlist (`contacts.read`) with the delegation recorded at acceptance; model output cannot name a tool, widen arguments or approve.

**Vertex adapter.** `internal/platform/maestro/vertex` uses `google.golang.org/genai` v1.80.0 with backend, project, location, API version and base URL set explicitly (environment variables cannot redirect it), one request per attempt (no SDK retries, no automatic function calling or continuation, redirects refused) and the output limit as `MaxOutputTokens`. Only `apps/worker/internal/runtime` may import it (architecture test). It is verified against a controlled local transport with a fake token source: success, 429/5xx, malformed output, timeout and cancellation, with exact send counts. **Live Vertex was not executed**; no GCP project exists.

Implemented and verified locally in deterministic mode; see the [P05 evidence](../../execution/evidence-index.md). Verification of the live-admission and recovery claims (P05-A09/A10) was reopened on 2026-12-07 by the P05 review (findings F01, F02, F04).
