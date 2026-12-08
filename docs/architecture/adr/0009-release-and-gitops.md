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

## Amendment A4 — RDV2-WS-P06 (2026-12-08): offline rendering, local candidate and promotion eligibility

**Status:** verified locally (2026-12-08): the final runs on `064735e` passed with a fixture main (CD-01..07), and after the integration of PR #12 the genuine main-derived candidate `local-d04ea03cc35c` of `e34ea63` was staged, accepted and promoted into the local main (P06-PI-01..07). It corrects the A2 line "**Not implemented:** … rendering" for the offline part only; CI publication, registry digests, Argo CD and controller behavior remain P07/P08.

- **Rendering.** `make render-deployment [OUT=dir]` and `make check-deployment` (`ops/rdv2deploy`) render preview/staging/main Kubernetes objects from `config/deployment/proposed/` plus strict render inputs and validate the rendered objects offline against pinned Kubernetes v1.35.0 and KEDA v2.21.1 schemas and the policy checks; see [deployment rendering](../../platform/deployment-rendering.md). The committed inputs are non-deployable templates (fixture digests, pending cloud values). Rendering is not server admission, a dry run or a rollout.
- **Packaging.** Four images: api, web, entry and worker; the dispatcher runs the worker image with the entrypoint `/usr/local/bin/dispatcher` and the migration Job the api image, so there is no fifth image. `releases/examples/candidate-template.yaml` and the proposed deployment records list worker and dispatcher as implemented.
- **Build identity.** `make build` builds all four images; `releaseId = local-<first 12 hex of the source content digest>` (`docs/` is a build input). Only clean builds are retained as `artifacts/private/build/releases/<release>.env` (written once), the input of lifecycle events. A rebuild of the same release ID from another ref, revision or source state is refused before any tag moves, and a retained release rebuilt with different images is refused.
- **Local candidate.** `rdv2ctl candidate create|verify|accept|revoke|eligible -release <id>` keeps `rdv2.local-candidate/v1` under `artifacts/private/candidates/<release>/`: `candidate.json` (written once, mode 0400, `publishable: false`), `oci/<component>/` OCI layouts exported with `docker save` (no registry), the write-once staging `acceptance.json` and an optional `REVOKED` record. Only a clean build of `refs/heads/main` (or a detached exact-commit checkout) qualifies. Docker image IDs, OCI index/manifest/config digests, the local `releaseId` and the product version stay separate fields; local image IDs are not published digests.
- **Promotion eligibility.** A staging (`candidate`) or main (`promote`) lifecycle operation re-reads every candidate blob (digest and size), the index → manifest → config chain and the mapping to the bound image IDs before any mutation. Main additionally needs a passed staging acceptance retained outside the runtime with the same contract/schema versions, no schema downgrade against main's current candidate and no revocation. Staging disposal does not invalidate a completed acceptance; promotion runs the same images without a rebuild and copies no database.
- **Publication policy.** `make check-release RELEASE_VERSION=… RELEASE_DESCRIPTOR=<file> PUBLICATION_READY=1` also rejects a descriptor with local-only images (no registry host) or the fixture repository key `github:0`.

Fixture runs remain machinery evidence; the genuine main-derived candidate was built after the authorized integration (P06 prompt §7.1) and its observations are in the [post-integration evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P06/post-integration/SUMMARY.md).
