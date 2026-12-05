# Architecture decision register

**Status:** entries 0001-0012 are selected for study implementation. RDV2-WS-P01 (2026-12-05) added dated **Amendment A1** sections that separate selected, implemented and locally verified behavior; original text and rationale are preserved. ADR-0013 is accepted for the foundation with its validation implemented and lifecycle automation planned. These records are not proof of deployed cloud behavior. Verification is governed by [acceptance](../../delivery/acceptance.md) and the [evidence index](../../execution/evidence-index.md).

| ADR | Selected decision |
| --- | --- |
| [ADR-0001](0001-private-disposable-study.md) | Create a new private, disposable owner-only study with guarded destruction. |
| [ADR-0002](0002-monorepo-typescript-and-boundaries.md) | Use Go ports/adapters plus pnpm/Next.js web, explicit capability boundaries and four deployables. |
| [ADR-0003](0003-gcp-runtime-and-managed-boundary.md) | Use fixed single-zone GKE capacity with managed cloud primitives and self-hosted tools. |
| [ADR-0004](0004-local-tls-and-identity.md) | Preserve trusted localhost TLS, canonical OIDC identity, and application authorization. |
| [ADR-0005](0005-shared-api-mcp-contracts.md) | Share authorized use cases across API and actual MCP adapters. |
| [ADR-0006](0006-durable-workflow-and-outbox.md) | Combine Temporal coordination with transactional outbox delivery and boundary-specific deduplication. |
| [ADR-0007](0007-selective-scale-to-zero.md) | Scale only the outbox dispatcher to zero while coordination stays available. |
| [ADR-0008](0008-otel-audit-and-usage.md) | Use development LGTM telemetry and separate durable audit/usage records. |
| [ADR-0009](0009-release-and-gitops.md) | Publish immutable releases and deploy or roll back through Git desired state. |
| [ADR-0010](0010-data-and-recovery.md) | Use one PostgreSQL instance with separate databases and a bounded logical restore exercise. |
| [ADR-0011](0011-bounded-maestro-and-trust.md) | Bound live Vertex execution and preserve independent human approval and trust checks. |
| [ADR-0012](0012-iac-lifecycle-and-portability.md) | Assign resource ownership, guard lifecycle operations, and defer portability claims until tested. |
| [ADR-0013](0013-environment-identity-and-lifecycle.md) | Permanent main plus ephemeral preview/staging, stable environment IDs, a validated non-secret environment record and positive database ownership. |

### P01 amendments (A1, 2026-12-05)

| ADR | Change recorded | Implemented in P01 |
| --- | --- | --- |
| 0001 | Existing `rdv2-lab` repository replaces "create `rdv2`"; local-first sequence; personal laboratory ownership and later organizational migration; ephemeral disposal vs study deletion | Local entry and CA only; no GCP |
| 0002 | Actual one-module/one-workspace topology, pins, command layer and enforced package boundaries | Yes (local) |
| 0004 | Actual mkcert trust path, single selected environment at the canonical origin, planned per-environment issuer convention | Trust path yes; identity no (P02) |
| 0005 | OAS 3.0.3 kept (owner decision); RFC 9110/9457 profile, generation, runtime validation, reserved routes | Yes for operational endpoints; no MCP |
| 0008 | Initial OTel resources/export/propagation; LGTM and audit/usage remain later | Initialization only |
| 0009 | Promotion path, descriptor and proposed strategies; runtime-only frontend configuration | Validation only; no CI/registry/controller |
| 0010 | Per-environment database inventory replaces "four databases"; migration/readiness ownership; recovery deferred | Migration/readiness yes; recovery no |
| 0012 | Ephemeral vs permanent ownership via ADR-0013; portability seams | Contract only |
| 0003, 0006, 0007, 0011 | Consequence notes (shared capacity, scoped workflow/outbox, KEDA-owned dispatcher scaling, study-wide live limit) | None |

**Numbering (unresolved provenance, 2026-12-05):** the project instructions cite ADRs 0013-0016 for API governance that are not in this checkout or in the owner sources supplied to P01. ADR-0013 here took the next free number and stays as is. Where those external references come from is an open owner question; no ADR is renumbered and no placeholder is created until it is answered.

## Why earlier defaults changed

The later owner-only, disposable scope supersedes the broader production-oriented managed-PostgreSQL preference for this delivery. It also replaces separately operated production telemetry backends with development LGTM, and public Gateway API/Envoy/certificate-management defaults with the private trusted-TLS entry. These reductions retain required behavior while accepting downtime and limited recovery; they do not recommend the study topology for customers.

Dapr and Crossplane remain deferred implementation alternatives, not unmet business requirements. Temporal covers the selected durable workflow; explicit bootstrap/OpenTofu covers the selected infrastructure. Revisit those tools only when a documented need justifies them.

Record subsequent changes in an ADR with rationale, consequences, affected gates, and supersession links. Preserve this decision history and update the [study profile](../../platform/gcp-study-profile.md) and [traceability](../../delivery/traceability.md) consistently.
