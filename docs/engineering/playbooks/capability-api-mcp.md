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

Do not expose raw table access, duplicate business logic in transport handlers, add a microservice solely for a new folder, or make approval available to the product agent.
