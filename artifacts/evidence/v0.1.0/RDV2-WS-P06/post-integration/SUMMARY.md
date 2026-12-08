# P06 post-integration genuine-main observations (P06 prompt §7.1)

Run 2026-12-08T21:52:48Z..21:57:09Z (18:52..18:57 -03:00) on the integrated `main`, after the owner authorized the integration of PR #12 ([integration record](../integration/SUMMARY.md)). Procedure: [`genuine-main.sh`](genuine-main.sh), run from the checkout `/home/user/rdv2-lab` on branch `main`; console output in [`console.log`](console.log), checks in [`checks.tsv`](checks.tsv) and [`checks.log`](checks.log), verdict in [`verdict.txt`](verdict.txt): **PASS 7/7**.

| Item | Value |
| --- | --- |
| Source | `main` = `origin/main` = `e34ea638c03026c84cc73be8dffe7c110c4b7f2b`, 0 tracked changes ([`run.txt`](run.txt)) |
| Repository key | `github:1485075807` (the genuine RDV2 repository; no fixture, no `RDV2_SCOPE`) |
| Release | `local-d04ea03cc35c` (clean `refs/heads/main`, 429 inputs; [`build.env`](build.env)); local image IDs, nothing published |
| Candidate | [`candidate.json`](candidate.json): 5 components (the dispatcher uses the worker image), `publishable: false`; a second `candidate create` is refused |
| Staging | `stg-e34ea638c030` (incarnation 1): created by a `candidate` event, smoke passed, acceptance recorded, disposed by a `dispose` event with retained evidence (16 resources) |
| Main | `main` (kind `main`, runtime target `local`, `refs/heads/main`, generation 1, Compose project `rdv2-main`), created by the `promote` event and still running |
| Admission | `RDV2_MAX_RUNTIMES=4` |

| Check | Result | Statement | Evidence |
| --- | --- | --- | --- |
| P06-PI-01 | pass | Genuine main candidate: clean `refs/heads/main` build of `e34ea63` for `github:1485075807`, 5 components, OCI digests distinct from Docker IDs, `publishable: false`, never recreated | `candidate.json`, `candidate-create.log`, `candidate-recreate-refused.log` |
| P06-PI-02 | pass | `PUBLICATION_READY=1` rejects the genuine local candidate descriptor (local-only images) | `local-descriptor.yaml`, `publication-ready-refused.log` |
| P06-PI-03 | pass | Staging ran the candidate images, passed acceptance (retained), was disposed with retained evidence; the candidate stays verifiable | `staging-*.log`, `staging-images.txt`, `acceptance.json`, `verify-after-dispose.log` |
| P06-PI-04 | pass | Promotion refused (exit 4, nothing created) without acceptance, for the mismatched source `07b0c4a`, and for a changed and a missing artifact byte (an api layer blob of the candidate's OCI layout, backed up under `artifacts/private` and restored); the candidate verifies after the restore | `promote-without-acceptance.log`, `promote-mismatched-source.log`, `promote-tampered-artifact.log`, `promote-missing-artifact.log`, `verify-restored.log`, `main-before-promotion.txt` |
| P06-PI-05 | pass | Genuine local main runs exactly the staged candidate images at generation 1; `/version` reports `local-d04ea03cc35c`, source `e34ea63`, environment kind `main`, schema 8, contract `0.4.0` | `promote.log`, `main-state.json`, `main-images.txt` = `staging-images.txt`, `main-version.json` |
| P06-PI-06 | pass | The promoted candidate is eligible; copies with a failed acceptance and with a schema downgrade are not (exit 4) | `eligible*.log` |
| P06-PI-07 | pass | `make env-teardown-plan ENV=main` and `env-teardown ENV=main` refused before mutation (`main is main and protected`; `rdv2ctl` exit 4, `make` exit 2); the `close` event deleted preview B with no residual; main keeps its release, ownership row, contact digest, identity realm, volume creation times and health (`make smoke`) | `teardown-plan-main.log`, `teardown-main.log`, `close-b.log`, `b-state-after-close.json`, `b-residual-containers.txt`, `main-sentinel-{before,after}.txt`, `main-version-after.json`, `main-smoke.log` |

Notes:

- Main did not exist before the promotion, so this run creates it; data preservation across a repeated promotion of an existing main stays evidenced by the fixture (CD-05). The main sentinel compares main's data, realm and volumes before and after B's close and the refused teardown.
- Preview B (`pv-feat-rdv2-ws-p06-peer-preview-787f6682dc`) was closed by a `close` event as part of PI-07; its checkout `/home/user/rdv2-peer` is kept.
- `rdv2-access` targets `main` after the run (it targeted preview A before). Running after the run: `rdv2-main`, preview A and `local-p05-verify`.
- [`attempt-1-docker-down/`](attempt-1-docker-down/) is the first attempt (21:49:58Z): the Docker daemon had stopped with a restart of the agent container, so `make build` failed before any lifecycle mutation (`running before:` empty). The daemon was restarted and the stopped PostgreSQL containers of A, B and `local-p05-verify` were started with `bash ops/rdv2.sh compose start postgres temporal-postgres` ([`host-restart/`](host-restart/)); the second attempt is the run above.
- The ledger records under `artifacts/private/lifecycle/` keep each incarnation's owner token (a random marker that also labels its resources); the JSON copies here have the `ownerToken` fields and the per-resource `created` markers replaced or removed, because main is still running. Fixture evidence keeps them, as the harness records them for disposable `github:0` environments.
