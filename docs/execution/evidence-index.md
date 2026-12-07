# Evidence Index

Evidence lives under `artifacts/evidence/v0.1.0/<prompt-id>/<environment-id>/` ([ROADMAP §2.2](../../ROADMAP.md#22-language-state-and-evidence)); this supersedes the earlier `<UTC-timestamp>/<acceptance-id>` layout. Keep secret-bearing state and backups in ignored `artifacts/private/`, never here.

## RDV2-WS-P05 — Bounded Maestro, OTel/LGTM, audit/usage and failure behavior (local + GitHub Actions, 2026-12-07)

> **Integrated 2026-12-07 (-03:00).** `main` fast-forwarded `2e0f8f4..2428e3a` through [PR #8](https://github.com/guiofsaints/rdv2-lab/pull/8) (merged 11:32:31 -03:00, no force; `main` push run 47843131834 green). Runtime evidence belongs to `8edfd91`, `e391555` adds only the P05-A03 test, `e391555..2428e3a` is documentation/evidence only; the repository hooks were not installed in the agent clone during the pushes and the pre-push check was run on the pushed ranges afterwards ([integration record](../../artifacts/evidence/v0.1.0/RDV2-WS-P05/integration/01-preflight-and-integration.log)).

Prompt revision 1.0 ([prompts/RDV2-WS-P05.md](../../prompts/RDV2-WS-P05.md)). Branch `feat/rdv2-ws-p05-bounded-maestro-observability` from `main` `2e0f8f4`. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P05/`. Deterministic `mock` model only: the Vertex adapter is **locally verified against transport fixtures; live Vertex was not executed**. No request reached a model provider, no GCP resource was created and nothing was published.

| Identity | Value | Evidence |
| --- | --- | --- |
| Code commits | `0496ba7` (migration `00005`), `eb81fa8` (Maestro bounds, tool invoker, Vertex adapter), `8d72ce8` (integration tests), `721468f` (usage read and web section), `b7f86c2` (cost per success), `9993fd7` (LGTM, correlation, dashboards), `333f797` (Maestro crash/outage suite), `9576ea9` (P05 evidence procedure), `b572052` (dashboard formatting), `8edfd91` (ADRs, docs, CHANGELOG), `e391555` (P05-A03 test for the fourth tool call and oversized reservations; tests and the `test-maestro` list only) | `git log 2e0f8f4..e391555` |
| Runtime-tested source | `8edfd9154f2937d6040fe53f2c37d651f349072f`, clean build; release `local-8a7612c9cfcc`; local image IDs api `sha256:e4011dd92967…`, web `sha256:f812e2370aba…`, entry `sha256:13f898d89e4f…`, worker/dispatcher `sha256:eb8150086d92…` (not registry digests) | `*/00-identity.log` (the one untracked entry is the run's own output under `artifacts/`, which the source freeze excludes) |
| Observability pin | `grafana/otel-lgtm:0.42.0@sha256:4985d774…81f1` (Collector 0.166.0, Tempo 3.1.1, Loki 3.7.11, Prometheus 3.16, Grafana 13.3.2); GenAI SDK `google.golang.org/genai` v1.80.0 | `config/versions.lock.yaml` |
| Complete `make check` | `8edfd91` in [run 47828510908](https://github.com/guiofsaints/rdv2-lab/actions/runs/47828510908), job `146660953615` (helper `13881e2` on `ci/rdv2-ws-p05-source-check`; Ubuntu 24.04, Go 1.26.11, Node 24.23.0, pnpm 10.34.9): `0 issues.` twice, `No vulnerabilities found.`, `check: OK`, `make_check_exit=0` | `repository/04-make-check-hosted-8edfd91-run47828510908.log` |
| Complete `make check` (final source) | `e391555` in [run 47839870144](https://github.com/guiofsaints/rdv2-lab/actions/runs/47839870144), job `146700380345` (helper `4ea9942`): `0 issues.` twice, `No vulnerabilities found.`, `check: OK`, `make_check_exit=0` | `repository/06-make-check-hosted-e391555-run47839870144.log` |
| Local `make check` | `8edfd91`: every step passed except `govulncheck` (vuln.go.dev denied by sandbox egress) | `repository/03-make-check-local-8edfd91.log` |
| Procedure self-test | `ops/evidence/p05-evidence.sh <env> --self-test`: failed steps fail the verdict, 21 upgrade-filter cases, failed volume query never fresh, empty investigation results fail, source/release freeze | `repository/02-evidence-self-test.log` |

**Runtime.** `ops/evidence/p05-evidence.sh` exit 0 for all 19 steps on fresh `local-p05-fresh` (isolation peer `rdv2-local-p05-verify`) and on retained `local-dev` (`*/commands.tsv`), both on release `local-8a7612c9cfcc`, run one after the other. The retained `local-dev` storage is a **reconstructed** P04 baseline: the original P04 volumes did not survive the fresh agent container, so `local-dev/p04-baseline-reconstruction/` rebuilds it from `main` `2e0f8f4` (up, seed, trust, smoke, `make test-workflows`, e2e; the first workflow run failed only because the baseline worktree had no `pnpm install`, the rerun passed). The upgrade comparison (`local-dev/04-upgrade-comparison.log`) shows only the documented additive lines: migration `5`, the `live_binding` ownership row and the `usage:read` grants.

| Acceptance ID | Status | Evidence |
| --- | --- | --- |
| P05-A01 | verified | Baseline `main` `2e0f8f4` (P04 integrated); P04 source, runtime, harness and integration identities in the [P04 index](#rdv2-ws-p04-corrections--pr-6-review-corrections-local--github-actions-2026-12-06); `local-dev/storage-before.txt` = `retained`, `local-p05-fresh/storage-before.txt` = `absent` |
| P05-A02 | verified | `local-dev/04-upgrade-comparison.log` (additive only); integration `TestMaestroMigrationOnRetainedRows` (P04 rows stay `followup-budget@1`, mock values keep their meaning), `TestAppliedMigrationsAreImmutable` (`00003`/`00004` unchanged) |
| P05-A03 | verified | integration `TestPreparationProposalAndBudgets` (fourth model attempt refused, unknown attempts stay spent), `TestLastSlotContention` (concurrent last slot: one winner), `TestToolLimitAndExcessReservation` (fourth tool reservation and input/output reservations above the per-attempt bound refused with no attempt row; a seventh step needs a fourth call of one kind because `steps = model_attempts + tool_attempts`). The last test was added in `e391555` after the source-frozen runs on `8edfd91` showed the tool limit had no dedicated test: `repository/05-test-maestro-e391555.log` (`make test-maestro` on `local-p05-verify`, exit 0; a first attempt ran the live tests against `local-dev`, which still held port 8443, and is kept as `05-test-maestro-e391555-attempt1-wrong-env.log`) |
| P05-A04 | verified | `TestMaestroWorkerCrashAfterReservation` (real worker SIGKILL with model attempt 1 reserved; spent budget kept, attempt `unknown`/`superseded`, same deadline) in `*/13-maestro.log` and `*/maestro-milestones.txt` |
| P05-A05 | verified | `TestPreparationProposalAndBudgets` (fenced owners cannot complete; a late answer is a `late` observation only); P04 `TestWorkflowRedeliveryAfterCompletion` rerun in `*/12-workflows.log` |
| P05-A06 | verified (fixtures) | `TestGenerateWireAndConfiguration`, `TestGenerateFailureMatrixSendsExactlyOnce` (success, 429, 5xx, malformed, timeout, cancellation: one send each), `TestConfigMustBeExplicit`, `TestModelProviderComposition`, `TestVertexModelOnlyOnMain`; live Vertex not executed |
| P05-A07 | verified | `TestInputUpperBoundCoversAssembledBytes`, `TestRateCardEstimateIsExactAndPartialWhenUnknown`, `TestGenerateUsageAbsentIsUnknownNotZero`, `TestCostOfKeepsUncertainty` |
| P05-A08 | verified | crash and outage tests assert the unchanged persisted preparation deadline; P04 `TestPreparationProposalAndBudgets` (deadline persisted once) |
| P05-A09 | verified | integration `TestLivePermitStudyWide` (independent claimants, one permit; wrong environment and non-`main` live settings refused before invocation; competitor denied while the holder awaits approval) |
| P05-A10 | verified | `TestLivePermitStudyWide` (stale owner, lease expiry and an unknown dispatch outcome keep the permit `uncertain`; later admissions `live_busy`); the operator resolution command is deferred to P07 (port only) |
| P05-A11 | verified | `TestToolAuthorityAtPreparation`; P04 delegation tests in `*/10-integration.log` |
| P05-A12 | verified | P04 `TestDeadlineArbitration` (database clock, equality at the deadline fails) rerun; `TestDecisionAuditAndRevocation` |
| P05-A13 | verified | `TestDecisionAuditAndRevocation` (revocation before effect admission: no effect); P04 `TestEffectUniquenessAndCurrentAuthority` |
| P05-A14 | verified | P04 `TestWorkflowApprovalWaitRestart`, `TestWorkflowRedeliveryAfterCompletion`, `TestWorkflowHistoryReplayAndSentinels` rerun on the P05 source (`*/12-workflows.log`) |
| P05-A15 | verified | `TestDecisionAuditAndRevocation` (failing audit write rolls the decision back; denied decision audited) |
| P05-A16 | verified | `TestUsageLedgerIntegrity` (append-only for every principal, deduplicated observations), `TestUsageTotalCountsFailedAttempts` |
| P05-A17 | verified | `TestDatabaseOutageBeforeReservation` (zero calls during the outage), `TestMaestroDatabaseOutageAfterReservation` (real database stop with attempt 1 reserved, worker killed during the outage; unknown never becomes zero) |
| P05-A18 | verified | `TestUsageRead`, `TestUsageHTTP` (operator, viewer, foreign, revoked, invalid filter); e2e usage section in `*/11-e2e.log` |
| P05-A19 | verified | `TestObservabilitySignals`: traces in Tempo, Go logs (OTLP bridge) and web/entry logs (Fluent Forward) in Loki, metrics in Prometheus (`*/observability-milestones.txt`, `*/observability/observability-queries.jsonl`) |
| P05-A20 | verified | `TestObservabilitySignals` (request trace on the execution row; dispatcher, worker, tool and model spans carry `rdv2.execution.id`; distinct service identities) |
| P05-A21 | verified | `TestObservabilityDashboards` (journey 10/10, platform health 11/13, cost/usage 6/8 query panels with data; the empty panels need failures or live cost that a passing run does not produce); `*/15-investigation.log`; `TestCostPerSuccessFixtures` |
| P05-A22 | verified | `TestObservabilityCollectorOutage` (collector stopped, API and worker recreated: execution succeeds with the same durable record; unsampled trace not exported), `TestUnsampledParentIsNotExported`, `TestFullQueueDropsWithoutBlocking`, `TestUnreachableCollectorIsBounded` |
| P05-A23 | verified | `TestObservabilityRedactionAndCardinality` (random marker absent from history, logs, traces, Loki and Prometheus; finite label sets; collector unprivileged; OTLP not published); `*/18-redaction.log` |
| P05-A24 | verified | `*/07-smoke.log`, `*/08-entry-headers.log`, `*/09-mcp-client-and-matrix.log`, `*/10-integration.log`, `*/11-e2e.log`, `*/12-workflows.log`; complete `make check` (contracts, generated code, lint) |
| P05-A25 | verified | self-test; source/release freeze in both runs; hosted `make check` on the exact runtime source `8edfd91` and on the final source `e391555` |
| P05-A26 | verified | ADR amendments 0005 A5, 0008 A3, 0011 A3; CHANGELOG, status, acceptance, traceability; pt-BR report `RELATORIO-P05.md` |

**Findings during the work** (detail in the report): Grafana in the bundle started with `admin`/`admin` because `GF_*__FILE` is not supported by its entrypoint (fixed with `$__file{}`); Loki indexed `service.instance.id` until the distributor default index labels were set; the entry resolver caches the API address for 10 s, so a request right after the API container is recreated can get a 504 (clients retry with the same request ID); the bundle's Pyroscope is unused; the operator command that resolves an uncertain live permit is deferred to P07.

## RDV2-WS-P04-CORRECTIONS — PR #6 review corrections (local + GitHub Actions, 2026-12-06)

Prompt [prompts/RDV2-WS-P04-CORRECTIONS.md](../../prompts/RDV2-WS-P04-CORRECTIONS.md). Same branch `feat/rdv2-ws-p04-durable-journey`, continued from the reviewed head `542af6c` (status reopened in `bc4ca9c`). Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections/`. Report (pt-BR): [RELATORIO-P04-CORRECTIONS.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections/RELATORIO-P04-CORRECTIONS.md). Model mode: deterministic `mock`; no live inference; no message leaves the system.

| Identity | Value | Evidence |
| --- | --- | --- |
| Baseline | Reviewed PR #6 head `542af6c`; `main` `cfe26c7` (merge base) | `repository/01-baseline-and-commits.log` |
| Corrective commits | `95a9395` (run binding before acknowledgment, typed-status reconcile, exact lookup, bounded diagnose, test barrier), `f911ff8` (migration `00004`), `24511fb` (web: open by ID, replay observation, request identity), `fd6ed6c` (evidence harness), `9d4d154` (documentation), `ee10a72`; review fixes `04d8889`, `381d608`, `f8c3929`, `7807892`, `0eaa0f2`, `85cd47c`, `b29d2d5`; `cda0c0e` (harness SQL literal found by the first `local-dev` run, CHANGELOG); after the owner review of `53b4cf9`: `d07e17f` (H01: storage detection of the evidence procedure, CHANGELOG, guide) | `repository/01-baseline-and-commits.log` |
| Final checked source | `d07e17ff45668439375eb89f9e6913c4bf00c00b`. It differs from the runtime-tested `cda0c0e` only in `pre_snapshot` and the self-test of `ops/evidence/p04-evidence.sh`, documentation (CHANGELOG, guide, status, evidence index, acceptance) and evidence files; no product, migration, web or workflow code changed, so the runtime runs below stay valid for the product and were not repeated (owner instruction 2026-12-06 23:13 -03:00) | `repository/06-h01-source.log` |
| Implementation and tested source | `cda0c0e257d77c53575bccaf98c7ae0db77c2d41`, clean build; release `local-cdcb8777f0ce` (content digest `sha256:cdcb8777f0ce…a3cb`); local image IDs api `sha256:c05c1174b05d…`, web `sha256:629056957b5e…`, entry `sha256:3137b60da06f…`, worker/dispatcher `sha256:230b1e281098…` (not registry digests) | `local-dev/00-identity.log`, `local-p04-verify/00-identity.log` |
| Complete `make check` | `cda0c0e` in [run 47714043419](https://github.com/guiofsaints/rdv2-lab/actions/runs/47714043419), job `146286056994` (2026-12-06T23:05:24Z-23:10:45Z, Ubuntu 24.04, Go 1.26.11, Node 24.23.0, pnpm 10.34.9): `make_check_exit=0`, `0 issues.` twice, `No vulnerabilities found.`, CHANGELOG entry for `cfe26c7..cda0c0e`. Helper `34c616a` on new branch `ci/rdv2-ws-p04-corrections-source-check` (not part of the checked source). Earlier observations on the same helper: `b29d2d5` run 47713116356 exit 0; run 47713925216 (helper `c255eda`) failed at checkout because it named `3c309e0`, which was amended into `cda0c0e` before its first push. Final source `d07e17f` in [run 47734355255](https://github.com/guiofsaints/rdv2-lab/actions/runs/47734355255), job `146350797375` (2026-12-07T02:15:29Z-02:20:48Z, same toolchain, helper `2662644`): `make_check_exit=0`, `0 issues.` twice, `No vulnerabilities found.`, CHANGELOG entry for `cfe26c7..d07e17f` | `repository/external-check/P04-corrections-make-check-job-146286056994.log`, `repository/external-check/P04-corrections-make-check-b29d2d5-job-146283171671.log`, `repository/external-check/P04-corrections-make-check-d07e17f-job-146350797375.log` |
| Local checks | `go test -race -count=1 ./...` on `cda0c0e`; golangci-lint (pinned image) with and without the test tags, including `workflows`: `0 issues.`; `govulncheck` cannot reach vuln.go.dev from the sandbox (hosted run above) | `repository/04-go-test-race.log` |
| Procedure self-test | `ops/evidence/p04-evidence.sh <env> --self-test`: failing steps fail the verdict; 21 upgrade-filter cases (strict migration extension, repeated migration, goose change without migration, exact grants including a viewer escalation and a subject outside the realm, exact `00004` constraint definitions, MCP scopes); absent versus failed snapshot; down/up state; source freeze. On `d07e17f` also storage detection (H01): a failed volume query fails with the state `unknown` and never reports a fresh start, a successful query without a volume is `absent`, an existing volume with a failed snapshot fails as `retained`; a negative control with the pre-H01 query fails the self-test | `repository/02-evidence-self-test.log` (`cda0c0e`), `repository/05-evidence-self-test-d07e17f.log` |
| Independent review | Two passes on the corrective diff; 12 findings, then 1 high (stale reconcile assertion in the outage test) and 4 low (harness): all fixed in `04d8889`..`cda0c0e` | report §8 |
| Integration | Owner authorization 2026-12-07 02:27 -03:00. Preflight: `origin/main` `cfe26c7` an ancestor of the reviewed PR #6 head `13a66e36f93ce8fae4d9f8a235e6056acb41a030`, no merge commits; head checks [run 47735255279](https://github.com/guiofsaints/rdv2-lab/actions/runs/47735255279) (push) and [run 47735260163](https://github.com/guiofsaints/rdv2-lab/actions/runs/47735260163) (pull_request) green; `d07e17f..13a66e3` changes only `docs/` and `artifacts/`; local `make check` on `13a66e3` passed every step except `govulncheck` (vuln.go.dev denied; the Go inputs equal `d07e17f`). `main` fast-forwarded `cfe26c7..13a66e3` by a normal push (no force, hooks active); PR #6 merged 2026-12-07T05:37:00Z; `main` push check [run 47757615871](https://github.com/guiofsaints/rdv2-lab/actions/runs/47757615871), job `146424461524`: success. Temporal, web and migration tests were not rerun after `cda0c0e` | `../integration/01-preflight-and-integration.log`, `../integration/02-make-check-local-13a66e3.log` (first attempt while Docker was not running: `../integration/02a-make-check-local-13a66e3-docker-not-running.log`) |

**Reproduction before the fix** (pre-correction release `local-835e7541e365`, `local-p04-verify`): `findings/F01-F02-reproduction-before-fix*.log` (diagnose recommended `reconcile` for a running run; a delivered start left no run binding), `findings/F06-reconcile-unbound-before-fix.log` (reconcile answered `not_open`/`none` for the unbound delivered execution `0cf1a036…`), `findings/F03-F04-F05-web-reproduction-before-fix.log` (no way to open an MCP-created execution; a resend after the first `202` lost the observation; a contact-only edit got `409 idempotency_conflict`).

**Runtime.** `ops/evidence/p04-evidence.sh` exit 0 for all 16 steps on retained `local-dev` and on retained `local-p04-verify` (`*/commands.tsv`), release `local-cdcb8777f0ce`, one after the other on `127.0.0.1:8443`, each with the other environment's PostgreSQL, engine database and engine running as the isolation peer. Each run: committed-tree and freeze checks, storage snapshot, `make up`, seed twice, upgrade comparison (also against a baseline snapshot), workflow boundary, `make status` (with the `journey` line), smoke, entry headers, `make test-mcp` (including the MCP-created request opened and approved in the browser), integration, e2e (31 passed; 5 skipped: the 3 P02 evidence-only specs and the 2 open-by-ID specs, which run inside step 09), `make test-workflows` (13 tests including the five corrective ones), `diagnose`, `down`/`up` preservation (every recorded execution and command, every terminal execution's state, events and effect, engine history) and redaction (0 findings).

- **`local-dev` (real retained storage from the earlier `00003` draft).** Attempt 1 (`local-dev-attempt1/`, same release) applied `00004` to the real volume: `snapshot-before.txt` shows the single-column decision foreign keys and `migrations 1,2,3`; `04-upgrade-comparison.log` shows only the three `00004` constraints (validated) and migration 4 added. Its verdict failed for two reasons outside the product: the runner shell lacked Node 24 on `PATH` (step 11) and the down/up step hit an empty-list SQL literal lost from the harness (step 14, failed closed; fixed in `cda0c0e`). Attempt 2 (`local-dev/`) passed 16/16 with `RDV2_P04_BASELINE_SNAPSHOT=local-dev-attempt1/snapshot-before.txt`, so its `04-upgrade-comparison.log` also proves the pre-repair → final difference is the documented additions only.
- **`local-p04-verify` (final `00003`, created fresh in the first P04 run).** `00004` is a no-op there (constraints already present and validated); the comparison against the first P04 run's `snapshot-after-up.txt` shows only migration 4 added.
- **Focused development runs** (`local-p04-verify-focused/`, release `local-32bfd7aa22a7`, clean `24511fb`): the real legacy execution `0cf1a036…`, produced by the pre-correction implementation, repaired by `TestWorkflowCLegacyUnboundRepair` (run `01a24d42…` discovered, verified and bound, then `recorded_workflow_finalization_failed`, then `terminal_unchanged`); the full runs use a labeled controlled fixture (binding cleared by the superuser on a real run) because no legacy execution remains.

| Gate | Status | Proof (U unit, I integration, R real runtime, B browser) |
| --- | --- | --- |
| P04-C01 | verified | Baseline and ownership: `repository/01-baseline-and-commits.log`, `*/00-identity.log`, `*/05-workflow-boundary.log`; failures reproduced: `findings/`; status corrected (`bc4ca9c`, this section) |
| P04-C02 | verified | U `recovery_test.go` (RUNNING → `active_run`; paused/unspecified/unknown → `unexpected_status`; closed → reconciled; terminal kept); R `TestWorkflowCReconcileRefusesActiveRuns` (awaiting approval and scheduled: `active_run`, nothing changed), `TestWorkflowDatabaseOutageReconcile` (closed run: `recorded_workflow_finalization_failed`, then `terminal_unchanged`) |
| P04-C03 | verified | U `deliverer_test.go` (binding before acknowledgment, already-started run verified then bound, binding failure not acknowledged, a different recorded run refused as a permanent mismatch, dead start settled, visibility lag; the store sets the run only when none is recorded, under a row lock, with no dedicated integration case); I `TestOutboxDeadHandlerSettlesAcceptedCommand`; R `TestWorkflowCUnboundStartAfterOutage` (binding recorded at delivery although the database then stays down), `TestWorkflowCDispatcherCrashAfterAcceptedStart` |
| P04-C04 | verified | R `TestWorkflowCLegacyUnboundRepair`: real legacy execution (`local-p04-verify-focused/`) and controlled fixture (both full runs): `unbound_closed_run` → reconcile binds and records once, repeat `terminal_unchanged`, one run, no effect |
| P04-C05 | verified | I `TestRecoveryLookupIsExactAndScoped` (exact ID, other environment absent); U diagnose limit and `truncated`; R `*/06-status.log` `journey` line, `*/13-diagnose.log` |
| P04-C06 | verified | B+R `TestMCPRequestApprovedInBrowser` (`*/09-mcp-client-and-matrix.log`, `*/mcp/milestones.txt`): MCP `followups_request` → opened by ID in the browser, reload, relogin, approved → `succeeded`, one follow-up, requested by the MCP client and decided by the web client; tenant B operator opening the ID sees nothing |
| P04-C07 | verified | B `followups.spec.ts` "a resend after the first 202 keeps observing through approval" (also a terminal resend) in `*/11-e2e.log` |
| P04-C08 | verified | B "changing only the contact sends a new request key" and "a lost response and a second click keep one execution"; I `TestRequestAtomicityAndIdempotency` |
| P04-C09 | verified | R `TestWorkflowCDispatcherCrashAfterAcceptedStart` (`*/workflows/milestones.txt`): barrier `dispatcher.start.accepted` confirmed by the process, container killed with the start `inflight` and no binding; worker paused; replacement got AlreadyStarted, verified and bound the same run before acknowledging (`delivered`, attempt 2); one run, one effect |
| P04-C10 | verified | R `TestWorkflowCWorkerCrashAfterEffectCommit`: barrier `worker.effect.committed` confirmed, container killed with the effect, success event and audit committed and the run still running; the replacement's retry returned the same follow-up; one effect, one success event, budgets unchanged, run completed |
| P04-C11 | verified | I `TestDecisionBindingRepair*` (earlier draft upgraded in place, cross-execution rows refused with nothing changed, no-op on final and fresh schemas, effective definitions checked); R real `local-dev` volume (attempt 1 and baseline comparison of attempt 2), final schema on `local-p04-verify` |
| P04-C12 | verified | `repository/02-evidence-self-test.log` and, after the owner's H01 finding on `53b4cf9` (an empty but failed volume query was read as a fresh start), `repository/05-evidence-self-test-d07e17f.log` with the storage-detection cases and a failing negative control; committed-tree refusal and freeze in both runs; hosted complete `make check` on `cda0c0e` and on the final `d07e17f`; independent review addressed; report |

Affected P04 gates on the corrected source: A03, A05, A06, A08, A09, A11, A15, A19, A20, A22, A23 and A24 have the corrective evidence above in addition to their first-run evidence (rows below); the unaffected gates keep their first-run evidence and were rerun in both procedure runs.

## RDV2-WS-P04 — Durable reference journey (local + GitHub Actions, 2026-12-06)

> **Reopened, then corrected, 2026-12-06 (-03:00).** The owner review of PR #6 at `542af6c` found defects F01-F06 and gaps that this first run did not detect. The corrective gates P04-C01..C12 are verified on `cda0c0e` ([RDV2-WS-P04-CORRECTIONS](#rdv2-ws-p04-corrections--pr-6-review-corrections-local--github-actions-2026-12-06)); the rows marked `verified after correction` below keep their first-run evidence and are verified for the corrected source by that section. Integrated into `main` at `13a66e3` through PR #6 on 2026-12-07 (row `Integration` of that section).

Prompt revision 1.0 ([prompts/RDV2-WS-P04.md](../../prompts/RDV2-WS-P04.md)). Branch `feat/rdv2-ws-p04-durable-journey` from `main` `cfe26c7`. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P04/`. Report (pt-BR): [RELATORIO-P04.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P04/RELATORIO-P04.md). Model mode: deterministic `mock` (`mock-followup@1`); no live inference. The effect is an internal follow-up record; no message leaves the system.

| Identity | Value | Evidence |
| --- | --- | --- |
| Code commits | `6b81d6a` (database), `323432b` (HTTP/MCP), `59efe76` (engine, worker, dispatcher), `ae51971` (web, web telemetry), `ef40707` (workflow suite, reconcile, evidence procedure), `4aaefde`, `7aaa9c3`, `ec8a0a5` (review and lint fixes), `7e9bdc5` (ADR amendments), `5c31676` (procedure: identity outage kept), `3381411` (documentation, CHANGELOG) | `repository/01-baseline-and-branch.log` |
| Runtime-tested source | `7e9bdc5db6bca73d99c9a588ffc3e62ea4bb6194`, clean build; release `local-835e7541e365`; local image IDs api `sha256:6686adf47275…`, web `sha256:24de7bc5597d…`, entry `sha256:00a71d5061f8…`, worker/dispatcher `sha256:a4e81c0e4cf9…` (not registry digests). `3381411` differs from it only in the evidence procedure (one environment variable) and documentation | `*/00-identity.log`, `repository/05-runtime-images.log` |
| Engine pins | Temporal Server 1.32.2 `sha256:7bf69188…0670`, admin-tools 1.32.2 `sha256:4a95866e…a754`, engine PostgreSQL 16.16 `sha256:9cd3f3bf…fa06`; Go SDK `go.temporal.io/sdk` v1.52.0, API v1.64.3 | `config/versions.lock.yaml`, `repository/05-runtime-images.log` |
| Complete `make check` | `3381411` in [run 47693635922](https://github.com/guiofsaints/rdv2-lab/actions/runs/47693635922), job `146221538092` (2026-12-06T19:47:57Z-19:54:32Z, Ubuntu 24.04, Go 1.26.11, Node 24.23.0, pnpm 10.34.9): `make_check_exit=0`, `0 issues.` twice, `No vulnerabilities found.`, contracts, generated drift, convention fixtures, CHANGELOG entry for `cfe26c7..3381411`. Helper `996b7c6` on new branch `ci/rdv2-ws-p04-durable-journey-source-check` (not part of the checked source). Branch push conventions run 47693568841: success | `repository/external-check/P04-make-check-job-146221538092.log` |
| Local `make check` | `3381411`: every step passed except `govulncheck` (vuln.go.dev denied by sandbox egress) | `repository/03-make-check-local-3381411.log` |
| Race detector | `go test -race -count=1 ./...` on `3381411`: exit 0. The build-tagged integration suite runs in the tester container, which has no C toolchain, so it runs without `-race` | `repository/04-go-test-race.log` |
| Procedure self-test | `ops/evidence/p04-evidence.sh <env> --self-test`: an injected failing step fails the verdict; the upgrade filter rejects a changed P03 row | `repository/02-evidence-self-test.log` |

**Runtime.** `ops/evidence/p04-evidence.sh` exit 0 for all 16 steps on `local-p03-verify` (upgrade from a **reconstructed** P03 baseline) and on fresh `local-p04-verify` (`*/commands.tsv`), both on release `local-835e7541e365`, run one after the other on `127.0.0.1:8443`. Each run: storage snapshot, `make up`, seed twice, upgrade comparison, workflow network/database boundary and idempotent setup jobs, status, smoke, entry headers, `make test-mcp` (MCP follow-up journey plus the P03 matrix), integration, e2e (27 passed; the 3 skipped specs are the P02 evidence-only specs, also skipped in P03), `make test-workflows`, `diagnose`, `down`/`up` preserving the completed execution and its engine history, and the redaction scan. The fresh run ran with `RDV2_PEER_PROJECT=rdv2-local-p03-verify` (the peer's PostgreSQL, engine database and engine running), so the isolation probe ran in both directions; on `local-p03-verify` it ran without a peer and skipped the cross-environment part.

**P03 regression supplement.** The first procedure version did not set `RDV2_MCP_OUTAGE=1`, so `TestIdentityOutage` was skipped in step 09 of both runs. It was then run on `local-p04-verify` with the same release: 12/12 MCP tests passed including the outage (`local-p04-verify/16-mcp-identity-outage.log`). `5c31676` corrects the procedure.

**Retained upgrade (reconstructed baseline).** The original P03 storage did not survive the fresh agent container. `local-p03-verify/p03-reconstruction/` rebuilds it from `cfe26c7` (release `local-77294a04a288`, clean): bootstrap, build, up, seed with the foreign tenant, smoke, snapshot (`snapshot-p03-baseline.txt`), down. The P04 upgrade (`04-upgrade-comparison.log`) changed only additive lines: migration `3`, the optional MCP scopes `executions:read` and `followups:request`, and the new engine volume. Tenants, memberships, contacts, the ownership record, Keycloak users, browser clients, realm default scopes and the application volume are identical. A first upgrade attempt is kept under `local-p03-verify/upgrade-attempt-1/`: its steps 00-08 passed, including the upgrade comparison, and then the harness was edited while it ran, which broke the run. That was a harness defect, not a product failure. The full procedure was then rerun on the same storage.

| Acceptance ID | Status | Evidence |
| --- | --- | --- |
| P04-A01 | verified | `repository/01-baseline-and-branch.log` (`origin/main` = merge-base = `cfe26c7`, P03 integrated); status corrected; ADR amendments 0004 A4, 0005 A4, 0006 A2, 0008 A2, 0010 A2, 0011 A2, 0013 A2; `repository/05-runtime-images.log`; `config/versions.lock.yaml` |
| P04-A02 | verified | `make check-contracts` (contract `0.3.0`, MCP schemas and fixtures) in `repository/03-make-check-local-3381411.log`; `TestRealClientFollowupJourney` (canonical tool schemas, HTTP/MCP parity); P03 MCP profile unchanged (`TestRealClientJourney`, `TestProtocolAndEdge`) |
| P04-A03 | verified after correction (F05) | integration `TestRequestAtomicityAndIdempotency` (`*/10-integration.log`); MCP exact replay → same execution, one start command (`*/mcp/milestones.txt`) |
| P04-A04 | verified | integration `TestOutboxLeaseFencingAndBudget` (foreign/expired-lease claim, attempt per claim, stale acknowledgments → lease lost, backoff, dead path, exhausted → `attempts_exhausted` without send); `*/13-diagnose.log` |
| P04-A05 | verified after correction (F02, missing pre-ACK boundary) | unit `TestStartDeliveryIdentityAndDeduplication` (accepted-before-ack, matching/mismatched identity, forged commands); `TestWorkflowRedeliveryAfterCompletion` |
| P04-A06 | verified after correction (F06) | `TestWorkflowRedeliveryAfterCompletion` (start + decision redelivered after completion: one run, one effect, no new events); unit test "terminal in PostgreSQL: no new start even if engine history is gone"; `TestDecisionSignalAfterCompletionIsDelivered` |
| P04-A07 | verified | integration `TestPreparationProposalAndBudgets` (immutable proposal, deadline = publication + 300 s on the database clock); `TestWorkflowApprovalWaitRestart` (same proposal and deadline after replacement) |
| P04-A08 | verified after correction (F03) | `TestRealClientFollowupJourney` (MCP token decision → 401; no approval tool or scope); integration `TestDecisionAuthorityAtomicityAndConflicts`; e2e viewer test |
| P04-A09 | verified after correction (schema divergence) | integration `TestDecisionAuthorityAtomicityAndConflicts`, `TestDecisionBindingIsPerExecution` |
| P04-A10 | verified | integration `TestDeadlineArbitration`; unit `TestNoDecisionExpiresAtTheDatabaseDeadline` |
| P04-A11 | verified after correction (F03) | e2e "request, immutable proposal, human approval and one follow-up" (`*/11-e2e.log`); `TestRealClientFollowupJourney` (MCP request → web approval → one follow-up); integration `TestEffectUniquenessAndCurrentAuthority` |
| P04-A12 | verified | e2e rejection test; `TestWorkflowAExpiryStart` + `TestWorkflowZRealExpiry` (real 300-second window, no accelerated clock: `expired`, zero effect, late approval refused). Accelerated: unit `TestNoDecisionExpiresAtTheDatabaseDeadline` |
| P04-A13 | verified | `TestWorkflowApprovalWaitRestart` (worker killed while `awaiting_approval`, same run/proposal/deadline/budget, one effect) |
| P04-A14 | verified | `TestWorkflowScheduledEngineRestart` (worker replacement and engine restart, no early effect, effect at the original due time); `TestFutureDueTimeIsNotEarly`; past due time → effect only after approval (`TestWorkflowApprovalWaitRestart`) |
| P04-A15 | verified after correction (F01, F02, missing effect boundary) | `TestWorkflowDatabaseOutageReconcile` (outage outlasts recording retries → run failed, projection unreconciled, no effect; `make reconcile-execution` twice: `recorded_workflow_finalization_failed`, then `none`; same run and budget); integration `TestEffectUniquenessAndCurrentAuthority` (same follow-up ID after a lost acknowledgment) |
| P04-A16 | verified | integration `TestEffectUniquenessAndCurrentAuthority`; unit `TestDelegatedReadCannotWidenRecordScope`, `TestEffectAuthorityNeverWidens`; P03 negatives (`TestPolicyParityAndConcealment`, `TestRevocationAndMissingAction`) |
| P04-A17 | verified | integration `TestPreparationProposalAndBudgets` (reservation before invocation, no refund, reuse, stale completion fenced, 3/3/6 bounds) |
| P04-A18 | verified | `TestWorkflowHistoryReplayAndSentinels` (real history replayed with the final code); unit `TestReplayRecordedHistory`, `TestPreparationFailureIsRecordedSafely`; `tests/architecture` rules (workflow-facing code reaches no database adapter or driver; I/O happens only in activities through the capability facade) |
| P04-A19 | verified after correction (F06) (local scope) | `TestWorkflowIsolation` on `local-p04-verify`: API → engine and engine database refused; worker → peer engine, engine database and application database by resolved address refused, with a positive control; unit `TestForgedInputNeverRunsActivities`; integration `TestForgedReferenceIsRefused`. Local Compose networks only; no shared-engine authorization is claimed |
| P04-A20 | verified after correction (F03-F05) | `TestRealClientFollowupJourney` (real PKCE client, list/call of all three tools); e2e lost-response/double-click and tenant-change tests |
| P04-A21 | verified | `TestWorkflowHistoryReplayAndSentinels` (9 needles, 0 found in decoded history, logs and traces); `*/15-redaction.log` (0 sensitive lines, 0 identity attribute keys, 0 web query strings); F02 reproduced and fixed (below) |
| P04-A22 | verified after correction (schema divergence, harness) | `local-p03-verify` upgrade; fresh `local-p04-verify`; seed reruns; smoke, entry, integration, MCP, e2e regressions; `*/14-down-preserves.log` |
| P04-A23 | verified after correction (harness) | hosted run above; `repository/02-evidence-self-test.log`, `repository/04-go-test-race.log` |
| P04-A24 | verified after correction (review) | this section, status, ADR amendments, CHANGELOG `Unreleased`, report; cleanup inventory in the report |

**Findings during P04**

- **F02 (P03 residual), fixed.** Web spans carried query strings in `http.target`. Reproduced with a synthetic marker (`/?rdv2marker=P04F02SENTINEL`); the web exporter now strips query strings and fragments (`apps/web/app/telemetry/redact.ts`), and the scan finds 0.
- **Review findings, fixed before the evidence runs:** an outbox claim now spends one attempt and exhausted commands are dead-lettered without a send; the dead path holds the fenced row; delegated reads cannot widen the recorded record scope; decisions are bound to their own execution by composite foreign keys.
- **Development defects, fixed:** a missing engine dynamic-config file; a web intent recomputed `dueAt` on resend (409); replay must use the original workflow ID.
- **Limitations:** engine gRPC is plaintext on the internal Compose network; `mock` only; no KEDA; the integration suite cannot use `-race` in its container; `local-dev` applied migration `00003` before the composite foreign keys were added (development environment only, see `local-dev/README.md`).

## RDV2-WS-P03 — Real MCP and enforceable API/edge contracts (local + GitHub Actions, 2026-12-06)

Prompt revision 1.0 ([prompts/RDV2-WS-P03.md](../../prompts/RDV2-WS-P03.md)). Branch `feat/rdv2-ws-p03-mcp-contracts` from `main` `9a33641`. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P03/`. Report (pt-BR): [RELATORIO-P03.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P03/RELATORIO-P03.md). Model mode: `none` / `not_executed`.

| Identity | Value | Evidence |
| --- | --- | --- |
| Code commits | `0524687` (identity), `42a04a9` (MCP adapter, contracts, entry, targets), `d0adfdb` (span query fix), `d4ae023` (live suite, evidence scripts) | `git log 9a33641..d4ae023` |
| Runtime-tested source | `d4ae02328ed8e9b69a00e586f7ee506c50a19866`, clean; release `local-c7c3b831774d`; local image IDs api `sha256:77c87aae0e02…`, web `sha256:ecbb43d870de…`, entry `sha256:69a4671044d2…` (not registry digests) | `*/00-identity.log` |
| Complete `make check` | `d4ae023` in [run 47672750401](https://github.com/guiofsaints/rdv2-lab/actions/runs/47672750401), job `146155439073` (2026-12-06T16:23:35Z-16:29:50Z, Ubuntu 24.04, Go 1.26.11, Node 24.23.0, pnpm 10.34.9): `make_check_exit=0`, `0 issues.` twice (normal and tagged incl. `mcp`), `No vulnerabilities found.`, contracts, generated drift, convention fixtures, CHANGELOG entry for `9a33641..d4ae023`. Helper `29bf280` on new branch `ci/rdv2-ws-p03-mcp-source-check` (not part of the checked source) | `repository/external-check/P03-make-check-job-146155439073.log` (sha256 `c6c4547f67e4901f…`) |
| Branch push check | `repository-conventions` [run 47672700433](https://github.com/guiofsaints/rdv2-lab/actions/runs/47672700433) on `d4ae023`: success | — |
| Local `make check` | every step passed except `govulncheck` (vuln.go.dev denied by sandbox egress); the hosted run above is the complete check | report §4 |
| Documentation commit | follows `d4ae023`; documentation and evidence only, no runtime check rerun on it | `git log d4ae023..` |

**Runtime.** `ops/evidence/p03-evidence.sh` exit 0 for all 14 steps on the retained `local-dev` (`local-dev/commands.tsv`) and the fresh `local-p03-verify` (`local-p03-verify/commands.tsv`), both on release `local-c7c3b831774d`, used sequentially on `127.0.0.1:8443`. Each run: storage snapshot before/after, `make up`, seed twice (second run creates nothing and reads the MCP client back), metadata through TLS, status, smoke, entry headers, `make test-mcp` with the identity outage (11 tests), integration, browser E2E (22 passed, 3 opt-in outage tests skipped there), fixture restoration, redaction of this run's logs/collector/evidence (0 markers). Sanitized client milestones: `*/mcp-milestones.txt`.

**Retained upgrade.** The P02 baseline (release `local-f2264c1aa0db` from `9a33641`; `local-dev/p02-baseline/`) was snapshotted before any P03 runtime touched it (`local-dev/first-upgrade-p02-to-p03/01-snapshot-p02-baseline.txt`). The first P03 `make up` + seed (`02`-`04`) changed only the added MCP client lines (`06-diff.txt`): table hashes, owners, migrations `1,2`, the ownership record, Keycloak users, browser clients, realm default scopes and the `pgdata` volume are identical; the final evidence run repeats the comparison against that baseline (`local-dev/04-upgrade-comparison.log`). Same source environment as P02 in this container (this sandbox's `local-dev` storage was created at the P02 baseline run; P02's original volumes do not survive between threads).

| Acceptance ID | Status | Evidence |
| --- | --- | --- |
| P03-A01 | verified | base `9a33641` = `origin/main`; P02 `verified`, A03 enforcement `deferred` preserved; ADR-0004 A3, ADR-0005 A3; this section |
| P03-A02 | verified | `go.mod` go-sdk v1.9.0 / jsonschema-go v0.4.3, `config/versions.lock.yaml`; `TestContractMCPProfileMatchesLockedSDK`; milestone 5: negotiated `2026-07-28`, only `server/discover`, no `initialize` |
| P03-A03 | verified | `*/03-seed-idempotency.log` (redacted read-back: public, S256, exact redirect, no other grant, audience, optional scopes, no offline access; second run creates nothing); snapshot comparisons (`04`) show the browser client and realm defaults unchanged |
| P03-A04 | verified | `*/05-mcp-metadata.log`; smoke `TestMCPEndpointAndDiscovery`; `TestProtocolAndEdge` (alias == native on issuer/endpoints/JWKS/S256/iss, 8 unknown paths → JSON 404) |
| P03-A05 | verified | `*/09-mcp-client-and-matrix.log` `TestRealClientJourney`, milestones 1-8 (401 challenge → PRM + RFC 8414 alias → Chrome login, S256, state, `resource` in both requests, callback `iss` → discover/list/call) |
| P03-A06 | verified | `TestTokenBoundaries` (real API↔MCP tokens, foreign-realm MCP token verified under its own realm then refused, refresh token, tampered signature, no-scope 403, query/cookie); verifier unit tests in `repository/02-adapter-architecture-verifier-race.log` for expiry/nbf/issuer/audience/client/algorithm (test-only keys) |
| P03-A07 | verified | `TestPolicyParityAndConcealment`, `TestRevocationAndMissingAction`, `TestConcurrentPrincipals`; integration pool tests (`*/10-integration.log`); `*/12-fixtures-restored.log` |
| P03-A08 | verified | `TestForgedAuthorityAndApproval` (only `contacts_get`; `contacts_approve` → `-32602`; forged arguments/`_meta`/headers ignored or `invalid_request`); architecture rules |
| P03-A09 | verified | `TestProtocolAndEdge` (header/version/method/media type/size/origin negatives, `405 Allow: POST`); `*/08-entry-headers.log` (new locations, spoofed headers, MCP headers forwarded unchanged) |
| P03-A10 | verified | `repository/01-check-contracts-and-negative-fixtures.log`; published-schema comparison in milestone 6 and `mcpapi` tests |
| P03-A11 | verified | `repository/03-generated-drift-negatives.log` (extra, missing, modified output each fail; clean regeneration passes); hosted `make check` |
| P03-A12 | verified | `*/07-smoke.log`, `08`, `10`, `11` on both environments |
| P03-A13 | verified | `local-dev/first-upgrade-p02-to-p03/`, `local-dev/04-upgrade-comparison.log`; `local-p03-verify/` (fresh storage, first seed creates realm/clients/users) |
| P03-A14 | verified | `TestTelemetryCorrelation` (collector trace: `mcp tools/call` + `customer_service.GetContact`, environment and release); `TestZZLeakScan` and `*/13-redaction.log`; findings F01/F02 below |
| P03-A15 | verified | hosted run 47672750401 on `d4ae023` (complete, `govulncheck` included) |
| P03-A16 | verified | this section, status, ADR amendments, CHANGELOG `Unreleased`, report |

**Findings during P03** (original failures kept under `local-dev/findings/`):

- **F01, fixed (`d0adfdb`).** The live leak scan found a bearer token from the query-credential probe in the collector: otelhttp recorded `url.query` on API spans (pre-existing since P01 for any path). The router now hides the query from instrumentation and restores it for the application; `TestQueryStringsStayOutOfSpans` failed before the fix and passes after; the rerun scan is clean (`F01-leak-scan-before-fix.log`, `F01-leak-scan-after-fix.log`).
- **F02, test-induced, test corrected.** The same scan found authorization codes in the web runtime's `http.target` for `/login/callback`: the test's web-client login used `response_mode=query`. The real web client uses `fragment`, so codes never reach the web server; the test now does the same. The web instrumentation still records query strings when one is sent (residual, outside P03's MCP scope).
- **W01.** The first `make test-mcp` directly after `make up` got `503` from the RFC 8414 alias while the entry was being recreated (`W01-first-run-after-up.log`); it passed on rerun. The evidence procedure waits (bounded) for the alias before testing.
- The values from F01/F02 (expired 300 s tokens, single-use codes already redeemed) remain only in the ignored private collector file `artifacts/private/environments/local-dev/otel/traces.jsonl`; removal is a cleanup candidate for owner approval.

## RDV2-WS-P02 post-verification closeout (local + GitHub Actions, 2026-12-06)

Maintenance on `fix/rdv2-ws-p02-build-ref-safety`, created from the reviewed `main` head `183a825`; [PR #3](https://github.com/guiofsaints/rdv2-lab/pull/3), **not integrated** (integration needs a fresh owner authorization). P02 stays `verified`, server-side enforcement of A03 stays `deferred`, P03 is not started. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P02-CLOSEOUT/`. Report (pt-BR): [RELATORIO-P02-CLOSEOUT.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P02-CLOSEOUT/RELATORIO-P02-CLOSEOUT.md).

**Source identities.** A result belongs only to the source in its row.

| Role | Identity | Evidence |
| --- | --- | --- |
| Baseline | `183a8254ba8031c5dd811bc52e7628e9665e99af` (`main`, PR #2); 0 code/config/test files changed since the fully checked `1b6d40c` | `preflight/01-baseline.log` |
| Maintenance commits | `d92e3a7` (5.1 build source ref), `3ce118d` (5.2 commitlint diagnostic), `468b4eb` (5.3 ADR-0014 A2), `6fa5568` (5.4 wording) | `git log 183a825..6fa5568` |
| Maintenance source (runtime and full check) | `6fa55682d2605c287ff3ededc76851e3735c5d30`, state `clean`, ref `refs/heads/fix/rdv2-ws-p02-build-ref-safety`, content digest `sha256:12973645f78f2f82c2bfb6edbd42fabd0304831e16217c7b9c43b7eef7201ad0`, release `local-12973645f78f` | `runtime/local-dev/01-build.log`, `05-provenance-labels.log` |
| Helper workflow commit | `dcb7b5a0853e213f99a170cc94b1d893360e0941` on the new branch `ci/rdv2-ws-p02-closeout-maintenance-check`; it checks out `6fa5568` explicitly and is not part of the checked source; the earlier helpers were not reused | `.github/workflows/p02-closeout-check-once.yml` on that branch |
| Later documentation/evidence commit | this index, [status](status.md), the report and the files in this directory; no code, configuration or test change after `6fa5568`; the full check did not run on it | `git diff --stat 6fa5568..HEAD` |

**Verification matrix.**

| SHA | Check | Command or URL | Exit | Evidence |
| --- | --- | --- | --- | --- |
| `183a825` + new test only | 5.1 before | `go test -count=1 -run TestBuildSourceRefIsDataAtBothShellBoundaries -v ./ops/rdv2ctl/` | 1: 10 of 13 subtests fail; markers m1, m2, m4 created at the source-id boundary, m5-m7 when build.env was loaded, m3 had no diagnostic; `BASH_ENV`, `PATH` and a spaced key accepted; the 3 supported-ref round trips pass | `regressions/5.1-source-ref-before.log` |
| `183a825` + uncommitted fix (= `d92e3a7`) | 5.1 after | same, then `go test -count=1 ./ops/rdv2ctl/` | 0, 13/13; package 0 | `regressions/5.1-source-ref-after.log` |
| `183a825` checker | 5.2 before | `node --test --test-name-pattern 'missing commitlint' ops/conventions/conventions.test.mjs` | 1: `TypeError: (r.stdout + r.stderr).trim is not a function` | `regressions/5.2-commitlint-missing-before.log` |
| uncommitted fix (= `3ce118d`) | 5.2 after and normal path | same; the diagnostic on a copy without `node_modules`; `node --test ops/conventions/conventions.test.mjs` | 0; diagnostic exit 1 naming `make bootstrap`; suite 26/26 | `regressions/5.2-commitlint-missing-after.log` |
| `6fa5568` | build, provenance, smoke | `make build`, `make up ENV=local-dev`, `make seed ENV=local-dev`, `make smoke ENV=local-dev`, image labels vs `build.env`, `make status`, `make down ENV=local-dev` | 0 each (smoke includes `TestBuildRecordsItsSourceRef`) | `runtime/local-dev/01-06*.log` |
| `6fa5568` | local `make check` | `make check` | 2: only `govulncheck` (vuln.go.dev denied by the sandbox proxy); every other group passes, 16 commits validated | `check/01-local-make-check.log` |
| `6fa5568` | complete `make check` | [run 47658007075](https://github.com/guiofsaints/rdv2-lab/actions/runs/47658007075), job `146108837281` (2026-12-06T13:57:55Z-14:03:26Z, Ubuntu 24.04 image `20261129.29.1`, Go 1.26.11, Node 24.23.0, pnpm 10.34.9) | `make_check_exit=0`; `0 issues.` twice, `No vulnerabilities found.`, 26 convention fixtures, 16 commits validated, CHANGELOG entry for `183a825..6fa5568` | `external-check/P02-CLOSEOUT-make-check-job-146108837281.log` (sha256 `06bdfd77…`) |
| `6fa5568` | `repository-conventions`, branch push | [run 47657922143](https://github.com/guiofsaints/rdv2-lab/actions/runs/47657922143), job `146108553934` (`EVENT_NAME=push`, `BEFORE_REF` all zeros) | success | `external-check/P02-CLOSEOUT-branch-push-conventions-job-146108553934.log` |
| `183a825` (main) | integration read-back | `gh api .../pulls/{1,2}`, `.../actions/runs/...` | PR #2 merged 2026-12-06T09:14:02Z, head `183a825`; main-push run 47632004868 success | `remote/01-pr-integration-readback.log` |

The PR #3 head check (the evidence commit) is recorded in the PR; it is a conventions check, not the full check.

**Cleanup.** Read-only inventory: `cleanup/01-inventory.log`. At first nothing was removed, because the owner had not given an instruction to execute the cleanup.

**Integration and cleanup (2026-12-06, after owner decisions at 14:09:43Z and 14:09:45Z).** Integration: `origin/main` was confirmed at `183a825`, an ancestor of the PR head `a8404d6`, and the PR-head check was green ([run 47658822309](https://github.com/guiofsaints/rdv2-lab/actions/runs/47658822309)). `main` was fast-forwarded without force to `a8404d6`, and [PR #3](https://github.com/guiofsaints/rdv2-lab/pull/3) shows as merged at 14:10:07Z. The `main` push check is green ([run 47659214437](https://github.com/guiofsaints/rdv2-lab/actions/runs/47659214437), `BEFORE_REF=183a825`). Evidence: `remote/02-pr3-integration.log`, `external-check/P02-CLOSEOUT-main-push-conventions-job-146112637692.log`. Cleanup, approved without branch deletion: removed `/home/user/rdv2-p01-baseline` (its private-dir symlink unlinked first, target unchanged), `/tmp/p02a-helper`, `/tmp/rdv2-closeout-helper`, the six `/tmp` trees and `tests/e2e/test-results/`, plus the listed scratch files. Kept: both P02 work branches, every `ci/` helper, volumes, images and evidence (`cleanup/02-cleanup-execution.log`). The full check stays bound to `6fa5568`.

## RDV2-WS-P02-A (local, 2026-12-06)

Corrective increment on `fix/rdv2-ws-p02-a-closeout-corrections`, created from the reviewed P02 source `717cd5f`. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P02-A/`. The original `RDV2-WS-P02` evidence below stays as historical observation; nothing here re-labels it. Report (pt-BR): [RELATORIO-P02-A.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P02-A/RELATORIO-P02-A.md).

**Source identities.** A result belongs only to the source in its row.

| Role | Identity | Evidence |
| --- | --- | --- |
| Original runtime-tested source | `629dd90ec4a41b81dd19db06a00e38f438c5ba0a`, release `local-99be1dfe1b71` | `RDV2-WS-P02/*/commands.tsv` |
| Original externally checked source | `717cd5f56da339b42b3082ac8d98ee160fd839be`; [run 47622916705](https://github.com/guiofsaints/rdv2-lab/actions/runs/47622916705), job `145997819924`, `make_check_exit=0`; helper `0e0f303` on `ci/rdv2-ws-p02-fixed-source-check` | `external-check/P02-make-check-job-145997819924.log` (sha256 `b1d81524…`) |
| Corrections | `df6422e` (F01-F03), `3dc225d` (G01-G03), `8370049` (G04), `1b6d40c` (W01) | `regressions/` |
| Corrected runtime-tested source | `1b6d40c5bb585321fed3554502ec690ad125ec2a`, state `clean`, ref `refs/heads/fix/rdv2-ws-p02-a-closeout-corrections`, content digest `sha256:5fdcbc95e40baa8ab57c94c7d5ac49130097e880ae5117658d4428c17f0d0074`, release `local-5fdcbc95e40b` | `runtime/*/00-identity.log`, `runtime/local-closeout-upgrade/05-p02-build.log` |
| Corrected full-check source | `1b6d40c` (the same commit); [run 47629333594](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594), job `146017988000`, `make_check_exit=0` (2026-12-06T08:43:16Z-08:48:52Z, Ubuntu 24.04 runner image `20261129.29.1`, Go 1.26.11, Node 24.23.0, pnpm 10.34.9; 15 check groups incl. `0 issues.` twice, `No vulnerabilities found.`, 8 deterministic generated outputs, 25 convention fixtures, 10 commits validated) | `external-check/P02-A-make-check-job-146017988000.log` (sha256 `a858cec4…`) |
| Helper workflow commit | `c8405a15f4be78ff4f5ebd9711ec18d281f42760` on the new branch `ci/rdv2-ws-p02-a-corrected-source-check`; it checks out `1b6d40c` explicitly and is not part of the checked source | `.github/workflows/p02-a-check-once.yml` on that branch |
| Later documentation/evidence commits | this index, [status](status.md), report and the files in this directory; no code, configuration or test change after `1b6d40c` | `git diff --stat 1b6d40c..HEAD` |

Builds of release `local-5fdcbc95e40b` from the same recorded source had different observed local image IDs (`runtime/local-dev/00-identity.log`: api `sha256:7e4e3f24b14d…`; later runs: api `sha256:fc303877c827…`, web `sha256:71eec335d124…`, entry `sha256:52ef91597c6c…`), while the recorded image configuration creation times were unchanged. The cause was not established. A matching source revision or content digest identifies the build inputs; it does not prove byte-identical images. Registry digests (P07 onward) identify published artifacts. *Wording corrected 2026-12-06 by the RDV2-WS-P02 post-verification closeout: an earlier version attributed the difference to the containerd image store and called the source revision and content digest authoritative for artifact identity; the evidence established neither.*

**Findings.** Before = the reviewed implementation (`717cd5f`, runtime code identical to `629dd90`/`local-99be1dfe1b71`); after = `1b6d40c`/`local-5fdcbc95e40b`.

| Finding | Before (reproduced) | Correction | After |
| --- | --- | --- | --- |
| F01 logout hint in URL/error log | `regressions/F01-F03-browser-before.log`: POST-logout test fails (GET with `id_token_hint`); `regressions/F01-entry-error-log-path.log`: with Keycloak stopped, a synthetic GET hint reaches the entry error log (1 line), a POST body hint does not (0) | `df6422e`: adapter POST logout, app session retired first, retiring adapter scrubbed after the form is prepared, only that form's sensitive fields removed | `runtime/*/08-e2e.log`: three F01 tests and the gated outage test (`evidence.spec.ts`, real entry, Keycloak stopped, 502/504, entry logs: 0 JWT, 0 marker, 0 `id_token_hint`) pass |
| F02 late refresh restores tokens | `regressions/F02-lifecycle-unit.log` (mutated copy without the settlement scrub: 2 of 7 fail) and `F01-F03-browser-before.log` (held refresh after logout: tokens found in the page) | `df6422e`: `AuthLifecycle` epoch, retiring-instance scrub, guarded callbacks | `regressions/after/F02-lifecycle-unit-after.log` (7/7), `runtime/*/08-e2e.log` (two F02 browser tests, heap scan count 0) |
| F03 `/me` discarded by contact edits | `F01-F03-browser-before.log`: 3 F03 tests fail (profile never loads after an early edit; selector never appears) | `df6422e`: contact-request sequence separate from the session epoch; Read disabled only while `/me` is pending | `runtime/*/08-e2e.log`: five F03 tests pass, including the multi-membership persona `multi-tenant-operator` |
| G01 prepared stable release impossible | `regressions/G01-G03-conventions-before.log`: 2 G01 fixtures fail | `3dc225d`: one declared `release.prepared` untagged section | `regressions/after/G01-G03-conventions-after.log` (25/25) |
| G02 RC precedence | same log: G02 matrix fails (`rc.1` after `rc.2` accepted) | `3dc225d`: closed-syntax SemVer comparator | same, 25/25 |
| G03 CHANGELOG range on `main` | same log: consecutive-main-push and trusted-input fixtures fail | `3dc225d`: `EVENT_NAME`/`BASE_REF`/`BEFORE_REF` from the event; hook passes the previous SHA | same, 25/25; CI [run 47628075210](https://github.com/guiofsaints/rdv2-lab/actions/runs/47628075210) on `1b6d40c` with `EVENT_NAME=push` (`external-check/P02-A-conventions-job-146014024202.log`) |
| G04 `source.ref: refs/heads/main` on work-branch builds | `regressions/G04-provenance-before.log` | `8370049`: local records declare `from-build`; the build records `refs/heads/<branch>` or `detached` in `build.env` and image labels | `regressions/after/G04-smoke-local-dev.log` (`TestBuildRecordsItsSourceRef`), `ops/rdv2ctl` unit test (work branch, branch also in `main`, detached) in `make check` |
| W01 tagged test lint | `regressions/W01-tagged-lint-before.log`: 4 `errcheck` findings (2 entry, 2 smoke) behind a standard `0 issues.` | `1b6d40c`: close errors checked; new `make check` step "golangci-lint (tagged tests)" | `regressions/after/W01-tagged-lint-after.log` (0 issues), `runtime/*/07-entry-headers.log` |

**Runtime on the corrected build.** `ops/evidence/p02-evidence.sh` exit 0 for all 12 steps on retained `local-dev` (`runtime/local-dev/commands.tsv`; 25 browser tests including the gated outage tests; redaction 0) and on the upgraded `local-closeout` (`runtime/local-closeout/commands.tsv`). `make smoke ENV=local-dev` exit 0 (`regressions/after/G04-smoke-local-dev.log`). No fresh-P02-storage rerun: the fresh-storage targets now hold retained volumes, and recreating a volume is not authorized.

**C11 first retained-storage upgrade (RECONSTRUCTED fixture).** `runtime/local-closeout-upgrade/`: storage created in this sandbox by the P01 release (`304864c`, `local-ee6e8249024b`), not storage that predates P02. Before: schema v1, ownership row (`03-p01-state.log`). First P02 `make up`: identity role and database created, migration `applied:[2]`, `ownership_initialized:false` (`06-p02-first-up.log`); first `make seed` created the realm, client and users (`07-p02-first-seed.log`). After: same cluster system identifier, volume, ownership row and digest, instance record and P01 secret files (`12-compare-rerun.log`). Rerun: no identity object, `applied:[]`, seed `0 rows created` (`09`, `10`). The first comparison (`12-compare.log`, exit 1) used a wrong pattern for the secret-file lines in the driver; the corrected read-only rerun is `12-compare-rerun.log`. Driver: `c11-driver.sh`. The volume `rdv2-local-closeout_pgdata` is kept for owner-approved cleanup.

**Revised P02 matrix.** "Earlier" keeps the RDV2-WS-P02 observation; "P02-A" names only what the new runs add.

| Acceptance ID | Status | Earlier evidence (P02, `629dd90` / `717cd5f`) | P02-A evidence (`1b6d40c` / `local-5fdcbc95e40b`) |
| --- | --- | --- | --- |
| P02-A01 | verified | preflight, baseline `304864c` | `preflight/01-refs-and-remote.log`, `preflight/02-owner-clone-readonly.log` (C01) |
| P02-A02 | verified | conventions on the six P02 commits | 4 corrections + helper validated by hooks, `make check-conventions`, CI (C02) |
| P02-A03 | implemented; server-side enforcement deferred (owner decision 2026-12-06; plan) | 18 fixtures, hooks, CI | G03 fixtures and event inputs; `remote/01-remote-state-readback.log`: rulesets 403 "Upgrade to GitHub Pro", branch protection 403 for the integration, `main.protected=false` (C08, C13) |
| P02-A04 | verified | release fixtures (reopened by G01/G02) | G01/G02 fixtures 25/25; no tag or release created (C06, C07) |
| P02-A05 | verified | provisioning, seed twice, restart | `runtime/local-dev/02`, `10`; first upgrade transcript `runtime/local-closeout-upgrade/` (C11) |
| P02-A06 | verified | discovery/JWKS, entry headers | `runtime/*/03`, `05`, `07` |
| P02-A07 | verified | Code+PKCE, refresh, logout (reopened by F01/F02) | F01/F02 browser tests, outage logout (C03, C04) |
| P02-A08 | verified | 21 invalid-token unit cases (`exp` required; `nbf`/`iat` validated when present) | unchanged code; hosted `make check` on `1b6d40c` |
| P02-A09 | verified | foreign realm rejected | `runtime/*/08-e2e.log` (`foreign-realm.spec.ts`) |
| P02-A10 | verified | Go policy matrix; browser profile experience reopened by F03 | F03 browser tests incl. multi-membership (C05) |
| P02-A11 | verified | viewer field, identical 404s | `runtime/*/06`, `08` |
| P02-A12 | verified | `MaxConns=1` pool | `runtime/*/06-integration.log` |
| P02-A13 | verified | shared facade, boundaries | hosted `make check` on `1b6d40c` |
| P02-A14 | verified | contracts, RFC 9457/6750 | hosted `make check`; `runtime/*/04`, `05` |
| P02-A15 | verified | late contact response after logout (reopened by F01-F03) | F01-F03 browser tests and lifecycle unit tests (C03-C05) |
| P02-A16 | verified | rotation, outage, recovery | `runtime/*/08-e2e.log` (`evidence.spec.ts`) |
| P02-A17 | verified | trace context, redaction 0 | `runtime/*/09`, `11`; outage-logout entry log scan (C03) |
| P02-A18 | verified | `717cd5f`: run 47622916705 exit 0 | hosted [run 47629333594](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594) on `1b6d40c`, `make_check_exit=0`, `No vulnerabilities found.` (`external-check/P02-A-make-check-job-146017988000.log`) (C12) |
| P02-A19 | verified | P02 documents | CONTRIBUTING, ADR-0009/0013/0014 amendments, playbooks, identity docs, CHANGELOG `Unreleased`, this index, status, report (C14); owner accepted the increment for integration 2026-12-06 |

**Integration (2026-12-06).** Owner request: integrate into `main`; GitHub Pro deferred. [PR #1](https://github.com/guiofsaints/rdv2-lab/pull/1) check green on `471170f` ([run 47631348094](https://github.com/guiofsaints/rdv2-lab/actions/runs/47631348094), `EVENT_NAME=pull_request`, `BASE_REF=304864c`); `main` fast-forwarded `304864c..471170f` with a normal push, so `main` holds the same tested SHAs (GitHub's rebase button would have recreated them); PR #1 reports `merged`; `main` push check green ([run 47631528809](https://github.com/guiofsaints/rdv2-lab/actions/runs/47631528809), `BEFORE_REF=304864c`). Evidence: `remote/02-main-integration.log`, `external-check/P02-A-pr1-conventions-job-146024375844.log`, `external-check/P02-A-main-push-conventions-job-146024962157.log`. **P02 status: `verified`**, with server-side enforcement of A03 `deferred` by the owner.

**Later event (recorded by the post-verification closeout).** The paragraph above is the observation made at 2026-12-06 06:10 -03:00. Afterwards, [PR #2](https://github.com/guiofsaints/rdv2-lab/pull/2) (the documentation and evidence of that integration, head `183a825`) passed its check ([run 47631855015](https://github.com/guiofsaints/rdv2-lab/actions/runs/47631855015)) and was merged on 2026-12-06 at 06:14:02 -03:00 (09:14:02Z) by a fast-forward `471170f..183a825`; the `main` push check on `183a825` is green ([run 47632004868](https://github.com/guiofsaints/rdv2-lab/actions/runs/47632004868)). Evidence: `../RDV2-WS-P02-CLOSEOUT/remote/01-pr-integration-readback.log`. The complete `make check` evidence remains bound to `1b6d40c`; it did not run on `183a825`, which adds only documentation and evidence.

**P02-A acceptance.**

| ID | Status | Evidence |
| --- | --- | --- |
| C01 | verified | `preflight/` |
| C02 | verified | commit hooks, `make check-conventions`, CI runs 47628075210 and [47629333491](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333491) (helper) |
| C03 | verified | F01 rows above |
| C04 | verified | F02 rows above |
| C05 | verified | F03 rows above |
| C06 | verified | G01 fixtures |
| C07 | verified | G02 matrix |
| C08 | verified | G03 fixtures and CI inputs |
| C09 | verified | G04 rows above; ADR-0013 Amendment A1 |
| C10 | verified | W01 rows above |
| C11 | verified (reconstructed fixture) | `runtime/local-closeout-upgrade/` |
| C12 | verified | hosted [run 47629333594](https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594) on `1b6d40c`, `make_check_exit=0`, `No vulnerabilities found.` (`external-check/P02-A-make-check-job-146017988000.log`); runtime rows above |
| C13 | settings verified; enforcement deferred (owner decision) | `remote/01-remote-state-readback.log`, `remote/02-main-integration.log` |
| C14 | verified | reviewed diff `717cd5f..HEAD`; owner integration request 2026-12-06 |
| C15 | verified | report; P03 not started |

Corrections to the historical P02 report (kept unchanged as history): its sixth commit is `717cd5f` (not "(seguinte)"); the verifier requires `exp` and validates `nbf`/`iat` when present (not "requires `exp`/`nbf`/`iat`"); its Windows checkout line was an observation at that time, re-inspected read-only on 2026-12-06 (`preflight/02-owner-clone-readonly.log`: `feat/rdv2-ws-p02-identity-authorization` at `717cd5f`, clean).

## RDV2-WS-P02 (local, 2026-12-05)

Product commits on `feat/rdv2-ws-p02-identity-authorization`: `ff6917c` (conventions, T01), `ea37acb` (identity), `7d4228d` (contacts and contract 0.2.0), `290a733` (web), `629dd90` (evidence procedure); documentation and evidence follow in a separate commit. Procedure: `ops/evidence/p02-evidence.sh <env-id>` on the retained `local-dev` (storage reconstructed from P01 `304864c` images in this sandbox, see `local-dev/00-p01-reconstructed-baseline.txt`) and on the fresh `local-verify`. Built from `629dd90ec4a41b81dd19db06a00e38f438c5ba0a`, source `clean`, content digest `sha256:99be1dfe1b7176325cb753eb06c32150b1551c62ee716f89f0c2e10d840723fb`, release `local-99be1dfe1b71`. Paths are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P02/`. Report (pt-BR): [RELATORIO-P02.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P02/RELATORIO-P02.md).

**P02 status: `implemented`, not `verified`.** Open: the `govulncheck` sub-check of `make check` (vuln.go.dev denied by the sandbox egress, same as P01) and remote enforcement (rulesets need GitHub Pro for this private repository, branch protection is not accessible to the integration, repository-settings writes are refused by the agent proxy, and `main` does not exist).

| Acceptance ID | Local or GCP | Status | Command or procedure | Result path | Commit/release | Timestamp |
| --- | --- | --- | --- | --- | --- | --- |
| P02-A01 | local | verified | preflight (pt-BR), baseline `304864c`, P01 ancestry, version inventory | `local-dev/00-p01-reconstructed-baseline.txt`, `config/versions.lock.yaml` | `ff6917c` | 2026-12-05T21:20-03:00 |
| P02-A02 | local + GitHub Actions | verified | CONTRIBUTING/CHANGELOG/ADR-0014/playbook/pinned skills; `make check-conventions` on every P02 commit | `repository/04-make-check.txt`, `repository/05-check-conventions.txt` | `ff6917c`..HEAD | 2026-12-05T22:22-03:00 |
| P02-A03 | local + GitHub Actions | implemented; remote enforcement blocked | 18 isolated fixtures, hooks, CI workflow `repository-conventions`; rebase-only settings and required check not activatable here | `repository/01-first-commit-prevalidation.txt`, `repository/02-convention-fixtures.txt`, `repository/03-remote-enforcement.txt` | `ff6917c` | 2026-12-05T22:23-03:00 |
| P02-A04 | local | verified | release-policy fixtures (`make check-release` positive/negative, pending template not publication-ready); no tag or release created | `repository/02-convention-fixtures.txt` | `ff6917c` | 2026-12-05T22:22-03:00 |
| P02-A05 | local | verified | fresh `local-verify` and retained `local-dev`: provisioning, migration, `make seed` twice, Keycloak/API restart, ownership row unchanged | `*/01-up.log`, `*/02-seed-idempotency.log`, `*/10-restart-persistence.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A06 | local | verified | discovery/JWKS through TLS, canonical issuer, entry header test incl. Keycloak locations, closed admin paths, startup without cycle | `*/03-discovery-jwks.log`, `*/05-auth-boundary.log`, `*/07-entry-headers.log`, `*/01-up.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A07 | local | verified | Chrome E2E: Code+PKCE S256, exact redirect, state/nonce, operator read, refresh success/failure, callback errors, logout, reload, storage scan | `*/08-e2e.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A08 | local | verified | verifier unit tests: 21 independently signed invalid cases (signature, HS256/none, kid, exp/nbf/iat, issuer, audience, ID/refresh token, azp, subject) | `repository/04-make-check.txt` (`internal/platform/identity`) | `629dd90` | 2026-12-05T22:22-03:00 |
| P02-A09 | local | verified | real Code+PKCE token from identity-only realm `rdv2-local-foreign`, verified by a test verifier, rejected by the API (`401 invalid_token`) | `*/08-e2e.log` (`foreign-realm.spec.ts`) | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A10 | local | verified | fixture matrix, missing action `403`, policy changes with the same token, `/me` zero/single/multiple/invalid selector | `*/06-integration.log`, `*/08-e2e.log`, `repository/04-make-check.txt` (`httpapi`) | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A11 | local | verified | viewer read without `email` (body and DOM), identical `404` for unassigned, missing, foreign-tenant and unauthorized selector; operator A cannot read B | `*/08-e2e.log`, `*/06-integration.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A12 | local | verified | `MaxConns=1` pool: A→B→A alternation, cancellation, empty/zero context, invalid id | `*/06-integration.log` (`TestSingleConnectionPoolReuse`) | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A13 | local | verified | shared facade used by HTTP; architecture rules; web boundary (no DB/admin credentials in Next) | `*/06-integration.log`, `repository/04-make-check.txt` (architecture, web boundary) | `629dd90` | 2026-12-05T22:22-03:00 |
| P02-A14 | local | verified | contract tests, generated drift, RFC 9457/6750 through the entry | `repository/04-make-check.txt`, `*/05-auth-boundary.log`, `*/04-auth-config.log` | `629dd90` | 2026-12-05T22:22-03:00 |
| P02-A15 | local | verified | late response after logout (remote logout failing) does not restore data; config agrees with `/version` | `*/08-e2e.log`, `*/04-auth-config.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A16 | local | verified | rotation/unknown key/cold-cache unit tests; real outage: cached key works, cold cache `503`, recovery | `repository/04-make-check.txt`, `*/08-e2e.log` (`evidence.spec.ts`) | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A17 | local | verified | controlled `traceparent` for an allowed and a denied read, environment/release resource attributes; redaction scan 0 markers | `*/09-telemetry.log`, `*/11-redaction.log` | `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A18 | local | implemented; `govulncheck` blocked | `make check` exit 2 with only `govulncheck` failing (vuln.go.dev denied); build, integration, entry, smoke-equivalent and E2E on fresh and retained storage pass | `repository/04-make-check.txt`, `*/commands.tsv` | `629dd90` / `local-99be1dfe1b71` | 2026-12-05T22:22-03:00 |
| P02-A19 | local | implemented | documents, ADR amendments, status, plan, CHANGELOG and pt-BR report updated | this index, report | documentation commit | 2026-12-05T22:22-03:00 |

Model: not executed. Cloud: not executed. MCP: not implemented (P03). Image IDs are local Docker IDs, not registry digests.

## RDV2-WS-P01-CLOSEOUT (local, 2026-12-05, corrective re-verification)

Corrections F01-F04 at `1f96e31`, harness assertion follow-up at `ef1da3d`. Procedure: `RDV2_EVIDENCE_ROOT=artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT ops/evidence/p01-evidence.sh <env-id>` on the retained `local-dev` and on the fresh task-owned `local-closeout`, plus `--self-test` on `local-dev`. Built from `ef1da3dd7e3da1ecdf231fed173662974f33cc31`, source `clean`, content digest `sha256:6979222d0af388b10ca378e3d728df101fff736830c7d88ba7caee3391afad77`, release `local-6979222d0af3`. Paths below are relative to `artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT/`. Report (pt-BR): [RELATORIO-P01-CLOSEOUT.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P01-CLOSEOUT/RELATORIO-P01-CLOSEOUT.md). This table supersedes the status column of the first-run table below, which is kept as history.

**P01 status: `verified` (2026-12-05).** The complete `make check` passed on `4ade52374031c1f3c30112370f8c38935ef9ffc7` in GitHub Actions run [47582551395](https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395) (exit 0; job log and provenance in `supplementary-review/github-actions-47582551395/`). Runtime evidence stays attributed to the sandbox runs at `ef1da3d`; the delta to `4ade523` and to the documentation closure adds evidence and documents only, so the stack was not rerun on GitHub. The failing sandbox `03-check.log` files are kept as history.

| Acceptance ID | Local or GCP | Status | Command or procedure | Result path | Commit/release | Timestamp |
| --- | --- | --- | --- | --- | --- | --- |
| P01-A01 | local | verified | source and tool identity | `*/00-source-and-tools.txt` | `ef1da3d` | 2026-12-05T19:40-03:00 |
| P01-A02 | local + GitHub Actions (check only) | verified | complete `make check` exit 0 on `4ade523` (run 47582551395); `make build` exit 0 and frozen installs in the sandbox; sandbox `make check` exit 2 (govulncheck egress) kept as history | `supplementary-review/github-actions-47582551395/job-145870127781-check.log`, `*/04-build.log`, `*/build.env`, `*/03-check.log` | `4ade523` (check), `local-6979222d0af3` (build) | 2026-12-05T20:31-03:00 |
| P01-A03 | local | verified | contract tests and `check-generated` inside `make check` | `*/03-check.log` | `ef1da3d` | 2026-12-05 |
| P01-A04 | local | verified | fresh `local-closeout` volume, `make migrate` rerun, integration | `local-closeout/05-up.log`, `07-migrate-rerun.log`, `09-integration.log` | `local-6979222d0af3` | 2026-12-05T19:44-03:00 |
| P01-A05 | local | verified | database outage through the entry, degraded UI | `*/13-db-unavailable.log`, `ui-degraded.png` | `local-6979222d0af3` | 2026-12-05 |
| P01-A06 | local | verified | entry header policy (F01) and Chrome with TLS verification | `*/10-entry-headers.log`, `f01-regression/`, `*/11-e2e-ready.log`, `ui-ready.png` | `local-6979222d0af3` | 2026-12-05 |
| P01-A07 | local | verified | `make smoke` | `*/08-smoke.log` | `local-6979222d0af3` | 2026-12-05 |
| P01-A08 | local | verified | identity, restart persistence, return to retained `local-dev` | `*/16-restart-persistence.log`, `local-dev/20-return-after-fresh-run.log` | `local-6979222d0af3` | 2026-12-05T19:46-03:00 |
| P01-A09 | local | verified | record tests; unsupported principal rejected before mutation (F02) | `*/03-check.log`, `*/17-unsupported-principal.log` | `ef1da3d` | 2026-12-05 |
| P01-A10 | local | verified | deployment proposal tests and validation | `*/03-check.log` | `ef1da3d` | 2026-12-05 |
| P01-A11 | local | verified | controlled `traceparent`, collector outage, shutdown logs | `*/12-otel-propagation.log`, `*/14-collector-outage.log`, `*/16-restart-persistence.log` | `local-6979222d0af3` | 2026-12-05 |
| P01-A12 | local + GitHub Actions (check only) | verified | full procedure on fresh storage, harness self-test (F03), retained recovery; check sub-gate closed by run 47582551395 | `*/commands.tsv`, `local-dev/harness-self-test/`, `local-dev/20-return-after-fresh-run.log`, `supplementary-review/github-actions-47582551395/` | `local-6979222d0af3`, `4ade523` | 2026-12-05T20:31-03:00 |
| P01-A13 | local | verified | docs/ADRs reconciled (F04) and owner review of `4ade523` applied (provenance correction, ROADMAP/GCP profile current state); documents checked for consistency | report and addendum, `supplementary-review/REVISAO-P01-4ade523.md`, `cleanup-inventory.txt` | documentation closure commit | 2026-12-05T20:55-03:00 |

## RDV2-WS-P01 (local, 2026-12-05, first run; history)

Procedure: `ops/evidence/p01-evidence.sh <env-id>` (step logs `NN-*.log`, `commands.tsv` with exit codes). Built from commit `6458c5bfd2c14415b852a62cee476b10f48599a4`, source `clean`, content digest `sha256:2b8b75c75533d784724b69e291b4d4241365a60b7068d3ce46eb741b69edf6c4`, release `local-2b8b75c75533`. Report (pt-BR): [RELATORIO-P01.md](../../artifacts/evidence/v0.1.0/RDV2-WS-P01/RELATORIO-P01.md).

| Acceptance ID | Local or GCP | Status | Command or procedure | Result path | Commit/release | Timestamp |
| --- | --- | --- | --- | --- | --- | --- |
| P01-A01 | local | verified | `00-source-and-tools.txt`, preflight | `RDV2-WS-P01/local-dev/00-source-and-tools.txt` | `6458c5b` | 2026-12-05T18:27-03:00 |
| P01-A02 | local | blocked (govulncheck only) | `make check`, `make build`, frozen installs | `local-dev/03-check.log`, `04-build.log`, `build.env`, `source-manifest.txt` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A03 | local | verified | `make check` (contract tests, check-generated), drift cases | `local-dev/03-check.log`; drift cases in the report | `6458c5b` | 2026-12-05 |
| P01-A04 | local | verified | `make up` (fresh `local-verify`), `make migrate`, `make test-integration` | `local-verify/05-up.log`, `07-migrate-rerun.log`, `09-integration.log` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A05 | local | verified | DB stop/start through the entry; integration readiness reasons | `*/12-db-unavailable.log`, `09-integration.log`, `ui-degraded.png` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A06 | local | verified | `make test-e2e` (Chrome, TLS verification on, negative control) | `*/10-e2e-ready.log`, `ui-ready.png` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A07 | local | verified | `make smoke` | `*/08-smoke.log` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A08 | local | verified | smoke identity test, restart persistence | `*/08-smoke.log`, `15-restart-persistence.log`, `local-dev/18-return-after-fresh-run.log` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A09 | local | verified | environment record tests and `rdv2ctl validate-env` | `local-dev/03-check.log` (go test, records) | `6458c5b` | 2026-12-05 |
| P01-A10 | local | verified | deployment proposal tests and `rdv2ctl validate-deploy` | `local-dev/03-check.log` | `6458c5b` | 2026-12-05 |
| P01-A11 | local | verified | controlled `traceparent`, collector outage, shutdown logs | `*/11-otel-propagation.log`, `13-collector-outage.log`, `15-restart-persistence.log` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A12 | local | blocked (govulncheck only) | full procedure on fresh `local-verify` storage, restart of `local-dev` | `local-verify/commands.tsv`, `local-dev/18-return-after-fresh-run.log` | `local-2b8b75c75533` | 2026-12-05 |
| P01-A13 | local | verified, pending owner review | docs/ADRs updated; report | report, ADR register | evidence commit | 2026-12-05 |

Model: not executed. Cloud: not executed. Image IDs in `build.env` are local Docker IDs, not registry digests.

## Evidence requirements

Record the expected result, actual result, exit status, environment/project ID, relevant release digest, and limitations. A screenshot may illustrate a result but should be accompanied by a query or reproducible verification where practical.

Redact authorization headers, passwords, session cookies, private keys, raw OAuth tokens, and personal data. For a token check, record validated claim names and non-sensitive expected values; never record the token itself.

Real inference evidence must include model identifier, request/result status, token usage when returned, the usage-ledger record, and trace correlation. It must not include credentials or the full customer payload.

## Final report fields

1. Exact private GitHub URL and commit.
2. Exact GCP project ID/number, cluster, region, and resource inventory.
3. Selected versions and deployed image digests.
4. Owner access and reference-journey procedure.
5. Acceptance totals with links; blocked/deferred items named individually.
6. Live-model status, real MCP client status, and any fixtures.
7. Regional estimated hourly cost, recorded estimated or actual usage with provenance, and actual billing availability timestamp.
8. Rollback, durable restart, automatic dispatcher activation, and logical restore results.
9. Scope limitations and next roadmap tasks.
10. Export/teardown instructions, with deletion not executed unless separately invoked.
11. Implementation start/completion timestamps as audit context; use `VERIFIED` only when all mandatory gates pass and the handoff is complete, or `PARTIAL-BLOCKED` for missing mandatory gates. Do not classify completion by duration.
