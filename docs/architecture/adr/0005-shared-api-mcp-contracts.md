# ADR-0005: Shared API and MCP Business Contracts

**Status:** Selected for study implementation; not yet implemented or verified.

## Context

MCP First requires usable agent interfaces without duplicating business rules or forcing internal calls through network transports.

## Decision

Implement API routes and MCP tools as adapters over the same typed, authorized application use cases. Share validation, actor/tenant context, idempotency rules and audit semantics. Expose meaningful business operations rather than unrestricted database access.

Use a released official MCP Go SDK, pin the supported protocol/client profile and match its documentation. Verify a real pre-registered OAuth client using PKCE, discovered metadata, protected-resource information and intended-resource audience checks. Do not claim compatibility with every external host.

Serve protected-resource metadata at `/.well-known/oauth-protected-resource/mcp`. Route this path, OAuth discovery and `/mcp` before Next page routing; metadata requests must never receive the web application's HTML. Advertise the canonical trusted localhost resource and authorization-server URLs consistently.

Use [the OpenAPI/MCP contract mapping](../monorepo.md#contract-source-of-truth) and shared validation fixtures; generated Go types alone do not preserve every wire-schema constraint. Test the selected protocol lifecycle rather than unconditionally requiring an initialize handshake.

Maestro may invoke trusted use cases through an in-process `DomainToolInvoker`. Independent API and MCP interoperability checks still exercise the actual remote interfaces over trusted localhost TLS.

## Alternatives

Duplicated transport-specific logic risks divergent permissions. Mandatory internal HTTP/MCP hops add failure paths without proving better composition.

## Consequences

Transport and business releases require contract compatibility. Tools retain explicit authorization even when invoked in process.

## Verification

Follow [acceptance](../../delivery/acceptance.md): a real client must discover and parse protected-resource metadata through the edge, complete the registered PKCE flow and invoke a tool over trusted localhost TLS. Also verify API/MCP behavioral parity, duplicate-request handling and negative tenant/scope tests. A direct backend request or pre-injected token alone does not prove discovery interoperability.

## Revisit

Introduce a separate MCP deployment when lifecycle, trust or scaling requirements differ materially.

## Sources

- [MCP authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization)
- [Official Go SDK](https://github.com/modelcontextprotocol/go-sdk)

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Contract profile (owner decision 2026-12-05):** canonical HTTP contracts stay **OpenAPI 3.0.3**, as written in this ADR and ADR-0002, although agent project instructions kept outside the repository mention 3.1.2; that mention has no source in the owner documents or the P01 prompt (provenance correction 2026-12-05, see [ADR register](README.md)). Moving to 3.1.x requires a future ADR covering generator support (oapi-codegen, openapi-typescript), JSON Schema dialect differences and drift checks.

**Minimal normative HTTP profile (implemented in P01 for `/health/live`, `/health/ready`, `/version`):**

- Semantics per RFC 9110. Operations are `GET` only; other methods return `405` with `Allow: GET`. No request body or `415` plumbing is added without an operation that accepts a body.
- Errors use RFC 9457 `application/problem+json` with `type` (`urn:rdv2:problem:<code>`), `title`, `status` and a stable machine `code`; internal errors, SQL, hosts and credentials never appear. Readiness failure is `503` with a bounded `reason` enum shared with the Go `readiness` port.
- Success bodies are `application/json`; dynamic operational responses carry `Cache-Control: no-store`; objects other than the open `Problem` set `additionalProperties: false`.
- Generation: oapi-codegen v2.9.0 (models, chi server, strict server, embedded spec) and openapi-typescript 7.13.0 + openapi-fetch 0.17.0. Requests are validated at runtime by kin-openapi middleware. `make check-generated` compares declared outputs with two isolated regenerations and detects modified, extra and missing files; a test checks that the embedded spec equals the canonical file.
- Reserved routes `/mcp`, `/mcp/…`, `/auth`, `/auth/…` and `/.well-known/…` are routed by exact/prefix rules to the Go API before Next and return a `404` `reserved_route_not_implemented` problem until P02/P03 implement them; they never return Next HTML. `/mcpx` is not reserved. No MCP behavior is implemented or claimed. Verified in [P01 evidence](../../execution/evidence-index.md).

## Amendment A2 — RDV2-WS-P02 (2026-12-06)

**Contract 0.2.0 (implemented and locally verified):** `GET /api/v1/auth/config` (public, `security: []`, closed schema of six non-secret fields), `GET /api/v1/me` and `GET /api/v1/contacts/{contactId}` (bearer). There is no global security default; the HTTP adapter derives its authentication boundary from each operation's declared security, and authentication runs before request validation.

**Error semantics decided for P02** (previously underspecified):

- `401` `unauthenticated` without bearer credentials, `401` `invalid_token` with `WWW-Authenticate: Bearer realm="rdv2-<env>", error="invalid_token"` for any presented but invalid token (including a token from another environment realm); tokens in query strings or cookies are ignored.
- `503` `identity_unavailable` only when the trusted key source cannot be reached for an unknown key; no data is returned. A known cached key keeps working (bounded staleness).
- `400` `tenant_selection_required` when several active memberships exist and `X-Rdv2-Tenant` is absent; the first row is never chosen. `X-Rdv2-Tenant` is a selector, never authority.
- `403` `action_forbidden` when the selected membership lacks `contacts:read`, before any record lookup; `403` `tenant_forbidden` on `/me` for a selector outside the caller's memberships.
- `404` `contact_not_found`, one byte-identical representation for a missing contact, a foreign-tenant contact, an unassigned record, no membership and an unauthorized selector (content non-disclosure, not constant time).
- `email` is present only with `contacts:read-sensitive`; otherwise the property is omitted (never `null` or masked). Every response carries `Cache-Control: no-store`.

**Shared capability:** HTTP calls `capabilities/customer-service` through its public facade; the same `GetContact(ctx, AuthContext, contactID)` enforces current membership, action, record scope and field policy for every future adapter. MCP remains P03; no MCP method is stubbed.

## Amendment A3 — RDV2-WS-P03 (2026-12-06)

**Implemented MCP profile** (verification state: [status](../../execution/status.md)):

- **SDK and protocol:** `github.com/modelcontextprotocol/go-sdk` v1.9.0 (server and test client), protocol `2026-07-28` only, stateless Streamable HTTP with JSON responses, `server/discover` lifecycle. A legacy `initialize`, an unsupported modern version (`-32022`), mismatched `MCP-Protocol-Version`/`Mcp-Method`/`Mcp-Name` headers (`-32020`), unknown methods (`404`, `-32601`) and unknown tools (`-32602`) are rejected by the SDK; `GET`/`DELETE` return `405 Allow: POST`; no session ID is issued. `server/discover` and `tools/list` carry `ttlMs: 0`, `cacheScope: "private"`.
- **Boundary:** `/mcp` is mounted on the API router outside the OpenAPI validator. Before the SDK runs, each request passes the exact-`Origin` check (`403 origin_forbidden` when present and not `https://localhost:8443`), bearer authentication with the MCP verifier (RFC 6750 challenges naming `resource_metadata` and `scope="contacts:read"`, `invalid_token`, `insufficient_scope`, `503 identity_unavailable`), and the `X-Rdv2-Tenant` selector check; an immutable per-request authorization context is passed to the tool through the request context. Request bodies are bounded (64 KiB at the SDK, 1 MiB at the edge, which answers `/mcp` with a problem document) and tool results are bounded (16 KiB).
- **Discovery:** Go serves protected-resource metadata at `/.well-known/oauth-protected-resource/mcp` (`resource`, the environment issuer, `scopes_supported: ["contacts:read"]`, header bearer only) and the RFC 8414 alias `/.well-known/oauth-authorization-server/auth/realms/rdv2-<env>` for the selected realm only: the API fetches Keycloak's native metadata over the trusted internal TLS connection, checks its `issuer` and returns it unchanged. The OIDC-insertion path, other realms and unknown well-known paths return a JSON `404`; nothing under `/.well-known/` or `/mcp/` reaches Next.
- **Tool and contract:** one read-only tool, `contacts_get`, over the same `customer-service` facade and persistence adapter as `GET /api/v1/contacts/{contactId}`. Its canonical contract is in [`contracts/mcp/`](../../../contracts/mcp/README.md): JSON Schema 2020-12 input/output/error schemas mapped from OAS `Uuid`/`ContactView`, a safe error object (`action_forbidden`, `contact_not_found`, `internal_error`, `invalid_request`, `tenant_selection_required`) returned as `isError: true` text content, and shared fixtures. The server embeds these files as the published schemas; `make check-contracts` checks the profile, mapping, fixtures and representative violations, and `make test-mcp` compares the schemas a real `tools/list` returns with the files. Tool listing is filtered per caller with `Authority.Resolve` (empty list without effective read authority); every call re-evaluates policy.
- **Not claimed:** compatibility with every MCP host, SSE streaming, resumability, sessions, more tools, approvals (none exist), RFC 8707 enforcement by Keycloak, cloud deployment.

## Amendment A4 — RDV2-WS-P04 (2026-12-06): durable journey contracts

Contract `0.3.0` adds `POST /api/v1/followups` (`202` + `Location` for first acceptance and exact replay), `GET /api/v1/executions/{executionId}` and `POST /api/v1/executions/{executionId}/decision`, with the errors `due_at_out_of_range`, `execution_not_found`, `idempotency_conflict`, `decision_conflict`, `revision_conflict`, `approval_expired`, `execution_not_awaiting_decision`, `approval_client_required` and `service_unavailable`. The MCP profile adds `followups_request` and `executions_get` (canonical schemas and fixtures under `contracts/mcp/`, each tool bound to one action in `profile.json`; `allowedActions` is always empty over MCP). Request bodies are limited to 65,536 bytes of valid UTF-8 on both surfaces. Request identity is `(environment, tenant, operation, requestId)` with a canonical request hash; replay with different content is `409`. The inherited P03 profile (protocol, discovery, `contacts_get`) is unchanged.

## Amendment A5 — RDV2-WS-P05 (2026-12-07): usage read

Contract `0.4.0` adds `GET /api/v1/usage` (action `usage:read`; exactly one selector: `executionId`, or a `from`/`to` creation window of at most 31 days; `limit` 1–200, default 50) returning the caller's tenant ledger within its record scope: per-execution attempts with quantity source, reservations, known quantities and cost status, and per-mode totals with cost and `costPerSuccess` (`undefined` when nothing succeeded). Mock and live modes are never summed. `ModelMode` gains `vertex`, also in the MCP `executions_get` output schema. No MCP usage tool is added.

## Amendment A6 — RDV2-WS-P08 (2026-12-10): origin-relative MCP profile URLs

**Context.** The profile pinned its endpoint, OAuth audience and protected-resource metadata to the local origin `https://localhost:8443`, and the API refused to start unless the environment's MCP resource equalled that literal. Every cloud environment has its own origin (`https://<environment id>.rdv2.tmp.site`, [ADR-0015 A4](0015-cloud-study-target-topology-and-public-access.md)), so the first cloud staging (`stg-1dae51e8ba8c`) crash-looped with `mcpapi: profile endpoint/version https://localhost:8443/mcp 2026-07-28 do not match the environment`. The same would hold for every preview and for `main`.

**Decision.** The profile's URLs are origin-relative. `endpoint` is `{origin}/mcp`, `oauth.audience` is the same value, and `protectedResourceMetadata` is `{origin}/.well-known/oauth-protected-resource/mcp`. A new `origin` field documents the placeholder: the serving environment's public entry origin, `runtime.entry` of its environment record. Locally that is `https://localhost:8443`, so local values and behaviour are unchanged.

- `make check-contracts` requires these exact templates and an audience equal to the endpoint. A profile pinned to one origin, or an audience naming another resource, fails.
- At startup the API resolves the templates with its own `PublicOrigin` (`contracts.For`). It refuses to start unless the resolved endpoint and audience equal its resource, and the resolved metadata URL equals its origin plus the fixed metadata path.

Everything else in the profile is unchanged: path, protocol, scopes, tools, limits, cache policy, the exact-`Origin` check against the environment's own origin, and the challenge.

**Consequences.** One profile serves every environment, and no build is tied to an origin. The wire contract and the contract version are unchanged. `TestCloudOriginStarts` (`apps/api/internal/mcpapi`) starts the adapter at a cloud origin and checks its metadata and challenge. It also checks that a resource of another origin is refused.
