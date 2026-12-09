# ADR-0015: Cloud study target, topology and authenticated public access

Status: **Applied (RDV2-WS-P07, 2026-12-09)**, amended the same day by [A1](#amendment-a1--rdv2-ws-p07-2026-12-09-password-only-operator-login-and-a-public-keycloak-admin-host), [A2](#amendment-a2--rdv2-ws-p07-2026-12-09-corrections-after-the-independent-review), [A3](#amendment-a3--rdv2-ws-p07-2026-12-09-image-scan-and-published-facts-in-the-candidate-descriptor) and [A4](#amendment-a4--rdv2-ws-p07-2026-12-09-cloud-environment-profile-page-environments-cloud-lifecycle-and-live-model-selection). Selected for the P07 cloud foundation in the [decision record](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/preflight/decision-record.md); the owner authorized every step of the P07 prompt on 2026-12-09 and the foundation was provisioned that day ([cloud evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md)). The gate states are in the [acceptance table](../../delivery/acceptance.md#rdv2-ws-p07-cloud-foundation-gates-p07-a01a29); application rollout, promotion and remote restore remain P08.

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
- Ownership: every RDV2 cloud resource is named `rdv2-*` (buckets `rdv2-791811745515-*`), labelled `study=rdv2`, `owner=rdv2-lab`, and recorded in OpenTofu state plus the ownership ledger. Labels are a check, not proof. Pre-existing resources are inventoried as `pre-existing` and are never adopted, changed or deleted. Project-wide API enablements are additive and are never disabled at disposal, because other consumers of `tmp-site` may use them. The module's own project-level IAM members (the four logging and monitoring roles of the node service account and the Identity-Aware Proxy allowlist member, unused since Amendment A1) are additive, held in state and removed by `destroy-study`; no other project IAM binding is read into state or changed.

### Fixed envelope (unchanged from ADR-0003)

One zonal GKE Standard cluster `rdv2-study`, one node pool with one fixed `e2-standard-8` node (no autoscaling, 50 GiB `pd-balanced` boot disk, surge 0 / unavailable 1), default node pool removed at creation, private nodes, dedicated VPC `rdv2-vpc` and subnet, one Cloud Router + NAT, DNS-based control-plane endpoint with IAM (IP endpoints without authorized public access), GKE Dataplane V2 for NetworkPolicy enforcement, Workload Identity Federation for GKE, system-only Cloud Logging.

### Public edge

- One GKE Gateway (`gke-l7-global-external-managed`), one reserved global IPv4 address and one Certificate Manager certificate map with one Google-managed DNS-authorized certificate for `rdv2.tmp.site` and `*.rdv2.tmp.site` (one-label descendants only).
- DNS: a delegated child zone `rdv2.tmp.site` in Cloud DNS. The only change in the parent zone is the set of `NS` records for `rdv2`, created at the authoritative provider (Vercel DNS) after the owner confirms it. The delegation cut overrides the parent wildcard only below `rdv2`. No nameserver, registrar, apex, mail or unrelated record changes.
- Exact host routes only (HTTPRoute per host); no catch-all route to a privileged backend; unknown hosts get the Gateway's default 404. Port 80 redirects to HTTPS. One Cloud Armor policy (rate-based ban on authentication paths, request-size limit; Amendment A2 lists its rules) attached through `GCPBackendPolicy`.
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
- The shared password is, in effect, control of the study cluster. No role of `rdv2-ops` grants `master`, but an Argo CD administrator can run a workload in a platform namespace, and the master administrator's password has an in-cluster copy there (the Secret that External Secrets writes for Keycloak). The same path reaches every other secret the study's workload identities may read. What it does not reach is the project outside the study: those identities hold read access to named `rdv2-*` secrets and object access under the `backups/main/` prefix of the backups bucket, and nothing else.
- The `master` login page is on the internet behind one unshared random password, the rate limit and the lockout.
- A holder of the shared password can lock the others out (change the `demo` password, remove users). The master administrator and the script restore it. Anyone on the internet who knows the user name can also keep `demo` locked for up to five minutes at a time by failing its login ten times; the edge rate limit slows that down and does not prevent it.
- Changing the password or the group of `demo` does not end what already exists: open Keycloak, Argo CD and Grafana sessions last until they expire or are signed out, and anything an operator created while holding the role (users, clients, Argo CD tokens, Grafana service accounts) stays until it is removed.
- Limits that remain: the study holds synthetic data only; the repository, registry, state and backups stay private. `tmp-site` also hosts non-RDV2 consumers, so this exposure is meant for the test period, not as a standing posture.

**Reversal.** Each part is a Git change followed by `ops/gcp/identity-admin.sh`: `iap.enabled: true` in `platform/gcp-study/components/identity-admin/admin.yaml` (order in runbook step 10); `defaultAction: true` for the required actions and the removal of the `clientRoles` of `rdv2-operators` in the realm file (an existing grant is removed in the console); `USER=demo GROUP=rdv2-viewers` to make the shared account read-only, or deleting the user in the console. After any of these, sign the user's sessions out in the realm console (Users, Sessions) and review what was created under the shared account, because neither is undone by the change itself; the end of the test period should also rotate the three OIDC client secrets and the master administrator's password (runbook, "Secret rotation").

**Verification.** `TestOperatorRealmLogin` and `TestKeycloakAdminRoutesStayOnAdminHost` (`internal/platform/cloud`); the script's read-back (`CHECK=1`) and its password-only login as the created user, exercised against Keycloak 26.8.2 locally and on the study cluster ([evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md)).

## Amendment A2 — RDV2-WS-P07 (2026-12-09): corrections after the independent review

**Context.** The P07 prompt requires an independent review of target ownership and capacity, of internet exposure and access, and of release integrity and lifecycle safety. Three reviewers read the applied foundation on 2026-12-09. Two findings were checked live first: the Temporal UI API refuses requests without a valid operator token (the finding was disproved), and Grafana answered `/metrics` without a login (confirmed and fixed). The [review record](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/review/README.md) lists every finding with its disposition. This amendment records the corrections that change what the decision above describes; it changes no choice the owner made.

**Public edge.**

- The Cloud Armor policy `rdv2-edge` has these rules, in priority order. Paths are matched lower-cased and percent-decoded, by what they contain.

  | Priority | Action | Match |
  | --- | --- | --- |
  | 900 | allow | Token requests (`/auth/realms/…token`) from the cluster's own NAT address |
  | 950 | deny 403 | `/api/webhook` on the Argo CD host |
  | 1000 | rate-based ban: 30 per minute per client address, then 429 for 10 minutes | Login and token requests (`/auth/realms/…login-actions` or `…token`) |
  | 2000 | deny 403 | A declared body above 1 MiB |
  | default | allow | Everything else; routing and authorization are the Gateway's and the tools' |

- The cluster leaves through one reserved regional address (`rdv2-nat-ip`, Cloud NAT with manual allocation). The three tools exchange authorization codes at the public issuer, so their token calls all arrive from that address; counted with everyone else, a few forged callbacks per minute would have banned it and stopped every operator login. Those calls carry a client secret and an authorization code, never a password guess, so rule 900 exempts them from the rate limit. Login pages and token requests from any other address stay limited.
- Argo CD accepts Git webhooks without a secret unless one is configured. None is used (the root application polls), so the endpoint is closed at the edge.
- Every backend logs every request (`sampleRate: 1000000`). The client address in those logs is the load balancer's view; an `X-Forwarded-For` value sent by a client is not trusted by any rule here.
- Grafana serves no internal metrics, public dashboards or snapshots (`GF_METRICS_ENABLED`, `GF_PUBLIC_DASHBOARDS_ENABLED`, `GF_SNAPSHOTS_ENABLED`, `GF_SNAPSHOTS_EXTERNAL_ENABLED` = `false`): each of them is a route that Grafana answers before its login.
- The cluster holds one NodePort Service, `kube-system/default-http-backend`, created by GKE's load balancing add-on. It is not an RDV2 backend, no route names it and the private node has no public address; "no NodePort" above is about RDV2 Services (pinned by `TestPublicBackendsAreTheAccessMatrix`).

**Argo CD and stateful objects.**

- Every project names the namespaces it may own: a destination pattern binds namespaced objects only, so an unnamed `Namespace` entry would let an application of one project create or delete any namespace. Previews are `rdv2-pv-*` and staging is `rdv2-stg-*`, the names `internal/platform/environment` renders.
- The built-in `default` project allows no source and no destination. No RDV2 application uses it.
- Namespaces and persistent volume claims carry `argocd.argoproj.io/sync-options: Prune=false,Delete=false`. Removing a manifest, an application or the root application never deletes data; disposal is an explicit step of `ops/gcp/destroy.sh`.
- Applications follow one Git ref. It was the P07 work branch until the owner integrated P07, and is `main` from the commit that follows that integration (`TestArgoProjectsAndApplications` accepts no mixture).

**Guards.**

- The plan review policy also refuses: an import, an unknown or foreign project, any node pool other than the fixed one, a larger disk, surge nodes, another zone, Autopilot, node auto-provisioning, a grant on an object outside the study, a record outside the delegated zone, mutable registry tags, an active registry cleanup, and any workload identity condition other than the locked one (repository id, owner id, `main`, the two events and the publication workflow).
- `ops/gcp/destroy.sh study` first passes its gates (the reviewed plan, a fresh plan with the identical address set, an empty backups bucket or `EMPTY_BACKUPS=1`), then removes applications, routes, `rdv2-*` namespaces and volumes and waits for the load balancer objects GKE created, and only then runs OpenTofu. A failed listing is a failure, not an empty result; any `rdv2`-named leftover fails the run.
- The admission ledger object is created once, explicitly (`rdv2infra ledger -op init`, which writes the `main` reservation). A missing ledger is an error, a released incarnation is never admitted again, and the slot counts must match the sized worst case of the capacity profile. A queued request exits 75.

**Candidate publication.**

- `publication-ready` means: status `candidate`, the locked repository key, release id `main-<first 12 characters of the revision>`, all five components implemented with images in the locked study registry, and the dispatcher on the worker image at the worker digest. The publish script applies it before it reports success, and `make check-release … PUBLICATION_READY=1` applies it to any descriptor.
- The workflow validates the pushed increment (`make check-conventions`) before the publish job, and builds all four images before the first push. If a push still fails midway, that revision is abandoned: immutable tags cannot be reused, no descriptor names them, and the next `main` revision publishes a complete candidate.

**Residual risks recorded for P08** (also in [risks and decisions](../../delivery/risks-and-decisions.md)): the Temporal UI admits any user of `rdv2-ops` without a group check (write actions are off for everyone); the `rdv2-edge` namespace label lets any labelled namespace attach a route for any host of the zone, so the P08 environment reconciler must own that label; `external-secrets` and `keda` have no NetworkPolicy; the tools' own logs take the client address from `X-Forwarded-For`, which a client can prefix, so the load balancer log is the reference; the BuildKit and SBOM scanner images of the publication workflow are the action's defaults (the vulnerability scanner itself is pinned, amendment A3); the registry cleanup stays a dry run until the first candidate shows that no child of a kept index is listed; `main` on GitHub is not a protected branch (plan limit), so fast-forward only is a convention checked in CI, not enforced by the host.

**Verification.** `TestCheckPlan`, `TestCheckDestroyPlan`, `TestArgoProjectsAndApplications`, `TestStatefulObjectsAreNeverPruned`, `TestPublicBackendsAreTheAccessMatrix`, `TestToolsRefuseAnonymousAccess`, `TestOperatorRealmLogin`, `TestPublishWorkflowMatchesFederation`, `TestSlotsMatchTheSizedWorstCase` (`internal/platform/cloud`), `TestCheckPublication` (`internal/platform/release`); the live read-back after the apply is in the [cloud evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md).

## Amendment A3 — RDV2-WS-P07 (2026-12-09): image scan and published facts in the candidate descriptor

**Context.** The first main-derived candidate (`main-5caf451449a4`, run 48340472439) showed what the publisher did not yet do: it ran no image vulnerability scan, and its descriptor recorded digests only, so the attestations, the platform, the command of each image and the scan were facts a reader had to reconstruct from the registry. P07-A25 asks for traceable provenance and scan evidence, and the prompt asks for a descriptor that carries the run, platform, entrypoints, scan results and provenance.

**Decision.**

- **Scanner.** Grype, pinned as the Go module `github.com/anchore/grype@v0.122.1` and built by the publisher with the toolchain of the repository, so its source is verified against the Go checksum database (the same mechanism as `govulncheck`). The publisher checks the module version recorded in the binary, downloads the database once before anything is pushed and judges all four images against that database. Trivy was not chosen: its releases and GitHub Actions were compromised in March 2026 ([GHSA-69fq-xp46-6x23](https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23)). Artifact Analysis was not chosen either: it needs another API and paid scanning in `tmp-site`, which the owner has not approved.
- **What is scanned.** The published bytes: after the push, every image is pulled by its index digest from the registry and scanned from the local Docker daemon (squashed filesystem, the one that runs).
- **Policy `block-fixable-critical-high-or-known-exploited`.** A finding blocks the publication when a fixed version exists and it is Critical or High, or when it is in the CISA KEV catalog (known exploited) at any severity. Findings without a fix are counted and listed in the run log as residuals; they are reviewed before promotion (P08). A blocked revision is abandoned like a failed push: its tags stay, no descriptor names it, and the fix (usually a base-image bump) goes into the next `main` revision.
- **Read-back.** For each index the publisher requires exactly one `linux/amd64` image and its attestation manifest with an SPDX SBOM and an SLSA provenance predicate, reads the command from the image configuration, and checks in the pulled filesystem the files the components run: `/usr/local/bin/api` and `/usr/local/bin/migrate` (api image), `/usr/local/bin/worker` and `/usr/local/bin/dispatcher` (worker image), the web server and the entry's Nginx.
- **Descriptor.** `rdv2.release/v1alpha1` gains optional sections, required for a published candidate: `build` (workflow, run attempt URL, publication time), `scanner` (tool, database schema and build time, policy), per component `platform`, `command`, `provenance` (the attestation manifest digest) and `scan` (counts by severity, blocking count, digest of the full report), and `migration` (the api image and digest with `/usr/local/bin/migrate`). The format stays `v1alpha1` because the additions are optional for templates and local descriptors.
- **`publication-ready`** additionally requires the publishing workflow and an attempt URL, a UTC publication time, a pinned Grype version, a database built at most 120 hours before the publication, the node platform and the expected command for every component (`release.Commands`), an attestation manifest and a scan with no blocking finding for every image, the dispatcher with the worker's attestation and scan, and the migration on the api digest. The first candidate `main-5caf451449a4` stays a valid record but is not publication-ready under this policy (`TestFirstCandidateLacksObservedFacts`).
- **Rehearsal.** `ops/gcp/rehearse-candidate.sh` runs the same builds, read-back, scan and descriptor checks against a throwaway registry on `localhost` for any commit, so that a blocking finding or a broken image appears before an integration rather than after a push to `main`. It never touches the study registry, and the descriptor it writes is marked as a rehearsal.
- **First findings.** The first rehearsals blocked two images. The web image carried the npm bundled with the Node base image (`tar` 7.5.22 and others) and older Alpine `busybox`, OpenSSL and `zlib` packages; it moves to `node:24.23.0-alpine3.25`, drops npm, corepack and yarn from its runtime stage and runs `apk upgrade`. The entry carried Nginx 1.30.6 (five Critical and one High finding fixed in 1.30.7), and the unprivileged Nginx variant had published no 1.30.7 build; the entry moves to the official `nginx:1.30.8-alpine3.24` image, runs `apk upgrade`, removes the default site and runs as uid 101 (`nginx`), the same user, entrypoint and command as before. The residual findings without a fix (for example `busybox` High findings) are listed in the rehearsal and publication logs.

**Limits.** The provenance is generated by BuildKit and stored next to the image; it is not signed, so it is traceable to the build and the run but not cryptographically verified (GitHub artifact attestations for private repositories need GitHub Enterprise Cloud). A scan reflects the database of its run; a later finding in a published image shows only in a later scan.


## Amendment A4 — RDV2-WS-P07 (2026-12-09): cloud environment profile, page environments, cloud lifecycle and live-model selection

**Context.** Gates P07-A14, A16, A17, A20, A22 and A27 stayed open after the candidate `main-b825505bf6f3` was published: the environment records and render inputs were local templates, the lifecycle engine had no cloud realization of its effects, and the live model was proposed from documentation only. On 2026-12-09 the owner also asked for a simple page live on `main` and an ephemeral environment of a branch change (project chat, 19:51 UTC), and approved enabling the Vertex AI API through IaC to confirm the model (card, 19:49 UTC).

**Decision.**

- **Cloud environment records.** `config/environments/cloud/{main,staging,preview}.yaml` are materialized `gke` records (`rdv2.environment/v1`). The public origin is `https://<id>.rdv2.tmp.site`, the issuer `<origin>/auth/realms/rdv2-<id>`, the MCP protected resource `<origin>/mcp`; discovery is public, while JWKS and Temporal stay private: `https://rdv2-entry.rdv2-<id>.svc.cluster.local:8443` (verified TLS, leaf with that SAN) and the environment's workflow frontend on port 7233. Validation refuses a cloud record whose entry is `localhost` or another environment's host, whose JWKS goes through the public edge or another namespace, whose namespace is only planned, or whose identity is not implemented (six negative fixtures). Local records keep `https://localhost:8443`. Main is bound to the candidate `main-b825505bf6f3`, contract 0.4.0 and schema 8; staging is `stg-b825505bf6f3` and the preview the page-change branch, both with mock models.
- **Deployable render.** `config/deployment/render-inputs/cloud/*.yaml` bind those records to the candidate's four published digests, the study registry, the per-environment PostgreSQL host and the KEDA scaler principal `rdv2_keda_scaler` (`database/provisioning/keda-scaler.sql`: read-only column access to the outbox backlog, five-second statements, two connections). The render covers the workloads; the environment's data and identity servers, its Secret Manager secrets and ExternalSecrets, the entry TLS leaf, its HTTPRoute and its application NetworkPolicies are created by the P08 environment reconciler under the names the records and the render fix.
- **Page environments.** `platform/gcp-study/components/page` serves one static page from the candidate's entry image (uid 101, read-only root, no egress, ingress only from the load balancer ranges, Cloud Armor policy `rdv2-edge`) and returns 404 for every other path, so `/api`, `/mcp` and `/auth` still fail closed. Main runs it as Application `rdv2-main-page` (project `rdv2-main`, host `main.rdv2.tmp.site`). An ephemeral page environment is a preview of a branch (`ops/gcp/page-preview.sh`) or a staging page of a main commit (`ops/gcp/page-lifecycle.sh staging`), in project `rdv2-environments`. Its Application has two sources: the page at the branch or commit, and `platform/gcp-study/environment-limits` at `main`, so the ResourceQuota and LimitRange (the capacity profile's ephemeral envelope) cannot be raised or dropped by the branch.
- **Cloud lifecycle realization.** The P06 engine and its file ledger run on the operator device, which is the single writer (one `flock` per ledger). Admission is the shared ledger `control/admission-ledger.json` in the backups bucket, written only with generation preconditions; a page environment is admitted before anything is created. `Engine.Adopt` takes ownership of an admitted page environment whose Application and namespace carry its id (release `page-<12 hex>`), refusing main, local, owned or unobserved ones. `cloud.EnvEffects` implements the teardown effects against the Kubernetes API with the operator's short-lived token and normal TLS verification: fence (reservation `releasing`, automated sync removed, routes deleted and checked), drain of the page only, replicas 0, a sanitized export written once to `evidence/<id>/i<n>/` in the backups bucket and read back by SHA-256 before anything is deleted, removal of the Application and then the namespace with uid preconditions, a residual check, and the release of the slot after verified cleanup. The tombstone and the event rules of P06 make duplicate, stale and late events no-ops. `Materialize` refuses in P07: application environments are materialized from P08, and events are applied by the operator (`rdv2infra lifecycle`) until the P08 event adapter exists.
- **Live model.** The Vertex AI API (`aiplatform.googleapis.com`) is enabled through the study module and allowed by the plan policy. The selected model is `gemini-3.5-flash-lite` in `us-central1`: the publisher model metadata reported it GA there on 2026-12-09, and Google lists it as the current Flash-Lite generation (list price outside the global endpoint US$ 0.33 and US$ 2.75 per million input and output tokens, read the same day). `gemini-2.5-flash-lite` also answered GA in the metadata, but the Vertex AI model lifecycle lists its retirement on 2026-10-20, so metadata alone does not prove that a model can still be called; the lifecycle page is checked as well. The same requests in `southamerica-east1` returned 404, which does not prove the models are unavailable there but leaves `us-central1` as the confirmed location, so inference data leaves the region. The permission is `roles/aiplatform.user` for the worker identity of an environment whose record selects `vertex`, granted by the P08 reconciler; no grant exists and no inference ran in P07.

**Observed on GKE (A20 probe, 2026-12-09).** After its routes are deleted, a page namespace stays `Terminating` for about 13 minutes while GKE holds the `networking.gke.io/neg-finalizer` of the Service the load balancer used. Removal therefore waits for an object that is already being deleted, a teardown still held at its deadline stops as `teardown_blocked` with the namespace's conditions and keeps its admission slot `releasing`, and the same event resumes it; finalizers are never removed by the engine or by hand. The fence writes the routes once to the evidence before deleting them.

**Limits.** The lifecycle is operator-driven in P07; automatic event handling, the environment's data and identity stack and the application rollout are P08. While `main` lacks `environment-limits`, an ephemeral namespace is created without a quota and the script says so; the admission ledger still bounds the count. A page environment's cost is within the existing node; the Vertex API costs nothing while unused.
