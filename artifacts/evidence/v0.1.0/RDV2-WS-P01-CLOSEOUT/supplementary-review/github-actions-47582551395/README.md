# GitHub Actions run 47582551395: complete `make check` on `4ade523`

| Field | Value |
| --- | --- |
| Run | <https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395> (conclusion `success`) |
| Job | `check`, id `145870127781`, `ubuntu-24.04` |
| Workflow | `.github/workflows/p01-check-once.yml` on the helper branch `verification/p01-check-4ade523`, commit `06bf3ce7d9ebc93aa88023e9facf1c5b2592710f` ([file](https://github.com/guiofsaints/rdv2-lab/blob/06bf3ce7d9ebc93aa88023e9facf1c5b2592710f/.github/workflows/p01-check-once.yml)); actions pinned by SHA, token `contents: read` |
| Source tested | `4ade52374031c1f3c30112370f8c38935ef9ffc7` (checkout `ref`, asserted with `git rev-parse HEAD` before install and printed before `make check`) |
| Toolchain | Go 1.26.11 (`GOTOOLCHAIN=local`), Node 24.23.0, pnpm 10.34.9; `go mod verify`, `pnpm install --frozen-lockfile` |
| Command | `make check`, exit taken from `${PIPESTATUS[0]}` (the `make` process, not `tee`) |
| Result | `0 issues.` (golangci-lint), `No vulnerabilities found.` (govulncheck), `check-generated: 5 declared outputs match two isolated regenerations`, `check: OK`, `make_check_exit=0` |
| Window | 2026-12-05T23:28:18Z to 23:31:47Z (20:28:18 to 20:31:47 America/Sao_Paulo) |

## Files

- `job-145870127781-check.log`: the job log exactly as returned by `GET /repos/guiofsaints/rdv2-lab/actions/jobs/145870127781/logs`, retrieved 2026-12-05T23:40Z, SHA-256 `d3fcbdd9f4bea856ea857c24aa832e5a2c5688d36a201108083600fad36d3f01`. It is byte-identical to `0_check.txt` in the run log archive (`GET …/actions/runs/47582551395/logs`). GitHub masks the token as `***`.
- `../REVISAO-P01-4ade523.md`: the owner's review of `4ade523` (pt-BR), stored unchanged, SHA-256 `640c8322b765d473cf8c75bb46deede60c7d868eefb7d485215d4254ab3ddc18`.

The uploaded artifact `P01-make-check-4ade523` (artifact id `15959235873`, GitHub digest `sha256:d013d964730cf286d1ba4c07cf516f757695ae063b705829a6026fcac7434283`) holds a copy of the same check output (SHA-256 `17f3008ae53bedecc24aa611c255998435bb17eb07d6968f8d85c5bda6af45e4`, per the review). Its download is redirected to a blob-storage host that this execution environment's egress policy denies, so the archive itself is not stored here; the job log above carries the same command output with timestamps.

The failing sandbox runs of `make check` (only `govulncheck`, vuln.go.dev denied) stay unchanged in `../../local-dev/03-check.log` and `../../local-closeout/03-check.log` as history.
