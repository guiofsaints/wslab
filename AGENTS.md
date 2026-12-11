# wslab — Instructions for Implementation Agents

## Mission and authority

wslab is a Walking Skeleton and engineering reference ([README.md](README.md)): keep it working, coherent and extensible. The owner authorizes reversible implementation, tests and documentation in this repository without repeated permission questions. Ask only for a genuinely missing input, a real access or approval gate, destructive work on existing resources, a change to `main`, tags or cloud state, or scope expansion. Functional scope is frozen: do not add product features, frameworks or speculative extension points without an owner request.

The owner's latest instruction prevails over these documents. ADRs select implementation defaults; never present a proposed default as a historical business decision.

## Rules

### 1. Think before you change anything

**Say what you assume, name what is unclear and lay out the trade-offs.**

Before writing code or text:
- Write down the assumptions the change depends on, and ask the owner when one is uncertain.
- When a request has more than one reasonable reading, list the readings instead of quietly
  choosing one.
- Point out a simpler route when you see one, and object when the request deserves it.
- When something does not make sense, stop, say exactly which part, and ask.

### 2. Keep it small

**Write the least code that solves the stated problem, and nothing for needs nobody stated.**

- Build only what was requested.
- Give code with a single caller no abstraction of its own.
- Add an option or a setting only when someone asked for it.
- Handle the errors that can happen, not the ones that cannot.
- When the same job fits in far fewer lines, shorten it before handing it over.

Before handing over, ask whether an experienced reviewer would call the change overbuilt; if so,
cut it down.

### 3. Change only what the task needs

**Edit what the request requires, and tidy up only what your own change left behind.**

In code that already exists:
- Leave neighbouring code, comments and formatting as they are.
- Do not restructure code that works.
- Follow the style already in the file, even where you would write it another way.
- Report unrelated dead code you notice, and leave it in place.

When your change leaves something unused:
- Delete the imports, variables and functions that your change stopped using.
- Leave older dead code alone unless you are asked to remove it.

The measure: each line in the diff can be traced back to the request.

### 4. Work toward goals a check can confirm

**Set the success criteria first, then iterate until a check confirms them.**

Turn each task into a goal that a check can confirm:
- Adding validation: first write tests that feed it invalid input, then make them pass.
- Fixing a bug: first add a test that fails because of the bug, then fix the code until it
  passes.
- Refactoring: run the tests before and after the change; both runs pass.

For a task with several steps, give a short plan in which each step names its check:
```
1. <step>: checked by <check>
2. <step>: checked by <check>
```

Clear criteria let you keep working without stopping to ask; vague ones, such as "make it
work", need repeated clarification.

### 5. Documentation Integrity

**Keep documentation aligned with reality. Never leave stale contracts behind.**

Before declaring a task complete:

- Review documentation affected by the changes: README, ADRs, architecture, requirements, build instructions, testing guides, and related documents.
- Update affected documentation as part of the same task, not as optional follow-up work.
- Correct outdated instructions, examples, paths, dependencies, limitations, and behavioral descriptions.
- Preserve established requirement IDs, architectural boundaries, decisions, and verification gates.
- Create or update an ADR when an architectural decision is introduced or materially changed. Do not create ADRs for trivial implementation details.
- Never silently rewrite approved decisions or requirements to match an implementation. Surface conflicts and request owner approval when necessary.
- Distinguish proposed behavior from implemented and verified behavior. Never document unperformed tests or unverified hardware support as facts.
- Keep related documents, references, and translations consistent when applicable.

If no documentation changes are necessary, explicitly state that the relevant documents were reviewed and why no update was needed.

The test: Can the next engineer trust the documentation without discovering contradictions in the code?


### 6. Verified Handoff & Workspace Cleanup

**Finish first. Preserve evidence. Clean only with explicit approval.**

During execution:

- Track temporary files, build outputs, worktrees, logs, caches, and directories created by the task.
- Keep task-generated artifacts identifiable and separate from pre-existing or shared resources.
- Avoid unnecessary temporary files and duplicate build outputs.

Before proposing cleanup:

- Complete the implementation, required tests, documentation updates, and final verification.
- Report the final results, changed files, executed tests, failures, warnings, and remaining limitations.
- Identify cleanup candidates with their exact paths, purpose, and estimated disk usage when available.
- Distinguish disposable artifacts from required deliverables, test evidence, and reusable build caches.
- Preserve all source changes, necessary diagnostics, and reproducibility evidence.
- Never remove an active worktree containing unpreserved changes, user-owned files, shared caches, or another task's artifacts.

After the task has been completed and reported:

- Explicitly ask the owner for permission to remove identified worktrees, temporary directories, and generated artifacts.
- Never execute destructive cleanup commands such as `git clean`, `git reset --hard`, `git worktree remove`, or recursive deletion without explicit approval.
- Clean only the paths approved by the owner. Do not expand the cleanup scope.
- Report what was removed and how much disk space was recovered, when measurable.
- If cleanup is declined or deferred, leave the workspace intact.

The test: Is the work fully delivered, verifiable, and recoverable before any cleanup begins?

## Read and resume

Start from the [architecture](docs/architecture/overview.md), the [development guide](docs/engineering/development.md) and, for cloud work, the [operations guide](docs/operations/README.md). Git history, pull requests and the CHANGELOG are the record of past work; the repository holds no execution diary or status file. Record task progress, commands and evidence in the pull request or the external handoff, not in tracked files.

Use the procedures in [the skill catalog](docs/engineering/skill-catalog.md) by reading their Markdown files directly. No installed plugin or personal skill is required.

**Repository workflow (mandatory):** before any branch, commit, merge, tag or release operation, read [CONTRIBUTING.md](CONTRIBUTING.md) and follow the [repository-conventions playbook](docs/engineering/playbooks/repository-conventions.md) (wrapper: `.agents/skills/wslab-repository-workflow/SKILL.md`; load it explicitly, do not rely on auto-discovery). Validate the branch name and the complete commit message before creating them, run `make check-conventions`, and never use `--no-verify`, disable hooks or rewrite published history ([ADR-0014](docs/architecture/adr/0014-repository-conventions-and-release-governance.md)).

## Boundaries

- Work only in this repository and in the cloud target named by `infra/gcp/study/target.lock.json`. Never infer the target from a CLI's current project.
- Preserve pre-existing user files and changes. Do not overwrite another repository called `wslab`.
- Keep all application services private. Bind forwarded ports to `127.0.0.1`.
- Use synthetic customer data only.
- Keep root CA keys, service credentials, tokens, state files, and raw secret-bearing logs out of Git and evidence.
- Do not disable TLS verification, JWT issuer/audience checks, or tenant authorization to make a test pass.
- Do not create service-account key files when workload identity or short-lived federation is available.
- Do not modify billing accounts, organization policies, shared networks, or unrelated projects.
- Creating the ability to delete the study does not authorize deleting it at the end of implementation.

## Execution method

Follow [the technology stack](docs/architecture/technology-stack.md): Go with ports and adapters for backend workloads; pnpm for Next.js/React/TypeScript/shadcn/ui/Tailwind and JS/TS tooling; native Go Modules for Go. Demonstration capabilities validate the foundation rather than implementing the commercial product.

Use small dependency-ready tasks. Parallelize independent local work where it does not share mutable state. Assign one writer to shared contracts, dependency lockfiles, and each IaC state. Never run concurrent applies against the same state.

Use the command contract in the `Makefile` (`make help`). Keep business rules in capability application services; API, MCP, and trusted worker adapters call those services. Put cloud/provider specifics in adapters and deployment configuration.

Pin supported released versions in `config/versions.lock.yaml`. Match documentation to the installed major version, especially MCP Go SDKs, Temporal Go and Next.js. Record the selected versions; do not import examples from an unreleased branch blindly.

Use meaningful tests for tenant isolation, approvals, duplicate commands, durable restart, protocol interoperability, telemetry, rollback, and restore. Avoid expanding the suite after the concrete remaining risk has been resolved.

## Completion integrity

- Use `planned`, `in_progress`, `implemented`, `verified`, `blocked`, or `deferred` accurately.
- Mark `verified` only with a dated command/result or other reproducible evidence.
- Keep mock and live-model evidence separate.
- Keep local and GCP evidence separate.
- A real MCP client must negotiate and call a tool; a route named `/mcp` is insufficient.
- A backup is not a restore. A budget alert is not a universal spending cap. Zero dispatcher pods are not zero cloud cost.
- Determine completion from mandatory acceptance evidence. Record timestamps for traceability; never use elapsed delivery time as a pass/fail condition.
- Continue useful local work while an external dependency is blocked. Report the exact missing input instead of fabricating success.
- Stop optional expansion once mandatory gates pass; finish documentation and handoff.

## Expected handoff

Write code, comments and technical documentation in English. Write owner-facing conversation, assessments and report artifacts in pt-BR, outside the tracked repository; preserve quoted code, identifiers and raw output. Apply the same rule to delegated work.

A handoff states the source SHA, the checks run and their results (local versus cloud, mock versus live), what is deployed if anything changed, remaining limitations and required approvals. Keep raw logs and run output out of Git.
