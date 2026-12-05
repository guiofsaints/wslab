# ADR-0004: Trusted Localhost TLS and Identity

**Status:** Selected for study implementation; not yet implemented or verified.

## Context

The private study has no domain or public load balancer, but must demonstrate real OIDC and MCP authorization.

## Decision

Use `https://localhost:8443` through loopback-only forwarding. Generate a project-local mkcert CA and an edge certificate with SANs `localhost` and `rdv2-entry.rdv2.svc.cluster.local`. Distribute public CA trust, including `NODE_EXTRA_CA_CERTS` where appropriate. Never upload the root private key.

Fix the issuer as `https://localhost:8443/auth/realms/rdv2`. Resolve JWKS internally through the same edge over validated TLS while preserving that expected issuer. Keycloak uses supported private HTTP backhaul behind edge TLS termination. Follow the [study profile](../../platform/gcp-study-profile.md).

Keycloak authenticates identities. Application policies validate server-side membership, tenant, field and action permissions. One human exercises three synthetic identities. Never bypass TLS, signature, issuer or audience validation.

## Alternatives

Public DNS adds unnecessary exposure. Plain localhost HTTP weakens the selected OAuth interoperability profile.

## Consequences

Browser and client trust setup is required. Internal connection addresses and canonical identity URLs remain distinct.

## Verification

Verify browser login, trusted certificates, internal JWKS retrieval and denial of invalid tokens and unauthorized access through [acceptance](../../delivery/acceptance.md).

## Revisit

Replace local trust before external users or public endpoints are introduced.

## Sources

- [Keycloak hostname configuration](https://www.keycloak.org/server/hostname)
- [mkcert](https://github.com/FiloSottile/mkcert)
