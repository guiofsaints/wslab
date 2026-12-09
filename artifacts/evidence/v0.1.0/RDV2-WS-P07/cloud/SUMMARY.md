# RDV2-WS-P07 — cloud foundation apply and platform sync (2026-12-09)

Scope: actual GCP changes in the existing project `tmp-site` (`791811745515`) and the GitOps platform sync on the study cluster. Executed on the owner's device (C3P0, Git Bash, account `super@platform.rocks`) through a Remote Control session; every command passed through the target guard (account, project ID **and** number). Raw logs, plans, state listings, kubeconfig and the deploy key's private half stay on the device under `artifacts/private/gcp/` of the worktree `C:\Workspace\RDV2\p07\rdv2-lab-p07` (never committed). Times are UTC. This file records observed results; it is cloud evidence, separate from the offline tests.

## Tools (owner-approved install, checksums verified)

OpenTofu 1.13.11 (`69c12bbd…182f0`), Helm 4.3.3 (`ba71dfd7…b8d18`), Go 1.26.12 (`9c7ccefa…7fcf4`, `GOTOOLCHAIN=local`), jq 1.8.2 (`a6fc67fe…0c627`), `gke-gcloud-auth-plugin` (gcloud component). Provider `hashicorp/google` 8.12.0, signed (key `0C0AF313E5FD9F80`); its hashes are committed in `infra/gcp/study/.terraform.lock.hcl`.

## Sequence and results

| Time | Step | Source | Result |
| --- | --- | --- | --- |
| 03:15 | Before-inventory (`ops/gcp/inventory.sh`) | `3619820` | Every managed type empty; IAM and container APIs disabled (no resources possible). No listing error. |
| 03:16 | State bucket (`infra/bootstrap/bootstrap.sh`) | `3619820` | Enabled `cloudresourcemanager.googleapis.com`; created `gs://rdv2-791811745515-tfstate` (`SOUTHAMERICA-EAST1`, UBLA, public access prevention enforced, versioning, owner-token label). |
| 03:18 | Plan | `3619820` | `plan actions: map[create:72]`, `check-plan policy: ok`. Windows CRLF made the guard refuse the project number before any mutation; fixed in `9dd5776`. |
| 06:12 | Apply 1 | `9dd5776` | Re-plan identical (72 creates, empty address diff). 49 created, 23 failed: Cloud Armor rejected `deny(413)`; IAM API not yet propagated (`SERVICE_DISABLED`); GKE workload identity pool absent before the cluster. Stopped without retry. |
| 06:2x | Apply 2 | `834ceba` | Plan `create:23 no-op:49`, policy ok, addresses exactly the 23 missing; `Apply complete! Resources: 23 added, 0 changed, 0 destroyed.` |
| 06:2x | Second plan (`infra.sh verify`) | `834ceba` | `second plan: no changes`; state holds 72 resources plus the project data source. |
| 06:3x | Secret values (`ops/gcp/secrets-init.sh`) | `834ceba` | First version for 11 secrets; `rdv2-platform-iap-oauth` intentionally empty (IAP client pending). No value printed. |
| 06:3x | Control plane (`ops/gcp/cluster-bootstrap.sh`) | `834ceba` | One node Ready (`e2-standard-8`, GKE `1.36.4-gke.2377003`); read-only deploy key id `172610649`, title `rdv2-study-argocd-545ab56a`, `SHA256:3YnsJUiNf5pqokp4h3X4gIpyMqCR3CyBi3eXd1cccGk`; Argo CD chart 10.20.6 deployed; projects and root Application applied. |
| 06:37–07:04 | Platform sync | `bd990d3`, `f8d1c41`, `33a55ac` | Fixes in Git only (ESO ClusterPushSecret flag, KEDA project for its `kube-system` binding, NodeLocal DNSCache egress, `rdv2-main` quota kinds, probe health, provisioning Job credentials). No object was hand-edited; one stuck sync operation was cleared so auto-sync could start on the fixed revision. |

## Observed foundation (outputs)

Cluster `rdv2-study` (`southamerica-east1-a`, DNS endpoint `gke-c4dae6dae6204e2da7c4c73601d58c1f6361-791811745515.southamerica-east1-a.gke.goog`); edge address `34.8.40.144`; registry `southamerica-east1-docker.pkg.dev/tmp-site/rdv2`; backups `rdv2-791811745515-backups`; certificate map `rdv2-edge`; security policy `rdv2-edge`; SSL policy `rdv2-edge-tls`; GitHub provider `projects/791811745515/locations/global/workloadIdentityPools/rdv2-github/providers/rdv2-lab`; child zone name servers `ns-cloud-d1..d4.googledomains.com.`.

## Platform state at 07:04

- Synced and Healthy on `33a55ac`: `rdv2-argocd`, `rdv2-argocd-route`, `rdv2-edge`, `rdv2-external-secrets`, `rdv2-keda`, `rdv2-main-data`, `rdv2-observability`, `rdv2-platform-root`, `rdv2-probes`, `rdv2-projects`.
- `rdv2-identity` Synced/Degraded: Keycloak and its PostgreSQL run; Temporal UI cannot discover `https://sso.rdv2.tmp.site/...` because the delegation of `rdv2.tmp.site` is not yet in the Vercel zone (the parent wildcard answers with Vercel addresses).
- Gateway `rdv2-edge/rdv2-edge`: Accepted, Programmed, Ready; routes for `argocd`, `grafana`, `sso`, `temporal` and the HTTP→HTTPS redirect accepted and reconciled.
- Certificate `rdv2-wildcard`: `PROVISIONING`; both authorizations `FAILED` with `CNAME_MISMATCH` until the delegation exists (the `_acme-challenge.rdv2` CNAME is already in the child zone).
- Secret isolation (P07-A10): `rdv2-probe-a/own-synthetic` `SecretSynced`; `rdv2-probe-a/foreign-synthetic` `SecretSyncedError` with the provider error `PermissionDenied ... secretmanager.versions.access denied` for `rdv2-probe-b-synthetic`.
- Main data tier: provisioning, schema and namespace hooks succeeded (`workflow storage verified for environment main`, schemas `temporal` and `temporal_visibility` current, `Namespace rdv2-main successfully registered`, retention 720h); `main-workflow` (Temporal 1.32.2) and `main-workflow-postgres-0` Running. The application itself is not deployed (P08).

## Cost

Standing cost runs since about 06:25 UTC: GKE zonal cluster fee and one `e2-standard-8` node (see `../preflight/cost-estimate.md`), plus the reserved global address, the Cloud DNS zone, Secret Manager, the buckets and the Gateway's load balancer.

## After 07:04: delegation, operator login and corrections

Same route and guards as above. Files named below are in this directory tree; they hold names, counts, statuses and lengths only.

| Time | Step | Source | Result |
| --- | --- | --- | --- |
| 07:10–11:20 | Delegation and certificate | Vercel zone `tmp.site`, owner's browser | Four `NS` records for the label `rdv2` pointing at `ns-cloud-d1..d4.googledomains.com.` (owner decision; the Vercel connector answered 403 for this domain, so the records were created in the owner's signed-in browser at the owner's request). Nothing else in the parent zone changed. Certificate `rdv2-wildcard` became `ACTIVE`; `rdv2-identity` became Healthy. |
| 11:24 | Operator SSO scopes | `f079482` | Logins failed with `invalid_scope`: a realm import that lists a client scope drops Keycloak's built-in ones. The realm was recreated from Git with the owner's approval. |
| 11:36–11:50 | Operator SSO PKCE | `51dee0f` | `Missing parameter: code_challenge_method` for Argo CD and Temporal UI. Argo CD now sends S256; `temporal-ui` no longer requires PKCE (the pinned UI cannot send it). Read back: realm equals Git; the three tools reach the login page ([logs](sso-and-admin/oidc-logs-summary.txt), [claims per client](sso-and-admin/evaluate-scopes-summary.txt)). |
| 11:54–12:10 | Keycloak admin host behind IAP | `2bf3684`, `d27227c` | Enabled in two steps so that no privileged path was reachable before IAP enforcement was observed on the generated backend service ([step 1](sso-and-admin/iap-admin-step1.txt), [step 2](sso-and-admin/iap-admin-step2.txt)). Superseded at 13:0x by the owner's decision below. |
| 12:17 | `master` frontend URL | `2111a2f`, `7a4b665` | The console stopped at "Timeout when waiting for 3rd party check iframe message"; the `master` realm now uses the admin host ([read-back](sso-and-admin/identity-admin-frontend-url.txt)). |
| 12:21 | First operator login | owner | User `gui` signed in, set a password and TOTP. |
| 12:22–12:27 | Argo CD client secret | `cd9a571` | `unauthorized_client`: Argo CD referenced a Secret nobody created and sent the literal reference. An ExternalSecret now produces `argocd/rdv2-argocd-oidc`; ESO adopted the object (owner reference set, hash equal to Secret Manager). |
| 12:27 | Browser validation | owner's browser, operator session | Argo CD 3.6.4: 12 Applications Synced/Healthy, user in group `rdv2-operators` with the admin role. Grafana 13.3.2: organization role Admin, not server admin; data sources Loki, Prometheus, Pyroscope, Tempo. Temporal UI 2.59.0: namespace `rdv2-main`. Keycloak admin host: reached the `master` login behind IAP. |
| 12:27 | Argo CD local admin | `6a2f19d` | `admin.enabled: "false"` read back in `argocd-cm`; local login refused. `argocd-initial-admin-secret` still exists and waits for the owner's cleanup approval. |
| 12:19 | Capacity profile | `d5e0356` | Observed allocatable of the node: cpu 7910m, memory 29074444Ki, ephemeral storage 18828602911 bytes, 110 pods. Requests at that time: 2934m and 7740Mi over 34 pods. |
| 12:31–12:35 | Policy tool on the Windows device | `d4d0ca3` | Smart App Control refused the unsigned `go run` executable ("invalid target lock"). Owner's choice: run the tool in WSL (`RDV2_INFRA_WSL=Ubuntu`); no Windows security setting was changed. |
| 12:40 | Destroy plan (read-only) | `9bff877` | `plan actions: map[delete:72]`, `check-destroy policy: ok`, 31 controller-created objects listed as outside state, state bucket and Vercel records kept as owner steps; nothing destroyed ([plan summary](recovery-and-disposal/destroy-plan.txt)). Before the fix the same plan was refused with 15 false prefix violations. `infra.sh verify` at 12:40:56: `second plan: no changes`. |
| 12:42–12:58 | `master` console login | — | "Invalid username or password." was a pasted, superseded temporary password, not the bootstrap secret; the owner signed in at 12:58 ([diagnosis](sso-and-admin/bootstrap-admin-login.txt)). |
| 12:44–13:15 | Password-only operator login (owner decision) | `3b195d2` | The owner asked for user name and password only for people who will test, and chose operator access plus a Keycloak admin host without the Google sign-in (ADR-0015 A1 records the decision and the risk). Git: no default required action, lockout 10 failures and at most 5 minutes, `rdv2-operators` administer the realm, `iap.enabled: false`. Running realm: `ops/gcp/identity-admin.sh` reported the expected differences and then every value equal; the TOTP credential of `gui` was removed; the shared user `demo` (`rdv2-operators`) was created from a password file generated on the device, and the script's password-only login as `demo` passed. IAP off on the admin backend; anonymous requests reach the two consoles and are still denied `master` and admin paths on the SSO host. Browser, operator session: the realm console, Argo CD, Grafana and Temporal UI work ([apply and checks](sso-and-admin/password-only-login.txt); the script was first exercised against a [local Keycloak 26.8.2](sso-and-admin/identity-admin-local-keycloak.txt)). No browser login as `demo` was made by the agent. |

## Independent review corrections (14:21–15:15)

The review record is in [`../review/README.md`](../review/README.md). The cloud-side corrections ran on the owner's device after the owner chose "Aplicar as três correções" on a decision card (14:30:14). Full device record: [`review-fixes/review-fixes.txt`](review-fixes/review-fixes.txt); read-only state afterwards: [`final-state/final-state.txt`](final-state/final-state.txt).

| Time | Step | Source | Result |
| --- | --- | --- | --- |
| 14:21–14:23 | Grafana switches | `fda83c9` (Argo CD sync) | `/metrics` redirects to the login, snapshots and public dashboards are off ([probes](sso-and-admin/grafana-metrics.txt)); Temporal UI API refuses anonymous and forged tokens ([probes](sso-and-admin/temporal-ui-api-auth.txt)) |
| 14:30–14:32 | Apply 3 (reviewed plan: 1 add, 2 in-place) | `fda83c9` | `rc=1`, partial: reserved NAT address `rdv2-nat-ip` (`34.151.243.10`) created, NAT moved to `MANUAL_ONLY`, edge rules 900 and 950 live; Cloud Armor refused rule 1000 (`Capture Groups are not allowed`), which kept its earlier expression, so the login rate limit never lapsed. An intermediate state upload lost its connection; the final state was written (serial 10, no lock left). Stopped without retry |
| 14:34 | Webhook closed | — | `/api/webhook` answers 403 at the edge, also with upper case and percent-encoding ([probes](sso-and-admin/argocd-anonymous-and-webhook.txt)) |
| 14:43–14:44 | Apply 4 (reviewed plan: 0 add, 1 in-place) | `f73871a` | Rule 1000 with two patterns joined by a logical or; `rc=0`; the plan policy now refuses a capture group before any apply. Five rules read back |
| 14:47 | Checks after the edge change | — | 12/12 Applications Synced/Healthy; the public issuer reachable from two pods; their requests leave through `34.151.243.10` (load balancer log); allowed cross-namespace flow connects, three cross-scope database connections time out |
| 14:52–14:55 | Operator realm | `f73871a` | `identity-admin.sh` apply, `CHECK=1` and the `demo` and `gui` checks: every line equal to Git |
| 14:56 | Admission ledger | `f73871a` | Read reported it absent, `init`, then generation 1796828191147127 with the `main` reservation, incarnation 1 |
| 14:56–14:57 | Destroy plan and second plan | `f73871a` | 73 resources, `check-destroy policy: ok`, 32 objects outside state listed, nothing destroyed; `second plan: no changes` |
| 15:15 | Token errors at the edge | — | The two 400 responses to token calls from the NAT address were Argo CD refreshing an expired stored session (`invalid_grant`, "Token is not active"); no code exchange failed after 14:00 |

The scripted password login as `demo` was not run: signing in to a hosted site with a stored password from a script is left to a person in a browser.

## Integration into `main` and the first candidate (15:28–16:05)

Times in UTC. Record: [`integration/integration.txt`](../integration/integration.txt).

| Time | Step | Result |
| --- | --- | --- |
| 15:28:25 | Owner's decision card | "Integrar e apontar para a main": both commits into `main`, the root Application re-applied, the first candidate |
| 15:44 | Helper check on `5caf451` (the commit that moves every Application to `main`) | run 48337412121 success |
| 15:46 | One fast-forward push of `main` `77a9683..5caf451` (PR head `3d5368c` plus `5caf451`, one push so that only one candidate is published) | PR #15 merged 15:46:01; `main` push conventions run 48340472536 success |
| 15:48:19 | Root Application re-applied on the device behind the target guard | 12 Applications Synced/Healthy at `5caf451` on `main`; nothing pruned; stateful namespaces and volumes keep `Prune=false,Delete=false` |
| 15:46–15:59 | `publish-candidate` run 48340472439 | job `check`: complete `make check` and conventions, exit 0; job `publish`: federation token exchange (no key), four images pushed by digest under `main-5caf451449a4` |
| after the run | Registry read-back on the device (read-only) | four index digests equal to the descriptor; each index holds a `linux/amd64` image and an attestation manifest with SPDX SBOM and SLSA provenance |
| 16:03 | `make check-release RELEASE_VERSION=v0.1.0-rc.1 ... PUBLICATION_READY=1` | policy checks OK; another registry refused; no tag or release created ([output](candidate/check-release.txt)) |

Not shown by this candidate: an image vulnerability scan (the publisher has none yet), descriptor fields for provenance digests, platform, entrypoints, scan results and publication time, and the cleanup dry-run result (Artifact Registry writes it only to Data Access audit logs, which are off in `tmp-site`; deletion stays disabled).

## Hosted complete check (helper branch `ci/rdv2-ws-p07-source-check`)

| Source | Run | Result |
| --- | --- | --- |
| `cc281f8` | 48288425489 | failed: staticcheck ST1005 on a usage string, and convention fixtures that inherited the workflow's event inputs; fixed in `6e9e6fe` |
| `51dee0f` | 48294141573 | success |
| `6a2f19d` | 48302169686 | success |
| `de13bea` | 48328204518 | success (`0 issues.` twice, `No vulnerabilities found.`, `check: OK`; [job log](../hosted-check/make-check-de13bea-run48328204518-job148389038853.log)) |
| `5caf451` | 48337412121 | success ([job log](../hosted-check/make-check-5caf451-run48337412121-job148422153085.log)); the same source then passed the `check` job of `publish-candidate` run 48340472439 on `main` |
