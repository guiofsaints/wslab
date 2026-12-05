# ADR-0012: IaC lifecycle and portability

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business vision](../../product/business-context.md) values cloud portability. This delivery targets GCP and must be reproducible and disposable without touching existing environments.

## Decision

Use explicit, scripted CLI bootstrap for the new project and state bucket before OpenTofu initialization. Record exact ownership and make reruns idempotent. OpenTofu owns cloud foundation resources; Argo CD owns declared cluster resources. Assign one reconciler per resource.

Keep every study cloud resource inside the new project, including state and backups. Preserve GitHub and local artifacts. Project deletion happens only after an owner request, verified local exports and an exact-ID guard. Follow the [study lifecycle](../../platform/gcp-study-profile.md).

Keep provider-specific provisioning behind documented interfaces. Crossplane and a second-cloud deployment test are deferred; Kubernetes manifests alone do not demonstrate portability.

## Alternatives

Manual-only provisioning is difficult to reproduce. A bootstrap dependency on the cluster being created complicates recovery. Universal multi-cloud modules and dynamic provisioning controllers add complexity beyond the agreed study scope without a demonstrated provisioning need.

## Consequences

The first implementation has GCP-specific networking and identity. Same-project deletion also removes cloud recovery assets. Portability remains a design objective pending migration evidence.

## Verification

Capture plans, resource ownership, reproducible bootstrap and a non-destructive teardown plan under [acceptance](../../delivery/acceptance.md).

## Revisit

Test another cloud after the skeleton stabilizes; evaluate Crossplane only for repeated dynamic resource provisioning.

## Sources

[OpenTofu sensitive state](https://opentofu.org/docs/language/state/sensitive-data/).

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Refinement (P01):** permanent versus ephemeral ownership, stable environment identity, finite proposed expiry values and evidence retention are defined in [ADR-0013](0013-environment-identity-and-lifecycle.md). Routine automatic disposal applies only to owned ephemeral environments; study-project deletion keeps the guard described here.

Portability seams used so far: Go ports/adapters, OpenAPI contracts, PostgreSQL, OCI images, OTLP and (later) OIDC. Provider-specific identifiers (repository key, future project/registry/region) live in deployment inputs, not in domain code. No IaC, second provider or transfer automation is implemented in P01; portability remains unproven.
