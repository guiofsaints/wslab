# ADR-0001: Private, disposable study

Status: Selected for study implementation; not yet implemented or verified

## Context

The owner wants a deployable learning environment completed as soon as possible without sacrificing quality. The latest instruction removes any delivery deadline or fixed duration target; completion depends on verified acceptance criteria. The broader [business vision](../../product/business-context.md) remains relevant, but this delivery serves one owner with synthetic data, not production customers.

## Decision

Create a new GCP project displayed as `wslab`, with a valid globally unique ID, and a private GitHub repository named `wslab`. Keep application services private. Access the entry proxy through loopback forwarding at `https://localhost:8443`, using a project-specific locally trusted CA. Its root private key remains local. Follow the [study profile](../../platform/gcp-study-profile.md).

Deletion is available after the study, only when the owner explicitly requests it and confirms the exact project ID. Preserve GitHub and local files.

## Alternatives

Public demonstration hosting adds domain, ingress and exposure requirements. Reusing a corporate project expands the blast radius. A local-only demo does not validate GCP deployment.

## Consequences

No customer availability commitment, public demonstration URL or automatic expiry deletion is promised. The owner must authenticate local tooling and install local CA trust.

## Verification

Capture project/repository identity, private Services, loopback bindings, trusted HTTPS and teardown-plan evidence against acceptance.

## Revisit

Reconsider public access, organizational ownership and availability before inviting another user or storing real customer data.

## Sources

[mkcert trust and private-key guidance](https://github.com/FiloSottile/mkcert).

## Amendment A1 (2026-12-05): existing repository and local-first sequence

**Selected change (owner instruction):** the existing private personal repository `github.com/guiofsaints/wslab` (immutable key `github:1485075807`) replaces "create a new private repository named `wslab`"; no second repository is created. Delivery is local-first: the first increment builds the executable local foundation before any GCP project exists, overriding the earlier parallel cloud setup. The GCP project decision above stays selected for the later cloud work and is **not executed** here (ADR-0015 records what was applied).

Ownership is explicit: this is a personal laboratory owned by its maintainer; any later move to an organization or another provider is a separately evidenced migration. Repository/organization identifiers stay in deployment inputs and documentation; the Go import path is the one deliberate binding to the current repository.

The "no automatic deletion" rule targets the study project, main, shared infrastructure, source and retained evidence. It coexists with routine automatic disposal of owned ephemeral preview/staging resources ([ADR-0013](0013-environment-identity-and-lifecycle.md)).

**Implemented and verified locally:** loopback-only `https://localhost:8443` with a project-local mkcert CA whose root key stays in ignored owner storage.
