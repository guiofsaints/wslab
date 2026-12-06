# ADR-0014: Repository conventions and release governance

**Status:** Accepted (RDV2-WS-P02, 2026-12-06, owner-requested governance correction). Local enforcement (commitlint, branch/range/CHANGELOG/release checker, hooks, fixtures) and the validation-only CI workflow are **implemented**; their verification is recorded in the [evidence index](../../execution/evidence-index.md). Server-side enforcement (required status check, rebase-only/linear-history protection on `main`) is a separate activation step whose state is recorded there and in [execution status](../../execution/status.md); it is not implied by this decision.

**Numbering:** next free number after ADR-0013 in the checkout register.

## Context

P01 history was published without a commit or branch convention: subjects such as `P01 closeout: ...` are not Conventional Commits, the working branch is `p01/local-foundation`, and an owner helper branch is `verification/p01-check-4ade523`. There was no `CONTRIBUTING.md`, `CHANGELOG.md`, commit linting, versioned hook or baseline CI workflow. [ADR-0009](0009-release-and-gitops.md) fixed artifact immutability and promotion but no product version, tag or changelog rule. Humans and agents now need one enforceable standard before more increments land.

## Decision

### External standards versus local rules

| Concern | External standard | RDV2 rule added on top |
| --- | --- | --- |
| Commit message | [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/) | Closed type list; required scope from a closed vocabulary; header <= 100 characters; `Refs: RDV2-WS-PNN[-X]` trailer naming the real prompt; breaking changes need **both** `!` and a `BREAKING CHANGE:` footer (the standard allows either); no exemptions for merge/revert/version/fixup/bot messages |
| Changelog | [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/) | `## [Unreleased]` first; only categories Added/Changed/Deprecated/Removed/Fixed/Security, never empty; a released heading needs its existing tag; mechanical rule for when an increment needs an entry (below) |
| Versions | [SemVer 2.0.0](https://semver.org/spec/v2.0.0.html) | One coordinated product version; tags `vX.Y.Z` and candidates `vX.Y.Z-rc.N` (N >= 1), no build metadata; `0.x` mapping below |
| Branches | Git ref rules ([`git check-ref-format`](https://git-scm.com/docs/git-check-ref-format)) | `main` is the only permanent branch; work branches `<type>/rdv2-ws-pNN[-x]-<kebab-description>` (<= 100 characters) |

The vocabulary, limits, adoption baseline and historical exceptions live in one machine-readable file, [`config/repository-conventions.json`](../../../config/repository-conventions.json). `commitlint.config.mjs`, `ops/conventions/conventions.mjs`, the hooks and CI read it; [CONTRIBUTING.md](../../../CONTRIBUTING.md) explains it for people.

### Adoption baseline and historical deviations

The adoption baseline is `304864cefbc0a9138ed7a353f62e09048b1359ef` (final verified P01 head). Commits reachable from it are pre-adoption history: they keep their published OIDs and are **not** compliant. Every commit after it, including the commit that introduces this policy, must comply. Exact nonconformities:

| Ref / commit | Deviation |
| --- | --- |
| `29afc61`, `6458c5b`, `eeacb1d`, `1f96e31`, `ef1da3d`, `4ade523`, `304864c` | Subjects are not `type(scope): description`; no `Refs:` trailer |
| `refs/heads/p01/local-foundation` @ `304864c` | Name does not follow the branch rule; currently the GitHub default branch because `main` does not exist |
| `refs/heads/verification/p01-check-4ade523` @ `06bf3ce` | Name does not follow the branch rule; subject `Run one-off P01 check against fixed source 4ade523` is nonconforming; holds the one-off P01 scanner workflow |

Each exception names one exact ref and frozen SHA. The checker accepts that ref only at that SHA; any new commit on it fails. There is no prefix-wide or permanent bypass. Published history is never amended, rebased, filtered or force-pushed to change subjects.

**Ref migration map (pending owner authorization):** create `main` at `304864c` (or at the reviewed P02 head after review), make it the default branch, then freeze `p01/local-foundation` and `verification/p01-check-4ade523` as historical refs (or replace them with annotated tags `archive/p01-local-foundation` → `304864c` and `archive/p01-check-4ade523` → `06bf3ce` before any deletion). No branch, workflow or evidence is deleted because its name is old.

### Enforcement layers

1. **Local feedback:** `make hooks` installs repository-local `commit-msg` and `pre-push` hooks (existing hooks are preserved and chained; global Git configuration is never changed). Hooks are convenience, not the gate.
2. **Authoritative check:** `make check-conventions` (also part of `make check`) validates the branch, **every** commit in `<baseline>..HEAD_REF`, merge-free linear history, the CHANGELOG rule and vendored skill pins. `BASE_REF`, `HEAD_REF` and `BRANCH_NAME` are explicit inputs, but no input narrows the commit range: it always starts at the recorded baseline. `BASE_REF` only selects the reviewed increment for the CHANGELOG rule and must be the baseline or a commit of `main` (event-specific inputs: Amendment A1). Missing history, shallow truncation, unrelated bases and empty ranges fail. Before a first commit exists, `conventions.mjs message <file> --branch <name>` validates the complete intended message.
3. **CI:** `.github/workflows/repository-conventions.yml` (job `repository-conventions`) runs on every push and pull request, for every actor and path, with a read-only token, actions pinned by full SHA, a frozen pnpm install, the real PR head SHA and source branch (never `refs/pull/N/merge` or `HEAD`), and full history.
4. **Server protection:** `main` requires the `repository-conventions` status check, linear history, and rebase-only integration (merge commits and squash disabled), where the repository plan and permissions allow it. A green workflow or hook is never described as server-enforced protection.

### CHANGELOG rule

An increment needs a substantive `## [Unreleased]` change when it contains a `feat`, `fix` or `perf` commit, a breaking marker, or a change under a release-visible path (`contracts/`, `database/migrations/`, `config/environments/`, `platform/`, `Makefile`, `ops/rdv2.sh`). Whitespace-only edits do not satisfy it. Pure test, formatting or editorial increments record a no-entry rationale in the PR or report. Review, not the parser, judges whether the entry is relevant to readers.

### Merge policy

Rebase-only integration with linear history: a PR-head check cannot validate a message edited later in a merge or squash dialog, so those modes stay disabled until a policy with enforceable final-message verification exists. Rebasing preserves each validated message and trailer; the resulting pushed range is checked again by the push run, and its new SHAs are recorded. This never authorizes rebasing already integrated history. Amendment A2 clarifies that the requirement is linear, compliant, reviewed and validated history, and how a fast-forward and GitHub's "Rebase and merge" each bind evidence.

### Version, tag and changelog policy (amends ADR-0009 by reference)

- One coordinated RDV2 product version under SemVer 2.0.0; no independent package releases in this skeleton. `v0.1.0` stays the target until the roadmap gates pass.
- Before the first release, changes accumulate in `Unreleased`; a `feat` commit does not publish anything or change the target. After an initial `0.x` release, compatible fixes take a patch increment; new functionality and incompatible changes take the next minor with explicit migration notes (project policy for `0.x`). From `1.0.0`, normal SemVer applies. Breaking markers are mandatory before 1.0 as well.
- Tags are immutable annotated `vX.Y.Z` / `vX.Y.Z-rc.N`, never moved or reused; signed only when a real signing setup exists.
- Product SemVer, local `releaseId` (`local-<content-digest-prefix>`), source SHA/content digest, contract/config/schema versions, prompt revision and OCI digests are distinct identities; none is replaced by the product version.
- Build once from an attributable `main` revision, validate the immutable candidate in ephemeral staging, promote the same digests (ADR-0009 A1 unchanged). Freeze version/changelog text and source commit before building; assemble the final descriptor from observed digests after building; the stable tag points to the accepted artifact-source commit. Any later change to version, changelog or source creates a new candidate.
- Rollback restores a known compatible descriptor/digest; it does not rewind data, rewrite a release or delete a changelog entry.
- Prepared (declared, untagged) and published (tagged) sections, and candidate precedence: Amendment A1.
- `make check-release RELEASE_VERSION=...` is read-only; a template with `pending` digests is valid but fails `PUBLICATION_READY=1`. Publication, staging and promotion remain P07/P08 work under existing owner authority.

### Skills

The canonical procedure is [`docs/engineering/playbooks/repository-conventions.md`](../../engineering/playbooks/repository-conventions.md). The repository-owned wrapper `.agents/skills/rdv2-repository-workflow/SKILL.md` points agents to it. The official `committing-with-commitlint` skill is vendored at `.agents/skills/committing-with-commitlint/` from `conventional-changelog/commitlint@a6c7c59ef4f4849e2af5809d618041e3c0e7efd3` (MIT license kept beside it) and pinned in `skills-lock.json`; `make check-conventions` verifies the bytes. Project rules override its more permissive examples (header limit, scope, trailer, `pnpm exec` instead of `npx`).

## Alternatives

- **semantic-release or Changesets:** automate versioning/publishing, but would add a release engine before any release exists and would conflict with build-once candidate promotion. Rejected for now.
- **Squash merging with PR-title linting:** simpler history, but the final message is editable after the check ran. Rejected until enforceable final-message verification exists.
- **Rewriting P01 history:** would make every commit conform, but changes published OIDs referenced by evidence. Rejected.
- **Hooks only:** easy to bypass (`--no-verify`). Kept as feedback, not as the gate.

## Consequences

Contributors install pnpm dependencies to lint messages locally. Every new commit carries a prompt `Refs:` trailer, so work without a prompt ID needs one before it lands. A private repository on the current GitHub plan may not support rulesets or branch protection; in that case the gap is reported, not hidden. Changing the vocabulary requires updating `config/repository-conventions.json` and the fixtures together.

## Verification

`make test-conventions` (positive and negative fixtures in isolated temporary repositories), `make check-conventions` on the real P02 range, `make check-release` fixtures, the `repository-conventions` workflow run on the pushed branch, and an inspection of the remote protection state. Results: [evidence index](../../execution/evidence-index.md).

## References

- [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/), [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), [SemVer 2.0.0](https://semver.org/spec/v2.0.0.html)
- [commitlint configuration](https://commitlint.js.org/reference/configuration.html), [CI setup](https://commitlint.js.org/guides/ci-setup.html), [agent guidance](https://commitlint.js.org/guides/ai-agents.html)
- [git check-ref-format](https://git-scm.com/docs/git-check-ref-format), [GitHub rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets)
- [ADR-0009](0009-release-and-gitops.md), [ADR-0013](0013-environment-identity-and-lifecycle.md)

## Amendment A1 — RDV2-WS-P02-A (2026-12-06): release preparation, candidate order, event ranges, remote state

The accepted decision above, its adoption baseline `304864c` and its historical exceptions are unchanged. A review of the implemented checker found three rules that contradicted the decision; they are corrected as follows.

1. **Prepared versus published releases.** A release section in `CHANGELOG.md` is valid when its tag exists (published history) **or** when it is the single version declared in `release.prepared` of [`config/repository-conventions.json`](../../../config/repository-conventions.json). The release-preparation commit selects the version, freezes its section directly below `## [Unreleased]` and sets `release.prepared`; ordinary `make check-conventions` and `make check-release` both accept that untagged section, so the frozen source can pass the required checks and be built before its tag exists. Any other untagged section, a duplicate, a prepared section that is not first, a declared stable version without its section, or a declaration that does not advance beyond every existing tag fails. A published tag is never reused. The first commit after publication resets `release.prepared` to `null`. Previously a stable release could not pass at all: the checker required the frozen section, rejected any section without a tag and rejected an existing tag.
2. **Candidate order.** Versions are compared with SemVer 2.0.0 precedence for the closed syntax `vX.Y.Z[-rc.N]`: core version, then a candidate before its stable version, then the numeric `N` (`rc.9` < `rc.10`). A proposed version must have higher precedence than every existing version tag. Previously the `-rc.N` part was ignored, so `rc.1` after `rc.2`, or a candidate after its stable release, was accepted.
3. **CHANGELOG increment per trusted event.** The commit range stays `<baseline>..HEAD_REF`. The CHANGELOG increment is now the change of the current event: a pull request uses the merge base with its trusted target-branch commit (`EVENT_NAME=pull_request`, `BASE_REF`); a push uses the SHA the ref had before (`EVENT_NAME=push`, `BEFORE_REF`; all zeros for a new branch selects everything `main` lacks). A push that rewrites `main` fails; a rebased work branch is checked against `main` again. Missing, malformed, unknown, unrelated or conflicting inputs fail instead of narrowing the gate. Local runs without an event use the merge base with `main`. Previously every `main` push was checked against the adoption baseline, so an old entry satisfied a later `feat`/`fix` without one, and the workflow did not pass the push's previous SHA.

**Remote state observed 2026-12-06 (read back through the GitHub API):** `main` exists at `304864c` and is the default branch; merge commits and squash merging are disabled and rebase merging is enabled; the repository is private. The `main` branch is **not** protected: the rulesets API answers `403 Upgrade to GitHub Pro or make this repository public`, and the branch-protection API is not available to the integration (`403 Resource not accessible by integration`). The required `repository-conventions` status check, linear-history enforcement, the agreed PR path and force-push/deletion protection therefore remain **unavailable server-side**; the policy, the checker, its fixtures and the CI workflow are implemented and pass, and rebase-only merge settings alone do not prevent direct pushes. Enabling protection needs an eligible plan (owner decision) and is not implied by this amendment. **Owner decision 2026-12-06:** the eligible plan is deferred; P02 was integrated into `main` without server-side protection, following the CONTRIBUTING rule that the integrating person confirms the green check on the PR head and on the resulting `main` push.

**Verification:** `make test-conventions` (new fixtures for the three prepared-release states, extra or undeclared sections, the version-precedence matrix, consecutive `main` pushes, first pushes, rebased work branches, pull-request bases and inconsistent inputs, next to the existing ones), `make check-conventions` and the CI run on the corrected branch; see the [evidence index](../../execution/evidence-index.md#rdv2-ws-p02-a-local-2026-12-06).

## Amendment A2 — RDV2-WS-P02 post-verification closeout (2026-12-06): linear integration and evidence identity

**Context.** The merge policy above says "rebase-only". P02 reached `main` on 2026-12-06 through PR #1 (head `471170f`) and PR #2 (head `183a825`) by pushing each reviewed, checked PR head to `main` as a fast-forward without force; GitHub then reported each PR as merged. That route keeps history linear and was not the GitHub "Rebase and merge" button. The two routes bind evidence differently: GitHub's rebase merge always updates the committer information and creates new commit SHAs ([GitHub: pull request merges](https://docs.github.com/en/pull-requests/reference/pull-request-merges)), so a check recorded on the PR head does not name the commits that land on `main`.

**Clarification (amends the merge policy; the decision is unchanged).**

1. **What is required.** `main` has linear, merge-free history; every commit after the adoption baseline passes the checker; the scope was reviewed; and the required validations passed on the exact SHAs that land on `main`. "Rebase-only" names the repository merge settings that keep merge commits and squash merges disabled; it does not require the rebase button.
2. **Fast-forward to a reviewed and tested descendant** keeps the SHAs, messages and evidence identical and is the preferred route when it is available. Before pushing, the integrator fetches and verifies that `origin/main` is still the expected head and is an ancestor of the PR head (`git merge-base --is-ancestor origin/main <head>`), and that the `repository-conventions` check passed on that exact PR-head SHA; then pushes `git push origin <head-sha>:refs/heads/main`. Never force. If `main` moved, the fast-forward is not available: use item 3, or bring the work up to date as CONTRIBUTING describes and validate it again.
3. **GitHub "Rebase and merge"** is allowed and creates new SHAs. Checks and evidence are then bound to the new identities: record the new SHAs, confirm the `main` push check on them, and rerun or explicitly mark as not run any validation that the PR head had; PR-head evidence is never attributed to the rewritten commits.
4. **Never use a fast-forward to evade active protection.** When server-side protection is active, integration follows the protected path; a direct push that skips a required check, review or PR path is not allowed even when it is a fast-forward.
5. **While server-side enforcement is deferred** (P02 acceptance A03, owner decision 2026-12-06), the integrating person manually verifies the green `repository-conventions` check on the PR head and on the resulting `main` push, and records both run IDs. This is a manual verification, not server enforcement.

**Verification:** documentation change; the integration events it describes are recorded in the [evidence index](../../execution/evidence-index.md) (PR #1 runs 47631348094 and 47631528809; PR #2 runs 47631855015 and 47632004868).
