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

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Selected change (owner instruction, P01 prompt):** the existing private personal repository `github.com/guiofsaints/rdv2-lab` (immutable key `github:1485075807`) replaces "create a new private repository named `rdv2`"; no second repository is created. Delivery is local-first: P01 builds the executable local foundation before any GCP project exists, overriding the earlier parallel cloud setup. The GCP project decision above stays selected for later prompts (P07/P08) and is **not executed**.

Ownership is explicit: this is a personal laboratory owned by Gui; an eventual move to an RD Station organization/provider is a later, separately evidenced migration. Repository/organization identifiers stay in deployment inputs and documentation; the Go import path is the one deliberate binding to the current repository.

The "no automatic deletion" rule targets the study project, main, shared infrastructure, source and retained evidence. It coexists with routine automatic disposal of owned ephemeral preview/staging resources ([ADR-0013](0013-environment-identity-and-lifecycle.md)).

**Implemented and verified locally (P01):** loopback-only `https://localhost:8443` with a project-local mkcert CA whose root key stays in ignored owner storage. See [P01 evidence](../../execution/evidence-index.md).
