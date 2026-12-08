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

Local contributions are recorded per prompt and do not change a row above to `verified`: RDV2-WS-P03 (MCP-01, WS-02 locally) and RDV2-WS-P04 (RUN-01..03, SEC-03 and the local part of AI-02 with the deterministic `mock` model; mapping in the P04 prompt §12.2 and the [evidence index](../execution/evidence-index.md)), and RDV2-WS-P05 (the local parts of AI-02, OBS-01..03 and FIN-02: bounded Maestro accounting, usage ledger and read, and a local OTel/LGTM stack; gates P05-A01..A26 in the [P05 prompt](../../prompts/RDV2-WS-P05.md) §10; the Vertex adapter is locally verified against transport fixtures and live Vertex was not executed, so AI-01 and the remote observability and FinOps obligations stay with P06-P08). The post-integration review reopened P05 (RDV2-WS-P05-CORRECTIONS, findings F01-F04 against A09, A10, A23, A25 and A26): the correction gates P05-C01..C10 (prompt §5) supplement P05-A01..A26; they passed on `6de8264`, and again on `15bfe1f` after the owner review of PR #10 reopened F01/F04 (schema-6 reservations of a pre-`00006` worker, fixed by migration `00008`) and F03 (redaction acquisition failures, the unexamined raw export fragment and ignored response-body read errors) (results in the evidence index), so P05 is `verified` again in its local scope. RUN-02 asks for a remote timer; the P04 timer and the real 300-second expiry ran on a local engine only. The PR #6 review reopened P04 (RDV2-WS-P04-CORRECTIONS): the correction gates P04-C01..C12 (prompt §5) supplement P04-A01..A24; they and the affected parent criteria passed on `cda0c0e` (results in the evidence index), so P04 is `verified` again in its local scope. SCL-01 (KEDA) and live AI-01 are not covered.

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
