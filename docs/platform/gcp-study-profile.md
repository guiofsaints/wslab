# GCP study profile

Status: disposable, owner-only `rdv2` baseline. This walking skeleton has no fixed delivery timeline or production availability commitment. Complete the agreed scope promptly, with all mandatory verification intact. See [architecture](../architecture/overview.md), [acceptance](../delivery/acceptance.md), and [sources](../reference/sources.md).

## Ownership and prerequisites

> **Current state (2026-12-09, RDV2-WS-P07):** by the owner's latest instructions the cloud study runs in the **existing** project `tmp-site` (`791811745515`, operator `super@platform.rocks`) as RDV2-owned resources only, and the tool UIs are reachable over **authenticated public HTTPS** under `rdv2.tmp.site` (delegated from the owner's `tmp.site` zone at Vercel DNS). This supersedes "create a new project" and "no public domain/entry" below; [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md) holds the decision and the [operator procedure](../operations/runbooks.md#9-cloud-study-operator-procedure-rdv2-ws-p07) the commands. The fixed envelope (one `e2-standard-8` node, private nodes, DNS endpoint) is unchanged. State: applied on 2026-12-09 ([cloud evidence](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md)); operator login is user name and password and the Keycloak admin host has no IAP by owner decision (ADR-0015 A1); application rollout is RDV2-WS-P08.

> **Current state (2026-12-05):** the implementation repository already exists as the private `guiofsaints/rdv2-lab` (`github:1485075807`); do not create another repository. The GCP project below is created only in RDV2-WS-P07, after the P06 local acceptance gate (see the [roadmap](../../ROADMAP.md)). The original instruction is kept as written.

Create a **new** GCP project with display name `rdv2`. Its actual ID must be globally unique and valid, for example `rdv2-<suffix>`; `rdv2` alone is not a valid project ID. Create a **private** GitHub repository named `rdv2` under the owner's authenticated account using `gh`. Do not reuse or alter unrelated projects, repositories, networks, credentials, or billing settings.

The owner supplies or selects the billing account and authenticates the local Docker, GitHub and GCP CLIs. Record the exact project ID, project number, billing association, repository identity and selected region in a generated, non-secret environment lock. A display name is never sufficient for mutation or deletion.

Proposed location: `southamerica-east1`, zone `southamerica-east1-a`. Verify availability, quotas, organization policies, GKE versions and prices in preflight. This is not a user-selected price commitment. Missing permissions never authorize switching to an existing project.

## Finite resource envelope

| Resource | Selected study configuration |
|---|---|
| GKE | One Standard, zonal cluster; VPC-native; private nodes |
| Compute | One fixed `e2-standard-8` node; node autoscaling disabled |
| Upgrades | `max_surge=0`, `max_unavailable=1`; downtime accepted |
| Boot disk | 50 GiB |
| Networking | One dedicated VPC/subnet, required secondary ranges, one bounded Cloud NAT configuration |
| Control-plane access | DNS-based endpoint with IAM; no unrestricted IP-based administration endpoint |
| Public application entry | None: no application public IP, LoadBalancer, public DNS or public certificate |
| Application services | ClusterIP; owner access through loopback port-forwarding |
| Web runtime and entry | One web pod: Next.js standalone Node container plus Nginx sidecar; existing `rdv2-entry` service |
| PostgreSQL | One self-hosted instance; one 20 GiB PVC |
| Telemetry | Official development LGTM bundle; one 10 GiB PVC |
| Restore experiment | At most one additional 10 GiB temporary PVC |
| Core tooling | Self-hosted Keycloak, Temporal Server and Argo CD; compact single-replica profiles |
| Secrets | Secret Manager plus External Secrets Operator (ESO) |
| Durable external files | GCS state and backup buckets in this same disposable project |
| Images | Artifact Registry with bounded retention |
| Elastic workload | Mandatory transactional-outbox dispatcher: zero to one pod |
| Workflow worker | One always-on replica |

Render charts, check requests/limits against capacity, disable unwanted HA defaults, and pin versions. Do not add resources to conceal capacity failures. Resizing requires a revised plan and estimate outside this baseline.

The web pod's resource accounting includes both Next and Nginx. Their combined requests/limits and the Go API, worker and dispatcher must fit this same single-node envelope. The frontend change grants no extra node, pod replica, PVC or public endpoint.

The node remains billable when the dispatcher reaches zero. Single-node failure interrupts the study. PostgreSQL has no HA. The official [LGTM image](https://github.com/grafana/docker-otel-lgtm) is for development, demonstration and testing, including with persistent storage.

## Application packaging

Build the Go API/MCP, workflow worker and outbox dispatcher as separate application binaries/images. Their ports and adapters keep domain use cases independent of HTTP, MCP, PostgreSQL, Temporal and model SDK details. These are foundation examples for later teams, not a completed business product.

Build `apps/web` with Next.js App Router, React, TypeScript, shadcn/ui and Tailwind. Use `output: 'standalone'` and run the generated Node server; copy the required `public` and `.next/static` assets into the resulting image. Configure monorepo output tracing so required shared packages are present. Verify the built container rather than assuming a successful development server proves packaging.

`platform/entry/` owns a distinct Nginx image/configuration. It runs as a sidecar in the same one-replica web pod, terminates TLS and exposes the existing `rdv2-entry` service. Next and Nginx have separate processes and private liveness/readiness probes; neither uses the externally routed API `/health` endpoint as its own process check. Record both image digests in each release descriptor and keep their configuration compatible during rollback. Local Compose uses the same images/routing contract; separate local containers do not authorize a second cloud deployment.

Keep public API paths relative to the entry origin. `NEXT_PUBLIC_*` values are embedded during the Next build, so changing pod environment variables does not update an existing browser bundle. Any needed runtime public configuration must be explicitly safe, contain no secrets and be verified without rebuilding the promoted image. Keep authenticated data out of shared caches and preserve response streaming through Nginx. Node server rendering is limited to the public shell; authenticated data calls use the browser PKCE flow and Go API, without Auth.js/BFF or Server Actions.

## Private HTTPS and identity

Select `PROFILE=local` or `PROFILE=gcp-study` explicitly for access and verification. Local Compose and the cloud tunnel share port 8443: check its owner before switching, stop only the recorded study listener/forward, and never kill an unrelated process. Cloud access forwards the entry service to **`127.0.0.1:8443`**, never `0.0.0.0`. Verify the profile/project/release returned by `/version` against the selected runtime before collecting evidence.

The Nginx entry serves `https://localhost:8443` with these routes **before** the Next.js catch-all:

| Route | Destination |
|---|---|
| `/api`, `/mcp` | Go API/MCP service |
| `/health/live`, `/health/ready`, `/version` | Go API service |
| `/.well-known/oauth-protected-resource/mcp` | Go API protected-resource metadata |
| `/auth/realms/rdv2/.well-known/openid-configuration` and `/auth` routes | Keycloak |
| Other application routes and `/_next` assets | Next.js container in the same web pod |

The client-facing protected-resource metadata URL is exactly `https://localhost:8443/.well-known/oauth-protected-resource/mcp`. If the selected client requires an RFC 8414 alias, explicitly route `/.well-known/oauth-authorization-server/auth/realms/rdv2` to the tested issuer-consistent Keycloak metadata before the catch-all. Metadata routes must return JSON, never Next HTML; unsupported discovery routes return an explicit error. Configure Nginx streaming for MCP and Next responses and exclude authenticated responses from proxy caching.

Create a project-specific locally trusted CA with [mkcert](https://github.com/FiloSottile/mkcert). Its root private key stays on the owner's computer and is excluded from Git, images, backups and cloud uploads. Upload only the issued leaf private key and certificate to Secret Manager. Distribute the public CA certificate to the workloads that need to verify this endpoint.

The leaf certificate must contain both SANs:

- `localhost`
- `rdv2-entry.rdv2.svc.cluster.local`

The expected issuer is exactly `https://localhost:8443/auth/realms/rdv2`. Go clients use the trusted internal backchannel at `https://rdv2-entry.rdv2.svc.cluster.local:8443/auth/...` for discovery/JWKS as applicable. Add the public CA certificate to their trust roots; configure Node trust only for Node clients that actually make such TLS connections. The Next server is not an OIDC backchannel in this browser-only flow. Configure internal addresses deliberately: a pod's `localhost` is not the owner's computer. Preserve issuer, audience, hostname and certificate verification. Do not use insecure TLS bypasses, wildcard redirects or an HTTP MCP authorization fallback. Test the browser path and internal backchannel separately.

## Data, execution and scaling

> **Scope note (2026-12-05):** the fixed four-database list below is superseded by the per-environment database inventory in [ADR-0010](../architecture/adr/0010-data-and-recovery.md) (P01 refinement). P01 creates only `rdv2_app`; Keycloak and Temporal databases are added by their owning prompts. The text is kept as the original profile. *Actual local inventory (2026-12-08): `rdv2_app` and `rdv2_identity` on PostgreSQL 18.7, `temporal` and `temporal_visibility` on a separate PostgreSQL 16.16 server per environment.*

Create separate `rdv2_app`, `rdv2_keycloak`, `rdv2_temporal` and `rdv2_temporal_visibility` databases and users. Application roles must not receive PostgreSQL superuser access. Persist Temporal on PostgreSQL; do not use an in-memory or development SQLite server as cloud durability evidence. Coordinated backups follow the controller-aware [maintenance procedure](release-and-recovery.md#logical-backup-and-restore), including stopping Keycloak and Temporal Server writers.

Business state and outbox intent are committed in the same database transaction. The dispatcher claims work with a lease and starts a workflow with a stable idempotency identity. It marks delivery only after successful or verified previously successful workflow creation.

Use the [KEDA PostgreSQL scaler](https://keda.sh/docs/2.21/scalers/postgresql/) to count outstanding outbox work, including pending and in-flight/leased records. Counting only immediately claimable rows can incorrectly deactivate the dispatcher while work is executing. Give the scaler a narrowly scoped read-only database identity. Exercise crash/lease-expiry recovery and duplicate delivery. The Temporal workflow worker stays at one replica; neither the Temporal scaler nor another queue is required.

Live model access uses Vertex AI with local ADC and GKE workload identity. Resolve and record an available GA model and its location in preflight. Deterministic fixtures remain available for tests but do not count as live inference evidence.

## Provisioning and delivery boundaries

Script idempotent CLI bootstrap of the new project/state bucket before OpenTofu initialization. Record ownership; reject collisions with unknown resources. Provision the foundation, bootstrap ESO/Argo CD, then deploy tooling/applications through GitOps.

[GKE DNS endpoint access](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/latest/network-isolation) still requires IAM. Private nodes need the configured NAT path for permitted public registries, Git and model endpoints.

GitHub Actions uses [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) to publish images to Artifact Registry. Restrict trust to the actual repository/owner IDs and intended refs. Argo CD uses a read-only deploy key for the private repository. Record its returned GitHub key ID and public-key fingerprint, plus study release workflow/configuration identifiers, during bootstrap. Separate runtime identities from infrastructure and publication identities; do not create downloadable GCP service-account keys.

## Cost and lifecycle

Before apply, record an estimate covering compute, GKE, disks, NAT/IP, storage, registry and model usage, with region, rates, runtime assumptions and timestamp. No numeric budget was supplied. Create a budget only when an actual threshold and notification configuration are provided; never invent an approved spending cap. [Alerts-only budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets) do not stop consumption.

Deliver an inventory, bounded retention, usage ledger and cost assumptions. Actual cloud billing may lag. OpenCost and complete billing attribution are deferred.

The owner may destroy the project after the study. No exit hook or timeout deletes it automatically. Export required evidence and recovery artifacts locally first. Owner-invoked disposal also revokes the exact recorded study GitHub deploy key and disables study release workflows/configuration as needed; it preserves the repository, local files and unrelated keys. See the [runbooks](../operations/runbooks.md).

## Application runtime sources

- [Next.js self-hosting, environment variables and streaming](https://nextjs.org/docs/app/guides/self-hosting)
- [Next.js standalone output and monorepo tracing](https://nextjs.org/docs/app/api-reference/config/next-config-js/output)
- [Keycloak browser adapter](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Go dependency management](https://go.dev/doc/modules/managing-dependencies)
