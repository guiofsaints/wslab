# System Architecture

## Scope and maturity

This is the selected architecture for the private, disposable study with quality-gated completion and no fixed delivery timeline. It delivers the reusable foundation for the Nova RD proposal. The thin business slice is a synthetic reference example for people and agents to extend later; it does not implement the full product or establish production availability or broad interoperability.

The three distinct surfaces are:

1. **Engineering harness:** repository instructions, commands, plans, playbooks, checks, and evidence.
2. **Product harness / Maestro:** bounded agent decisions, context, tools, model invocation, approval, and outcomes.
3. **Platform interfaces:** deployment and diagnostic operations. Product agents never receive infrastructure-administrator authority.

## Logical topology

```mermaid
flowchart TB
    Owner["Owner browser or MCP client"] --> Tunnel["Authenticated local tunnel"]
    Tunnel --> Edge["Private HTTPS entry"]
    Edge --> Web["Next.js web"]
    Edge --> API["Go API and MCP adapters"]
    Edge --> IdP["Keycloak"]
    API --> Cap["Customer-service use cases and policies"]
    Cap --> PG["PostgreSQL"]
    PG --> Dispatcher["Outbox dispatcher: zero to one"]
    Dispatcher --> Temporal["Temporal Server"]
    Temporal --> Worker["Go workflow worker and Maestro"]
    Worker --> Cap
    Worker --> Model["Vertex model adapter"]
    API -.-> OTel["OTel development backend"]
    Worker -.-> OTel
    Dispatcher -.-> OTel
    Web -.-> OTel
```

The diagram is a responsibility map. A capability is not automatically an independently deployed service. API and MCP are adapters in the same Go API deployment; a trusted Go worker imports the same public capability application interfaces. Ports and adapters keep transport, persistence, Temporal and model-provider SDKs outside the domain and use-case contracts.

Next.js App Router, React and TypeScript provide presentation; shadcn/ui and Tailwind provide the reusable UI foundation. Next does not own business rules, application database access or authorization decisions. The reference journey uses browser Code + PKCE and client-side authenticated API calls; it adds no Auth.js/BFF, authenticated SSR or Server Actions. pnpm manages the JS/TS workspaces while native Go Modules manage the backend. See [the monorepo](monorepo.md) for the command and package boundaries.

## Deployable units

| Unit | Responsibility | Study replicas |
| --- | --- | --- |
| `apps/web` | Next.js standalone Node server; presentation and static assets | 1 web pod |
| `platform/entry` | Nginx TLS/routing sidecar in the same web pod; service `rdv2-entry` | No additional pod |
| `apps/api` | Go HTTP/MCP adapters, authenticated context and use-case wiring | 1 |
| `apps/worker` | Go Temporal workflow registration, activities, Maestro and provider adapters | 1 |
| `apps/dispatcher` | Go delivery of committed outbox commands to Temporal | 0..1 through KEDA |
| PostgreSQL | Product, identity, workflow, and visibility databases | 1 |
| Keycloak | Product login and registered OAuth clients | 1 |
| Temporal Server | Durable workflow history, timers, task queues | 1 server process |
| OTel development bundle | Metrics, logs, traces, visualization | 1 |
| Argo CD / ESO / KEDA | Delivery, secret synchronization, workload activation | Explicit non-HA profiles |

See [the study profile](../platform/gcp-study-profile.md) for node, storage, egress, and control-plane constraints. Do not inherit multi-replica Helm defaults silently.

The Next and Nginx containers have distinct images, processes and private health probes. Record both immutable digests in the release descriptor. Their aggregate requests and limits must fit the existing single-node envelope. Build Next with standalone output, copy its public/static assets, and trace required workspace dependencies. The sidecar remains the single TLS entry and routes API, MCP, identity, discovery and API health/version paths before the Next catch-all. It must preserve streaming and must not share authenticated responses between tenants.

## Network and trust boundaries

- GCP workload services are `ClusterIP`; no public application load balancer or public DNS is created.
- GKE administration uses authenticated IAM access. `make access` binds tunnels only to `127.0.0.1`.
- Browser/MCP canonical origin is `https://localhost:8443` in both local Compose and cloud-tunnel modes.
- A project-specific locally trusted CA signs the entry certificate. The CA private key stays on the owner's machine. Only the leaf certificate/key enters the study secret store.
- The entry certificate covers `localhost`, loopback addresses as required, and the selected internal entry-service DNS name. Internal clients trust the public CA certificate.
- Keycloak uses the canonical public issuer while the Go API retrieves keys through an explicit trusted internal TLS address. Configure Go trust roots for that connection; configure Node CA trust only for Node clients that actually contact the endpoint. Never connect to a pod's own localhost by accidentally reusing the browser address.
- Private proxy-to-Keycloak HTTP is permitted behind edge TLS termination in this study. It is not a public HTTP authorization-server endpoint. Restrict it through service routing and network policy.
- PostgreSQL, Temporal RPC, and admin consoles remain private. Network policies permit only required paths, DNS, identity/metadata access, and controlled egress. Verify GKE workload-identity metadata access after applying them.

## Data ownership

Use one PostgreSQL server for the disposable study, with separate databases and credentials: `rdv2_app`, `rdv2_keycloak`, `rdv2_temporal`, and `rdv2_temporal_visibility`. *P01 refinement ([ADR-0010 A1](adr/0010-data-and-recovery.md#amendment-a1--rdv2-ws-p01-2026-12-05)): this list becomes a versioned inventory per environment and shared service; P01 creates only `rdv2_app` per environment, with separate migrator and runtime principals. Actual local inventory (2026-12-08): `rdv2_app` and `rdv2_identity` on PostgreSQL 18.7, `temporal` and `temporal_visibility` on a separate PostgreSQL 16.16 server.*

Within the product database, use explicit ownership boundaries:

| Schema | Owned data |
| --- | --- |
| `identity` | Tenants, memberships, application permissions |
| `customer_service` | Synthetic contacts, immutable proposals, approved follow-ups |
| `runtime` | Execution projections, approval decisions, agent configuration references |
| `integration` | Idempotency records and transactional outbox |
| `governance` | Audit and consumption records |

Use centrally ordered SQL migrations for this shared-database profile. Each change has a capability owner; a single migration job applies a release. An agent must not invent a shared generic ORM model that allows arbitrary cross-domain writes.

Tenant scope is explicit in queries and uniqueness constraints. Implement application authorization and a targeted database-isolation defense, with tests that reuse connections across tenants. Database row-level security may be added if the chosen session/transaction pattern is tested; it is not a substitute for field/action authorization.

## Consistency and failure behavior

Create an execution and its outbox `workflow.start` command in the same SQL transaction. The dispatcher starts Temporal using a stable workflow ID derived from the execution ID. A retry after a crash must recognize the already-started workflow.

Configure explicit duplicate-ID rejection even after a workflow closes; verify existing workflow identity and retain product deduplication records beyond workflow-history retention. A stable ID with an engine's default reuse policy is insufficient.

Persist approval and its `workflow.decision` outbox command together. Temporal signals reference the recorded decision. The final follow-up has a unique execution key and is committed once at the business layer.

The proposal's persisted deadline and transactional decision/expiry arbitration are authoritative. A delayed signal cannot invalidate a decision already accepted before expiry. Model/tool attempt reservations and the preparation deadline also persist across activity retries and crashes.

The dispatcher lease remains visible in the scaler's backlog while delivery is in progress. Expired leases are recoverable. Repeated delivery is expected; exactly-once external side effects are not claimed.

Temporal history is the durable orchestration record. PostgreSQL execution rows are the product read model. Activities update that model idempotently; the API must not infer workflow completion from an accepted command alone.

## What remains portable

OCI images, capability contracts, PostgreSQL data, OIDC, MCP, OTLP, and the application topology are portability seams. GCP-specific IAM, networking, storage, billing, registry, and Vertex configuration live in adapters and infrastructure modules. The first GCP deployment does not prove second-cloud portability.

## Deliberate study debt

One node and one database are failure boundaries; local CA trust limits access to configured clients; development observability is not production monitoring; logical restore is not PITR or full disaster recovery. [The ADRs](adr/README.md) and [product roadmap](../product/product-roadmap.md) state the corresponding exit conditions.

## Sources

- [Next.js self-hosting](https://nextjs.org/docs/app/guides/self-hosting)
- [Next.js standalone output and monorepo tracing](https://nextjs.org/docs/app/api-reference/config/next-config-js/output)
- [Next.js server and client boundaries](https://nextjs.org/docs/app/getting-started/server-and-client-components)
- [Keycloak browser adapter](https://www.keycloak.org/securing-apps/javascript-adapter)
- [pnpm workspaces](https://pnpm.io/workspaces)
- [Go dependency management](https://go.dev/doc/modules/managing-dependencies)
