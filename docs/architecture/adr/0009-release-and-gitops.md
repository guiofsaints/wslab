# ADR-0009: Release artifacts and GitOps

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business vision](../../product/business-context.md) expects agents and engineers to publish predictably. Rebuilding artifacts during promotion or mixing imperative changes with reconciliation weakens rollback evidence.

## Decision

GitHub Actions authenticates to GCP through restricted Workload Identity Federation, builds once and publishes immutable images to Artifact Registry. Record digests alongside migration, workflow, agent, tool-contract and configuration versions.

Argo CD reads the private repository with a read-only deploy key and applies Git's desired state. Roll back by reverting that state and synchronizing; do not fight reconciliation with an imperative image change. Run migrations through one serialized Job and use expansion/contraction for schema evolution. Preserve code needed by in-flight workflows.

## Alternatives

Direct CI deployment is simpler initially but weakens continuous drift visibility. Rebuilding a tag during promotion loses artifact identity. Independent releases for every module add unnecessary coordination now.

## Consequences

Code rollback cannot reverse committed data or external effects. Migration compatibility and compensation remain explicit responsibilities under the [study profile](../../platform/gcp-study-profile.md).

## Verification

Record build/publish identity, deployed digest, Git revision and a successful prior-release restoration under [acceptance](../../delivery/acceptance.md).

## Revisit

Add canaries or independent capability releases when workload and team boundaries justify them.

## Sources

[Argo CD automated sync](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/); [GCP pipeline federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines).

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Selected refinement (P01):** the promotion path is `main revision → build once → immutable candidate → ephemeral staging acceptance → permanent main/production`, promoting unchanged digests and never databases ([ADR-0013](0013-environment-identity-and-lifecycle.md)). Release descriptors use `rdv2.release/v1alpha1`; a candidate requires a clean commit SHA and registry manifest digests, while templates may carry explicit `pending` values. Unimplemented components carry `not_applicable`.

Proposed deployment configuration (`rdv2.deployment/v1alpha1`, `config/deployment/proposed/`, status `proposed-not-executed`) supports `RollingUpdate` and `Recreate` for HTTP workloads, rejects unknown or incompatible parameters, requires an explicit interruption acknowledgement for `Recreate`, and forbids overriding the Temporal worker constraints or the KEDA-owned dispatcher scaling. Next obtains environment identity at runtime through same-origin API calls; no environment value is baked into the browser bundle.

**Amendment A2 — RDV2-WS-P02 (2026-12-06):** product version, tag, changelog and merge conventions are decided in [ADR-0014](0014-repository-conventions-and-release-governance.md), which amends this ADR by reference. Build-once promotion, immutable digests, migration compatibility and GitOps ownership above are unchanged; the product SemVer never replaces `releaseId`, source or OCI digest identities.

**Implemented locally:** descriptor/proposal validation and local build identity (`releaseId = local-<12 hex of the source content digest>`, local Docker image IDs labelled as such). **Not implemented:** CI publication, registry digests, Argo CD, rendering and controller behavior (P06-P08). Verified in [P01 evidence](../../execution/evidence-index.md).

**Amendment A3 — RDV2-WS-P02-A (2026-12-06):** release preparation is made checkable without an early tag ([ADR-0014 A1](0014-repository-conventions-and-release-governance.md#amendment-a1--rdv2-ws-p02-a-2026-12-06-release-preparation-candidate-order-event-ranges-remote-state)). The order is: (1) select the version and freeze the proposed changelog section and source in a release-preparation commit that sets `release.prepared`; (2) validate that exact source (`make check`, `make check-release`); (3) build attributable immutable artifacts from it; (4) assemble the final descriptor from the observed digests in a separate commit; (5) validate and promote those same artifacts; (6) under separate release authority, create the immutable tag on the accepted artifact-source commit. Build-once promotion and digest identities above are unchanged.
