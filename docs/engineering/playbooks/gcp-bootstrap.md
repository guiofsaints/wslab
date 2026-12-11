# Playbook — Bootstrap and Inspect the GCP Study

**Use when:** creating, inspecting, changing, or preparing to destroy the study infrastructure.

**Read:** [operations guide](../../operations/README.md), [study profile](../../platform/gcp-study-profile.md), [runbooks](../../operations/runbooks.md), [ADR-0015](../../architecture/adr/0015-cloud-study-target-topology-and-public-access.md).

1. Read `infra/gcp/study/target.lock.json` and create the untracked `target.private.json` next to it from `target.private.example.json` (operator account, study owner token). Verify the active account, project ID and number, and repository against it; every `make preflight|infra-*|destroy-*` target does the same and refuses a mismatch.
2. Resolve only the inputs the next operation needs. Record a bounded cost estimate; do not invent an approved budget.
3. Run `make preflight` (read-only), `make infra-bootstrap`, then `make infra-plan`. Inspect target IDs, resource counts, replacements, deletions and public exposure; the plan policy refuses most of them.
4. Apply only the reviewed saved plan (`make infra-apply PLAN=<file>`), one writer per state. Record outputs without secrets.
5. Verify with `make infra-verify` (no changes), then the cluster, workload identity and access steps of the runbook.
6. Report the result in the pull request or the external handoff.

Do not use a CLI default project as authority, bypass organization policy, create commitments, or expand nodes or services automatically. Destruction is a separate, owner-requested operation (`make destroy-plan`, `make destroy-study`) after retained evidence is exported.
