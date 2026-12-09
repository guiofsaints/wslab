# ADR-0015: Cloud study target, topology and authenticated public access

Status: **Applied (RDV2-WS-P07, 2026-12-09)**, amended the same day by [A1](#amendment-a1--rdv2-ws-p07-2026-12-09-password-only-operator-login-and-a-public-keycloak-admin-host). Selected for the P07 cloud foundation in the [decision record](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/preflight/decision-record.md); the owner authorized every step of the P07 prompt on 2026-12-09 and the foundation was provisioned that day ([cloud evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md)). The gate states are in the [acceptance table](../../delivery/acceptance.md#rdv2-ws-p07-cloud-foundation-gates-p07-a01a29); application rollout, promotion and remote restore remain P08.

## Context

The owner's instruction of 2026-12-08 (recorded verbatim in the RDV2-WS-P07 prompt, §2.1) supersedes four earlier study decisions for the cloud phase:

| Earlier decision | Superseded by (owner instruction, 2026-12-08) |
| --- | --- |
| Create a new GCP project `rdv2` ([ADR-0001](0001-private-disposable-study.md), [study profile](../../platform/gcp-study-profile.md)) | Use the existing project `tmp-site`, number `791811745515`; do not create a project |
| Private-only cloud ingress, loopback port-forward, no public DNS or certificate ([ADR-0003](0003-gcp-runtime-and-managed-boundary.md), [ADR-0004](0004-local-tls-and-identity.md)) | The application and every human-facing tool UI are internet-reachable over publicly trusted HTTPS, with real login and role-based authorization |
| Localhost-only cloud issuer `https://localhost:8443/auth/realms/rdv2` | Canonical public origin per environment under the owner's domain `tmp.site` |
| Owner may delete the study project ([ADR-0012](0012-iac-lifecycle-and-portability.md)) | `tmp-site` is pre-existing and never disposable as a project; only recorded RDV2-owned resources may be removed, after a later explicit owner request |

The repository remains private. Public demonstration does not make source, registry, state, backups or secrets public. The local profile (`https://localhost:8443`, mkcert CA, per-environment Compose) is unchanged.

Preflight facts (2026-12-09, read-only, [preflight record](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/preflight/SUMMARY.md)): the project has no compute, network, cluster, bucket, registry or workload-identity resource; organization policies skip default-network creation and forbid service-account key creation; `E2_CPUS` quota in `southamerica-east1` is 24; the authoritative DNS of `tmp.site` is Vercel DNS (not Namecheap), with a wildcard `*.tmp.site` record; its billing account was closed at preflight time (blocker).

## Decision

### Target and ownership

- Target lock: project ID `tmp-site` **and** number `791811745515`, operator `super@platform.rocks`, repository `github:1485075807`, region `southamerica-east1`, zone `southamerica-east1-a`. Every command and module checks both project identifiers; CLI defaults are never trusted.
- Ownership: every RDV2 cloud resource is named `rdv2-*` (buckets `rdv2-791811745515-*`), labelled `study=rdv2`, `owner=rdv2-lab`, and recorded in OpenTofu state plus the ownership ledger. Labels are a check, not proof. Pre-existing resources are inventoried as `pre-existing` and are never adopted, changed or deleted. Project-wide API enablements and IAM grants are additive, recorded separately, and are not reverted automatically at disposal.

### Fixed envelope (unchanged from ADR-0003)

One zonal GKE Standard cluster `rdv2-study`, one node pool with one fixed `e2-standard-8` node (no autoscaling, 50 GiB `pd-balanced` boot disk, surge 0 / unavailable 1), default node pool removed at creation, private nodes, dedicated VPC `rdv2-vpc` and subnet, one Cloud Router + NAT, DNS-based control-plane endpoint with IAM (IP endpoints without authorized public access), GKE Dataplane V2 for NetworkPolicy enforcement, Workload Identity Federation for GKE, system-only Cloud Logging.

### Public edge

- One GKE Gateway (`gke-l7-global-external-managed`), one reserved global IPv4 address and one Certificate Manager certificate map with one Google-managed DNS-authorized certificate for `rdv2.tmp.site` and `*.rdv2.tmp.site` (one-label descendants only).
- DNS: a delegated child zone `rdv2.tmp.site` in Cloud DNS. The only change in the parent zone is the set of `NS` records for `rdv2`, created at the authoritative provider (Vercel DNS) after the owner confirms it. The delegation cut overrides the parent wildcard only below `rdv2`. No nameserver, registrar, apex, mail or unrelated record changes.
- Exact host routes only (HTTPRoute per host); no catch-all route to a privileged backend; unknown hosts get the Gateway's default 404. Port 80 redirects to HTTPS. One Cloud Armor policy (rate-based ban on authentication paths, request-size limit) attached through `GCPBackendPolicy`.
- Backends are ClusterIP Services reached through container-native NEGs; no NodePort, LoadBalancer Service or public node address. PostgreSQL, Temporal gRPC, OTLP, Prometheus/Loki/Tempo APIs, webhooks, kubelet and the Kubernetes API are never routed.

### Identity for humans

- **Platform identity provider:** one platform Keycloak 26.8.2 (`rdv2-platform` namespace, own PostgreSQL 18.7) serving the operator realm `rdv2-ops` at `sso.rdv2.tmp.site` (groups `rdv2-operators` and `rdv2-viewers`, MFA required for operators, registration disabled, brute-force detection on). Amendment A1 replaces the MFA requirement with user name and password. Product environments keep their own per-environment Keycloak and realm `rdv2-<env-id>` ([ADR-0004](0004-local-tls-and-identity.md) A2); a product login never grants platform authority.
- **Argo CD** (`argocd.rdv2.tmp.site`): native OIDC to `rdv2-ops`; `rdv2-viewers` → `role:readonly` (no sync, delete, exec or secret access), `rdv2-operators` → admin; the local `admin` account is disabled once OIDC is verified.
- **Grafana** (`grafana.rdv2.tmp.site`): generic OAuth to `rdv2-ops`, anonymous access and sign-up disabled, role mapping viewers → `Viewer` (no Explore), operators → `Admin`.
- **Temporal Web UI** (`temporal.rdv2.tmp.site`, the `main` engine): native OIDC to `rdv2-ops` with write actions disabled (`TEMPORAL_DISABLE_WRITE_ACTIONS`); the UI's backend identity reaches only the main engine frontend; raw gRPC is never exposed.
- **Keycloak admin** (`keycloak-admin.rdv2.tmp.site`; Amendment A1 removes Identity-Aware Proxy from this host and adds the operators' realm console): routes only `/auth/admin` and `/auth/realms/master` of the platform Keycloak, behind Identity-Aware Proxy with an explicit Google identity allowlist, in addition to Keycloak's own admin login. IAP uses the Google-managed OAuth client, which admits identities of the project's organization only and needs no client ID or secret; a custom OAuth client is required only to admit outside identities. The `master` realm frontend URL is the admin host (`ops/gcp/identity-admin.sh`), so the console, its login and the `master` issuer all sit behind IAP and nothing of `master` is served on the SSO host. Every other host denies admin and `master` realm paths at the Gateway (path match) and at Keycloak (hostname-admin).
- **Operator clients:** `argocd`, `grafana` and `temporal-ui` are confidential clients with exact redirect URIs. `argocd` and `grafana` enforce PKCE S256 in the realm (Argo CD through `enablePKCEAuthentication`, Grafana through `use_pkce`). Temporal UI 2.59 has no PKCE support in its server-side code flow, so `temporal-ui` relies on its client secret, `state` and `nonce`; enforce PKCE there once the pinned UI can send a challenge.
- Product environment hosts (`main.rdv2.tmp.site`, `<preview-id>.rdv2.tmp.site`, `<staging-id>.rdv2.tmp.site`) route to the environment's entry Service only when the environment is admitted and realized (P08); until then they are not routed (404).

### Data and tool topology

Keep the verified per-environment isolation of P02/P04 instead of consolidating databases: each realized environment has its own PostgreSQL 18.7 (`rdv2_app`, `rdv2_identity`), its own PostgreSQL 16.16 (`temporal`, `temporal_visibility`), its own Keycloak and its own Temporal 1.32.2 engine. Temporal supports PostgreSQL 16 for the engine; no major is changed. Shared, platform-scoped services: Argo CD, External Secrets Operator, KEDA, the platform Keycloak with its own PostgreSQL, and one shared LGTM bundle (telemetry labelled by environment; the Grafana boundary is study-wide and documented).

Storage envelope (all `pd-balanced`, `ReadWriteOnce`), within the original aggregate allowance of 40 GiB (PostgreSQL 20 + LGTM 10 + restore 10):

| Volume | Size |
| --- | --- |
| main PostgreSQL 18 / 16 | 5 GiB + 3 GiB |
| each admitted ephemeral environment (at most one preview and one staging) PostgreSQL 18 / 16 | 2 GiB + 2 GiB |
| platform PostgreSQL 18 (operator realm) | 1 GiB |
| LGTM | 10 GiB |
| one temporary restore target (serialized) | ≤ 10 GiB |
| **Maximum aggregate** | **27 GiB steady (main + two ephemeral + platform + LGTM); 37 GiB during one restore drill** |

### Admission and lifecycle (cloud values)

- At most **one preview and one staging** environment at a time next to the permanent `main` reservation; further requests queue (exit 75). Main never expires and its reservation is not reclaimable. CPU/memory requests are admitted against the [capacity profile](../../../config/cloud/gcp-study-capacity.yaml) (requests ≤ 85 % CPU and ≤ 80 % memory of the observed allocatable in the worst simultaneous scenario).
- Cloud preview TTL 48h after last update + 12h grace; staging TTL 24h + 6h grace; retained evidence ≥ 2160h outside the cluster (GCS). Shorter than the local defaults to bound standing cost; values are recorded in the environment state.
- One restore drill at a time, reserved through the same ledger.

### Live inference

No paid inference in P07. The P08 live path keeps the single study-wide permit and durable budgets of [ADR-0011](0011-bounded-maestro-and-trust.md); only `main` gets the Vertex AI user grant, scoped to its workload identity.

## Alternatives

- **Shared PostgreSQL servers per major for all environments:** fewer pods and volumes, but requires replacing the fixed cluster-global roles with per-environment roles and new isolation tests; Temporal namespaces alone are not authorization. Rejected for P07: the per-environment layout is already verified and fits the envelope with one preview and one staging slot.
- **IAP for every tool:** one uniform access layer, but tools would then rely on header identity (Argo has no supported header login) and demo users would need Google accounts. Kept only where native authorization is insufficient (Keycloak admin).
- **GKE Ingress instead of Gateway:** also supported, but Gateway gives per-host routes, `GCPBackendPolicy` for IAP/Cloud Armor and certificate maps in one model. Only one is used.
- **Exact records at Vercel instead of a delegated zone:** avoids Cloud DNS but needs a Vercel write per preview and splits the DNS reconciler. Rejected unless the owner prefers it.

## Consequences

- Standing cost rises from the private profile by the load balancer forwarding rule, Cloud Armor and DNS (see the [estimate](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/preflight/cost-estimate.md)).
- Internet exposure of login pages invites credential attacks: MFA for operators, Cloud Armor rate limits and Keycloak brute-force detection are mandatory, and routes stay unrouted until their auth checks pass. Amendment A1 drops MFA by owner decision and records the accepted risk; the rate limit and the lockout stay.
- Two ephemeral slots (one preview, one staging) bound P08 demonstrations; a second concurrent preview queues.
- `tmp-site` hosts other non-RDV2 consumers of APIs and billing; disposal is resource-scoped.

## Verification

P07 gates P07-A01..A29 ([acceptance](../../delivery/acceptance.md)); actual application realization, promotion and remote restore remain P08.

## Sources

[GKE Gateway](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/deploying-gateways), [Certificate Manager DNS authorization](https://docs.cloud.google.com/certificate-manager/docs/deploy-google-managed-dns-auth), [GKE network isolation](https://docs.cloud.google.com/kubernetes-engine/docs/how-to/latest/network-isolation), [Workload Identity Federation for GKE](https://docs.cloud.google.com/kubernetes-engine/docs/concepts/workload-identity), [Keycloak reverse proxy](https://www.keycloak.org/server/reverseproxy), [Keycloak hostname v2](https://www.keycloak.org/server/hostname), [Temporal Web UI environment variables](https://docs.temporal.io/references/web-ui-environment-variables), [Grafana Keycloak OAuth](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/keycloak/), [Argo CD RBAC](https://argo-cd.readthedocs.io/en/stable/operator-manual/rbac/).

## Amendment A1 — RDV2-WS-P07 (2026-12-09): password-only operator login and a public Keycloak admin host

**Context.** With the foundation applied and the four tool UIs verified, the owner decided on 2026-12-09 to hand the tool URLs, one user name and one password to people who will test the study: "quero que tire qualquer MFA ou trava, quero deixar apenas autenticação simples". Asked what that shared account may reach, the owner chose operator access to the three tools and the Keycloak admin host without the Google sign-in, against the recommendation of a read-only account. The testers have no Google identity in the project's organization, and neither a second factor nor a forced first-login step can be shared by message. This amends "Identity for humans" and the second consequence above; the rest of the decision is unchanged.

**Decision.**

1. **Login to `rdv2-ops` is user name and password.** No required action is a realm default, so a new user is not sent through TOTP setup or a password change, and `ops/gcp/identity-admin.sh USER=<name> GROUP=<group>` removes a pending required action and an existing second factor from a user. A user may still add a second factor in the account console.
2. **Shared test account.** `demo` is a member of `rdv2-operators`, created by that script from a password file generated on the operator device. The password is in no Git file and no Secret Manager secret; the owner distributes it. Rotation is the same command with a new file.
3. **Operators administer the operator realm.** `rdv2-operators` carries `realm-management/realm-admin`, so an operator uses the realm's own console at `https://keycloak-admin.rdv2.tmp.site/auth/admin/rdv2-ops/console/` and signs in on the SSO host like for any other tool. No user of `rdv2-ops` holds a role in `master`.
4. **The admin host has no Identity-Aware Proxy.** It still routes only `/auth/admin/`, `/auth/realms/master/` and `/auth/resources/`, and every other host still denies admin and `master` paths. The `master` console is reachable there with Keycloak's own login by the master administrator only, whose random 40-character password stays in Secret Manager and is not shared. The IAP allowlist binding and the reserved OAuth secret container stay in the IaC, unused, so that enabling IAP again is one manifest line.
5. **What stays as the guard against guessing.** The Cloud Armor rate limit on login and token requests (30 per minute per client address, then a 10-minute ban); temporary lockout after 10 consecutive failures (60-second steps, at most 5 minutes, never permanent) on `rdv2-ops` and now also on `master`; a 14-character minimum password length; no self-registration and no password reset by mail; the Argo CD local `admin` stays disabled; `rdv2-viewers` stays read-only.

**Risk accepted by the owner.**

- Whoever obtains the shared password is an operator: Argo CD `role:admin` can change what the cluster runs, which reaches the study's workload identities and in-cluster secrets; Grafana `Admin` can add data sources; the realm administrator can create users, change groups and read the OIDC client secrets of the three tools. It is a single factor sent by message, and every action is recorded as `demo`, not as a person.
- The `master` login page is on the internet behind one unshared random password, the rate limit and the lockout.
- A holder of the shared password can lock the others out (change the `demo` password, remove users). The master administrator and the script restore it.
- Limits that remain: nothing in `rdv2-ops` grants `master`; the study holds synthetic data only; the repository, registry, state and backups stay private. `tmp-site` also hosts non-RDV2 consumers, so this exposure is meant for the test period, not as a standing posture.

**Reversal.** Each part is a Git change followed by `ops/gcp/identity-admin.sh`: `iap.enabled: true` in `platform/gcp-study/components/identity-admin/admin.yaml` (order in runbook step 10); `defaultAction: true` for the required actions and the removal of the `clientRoles` of `rdv2-operators` in the realm file (an existing grant is removed in the console); `USER=demo GROUP=rdv2-viewers` to make the shared account read-only, or deleting the user in the console.

**Verification.** `TestOperatorRealmLogin` and `TestKeycloakAdminRoutesStayOnAdminHost` (`internal/platform/cloud`); the script's read-back (`CHECK=1`) and its password-only login as the created user, exercised against Keycloak 26.8.2 locally and on the study cluster ([evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md)).
