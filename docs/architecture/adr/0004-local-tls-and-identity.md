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

## Amendment A2 — RDV2-WS-P02 (2026-12-06)

**Implemented and locally verified (`local-dev` retained, `local-verify` fresh):** the planned per-environment convention of A1 replaces the single study realm `rdv2` of the original text for local environments.

- **One Keycloak 26.8.2 per environment** with persistent storage in its own database `rdv2_identity` and role `rdv2_keycloak` on that environment's PostgreSQL server, separate from the application database in both directions (guarded idempotent provisioning that also upgrades retained P01 storage; integration test `TestIdentityDatabaseIsolation`).
- **Names:** realm `rdv2-<env>`, public browser client `rdv2-web-<env>`, API audience `rdv2-api-<env>` added to access tokens only by an explicit audience mapper. Issuer `https://localhost:8443/auth/realms/rdv2-<env>`; callback `https://localhost:8443/login/callback`; web origin `https://localhost:8443`; post-logout redirect `https://localhost:8443/`. Realm names are environment scopes, never product tenants.
- **Hostname:** `KC_HOSTNAME=https://localhost:8443/auth` with relative path `/auth`, plain HTTP only on the private network behind the entry, and no dynamic backchannel, so every advertised endpoint (including `token_endpoint` and `jwks_uri`) uses the canonical origin.
- **Entry:** only `/auth/realms/` and `/auth/resources/` reach Keycloak and inherit the complete trust-header policy (entry test covers both). `/auth/realms/master/`, `/auth/admin/`, `/auth` and other `/auth/…` paths return the Go `404` problem; the account console clients are disabled by `make seed`.
- **Verification in Go:** the API fetches the realm JWKS lazily through `https://entry:8443/…/certs` with only the public project CA in its pool and hostname verification on; the expected issuer never derives from that address or from the token. No `jku`/`x5u` is followed. The API does not wait for Keycloak at startup; `make up` does not wait for a realm that only `make seed` creates.
- **Browser:** keycloak-js 26.2.5, Code + PKCE S256, `response_mode=fragment`, tokens in memory only. keycloak-js keeps transient `kc-callback-<state>` entries (state, nonce, PKCE verifier) in `localStorage` until the callback consumes them; that is transaction material, not application token persistence. A reload starts unauthenticated and can sign in again through the Keycloak SSO cookie.
- **Not claimed:** logout ends the SSO session and clears local tokens but does not revoke already issued access tokens (they expire after 300 s). The MCP client, protected-resource metadata and `/.well-known/` remain reserved for P03. Cloud identity remains P07/P08.

## Amendment A3 — RDV2-WS-P03 (2026-12-06)

**Implemented for the local MCP endpoint** (verification state and evidence: [status](../../execution/status.md), [evidence index](../../execution/evidence-index.md)).

- **MCP client per environment:** public client `rdv2-mcp-cli-<env>` in realm `rdv2-<env>`: Authorization Code only, PKCE S256 enforced (`pkce.code.challenge.method`), no secret, no implicit/direct-access/service-account/device/CIBA/token-exchange grant, no web origins, exact redirect `http://127.0.0.1:8765/oauth/callback` (HTTP loopback exception for the callback only; issuer, metadata, token and MCP endpoints stay HTTPS). `offline_access` is detached from it, so it cannot request offline tokens. The redirect port is a bounded study choice; the test client binds `127.0.0.1` only for one authorization and stops on a collision instead of killing a listener.
- **Audience:** a dedicated `oidc-audience-mapper` on the MCP client only adds `https://localhost:8443/mcp` to access tokens. Every environment uses this same resource URL; issuer, keys and client differ, and the API's MCP verifier pins issuer, audience and the environment's MCP client (`azp`), so a token from another environment realm is refused although its `aud` matches. Browser tokens never carry the MCP audience and MCP tokens never carry `rdv2-api-<env>`; both substitutions are tested with real tokens.
- **Scopes:** realm client scopes `contacts:read` and `contacts:read-sensitive` (`include.in.token.scope=true`), attached to the MCP client as **optional** scopes only, never realm defaults, never on the browser client. They bound what the client may do; they grant no business permission. MCP effective actions = current database membership actions ∩ the MCP client allowlist ∩ validated token scopes. A token without `contacts:read` gets `403 insufficient_scope`.
- **Seeding:** `make seed` creates these objects only when absent and otherwise reads them back and fails on incompatible state (it never overwrites a changed client). `SEED_FOREIGN=1` gives the identity-only foreign realm its own `rdv2-mcp-cli-local-foreign` client with the same resource URL for the cross-environment negative.
- **Resource indicators:** the SDK client sends `resource=https://localhost:8443/mcp` in both the authorization and token requests. Keycloak 26.8.2 does not enforce RFC 8707 resource selection (no `invalid_target`); the audience comes from the mapper. This limitation is recorded, not claimed as implemented.
- **Default client scopes:** the MCP client keeps Keycloak's realm default scopes (`basic`, `profile`, `email`, `roles`, `acr`, `web-origins`), so its tokens carry the user's synthetic profile/email claims like browser tokens. Narrowing them is a possible later least-privilege refinement, not a P03 requirement.

## Amendment A4 — RDV2-WS-P04 (2026-12-06): journey actions and the human approval boundary

New tenant actions `followups:request`, `executions:read` and `followups:approve` are granted by membership (the seed applies the `p04-journey` grant set once; later reconciliation never re-adds a revoked grant). The MCP client gains the optional scopes `followups:request` and `executions:read`; there is **no** approval scope or tool. A decision is accepted only from the environment's registered browser client (`rdv2-web-<env>`, `azp`), by a live subject holding `followups:approve`; MCP, service and model identities cannot decide. The requester may approve their own request through the web. Before the effect, the initiator's and approver's current memberships are re-read and intersected with the ceiling recorded at acceptance, so later grants cannot widen it.
