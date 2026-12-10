# Reference Capability and Integration Contracts

## Common rules

All payloads are versioned, schema-validated, bounded and tenant-scoped. The Go snippets below illustrate application-level contracts to implement; they are not existing code or generated HTTP DTOs. They use standard `context.Context` and `time.Time` where indicated.

`contracts/http/openapi.yaml` is the canonical OpenAPI 3.0.3 HTTP contract. Preserve the documented camelCase wire fields, enum values and status codes. oapi-codegen generates strict Go wire DTOs/chi interfaces in `apps/api/internal/httpgen`; openapi-typescript and openapi-fetch supply `packages/api-client`. Inbound adapters explicitly validate requests, authenticate, map wire values into application types and call the shared use case. Generated handlers/types do not perform all schema, domain or authorization checks automatically.

```go
type Action string

const (
    ContactsRead          Action = "contacts:read"
    ContactsReadSensitive Action = "contacts:read-sensitive"
    FollowupsRequest      Action = "followups:request"
    FollowupsApprove      Action = "followups:approve"
    ExecutionsRead        Action = "executions:read"
)

// AuthContext is server-produced; never decode it from request JSON.
type AuthContext struct {
    TenantID    string
    SubjectID   string
    ActorKind   string // Validated enum: "user" or "service".
    ClientID    string
    Actions     map[Action]struct{}
    ExecutionID string // Empty when no execution context exists.
}

type FollowupRequest struct {
    ContactID   string
    Instruction string    // 1..4000 Unicode code points; bound bytes separately.
    DueAt       time.Time // Validated UTC; <=24 hours ahead for this study.
    RequestID   string    // Client-generated UUID for idempotency.
}

type ExecutionState string

const (
    Requested        ExecutionState = "requested"
    Running          ExecutionState = "running"
    AwaitingApproval ExecutionState = "awaiting_approval"
    Scheduled        ExecutionState = "scheduled"
    Succeeded        ExecutionState = "succeeded"
    Rejected         ExecutionState = "rejected"
    Expired          ExecutionState = "expired"
    Failed           ExecutionState = "failed"
)

type ExecutionAccepted struct {
    ExecutionID string
    State       ExecutionState
    StatusURL   string
}
```

Only trusted server code constructs `AuthContext`; treat it as immutable and do not share a mutable action map between requests. Tenant selection is checked against current application membership. A tenant identifier in a model response, tool input, browser header or persisted workflow payload is not authority by itself. `context.Context` carries cancellation/deadlines and trace propagation separately; it is not a replacement for explicit validated authorization data.

The HTTP representation remains `tenantId`, `subjectId`, `contactId`, `dueAt`, `requestId`, `executionId`, `statusUrl` and the other documented wire names where applicable. AuthContext itself is not a public input schema. Decode the external date-time into a validated UTC application value; Go byte length is not the character limit for an instruction.

## Public capability interface

Create `capabilities/customer-service/public.go` exposing the approved application interface and application types. Keep domain rules in `domain/`, use cases in `application/`, outbound interfaces in `ports/` and implementations in `adapters/`. The public facade may expose aliases for approved application types; the application package does not import that facade. No generated wire DTOs or SDK request objects cross into these methods.

```go
type Service interface {
    GetContact(ctx context.Context, auth AuthContext, contactID string) (ContactView, error)
    RequestFollowup(ctx context.Context, auth AuthContext, input FollowupRequest) (ExecutionAccepted, error)
    GetExecution(ctx context.Context, auth AuthContext, executionID string) (ExecutionView, error)
    DecideFollowup(ctx context.Context, auth AuthContext, input FollowupDecision) (ExecutionAccepted, error)
}
```

Typed application/domain errors are translated by HTTP and MCP adapters into the corresponding transport results. The same authorization, idempotency and domain checks apply to both adapters and trusted worker calls.

`ContactView` exposes the contact identifier and display name. Email and other marked-sensitive fields are returned only when `contacts:read-sensitive` is granted. Seed at least one sensitive field so this rule has a real test.

`ExecutionView` includes state, safe error code, immutable proposal revision, allowed next user actions, approved/rejected outcome, follow-up identifier when complete, agent/model versions, and trace correlation. It must not include access tokens, provider credentials, or hidden reasoning.

```go
type FollowupDecision struct {
    ExecutionID      string
    ProposalRevision int64  // Validated positive revision.
    Decision         string // Validated enum: "approve" or "reject".
    RequestID        string
}
```

The API checks that this is an authorized user from the registered web approval client. The product agent and MCP automation client receive no approval permission. A decision applies to one immutable proposal revision. Changed proposals require a new approval.

Persist `approval_expires_at` with that revision. Decision acceptance and expiry use a single transactional arbitration operation on the execution/proposal row. A decision accepted by the database before the deadline wins even if its outbox signal is delivered late. The workflow's timeout path must call `ResolveDecisionOrExpire` to inspect the authoritative decision under the same locking rule before marking expiry. Signal arrival time is not the acceptance time. A decision accepted after expiry, or against another revision, fails without an effect. Projection updates must respect this monotonic state transition.

## HTTP surface

> **Implemented (contract 0.2.0, RDV2-WS-P02):** `GET /api/v1/auth/config` (public runtime identity configuration), `GET /api/v1/me` and `GET /api/v1/contacts/{contactId}`, plus the P01 operational endpoints. The other rows remain planned for P04/P05. The decided `401`/`503`/`400`/`403`/`404` semantics, the `tenant_selection_required` rule and field omission are recorded in [ADR-0005 A2](adr/0005-shared-api-mcp-contracts.md); the canonical definition is [`contracts/http/openapi.yaml`](../../contracts/http/openapi.yaml).

All business endpoints require an access token for the API resource and a validated tenant selection. The optional `X-Rdv2-Tenant` header selects a membership; it never grants membership.

| Method and path | Behavior |
| --- | --- |
| `GET /api/v1/me` | Current subject, available tenant memberships, granted actions |
| `GET /api/v1/contacts/{id}` | Authorized contact view; fields filtered by policy |
| `POST /api/v1/followups` | Validate request and atomically create execution + start-command outbox row |
| `GET /api/v1/executions/{id}` | Tenant-authorized execution read model |
| `POST /api/v1/executions/{id}/decision` | Persist an authorized, revision-bound approval/rejection and signal command |
| `GET /api/v1/usage` | Tenant-authorized study usage summary; estimates clearly identified |
| `GET /health/live` | Process is alive; does not depend on database/model health |
| `GET /health/ready` | App can serve its defined workload; verifies database/schema readiness |
| `GET /version` | Release ID and non-sensitive image/config version information |

New or repeated accepted requests return `202` with the same execution ID when their idempotency key and payload match. Reusing the key for a different payload returns `409`. An accepted command is not evidence that the business effect completed.

Use `401` for missing/invalid authentication, `403` for insufficient action permission, `404` for an inaccessible or absent tenant resource, `409` for conflicting idempotency/decision state, and `422` for invalid domain input. Keep response shapes and information-disclosure rules consistent across adapters.

## MCP surface

> **Origin (RDV2-WS-P08, [ADR-0005 A6](adr/0005-shared-api-mcp-contracts.md)):** the profile's endpoint, audience and protected-resource metadata are relative to the serving environment's origin; the local values below are that origin's instance.

> **Implemented (RDV2-WS-P03):** `contacts_get` only, at `https://localhost:8443/mcp`, with the official Go SDK v1.9.0, protocol `2026-07-28` (stateless Streamable HTTP, JSON responses, `server/discover`), the pre-registered public client `rdv2-mcp-cli-<env>` (Code + PKCE S256, loopback redirect `http://127.0.0.1:8765/oauth/callback`), audience `https://localhost:8443/mcp`, scopes `contacts:read` (required) and `contacts:read-sensitive` (optional). The authorization server is the selected environment's realm `https://localhost:8443/auth/realms/rdv2-<env>`, with the RFC 8414 alias `/.well-known/oauth-authorization-server/auth/realms/rdv2-<env>`. The canonical tool contract, mapping and error object are in [`contracts/mcp/`](../../contracts/mcp/README.md); decisions in [ADR-0005 A3](adr/0005-shared-api-mcp-contracts.md) and [ADR-0004 A3](adr/0004-local-tls-and-identity.md). `followups_request` and `executions_get` below remain planned (P04+). The text below is the original target; where it names the single `rdv2` realm, the per-environment realm applies.

Mount the selected released official MCP Go SDK's Streamable HTTP implementation at `/mcp`. Publish OAuth protected-resource metadata with the correct authorization server and resource identifier. Support a pre-registered study client with Authorization Code + PKCE. Record the supported server/client protocol profile and prove version agreement; run initialization/negotiation only as specified by that selected profile. Do not combine SDK examples or lifecycle assumptions from different protocol revisions.

The exact protected-resource metadata URL is `https://localhost:8443/.well-known/oauth-protected-resource/mcp`. Route it to the Go API in the separate Nginx entry before Next page routing and advertise it in the unauthenticated MCP challenge. It returns JSON identifying resource `https://localhost:8443/mcp` and authorization server `https://localhost:8443/auth/realms/rdv2`. Serve Keycloak's OIDC discovery at `/auth/realms/rdv2/.well-known/openid-configuration`; provide the RFC 8414 discovery alias required by the selected client when applicable. Verify every advertised/discovered URL through the real TLS entry. Unknown well-known URLs must not return a Next HTML page.

| Tool | Input | Shared application operation |
| --- | --- | --- |
| `contacts_get` | `contactId` | `GetContact` |
| `followups_request` | `FollowupRequest` wire schema | `RequestFollowup` |
| `executions_get` | `executionId` | `GetExecution` |

Record each tool's canonical input/output schema references and explicit transformations in `contracts/mcp/`. Map or derive supported MCP JSON Schemas from the generated wire DTOs where compatible; do not assume an automatic universal OpenAPI conversion. Validate the resulting schema with the pinned SDK and test parity for required fields, optional/null semantics, bounds, enums, safe errors and field filtering. Tool outputs are mapped from authorized application results, not raw database/domain structs.

The MCP client has no human-approval scope and no approval tool. This is an explicit study restriction implementing the required human decision boundary; it is not a general claim that approvals can never have a controlled MCP representation.

Tool output must be structured and bounded. Use appropriate tool error reporting and machine-readable domain error codes. Do not return HTTP authorization failures as successful tool data. Tools/resources/listing are filtered according to the registered client's permissions where supported.

Real interoperability evidence must show the selected protocol/version profile, discovery where relevant, its required lifecycle/version agreement, tool listing, an authenticated tool call and an unauthorized/foreign-tenant denial. Include initialization only when the selected profile requires it. A curl request to a custom JSON route is not sufficient.

## Outbox contract

Store outbox commands in `integration.outbox` with at least:

`id`, `tenant_id`, `execution_id`, `kind`, `payload_version`, `payload`, `status`, `attempts`, `lease_until`, `available_at`, `created_at`, `delivered_at`, `last_error_code`.

Supported kinds are exactly `workflow.start` and `workflow.decision` for this milestone. Statuses are `pending`, `inflight`, `delivered`, and `dead`. All payloads contain references and validated metadata, never credentials.

Claim work transactionally using row locking/leases. A crash after Temporal accepts a command but before the row is acknowledged must be safe. Retry with backoff; cap attempts and surface dead commands. Include pending and inflight/leased commands in the scaler signal so delivery is not hidden by claiming it. Scheduled retries may keep the dispatcher available briefly; this is acceptable for the study.

Start workflows with an explicit closed-ID reuse policy of `REJECT_DUPLICATE` and explicit running-ID conflict handling. On an already-existing workflow, verify its recorded execution, tenant and request identity before acknowledging delivery. A retry after the original workflow closes must not start another run. Retain application execution/idempotency records for the study lifecycle and check terminal execution state before starting, so deduplication does not depend indefinitely on Temporal history retention.

Use a read-only database principal for KEDA, limited to an aggregate backlog view. The dispatcher has only the database and Temporal permissions it requires.

## Durable workflow contract

Use namespace `rdv2-study`, workflow task queue `rdv2-followups-v1`, and workflow ID `rdv2-followup:<executionId>`.

```go
type FollowupWorkflowInput struct {
    ExecutionID          string `json:"executionId"`
    TenantID             string `json:"tenantId"`
    RequestedBySubjectID string `json:"requestedBySubjectId"`
    AgentVersion         string `json:"agentVersion"`
}

type FollowupDecisionSignal struct {
    CommandID        string `json:"commandId"`
    DecisionRecordID string `json:"decisionRecordId"`
    ProposalRevision int64  `json:"proposalRevision"`
}
```

Use the Temporal Go SDK and its workflow context/primitives for deterministic workflow code. Database access, model calls and other external effects run in activities; their application calls use standard `context.Context`. Never serialize either context object or an access token into workflow history.

The signal is a notification to load and validate the recorded decision, not proof of authorization. Activities re-check current membership, resource scope, and the initiating authority's upper bound before reads or effects. Deduplicate by execution and command IDs.

The capability/runtime layer also exports an internal `ResolveDecisionOrExpire(ctx, executionID)` operation for the workflow activity. It atomically returns the accepted decision or establishes expiry according to the persisted deadline; it is not a public unauthenticated API.

### Implemented in RDV2-WS-P04

Contract `0.3.0` (`contracts/http/openapi.yaml`) adds `POST /api/v1/followups`, `GET /api/v1/executions/{executionId}` and `POST /api/v1/executions/{executionId}/decision`; the MCP profile (`contracts/mcp/profile.json`) adds `followups_request` and `executions_get`, each bound to one action, with canonical schemas and fixtures. Outbox rows are `workflow.start` (dedup `start:<execution>`) and `workflow.decision` (dedup `decision:<decision>`), payload version 1, at most 2,048 bytes, carrying only the execution reference (environment, tenant, execution, subject, request hash) and workflow identity. The workflow contract is `FollowupWorkflow@1` with signal `followup.decision.v1`; history carries references and step results only. See [ADR-0005 A4](adr/0005-shared-api-mcp-contracts.md) and [ADR-0006 A2](adr/0006-durable-workflow-and-outbox.md).

### Implemented in RDV2-WS-P05

Contract `0.4.0` adds `GET /api/v1/usage` (`getUsage`, action `usage:read`) with the schemas `UsageSummary`, `UsageExecution`, `UsageAttempt`, `UsageTotal`, `UsageCost`, `CostPerSuccess`, `CostStatus`, `QuantitySource` and `ModelMode` (`mock`, `vertex`, also used by `AgentInfo.modelMode` and the MCP `executions_get` output). The read is tenant- and record-scope-bound like `executions:read`; unknown quantities and amounts are absent, never zero; modes are never summed. See [ADR-0005 A5](adr/0005-shared-api-mcp-contracts.md).

## Audit and usage contracts

Audit records include tenant, actor, delegated agent/client, action, resource reference, execution, decision/proposal revision, timestamp, and outcome. Usage records include a stable event key, execution, provider/model, input/output units, attempt number, rate-table version, currency, estimated cost, provider request ID when available, and reconciliation status.

Persist audit and consumption independently of trace sampling. Retried provider calls may incur additional real cost; record actual attempts without duplicating the same provider response record.

Implemented by RDV2-WS-P05 as `rdv2_customer_service.execution_events` (transition, denial, decision and permit events with actor, client, release and agent identity, written in the protecting transaction) and the append-only `rdv2_customer_service.usage_events` ledger keyed by `(execution, attempt kind, ordinal, observation)`; see [ADR-0011 A3](adr/0011-bounded-maestro-and-trust.md).

## Sources

- [Official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)
- [OpenAPI TypeScript and client tooling](https://openapi-ts.dev/)
- [MCP authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization)
- [Identity and security](identity-and-security.md)
- [Maestro and durable execution](maestro-and-workflows.md)

## Cross-language validation

Use shared positive and negative fixtures for Unicode character lengths, missing versus null values, enums, timestamps, idempotency keys and safe field projection. Go string byte length is not a substitute for the contract's character count. Generated TypeScript types, Go DTOs and SDK-inferred schemas do not replace runtime validation.
