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
