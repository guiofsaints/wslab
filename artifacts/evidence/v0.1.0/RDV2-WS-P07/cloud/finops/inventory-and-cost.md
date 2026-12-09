# RDV2-WS-P07 owned inventory and cost (2026-12-09, after the review corrections)

Scope: what the cloud study owns in `tmp-site` (`791811745515`) after the last apply (2026-12-09 14:44 UTC) and what it is expected to cost while it exists. Sources: the device read-backs in [`../final-state/final-state.txt`](../final-state/final-state.txt) and [`../review-fixes/review-fixes.txt`](../review-fixes/review-fixes.txt), the destroy plan in [`../recovery-and-disposal/destroy-plan.txt`](../recovery-and-disposal/destroy-plan.txt) and the dated estimate in [`../../preflight/cost-estimate.md`](../../preflight/cost-estimate.md). This is an estimate at list prices; **no actual billing is observed yet** (billing data lags by up to a day and no billing export is configured). No budget or spending cap was supplied, and none is invented here.

## Owned inventory

**OpenTofu state: 73 resources** (the 72 of the first applies plus the reserved NAT address `rdv2-nat-ip`), all with the `rdv2` prefix and, where the type supports labels, the owner token. The second plan after the last apply reported no changes (14:57:55 UTC).

| Area | Resources |
| --- | --- |
| APIs | 16 `google_project_service` enablements (never disabled by the study) |
| Network | VPC `rdv2-vpc`, one subnetwork, router `rdv2-router`, Cloud NAT `rdv2-nat` with the reserved regional address `rdv2-nat-ip` (`34.151.243.10`, `MANUAL_ONLY`) |
| Edge | Global address `rdv2-edge-ip` (`34.8.40.144`), Cloud Armor `rdv2-edge` (four custom rules and the default), SSL policy `rdv2-edge-tls`, Certificate Manager certificate, map, two map entries and DNS authorization |
| DNS | Zone `rdv2-tmp-site` (`rdv2.tmp.site`) with three record sets (wildcard `A`, `CAA`, `_acme-challenge` `CNAME`) |
| Compute | GKE Standard zonal cluster `rdv2-study` and node pool `rdv2-fixed` (one `e2-standard-8`, 50 GB `pd-balanced`); node service account `rdv2-gke-node` with four logging and monitoring roles |
| Identity | Workload identity pool `rdv2-github` and provider `rdv2-lab` (five-clause condition); one project IAM member for the IAP allowlist (unused since ADR-0015 A1) |
| Secrets | 12 Secret Manager secrets (11 with one enabled version, `rdv2-platform-iap-oauth` with none) and 13 per-secret grants to named Kubernetes principals |
| Artifacts | Artifact Registry `rdv2` (private, immutable tags, cleanup as a dry run, empty) and two repository grants |
| Storage | Bucket `rdv2-791811745515-backups` with one grant (`storage.objectUser` for `rdv2-main/rdv2-backup`, `backups/main/` prefix condition); the admission ledger object `control/admission-ledger.json` lives here |

**Outside state, created by controllers or bootstrap (32, listed by `destroy.sh plan`):** the Gateway's forwarding rules (2), target proxies (2), URL maps (2), backend services (7), health checks (7) and network endpoint groups (5); three persistent disks behind the PVCs (3 GiB, 10 GiB, 1 GiB); three GKE firewall rules; the read-only GitHub deploy key `172610649`.

**Kept by design, removed only as owner steps:** the state bucket `rdv2-791811745515-tfstate` and the four `NS` records for `rdv2` in the Vercel `tmp.site` zone.

## Standing cost after the corrections

Rates and their sources are those of the dated estimate. Differences from it come from the realized inventory.

| Item | Estimate | Now | Reason |
| --- | ---: | ---: | --- |
| Node, GKE fee, boot disk, forwarding rules, global address, NAT gateway, DNS, certificate | 435.99 | 435.99 | unchanged |
| Persistent volumes | 4.05 (27 GiB) | 2.10 (14 GiB) | only `main` and the platform hold volumes; previews and staging do not exist |
| Cloud Armor | 7.00 (2 rules) | 9.00 (4 rules) | review rules 900 and 950 |
| Reserved NAT address | — | ≤ 3.65 | static regional address in use (upper bound; verify) |
| Secret Manager | ≈ 1.14 | ≈ 0.30 | 11 enabled versions, 6 free |
| **Standing** | **≈ 445** | **≈ 448** | ≈ 374 if the GKE free-tier credit applies to this billing account (not verified) |

Variable cost stays near the estimate (≈ US$ 5 per month): load balancer data processing, egress, NAT processing, Cloud Armor requests, an empty registry and small buckets. Load balancer request logging is at a 100 % sample rate for the five tool backends; its volume is expected to stay inside the project's free logging allotment, which other consumers of `tmp-site` share.

**About US$ 453 per month (≈ US$ 0.62 per hour)** while the cluster exists. Standing cost runs since 2026-12-09 06:25 UTC. Roughly 70 % is the fixed node; a dispatcher at zero replicas does not reduce it.

## Recovery prerequisites (P07-A27)

- Backups bucket: regional, uniform access, public access prevention enforced, versioning, lifecycle (90 days for `backups/` and `evidence/`, noncurrent versions after 7 days), no public member.
- Only `rdv2-main/rdv2-backup` may write, and only under `backups/main/`.
- Restore capacity: one serialized `restore` slot in [`config/cloud/gcp-study-capacity.yaml`](../../../../../../config/cloud/gcp-study-capacity.yaml) (two PostgreSQL targets and one Temporal, 10 GiB of volumes), inside the worst simultaneous scenario.
- No backup was taken and no restore was run in P07 (P08).

## Inference

No Vertex AI call was made and no Vertex permission exists in P07. The live-model proposal and its per-execution bound are in [`live-model-selection.md`](live-model-selection.md); P08 confirms the model ID and location against the API before the first live call.
