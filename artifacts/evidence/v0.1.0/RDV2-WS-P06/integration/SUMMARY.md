# P06 integration of PR #12 into `main`

Owner authorization: decision card "Autoriza integrar o PR #12 do P06 na main por fast-forward?", option "Autorizar a integração" (2026-12-08 -03:00), following `.agents/skills/rdv2-repository-workflow/SKILL.md` and playbook step 7.

| Step | Result | Evidence |
| --- | --- | --- |
| Preflight (21:44:54Z) | `origin/main` `07b0c4a463663b00103feab64f0ce59ec910e685` is an ancestor of the PR #12 head `e34ea638c03026c84cc73be8dffe7c110c4b7f2b` (fast-forward, no merge commits); PR head checks: `repository-conventions` success and complete `make check` [run 48160245189](https://github.com/guiofsaints/rdv2-lab/actions/runs/48160245189) success (helper `97b63e0`); the tested code source `064735e` passed [run 48139723382](https://github.com/guiofsaints/rdv2-lab/actions/runs/48139723382) and `064735e..e34ea63` is documentation/evidence only; branch protection API 403 and rulesets 403 on this plan, so nothing is enforced server-side | [`01-preflight-and-push.log`](01-preflight-and-push.log) |
| Push | `git push origin e34ea63…:refs/heads/main` (no force); the pre-push hook validated 116 commits after the adoption baseline and the CHANGELOG entry for `07b0c4a..e34ea63`; `07b0c4a..e34ea63 -> main` | [`01-preflight-and-push.log`](01-preflight-and-push.log) |
| Read-back (21:45:53Z) | remote `main` = `e34ea638c03026c84cc73be8dffe7c110c4b7f2b`; PR #12 merged 2026-12-08T21:45:31Z (18:45:31 -03:00) with head `e34ea63`; `main` push check [run 48168792293](https://github.com/guiofsaints/rdv2-lab/actions/runs/48168792293) `repository-conventions` success | [`02-readback.log`](02-readback.log) |

Source identities stay distinct: `064735e` is the tested code source (final fresh and retained runs, complete `make check`); `e34ea63` adds documentation and evidence only and is the integrated head; the genuine-main observations ran on `e34ea63` itself ([post-integration](../post-integration/SUMMARY.md)). The remote branch `feat/rdv2-ws-p06-local-acceptance-lifecycle` (at `e34ea63`) and the helper branch `ci/rdv2-ws-p06-source-check` remain; deleting them waits for the owner's cleanup decision.

## PR #13 (post-integration record and harness fixes)

Owner authorization: decision card "Autoriza integrar o PR #13 do P06 na main por fast-forward?", option "Autorizar a integração" (2026-12-08 19:35 -03:00).

| Step | Result | Evidence |
| --- | --- | --- |
| Preflight (22:35:35Z) | `origin/main` `e34ea63` is an ancestor of the PR #13 head `cd22c8f0905085bfe02ac777824ce8e977e1d119` (fast-forward, 0 merge commits: `819dfe8`, `711deb8`, `cd22c8f`); PR head check `repository-conventions` success; complete `make check` on the tested harness source `711deb8` ([run 48175846276](https://github.com/guiofsaints/rdv2-lab/actions/runs/48175846276), helper `9cdef2a`) and on the head `cd22c8f` ([run 48176099297](https://github.com/guiofsaints/rdv2-lab/actions/runs/48176099297), helper `5fe72df`), both exit 0 with `0 issues.` twice and `No vulnerabilities found.`; `711deb8..cd22c8f` is documentation/evidence only | [`pr13-01-preflight-and-push.log`](pr13-01-preflight-and-push.log), [hosted job logs](../hosted-check/) |
| Push | `git push origin cd22c8f…:refs/heads/main` (no force); pre-push hook: CHANGELOG entry present for `e34ea63..cd22c8f`; `e34ea63..cd22c8f -> main` | [`pr13-01-preflight-and-push.log`](pr13-01-preflight-and-push.log) |
| Read-back (22:37:10Z) | remote `main` = `cd22c8f0905085bfe02ac777824ce8e977e1d119`; PR #13 merged 2026-12-08T22:36:23Z (19:36:23 -03:00); `main` push check [run 48178164408](https://github.com/guiofsaints/rdv2-lab/actions/runs/48178164408) `repository-conventions` success | [`pr13-02-readback.log`](pr13-02-readback.log) |

The remote branches of PR #12 and PR #13 and the helper branch were deleted afterwards with the owner's cleanup approval ([cleanup](../cleanup/SUMMARY.md)).
