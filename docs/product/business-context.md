# Business context and product requirements

**Status:** specification. **Project:** `rdv2`, a new, private, disposable GCP study to complete as soon as possible without sacrificing quality, with no fixed delivery deadline or duration target. The owner operates it with synthetic data. It is not the commercial MVP.

Consult the [source register](../reference/sources.md), [GCP study profile](../platform/gcp-study-profile.md), and [acceptance matrix](../delivery/acceptance.md) for evidence, deployment boundaries, and completion criteria.

## Product intent

Nova RD's longer-term direction is a greenfield agentic platform for marketing, sales, and customer service. Conversation is the primary interaction. People, agents, and applications share customer context and coordinate work through a harness called Maestro. Business capabilities can be implemented internally or supplied through integrations. The team uses the platform itself as customer zero. [SRC-M, pp. 1–2; SRC-O, pp. 1–3; SRC-A]

The study validates one foundation: an authenticated person requests a customer-service follow-up, approves or rejects it, and inspects execution. External CRM integrations are deferred; synthetic contacts remain visibly identified as fixtures.

## Stable business requirements

These describe product direction, not implemented study features.

| ID | Requirement | Source |
| --- | --- | --- |
| BUS-001 | Support marketing, sales, and customer-service outcomes on a greenfield platform. | SRC-M p. 2; SRC-O p. 1 |
| BUS-002 | Use conversation as the primary interface; add conventional screens when they improve the task. | SRC-M p. 1; SRC-O p. 2 |
| BUS-003 | Minimize setup before first value and let customers control agent autonomy. | SRC-M p. 1 |
| BUS-004 | Coordinate humans, agents, and applications across durable journeys. | SRC-O p. 2; SRC-A |
| BUS-005 | Integrate with existing RD, TOTVS, competitor, and third-party systems. | SRC-M p. 2; SRC-O p. 2 |
| BUS-006 | Expose business functionality through API and MCP contracts; record product exceptions. | SRC-M p. 2; SRC-A |
| BUS-007 | Personalize agents, applications, and data without per-customer code forks. | SRC-A; SRC-M p. 1 |
| BUS-008 | Reuse common capabilities across domains through explicit contracts. | SRC-A |
| BUS-009 | Maintain coherent customer data, history, knowledge, and memory with provenance. | SRC-M p. 2; SRC-A |
| BUS-010 | Apply identity, permissions, privacy, and audit to people, agents, and applications. | SRC-A |
| BUS-011 | Measure and limit consumption per account and agent, with a path to charging. | SRC-A |
| BUS-012 | Make the engineering team customer zero and support agentic development. | SRC-M p. 2; SRC-O p. 3 |
| BUS-013 | Automate infrastructure, deployment, and verification from the beginning. | SRC-M p. 2 |
| BUS-014 | Measure agent outcomes and test the proposed efficiency advantage. | SRC-M p. 2; SRC-O p. 3; SRC-A |
| BUS-015 | Record deliberate debt and make responsibilities and decisions explicit. | SRC-M p. 1; SRC-O p. 3 |

## Source ambiguities to preserve

| Decision | Evidence | Working treatment |
| --- | --- | --- |
| Revenue metric | SRC-M p. 1 combines MRR and accumulated revenue; SRC-O p. 1 states R$20 million revenue in 2027. | Keep the financial definition open. Study usage records are not commercial invoices. |
| Launch dates | SRC-O p. 1 refers to March/Q1, while p. 2 schedules the official market reveal in April. | Separate technical readiness, beta, commercial availability, and announcement. |
| First audience | SRC-O p. 1 emphasizes TOTVS; p. 3 prioritizes RD leads and former customers first. | The study does not choose the commercial audience. |
| Mandatory screens | SRC-A specifies screen + API + MCP; SRC-M p. 1 makes static screens conditional. | Deliver the smallest conversational and approval interface. |
| Universal connectivity | SRC-A places the agnostic Sales Cloud/Reclame Aqui/HubSpot example outside an H1 milestone. | Build replaceable interfaces now; do not claim universal connector coverage. |

## Interpretation boundaries

The HTML is a functional draft: “new” means diagram additions, not delivered software. Calendar integration is hypothetical; signed proposals are illustrative. Audience sizes are not load forecasts. [SRC-A; SRC-O, pp. 1–3]

Efficiency claims require comparable tasks, quality, latency, full cost, and human-rework measurements. A module folder also does not establish an independently deployable PBC. [SRC-M p. 2; SRC-C]

Governance separates business, product/design, architecture/reliability, and AI. Study defaults do not settle unresolved commercial decisions. [SRC-O p. 3; current user scope]
