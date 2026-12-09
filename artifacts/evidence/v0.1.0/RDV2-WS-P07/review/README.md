# RDV2-WS-P07 — independent review and dispositions (2026-12-09)

The P07 prompt (rev 1.0, section 9) requires an independent review of (a) target and IaC ownership and capacity, (b) internet exposure, IAM and authentication, and (c) release integrity and lifecycle safety, with the findings corrected and the affected checks run again.

**How it was done.** Three reviewer agents, one per area, each started without the implementation conversation and read the repository on 2026-12-09 at the head that was live in the study (`3b195d2`, with the documentation commit `a8687a0` on top). They had no cloud credentials and changed nothing. The lead engineer then checked the two most serious exposure findings against the live study before changing anything (files `../cloud/sso-and-admin/temporal-ui-api-auth.txt` and `grafana-metrics.txt`), corrected the findings in `2fac090` and `fda83c9`, and applied the cloud-side corrections through the operator device (`../cloud/review-fixes/`).

**What this file is.** A record of every finding as the lead engineer registered it from the three reports, with severity as the reviewer gave it and one disposition each. The reviewers' full texts were working material of the review session and are not kept verbatim; nothing was dropped from this list. Dispositions: `fixed` (changed, with the check that now pins it), `disproved` (tested and found not to hold), `accepted` (kept on purpose, with the reason), `residual` (a real limit that P07 does not remove; carried to the risk register and to the P08 obligations), `pending` (depends on a step that waits for the owner).

## (a) Target, IaC ownership and capacity

| ID | Severity | Finding | Disposition | Where |
| --- | --- | --- | --- | --- |
| A-01 | major | `destroy.sh study` could not finish: deleting applications without cascade left workloads, volumes and load balancer parts that hold the network | fixed | `ops/gcp/destroy.sh` step 1 removes the root application, applications, Gateways and routes, `rdv2-*` namespaces and PVCs and waits for the controller-made objects; never executed against the cloud |
| A-02 | major | Failed listings in `destroy.sh` were read as "absent" (cluster, addresses, out-of-state objects) | fixed | every listing returns non-zero on failure and stops the run |
| A-03 | major | The inventory recorded a disabled API as an empty list, so the residue check could not tell "none" from "unknown"; the state bucket and the default compute service account showed up as residue | fixed | `ops/gcp/inventory.sh` records `null`; the residue step skips unknown baselines, excludes the state bucket and fails on any `rdv2` name |
| A-04 | major | `secrets-init.sh` treated a failed version listing as "no version" and would have added one under a running consumer | fixed | `has_version` stops the run |
| A-05 | major | The plan policy did not see imports, so an existing foreign object could be adopted into state | fixed | `CheckPlan` refuses any import; `TestCheckPlan` cases `import`, `import with update` |
| A-06 | major | The one-node envelope was checked per pool only: a second pool, Autopilot, node auto-provisioning, another zone, a larger disk or a surge node passed | fixed | fixed pool address, cluster rules, one zone, disk and surge limits; `TestCheckPlan` |
| A-07 | major | `make preflight` overwrote the before-inventory, the baseline of the residue check | fixed | the target refuses to write an existing file |
| A-08 | major | `infra/bootstrap/bootstrap.sh` read an empty project number (`value(project_number)`) | fixed | reads `projectNumber`; `--check` run on the device |
| A-09 | minor | The project-level IAP allowlist member is unused since A1, and the ADR said IAM grants are not reverted at disposal | accepted and corrected | kept so that enabling IAP again is one manifest line; ADR-0015 "Target and ownership" now says the module's own members are removed by `destroy-study` |
| A-10 | minor | `destroy.sh` used one token for a long run and trusted a plan made earlier | fixed | fresh token per step; a fresh plan must equal the reviewed address set, before and after the Kubernetes teardown |
| A-11 | minor | Plan ownership gaps: grants on foreign buckets or secrets, records outside the zone, resources without a checkable name, unknown project | fixed | `CheckPlan`; negative cases in `TestCheckPlan` |
| A-12 | minor | Admission: slot counts not tied to the sized scenarios, no tombstone for a released incarnation, empty environment id accepted, no distinct exit for a queued request, a missing ledger read as empty, no HTTP timeout | fixed | `admission.go`, `capacity.go`, `gcsledger.go`; `TestSlotsMatchTheSizedWorstCase`, `TestReserveAndRelease`, `TestGCSLedgerStoreSerializesWriters`; `rdv2infra ledger -op init` |
| A-13 | minor | Guard hygiene: gcloud calls did not pin the account, the repository name was hard-coded in one script, the controller-object filter is project-wide | fixed, one part accepted | `lib.sh` pins account and project after the guard; `rdv2_guard_repository`; the `gkegw1-` filter stays project-wide on purpose (the names carry no study prefix) and its hits are listed for the owner, never deleted by name |
| A-14 | minor | Shell details (a `PLAN` path outside the private directory, `grep -q` under `pipefail`) | fixed | `infra.sh`, `destroy.sh`, `secrets-init.sh` |
| A-15 | minor | Documentation: a script that does not exist was named, `RDV2_ALLOW_UPDATE` was undocumented, the tool header and the acceptance table were stale | fixed | runbook section 9, `ops/rdv2infra/main.go`, acceptance table |

## (b) Internet exposure, IAM and authentication

| ID | Severity | Finding | Disposition | Where |
| --- | --- | --- | --- | --- |
| B-01 | blocker until disproved | The Temporal UI API might accept any bearer token, exposing workflow data without a login | disproved | live probes and the UI server source: every forged or missing credential gets 401, a write gets 405 (`../cloud/sso-and-admin/temporal-ui-api-auth.txt`) |
| B-02 | major | Grafana answers `/metrics` before its login | confirmed, fixed | 200 with 967,900 bytes before the fix (`../cloud/sso-and-admin/grafana-metrics.txt`); metrics, public dashboards and snapshots disabled; `TestToolsRefuseAnonymousAccess` |
| B-03 | major | The login rate limit counted the tools' own token exchanges, which all come from the cluster's NAT address: a few forged callbacks per minute would ban it and stop every operator login | fixed | reserved NAT address and edge rule 900; ADR-0015 A2 |
| B-04 | major if confirmed | The rate limit matched an exact path suffix, so a trailing slash or an encoded letter would step around it | fixed | rules match the decoded, lower-cased path by content |
| B-05 | minor | The Temporal UI admits any user of the realm, not only the two groups | residual | write actions are off for everyone; P08 obligation |
| B-06 | minor | `identity-admin.sh` did not read back the password policy, the registration and reset switches or admin roles granted outside Git | fixed | the script applies, reads back and removes; exercised on a local Keycloak 26.8.2 and on the study |
| B-07 | minor | Tests asserted the presence of strings rather than the access matrix | fixed | `TestPublicBackendsAreTheAccessMatrix`, `TestToolsRefuseAnonymousAccess`, extended `TestOperatorRealmLogin`; 16 manifest mutations each fail a test |
| B-08 | minor | `ROTATE` only stores a value; consumers keep the old one | fixed in text | script header and runbook "Secret rotation"; no rotation was exercised |
| B-09 | minor | Argo CD's `/api/webhook` is public and no webhook secret is set | fixed | edge rule 950 |
| B-10 | minor | Load balancer logs sampled at 10 %; a client can prefix `X-Forwarded-For` | fixed, one part residual | sampling is 100 %; the tools' own logs still take the client address from the header, the load balancer log is the reference |
| B-11 | minor | ADR-0015 A1 understated the shared account: an Argo CD administrator can reach the master administrator's in-cluster secret, anyone can keep `demo` locked, sessions outlive a demotion | fixed in text | ADR-0015 A1 "Risk accepted" and "Reversal" |
| B-12 | minor | Contradictions between comments, documents and the running state (bootstrap admin, secrets script name, the private-only paragraph, `argocd-initial-admin-secret` said to be deleted) | fixed | comments, runbook, `identity-and-security.md`; the Secret itself is on the cleanup list for the owner |
| B-13 | hazard for P08 | Any namespace with the edge label can attach a route for any host of the zone; `external-secrets` and `keda` have no NetworkPolicy | residual | P08 obligations; no application namespace exists yet |

## (c) Release integrity and lifecycle safety

| ID | Severity | Finding | Disposition | Where |
| --- | --- | --- | --- | --- |
| C-01 | major | Namespaces and volume claims could be pruned by automated sync when a manifest or an application disappears | fixed | `Prune=false,Delete=false` on every namespace and PVC; `TestStatefulObjectsAreNeverPruned` |
| C-02 | major | Every application follows the P07 work branch, not `main` | pending | one ref for all applications is pinned by `TestArgoProjectsAndApplications`; the switch to `main` is the commit that follows the owner-approved integration |
| C-03 | major | The environments project allowed `rdv2-pr-*`, but previews render as `rdv2-pv-*` | fixed | `projects.yaml`; the test renders real preview and staging ids |
| C-04 | major | `Namespace` in the cluster allow lists was unnamed, so one project could create or delete another's namespace | fixed | named entries in every project; the `default` project allows nothing |
| C-05 | minor | Publication is not atomic and the descriptor lives only in a 90-day run artifact | accepted with a rule | all images are built before the first push; a partly pushed revision is abandoned; the descriptor is printed to the run log and can be rebuilt from the registry |
| C-06 | minor | The publish workflow no longer validated the pushed increment | fixed | `make check-conventions` step for push events; `TestPublishWorkflowMatchesFederation` |
| C-07 | minor | `PUBLICATION_READY` accepted any registry host and release id, and had not run on a real candidate | fixed, run pending | `Descriptor.CheckPublication`, `TestCheckPublication`, conventions tests; the first real candidate needs the integration into `main` |
| C-08 | minor | The registry cleanup might delete children (image, SBOM, provenance manifests) of a kept index | accepted until observed | the cleanup stays a dry run and the plan policy refuses turning it on; check with the first candidate |
| C-09 | minor | Unpinned tooling in the publication job; four actions missing from the versions lock | fixed, one part residual | actions recorded in `config/versions.lock.yaml`; the gcloud release, the BuildKit image and the SBOM scanner are the actions' defaults |
| C-10 | minor | No test read `argocd/*.yaml` or the federation clauses; the plan policy had no rule for the federation condition, immutable tags or the cleanup | fixed | `argocd_test.go`, `FederationCondition`, `TestCheckPlan` cases |
| C-11 | minor | Ledger edge cases (stale and double reservations, absent object) | fixed | see A-12 |
| C-12 | minor | The `main` deny window names one application | fixed by test | project `rdv2-main` may hold exactly `rdv2-main-data` and the locked `rdv2-main-app` |
| C-13 | minor | The `rdv2-main` memory quota (4Gi) was below the sized requests (4224Mi) | fixed | `data.yaml` |
| C-14 | minor | Documents named an evidence path that does not exist and described the cleanup loosely | fixed | publish script, `registry.tf`, runbook |
| C-15 | observation | `main` on GitHub is not a protected branch | residual | plan limit known since P02 (owner decision 2026-12-06); fast-forward only is checked in CI, not enforced by the host |

## Checks run again after the corrections

- `go build ./...`, `go vet ./...`, `go test ./internal/... ./ops/...` and the pinned golangci-lint (`0 issues`) on `fda83c9`, in the engineering container.
- `node --test ops/conventions/conventions.test.mjs`: 27 of 27.
- Mutation checks: 16 manifest mutations, 4 workflow mutations and 1 provider-condition mutation, each failing the named test.
- `ops/gcp/identity-admin.sh` against a local Keycloak 26.8.2: drift (extra admin roles, an 8-character policy, registration on) reported by `CHECK=1`, corrected by the apply, then equal.
- The hosted complete `make check` and the live read-back are recorded in `../cloud/SUMMARY.md`.
