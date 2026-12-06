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
