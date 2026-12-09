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
