# RDV2-WS-P04-CORRECTIONS — Durable Journey Review Fixes

| Field | Value |
| --- | --- |
| Prompt ID | RDV2-WS-P04-CORRECTIONS |
| Revision | 1.0 |
| Prepared | 2026-12-06 · America/Sao_Paulo |
| Method | Guided Engineering, ROADMAP.md §2 |
| Purpose | Correct the reviewed P04 implementation and complete its missing acceptance evidence |
| Existing PR | https://github.com/guiofsaints/rdv2-lab/pull/6 |
| Existing branch | feat/rdv2-ws-p04-durable-journey |
| Reviewed head | 542af6c93fdf1bdf13485fe65a8503dce75a09cb |
| Observed base/main | cfe26c737be7ecb099e7f27b58cddfbe873bfe25 |
| Intended repository path | prompts/RDV2-WS-P04-CORRECTIONS.md |
| Parent specification | prompts/RDV2-WS-P04.md; preserve P04-A01 through P04-A24 |
| Initial state | P04 implemented, review findings open; unconditional verified status needs correction |
| Deliverable | Corrected, checked, reviewable P04 change with new evidence and a pt-BR report |
| Boundaries | Local study, deterministic mock, one internal persisted effect; P05 not started |

This is an executable corrective assignment. Preparing this file does not implement the corrections, certify verification, merge the PR or authorize cleanup.

## 1. Assignment and working agreement

Act as the lead/principal engineer for the existing RDV2 repository. Continue the P04 implementation on the existing PR branch. Resolve review findings F01–F06, complete the missing real-runtime portions of A05/A15, repair the retained schema divergence and correct the relevant evidence-harness weaknesses.

The original P04 specification remains in force. This prompt narrows the work to review corrections; it does not restart P04 or create a new roadmap phase.

Use the Guided Engineering loop:

1. Recover actual context and record assumptions → verify repository, branch, source, environment ownership and evidence.
2. Reproduce each defect with a focused failing check → verify the intended failure, not a broken harness.
3. Implement the smallest responsible change → verify the regression and affected boundaries.
4. Complete the missing real fault experiments → verify identities, counts, deadlines and budgets before/after.
5. Review independently, update documentation and report → verify every claimed result has source-bound evidence.

Write code, comments, technical documentation, prompts, commits and CHANGELOG in English. Write conversation, review assessments and report artifacts in pt-BR.

State assumptions and material implementation choices before coding. Inspect the checkout and primary sources to resolve uncertainty first. Ask only when a missing input changes authority, ownership, scope, an accepted architectural decision or an irreversible action. Continue independent authorized work while one operation is blocked. Do not repeatedly ask permission for the local implementation, tests and documentation already requested.

Every changed line must trace to a finding, missing acceptance proof or directly affected contract. Preserve existing style and unrelated work. Do not introduce a general recovery framework, a workflow inbox, another engine, speculative configuration or unrelated refactoring.

Follow the existing repository workflow and applicable commit/push authorization. Prepare a concrete checked result before any genuinely required final approval. Do not infer authorization to merge main, rewrite published history, create a release, publish external review comments, prune resources or delete volumes. No P05, cloud rollout, real-model inference or external business messages.

## 2. Recover the baseline

The PR was rechecked while preparing this prompt: open and unmerged at the head above, with the listed base. These are historical observations. Re-read current remote and local state when executing; inspect intervening changes rather than resetting to the reviewed SHA.

Read:

- AGENTS.md and applicable nested instructions; ROADMAP.md; CONTRIBUTING.md.
- docs/execution/status.md and docs/execution/evidence-index.md.
- prompts/RDV2-WS-P04.md.
- REVISAO-PR06-P04.md and the owner-provided RELATORIO-P04.md when available. This prompt includes all actionable findings so a missing external copy is not a blocker.
- .agents/skills/rdv2-repository-workflow/SKILL.md, .agents/skills/committing-with-commitlint/SKILL.md, config/repository-conventions.json and ADR-0014 including A2 before Git mutations.
- The affected ADR-0006, ADR-0010, ADR-0011 and ADR-0013 amendments; the current database/runtime/identity contracts.
- The source and tests listed in §8, plus Makefile, ops/rdv2.sh, ops/evidence/p04-evidence.sh and config/versions.lock.yaml.

Inventory HEAD, dirty changes, worktrees, local environments, owned volumes, image/source identities and the selected test environment. Use explicit environment selection and preserve the selected private entry. Reuse an appropriate owned environment; provision a distinct task-owned test environment when needed without deleting an existing one. Label reconstructed fixtures honestly.

The original complete make check passed on source 3381411a332e75d8d1c1ead8d3575560eadc665c in run 47693635922. The recorded runtime source was 7e9bdc5db6bca73d99c9a588ffc3e62ea4bb6194. These are useful prior evidence, not proof of the new corrections.

At the start, change the current P04 summary to an accurate in_progress/implemented state with review blockers. Preserve historical verification records. Do not mark all A01–A24 verified while mandatory corrective gates remain open.

## 3. Invariants to preserve

- PostgreSQL owns business identity, command deduplication, immutable proposals, decisions, deadlines, attempt budgets and effect uniqueness.
- Temporal owns durable orchestration; use the existing environment-scoped engine, namespace, queue, workflow type and ID.
- Keep the current released dependency pins. Fix the enum handling without an unrelated SDK upgrade.
- Preserve explicit reject-duplicate/FAIL start policies, durable deduplication beyond history retention, lease fencing and finite attempts.
- Keep the 300-second approval window, original preparation deadline, durable 3 model / 3 tool / 6 total bounds and existing per-call limits. No recovery operation resets them.
- The same authorized human may request and approve, but approval still requires the registered web-client boundary. MCP, model and service actors cannot approve.
- Preserve current initiator/approver authority and the original delegation ceiling before the effect.
- No new run, proposal, approval or effect may be created by reconciliation. A committed terminal business result remains unchanged.
- Preserve HTTP/MCP parity and the existing public contracts. Regenerate clients only when a real schema change requires it.
- Keep workflow code deterministic and replay-compatible. Put fault coordination at the relevant adapter/activity boundary, not nondeterministic operations in workflow code.

## 4. Corrective implementation tasks

### T01 — F01: refuse reconciliation of active or unverifiable runs

Observed defect: apps/worker/cmd/worker/main.go uses WorkflowExecutionStatus_name, which yields WORKFLOW_EXECUTION_STATUS_RUNNING, then compares it with the string Running. This makes diagnose recommend reconciliation for healthy runs and allows reconcile to persist workflow_finalization_failed while a run is active.

Requirements:

- Use the typed Temporal status for control flow; format text only for output.
- Permit mutation only after verifying the execution/run identity and a recognized closed status compatible with this workflow.
- Refuse RUNNING, PAUSED, UNSPECIFIED, unknown enum values, NotFound, mismatched identity and failed engine inspection.
- P04 does not use Continue-As-New: do not treat CONTINUED_AS_NEW as evidence that the whole execution has stopped. Refuse it unless an explicitly supported, verified chain policy exists; do not introduce that feature here.
- Preserve an already committed terminal application result, including when Temporal history is unavailable.
- Keep diagnostic recommendations consistent with the actual reconciliation guard.

Verification: reproduce the current defect, then prove refusal for awaiting_approval and scheduled runs. Check that state, decision, audit events, effect and business budgets remain unchanged. Cover the safe closed-run case and unrecognized/unverifiable states with focused tests; no need to create every state on a live engine.

### T02 — F02/F06: bind accepted starts and recover missing bindings by exact ID

Observed defects:

- The dispatcher discards the returned WorkflowRun; verifyExisting does not persist its ID.
- Only the workflow's first RecordWorkflowRun activity binds the run.
- If application PostgreSQL remains down through binding and failure-recording retries, the engine closes but the application remains requested with workflow_run_id NULL.
- NonterminalWithRun excludes those rows. Reconcile also scans only the first 1,000 open rows instead of querying the requested ID.

Requirements:

1. Close the accepted-start/binding/ACK gap. For new delivery, record or recover the exact matching run identity before treating the outbox command as delivered. Handle both successful start and AlreadyStarted after an uncertain response. Keep the activity binding compatible and idempotent.
2. Recover existing delivered commands whose execution already has a NULL runId. New-delivery prevention alone does not repair this reachable legacy state.
3. Query reconciliation targets directly by executionId and the trusted environment. Include the terminal and unbound cases. Never return not_open merely because a row was excluded by a filter or list limit.
4. If runId is missing, discover the engine evidence through the persisted, deterministic workflow ID and verify all relevant identity: configured environment/namespace, execution/workflow identity, workflow type, queue, request hash and any recorded run binding. Do not blindly trust the latest run, a caller-supplied namespace or a matching hash alone.
5. Refuse ambiguous, absent, foreign or unverifiable engine evidence. Persist a discovered binding only after validation; require a verified closed run before recording a failure. Never overwrite an existing different binding.
6. Audit lease/dead-letter interaction so a known accepted matching start is not discarded merely because its acknowledgement or binding was uncertain. Preserve finite delivery attempts and fenced state changes; do not reset counters or introduce unbounded retries.
7. Return an already terminal result unchanged. Clearly distinguish an absent target, queued start, healthy active run, missing evidence and a closed run needing projection repair.
8. Keep diagnostic listing bounded and disclose truncation. Expose the relevant discrepancy through make status or its explicitly integrated bounded diagnostic, as required by the parent prompt.

Verification has separate prevention and repair cases:

- **Prevention:** pause a worker, accept the start, interrupt application DB availability at the actual binding/ACK boundary, resume and recover. On corrected code, prove that a delivered command cannot leave an unrecoverable NULL binding.
- **Legacy repair:** create the old delivered + NULL-run state using the old implementation or a clearly labeled, controlled fixture tied to a real matching engine run. Exhaust binding/finalizer retries where applicable, restore the DB, detect the discrepancy and reconcile twice.
- **Lost acknowledgement:** cover a start already accepted by Temporal with ACK lost, including recovery when the run has since closed.
- **Exact lookup:** demonstrate that target selection is independent of its position in an open-execution list; this does not require 1,001 real workflows.
- Include a foreign-environment target and preserve terminal success without requiring retained engine history.

Do not demand the old NULL-state reproduction sequence remain identical after prevention is fixed; record why the corrected path cannot reach that state. Recovery of already existing rows still needs separate proof.

### T03 — F03: open an existing execution in the browser

Observed defect: FollowupPanel initializes executionId only in local state and only sets it from its own successful POST. Reload/relogin loses the reference, and an MCP-created execution cannot be opened for approval in the UI.

Provide the smallest explicit way to open an existing execution, such as a UUID control or a safe URL reference. No inbox, list endpoint or notification system is needed.

The identifier conveys no authority. Fetch through the generated API client and existing authenticated session; enforce current tenant/action/resource access on the API. Do not store tokens, instructions, proposal content or approval credentials in URLs or browser storage. Preserve logout/tenant/unmount invalidation and discard late responses.

Verification: a real MCP client creates the request; an authorized human opens its returned ID in the actual browser interface and approves there. Reload and logout/relogin must allow opening the same ID, proposal and original deadline. A foreign-tenant ID must expose no private data. Direct HTTP with a web-audience token remains a useful API test, not the browser proof.

### T04 — F04/F05: preserve replay observation and rotate changed drafts

Observed defects:

- Resubmission after the first successful 202 increments the request sequence, invalidates polling, clears view and assigns the same executionId. Because polling dependencies do not change, observation never restarts.
- Editing contactId in the parent does not clear the intent key, whereas editing instruction/minutes does. A new contact is submitted with the old requestId and correctly receives idempotency_conflict.

Requirements:

- Preserve or restart observation of the same execution on an idempotent replay.
- Separate request-response invalidation and polling lifecycle enough to prevent a valid replay from stranding the screen.
- Keep requestId and dueAt stable for the same intended command.
- Include contact changes in draft identity; a changed intended command gets a new key.
- Keep old-session, old-tenant and superseded-intent responses from replacing newer private state.

Verification:

- Receive the first 202, render the proposal, resend unchanged, keep the same ID and continue through approval to terminal result.
- Reopen or resend a terminal execution without losing its result.
- Retain the existing lost-response test.
- Submit two valid requests changing only contactId; assert distinct keys and correct contacts.
- Retain the relevant logout and tenant-change late-response regressions.

Do not repair this by hiding the resend button, disabling idempotency, automatically changing dueAt on retries or using arbitrary refresh loops.

### T05 — Complete real-runtime A05 and the missing half of A15

Keep existing tests; add focused experiments at the actual missing boundaries.

| Gate | Required boundary | Required recovery proof |
| --- | --- | --- |
| P04-A05 | Temporal has accepted the real start; outbox acknowledgement has not committed | Interrupt the dispatcher, replace it, reclaim/redeliver correctly; same execution and run, matching-identity recovery, one start outcome, no duplicate effect |
| P04-A15 effect boundary | Effect + success + audit transaction has committed; the activity completion has not reached Temporal | Interrupt the worker, replace it, allow activity retry; same followupId, effect count 1, no duplicate business success event, no success regression or new budget |

Use a small test-only barrier that confirms the boundary was reached before interrupting the process. Record the confirmation and interrupted process identity. A fixed sleep, sequential service calls, a fake engine or redelivery after terminal completion alone does not satisfy these experiments.

Keep hooks inaccessible from public HTTP/MCP requests and inactive in ordinary execution. Prefer the existing test harness and narrow injection points; do not create a public debug control plane. Avoid breaking replay determinism.

Preserve the separate A15 DB-outage/finalizer-exhaustion proof. For each experiment, capture source/release, environment, execution/run/command IDs, pre/post states, effect IDs/counts, deadlines and business attempt counters. Temporal activity retries may increase; that must not be confused with resetting durable business budgets.

### T06 — Repair retained schema divergence additively

The report says local-dev applied an earlier 00003 without the final composite foreign keys. The two proof environments have the final schema. Inspect actual volumes and constraint definitions before acting; do not assume the old volume exists in this executor.

Allocate the next migration from the real checkout. Do not edit applied 00003 again or recreate an existing volume to make the problem disappear.

The additive repair must:

- Work on the earlier schema missing the constraints and the final schema that already contains them.
- Check effective constraint definitions, not merely matching names or migration version numbers.
- Validate the required execution/decision relationships and preserve existing rows, ownership and grants.
- Fail with a useful bounded diagnostic if existing data violates the constraint. Do not silently delete, rewrite or fabricate that data.
- Remain safe on repeated startup/migration execution.

Verify an old-schema fixture upgraded in place, an already-final schema and a fresh schema. Inspect the effective constraints and run negative cross-execution association tests. When the real local-dev volume is accessible and owned, apply the non-destructive repair and document preservation; if absent, label the fixture reconstructed and report the actual limitation.

Keep the scope to this concrete schema discrepancy. A general schema-drift system or full readiness redesign is unnecessary.

### T07 — Correct the evidence harness and documentation

In ops/evidence/p04-evidence.sh:

- Assert preserved application state and effect count after down/up; printing them is insufficient.
- Distinguish a truly absent environment from a failed baseline snapshot. Unexpected snapshot failure must fail the relevant step.
- Permit only documented additive upgrade differences. Do not ignore whole categories of membership actions, migration records or MCP scopes and thereby hide removals/mutations.
- Preserve the Keycloak-outage regression switch and real failure propagation.
- Add focused negative self-tests for the corrected checks.
- Freeze the script/source while each evidence run is active. If it changes, end that attempt, preserve it and run the final version cleanly.

Update only affected current documentation: status, evidence index, recovery commands, acceptance/traceability and CHANGELOG. Amend ADRs only for a material decision. Preserve old evidence and label new corrective evidence distinctly.

Use a correction subdirectory such as:

artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections/<environment-id>/

Keep P04-A01–A24 stable. Do not rename old failures into successes or claim an API-only test proves browser interaction.

## 5. Corrective acceptance matrix

These correction IDs supplement, rather than replace, P04 acceptance.

| ID | Required result | Mapping |
| --- | --- | --- |
| P04-C01 | Current baseline/ownership known; scoped failures reproduced; status accurate | A01, A24 |
| P04-C02 | Active/unverifiable runs refused; recognized closed run safely reconciled | F01, A15 |
| P04-C03 | New accepted starts retain recoverable exact binding across DB/ACK failure | F02, A05 |
| P04-C04 | Existing delivered + NULL-run execution detected and repaired idempotently | F02, A15 |
| P04-C05 | Exact environment-scoped ID lookup, terminal preservation and bounded diagnostics | F06, A06, A15, A19 |
| P04-C06 | MCP-created execution opened/decided in browser; reload/relogin and foreign-ID tests | F03, A08, A11, A20 |
| P04-C07 | Replay after displayed first 202 preserves observation through terminal result | F04, A20 |
| P04-C08 | Contact-only edit creates a distinct valid command; unchanged retry remains stable | F05, A03, A20 |
| P04-C09 | Real accepted-start/pre-ACK crash and recovery proven | A05 |
| P04-C10 | Real effect-commit/pre-activity-ACK crash and recovery proven | A15 |
| P04-C11 | Additive schema repair verified on older, final and fresh schemas | A09, A22 |
| P04-C12 | Harness detects the identified false-success cases; complete source-bound checks and report | A23, A24 |

Do not mark P04 verified until these mandatory correction gates and the affected parent criteria pass. Prior unaffected evidence may remain referenced when its relevance to the new source is explained.

## 6. Verification and failure loop

Use actual repository targets; inspect their arguments rather than inventing undocumented filtering flags.

Expected command families include make check-conventions, make check-contracts, make check-generated, make check, make test-integration ENV=<id>, make test-mcp ENV=<id>, make test-workflows ENV=<id>, make test-e2e ENV=<id>, make status ENV=<id>, and the evidence-script self-test.

Plan a small dependency-ordered run:

1. Focused failing regressions on the reviewed behavior.
2. Focused passing regressions after each fix.
3. Real boundary experiments and schema paths.
4. Affected integrated workflow/browser/identity/isolation checks.
5. Full make check on the final implementation source, followed by independent review.

Assign one writer to shared interfaces, migrations, dependency locks and each environment. Parallelize disjoint code/review tasks; serialize environment mutations and fault experiments.

Do not rerun every long suite twice by default. Repeat checks when a fix changes their evidence or a required gate still lacks proof. A workflow/control-flow change requires relevant replay/regression coverage; an evidence-only edit does not require restarting unrelated phases.

For each error or warning, record the command, exit status, source/environment identity and sanitized output. Separate expected negative assertions, product defects, harness defects and external restrictions. Fix the responsible cause and rerun the affected check. Never relax authorization, TLS verification, deduplication, budgets or required evidence to get green output.

If vuln.go.dev is blocked locally, preserve that diagnostic and use the established permitted runner for the complete make check on the exact implementation SHA. A green conventions-only run is not a replacement. Record source SHA separately from a helper-workflow SHA.

If a mandatory external gate is unavailable, finish independent work and report the exact blocker. Do not fabricate a runtime reproduction or mark a skipped required test verified.

## 7. Handoff

Provide a pt-BR RELATORIO-P04-CORRECTIONS.md and update the repository's current status/evidence index without erasing history. Preserve and reference the original P04 report; update its external copy only when available and within the session's authorization. Its absence does not block the corrective implementation or handoff.

The handoff must include:

- Existing PR/branch and exact baseline, implementation, tested and final handoff SHAs.
- F01–F06 table: root cause, correction, regression, command/result and evidence.
- P04-C01–C12 and affected A01–A24 status; distinguish unit, integration, real runtime and browser proof.
- Exact A05/A15 interruption points and before/after identities, counts, deadlines and budgets.
- Schema repair result, real retained versus reconstructed environments, and remaining limitations.
- Commands to open/resume a known execution, inspect discrepancies and reconcile safely.
- Full-check result and independent review; address all in-scope findings before completion.
- Resource/worktree inventory and exact cleanup candidates, with no deletion performed.
- Clear next action: review the corrected head for P04 integration; cleanup requires its own decision; P05 remains unstarted.

Finish the implementation and reviewable result under the existing repository workflow. Do not merge main, force-push, bypass hooks, tag a release, prune images, delete volumes, remove worktrees or run broad cleanup under this assignment. Do not publish external comments unless the owner has authorized that communication.

## 8. Sources and reference paths

Consulted during preparation on 2026-12-06. Repository links below are pinned to the reviewed head. Reconcile them with the actual checkout before editing. Moving documentation explains the APIs; it does not override the project's pinned versions, accepted decisions or authority.

| Reference | Address/path | Purpose |
| --- | --- | --- |
| Parent specification | [prompts/RDV2-WS-P04.md](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/prompts/RDV2-WS-P04.md) | Guided execution, unchanged acceptance and runtime boundaries |
| Review | REVISAO-PR06-P04.md, supplied with the review conversation | Findings and static-analysis limitations; actions reproduced here |
| Owner report | RELATORIO-P04.md, supplied by the owner | Original experiments, schema divergence and warnings |
| PR | https://github.com/guiofsaints/rdv2-lab/pull/6 | Actual target and latest head |
| Worker recovery | [apps/worker/cmd/worker/main.go](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/apps/worker/cmd/worker/main.go) | F01/F06 and diagnosis |
| Binding and persistence | [capabilities/customer-service/adapters/postgres/followups.go](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/capabilities/customer-service/adapters/postgres/followups.go) | F02, point lookup, safe terminal transitions |
| Engine delivery | [capabilities/customer-service/adapters/temporal/deliverer.go](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/capabilities/customer-service/adapters/temporal/deliverer.go) | Accepted-start identity and ACK gap |
| Workflow | [capabilities/customer-service/adapters/temporal/workflow.go](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/capabilities/customer-service/adapters/temporal/workflow.go) | Binding/finalizer retries, deterministic orchestration |
| Outbox | [internal/platform/outbox/outbox.go](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/internal/platform/outbox/outbox.go) | Lease, fencing, delivery attempts and dead handling |
| Web | [apps/web/app/followup-panel.tsx](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/apps/web/app/followup-panel.tsx), [auth-panel.tsx](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/apps/web/app/auth-panel.tsx) | F03–F05 |
| Runtime/browser tests | tests/mcp/workflows_test.go; tests/mcp/followups_test.go; tests/integration/followups_test.go; tests/e2e/followups.spec.ts | Reproduce defects and close missing boundary proofs |
| Schema/harness | database/migrations/00003_durable_followups.sql; database/sqlc/queries.sql; internal/platform/database/{migrate,readiness}.go; ops/evidence/p04-evidence.sh | Retained repair and reliable evidence |
| Current acceptance claims | [docs/execution/evidence-index.md](https://github.com/guiofsaints/rdv2-lab/blob/542af6c93fdf1bdf13485fe65a8503dce75a09cb/docs/execution/evidence-index.md), docs/execution/status.md | Accurate corrective status and source binding |
| Historical complete check | https://github.com/guiofsaints/rdv2-lab/actions/runs/47693635922 | Prior success on 3381411; not verification of these corrections |
| Temporal enum, exact dependency | https://github.com/temporalio/api-go/blob/v1.64.3/enums/v1/workflow.pb.go | Enum values versus display names; inspected through GitHub source access |
| Temporal Go testing guide | https://docs.temporal.io/develop/go/best-practices/testing-suite | Distinguish unit, integration and real end-to-end evidence |
| React effect lifecycle | https://react.dev/reference/react/useEffect | Dependencies, cleanup and observation lifecycle |
| PostgreSQL 18 ALTER TABLE | https://www.postgresql.org/docs/18/sql-altertable.html | Additive constraints and validation on the application database |

Local preparation copies, when this workspace is available:

- /workspace/scratch/00c7be4cd0f6/REVISAO-PR06-P04.md
- /workspace/scratch/00c7be4cd0f6/RDV2-WS-P04.md
- /workspace/scratch/00c7be4cd0f6/upload/RELATORIO-P04.md
- /workspace/scratch/00c7be4cd0f6/review_pr6/

These scratch paths are convenience references, not assumptions about the implementation agent's filesystem. Use canonical repository paths and the self-contained requirements above on another machine.
