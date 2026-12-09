# RDV2-WS-P07 T07.0 — read-only preflight (2026-12-09)

Scope: identity, ownership, billing, DNS and tool inventory before any cloud mutation. Executed on the owner's device (C3P0, PowerShell 7.7, Google Cloud SDK 595.0.0, account `super@platform.rocks`) through a Remote Control session, 2026-12-08 23:1x–23:2x -03:00, every command with an explicit `--project=tmp-site`. Raw outputs stay on the owner's device under `C:\Workspace\RDV2\p07\preflight\` (IAM export in its `private\` folder, never committed). The repository checks ran from the agent container. **No mutation was performed.**

| Check | Result |
| --- | --- |
| Repository | `guiofsaints/rdv2-lab`, id `1485075807`, owner id `10600408`, private, default `main` at `77a9683` (`repository-conventions` checks green) |
| Remote branches | `main`, `docs/rdv2-ws-p06-closeout-and-roadmap-status` (left from PR #14) |
| Deploy keys / Actions | none / enabled, `allowed_actions=all`, SHA pinning not required by the repository setting |
| Project | `tmp-site`, number `791811745515`, `ACTIVE`, parent organization `334920395453` (no folder) |
| Operator | `super@platform.rocks`, direct `roles/owner`; the policy has 15 bindings (other members not recorded here) |
| Organization policies | `compute.skipDefaultNetworkCreation`, `iam.disableServiceAccountKeyCreation` |
| Billing | project `billingEnabled: true`, account `017C55-CEF969-0FE12B` **`open: false` (closed)**; Artifact Registry, Secret Manager, Cloud DNS and Certificate Manager calls fail with `BILLING_DISABLED`. The same account backs three other projects. **Blocker for P07-A02.** |
| Enabled APIs | 44; `container.googleapis.com` not enabled (`SERVICE_DISABLED`) |
| Compute/network | no VPC, subnet, router, firewall rule, VM, disk, address, forwarding rule, proxy, URL map, backend service or SSL certificate |
| Other inventory | no bucket, no workload identity pool, only the default compute service account; GKE, Artifact Registry, Secret Manager, DNS, Certificate Manager not listable (API disabled / billing) — recorded as *unknown-by-API-state*, not as empty |
| Quotas (southamerica-east1) | `E2_CPUS` 24, `CPUS_ALL_REGIONS` 32 (global), `PREEMPTIBLE_CPUS` 0; global forwarding rules 15, SSL certificates 10 |
| DNS | `tmp.site` authoritative: `ns1.vercel-dns.com`, `ns2.vercel-dns.com` (registrar Namecheap). No DS/DNSKEY (no DNSSEC). CAA: `letsencrypt.org`, `pki.goog`, `sectigo.com`. `rdv2.tmp.site` has no delegation; `main.`, `argocd.` and random names under `rdv2.tmp.site` resolve to Vercel addresses through a parent wildcard `*.tmp.site`. No `_acme-challenge.rdv2` record. |
| Device tools | gcloud 595.0.0, gh 2.96.0, kubectl 1.36.1, Docker 29.9.3 / buildx 0.38.1, git 2.55; missing: OpenTofu, Helm, `gke-gcloud-auth-plugin`, `dig` |
| Registry versions (2026-12-09) | OpenTofu 1.13.11 (2026-11-30); provider `hashicorp/google` 8.12.0 (highest release); Helm 4.3.3 |

## Deviations from the prompt's assumptions

1. The authoritative DNS provider is Vercel DNS, not Namecheap; the delegation must be one `NS` record set for `rdv2` in the Vercel zone. Changing nameservers at Namecheap would move the whole domain and is out of scope.
2. The billing account is closed although the project link reports `billingEnabled: true`.
3. The repository's earlier "new project `rdv2`" instruction is superseded by the owner's instruction of 2026-12-08 (ADR-0015).

## Ownership ledger (before)

Every resource listed above is `pre-existing`. RDV2-owned: none. Unknown: resource types whose API is disabled or unbillable (no resources can exist while the API is disabled; re-listed by `ops/gcp/inventory.sh` before the first plan).
