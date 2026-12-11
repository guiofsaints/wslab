# Maestro and Durable Execution

## Purpose

Build one small, bounded Go runtime harness as a reusable foundation example. Keep its definition and prompt versioned under `agents/followup-assistant/`. Its outcome is an approved customer-service follow-up against synthetic data; this validates the platform and does not implement the business product or a general Agent Builder.

Engineering-agent instructions are a separate concern in [the engineering harness](../engineering/development.md).

## Required provider modes

| Mode | Purpose | What it proves |
| --- | --- | --- |
| `mock` | Deterministic tests and local development | Contract, policy, and lifecycle behavior only |
| `vertex` | One configured live GA model through the Google Gen AI Go SDK | Real provider access, model/tool interaction, usage and telemetry |

Select the actual model identifier during preflight and record it. Use ADC locally and GKE workload identity remotely. Keep inference behind a `ModelProvider` interface; MCP is the tool/context protocol, not the inference API.

If live inference is unavailable, preserve a useful mock environment but leave the live acceptance gate blocked. The UI must display which mode is executing.

## Bounded agent definition

The study defaults are implementation limits, not commercial plan limits:

| Limit | Default |
| --- | --- |
| User instruction | 4000 characters |
| Model calls per execution | 3 |
| Tool calls per execution | 3 |
| Combined decision steps | 6 |
| Model output tokens per call | 512 |
| Model call timeout | 30 seconds |
| Proposal preparation deadline | 90 wall-clock seconds from first preparation start, including retries/backoff/restarts; later human/timer waits are separate |
| Human approval timeout | 300 seconds |
| Concurrent live agent executions | 1 in the study profile |

Also enforce a maximum aggregate token/cost reservation from the selected model's recorded rate table when available. Do not fabricate cost precision if a provider does not return enough usage information. Expose an explicit unknown estimate and rely on hard call/token bounds.

Budgets are durable per execution. Atomically reserve a model/tool attempt and its remaining step/token allowance before invoking it. Persist the preparation deadline once; restarting an activity does not reset it. A reserved attempt with an uncertain outcome still consumes budget. Disable hidden provider-SDK retries or route every actual network attempt through the same accounting. Persist successful bounded results so replay can reuse them without another paid call. If a crash loses a provider response, record the uncertainty and consume another remaining attempt only if policy permits; never grant a fresh full budget.

For this study, run one application worker replica with `maxSurge: 0` and `maxUnavailable: 1`, and configure the SDK's maximum concurrent activity executions to one. Keep all live inference in that activity path. Use durable execution/attempt claims to prevent retries or replacement overlap from invoking the same attempt twice. If another invocation path is introduced, it must share the budget claim and a single live-model slot rather than bypass these limits. A replica count alone is not a distributed lock.

## Minimal interfaces

Implement provider-neutral Go types and ports in `internal/platform/maestro`. Shared Go primitives live under `internal/platform/{identity,database,telemetry,maestro,testsupport}`. The reference capability exposes its public contract in `capabilities/customer-service/public.go`, with domain, application, ports and adapters separated beneath that capability. SDK/provider details belong in adapters and composition roots.

The following is a contract sketch, not a complete source file. Import `context` from the standard library and use the agreed identity value type without SDK dependencies in the interface:

```go
type ModelProvider interface {
    Generate(ctx context.Context, input ModelInput) (ModelResult, error)
}

type ToolInvoker interface {
    Invoke(ctx context.Context, auth AuthContext, call ValidatedToolCall) (ToolResult, error)
}
```

`ModelInput` includes the versioned prompt, bounded context, allowed tool descriptors and remaining budgets. `ModelResult` includes validated text/structured output, requested tool calls, provider request identity where available, and usage. Define these application types before implementing adapters. HTTP uses the versioned OpenAPI 3.0.3 contract; generated HTTP DTOs and MCP wire types are mapped at adapter boundaries rather than imported into the domain.

Use the official MCP Go SDK for external tool exposure and the verification client. Its typed tool helper can infer schemas, but explicit constraints and API/MCP parity tests must cover required/optional fields, lengths, enums, ranges and error behavior. Do not assume a generated Go DTO retains every OpenAPI validation rule. Record the negotiated protocol lifecycle: discovery and tool calls must work for the selected version, without hard-coding a legacy `initialize` handshake as a universal requirement.

Use a trusted in-process `ToolInvoker` calling the capability's public service for this first runtime. Independently prove external API/MCP parity. Do not insert internal network calls merely to label the architecture MCP First.

The model can request an authorized contact read and propose follow-up content. It cannot approve, change tenant, choose arbitrary URLs, execute shell commands, change infrastructure, or expand its tool list. Treat model output as untrusted input to validation and policy.

## Go workflow boundaries

Use the official Temporal Go SDK. Workflow code controls durable sequencing, signals and timers. It must remain deterministic: use SDK workflow time, sleep, goroutines, channels and selectors instead of native equivalents; do not depend on randomized map iteration. Model calls, PostgreSQL operations, HTTP/MCP calls and other external effects execute in activities.

Keep workflow-facing payloads stable and bounded. Ordinary activities use `context.Context`, propagate cancellation and call the shared application services/ports. Use Temporal's replay-aware workflow logger inside workflows; use structured `log/slog` and OTel Go instrumentation for application/adapter execution. Correlate workflow, execution, attempt and trace identifiers without duplicating effects or charging usage on replay.

Pin and verify SDK activity-concurrency and workflow start/reuse options. Keep the worker and durable attempt-claim rules above; changing language does not weaken execution-wide budgets, single-effect guarantees or the approval authorization model.

## Workflow sequence

1. API/MCP validates the caller, input, tenant, and idempotency key; records the execution and `workflow.start` outbox command atomically.
2. KEDA activates the Go dispatcher from the persisted backlog. It starts the stable Temporal workflow and acknowledges delivery. Configure closed-workflow ID reuse to reject duplicates and running-workflow conflict to fail; confirm the expected existing workflow identity before treating a repeated start as delivered. Keep PostgreSQL deduplication beyond Temporal history retention.
3. The warm Go worker runs an activity that loads authorized context and invokes the bounded Maestro. All model/tool network and database calls occur in activities, not deterministic workflow code.
4. Persist the proposal as an immutable revision with `approval_expires_at`, audit the transition, and update the execution projection to `awaiting_approval`.
5. Wait durably for the decision signal or 300-second expiry. The browser connection and initiating access token may expire without losing the execution.
6. The owner approves/rejects through the registered web client. The API re-checks current permissions, records the exact revision-bound decision and outbox command in one transaction.
7. The dispatcher signals the workflow. Both signal and timeout paths invoke the same transactional decision/expiry resolver. A valid decision accepted before the stored deadline remains valid when its signal arrives afterward; the timeout checks the database before establishing expiry. Rejection/expiry terminates without a follow-up.
8. For approval, wait until the requested `dueAt` if it remains in the future. Re-check current authority before the effect.
9. Commit the follow-up once using an execution-scoped unique key. Record success, audit and the final product projection.

No external email, CRM mutation, or message delivery is performed in this reference slice. The UI explicitly describes the action as a record inside the study platform.

## Persistence and credential rules

Workflow inputs/signals carry opaque references, validated identity identifiers and bounded metadata. Do not persist bearer/refresh tokens, provider keys, root credentials, or full customer documents in workflow history. Activities obtain current credentials from the runtime's identity/secret mechanism.

Authorization after a wait is the intersection of current membership, resource policy, initial delegated scope and agent allowlist. A user's later promotion must not silently broaden an existing delegation; revocation must prevent the pending effect.

## Retry and version behavior

Use bounded retries for transient failures and non-retryable errors for invalid input, denied permission, expired approval and policy rejection. Provider timeouts may have already incurred cost: retain an uncertain attempt record and do not retry without bounds.

Do not hot-reload the agent definition during an execution. Record its version at start. Keep workflow code replay-compatible during the study release/rollback exercise; full worker-version migration remains a later roadmap item.

Test duplicate start before and after workflow completion, duplicate decision, conflicting decision, stale proposal revision, decision accepted before deadline but delivered afterward, worker restart during approval, real timer continuation, and a permission revoked before final execution. Also crash/retry during a model call and verify that reservations, total call limits and the preparation deadline do not reset. Temporal time-skipping tests complement, but do not replace, the remote restart demonstration.

## Implemented durable journey

The sequence above is implemented with these specifics.

- **Provider.** The deterministic provider `internal/platform/maestro.Deterministic` (`mock-followup@1`) derives the proposal from a hash of the instruction and the contact's display name; it never calls a network. The Vertex provider is described in the next section. The agent definition `agents/followup-assistant/` (`followup-assistant@1`, prompt version, provider, workflow `FollowupWorkflow@1`) is captured per execution at acceptance.
- **Dispatcher.** A `dispatcher` per environment (always running locally; scaled 0..1 by KEDA in the cloud) polls every second and claims with leases; it acknowledges a start only after recording the accepted run, and settles a spent start the engine had accepted; see [ADR-0006 A2 and A3](adr/0006-durable-workflow-and-outbox.md).
- **Worker.** One `worker` container, one concurrent activity, two workflow tasks. Database activities: 15-second start-to-close, 5 attempts; preparation: 75 seconds, 3 attempts, inside the fixed 90-second deadline; invalid references are non-retryable.
- **Workflow.** `RecordWorkflowRun` → `LoadExecution` → loop on the database state: prepare, await (resolver first, then the decision signal or the approval timer, at least one second), complete (durable timer until `dueAt` when still future). The signal only wakes the workflow; the resolver decides. If the safe failure cannot be recorded, the workflow fails with `ProjectionReconciliationRequired`; `make reconcile-execution` closes the projection once the execution's run (recorded, or the single matching run found by visibility when the binding is missing) is verifiably closed by its typed status.
- **Budgets.** Attempts are reserved in `wslab_customer_service.attempts` before invocation with owner token and deadline; an unknown outcome stays spent; persisted results are reused. Each model attempt already reserves its 512-unit output limit (`output_tokens_reserved`), and the mock records synthetic output units on the attempt (`synthetic_units`). Input/context reservation, the usage ledger, live accounting and cost are described in the next section.
- **Effect.** One `wslab_customer_service.followups` row per execution, bound to the approved revision and decision, created only after current authority (initiator and approver) is re-read and intersected with the recorded ceiling.
- **Replay.** A real history recorded from the local engine is replayed in the unit suite (`capabilities/customer-service/adapters/temporal/testdata/`); SDK test-suite tests cover the faster race matrix.

## Implemented bounded Maestro accounting

Decisions: [ADR-0011 A3](adr/0011-bounded-maestro-and-trust.md), [ADR-0008 A3](adr/0008-otel-audit-and-usage.md).

- **Modes.** The worker composition root selects the provider from the environment record: `mock` (`mock-followup@1`) everywhere locally, `vertex` only on kind `main` with the operator live binding. Executions pin mode, provider, model ID, prompt version, tool allowlist, budget version (`followup-budget@2`) and rate version at acceptance; a worker serving another configuration refuses the execution instead of swapping it.
- **Budgets and deadlines.** Output (512 per attempt, 1,536 total) and a conservative input bound (at most 18,432 per attempt, 55,296 total) are reserved with each model attempt; 3 model / 3 tool / 6 step limits are unchanged. The call deadline is the persisted attempt deadline: `min(30 s, remaining preparation time)`. A superseded or fenced attempt stays spent, keeps its identity and owner, and its outcome becomes `unknown`, never a known zero; a late result is recorded and never publishes.
- **Ledger and usage read.** Every attempt writes immutable `reserved` and `completed` (or `late`/`reconciled`) observations to `usage_events`. Operators with `usage:read` read it through `GET /api/v1/usage`; the web execution panel shows mode, cost status and attempts.
- **Live permit.** One active permit study-wide, admitted fail-fast in the bound `main` environment only, held through approval and the due-time wait, released with the terminal state or blocked as `uncertain` after an unknown dispatch outcome until an attributable resolution. The final local authorization records the dispatching process; an uncertain permit is released only after that process is proven retired and the required completion evidence is recorded ([runbook](../operations/runbooks.md#resolving-an-uncertain-live-permit), [ADR-0011 A4](adr/0011-bounded-maestro-and-trust.md)).
- **Verified failure behavior.** A real SIGKILL of the worker after the model reservation and an application-database outage across a reserved attempt (`make test-maestro`) keep the spent budget, attempt identity and the original deadline; an unreachable database before a reservation calls nothing.
- **Cross-process verification.** Separate OS claimant processes with their own database connections run the real admission and dispatch path against a counting local transport: an owner held after its final authorization causes no competing request through takeover, admission, premature release, deadline expiry, dropped sessions, a terminal row and a later generation; exactly one execution is admitted through the model call, the approval wait and the due-time wait.
- **Live inference.** Local environments always run `mock`; the Vertex adapter is verified there against local transport fixtures only. In the cloud a live run is an owner-approved, bounded operation on `main` (the operator live binding plus a reviewed switch of `main`'s environment record, then back to `mock`); see the [runbooks](../operations/runbooks.md). Without a configured rate table, live cost is reported as `unknown`.

## Sources

- [Small self-hosted Temporal deployment](https://docs.temporal.io/self-hosted-guide/small-deployment)
- [Temporal Go workflow determinism](https://docs.temporal.io/develop/go/workflows/basics)
- [Temporal Go testing](https://docs.temporal.io/develop/go/best-practices/testing-suite)
- [Temporal Go client options](https://pkg.go.dev/go.temporal.io/sdk/client)
- [Google Gen AI Go SDK](https://github.com/googleapis/go-genai)
- [MCP Go lifecycle and authorization](https://go.sdk.modelcontextprotocol.io/protocol/)
- [MCP Go tool schemas](https://go.sdk.modelcontextprotocol.io/server/)
- [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/)
- [Contract definitions](contracts.md)
