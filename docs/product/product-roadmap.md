# Product and platform roadmap

**Status:** planned, unverified work. The disposable GCP study has no fixed delivery deadline or duration target and is separate from the broader product roadmap. See the [source register](../reference/sources.md) and [business requirements](business-context.md).

## Horizon 1: verified reference platform

| Outcome | Scope boundary |
| --- | --- |
| Reproducible repository and environment | New private `rdv2` repository, local development, agent instructions, documentation, and infrastructure definitions. |
| Deployed reference application | Web, API, MCP, one capability, and synthetic tenant-scoped data. |
| Identity and authorization | Real sign-in plus demonstrable action permissions and tenant isolation. |
| Minimal product harness | Deterministic tests, a live Vertex adapter, bounded tool use, and one durable approval workflow. |
| Operability | Health/readiness, telemetry, audit, consumption, and a usable diagnostic view. |
| Delivery and recovery | Reproducible release, a compatible rollback exercise, and the recovery evidence required by the chosen study profile. |
| Cost control and lifecycle | Resource inventory, budget controls, documented fixed costs, guarded owner-invoked teardown, and cleanup evidence when destruction is requested. |

The [GCP study profile](../platform/gcp-study-profile.md) owns infrastructure choices; the [acceptance matrix](../delivery/acceptance.md) owns verification, including scale-to-zero. Zero replicas do not imply zero platform cost.

Complete dependency-ready work promptly and preserve all mandatory quality gates. Missing permissions, credentials, quotas, or billing access are explicit blockers. Continue useful local work without reporting it as cloud deployment success.

## Horizon 2: before customer workloads

Customer readiness requires a separate decision.

- Agree availability, latency, recovery, retention, load, and financial objectives.
- Rebuild or harden the environment for those objectives and test recovery with another capable operator.
- Implement the priority real connector, including credentials, revocation, rate limits, provenance, and synchronization semantics.
- Expand authorization and tenant-isolation tests across API, MCP, background execution, and knowledge retrieval.
- Evaluate agent quality, unsafe proposals, tool failures, cost limits, and human handoff using representative tasks.
- Define privacy, data deletion, audit retention, and operational access policies.
- Verify release compatibility for in-flight executions and define incident ownership.

External CRM connectors are deferred from the study. Fixtures must remain labeled until replacement is demonstrated.

## Horizon 3: product capabilities

| Area | Direction |
| --- | --- |
| Business domains | Expand customer service, marketing, pre-sales, and sales according to validated customer outcomes. |
| Shared engines | Add channels, automation, pipelines, scoring, calendar, and tasks when reuse is demonstrated. |
| Customer data | Evolve canonical identities, custom objects, source ownership, segmentation, and reporting. |
| Builders | Add configurable agent/application creation, evaluations, versioning, and controlled extensibility without customer forks. |
| Knowledge | Add authorized retrieval, freshness, provenance, memory policies, and deletion propagation. |
| Economics | Reconcile usage to provider costs and define commercial charging separately. |
| Portability | Exercise deployment and recovery on a second cloud before claiming proven portability. |

The source milestones describe foundation work in December 2026, development in January 2027, alpha in February, beta/phase-one completion in March, and public reveal in April. Their unresolved date and launch-definition differences remain recorded in the [business context](business-context.md); this technical study does not resolve them. These source milestones describe broader product planning and do not impose a delivery schedule on this study. [SRC-O, pp. 1–2]

## Study closure

Preserve sanitized evidence, decisions, source code, and the resource inventory. When the owner requests or invokes destruction, execute the documented destroy procedure and confirm which resources, retained backups, state artifacts, or charges remain. Remove study credentials and local access artifacts as appropriate. Record a final residual-resource check instead of assuming that a successful destroy command guarantees a zero bill.
