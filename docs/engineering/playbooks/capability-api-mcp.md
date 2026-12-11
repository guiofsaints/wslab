# Playbook — Deliver a Capability Through API and MCP

**Use when:** adding or changing a capability, business operation, tool, or its authorization.

**Read:** [contracts](../../architecture/contracts.md), [monorepo rules](../../architecture/overview.md#dependency-rules), [identity](../../architecture/identity-and-security.md).

1. Identify the capability owner, public operation, input/output schemas, actions and resource ownership.
2. Define one canonical contract and a server-created authorization context. Never accept model-supplied tenant identity as authority.
3. Write focused tests for the relevant denial, idempotency and invalid-input behavior.
4. Implement the public application service and its transaction boundary. Put durable intent in the same transaction as the business command when required.
5. Add thin HTTP and MCP adapters invoking that service. Keep error codes and data filtering equivalent.
6. Test a real MCP client, including negotiation and authorization, alongside the HTTP call. Record the selected SDK/protocol versions.
7. Instrument the operation, persist required audit/usage and update the capability contract/evidence.

**Reference implementation (RDV2-WS-P03):** `contacts_get`. Follow its files when adding a tool:

- Contract first: add `<tool>.input.schema.json` / `<tool>.output.schema.json` (JSON Schema 2020-12, closed objects, constraints copied from the OAS schema they map), the tool entry with its OAS mapping in `contracts/mcp/profile.json`, and fixtures. In `contracts/check.go`, add the tool name constant (`Tool*`), its `ToolPolicy` entry (actions and annotations) and the mapped operation in `OpenAPIPaths` (plus `CommandPaths` for a `POST`); `make check-contracts` fails until these registries match the contract. Extend `contracts/check.go` with a new rule only when the mapping needs one, and `make check-contracts` must fail on a representative violation of that rule.
- Adapter: register the tool in `apps/api/internal/mcpapi` from the embedded schema files (never SDK inference), call the capability's public facade with the per-request `AuthContext`, map capability errors to the codes in the profile, and let the receiving middleware filter `tools/list` with `Authority.Resolve`. The MCP SDK is confined to `mcpapi`, `cmd/api` and tests (architecture test).
- Identity: a new action needs a matching business scope only if MCP clients should be able to receive it; add it to the MCP client allowlist and the seed's optional scopes deliberately. Scopes never grant permission; memberships do.
- Tests: adapter tests with fakes in `mcpapi`, then the live journey/negatives in `tests/mcp` (`make test-mcp ENV=<id>`, or one test with `ENV=<id> ./ops/rdv2.sh test-mcp -run '^TestName$'`), including HTTP parity and concealment for the new operation. Update the adapter and live tests that pin the exact `tools/list` result; they fail on a new tool by design.

**Durable command reference (RDV2-WS-P04):** `followups_request` / `POST /api/v1/followups`. Follow it when an operation must survive restarts or wait for a human:

- Record the business row, the command identity (`requestId` + canonical request hash) and an `integration.outbox` row in one transaction; return `202` with the status resource. Replay with the same content returns the same resource; different content is `409`.
- Keep the workflow in `adapters/temporal`: activities call the capability's worker facade, history holds references only, and deadlines/decisions are arbitrated by the database, never by the workflow clock alone.
- Human approval stays a web-client action with its own grant; never add an MCP tool or scope for it.
- Tests: transactions and races in `tests/integration`, workflow logic with the SDK test suite, live behavior in `tests/mcp` (`make test-mcp`) and `make test-workflows`.

Do not expose raw table access, duplicate business logic in transport handlers, add a microservice solely for a new folder, or make approval available to the product agent.
