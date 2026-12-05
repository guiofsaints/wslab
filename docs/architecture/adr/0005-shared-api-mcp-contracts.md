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
