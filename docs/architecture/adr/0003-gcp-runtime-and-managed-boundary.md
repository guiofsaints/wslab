# ADR-0003: GCP runtime and managed boundary

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business vision](../../product/business-context.md) requires a portable platform. The immediate objective is a verified self-hosted toolchain for a small independent team. Reduce avoidable capacity tuning and control-plane administration while preserving the required operational evidence; there is no fixed delivery timeline.

## Decision

Use one zonal GKE Standard cluster with one fixed `e2-standard-8` node: eight vCPUs and 32 GB memory. Disable node autoscaling; set upgrade surge to zero and maximum unavailable to one. Accept downtime. Apply the bounded storage and network [profile](../../platform/gcp-study-profile.md).

Google manages GKE's control plane, IAM, Artifact Registry, GCS and Secret Manager. PostgreSQL, Keycloak, Temporal, Argo CD and development telemetry run self-hosted. Self-hosted PostgreSQL is a study exception that supersedes the earlier managed-database preference for this delivery only.

## Alternatives

Autopilot reduces node management but introduces workload constraints. A smaller node requires additional tuning. A VM with Compose weakens the intended Kubernetes/GitOps/scaling exercise.

## Consequences

The fixed node is billable while idle. One failure interrupts the environment. Production database and availability choices remain open.

## Verification

Record quotas, region pricing, rendered resource requests, node count, upgrade settings and acceptance evidence.

## Revisit

Optimize sizing after measurement; reconsider managed PostgreSQL and redundancy before production.

## Sources

[GKE operating modes](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/choose-cluster-mode).

## Amendment A1 (2026-12-05): shared capacity of ephemeral environments

Consequence: additional ephemeral previews and staging candidates share the fixed single-node envelope. Their capacity, admission limits and shared-service failure boundaries must be accounted for before the cloud study enables them ([ADR-0013](0013-environment-identity-and-lifecycle.md)). Nothing in this ADR was implemented by this amendment; [ADR-0015](0015-cloud-study-target-topology-and-public-access.md) records the applied cloud envelope.
