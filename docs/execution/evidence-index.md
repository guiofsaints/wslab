# Evidence Index

Evidence lives under `artifacts/evidence/v0.1.0/<prompt-id>/<environment-id>/` ([ROADMAP §2.2](../../ROADMAP.md#22-language-state-and-evidence)); this supersedes the earlier `<UTC-timestamp>/<acceptance-id>` layout. Keep secret-bearing state and backups in ignored `artifacts/private/`, never here.

## RDV2-WS-P01 (local, 2026-12-05)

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
