# RDV2-WS-P06 clean-checkout onboarding (P06-A22)

- Date: 2026-12-08, host facts in `host-facts.txt`.
- Source: `git clone --no-local /home/user/rdv2-lab /tmp/rdv2-onboarding`, branch
  `feat/rdv2-ws-p06-local-acceptance-lifecycle` at `970417289518a047a9ee83cf5351b2da04ed4ea1`.
- Environment: `local-dev` (retained developer environment of the clone), release
  `local-2437b0111d96`.
- Operator: an agent that followed only README.md and docs/ (no prior context), executing
  every documented command in order. Each command, exit code and duration is in
  `commands.tsv`; full output is in `logs/<step>.log`.

## Result

| Step | Command | Exit | Notes |
| --- | --- | --- | --- |
| 01-07 | clone, switch, corepack, `make doctor`, `make hooks`, `make bootstrap ENV=local-dev`, `make trust` | 0 | |
| 08 | `make check` | 2 | Findings F1, F2, F3 below |
| 09-12 | `make build`, `make up`, `make seed SEED_FOREIGN=1`, `make status` | 0 | |
| 13a | `make smoke` before `make access` | 2 | Expected guard: 8443 was selected for preview A. Finding D2 |
| 13b-13c | `make access ENV=local-dev`, `make smoke` | 0 | |
| 14-17 | `make test-integration`, `make test-entry`, `make test-e2e`, `make test-mcp` | 0 | e2e 32 passed / 5 skipped by design; MCP 12 top-level tests passed |
| 18-20 | `/version`, `make logs`, `make migrate` re-run | 0 | migrate is idempotent |

Verdict: the documented path bootstraps, builds, starts, seeds and verifies a fresh
environment from a clean checkout (about 18 minutes with warm module and image caches).
`make check` did not pass on that commit; the findings were fixed in the branch.

## Findings and dispositions

| Id | Finding | Disposition |
| --- | --- | --- |
| F1 | golangci-lint: errcheck at `internal/platform/lifecycle/realization.go:251,306`; staticcheck QF1001 at `internal/platform/deployment/check.go:307` | Fixed in the branch |
| F2 | prettier: 7 `internal/platform/deployment/schemas/*.json` and `ops/conventions/conventions{,.test}.mjs` | Fixed in the branch |
| F3 | govulncheck cannot reach vuln.go.dev from the sandbox proxy | Environment limitation; complete `make check` runs on a hosted runner |
| D1 | README did not tell a fresh clone to run `make hooks` before the first commit | Docs fixed |
| D2 | README did not say `make access ENV=<id>` is needed before smoke/tests when another environment holds 8443 | Docs fixed |
| D3 | local-foundation.md said secrets come only from `make bootstrap` | Docs fixed (`make up` generates missing ones) |
| D4 | README Compose plugin wording | Docs fixed |
| W1 | `make down` of the selected environment leaves `<project>_default` while `rdv2-access` is attached | Docs: switch access first |

## Resources left by the drill (cleanup candidates, not removed)

`/tmp/rdv2-onboarding`, `local-dev` volumes and network of that clone, images tagged
`local-2437b0111d96` and `local-5a41933b6888`, the golangci-lint and sqlc tool images, the
clone's mkcert CA in the system and NSS trust stores (remove with
`CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall` inside the clone),
`/tmp/p06-onb-work` and `/tmp/p06-onb-tools`.
