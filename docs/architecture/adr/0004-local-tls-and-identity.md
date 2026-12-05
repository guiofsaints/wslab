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

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Implemented local trust path (P01):** `make bootstrap` creates a project-local CA with `go run filippo.io/mkcert@v1.4.4` under ignored `artifacts/private/ca/` (root key mode 0600, never copied into an image) and a leaf certificate for `localhost`, `127.0.0.1`, `::1`, `rdv2-entry.rdv2.svc.cluster.local` and `entry`. Only the leaf key/certificate is mounted into Nginx. `make trust` installs the public root into the OS/NSS stores of the machine that runs the browser; on Windows with WSL the owner imports `rootCA.pem` into the Windows user's Trusted Root store (see `docs/engineering/local-foundation.md`). Node clients use `NODE_EXTRA_CA_CERTS`; Go tests load the root explicitly. No acceptance step disables verification.

P01 runs one selected environment at the canonical origin; `make up` refuses to reuse port 8443 for a second environment and never terminates a foreign listener.

**Future per-environment identity convention (planned, P02):** one Keycloak realm/client/audience per environment (for example realm `rdv2-<env-id>`), issuer `https://localhost:8443/auth/realms/rdv2-<env-id>` for local access, with internal JWKS resolution through the entry over validated TLS. A token issued for another environment must be rejected. These are environment scopes, not product tenants. `/auth`, `/auth/` and `/.well-known/` are reserved at the entry and return a deliberate `404` problem until P02. Verified in [P01 evidence](../../execution/evidence-index.md).
