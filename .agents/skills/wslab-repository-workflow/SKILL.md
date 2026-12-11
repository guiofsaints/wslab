---
name: wslab-repository-workflow
description: Use before creating a branch, writing or validating a commit message, pushing, merging, tagging or preparing a release in the wslab repository (`guiofsaints/wslab`). Points to the authoritative policy and the exact check commands; never bypass them.
---

# wslab repository workflow

This wrapper does not restate the policy. Read these, in order, before any branch, commit, merge, tag or release operation:

1. [`CONTRIBUTING.md`](../../../CONTRIBUTING.md) — authoritative contributor policy.
2. [`docs/engineering/playbooks/repository-conventions.md`](../../../docs/engineering/playbooks/repository-conventions.md) — the step-by-step procedure.
3. [`config/repository-conventions.json`](../../../config/repository-conventions.json) — the machine-readable rules (types, scopes, branch pattern, adoption baseline, frozen historical refs).
4. [`../committing-with-commitlint/SKILL.md`](../committing-with-commitlint/SKILL.md) — pinned upstream message skill; wslab rules override its examples (scope and `Refs:` trailer required, use `pnpm exec commitlint`, never `npx` downloads).

Commands:

```bash
node ops/conventions/conventions.mjs branch <name>                     # before git switch -c
node ops/conventions/conventions.mjs message <file> --branch <branch>  # before git commit
make check-conventions                                                 # branch + every commit + CHANGELOG
make check-release RELEASE_VERSION=vX.Y.Z[-rc.N]                       # read-only release policy
```

Integration into `main` needs owner authorization and stays linear. A fast-forward push of the reviewed, checked PR head keeps its SHAs; GitHub's "Rebase and merge" creates new SHAs whose checks and evidence must be bound again. Follow playbook step 7 (ancestry and target-head checks first, never force, never around active protection).

Never use `git commit --no-verify`, disable hooks, amend/rebase/force-push published history, or narrow the checked range.
