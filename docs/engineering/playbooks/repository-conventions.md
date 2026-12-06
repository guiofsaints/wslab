# Playbook — Branch, Commit, Review and Release Checks

**Use when:** before creating a branch, writing a commit, pushing, integrating, tagging or preparing a release. Required by [AGENTS.md](../../../AGENTS.md).

**Read:** [CONTRIBUTING.md](../../../CONTRIBUTING.md) (policy), [ADR-0014](../../architecture/adr/0014-repository-conventions-and-release-governance.md) (decision), [`config/repository-conventions.json`](../../../config/repository-conventions.json) (rules). For message mechanics, also read the pinned [`committing-with-commitlint`](../../../.agents/skills/committing-with-commitlint/SKILL.md) skill; project rules override its examples.

1. **Branch.** Derive the name from the prompt: `<type>/rdv2-ws-pNN[-x]-<description>`. Validate with `node ops/conventions/conventions.mjs branch <name>` before `git switch -c`. Never add work to a frozen historical ref (`p01/local-foundation`, `verification/p01-check-4ade523`).
2. **Hooks.** Run `make hooks` once per clone. Do not disable or bypass them.
3. **Commit.** Stage one coherent change with its tests, docs and generated outputs. Write the complete message (type, scope, imperative description, body with the reason, `Refs: <prompt ID>`, plus `!` and `BREAKING CHANGE:` when incompatible). Validate it with `node ops/conventions/conventions.mjs message <file> --branch <branch>` before `git commit`. On rejection, fix only the rules named in brackets.
4. **CHANGELOG impact.** If the increment has `feat`/`fix`/`perf`, a breaking change, or touches a release-visible path, add a reader-facing `## [Unreleased]` entry in the same increment; otherwise note the no-entry rationale for the PR/report.
5. **Validate the range.** `make check-conventions` (locally the branch and `HEAD` are derived; in CI `BRANCH_NAME`, `HEAD_REF`, `BASE_REF` come from the event). Record the listed SHAs as evidence. `make check` runs it together with `make test-conventions`.
6. **Push and review.** Push the branch (pre-push hook runs the same check), open a PR to `main`, confirm the `repository-conventions` check on the PR head. Integrate by rebase only; after integration, confirm the push run on `main` and record the new SHAs.
7. **Release checks.** `make check-release RELEASE_VERSION=vX.Y.Z[-rc.N]` (read-only); add `RELEASE_DESCRIPTOR=<file> PUBLICATION_READY=1` for a candidate descriptor. Tagging, publishing and promotion follow the [release and recovery playbook](release-recovery.md) and need owner release authority.

**Evidence:** checker output (branch, validated SHAs, CHANGELOG decision), CI run URL, and the remote protection state (or the exact blocker). **Recovery:** a rejected commit is rewritten before it is pushed; a pushed noncompliant commit on a work branch is replaced by a new compliant branch rather than force-pushing shared history.

Never use `--no-verify`, `HEAD..HEAD` or a hand-picked `BASE_REF` to obtain a green result, and never describe a hook or green workflow as server-enforced protection.
