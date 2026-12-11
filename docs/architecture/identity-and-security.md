# Identity, Authorization, and Study Security

## Two separate identity systems

Keycloak authenticates product users and registered application clients. GCP IAM/workload identity authenticates operators, CI, and workloads to cloud resources. Product roles never grant GCP administration.

Use one Keycloak realm, `wslab`, for the study. Do not create a realm or infrastructure stack per tenant. Store product tenant membership and resource policy in the application database.

> **Implemented, superseding the single `wslab` realm:** one Keycloak per *environment* (not per tenant) with realm `wslab-<env>`, browser client `wslab-web-<env>`, API audience `wslab-api-<env>` and issuer `https://localhost:8443/auth/realms/wslab-<env>`; its storage is a separate `wslab_identity` database owned by `wslab_keycloak`. Product tenancy lives in `wslab_tenancy` (memberships, actions, record scope) in the application database. The tables below keep the original study values for reference; the per-environment values and the decided error semantics are in [ADR-0004 A2](adr/0004-local-tls-and-identity.md) and [ADR-0005 A2](adr/0005-shared-api-mcp-contracts.md). `wslab-mcp-cli` and MCP metadata remain P03; cloud values remain P07/P08.

**Login presentation.** Every Keycloak (each environment's, local and cloud, and the platform `sso` Keycloak) starts with `KC_SPI_THEME__DEFAULT=wslab` and mounts [`platform/identity/themes/wslab`](../../platform/identity/themes/wslab) at `/opt/keycloak/themes/wslab`. The theme changes only presentation: its `login` type keeps the stock `keycloak.v2` templates and adds a stylesheet with the web app's neutral tokens; `account`, `admin`, `email` and `welcome` only inherit the stock themes, because the server default is resolved for every theme type and a missing type fails (observed with Keycloak 26.8.2). Realm settings, flows, clients and form fields are unchanged; a realm that sets its own `loginTheme` overrides the default. The platform copy (`platform/gcp-study/components/identity/theme.yaml`) is kept equal to the source by `internal/platform/cloud` tests; Keycloak caches themes, so a theme change takes effect when the pod restarts.

## Exact URL and TLS contract

| Value | Study configuration |
| --- | --- |
| Browser origin | `https://localhost:8443` |
| Issuer | `https://localhost:8443/auth/realms/wslab` |
| API audience | `wslab-api` |
| MCP resource/audience | `https://localhost:8443/mcp` (the environment origin + `/mcp` in every environment, [ADR-0005 A6](adr/0005-shared-api-mcp-contracts.md)) |
| Internal entry | `https://wslab-entry.wslab.svc.cluster.local:8443` |
| Internal JWKS connection URL | Internal entry + `/auth/realms/wslab/protocol/openid-connect/certs` |

An internal connection address does not change the expected issuer or audience. Configure the JWT verifier with the exact canonical issuer, correct resource audience, approved algorithms, expiry/not-before validation, and a trusted JWKS source. Do not dynamically fetch a key URL supplied by the token.

Use a project-specific local CA, for example through mkcert. Generate a leaf certificate including the public loopback names and the internal entry-service name. Trust the CA in the owner's browser, Go TLS clients that use the internal endpoint, and the actual MCP test clients. Augment the Go client's trusted root pool while retaining hostname and certificate verification. Configure Node CA trust only when a Node client contacts this HTTPS endpoint; the Next presentation server is not an OIDC backchannel in the selected browser flow. Keep the root private key local and ignored. Do not use Go's insecure TLS-verification option, `NODE_TLS_REJECT_UNAUTHORIZED=0`, insecure curl flags, or browser warning bypasses as acceptance evidence.

Mount only the leaf private key/certificate at the entry proxy. The CA certificate is public trust material and can be mounted into trusted clients. In Compose, provide the same internal service DNS alias or an explicit profile-specific trusted JWKS connection URL; the issuer remains unchanged.

Keycloak may receive private HTTP from the TLS-terminating entry proxy. Configure its fixed full hostname, `/auth` relative path, and proxy headers deliberately. The proxy overwrites forwarded headers. Verify the actual discovery URLs produced by the pinned Keycloak version, including any well-known metadata routes the MCP client uses.

The Nginx sidecar in the web pod owns the TLS entry configuration in `platform/entry/`; the Node container runs Next separately. Route `/.well-known/oauth-protected-resource/mcp` to the Go API and `/auth/realms/wslab/.well-known/openid-configuration` to Keycloak before the Next catch-all. Preserve the `/api`, `/mcp`, `/auth`, `/health/live`, `/health/ready` and `/version` destinations in the study profile. Advertise the exact protected-resource metadata URL in the MCP authentication challenge. Add the OAuth authorization-server discovery alias needed by the pinned client and verify its issuer/PKCE metadata through the TLS edge. Metadata endpoints must return JSON, never the application's HTML shell.

Local Compose and the GCP tunnel intentionally use the same canonical port. `make access` must select the profile explicitly, detect a port collision and stop only a known owned listener when switching. Verify `/version` and the deployment/environment identity so a successful local request cannot be misreported as GCP evidence.

The MCP authorization specification requires HTTPS authorization-server endpoints. The localhost redirect exception does not make an HTTP issuer generally conformant. This is why the study uses trusted local TLS without buying a public domain.

## Registered clients

| Client | Flow and limits |
| --- | --- |
| `wslab-web` | Public browser client, Authorization Code + PKCE S256, exact redirect/origin, API audience |
| `wslab-mcp-cli` | Pre-registered public MCP test client, Authorization Code + PKCE S256, exact loopback redirect, MCP resource audience. **Implemented** as `wslab-mcp-cli-<env>` per environment realm with redirect `http://127.0.0.1:8765/oauth/callback`, a dedicated audience mapper for `https://localhost:8443/mcp`, optional client scopes `contacts:read` / `contacts:read-sensitive`, no offline access ([ADR-0004 A3](adr/0004-local-tls-and-identity.md)) |
| Bootstrap administration | Temporary/private administrative access for realm/client/seed creation; not available to the product agent |

Disable password-grant shortcuts for the application flows. Do not use wildcard redirect URIs or dynamic client registration as a shortcut. Wrap the official `keycloak-js` adapter behind a small browser-auth interface in a Next Client Component boundary. Initialize it once and verify callback, refresh, logout and reload behavior with the actual App Router. Store browser access/refresh tokens in memory; do not place them in localStorage, application logs, URLs or model context. A page reload may require re-authentication.

**Browser session lifecycle.** `apps/web/app/auth/session.ts` wraps keycloak-js 26.2.5; `apps/web/app/auth/lifecycle.ts` gives every adapter instance an explicit lifetime:

- *Logout* first ends the local session (identity, private data and new protected calls) and then sends an RP-initiated logout as a **POST** (`logoutMethod: "POST"`): `id_token_hint`, `client_id` and `post_logout_redirect_uri` travel in the form body, never in a URL that the entry's access or error logs, browser history or proxies could record. The retiring adapter keeps its tokens only until it has prepared and submitted that request; they are removed afterwards and on failure. If the page survives (for example a `204` answer or an aborted request), the temporary form and its field values are removed. A resolved adapter promise means the request was submitted, not that Keycloak ended the SSO session.
- *Retirement* (logout, failed refresh, API `401`, environment replacement) changes the authentication epoch, neutralizes the instance's callbacks and removes its tokens. Because keycloak-js installs refreshed tokens on the instance before `updateToken()` resolves, a refresh or initialization that completes after retirement is scrubbed again when it settles; it can never install an identity on, or end, a newer instance. A later sign-in uses a fresh adapter.
- *Profile and contact requests* are sequenced separately: `/api/v1/me` is discarded only when the session ends; contact reads have their own sequence (a newer read, a tenant change, an edit or unmounting drops an older response). Reads wait until the profile has loaded so the tenant selector can appear; the browser only renders what Go returns.
- Already issued access tokens are **not** revoked by logout; they stay valid until they expire (300 s).

Next serves the shell and client UI. The skeleton has no Auth.js/BFF session layer, authenticated SSR or Server Actions. Browser calls target the same-origin Go API with the correct bearer token. Go is the sole authority for tenant/resource authorization, use cases and application data; UI visibility is not an access control. Do not cache authenticated API responses or rendered private data across users or tenants. Keep the exact browser redirect outside any conflicting reserved entry route.

The MCP client receives no `followups:approve` scope. Human approval is a web-client operation with a live authenticated user, checked permission, immutable proposal revision and a persisted decision record. This demonstrates a permission boundary; it is not a biometric proof of human presence or a production-grade step-up authorization design.

## Tenant, action, record, and field examples

Seed three synthetic identities controlled by the same owner:

- Tenant A operator: can read assigned/all allowed contacts, request follow-ups, inspect executions and approve.
- Tenant A viewer: can read only assigned contacts, cannot request/approve, and cannot read sensitive contact fields.
- Tenant B operator: has no access to Tenant A resources.

Use `assigned_subject_id` or an equally explicit field for the example record policy. Store membership status and allowed actions on the server. A tenant selector chooses among validated memberships; it does not grant access. The viewer must not receive execution details containing information beyond its permissions.

Required tests include wrong signature, expired token, wrong issuer, wrong audience, missing action, unassigned record, hidden sensitive field, foreign tenant, and tenant-context reuse across pooled database connections.

Synthetic fixture identities: the three identities above exist as `tenant-a-operator` (`all`, `contacts:read` + `contacts:read-sensitive`), `tenant-a-viewer` (`assigned`, `contacts:read`) and `tenant-b-operator`, plus `multi-tenant-operator` (`contacts:read` in tenant A, `contacts:read` + `contacts:read-sensitive` in tenant B) for the tenant selector, bound to their real Keycloak subject IDs by `make seed`; the fixture memberships (`database/seeds/p02-fixtures.json`) also grant the follow-up, execution, approval and usage actions (`followups:request`, `executions:read`, `followups:approve`, `usage:read`) where the journey needs them. The listed token and isolation tests are implemented in `internal/platform/identity`, `capabilities/customer-service/application`, `apps/api/internal/httpapi`, `tests/integration` and `tests/e2e`.

## Durable delegation

Persist the initiating subject, tenant, delegated action upper bound, execution, and agent version. Obtain current credentials inside activities. Re-check membership and resource authority after a wait and before committing effects. A later grant does not expand an existing delegation automatically; revocation prevents the pending effect.

Never place bearer/refresh tokens, provider keys or full documents in workflow inputs, signals, logs or traces. The model cannot approve its proposal, mint authorization context, access arbitrary URLs or execute shell commands.

### Delegated authority of the durable journey

The delegation recorded at acceptance holds the requester's actions and record scope (`delegated_actions`, `delegated_record_scope`). The preparation contact read uses that delegation intersected with the agent's tool allowlist, and its record scope can only narrow the current one. Before the effect, the initiator's and approver's current memberships are re-read and intersected with the recorded ceiling; a revocation blocks the effect (`authority_revoked`). Decisions are accepted only from the browser client `wslab-web-<env>` by a subject holding `followups:approve`; MCP has no decision tool or scope. See [ADR-0004 A4](adr/0004-local-tls-and-identity.md).

## Infrastructure controls proportional to the study

Use private nodes and private application services, workload identity, scoped Secret Manager access, a read-only Git deploy key for Argo CD, bounded resource requests/limits, non-root application images, and basic network policies. Validate required metadata/DNS/egress paths after enforcing policy.

Keycloak administration, Grafana and Argo retain their own authentication with non-default credentials. For the study-only Temporal UI, authenticated owner-only Kubernetes forwarding may be the access boundary; record that exception explicitly rather than claiming application SSO exists. No admin console is exposed through a public service. Production access/SSO is a separate hardening task.

> **Superseded for the cloud study (2026-12-09, owner instruction; [ADR-0015](adr/0015-cloud-study-target-topology-and-public-access.md) with amendments A1 and A2):** the paragraph above describes the earlier private-only plan and still holds for the local profile. In the cloud study Argo CD, Grafana, the Temporal UI and the Keycloak admin console are public HTTPS hosts under `wslab.tmp.site`; the first three sign operators in through the platform realm `wslab-ops` with user name and password, and the admin host uses Keycloak's own login. The ADR records what each role may do, the shared test account the owner chose, the risk accepted with it and the edge rules that remain.

Do not run untrusted customer code. Do not enable privileged eBPF instrumentation merely to obtain traces. Explicit SDK instrumentation is sufficient.

Local CLI bootstrap may use the owner's existing authenticated access. Runtime identities are narrower. Product approval, cloud apply authority and post-study project deletion remain separate permissions.

## Sources

- [Keycloak hostname and TLS termination](https://www.keycloak.org/server/hostname)
- [Keycloak reverse proxy](https://www.keycloak.org/server/reverseproxy)
- [Keycloak JavaScript adapter, PKCE and token storage](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Next.js server and client boundaries](https://nextjs.org/docs/app/getting-started/server-and-client-components)
- [MCP authorization security](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)
- [mkcert](https://github.com/FiloSottile/mkcert)
- [MCP security guidance](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices)
