# Requirement traceability

**Every mapped requirement is currently planned.** Gate references describe intended verification, not passed tests. Use the exact gates in [acceptance](acceptance.md), tasks in the [implementation plan](implementation-plan.md), and observed results in the [evidence index](../execution/evidence-index.md).

## Business intent to reference implementation

The full requirements and sources are in [business context](../product/business-context.md). Every row is a partial study demonstration or a deferred product requirement; none establishes complete product coverage.

| Requirement | Acceptance gates | Tasks | Study coverage / remaining vision |
| --- | --- | --- | --- |
| BUS-001 Domains | WS-01 | T04, T06, T08 | One follow-up; other domain journeys deferred. |
| BUS-002 Conversation | WS-01 | T06, T08 | Request/approval UI; complete conversational experience deferred. |
| BUS-003 Autonomy | AI-02, SEC-03 | T05 | Bounded agent plus mandatory human approval; configurable policies deferred. Local contribution RDV2-WS-P04 (P04-A08, A16..A18): web-only approval authority, durable attempt budgets and deadlines with the deterministic `mock` model; live AI-01/AI-02 remains open. Local contribution RDV2-WS-P05 (P05-A03..A13): aggregate token reservations before every model call, a trusted `ToolInvoker`, fenced attempts that stay spent across worker crashes, and a fail-fast single live permit; Vertex adapter verified only against local fixtures. |
| BUS-004 Orchestration | RUN-01, RUN-02, RUN-03 | T05, T08 | One durable journey; general orchestration deferred. Local contribution RDV2-WS-P04 (WS-A05, RUN-01..03, SEC-03): Temporal-backed follow-up journey with outbox, approval wait, expiry, scheduled effect and crash/restart recovery, acceptance P04-A01..A24 and correction gates P04-C01..C12 in the [evidence index](../execution/evidence-index.md); remote RUN evidence and KEDA (SCL-01) remain P06-P08. Local contribution RDV2-WS-P05 (P05-A04, A08, A12..A14, A22): the P04 journey keeps its deadlines, single effect and replay fences under worker crashes, database outages and a telemetry outage. |
| BUS-005 Coexistence | WS-02, CON-01 | T04, T08 | Contracts only; CON-01 and live CRM connectors deferred. |
| BUS-006 API/MCP | WS-02, MCP-01 | T04, T08 | One capability and verified client profile; broader catalog deferred. Local contribution RDV2-WS-P03 (WS-A02/A03/A04): `contacts_get` over a real authenticated MCP client profile, acceptance P03-A01..A16 in the [evidence index](../execution/evidence-index.md); remote MCP-01 evidence remains P06-P08. |
| BUS-007 Personalization | AI-01, AI-02 | T05, T08 | Versioned agent definition; configurable builders/custom objects deferred. |
| BUS-008 Shared capabilities | DX-01, WS-02 | T01, T04, T08 | Public module boundary; shared business engines deferred. |
| BUS-009 Customer context | SEC-02, REC-01 | T04, T09 | Synthetic contacts and recovery; full CRM/knowledge/memory deferred. Local contribution RDV2-WS-P06 (P06-A18..A20; verified 2026-12-08, passed on `064735e`; genuine main on `e34ea63`): coordinated backup of every inventoried database and an isolated restore check with scoped target disposal; the remote REC-01 procedure stays with P07/P08. |
| BUS-010 Identity/privacy | PLT-04, SEC-01, SEC-02, SEC-03 | T03, T04, T05 | Concrete isolation/approval checks; complete privacy lifecycle deferred. Local contribution RDV2-WS-P06 (P06-A04..A07; verified 2026-12-08, passed on `064735e`; genuine main on `e34ea63`): concurrent A/B local environments with token, data, workflow and storage separation checks. |
| BUS-011 Consumption | FIN-02, AI-02 | T05, T06 | Durable usage and limits; commercial charging deferred. Local contribution RDV2-WS-P05 (P05-A07, A16..A18, A21): append-only usage ledger, `GET /api/v1/usage` with truthful unknown/partial cost and cost per success; no live cost measured. |
| BUS-012 Customer zero | DX-02, WS-01 | T01, T06, T10 | Owner-operated reference experience; organization-wide adoption deferred. |
| BUS-013 Automation | DX-03, PLT-02, REL-01 | T02, T04, T07 | One reproducible deployment path; broader fleet automation deferred. Local contribution RDV2-WS-P06 (P06-A08..A14, A21..A24; verified 2026-12-08, passed on `064735e`; genuine main on `e34ea63`): event-driven local preview/staging lifecycle with guarded teardown, a verified local candidate promoted to local main, and offline-rendered deployment manifests; no registry publication or GitOps rollout. |
| BUS-014 Outcomes | AI-01, OBS-02, FIN-02 | T05, T06, T08 | Observable live execution; comparative efficiency claims unproven. Local contribution RDV2-WS-P05 (P05-A19..A23): one execution is traceable across API, dispatcher, worker, tool and model spans, logs and metrics in a local LGTM bundle; live execution still unproven. |
| BUS-015 Explicit debt | DX-02, DOC-01 | T00, T01, T10 | Decision/status records; unresolved business decisions remain open. |

## Explicit user delivery requirements

| Requested foundation | Acceptance gates | Tasks |
| --- | --- | --- |
| New private GCP study, self-hosted tools, quality-gated completion without a fixed timeline | PLT-01, PLT-02, PLT-03, PLT-04, PLT-05, DOC-01 | T00, T02, T03, T10 |
| Repository, packages, local development, engineering harness/skills playbooks, docs | DX-01, DX-02, DX-03, DOC-01 | T01, T04, T10 |
| Web, API, MCP, capability and minimal design | WS-01, WS-02, MCP-01 | T04, T06, T08 |
| Authentication and authorization | SEC-01, SEC-02, SEC-03 | T04, T05, T08 |
| Product harness and durable execution | AI-01, AI-02, RUN-01, RUN-02, RUN-03 | T05, T08 |
| Health, monitoring, OpenTelemetry | OBS-01, OBS-02, OBS-03 | T06, T08 |
| FinOps | FIN-01, FIN-02; FIN-03 and FIN-04 conditional | T00, T02, T05, T06 |
| Release, deployment, rollback and restore | REL-01, REL-02, REC-01 | T07, T09 |
| Selective scale to zero | SCL-01 | T05, T08 |
| IaC and portability direction | PLT-02; PORT-01 deferred | T02, T10 |
| Destruction support | LIFE-01; LIFE-02 owner-invoked later | T10 |

RDV2-WS-P07 (2026-12-09) maps its cloud foundation gates P07-A01..A29 to PLT-01..05, SEC-01..03, REL-01, REC-01, FIN and DOC rows in [acceptance](acceptance.md#rdv2-ws-p07-cloud-foundation-gates-p07-a01a29): the foundation is applied in `tmp-site` and the tool UIs are verified; application rollout, promotion, live inference, KEDA scaling and remote restore stay with P08. RDV2-WS-P06 (2026-12-08) maps its local gates P06-A01..A26 to these rows in [acceptance](acceptance.md#rdv2-ws-p06-local-gates-p06-a01a26); the remote parts stay with P07/P08. T08 integrates remote evidence; T09 proves rollback/restore; T10 determines the final claim. Conditional items do not become mandatory by implication. A missing mandatory gate produces `PARTIAL-BLOCKED`; completion is determined by verified evidence, regardless of elapsed delivery time. Follow the [roadmap](../product/product-roadmap.md) for deferred scope.

## Application stack and foundation ownership

SRC-UFOUNDATION and SRC-USTACK refine the delivery into a reusable local/cloud foundation with Go ports/adapters, pnpm/Next.js web and repeatable capability onboarding. DX-01/02/03, WS-01/02, MCP-01 and DOC-01 carry this evidence; the existing mandatory gate set remains intact. Technical docs/code/comments are English; owner-facing reports and assessments are pt-BR. See [the stack](../architecture/technology-stack.md).
