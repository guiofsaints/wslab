# ws-lab — Walking Skeleton Lab

A self-contained product engineering reference monorepo combining product capabilities, reusable building blocks, local development, infrastructure as code, CI/CD and operations. One synthetic end-to-end journey demonstrates how the foundation can be extended into a product.

| | |
| --- | --- |
| Demonstrates | Web and MCP access to one capability through shared contracts, real OIDC sign-in and tenant authorization, a durable human-approved workflow with a bounded agent, telemetry/audit/usage, immutable releases, ephemeral preview and staging environments, promotion, rollback, backup and restore |
| Out of scope | A commercial product, a full CRM, a builder platform, high availability, disaster recovery, universal MCP or cloud portability, real customer data |
| Data | Synthetic fixtures only |
| `production` | The permanent private study environment `main`, with no availability commitment |

## Architecture

```mermaid
flowchart LR
    Client["Browser / MCP client"] --> Entry["entry (Nginx TLS)"]
    Entry --> Web["web (Next.js)"]
    Entry --> API["api (Go: HTTP + MCP)"]
    Entry --> KC["Keycloak"]
    API --> Cap["capabilities/customer-service"]
    Cap --> PG[("PostgreSQL")]
    PG -- outbox --> Disp["dispatcher"] --> TMP["Temporal"] --> Worker["worker + Maestro"]
    Worker --> Cap
    Worker --> Model["model: mock | Vertex AI"]
```

Go (ports and adapters) for API, MCP, worker and dispatcher; Next.js, React, TypeScript, Tailwind and shadcn/ui-style components for the web; PostgreSQL, Keycloak, Temporal, OpenTelemetry (Grafana LGTM); Docker Compose locally; GKE, OpenTofu, Argo CD, External Secrets and KEDA in the cloud study. Details: [architecture](docs/architecture/overview.md), [technology stack](docs/architecture/technology-stack.md), [ADRs](docs/architecture/adr/README.md).

## Monorepo

```text
apps/            deployables: api (+ migrate), web, worker (+ dispatcher)
capabilities/    product modules: domain, application, ports, adapters, public facade
internal/platform/  reusable Go building blocks (identity, database, outbox, telemetry, Maestro, lifecycle, releases)
packages/        shared JS/TS: @wslab/ui, @wslab/api-client (generated)
agents/          versioned runtime agent definitions (prompt, tools, budgets)
contracts/       canonical OpenAPI 3.0.3 and MCP tool contracts
database/        migrations, sqlc queries, provisioning, synthetic seed
config/          environment records, deployment policies, render inputs, version lock
platform/        local Compose stack, entry image, cloud GitOps desired state
infra/           OpenTofu cloud foundation
releases/        release descriptor template
ops/             command implementation, operators' tools, acceptance harnesses
tests/           architecture, integration, smoke, entry, MCP and browser E2E suites
docs/            architecture, development, operations, ADRs
```

Applications compose capabilities; capabilities use building blocks; a capability is a module, not a separate service. pnpm workspaces manage the JS/TS packages with one lockfile, one root Go module manages all Go code, and a thin `Makefile` delegates to native tools and `ops/wslab.sh`. There is no Nx/Turborepo task graph or cache.

## Quick start

Prerequisites: Docker with Compose, Go 1.26, Node 24.23 with Corepack, GNU Make, `git`, `curl`, `jq`, `openssl` (Linux, macOS or WSL 2), and Google Chrome for the browser suites. On Linux and WSL, `make trust` needs `sudo` and `libnss3-tools`. `make doctor` checks all of them. No cloud account is needed; the model is the deterministic `mock`.

```bash
corepack enable
make doctor
make bootstrap ENV=local-dev
make trust
make build
make up ENV=local-dev
make seed ENV=local-dev
make smoke ENV=local-dev
```

Open <https://localhost:8443>, sign in as `tenant-a-operator` (password in `artifacts/private/environments/local-dev/identity-fixtures/tenant-a-operator`, never commit it), read the contact, request a follow-up and approve it. `make status ENV=local-dev` shows the release and Grafana port; `make down ENV=local-dev` stops everything and keeps the data. `make help` lists every command. Full instructions, the inner loop, test suites and troubleshooting: [development guide](docs/engineering/development.md).

## Delivery and operations

```mermaid
flowchart LR
    F["feature branch"] -- PR --> P["ephemeral preview"]
    F -- "reviewed fast-forward" --> M["main"]
    M -- "CI: check, build once, scan" --> C["immutable candidate main-sha12"]
    C --> S["ephemeral staging"]
    S -- "accepted" --> R["reviewed promotion: same digests"] --> Prod["main environment"]
    Prod -. "reviewed change to an earlier accepted release" .-> Prod
```

Every environment owns its namespace, databases, realm and secrets. OpenTofu owns cloud resources, Argo CD reconciles Git, KEDA scales the outbox dispatcher between zero and one. Telemetry, audit and the usage ledger are separate records. Backups are coordinated logical dumps with an isolated restore check; teardown is guarded and owner-initiated. See the [operations guide](docs/operations/README.md) and the [runbooks](docs/operations/runbooks.md).

## Status and limitations

The foundation runs locally and in the private GCP study. Known open items: the read-only viewer access check of the cloud tool UIs is not closed; the remote MCP client journey is verified locally, not in the cloud; the cloud model stays `mock` except for bounded, owner-approved live runs. One node and one database per environment are single failure boundaries, and logical backups are not point-in-time recovery.

## Documentation and contributing

- [Architecture](docs/architecture/overview.md), [contracts](docs/architecture/contracts.md), [identity and security](docs/architecture/identity-and-security.md), [ADRs](docs/architecture/adr/README.md)
- [Development guide](docs/engineering/development.md) and [capability playbook](docs/engineering/playbooks/capability-api-mcp.md)
- [Operations guide](docs/operations/README.md) and [runbooks](docs/operations/runbooks.md)
- [Contributing](CONTRIBUTING.md) (branches, commits, CHANGELOG, releases), [agent instructions](AGENTS.md), [changelog](CHANGELOG.md)
