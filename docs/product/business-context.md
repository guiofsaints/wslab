# Business context and product requirements

**Status:** the reference domain behind the Walking Skeleton. It runs with synthetic data only. It is not a product; the requirements below describe the kind of platform the skeleton is shaped for, and only the reference journey is implemented ([architecture](../architecture/overview.md)).

## Reference domain

wslab (Walking Skeleton Lab) assumes a greenfield agentic platform for marketing, sales and customer service. Conversation is the primary interaction. People, agents and applications share customer context and coordinate work through a harness called Maestro. Business capabilities can be implemented internally or supplied through integrations, and the engineering team uses the platform itself as customer zero.

The skeleton validates one foundation: an authenticated person requests a customer-service follow-up, approves or rejects it, and inspects execution. External CRM integrations are deferred; synthetic contacts remain visibly identified as fixtures.

## Stable reference requirements

These describe the direction the foundation must not block, not implemented features.

| ID | Requirement |
| --- | --- |
| BUS-001 | Support marketing, sales, and customer-service outcomes on a greenfield platform. |
| BUS-002 | Use conversation as the primary interface; add conventional screens when they improve the task. |
| BUS-003 | Minimize setup before first value and let customers control agent autonomy. |
| BUS-004 | Coordinate humans, agents, and applications across durable journeys. |
| BUS-005 | Integrate with existing CRM, ERP and third-party systems through replaceable adapters. |
| BUS-006 | Expose business functionality through API and MCP contracts; record product exceptions. |
| BUS-007 | Personalize agents, applications, and data without per-customer code forks. |
| BUS-008 | Reuse common capabilities across domains through explicit contracts. |
| BUS-009 | Maintain coherent customer data, history, knowledge, and memory with provenance. |
| BUS-010 | Apply identity, permissions, privacy, and audit to people, agents, and applications. |
| BUS-011 | Measure and limit consumption per account and agent, with a path to charging. |
| BUS-012 | Make the engineering team customer zero and support agentic development. |
| BUS-013 | Automate infrastructure, deployment, and verification from the beginning. |
| BUS-014 | Measure agent outcomes and test the proposed efficiency advantage. |
| BUS-015 | Record deliberate debt and make responsibilities and decisions explicit. |

## Interpretation boundaries

The skeleton does not choose a commercial audience, revenue metric or launch plan. Usage records are not commercial invoices. Calendar integration is hypothetical; signed proposals are illustrative.

Efficiency claims require comparable tasks, quality, latency, full cost, and human-rework measurements. A module folder also does not establish an independently deployable PBC.

Governance separates business, product/design, architecture/reliability, and AI. Skeleton defaults do not settle commercial decisions.
