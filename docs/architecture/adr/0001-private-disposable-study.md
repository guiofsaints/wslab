# ADR-0001: Private, disposable study

Status: Selected for study implementation; not yet implemented or verified

## Context

The owner wants a deployable learning environment completed as soon as possible without sacrificing quality. The latest instruction removes any delivery deadline or fixed duration target; completion depends on verified acceptance criteria. The broader [business vision](../../product/business-context.md) remains relevant, but this delivery serves one owner with synthetic data, not production customers.

## Decision

Create a new GCP project displayed as `rdv2`, with a valid globally unique ID, and a private GitHub repository named `rdv2`. Keep application services private. Access the entry proxy through loopback forwarding at `https://localhost:8443`, using a project-specific locally trusted CA. Its root private key remains local. Follow the [study profile](../../platform/gcp-study-profile.md).

Deletion is available after the study, only when the owner explicitly requests it and confirms the exact project ID. Preserve GitHub and local files.

## Alternatives

Public demonstration hosting adds domain, ingress and exposure requirements. Reusing a corporate project expands the blast radius. A local-only demo does not validate GCP deployment.

## Consequences

No customer availability commitment, public demonstration URL or automatic expiry deletion is promised. The owner must authenticate local tooling and install local CA trust.

## Verification

Capture project/repository identity, private Services, loopback bindings, trusted HTTPS and teardown-plan evidence against [acceptance](../../delivery/acceptance.md).

## Revisit

Reconsider public access, organizational ownership and availability before inviting another user or storing real customer data.

## Sources

[mkcert trust and private-key guidance](https://github.com/FiloSottile/mkcert).
