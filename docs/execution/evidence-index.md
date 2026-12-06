# Evidence Index

Evidence lives under `artifacts/evidence/v0.1.0/<prompt-id>/<environment-id>/` ([ROADMAP §2.2](../../ROADMAP.md#22-language-state-and-evidence)); this supersedes the earlier `<UTC-timestamp>/<acceptance-id>` layout. Keep secret-bearing state and backups in ignored `artifacts/private/`, never here.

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
