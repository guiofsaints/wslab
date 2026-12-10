# MCP contract (RDV2-WS-P03)

Canonical, language-neutral definition of the MCP surface served at `{origin}/mcp`, where `{origin}` is the serving environment's public entry origin (`https://localhost:8443` locally, `https://<environment id>.rdv2.tmp.site` in the cloud study; [ADR-0005 A6](../../docs/architecture/adr/0005-shared-api-mcp-contracts.md)). The HTTP contract [`../http/openapi.yaml`](../http/openapi.yaml) (OpenAPI 3.0.3) stays authoritative for the business wire shapes; these files map them into the MCP JSON Schema dialect (2020-12). Decision record: [ADR-0005 A3](../../docs/architecture/adr/0005-shared-api-mcp-contracts.md).

| File | Role |
| --- | --- |
| `profile.json` | Pinned profile: protocol `2026-07-28`, stateless Streamable HTTP, JSON responses, `server/discover`; SDK module/version (locked in `go.mod`); origin-relative endpoint and protected-resource metadata URLs; OAuth client, scopes and audience (`{origin}/mcp`); limits; cache policy; tools with their schema files, OpenAPI mapping and annotations; the public error codes and messages |
| `contacts_get.input.schema.json` | Closed object with the single required `contactId` (OAS `Uuid`: lower-case UUID pattern, `maxLength: 36`) |
| `contacts_get.output.schema.json` | Success `structuredContent` (OAS `ContactView`): required `contactId`, `displayName`; optional string `email`, absent without the sensitive permission, never `null` or masked; closed |
| `tool-error.schema.json` | Safe tool error object `{"code", "message"}` returned as text content with `isError: true` |
| `contacts_get.fixtures.json` | Shared semantic fixtures: valid/invalid inputs (missing, null, wrong type, empty, oversized, malformed, upper-case, forged `tenantId`/`auth`/`actions`), valid/invalid outputs (email omitted vs `null`, extra fields), and error objects |

## Mapping and compatibility rules

| Canonical source | MCP mapping |
| --- | --- |
| `#/components/schemas/Uuid` (path parameter `contactId`) | `arguments.contactId`, same type, pattern and bound |
| `#/components/schemas/ContactView` | `structuredContent`, same fields and required/optional semantics, `additionalProperties: false` |
| `ContactView.email` policy | Omitted without permission; never `null` (OAS has no `nullable` here, and 2020-12 has no `nullable`) |
| `X-Rdv2-Tenant` (optional tenant selector) | Request header from explicit client configuration; never a tool argument or OAuth grant |
| HTTP problem codes | Same semantic codes in the tool error object; transport envelopes and statuses differ by design |

Protocol-level failures (malformed envelope, unknown method/tool, header or version mismatch) stay JSON-RPC errors from the SDK; they are never mapped to tool results. Unapproved feedback (for example SDK argument-validation text) is normalized to `invalid_request` before it is emitted; internal failures become a generic JSON-RPC error.

A compatible change keeps every existing input valid and every existing output field's meaning; adding a required input, removing/renaming an output field, narrowing a pattern or changing an error code is breaking and needs a new profile version and a CHANGELOG entry.

## Enforcement

- `make check-contracts` (part of `make check`): `contracts/contract_test.go` validates the profile values, closed 2020-12 schemas without `null`, the error enum against the profile, the OAS↔MCP mapping (`checkProperty` on type/pattern/bound/enum), every fixture against both the JSON Schemas and the OAS schemas, the locked SDK version in `go.mod`, and representative violations that must fail (in-memory mutations; the checkout is never modified). It also runs the OpenAPI policy checks and the MCP adapter tests.
- The server embeds these files (`contracts.MCP()`) and registers them as the tool's input/output schemas; `apps/api/internal/mcpapi` tests and the live `make test-mcp` compare the schemas a real `tools/list` returns with the files.
- `make test-mcp ENV=<id>` exercises the profile end to end through the TLS entry with the official SDK client.
