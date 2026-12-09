# RDV2-WS-P07 incremental cost estimate (planning, not a budget)

- Date: 2026-12-09 (UTC). Currency: USD, list prices before taxes, discounts or credits.
- Region: `southamerica-east1` (São Paulo), zone `southamerica-east1-a`; month = 730 hours.
- Scope: resources the P07 foundation adds to the pre-existing project `tmp-site` (`791811745515`). Existing project spend is unknown and excluded.
- Status: **estimate only**. No RDV2 resource exists yet; no actual billing is observed. No budget or spending cap was supplied; a billing alert would not cap spend.

## Standing cost (runs even when every dispatcher is at zero)

| Item | Assumption | Rate (source) | USD / month |
| --- | --- | --- | ---: |
| Node `e2-standard-8` | 1 node, on demand, 730 h | $0.4255/h ([gcloud-compute.com, data of 2026-12-06](https://gcloud-compute.com/e2-standard-8.html); verify in the [calculator](https://cloud.google.com/products/calculator)) | 310.62 |
| GKE cluster management fee | 1 zonal Standard cluster | $0.10/h ([GKE pricing](https://cloud.google.com/kubernetes-engine/pricing)); a $74.40/month free-tier credit per billing account *may* offset it if no other zonal/Autopilot cluster uses that billing account (not verified) | 73.00 |
| Boot disk | 50 GiB `pd-balanced` | $0.15/GiB-month ([gcloud-compute.com, 2026-12-06](https://gcloud-compute.com/pd-balanced.html)) | 7.50 |
| Persistent volumes, steady | 27 GiB (main 8, preview 4, staging 4, platform 1, LGTM 10) | $0.15/GiB-month | 4.05 |
| External Application LB forwarding rules | 2 rules (HTTP redirect + HTTPS) on one IP | $0.025/h each, first 5 ([LB pricing](https://cloud.google.com/load-balancing/pricing)) | 36.50 |
| Reserved global IPv4 | in use by the forwarding rules | up to $0.005/h (upper bound; verify) | ≤ 3.65 |
| Cloud NAT gateway | 1 VM | $0.0014/h per VM ([NAT pricing](https://cloud.google.com/nat/pricing)) | 1.02 |
| Cloud Armor (Standard) | 1 policy, 2 rules | $5/policy + $1/rule (verify) | 7.00 |
| Cloud DNS | 1 managed zone | $0.20/zone ([DNS pricing](https://cloud.google.com/dns/pricing)) | 0.20 |
| Certificate Manager | 1 Google-managed certificate | verify; expected ≤ $0.20 | ≤ 0.20 |
| Secret Manager | ≈ 25 active versions | $0.06/version-month, 6 free (verify) | ≈ 1.14 |
| **Standing subtotal** | | | **≈ 445** (≈ 371 if the GKE free-tier credit applies) |

## Variable cost (stated assumptions)

| Item | Assumption | Rate | USD / month |
| --- | --- | --- | ---: |
| LB data processing | 20 GiB in + out | $0.008/GiB | 0.32 |
| Internet egress | 10 GiB of responses | Premium tier, ≈ $0.12–0.19/GiB (verify) | ≤ 1.90 |
| NAT data processing | 20 GiB image/Git pulls | $0.045/GiB | 0.90 |
| Artifact Registry storage | ≤ 3 GiB (about five candidates of four images) | $0.10/GiB-month after 0.5 GiB free (verify) | ≤ 0.25 |
| GCS (state + backups) | ≤ 3 GiB Standard, versioned | ≈ $0.035/GiB-month (verify) | ≤ 0.11 |
| Restore drill volume | 10 GiB for at most 24 h per drill | $0.15/GiB-month prorated | ≈ 0.05 per drill |
| Cloud Armor requests | < 1 M | $0.75/M | ≤ 0.75 |
| Cloud Logging | system components only; under the 50 GiB/project free allotment (shared with other project consumers) | $0.50/GiB beyond (verify) | 0 (assumed) |
| Vertex AI | **none in P07**; P08 bounded by ADR-0011 budgets | — | 0 |
| **Variable subtotal** | | | **≈ 5** |

## Total

About **US$ 450 per month** (≈ US$ 0.62 per hour) while the cluster exists, or about US$ 375 if the GKE free-tier credit applies. Roughly 70 % is the fixed node; scaling the dispatcher to zero does not reduce it. Ephemeral environments add almost nothing beyond the reserved node capacity (their volumes, ≈ $0.60/month each while admitted).

## Not included / unknown

- Taxes, currency conversion, committed-use or sustained-use discounts.
- Other consumers of `tmp-site` and of its billing account.
- Billing export and actual usage: billing data lags by up to a day; actual cost is recorded in T07.7 from the Console/billing export once resources exist.
