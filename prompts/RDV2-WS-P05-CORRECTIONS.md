# RDV2-WS-P05-CORRECTIONS — Close the P05 Review Findings

| Field | Value |
| --- | --- |
| Work package | `RDV2-WS-P05-CORRECTIONS` |
| Governing prompt / commit reference | `RDV2-WS-P05`; use `Refs: RDV2-WS-P05` |
| Revision / prepared | `1.0` / 2026-12-07, America/Sao_Paulo |
| Status | Ready for execution; preparation of this file does not execute or certify the corrections |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Repository / immutable key | `guiofsaints/rdv2-lab` / `github:1485075807` |
| Intended path | `prompts/RDV2-WS-P05-CORRECTIONS.md` |
| Suggested corrective branch | `fix/rdv2-ws-p05-review-corrections`; validate before creation |
| Scope | Review findings F01–F04, affected acceptance evidence, and accurate integration records |
| Model evidence | Deterministic local fixtures and controlled local transport; no paid inference |
| Completion | Reviewable corrections with attributable verification; P06 remains pending |

## 1. Assignment and working agreement

Complete the corrective P05 increment. Recover the actual repository state, correct the administrative record, reproduce the concrete evidence failures, implement the minimum necessary repairs, verify them, and deliver a reviewable handoff. Read the governing P05 prompt: this correction preserves its requirements and adds no new product feature.

Success means that the missing concurrency and recovery cases are proved at the required boundaries, observability checks cannot pass without inspecting valid evidence, and completion claims match the verified source and runtime. F01 and F02 initially identify missing proof; they do not establish that real provider requests overlapped. F03 is a concrete false-pass risk in the test harness. F04 is a missing usable recovery procedure. Investigate rather than assume which product changes are necessary.

Use the project loop: recover context → state facts and assumptions → plan with checks → reproduce → correct → verify → report. Before editing, give a brief assessment in pt-BR and a short plan pairing each step with its verification. Explain any material behavior tradeoff. Resolve routine questions from the repository and primary sources; ask only for a genuinely missing decision, target, authority, or destructive scope, and continue independent work.

Write code, comments, technical documents, prompts, ADRs, commits, and CHANGELOG entries in English. Write owner-facing conversation and reports in pt-BR. Preserve the finding identifiers **F01, F02, F03, F04** and original `P05-A01..A26` identifiers. This file is a correction specification under P05, not a new branch-name or commit-trailer grammar.

Keep changes surgical. Strengthen the tests first; fix product behavior when those tests expose a defect. Reuse existing ports, database constraints, fixtures, command entry points, and evidence conventions. Do not add a coordination service, general recovery framework, public administrative API, new UI, dependency upgrade, or arbitrary provider endpoint. Assign separate writers to independent files; serialize shared migrations, contracts, branches, and disruptive runtime tests.

## 2. Baseline and source identities

These facts were checked on 2026-12-07. Recheck them before execution; they are a starting record, not permission to overwrite a newer state.

| Item | Last observed value and interpretation |
| --- | --- |
| Integrated P05 | PR #8 merged at `2026-12-07T14:32:31Z` (`11:32:31 -03:00`) by fast-forward from `2e0f8f4d34ebe188b4fc004aa5ece35c3896c6da` to `2428e3afd48b4542a5b192de69ae82d5b5bf4ed7`. |
| Current `main` | `2428e3afd48b4542a5b192de69ae82d5b5bf4ed7`; no P05 integration needs to be repeated. |
| Runtime source | `8edfd9154f2937d6040fe53f2c37d651f349072f`, local release `local-8a7612c9cfcc`; existing evidence records 19/19 steps in two environments. Preserve those observations while reassessing what they prove. |
| Later tested source | `e3915554958d502605dddc743288e9dc135b36f3` adds the A03 test, its selection in `ops/rdv2.sh`, and a CHANGELOG line; it changes no product runtime logic. |
| Full checks | Run `47828510908` checked `8edfd91` using helper `13881e2d6648d53d73358e1dc1d287c180e1bd13`; run `47839870144` checked `e391555` using helper `4ea9942693c4af92b93e658a7793a4ab15d0de3a`. Both recorded complete `make check`, exit 0. Helper commits are not the product source. |
| Integrated documentation head | `e391555..2428e3a` changes three documents and 83 evidence files. There is no full `make check` run on `2428e3a` itself. Run `47843131834` is the successful `main` push conventions check. |
| Administrative PR | PR #9 is open at `967f6b5bd44a0cbb7fbeece0b59c50838df9764b`, branch `docs/rdv2-ws-p05-integration-record`, based on `2428e3a`. It contains documentation and evidence only. Its green checks are conventions checks. |
| Hooks | Hooks were absent in the earlier fresh clone. Retrospective checks of the pushed ranges passed. Installation was reported afterward; verify hooks in this execution's clone. Do not describe the earlier pushes as having run hooks. |
| Storage provenance | P05's retained `local-dev` used a reconstructed P04 baseline because the original container's volumes were unavailable. Preserve that qualification. Never describe a new empty target as retained storage. |

Read these files from the actual checkout before editing:

- `docs/execution/status.md`, `docs/execution/evidence-index.md`, and the P05 entries in `docs/delivery/implementation-plan.md` and `docs/delivery/acceptance.md`.
- `AGENTS.md`, `ROADMAP.md` §2, `CONTRIBUTING.md`, `.agents/skills/rdv2-repository-workflow/SKILL.md`, `docs/engineering/playbooks/repository-conventions.md`, and `config/repository-conventions.json`.
- `prompts/RDV2-WS-P05.md`, especially §§6, 10–13; `docs/architecture/adr/0011-bounded-maestro-and-trust.md`; the relevant durable-workflow and observability ADRs.
- `tests/integration/maestro_test.go`, `tests/mcp/maestro_live_test.go`, `tests/mcp/observability_live_test.go`, and their shared fixtures/helpers.
- `capabilities/customer-service/adapters/postgres/accounting.go`, the reservation/dispatch/permit callers it uses, and the actual worker composition path.
- `docs/operations/runbooks.md`, `docs/platform/observability-and-finops.md`, `ops/evidence/p05-evidence.sh`, `Makefile`, and `ops/rdv2.sh`.
- The current PR #9 patch and `artifacts/evidence/v0.1.0/RDV2-WS-P05/RELATORIO-P05.md`, including its integration addendum.

Record checkout/remote/PR heads, existing changes, tool versions, environment and database identity, and an initial errors/warnings inventory. Install and verify hooks with the documented `make hooks` path before new commits or pushes. Preserve user changes and all applied migrations, including `00003`, `00004`, and `00005`. Use additive migrations only if a demonstrated correction requires one.

## 3. Correct the record and keep the work reviewable

First prepare the administrative corrections for PR #9 while keeping it documentation/evidence only:

1. State **P05 is integrated; verification is reopened for the affected gates**. Use the repository's existing status vocabulary, with an explicit qualification and finding-to-gate mapping. Do not leave an unconditional current claim that all 26 gates are verified.
2. Correct the report's current-summary contradictions: §1 still says no integration and §10 still describes PR #8 as open. Preserve dated historical records and add a dated reassessment rather than deleting old evidence.
3. Distinguish runtime source, later test/command-selection change, documentation head, helper workflow, and conventions-only runs exactly as above.
4. Record the hook omission accurately, the retrospective validation, and the verified state of hooks for new work.
5. Map F01 to A10, F02 to A09, F03 to A23/A25, and F04 to §6 and the applicable A09/A10/A26 evidence. Retain unaffected evidence and its original limitations.

Re-read PR #9 before selecting the branch arrangement. If it is still open, keep administrative changes on its existing branch and start the functional corrective branch from the corrected documentation head, so both can retain linear history without requiring an early merge. If it has already integrated, start from the current verified `main` and correct remaining records in the new increment. Record the actual base and any PR dependency. Do not overwrite another contributor's work or duplicate an already merged record.

Preparing PR #9 must not block independent local corrections. Keep runtime/test changes out of that administrative PR. Prepare a separate reviewable corrective change under current contributor policy. Follow explicit authority already granted in the executing session for publishing work or integration; the prior PR #8 approval does not authorize a new merge. Do not move `main` merely to begin this task, force-push, rewrite published commits, or bypass checks. This task does not start P06, enable live inference, provision GCP, publish images, tag a release, or authorize destructive cleanup.

## 4. Findings and required corrections

### F01 — Prove the stale-owner boundary immediately before transport

**Observed:** `fakeLive.Generate` increments its call counter before blocking. `TestLivePermitStudyWide` therefore does not exercise a process paused after its final local dispatch authorization but before transport. Mock worker-crash tests do not replace this specific A10 proof.

Use a controlled local transport with a barrier **after durable reservation and final local authorization, immediately before an actual send**. Instrument the real dispatch path with the smallest test-only seam needed. Count emitted requests at the transport boundary or receiving local server, not at entry to `Generate`. Record the reservation, execution, owner/generation, process identity, and barrier events.

Required sequence:

1. Owner A reaches the pre-send barrier. Assert zero emitted requests.
2. While A can still resume, another process attempts relevant takeover/admission and premature resolution/release. It must not produce a competing execution's request.
3. Exercise the relevant owner/deadline expiry and replacement conditions. An expired deadline, database restart, terminal local row, or increased generation alone must not establish retirement of A's dispatch path.
4. Resume A and inspect actual sends. A safely suppressed send is acceptable; at most the original authorized request may be emitted while all competitors remain blocked. No stale completion or stale release may overwrite authoritative state.
5. In a separate recovery case, prove retirement of the old dispatch path before admitting replacement work. If a send may have occurred, require evidence of provider completion as well. Preserve spent reservations, unknown usage, and the original deadline.

The invariant forbids conflicting dispatch while an earlier dispatch path or provider operation remains unresolved, including a replacement attempt for the same execution and admission of another execution. Fencing local writes cannot itself retract an already accepted request or stop a process paused after its last check. Do not claim otherwise. A `retired_without_send` case needs positive evidence of no dispatch and retirement; an absent response or missing provider request ID is insufficient.

Use bounded, observable barriers rather than sleeps as the ordering proof. Add a failing behavioral regression if the stronger test exposes unsafe release/admission, then implement the narrow fix. Keep the local transport incapable of making external inference calls.

### F02 — Prove admission with independent processes through the due-time wait

**Observed:** `journeyFx.process` creates another capability and database pool in the same Go process. The current test rejects the proposal; it does not approve a future `dueAt` and prove serialization during that wait.

Run at least two actual OS claimant processes with distinct PIDs and independent database connections against the same isolated study authority. Existing test binaries may be launched as child processes; no service framework is required. Use the real admission/dispatch path, not a test-only SQL shortcut.

Prove that exactly one execution is admitted and competitors send zero provider requests:

- While the first model operation is in progress.
- During `awaiting_approval`.
- After a valid approval, while the approved execution waits for a future `dueAt`.

Use supported application transitions and an appropriate real local workflow path for the scheduled wait. Record observed states and readiness barriers. Test clock control may shorten a case, but it cannot replace the independent-process claim or the actual wait-state transition. Do not directly rewrite business rows to simulate success.

After durable terminal resolution and clearance of all dispatch/provider uncertainty, demonstrate one release and successful later admission. Verify the expected single effect and idempotent completion/replay behavior where applicable. Preserve wrong-environment, wrong-authority, preview/staging, restart, and stale-generation denials. Identify which assertions are newly proved and which remain supported by unchanged earlier tests.

### F03 — Make observability evidence failures fail the gate

**Observed:** `TestObservabilityRedactionAndCardinality` ignores the trace-file read error and multiple JSON decoding errors. An unreadable export or invalid label response can become an empty input and allow an absence assertion to pass. HTTP transport success alone does not prove a valid backend response.

Correct the affected evidence path in `tests/mcp/observability_live_test.go` and its directly used helpers:

1. Check file/body reads, JSON decoding, query success/status, and the required response shape before consuming results. A missing required field, `null`, malformed JSON, or error response must not silently become an empty label list.
2. Require a positive control that the known execution's expected telemetry and relevant series/labels were actually available in the selected environment, release, and time window. Use trace/log correlation and permitted bounded dimensions for metrics; do not add execution IDs as metric labels. Zero secret-marker matches may be valid; zero inspected evidence is not a redaction proof.
3. Propagate relevant evidence-writing and close errors so the report cannot claim a saved artifact that was not written. Check directly related numeric parsing errors instead of allowing invalid series counts to become zero. Do not perform an unrelated repository-wide error-handling refactor.
4. Add deterministic regressions for a missing/unreadable trace export and malformed backend JSON. Also cover an error/missing-data envelope and a valid populated control. Demonstrate the false-pass mechanism against the prior behavior, then show the corrected path returns failure. A synthetic marker in a controlled evidence fixture must be detected.
5. Run the corrected redaction/cardinality check against real local Collector/LGTM ingestion. Keep the marker in governed instruction/contact/credential/rejected-body inputs and keep raw assertions before evidence sanitization. Do not remove inputs, widen label allowlists, or mask data before scanning simply to obtain a pass.

Use endpoint-specific required fields; do not reject harmless extra response fields or build a general schema framework. Preserve finite metric/Loki label rules and source correlation. The earlier report's URL-path marker note is not itself proof of a product leak: existing safe URL paths and secret payload fields have different contracts. Correct actual demonstrated behavior without inventing an unrelated defect.

### F04 — Deliver a usable, narrow permit-recovery procedure

**Observed:** the runbook defers the operator command to P07. `ResolveLivePermit` checks local execution/permit state, generation, and reserved-attempt deadlines, then records the operator's resolution. Those checks alone do not verify the Temporal run's terminal state, retirement of every old dispatch path, or provider completion. P05 §6 already requires a usable documented recovery procedure.

Document and exercise the smallest administrative procedure that can actually be followed locally. Reuse existing commands and the current resolution method. If no usable invocation path exists, add only the necessary administrative entry point. A statement that a method exists, pseudocode, or an untested direct SQL update is insufficient.

The procedure must:

1. Select and verify the exact repository/study binding, authoritative environment/database, execution, permit generation, and related workflow/run identity.
2. Confirm terminal application **and** engine state; reject nonterminal, contradictory, stale, or mismatched identities.
3. Establish retirement of the relevant old worker/dispatch paths, including paused paths that could otherwise resume. Lease/deadline expiry alone is not evidence of retirement. Record scoped process termination and restart controls when they are part of the proof.
4. Inspect completion evidence whenever a request could have reached the provider. Local worker death does not prove remote completion. Incomplete evidence keeps admission blocked; do not provide a force-release escape hatch.
5. Record the operator identity, resolution type, bounded evidence reference/note, and durable audit result. Machine-check local facts and distinguish them from any operator-supplied external evidence; a free-text note alone must not be presented as verified completion.
6. Preserve attempt reservations and uncertainty history. Never turn unknown usage into zero, refund a spent attempt, create a second permit, or rebind the study authority.
7. Verify the postcondition and define safe repeated invocation without duplicate release/audit effects. Distinguish any accepted idempotent result from a rejected repeat.

Execute the documented sequence on isolated deterministic fixtures. Include refusal cases for wrong identity/generation, nonterminal or contradictory application/engine state, an unretired dispatch path, and possible provider work without completion evidence. Include a positive attributable resolution and repeat invocation. Supply explicitly labeled simulated completion evidence only in local fixtures; do not expose a runtime bypass that can claim real provider completion.

Update `docs/operations/runbooks.md` so the local procedure's implemented status is clear despite the broader document's historical implementation-contract heading. Align affected ADR/architecture descriptions with what is now available. A future cloud operator interface may remain deferred; the usable local recovery requirement may not.

## 5. Verification plan and correction gates

Keep original acceptance criteria intact. Record correction evidence with the following IDs, mapping it back to the original gates. Existing passing evidence may be retained only where the corrected code/harness and the identified gap do not invalidate it.

| ID | Pass condition | Original coverage |
| --- | --- | --- |
| P05-C01 | Current repository/PR/storage identities recovered; hooks verified in this clone; preserved history and initial warning inventory recorded. | A01, A25, A26 |
| P05-C02 | Administrative record states integration and reopened verification accurately; stale report summaries and source/check claims corrected. | A25, A26 |
| P05-C03 | Exact pre-send barrier, expiry/replacement/release attempts, resume and transport counts prove F01; retirement and uncertainty remain explicit. | A10 |
| P05-C04 | Distinct claimant processes prove one admission through provider work, approval and future due-time wait; terminal release and later admission are verified. | A09 |
| P05-C05 | Missing/unreadable export, invalid JSON/envelope and controlled marker regressions fail correctly; valid populated controls pass. | A23, A25 |
| P05-C06 | Corrected redaction/cardinality assertions inspect real local telemetry and record successful evidence writes with environment/release attribution. | A23, A25 |
| P05-C07 | Documented recovery is executable, rejects incomplete/contradictory proof, records a justified local resolution and handles repeats safely. | §6, A09, A10, A26 |
| P05-C08 | Affected budgets, deadlines, usage/audit, authorization, immutable migrations, and journey regressions pass without weakened invariants. | A02–A18, A24, as affected |
| P05-C09 | Required focused suites and complete `make check` pass on identified corrected source; runtime/image and helper-source distinctions remain correct. | A24, A25 |
| P05-C10 | Independent review, evidence mapping, documentation and pt-BR corrective report are complete; no affected finding is closed without proof. | A26 |

Run the meaningful negative tests before the fix where applicable, retain their diagnostics, then run the corrected tests. F01/F02 are missing-test findings: record the previous absence and the result of the new scenario honestly rather than inventing a historical failing test.

Use the existing command contract, inspecting its current behavior before execution:

```bash
make hooks
make check-conventions
make test-maestro ENV=<verified-task-environment>
make test-observability ENV=<verified-task-environment>
make check
```

The angle-bracket environment value is a placeholder: replace it with a verified task-owned environment; do not run it literally. Add the relevant existing integration/workflow/MCP tests for changed paths. If product code, configuration, or migrations change, build and start the corrected runtime through the documented `make build`, `make up`, and `make seed` flow and run the affected journey suites. Verify any new migration on fresh and retained storage without editing applied migrations or deleting data.

Test-only changes still require the new tests to run against an explicitly identified runtime. If unchanged product images are reused, record their original source separately from the new test/harness source and justify the reuse by diff. Do not relabel old images or runtime evidence as rebuilt on the new commit. Re-run the source-freezing evidence flow where needed to substantiate changed acceptance claims; do not repeat unrelated expensive suites without a concrete risk or mandatory policy gate.

Prefer controlled events, state observations and bounded polling over timing assumptions. Report focused Go race-detector coverage accurately; it does not establish database serialization or coverage of all containerized suites. Run disruptive tests serially per environment and verify listener ownership before switching targets.

For a network-blocked `govulncheck`, preserve the local failure and use the existing authorized exact-source hosted `make check` route when available. Record helper SHA, checked source SHA, run URL, exit status and scanner outcome. A green conventions check, an old source's result, or a skipped scanner cannot substitute for the full gate. If unavailable, mark that gate blocked and continue useful independent work.

Review errors and warnings from the tests, evidence helpers, database, workflow processes, Collector/backends and builds. Fix in-scope causes; document a remaining warning only with its concrete impact on acceptance. Do not suppress diagnostics or weaken assertions. Have an independent review examine the corrected race boundary, evidence-error propagation, and recovery preconditions; resolve the resulting in-scope findings and rerun affected checks.

## 6. Evidence, handoff and completion

Store new sanitized evidence under `artifacts/evidence/v0.1.0/RDV2-WS-P05/corrections/`, with explicit run/environment subdirectories. Preserve the original P05 logs and integration artifacts. Keep credentials, tokens, private keys, raw secret-bearing logs and unrelated data out of Git.

For each claim record: prompt revision, timestamp/timezone, finding and gate IDs, exact command and exit status, source SHA, runtime/image/release identity when applicable, environment/database identity, model mode, expected versus observed result, and evidence path. Capture process identities and ordered barrier events for F01/F02. Identify simulated provider completion explicitly.

Deliver `artifacts/evidence/v0.1.0/RDV2-WS-P05/corrections/RELATORIO-P05-CORRECTIONS.md` in pt-BR, containing:

- Outcome and F01–F04 disposition, with original and correction gate mappings.
- Actual branch/base/head, PR #9 state, corrective review location, and product/test/runtime/helper source identities.
- Reproduced failures or missing proof, minimal changes, test commands/results, remaining warnings and limitations.
- Recovery procedure execution, refusal cases, actual transport counts, and independent-process evidence.
- Updated current status/evidence index and any affected docs/ADRs/CHANGELOG; explain why reviewed documents required no change where applicable.
- Explicit evidence limits: deterministic local journey; controlled local transport; real Vertex not executed; GCP not deployed; no new release.
- Retained process/resource inventory and exact cleanup candidates. Preserve them unless applicable scoped cleanup authority already exists.

Update current summaries and append the new dated results without erasing the original record. Only restore P05's local `verified` status when the affected findings are resolved, these correction gates pass, and the full original A01–A26 mapping is defensible. New evidence supports only the sources and cases actually checked. An unresolved mandatory local check keeps local verification open; later live/GCP gates remain separately pending.

Stop optional expansion once the identified risks and required gates are covered. Finish with the concrete reviewable result and exact next action. P06 begins only after this corrective increment's verification and review; this prompt does not initiate it.

## 7. Sources and reference addresses

Read repository sources at the executing checkout as well as the pinned review baseline. Prefer the actual pinned dependency documentation when applying examples. External references explain mechanics; they do not certify RDV2 behavior or require upgrading its stack.

### Repository and evidence

- Repository: <https://github.com/guiofsaints/rdv2-lab>
- P05 integration, PR #8: <https://github.com/guiofsaints/rdv2-lab/pull/8>
- Administrative record, PR #9: <https://github.com/guiofsaints/rdv2-lab/pull/9>
- Governing prompt: `prompts/RDV2-WS-P05.md` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/prompts/RDV2-WS-P05.md>
- Contributor policy: `CONTRIBUTING.md` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/CONTRIBUTING.md>
- F01/F02: `tests/integration/maestro_test.go` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/tests/integration/maestro_test.go>
- F03: `tests/mcp/observability_live_test.go` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/tests/mcp/observability_live_test.go>
- F04 implementation: `capabilities/customer-service/adapters/postgres/accounting.go` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/capabilities/customer-service/adapters/postgres/accounting.go>
- F04 operations: `docs/operations/runbooks.md` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/docs/operations/runbooks.md>
- Gate/source mapping: `docs/execution/evidence-index.md` — <https://github.com/guiofsaints/rdv2-lab/blob/2428e3afd48b4542a5b192de69ae82d5b5bf4ed7/docs/execution/evidence-index.md>
- Existing full checks: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47828510908> and <https://github.com/guiofsaints/rdv2-lab/actions/runs/47839870144>
- Existing `main` conventions check: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47843131834>

### Primary technical references, consulted 2026-12-07

- Go `os.ReadFile`: <https://pkg.go.dev/os#ReadFile> — read results include errors that evidence consumers must inspect.
- Go `encoding/json.Unmarshal`: <https://pkg.go.dev/encoding/json#Unmarshal> — decoding can fail or yield absent data; validate the required response before asserting on it.
- Temporal activity execution: <https://docs.temporal.io/activity-execution> — distinguish workflow/activity lifecycle from completion of external work.
- Prometheus HTTP API: <https://prometheus.io/docs/prometheus/latest/querying/api/#format-overview> — inspect response status, required data and relevant query warnings.
- Loki HTTP API, label discovery: <https://grafana.com/docs/loki/latest/reference/loki-http-api/> — validate endpoint responses before asserting on exported index labels.

The original P05 prompt's source register remains applicable to unchanged architecture and live-adapter requirements.
