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
