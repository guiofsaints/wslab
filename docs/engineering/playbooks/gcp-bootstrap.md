# Playbook — Bootstrap and Inspect the GCP Study

**Use when:** creating, inspecting, changing, or preparing to destroy the dedicated study infrastructure.

**Read:** [inputs](../../../PROJECT_INPUTS.md), [study profile](../../platform/gcp-study-profile.md), [runbooks](../../operations/runbooks.md).

1. Read execution status and the exact ownership record. Verify account, generated project ID/number, repository and environment.
2. Resolve only inputs needed by the next operation. Record the bounded regional cost estimate; do not invent a numeric approval.
3. Run preflight and the explicit bootstrap/foundation plan. Separate project/backend bootstrap from cluster-dependent tool installation.
4. Inspect target IDs, resource counts, destructive changes and public exposure. Use one writer/apply for the state.
5. Apply only within the scoped new study. Record outputs without secrets.
6. Verify private IAM access, workload identity, resource limits and a repeat plan.
7. Link evidence to acceptance IDs and record the next task.

Do not use the CLI's default project as authority, bypass organization policy, create commitments, or expand nodes/services automatically. Do not delete the project just because the build finished. Destruction is a later exact-target operation with an external evidence export.
