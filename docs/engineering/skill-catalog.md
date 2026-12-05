# Engineering Skill Catalog

**Status:** Portable procedure specifications. These documents are not installed personal skills and do not assume a particular coding-agent vendor or automatic discovery mechanism.

## Canonical procedures

[AGENTS.md](../../AGENTS.md) directs the implementation agent to load the relevant Markdown procedure explicitly. The canonical content lives in `docs/engineering/playbooks/`; a runtime-specific skill wrapper may be added later after its loading behavior is tested. Keep the procedure authoritative and avoid conflicting copies.

| Playbook | Load when | Required outcome |
| --- | --- | --- |
| [GCP bootstrap](playbooks/gcp-bootstrap.md) | Preparing local CLIs, the new project, private repository, infrastructure or access | Identified environment, recorded estimate, reproducible infrastructure and trusted localhost access |
| [Capability, API and MCP](playbooks/capability-api-mcp.md) | Implementing the reference capability, web experience or tool interface | One authorized business operation shared by API and real MCP, with tenant/permission checks |
| [Release and recovery](playbooks/release-recovery.md) | Publishing, promoting, reverting, backing up or restoring | Immutable release evidence and a demonstrated recovery path |
| [Observability and FinOps](playbooks/observability-finops.md) | Instrumenting execution, configuring the study dashboards or measuring consumption | Correlated operational signals and durable, clearly labeled usage/cost records |
| [Evidence and handoff](playbooks/evidence-handoff.md) | Closing a task, resuming work or handing over the environment | Acceptance-linked observations, current status and explicit limitations |

## Execution rules

Load only the procedure needed for the active task, plus its referenced contracts. Each procedure should identify its prerequisites, bounded steps, expected evidence and recovery behavior. Procedures must follow the project decisions and actual execution authority; they cannot grant cloud permissions or override user instructions.

Use [the engineering harness](agent-harness.md) for the common working loop, [the delivery plan](../delivery/implementation-plan.md) for ordering and [acceptance](../delivery/acceptance.md) for completion. A procedure describes how to obtain evidence; it is not itself evidence that the operation happened.

The catalog concerns agents building rdv2. Product tools, authorization policies and Maestro definitions remain separate versioned application assets. Adding a playbook does not expose its shell or infrastructure actions to the product runtime.
