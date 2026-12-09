# Source Register and Evidence Authority

**Consolidated:** 2026-12-05. This register identifies the inputs used to prepare the handoff. Product documents were supplied by the owner. Technical references were checked during consolidation; execution must match the actual selected releases.

## Authority and interpretation

1. The owner's latest explicit instructions control the study scope and authorized target.
2. The supplied business documents define product intent but contain unresolved differences.
3. This package's ADRs select implementation defaults for the disposable study; they are not historical company approvals.
4. Runtime evidence establishes what was actually implemented and verified.
5. Tool documentation explains capabilities and limitations; a reference URL is not deployment evidence.

The attached PDFs/HTML are not copied into the code starter. The English product consolidation carries their relevant requirements and uncertainties. Preserve original filenames and hashes if the sources are attached to the implementation workspace later. Do not make temporary scratch paths a repository dependency.

## Owner-provided sources

| ID | Source | Relevant content |
| --- | --- | --- |
| SRC-M | `1. Nova RD _ Manifesto.pdf`, 2 pages | Conversation-first, customer-defined autonomy, extensibility, customer zero, platform/harness as product, API/MCP, greenfield, automation and financial wording |
| SRC-O | `2. Nova RD _ Onboarding.pdf`, 3 pages, dated 2026-12-03 | Agentic marketing/sales/service direction, audience, 2027 milestones, open product choices, governance and ownership |
| SRC-A | `Nova RD - Arquitetura _ Visão (Copy).html`, draft 20 November | Functional architecture, expanded capability inventory, Maestro/builders/data/identity/consumption and explicitly qualified example journeys |
| SRC-V1 | `image(3).webp` | Upper visual excerpt of the architecture |
| SRC-V2 | `image(4).webp` | Lower visual excerpt of the architecture |
| SRC-C | Conversation consolidated in this package | Building blocks/PBCs, Dapr discussion, small independent team, monorepo, infrastructure review and revised operational recommendations |
| SRC-UHANDOFF | Owner's English-Markdown handoff request | Walking skeleton, infrastructure, organized repository, harness/skills, web/API/MCP/capability, health, telemetry, FinOps, design, auth and self-hosting; current delivery priority is defined by SRC-UQUALITY |
| SRC-USTUDY | Owner's study-environment clarification | New `rdv2` project/repository; only owner access; disposable after study; no existing repo/domain; local Docker/GitHub/GCP CLIs |
| SRC-UQUALITY | Owner's delivery-priority instruction | Complete as soon as possible without sacrificing quality; no deadline, fixed implementation duration, or time-based completion status. This supersedes the original delivery-timing request. |
| SRC-UFOUNDATION | Owner's foundation and language clarification | Lead/Principal engineer builds the reusable local/cloud foundation for later teams; code/comments/technical docs English and all owner-facing reports pt-BR |
| SRC-USTACK | Owner's application-stack decision | Go with ports and adapters for backend; pnpm monorepo; Next.js, React, shadcn/ui and Tailwind for web |

### Original file integrity

| Source | SHA-256 |
| --- | --- |
| SRC-M | `16792c9a4a613316532926cec3ec6b5580bfc749b988af3cfa5cce798e03e549` |
| SRC-O | `e2067dfe4717e33157542f407d2e47156e9049f200072d2cb91c41c88a663f53` |
| SRC-A | `81be44a778444d79400c2582533a23a5d817375b9289092c9e7c1df2337e4f3c` |
| SRC-V1 | `1e8d0f4fa492d10ab38851df2a0ae5ca49bbff57d327c38621ad3986fe93a01c` |
| SRC-V2 | `7f519daf33d15de89b4a6adf3f29dd081b4af82dbb6da0351d3d4059abe23e8c` |

### Source caveats preserved

- M mixes MRR and accumulated revenue; O describes annual revenue. The financial definition is unresolved.
- March delivery and April public reveal need explicit milestone definitions.
- Audience sequencing differs between the onboarding summary and its detailed GTM section.
- The HTML's mandatory screen/API/MCP formulation differs from conversation-first UI guidance.
- The fully agnostic Sales Cloud/Reclame Aqui/HubSpot journey has no H1 milestone in A. The calendar case is a hypothesis; the signed-proposal case is illustrative.
- `New` means new to the architecture drawing, not newly implemented. `Today` identifies current product placement, not code that must be copied.
- Audience counts are not concurrency forecasts. Efficiency claims require measurement.

See [business context](../product/business-context.md) and [open decisions](../delivery/risks-and-decisions.md).

## Primary technical references

| ID | Source | Used for |
| --- | --- | --- |
| TECH-01 | [GCP project creation](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) | Project name/ID distinction, creation and global uniqueness |
| TECH-02 | [GKE mode choice](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/choose-cluster-mode) | Standard versus Autopilot tradeoffs |
| TECH-03 | [GKE network isolation](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/latest/network-isolation) | Private nodes and control-plane access |
| TECH-04 | [kubectl access to GKE](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/cluster-access-for-kubectl) | Authenticated cluster access and DNS endpoint |
| TECH-05 | [GKE pricing](https://cloud.google.com/kubernetes-engine/pricing) | Management fee, compute and free-tier limitations; refresh regional prices before apply |
| TECH-06 | [GCP budgets](https://docs.cloud.google.com/billing/docs/how-to/budgets) | Budget configuration, alerts and service-specific distinctions |
| TECH-07 | [Billing export schema/timing](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage) | Actual billing records, lag and export caveats |
| TECH-08 | [Deployment-pipeline federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) | Short-lived CI identity and trust restrictions |
| TECH-09 | [GitHub OIDC](https://docs.github.com/en/actions/concepts/security/openid-connect) | Current workflow claims and cloud federation |
| TECH-10 | [Secret Manager GKE add-on](https://docs.cloud.google.com/secret-manager/docs/secret-manager-managed-csi-component) | Distinguishing file mounts from Kubernetes Secret synchronization |
| TECH-11 | [OpenTofu sensitive state](https://opentofu.org/docs/language/state/sensitive-data/) | Protecting state and backend access |
| TECH-12 | [MCP specification](https://modelcontextprotocol.io/specification/latest) | Protocol roles and negotiated capabilities |
| TECH-13 | [MCP authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization) | Protected-resource metadata, client authorization and resource binding |
| TECH-14 | [MCP authorization security](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations) | HTTPS authorization endpoints, token audience and PKCE |
| TECH-15 | [MCP security guidance](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices) | Confused-deputy/token handling and external trust boundaries |
| TECH-16 | [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | Released Go server/client integration; match the installed SDK and protocol |
| TECH-17 | [Keycloak hostname](https://www.keycloak.org/server/hostname) | Canonical issuer, backchannel and edge TLS termination |
| TECH-18 | [Keycloak reverse proxy](https://www.keycloak.org/server/reverseproxy) | Context paths and forwarded-header configuration |
| TECH-19 | [Keycloak production configuration](https://www.keycloak.org/server/configuration-production) | Availability and secure configuration obligations beyond the study |
| TECH-20 | [mkcert](https://github.com/FiloSottile/mkcert) | Locally trusted certificates and protecting the CA private key |
| TECH-21 | [Small Temporal service](https://docs.temporal.io/self-hosted-guide/small-deployment) | One server with PostgreSQL; no HA claim |
| TECH-22 | [Temporal Go testing](https://docs.temporal.io/develop/go/best-practices/testing-suite) | Deterministic workflow testing and time skipping |
| TECH-23 | [KEDA PostgreSQL scaler](https://keda.sh/docs/2.21/scalers/postgresql/) | Scalar database backlog activation |
| TECH-24 | [KEDA ScaledObject](https://keda.sh/docs/2.21/reference/scaledobject-spec/) | Minimum/maximum replicas and scale behavior |
| TECH-25 | [KEDA Temporal scaler](https://keda.sh/docs/2.21/scalers/temporal/) | Limitations supporting the choice to keep workflow workers warm |
| TECH-26 | [Grafana development OTel bundle](https://github.com/grafana/docker-otel-lgtm) | Compact study observability, explicit development-only scope |
| TECH-27 | [OTel sensitive-data handling](https://opentelemetry.io/docs/security/handling-sensitive-data/) | Data minimization and redaction |
| TECH-28 | [GenAI semantic conventions](https://github.com/open-telemetry/semantic-conventions-genai) | Versioned model/agent/tool telemetry conventions |
| TECH-29 | [Argo CD auto-sync](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/) | Git desired state and rollback constraints |
| TECH-30 | [PostgreSQL SQL dumps](https://www.postgresql.org/docs/current/backup-dump.html) | Logical dump/restore and multi-database consistency limits |
| TECH-31 | [Google Gen AI Go SDK](https://github.com/googleapis/go-genai) | Live model adapter and supported Google Cloud authentication |
| TECH-32 | [Node.js releases](https://nodejs.org/en/about/previous-releases) | Supported Next.js/tooling runtime selection |
| TECH-33 | [FinOps unit economics](https://www.finops.org/framework/capabilities/unit-economics/) | Relating consumption/cost to business outcomes |
| TECH-34 | [Kubernetes multi-tenancy](https://kubernetes.io/docs/concepts/security/multi-tenancy/) | Namespace, policy and untrusted-code isolation limits |
| TECH-35 | [Dapr Workflow](https://docs.dapr.io/developing-applications/building-blocks/workflow/) | Valid alternative engine considered, not selected for this study |
| TECH-36 | [CloudNativePG Barman plugin](https://cloudnative-pg.io/plugin-barman-cloud/docs/intro/) | Later self-hosted data-reliability option, not the study's logical restore |
| TECH-37 | [Temporal Go workflow execution](https://docs.temporal.io/develop/go/temporal-client) | Explicit workflow start, running-conflict and closed-ID reuse behavior |
| TECH-P04-1 | [Temporal v1.32.2 release](https://github.com/temporalio/temporal/releases/tag/v1.32.2) | Pinned server and matching admin-tools (RDV2-WS-P04) |
| TECH-P04-2 | [Temporal Go SDK v1.52.0](https://github.com/temporalio/sdk-go/releases/tag/v1.52.0) | Pinned SDK: start options, replayer, test suite |
| TECH-P04-3 | [Temporal persistence and visibility on PostgreSQL](https://docs.temporal.io/self-hosted-guide/visibility) | PostgreSQL versions documented for persistence/visibility; reason for the separate 16.16 engine database |
| TECH-38 | [Go Modules](https://go.dev/doc/modules/managing-dependencies) | Native Go dependency management alongside pnpm |
| TECH-39 | [pnpm workspaces](https://pnpm.io/workspaces) | Web/tooling workspace configuration |
| TECH-40 | [Next self-hosting](https://nextjs.org/docs/app/guides/self-hosting) | Node runtime, reverse proxy, streaming and configuration |
| TECH-41 | [Next standalone output](https://nextjs.org/docs/app/api-reference/config/next-config-js/output) | Production assets and monorepo dependency tracing |
| TECH-42 | [shadcn monorepo](https://ui.shadcn.com/docs/monorepo) | Shared UI package and scaffold dependencies |
| TECH-43 | [shadcn Base UI default](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default) | Explicit primitive selection for new projects |
| TECH-44 | [Tailwind and Next](https://tailwindcss.com/docs/installation/framework-guides/nextjs) | Compatible frontend styling integration |
| TECH-45 | [chi](https://github.com/go-chi/chi) | Standard Go HTTP routing and middleware |
| TECH-46 | [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) | Contract-first Go DTO/handler generation and validation caveats |
| TECH-47 | [sqlc with pgx](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html) | Generated typed SQL access and PostgreSQL adapter |
| TECH-48 | [goose provider](https://pressly.github.io/goose/documentation/provider/) | Explicit migration ownership and PostgreSQL locking |
| TECH-49 | [OpenAPI TypeScript](https://openapi-ts.dev/) | Generated client types and typed fetch |
| TECH-50 | [Keycloak browser adapter](https://www.keycloak.org/securing-apps/javascript-adapter) | Public client, PKCE and memory-only browser tokens |
| TECH-51 | [Testcontainers Go](https://golang.testcontainers.org/) | Isolated infrastructure integration tests |
| TECH-52 | [golangci-lint](https://golangci-lint.run/) | Go lint toolchain |
| TECH-53 | [Next testing](https://nextjs.org/docs/app/guides/testing) | Web unit/component and browser test selection |
| TECH-54 | [MCP Go lifecycle](https://go.sdk.modelcontextprotocol.io/protocol/) | Version-dependent discovery/negotiation and OAuth primitives |
| TECH-55 | [MCP Go tools](https://go.sdk.modelcontextprotocol.io/server/) | Schema inference/customization and tool contracts |

Technical choices in this package are project judgments. References establish relevant tool capabilities and constraints, not a guarantee that this particular integration will pass. The implementation agent must retain observed evidence and update references if the selected release changes behavior.

## Cloud study selections (RDV2-WS-P07, retrieved 2026-12-09)

Versions selected for the cloud study, where each is pinned in the repository and where its release is published. Selection and retrieval date: 2026-12-09 (the tools were installed and the charts and images pulled that day; the running digests were read back from the cluster in `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/final-state/`). "Release page" is the publisher's release listing; a per-tag page is linked where it was read from the engineering environment that day, and the listing is given where the per-tag page could not be read from there (the artifact itself was pulled by the device or the cluster from the publisher's repository).

| ID | Component | Selected | Pinned in | Release page |
| --- | --- | --- | --- | --- |
| P07-V01 | OpenTofu | 1.13.11 (binary checksum verified at install) | `infra/gcp/study/versions.tf` | [v1.13.11](https://github.com/opentofu/opentofu/releases/tag/v1.13.11) |
| P07-V02 | Provider `hashicorp/google` | 8.12.0 (signed, hashes locked) | `infra/gcp/study/versions.tf`, `.terraform.lock.hcl` | [releases](https://github.com/hashicorp/terraform-provider-google/releases) |
| P07-V03 | Helm | 4.3.3 (binary checksum verified at install) | runbook section 9 (operator tool) | [releases](https://github.com/helm/helm/releases) |
| P07-V04 | GKE | 1.36.4-gke.2377003, zonal Standard, REGULAR channel (the version the channel gave at creation) | observed; channel in `infra/gcp/study/gke.tf` | [GKE release notes](https://docs.cloud.google.com/kubernetes-engine/docs/release-notes) |
| P07-V05 | Argo CD | 3.6.4, chart `argo-cd` 10.20.6 | `ops/gcp/cluster-bootstrap.sh`, `platform/gcp-study/argocd/apps/apps.yaml` | [argo-cd-10.20.6](https://github.com/argoproj/argo-helm/releases/tag/argo-cd-10.20.6), chart repository `https://argoproj.github.io/argo-helm` |
| P07-V06 | External Secrets Operator | 2.15.0, chart `external-secrets` 2.15.0 | `apps.yaml` | [releases](https://github.com/external-secrets/external-secrets/releases), chart repository `https://charts.external-secrets.io` |
| P07-V07 | KEDA | 2.21.1, chart `keda` 2.21.1 | `apps.yaml` | [releases](https://github.com/kedacore/keda/releases), chart repository `https://kedacore.github.io/charts` |
| P07-V08 | Keycloak (platform realm) | 26.8.2, image digest `sha256:7e66a96e…38b3` | `platform/gcp-study/components/identity/base.yaml` | [releases](https://github.com/keycloak/keycloak/releases) |
| P07-V09 | Temporal Web UI | 2.59.0, image digest `sha256:ab8e1e9a…db89` | `components/identity/temporal-ui.yaml` | [releases](https://github.com/temporalio/ui-server/releases); source read from the Go module `github.com/temporalio/ui-server/v2@v2.59.0` |
| P07-V10 | Temporal server and admin tools | 1.32.2, digests `sha256:7bf69188…0670` and `sha256:4a95866e…a754` | `components/temporal-main/data.yaml` | [releases](https://github.com/temporalio/temporal/releases) |
| P07-V11 | `grafana/otel-lgtm` (Grafana 13.3.2) | 0.42.0, digest `sha256:4985d774…81f1` | `components/observability/lgtm.yaml` | [releases](https://github.com/grafana/docker-otel-lgtm/releases) |
| P07-V12 | PostgreSQL | 18.7 (`sha256:339a86bf…59d5`) and 16.16 (`sha256:9cd3f3bf…fa06`), Alpine 3.23 images | `components/identity/base.yaml`, `components/temporal-main/data.yaml` | [PostgreSQL release notes](https://www.postgresql.org/docs/release/) |
| P07-V13 | Publication actions | `google-github-actions/auth` v3.0.0, `google-github-actions/setup-gcloud` v3.0.1, `docker/setup-buildx-action` v4.4.1, `actions/upload-artifact` v7.0.2, each by commit SHA | `.github/workflows/publish-candidate.yml`, `config/versions.lock.yaml` | each action's releases page on GitHub; first exercised by the first `publish-candidate` run on `main` |
| P07-V14 | Grype (image vulnerability scanner) | `github.com/anchore/grype@v0.122.1` (Go module, 2026-11-18, `go 1.26.10`), database schema 6 | `ops/gcp/candidate-lib.sh` | [Go module proxy](https://proxy.golang.org/github.com/anchore/grype/@latest); JSON report model read from the module source (`grype/presenter/models`) |
| P07-V15 | Nginx (official image, TLS entry) | `nginx:1.30.8-alpine3.24` `sha256:8eb04fe3b385…` (2026-11-25; Nginx 1.30.8, Alpine 3.24.4) | `platform/entry/Dockerfile` | [Docker Hub tags](https://hub.docker.com/_/nginx/tags); the unprivileged variant ([tags](https://hub.docker.com/r/nginxinc/nginx-unprivileged/tags)) had no Nginx 1.30.7 build on 2026-12-09; the fixed version 1.30.7 comes from the Grype findings of the rehearsal |

Documentation read for the P07 decisions, in addition to the sources of [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md#sources) (retrieved 2026-12-09):

| ID | Source | Used for |
| --- | --- | --- |
| P07-D01 | [Cloud Armor rules language](https://docs.cloud.google.com/armor/docs/rules-language-reference) | Edge rules: `origin.ip`, `request.path`, `lower()`, `urlDecode()`, `matches()`, the limit of five subexpressions and the allowed deny status codes |
| P07-D02 | [Cloud NAT addresses and ports](https://docs.cloud.google.com/nat/docs/ports-and-addresses) | Manual allocation with a reserved address; the switch from automatic allocation drops open NAT connections |
| P07-D03 | [GKE Gateway resource configuration](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/configure-gateway-resources) | `GCPBackendPolicy`: security policy, IAP and `logging.sampleRate` in millionths |
| P07-D04 | [Argo CD projects](https://argo-cd.readthedocs.io/en/stable/user-guide/projects/) and [sync options](https://argo-cd.readthedocs.io/en/stable/user-guide/sync-options/) | Named cluster-resource entries, the `default` project, `Prune=false` and `Delete=false`; the name matching was confirmed in the v3.6.4 source |
| P07-D05 | [Grafana configuration](https://grafana.com/docs/grafana/latest/setup-grafana/configure-grafana/) | `[metrics] enabled`, public dashboards and snapshot switches as `GF_*` variables |
| P07-D06 | [Workload Identity Federation with GitHub Actions](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines) | Attribute mapping and the attribute condition on repository id, owner id, ref, event and workflow |
| P07-D07 | [Artifact Registry cleanup policies](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy) and [immutable tags](https://docs.cloud.google.com/artifact-registry/docs/docker/immutable-tags) | Keep and delete policies, the dry run, tags that cannot be moved |
| P07-D08 | [Trivy advisory GHSA-69fq-xp46-6x23](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23) | Trivy v0.69.4 binaries and images, `trivy-action` and `setup-trivy` tags were compromised in March 2026; the reason Grype was chosen (ADR-0015 A3) |
| P07-D09 | [GitHub artifact attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations) | Attestations in private repositories need GitHub Enterprise Cloud; the provenance stays BuildKit's, unsigned |
| P07-D10 | [Artifact Analysis pricing](https://cloud.google.com/artifact-analysis/pricing) | Container scanning costs US$ 0.26 per image (automatic or on demand); not used without the owner's approval |
