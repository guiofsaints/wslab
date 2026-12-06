# Playbook — Deliver a Capability Through API and MCP

**Use when:** adding or changing a capability, business operation, tool, or its authorization.

**Read:** [contracts](../../architecture/contracts.md), [monorepo rules](../../architecture/monorepo.md), [identity](../../architecture/identity-and-security.md).

1. Identify the capability owner, public operation, input/output schemas, actions and resource ownership.
2. Define one canonical contract and a server-created authorization context. Never accept model-supplied tenant identity as authority.
3. Write focused tests for the relevant denial, idempotency and invalid-input behavior.
4. Implement the public application service and its transaction boundary. Put durable intent in the same transaction as the business command when required.
5. Add thin HTTP and MCP adapters invoking that service. Keep error codes and data filtering equivalent.
6. Test a real MCP client, including negotiation and authorization, alongside the HTTP call. Record the selected SDK/protocol versions.
7. Instrument the operation, persist required audit/usage and update the capability contract/evidence.

**Reference implementation (RDV2-WS-P03):** `contacts_get`. Follow its files when adding a tool:

- Contract first: add `<tool>.input.schema.json` / `<tool>.output.schema.json` (JSON Schema 2020-12, closed objects, constraints copied from the OAS schema they map), the tool entry with its OAS mapping in `contracts/mcp/profile.json`, and fixtures; extend `contracts/check.go` only when the mapping needs a new rule. `make check-contracts` must fail on a representative violation of the new rule.
- Adapter: register the tool in `apps/api/internal/mcpapi` from the embedded schema files (never SDK inference), call the capability's public facade with the per-request `AuthContext`, map capability errors to the codes in the profile, and let the receiving middleware filter `tools/list` with `Authority.Resolve`. The MCP SDK is confined to `mcpapi`, `cmd/api` and tests (architecture test).
- Identity: a new action needs a matching business scope only if MCP clients should be able to receive it; add it to the MCP client allowlist and the seed's optional scopes deliberately. Scopes never grant permission; memberships do.
- Tests: adapter tests with fakes in `mcpapi`, then the live journey/negatives in `tests/mcp` (`make test-mcp ENV=<id>`), including HTTP parity and concealment for the new operation.

Do not expose raw table access, duplicate business logic in transport handlers, add a microservice solely for a new folder, or make approval available to the product agent.
