# Scope and Acceptance Matrix

## Claim allowed after this milestone

**A reusable technical foundation with working local and private GCP skeletons, one illustrative journey, bounded live agent execution, durable approval, telemetry, selective dispatcher scale-to-zero and demonstrated release/restore procedures. People and agents can follow the documented path to extend it.**

It is not the commercial Nova RD MVP, production HA, full disaster recovery, universal MCP compatibility, a full CRM, or a complete builder platform.

All rows below start `planned`. A row becomes `verified` only when [the evidence index](../execution/evidence-index.md) links to actual results. Complete the work as soon as practical without sacrificing quality. No delivery duration or deadline determines acceptance; every mandatory gate remains required.

## Mandatory gates

| ID | Required behavior | Minimum evidence | Primary task |
| --- | --- | --- | --- |
| DX-01 | New private `rdv2` repository with documented boundaries and no committed secrets | Repository URL/visibility, Go+pnpm tree/locks, secret scan, passing Go/TS checks and generated-contract drift check | T01 |
| DX-02 | Portable engineering harness and command contract | `make help`, one completed playbook/task checkpoint, resumable status | T01/T10 |
| DX-03 | Reproducible local stack | Fresh local Compose startup, migration/seed, authenticated reference smoke | T04 |
| PLT-01 | New owned GCP study project | Exact ID/number, billing linkage, ownership labels; no use of pre-existing production project | T00/T02 |
| PLT-02 | Bounded IaC-managed foundation | Validated plan, apply output, resource inventory, second plan without unexpected changes | T02 |
| PLT-03 | Private remote access with trusted local TLS | Loopback-bound tunnel, valid certificate/issuer, no public workload LoadBalancer/Ingress endpoint | T03/T08 |
| PLT-04 | Secret delivery and workload identity | Secret reference/injection test, denied unrelated secret access, live workload identity path; no key files | T03 |
| PLT-05 | Self-hosted platform tools are usable | Keycloak, Temporal, Argo CD and telemetry backend readiness and private access evidence | T03 |
| WS-01 | Web journey from request to approved follow-up | Browser run on the remote environment; resulting execution/proposal/decision/follow-up IDs | T06/T08 |
| WS-02 | Shared HTTP and MCP business behavior | Same validation, authorization and idempotency outcomes through both adapters | T04/T08 |
| MCP-01 | Actual authenticated MCP interoperability | Real client discovery/negotiation for the selected lifecycle, metadata/auth flow, tool list/call, protocol/SDK versions | T04/T08 |
| SEC-01 | Real login/logout and token checks | Code+PKCE login; wrong signature/issuer/audience/expiry rejected; logout UI clears tokens | T04 |
| SEC-02 | Tenant, action, record and field isolation | Foreign tenant/unassigned record denied; viewer cannot write; sensitive contact field omitted | T04 |
| SEC-03 | Approval remains a controlled user decision | Agent/MCP client cannot approve; stale/conflicting decision rejected; revoked authority blocks effect; accepted-before-deadline decision survives delayed signal | T05 |
| AI-01 | Live provider-backed Maestro | One remote Vertex call/tool interaction, model ID, bounded output, real usage record and trace | T05/T08 |
| AI-02 | Bounded execution and honest fixture labeling | Durable model/tool/step/token/deadline limits survive activity crash/retry; hidden SDK attempts accounted; mock mode separate from live | T05 |
| RUN-01 | Durable human wait survives worker restart | Start, pause for approval, terminate worker, replacement resumes same execution, then complete | T05/T08 |
| RUN-02 | Durable timer and expiry work | Remote short future-due timer; accelerated test for approval expiry; no follow-up on reject/expiry | T05 |
| RUN-03 | Duplicate delivery does not duplicate business effects | Retry request/start after workflow closure, crash-after-delivery, duplicate decision; one workflow run and one follow-up | T05 |
| SCL-01 | Automatic zero-to-one-to-zero dispatcher | Observe zero pods, enqueue a real outbox command, automatic activation/delivery, return to zero; inflight lease protected | T05/T08 |
| OBS-01 | Correct health/readiness and release identity | Probe checks and `/version`; model outage does not fail process liveness | T06 |
| OBS-02 | Queryable correlated telemetry | Known remote execution appears in trace, structured log and metric queries | T06/T08 |
| OBS-03 | Useful monitoring views | Populated journey/platform/usage dashboard panels, outbox failure/age visibility | T06 |
| FIN-01 | Finite cost/resource envelope | Region/date/currency-specific hourly estimate, recorded estimated or actual usage with provenance, labels, fixed node/storage/replica limits | T00/T02 |
| FIN-02 | Durable usage and cost-estimate provenance | Live model event deduplicated, units/rate source/version, mock excluded from paid cost, unknowns visible | T05/T06 |
| REL-01 | CI publication and GitOps deployment | Passing CI, immutable image in Artifact Registry, desired-state commit, observed Argo sync | T07 |
| REL-02 | A-to-B-to-A rollback works remotely | Actual digest changes plus authenticated smoke on restored A; compatible schema remains usable | T09 |
| REC-01 | Logical restore into separate target | All database writers and conflicting reconcilers quiesced, coordinated dumps, separate restore, verified synthetic data/schema and cleanup | T09 |
| LIFE-01 | Safe post-study destruction is ready | Exact-ID/number ownership guards, dry-run inventory, export instructions, no unrelated target deletion | T10 |
| DOC-01 | Complete truthful handoff | Updated ADRs, source/version record, evidence, repeatable onboarding/capability extension, access, residual risks and next tasks; pt-BR report | T10 |

Local contributions are recorded per prompt and do not change a row above to `verified`: RDV2-WS-P03 (MCP-01, WS-02 locally) and RDV2-WS-P04 (RUN-01..03, SEC-03 and the local part of AI-02 with the deterministic `mock` model; mapping in the P04 prompt §12.2 and the [evidence index](../execution/evidence-index.md)), and RDV2-WS-P05 (the local parts of AI-02, OBS-01..03 and FIN-02: bounded Maestro accounting, usage ledger and read, and a local OTel/LGTM stack; gates P05-A01..A26 in the [P05 prompt](../../prompts/RDV2-WS-P05.md) §10; the Vertex adapter is locally verified against transport fixtures and live Vertex was not executed, so AI-01 and the remote observability and FinOps obligations stay with P06-P08). The post-integration review reopened P05 (RDV2-WS-P05-CORRECTIONS, findings F01-F04 against A09, A10, A23, A25 and A26): the correction gates P05-C01..C10 (prompt §5) supplement P05-A01..A26; they passed on `6de8264`, and again on `15bfe1f` after the owner review of PR #10 reopened F01/F04 (schema-6 reservations of a pre-`00006` worker, fixed by migration `00008`) and F03 (redaction acquisition failures, the unexamined raw export fragment and ignored response-body read errors) (results in the evidence index), so P05 is `verified` again in its local scope. RUN-02 asks for a remote timer; the P04 timer and the real 300-second expiry ran on a local engine only. The PR #6 review reopened P04 (RDV2-WS-P04-CORRECTIONS): the correction gates P04-C01..C12 (prompt §5) supplement P04-A01..A24; they and the affected parent criteria passed on `cda0c0e` (results in the evidence index), so P04 is `verified` again in its local scope. SCL-01 (KEDA) and live AI-01 are not covered. RDV2-WS-P06 (2026-12-08: implemented; local gates passed on `064735e`, genuine-main observations pending the integration) adds the local gates [P06-A01..A26](#rdv2-ws-p06-local-gates-p06-a01a26) and their local contributions; none changes a row above.

## RDV2-WS-P06 local gates (P06-A01..A26)

Gates of the P06 executable prompt §9 (local scope only; added 2026-12-08; the prompt is not committed under `prompts/` yet). They supplement, and do not replace, the rows above. State on 2026-12-08: **verified** (local scope). After the owner-authorized integration of PR #12 (`main` `e34ea63`), the genuine-main observations P06-PI-01..07 passed on `e34ea63` ([post-integration](../../artifacts/evidence/v0.1.0/RDV2-WS-P06/post-integration/SUMMARY.md)), closing the main parts of A03 and A14, A21..A23 and A26. Earlier state (kept as history): **implemented**. Every row below passed in the final fresh run `run-20261208T194000Z-fresh` and the final retained run `run-20261208T204842Z-retained` on `064735e`, plus the hosted complete `make check` and the drills outside the harness ([evidence index](../execution/evidence-index.md#rdv2-ws-p06--complete-local-acceptance-and-ephemeral-lifecycle-local-verified-2026-12-08)). Rows marked *fixture* stay fixture machinery evidence until the authorized integration supplies a genuine main-derived candidate; P06 becomes `verified` only after those observations. Check IDs abbreviate the `P06-<id>` entries of `ops/evidence/p06/manifest.txt` (`LC` lifecycle, `RC` recovery, `IS` isolation and build selection, `SU` existing suites, `CD` candidate and main protection, `FR` fresh mode, `RT` retained mode). Rows marked *fixture* are fixture machinery evidence (disposable clone, key `github:0`); their genuine RDV2 main-source observation needs the authorized integration (P06 prompt §7.1).

| Gate | Required observable result (summary) | Evidenced by | State |
| --- | --- | --- | --- |
| P06-A01 | Repository/base/pins/inventory recorded; conventions and complete checks pass on attributable source; ADRs reconciled | Outside the harness: complete `make check` (hosted run on the frozen source), `make check-conventions`, ADR amendments | passed (`064735e`, hosted run 48139723382) |
| P06-A02 | Fresh empty snapshot accepted only after a successful absent-storage inspection; retained/unknown/error and scanner negatives | FR-01, RT-01; `p05-evidence.sh --self-test` regression ([a02-fresh-snapshot](../../artifacts/evidence/v0.1.0/RDV2-WS-P06/a02-fresh-snapshot/)) | passed |
| P06-A03 | Preview/staging/main kinds validate; legacy local records work; ref identity, collision and ownership negatives | RT-02; LC and CD realizations; Go tests of `internal/platform/environment` and `lifecycle` | passed; genuine staging/main records (`stg-e34ea638c030`, `main`, key `github:1485075807`) validated and realized on `e34ea63` (PI-03, PI-05) |
| P06-A04 | A and B run concurrently with distinct projects/storage/identity/workflow/logging; finite admission | IS-05, LC-14 | passed |
| P06-A05 | A→B→A access switching keeps private runtimes, JWKS, identity and authentication separation | IS-01 | passed |
| P06-A06 | Peer tokens rejected over HTTP/MCP in both directions; data/action/record/field and pooled-connection negatives with positive controls | IS-02, IS-03 | passed |
| P06-A07 | Peer workflow processing/signals denied; namespace/queue/network/storage evidence; one-effect positive control | IS-04 | passed |
| P06-A08 | Creating/updating B never changes A's bound artifacts/configuration/data; status/teardown never bootstrap state | LC-04, IS-07 | passed |
| P06-A09 | Duplicate/stale events and interrupted create reconcile without rotation, reseed, duplicate effect or TTL reset; competing checkout refused | LC-01, LC-02, LC-03 | passed |
| P06-A10 | Close, merge/delete and duplicates dispose only owned ephemeral resources; late push does not reopen | LC-06, LC-13 | passed |
| P06-A11 | Persisted expiry survives a runner restart; an old expiry cannot delete an updated generation; real short-TTL expiry | LC-10 (plus deterministic-clock tests) | passed |
| P06-A12 | Reopen waits for verified teardown, then a fresh incarnation; old close/expiry/cleanup cannot affect it | LC-07 | passed |
| P06-A13 | Partial deletion resumes from exact residuals; failed export prevents deletion; retained evidence validated | LC-05, LC-08, LC-09 | passed |
| P06-A14 | Main/foreign/unowned/mismatched deletion fails before mutation; peer/main sentinels and health survive | LC-11, LC-12, CD-07; PI-07 | passed; genuine main teardown refused before mutation, main data, realm, volumes and health kept while preview B closed (PI-07) |
| P06-A15 | Real browser and MCP journey, discovery/profile, independent approval, existing-execution opening; no skipped mandatory case | SU-01, SU-02, SU-03, RT-04 | passed |
| P06-A16 | Restart/deadline/duplicate/revocation/budget/unknown-outcome regressions on the consolidated source | SU-04, SU-05 | passed |
| P06-A17 | Known A/B executions found in logs/metrics/traces by environment/release; collector outage keeps audit/usage; redaction | IS-06, SU-06 | passed |
| P06-A18 | All databases backed up at verified quiescence; failed/interrupted dump restores the source state; incomplete manifest rejected | RC-01, RC-02, RC-03 | passed |
| P06-A19 | Isolated restore verifies schemas/roles/markers and app/identity/Temporal/visibility/audit/usage data; bad archives/targets refused; source and peers unchanged | RC-04, RC-05, RC-07 | passed |
| P06-A20 | Restore-target disposal removes only registered resources and keeps readable evidence | RC-06 | passed |
| P06-A21 | Clean-source local candidate verified; local IDs not claimed as published digests | CD-01, CD-02; PI-01, PI-02 | passed; genuine main candidate `local-d04ea03cc35c` of `e34ea63`, `PUBLICATION_READY=1` refused |
| P06-A22 | Staging acceptance retained, staging disposed, identical artifacts promoted to local main with its data preserved; invalid eligibility rejected | CD-03, CD-04, CD-05; PI-03..PI-06 | passed; genuine staging accepted and disposed, same images promoted to the genuine local main (created at generation 1, so data preservation across a repeated promotion stays fixture evidence, CD-05) |
| P06-A23 | Main/active/candidate/rollback artifacts survive ephemeral disposal; changed/missing bytes detected; no broad pruning | CD-06; PI-03, PI-04 | passed; genuine candidate verifiable after staging disposal; changed and missing artifact bytes refused before promotion |
| P06-A24 | Preview/staging/main manifests rendered and validated with pinned schemas; strategy, worker/KEDA/migration policies and negatives | Outside the harness: `make check-deployment` and the render tests in `make check` | passed (`deployment-check/`) |
| P06-A25 | Clean-checkout onboarding and an executed capability-extension exercise using the documented commands | Outside the harness: onboarding and extension drill | passed (`onboarding/`, `extension-drill/`) |
| P06-A26 | Final fresh and retained runs with complete source-bound evidence; docs, warnings, P07 prerequisites and pt-BR report complete | FR-02, RT-03 and complete fresh and retained verdicts; `artifacts/evidence/v0.1.0/RELATORIO-P06.md` | passed on `064735e`; closed by the post-integration observations on `e34ea63` |

Contributions to the register above (local only; the remote parts keep their P07/P08 obligations): DX-01..DX-03 and DOC-01 (harness, reproducible startup, onboarding, extension, handoff); SEC-01..SEC-03, WS-01, WS-02 and MCP-01 (real local authentication, policy, approval and HTTP/MCP journey; WS-01 remote evidence stays pending); RUN-01..RUN-03 and AI-02 (local durability, timers, deduplication, deterministic bounded execution); OBS-01..OBS-03 and FIN-02 (local observability and durable accounting, no live usage); REC-01 (coordinated local logical restore and scoped restore-target disposal; the controller-aware remote procedure stays pending); REL-01, REL-02 and LIFE-01 (local candidate, configuration and ownership preparation only; no registry/GitOps rollout, remote rollback or study-project destruction). PLT-01..PLT-05, AI-01, SCL-01 and the cloud-cost gates keep their P07/P08 requirements.

## RDV2-WS-P07 cloud foundation gates (P07-A01..A29)

Source: the RDV2-WS-P07 prompt rev 1.0 (owner upload 2026-12-09, §10). PLT-01 ("new owned project") and PLT-03 ("private access, no public endpoint") are read through [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md): existing project `tmp-site`, RDV2-owned resources only, authenticated public HTTPS for tool UIs.

State on 2026-12-09: **`implemented`, not `verified`.** The foundation is applied in `tmp-site` and its gates are verified with cloud evidence. The owner integrated PR #15 into `main` (fast-forward `77a9683..5caf451`, 2026-12-09 15:46 UTC; [integration record](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/integration/integration.txt)), every Argo CD application now follows `main`, and the first main-derived candidate `main-5caf451449a4` is published. Three groups of gates stay open: the candidate carries no image scan and its descriptor does not bind provenance, platform and entrypoints (P07-A25); the application environment definitions for the cloud are not done (P07-A17, and the cloud halves of A14, A16, A20 and A22: the committed environment records and render inputs still carry the local origin, fixture digests and `pending` cloud values, and the lifecycle engine has no cloud realization); and the live model is proposed from documentation only (A27). Every required check is listed in [`ops/evidence/p07/manifest.txt`](../../ops/evidence/p07/manifest.txt) and accounted in [`checks.tsv`](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/checks.tsv); `go run ./ops/rdv2infra evidence -lock infra/gcp/study/target.lock.json` reports the verdict and succeeds only when nothing is blocked (2026-12-09, after the candidate: `PARTIAL`, 42 pass and 5 blocked: P07-C21, C24, C30, C46 and C47). Cloud evidence is recorded separately from offline tests.

| Gate | Scope (abridged) | State | Evidence and limits |
| --- | --- | --- | --- |
| P07-A01 | P06 verified and integrated; repo, main, checks read back | verified | Preflight: repository `1485075807`, private, `main` `77a9683`, checks green |
| P07-A02 | Exact project/number/account, billing, quotas, before-inventory, wrong target refused | verified | Preflight and apply record; every command behind the target guard; a mismatched project number stopped the first plan before any mutation; `TestGuardRefusesEveryMismatch` |
| P07-A03 | ADRs/profile reconciled with the owner's decisions | verified | ADR-0015 with amendments A1 (owner decision) and A2 (review corrections); decision record |
| P07-A04 | Dated incremental cost estimate and finite envelope | verified | `preflight/cost-estimate.md`; capacity profile |
| P07-A05 | Guarded idempotent bootstrap and private state bucket | verified | State bucket created by the guarded script and verified again with `--check`; tools and provider pinned with checksums |
| P07-A06 | Reviewed apply; observed one-node envelope | verified | 72 resources in two reviewed applies; the review corrections in two more (reserved NAT address and edge rules; the first stopped when Cloud Armor refused a capture group in rule 1000, which was fixed in Git and applied again); 73 resources; [final-state read-back](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/final-state/final-state.txt) |
| P07-A07 | Inventory reconciles with state; idempotent second plan; negatives | verified | "second plan: no changes" after the last apply (14:57 UTC); the destroy plan lists the 73 state resources and 32 objects outside state; `TestCheckPlan` |
| P07-A08 | CI federation restricted to repo/owner/workflow/ref/event | verified | Provider read back with the locked five-clause condition; any other condition refused by `TestCheckPlan` and `TestPublishWorkflowMatchesFederation`; the real publisher (run `48340472439` on `main`) exchanged its GitHub token through the federation without a key |
| P07-A09 | GKE workload identities and exact grants | verified | Per-namespace principals with named secret access, the `backups/main/` prefix condition, node service account with four logging and monitoring roles, no key, no public member. No Vertex grant exists; P08 adds it for `main` only |
| P07-A10 | ESO syncs the own secret, the foreign one is denied | verified | Probe A synced, probe B denied by IAM; `TestExternalSecretsMatchGrants`. Rotation is documented per secret and was not exercised |
| P07-A11 | Pinned controllers ready; scoped GitOps sync; read-only key | verified | Argo CD 3.6.4, ESO 2.15.0, KEDA 2.21.1 running at their pinned digests; 12 applications Synced/Healthy; deploy key `172610649` read-only |
| P07-A12 | Scoped delegation and publicly trusted HTTPS, verified from outside | verified | Four `NS` records for `rdv2` at Vercel, nothing else in the parent zone; wildcard certificate from Google Trust Services, TLS 1.3, TLS 1.1 refused, HTTP redirected |
| P07-A13 | Tool UIs over public HTTPS with real login; anonymous and wrong-role negatives | verified, with a limit | Operator login to Argo CD, Grafana, Temporal UI and the Keycloak console in the owner's browser; anonymous API calls get 401 or the login; forged tokens refused by the Temporal UI; Grafana no longer serves `/metrics`. After the edge change no code exchange failed (Keycloak events and load balancer log, [review-fixes](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/review-fixes/review-fixes.txt)); no new browser login was made after it. Limit: the viewer role was evaluated on the live Argo CD policy (no sync, delete or override) and pinned by configuration tests; no account of `rdv2-viewers` exists and none has signed in. Per-environment product logins are P08 |
| P07-A14 | Route, issuer and MCP resource coherent per environment; unknown host, admin path and unreleased hosts denied | implemented | Verified for what exists: unknown hosts fail, `master` and admin paths are denied on every other host, `main.rdv2.tmp.site` answers 404 without a release. Open: the environment records still name the local origin; the cloud origin, issuer and MCP resource per environment are not in the records |
| P07-A15 | Private nodes and data plane, policies, tested connectivity and cross-scope denial | verified | Private node, Dataplane V2, default-deny policies in the data namespaces; on the live cluster the allowed flow (Temporal UI to the `main` workflow engine) connects and three cross-scope connections to databases time out. `external-secrets`, `keda` and `rdv2-edge` have no policy of their own (residual) |
| P07-A16 | Database and tool topology, credentials and storage inventory | implemented | Realized and inventoried: platform Keycloak with PostgreSQL 18.7, the `main` workflow tier (Temporal 1.32.2 with PostgreSQL 16.16), LGTM, three volumes, eleven secrets. Open: the application database and the product identity provider of an environment are neither realized nor defined as cloud manifests |
| P07-A17 | Deterministic real cloud manifests, server dry-run, published digests, no pending inputs | open | Only the P06 offline render exists (`make check-deployment`); its inputs are fixtures and `pending` cloud values. Needs the published candidate and the cloud environment definitions |
| P07-A18 | Capacity scenarios fit the observed allocatable | verified | Profile sized from the observed node (7910m, 29074444Ki, 110 pods); foundation requests 2934m and 7740Mi; `TestCommittedProfileFitsEveryScenario`, `TestSlotsMatchTheSizedWorstCase` |
| P07-A19 | Admission refuses or queues overflow, stale and double reservations; main never displaced | verified | `TestReserveAndRelease`, `TestOvercapacityIsRefused`, `TestGCSLedgerStoreSerializesWriters`; the ledger object was created in Cloud Storage on 2026-12-09 14:56 UTC with the `main` reservation (incarnation 1), after a read that reported it absent |
| P07-A20 | Cloud lifecycle event contract, durable serialization, protections, evidence before delete | implemented | The event contract and its protections are the P06 engine (verified locally); serialized generation-conditional ledger writes are tested and the ledger is live. Open: no cloud realization of the engine's effects and no event adapter, so nothing was exercised against a cloud probe |
| P07-A21 | Argo CD ownership, pruning and finalizers; main and platform protected | verified | Projects as applied: named namespaces, empty `default` project, no application finalizer, stateful objects never pruned; `TestArgoProjectsAndApplications`, `TestStatefulObjectsAreNeverPruned` |
| P07-A22 | Rollout strategies, worker constraints, KEDA ownership, migration lock; rollback defined | implemented | Policies and their refusals are tested offline (P06, `internal/platform/deployment`). Open: the cloud profile that carries them is the A17 render |
| P07-A23 | Promotion disabled without an exact candidate, acceptance and authority | verified | The `main` application is locked by a deny window on the live project; `publication-ready` and the candidate eligibility checks fail closed on a wrong repository, registry, release id, digest binding, fixture or revoked source (`TestCheckPublication`, P06 candidate tests). No promotion command exists for the cloud and none was run |
| P07-A24 | Complete CI green on the real main source | verified | Job `check` of run `48340472439` on `main` `5caf451`: complete `make check` (lint, `govulncheck`, drift, tests) and `check-conventions`, exit 0, CHANGELOG entry present for `77a9683..5caf451`; the same source passed the hosted check run `48337412121` before the push |
| P07-A25 | Four images in the private registry, digests read back, provenance | implemented | Four indexes pushed by digest under the immutable tag `main-5caf451449a4` and read back on the device: one `linux/amd64` image and one attestation manifest (SPDX SBOM, SLSA provenance) each ([descriptor](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/candidate/main-5caf451449a4.yaml)). Open: no image vulnerability scan; the descriptor does not record provenance digests, platform, entrypoints, scan results or publication time, and `publication-ready` does not require them (P07-C46, C47) |
| P07-A26 | Main-derived descriptor passes `PUBLICATION_READY=1`; retention; cleanup dry run | verified | `make check-release RELEASE_VERSION=v0.1.0-rc.1 ... PUBLICATION_READY=1` passes on the published descriptor and another registry is refused ([check-release](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/candidate/check-release.txt)); immutable tags and keep policies read back; no tag or release created. The cleanup dry-run result has not arrived (Artifact Registry writes it only to Data Access audit logs, which are off in `tmp-site`): deletion stays disabled and the verification is pending |
| P07-A27 | Resource and cost inventory, backup prerequisites, restore capacity, live-model selection; no paid inference | implemented | Owned inventory and the dated estimate; actual billing is not observable yet (lag); backups bucket, grant and prefix condition; one restore slot in the profile; no Vertex call. Open: the live model is a proposal from the published price list, not confirmed against the API |
| P07-A28 | Scoped destroy plan and guard negatives; no final destroy | verified | Read-only destroy plan of the 73 study resources passes its policy (14:56 UTC); 32 objects outside state listed; `TestCheckDestroyPlan`, `TestCheckUnprotectPlan`. `destroy-study` was never executed |
| P07-A29 | Evidence manifest, documents, review corrections, pt-BR handoff | implemented | Required-check manifest with tested accounting, review record with a disposition per finding, runbook, ADR amendments, report. Closes with the gates above |

## Conditional or follow-on checks

| ID | Condition | Reporting rule |
| --- | --- | --- |
| FIN-03 | Budget alert requires a numeric threshold and account permissions | Verify when available; otherwise explicitly conditional/unconfigured. Never invent owner-approved dollars. |
| FIN-04 | Billing export/actual allocation requires access and billing records | Record configured/pending/blocked separately; delayed data is not a failed application meter. |
| LIFE-02 | Full project deletion occurs only after the owner requests/invokes it | Do not delete the environment to complete this milestone. Provide the safe command and later verify deletion/residuals. |
| CON-01 | A live external CRM/channel connector requires separate credentials and scope | Deferred by default. Synthetic contacts are labeled; no claim of RD/Salesforce/HubSpot integration. |
| PORT-01 | A second-cloud restore/deployment proves portability | Post-study roadmap; GCP deployment alone is insufficient. |

## Reference scenario

Use three synthetic identities controlled by the owner. The Tenant A operator selects a contact, asks for a follow-up, sees the versioned proposal and cost mode, approves the exact proposal revision, and sees one recorded follow-up after a short durable timer. The viewer cannot approve or access hidden fields. Tenant B cannot access Tenant A resources.

The same request can be initiated through the MCP test client, but approval remains on the explicit web-user path. The action creates a study record; it does not send real customer communications.

## Evidence standards

Code, comments and technical documentation are English; owner-facing assessments and report artifacts are pt-BR, regardless of file extension. Preserve identifiers and raw evidence.

- Use actual commands, project IDs, timestamps, release digests and result records.
- Do not paste tokens, state files, certificate private keys, credential-bearing connection strings or unredacted browser traces into evidence.
- A manually scaled pod does not prove automatic activation.
- A stopped/restarted workflow with a new execution ID does not prove durable resumption.
- A dump file does not prove restoration.
- Local success does not prove the GCP gate.
- Mock output does not prove live AI behavior or cost.

## Completion states

`VERIFIED`: all mandatory gates pass, conditional items are accurately reported, the handoff is complete, and the study remains available to the owner. Start/completion timestamps provide audit context only; there is no duration-based acceptance condition or late-completion classification.

`PARTIAL-BLOCKED`: useful implementation exists, but at least one mandatory gate is blocked or failing. List the exact missing access/input, the verified subset, and the next action. Do not relabel this as full completion.

`STUDY-DESTROYED`: a later owner-invoked lifecycle state with deletion evidence; code/evidence remain available outside GCP.
