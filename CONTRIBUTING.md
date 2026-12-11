# Contributing to RDV2 (`rdv2-lab`)

This is the authoritative contributor policy for people and agents. The decision record is [ADR-0014](docs/architecture/adr/0014-repository-conventions-and-release-governance.md); the step-by-step procedure is the [repository-conventions playbook](docs/engineering/playbooks/repository-conventions.md). Machine-readable rules live in [`config/repository-conventions.json`](config/repository-conventions.json) and are enforced by `make check-conventions`. Conventional Commits 1.0.0, Keep a Changelog 1.1.0 and SemVer 2.0.0 are the external standards; the required scope, `Refs:` trailer, branch format, double breaking marker and adoption rules are RDV2 choices.

## Setup

Follow the [development guide](docs/engineering/development.md#first-run) (`make doctor`, `make bootstrap`, ...). Then install the local feedback hooks once per clone:

```bash
make hooks   # repository-local commit-msg + pre-push hooks; keeps existing hooks; no global Git config
```

Hooks give early feedback only. The authoritative gate is `make check-conventions`, run by `make check` and by the `repository-conventions` CI workflow.

## Branches

`main` is the only permanent integration branch. Work branches:

```text
<type>/rdv2-ws-pNN[-child]-<short-kebab-case-description>
```

`type` is a commit type (below); the task reference `rdv2-ws-pNN[-x]` is the lowercase form of the `Refs:` ID of the work; `child` is one lowercase letter only for a child task; at most 100 characters; also valid for `git check-ref-format --branch`. Example: `feat/rdv2-ws-p02-identity-authorization`. No `develop`/`staging`/`production` branches, username-only branches, `p02/...`, `verification/...` or bot exemptions. Release candidates use tags, not branches. A branch name never grants cloud access or environment ownership.

Validate before creating: `node ops/conventions/conventions.mjs branch <name>`.

## Commits

```text
<type>(<scope>)[!]: <imperative English description>

[body: why, and the material consequence]

[BREAKING CHANGE: compatibility impact and migration guidance]
Refs: RDV2-WS-PNN
```

- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- Scopes: `repo`, `identity`, `authorization`, `contacts`, `api`, `web`, `contracts`, `database`, `platform`, `observability`, `security`, `docs`, `release`. Change the vocabulary only in `config/repository-conventions.json` together with the fixtures.
- Header at most 100 characters, lower-case description, no trailing period.
- `Refs:` names the real task reference the owner assigned to the work (`RDV2-WS-PNN`, child `RDV2-WS-PNN-A`; for example `RDV2-WS-P08-A`). No invented IDs or issue numbers.
- Breaking change: `!` in the header **and** a `BREAKING CHANGE:` footer.
- Every commit qualifies, including merge, revert, release and bot commits. `WIP`, `fixup!` and `squash!` commits are not allowed; prepare coherent commits directly.
- Keep each commit coherent: include its tests, docs and generated outputs; do not mix unrelated cleanup.
- Never use `git commit --no-verify`, disable hooks or silence lint. Fix the message instead.

Validate a complete message before committing:

```bash
node ops/conventions/conventions.mjs message .git/COMMIT_EDITMSG --branch "$(git branch --show-current)"
# or: printf '%s' "$MSG" | pnpm exec commitlint
```

Published history is never amended, rebased or force-pushed to change subjects. Commits before the adoption baseline `304864c` are recorded historical deviations (ADR-0014), not compliant history.

## Changes, contracts and ADRs

- Contract first: change `contracts/http/openapi.yaml`, run `make generate`, then implement. Generated files (`*.gen.go`, `dbgen/`, `schema.gen.ts`) are never edited by hand; `make check-generated` fails on drift.
- Architecture decisions that are introduced or materially changed get an ADR in `docs/architecture/adr/` with the next free number (`NNNN-kebab-case-title.md`). Published ADRs are never renumbered; amend them with dated sections.
- Keep code, tests and documentation consistent in the same change ([AGENTS.md](AGENTS.md) rule 5).

## Required commands

| Before | Run |
| --- | --- |
| Every commit | the hook, or `conventions.mjs message` above |
| Every push / PR | `make check` (includes `check-conventions` and `test-conventions`) |
| Runtime changes | `make build`, `make up ENV=local-dev`, `make seed ENV=local-dev`, then the affected `make smoke`, `test-integration`, `test-entry`, `test-e2e`, `test-mcp` |
| A release proposal | `make check-release RELEASE_VERSION=vX.Y.Z[-rc.N]` |

Never bypass a mandatory check; a blocked check (for example `govulncheck` without access to vuln.go.dev) is reported as blocked, not skipped.

## Pull requests and review

Open a PR from a compliant work branch into `main`. The `repository-conventions` check must pass on the PR head; it validates every commit after the adoption baseline and checks the CHANGELOG rule for the PR's increment (merge base with its target-branch commit). Every push run checks the CHANGELOG rule for what that push adds (its previous SHA; for a new branch, everything `main` lacks), so each `main` push that brings a `feat`/`fix`/`perf` needs its own entry. A push that rewrites `main` fails. Integration keeps `main` linear: merge commits and squash merges are disabled because a PR-head check cannot validate a message edited later in the merge dialog. What is required is linear history with compliant commits, reviewed scope and passing validations on the SHAs that land on `main` ([ADR-0014 A2](docs/architecture/adr/0014-repository-conventions-and-release-governance.md)):

- **Fast-forward (preferred when available).** When the PR head descends from the current `main`, the integrator fetches, verifies that `origin/main` is the expected head and an ancestor of the PR head (`git merge-base --is-ancestor origin/main <head>`) and that the check passed on that exact head, then runs `git push origin <head-sha>:refs/heads/main`. The SHAs and their evidence stay identical. Never force.
- **GitHub "Rebase and merge".** Creates new SHAs (and new committer data). Record the new SHAs, confirm the `main` push check on them, and bind or rerun any other evidence for the new identities; PR-head evidence does not transfer.
- Never use a fast-forward to evade active protection: when the server enforces a check, review or PR path, integrate through it.

Reviewers check scope, tests, evidence and the relevance of the CHANGELOG entry.

**Remote activation state (read back 2026-12-06):** `main` is the default branch; merge commits and squash merging are disabled and rebase merging is enabled. `main` is **not** protected: on the current private-repository plan GitHub does not enforce rulesets or branch protection, so the server neither requires the `repository-conventions` check nor blocks direct or force pushes. Until an eligible plan is enabled (server-side enforcement of A03 is deferred by the owner), the person integrating manually confirms the green check on the PR head and on the resulting `main` push and records both runs; a green check is not described as server enforcement ([ADR-0014 A1](docs/architecture/adr/0014-repository-conventions-and-release-governance.md)).

## CHANGELOG

`CHANGELOG.md` follows Keep a Changelog 1.1.0 with `## [Unreleased]` first. A reviewed increment needs a substantive `Unreleased` entry when it contains `feat`, `fix` or `perf`, a breaking change, or changes `contracts/`, `database/migrations/`, `config/environments/`, `platform/`, `Makefile` or `ops/rdv2.sh`. Write notable outcomes and compatibility notes for readers, not a `git log` dump. Pure test/format/editorial increments state a no-entry rationale in the PR. Never add a released section, date or tag that does not exist; the only untagged section allowed is the prepared release below.

## Releases

One coordinated product version (SemVer 2.0.0). Tags are immutable annotated `vX.Y.Z`, candidates `vX.Y.Z-rc.N` (N >= 1), ordered by SemVer precedence (`rc.9` < `rc.10` < `vX.Y.Z`); a new version must advance beyond every existing tag. A *prepared* release is one commit that freezes `## [X.Y.Z] - YYYY-MM-DD` directly below `Unreleased` and sets `release.prepared` in `config/repository-conventions.json`; ordinary checks accept that single untagged section so the frozen source can be validated and built before its tag exists. *Published* releases are the tagged sections. Reset `release.prepared` to `null` after publication. Before the first release everything stays in `Unreleased`; `v0.1.0` is the target until its acceptance passes. Product version, local `releaseId`, source SHA/content digest, contract/config/schema versions, prompt revision and OCI digests are distinct identities. Build once from `main`, validate the immutable candidate in ephemeral staging, promote the same digests. Rollback restores a compatible descriptor; it does not rewind data or rewrite releases. Details: [release and recovery playbook](docs/engineering/playbooks/release-recovery.md). No release, tag, publication or promotion happens without the owner's release authority.

## Evidence and reports

Checks run in CI and locally; their output is not committed. Put the commands, results and links that support a change in the pull request description, and owner-facing reports outside the repository. Local harness output goes to the ignored `artifacts/evidence/`; credentials, tokens, keys and browser state stay in the ignored `artifacts/private/`. Release identity, digests and compatibility live in the release descriptors and the cloud acceptance records, not in tracked evidence folders. See the [verification and handoff playbook](docs/engineering/playbooks/evidence-handoff.md).
