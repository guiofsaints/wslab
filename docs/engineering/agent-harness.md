# Engineering Agent Harness

**Status:** Implementation specification. No commands, cloud resources or verification results are implied to exist.

## Purpose and boundaries

The engineering harness is the repeatable working environment for the agent implementing **rdv2**: instructions, command entrypoints, playbooks, task state and evidence. It is distinct from **Maestro**, the product's bounded agent runtime, and from any future platform administration MCP surface. Engineering credentials must never become product-agent credentials.

The target is a private, single-user, disposable GCP study environment, completed as soon as possible without sacrificing quality. There is no fixed delivery deadline or duration target; mandatory evidence determines completion. This study does not establish production readiness. Follow the locked deployment profile: zonal GKE Standard; self-hosted PostgreSQL, Keycloak, Temporal and the development LGTM bundle; Argo CD and External Secrets; real Vertex AI inference with separate deterministic mocks. Keep Temporal workers available. KEDA scales only the PostgreSQL outbox dispatcher from zero to one.

## Start and resume

Read [AGENTS.md](../../AGENTS.md), the [implementation plan](../delivery/implementation-plan.md), [execution status](../execution/status.md), [acceptance criteria](../delivery/acceptance.md) and the relevant [playbook](skill-catalog.md). Read linked architecture and ADRs before changing their contracts; consult the [source register](../reference/sources.md) when validating tool behavior.

Inspect the repository and local `gcloud`, `gh` and Docker capabilities. Preserve existing work. Resolve the actual GCP project ID and GitHub repository; `rdv2` is a display/repository name, not proof that a globally unique project ID is available. Record the execution start time once. Resume from recorded evidence rather than restarting the plan after a context change.

## Authority, cost and secrets

The user authorized the bounded study project, a new private repository and the required implementation work. Do not repeatedly request permission for those actions. Ask only for missing mandatory inputs, an actual access gate, or a material departure from the agreed scope. Continue independent local work while cloud access is blocked.

Before applying infrastructure, calculate and record an estimate, assumptions, resource quantities and available permissions. **No numeric spending ceiling has been supplied.** Do not invent one or describe billing alerts as a hard cap. Avoid unrelated accounts, projects and production resources. Destruction is a separate, deliberate action after the study; completion must not automatically delete the environment.

Use supported local credentials and workload identity. Never commit credentials or place tokens, provider secrets or sensitive payloads in logs, prompts, workflow history or evidence. localhost access uses TLS with a local CA and explicit trust configuration. Do not disable TLS, issuer, signature or audience validation to make a test pass.

## Required command contract

The implementation must create these entrypoints and document their inputs. The following list is a specification, not runnable evidence:

| Commands | Responsibility |
| --- | --- |
| `make preflight`, `make up`, `make check` | Inspect prerequisites, start local dependencies and validate implementation |
| `make infra-plan`, `make infra-apply` | Review and apply the scoped infrastructure |
| `make build`, `make publish`, `make deploy` | Build once, publish immutable images and deploy recorded digests |
| `make access`, `make verify` | Establish loopback-only access and execute remote acceptance checks |
| `make rollback`, `make backup`, `make restore-check` | Revert a release and demonstrate data recovery |
| `make destroy-plan`, `make destroy-study` | Preview and deliberately remove only the recorded study environment |

### Implemented local subset (RDV2-WS-P01)

P01 implemented the local part of this contract with the names fixed by the P01 prompt; `make help` is authoritative. Mapping to the specification above:

| Specified | Implemented in P01 | Notes |
| --- | --- | --- |
| `make preflight` | `make doctor` | Toolchains, Docker, CA, port 8443; no cloud calls |
| `make up` | `make bootstrap`, `make trust`, `make up ENV=<id>`, `make migrate`, `make status`, `make logs`, `make down` | Explicit environment selection; `down` keeps volumes |
| `make check` | `make check`, `make check-contracts`, `make generate`, `make check-generated` | Plus `make smoke`, `make test-integration`, `make test-entry`, `make test-e2e`, `make test-mcp` (P03) |
| `make build` | `make build` | Local images only; `make publish`/`deploy` do not exist yet |
| `make infra-*`, `access`, `verify`, `rollback`, `backup`, `restore-check`, `destroy-*` | not implemented | Owned by P06-P08; not advertised as working |
| `make access`, `make backup`, `make restore-check` (local subset) | RDV2-WS-P06 (implemented, not yet verified): `make access ENV=<id>`, `make backup ENV=<id>`, `make restore-check BACKUP=<dir>` | Local Compose only; plus `env-reconcile`, `env-expire`, `env-teardown-plan`, `env-teardown`, `render-deployment`, `check-deployment`, `test-lifecycle`, `test-local-acceptance`. `verify`, `rollback`, `publish`, `deploy`, `infra-*` and `destroy-*` remain P07/P08 |

Implementation: `Makefile` → `ops/rdv2.sh` (native Go, pnpm, Docker Compose, mkcert) and `ops/rdv2ctl` (record validation; since P06 also `lifecycle` and `candidate` subcommands). The P01 acceptance procedure is `ops/evidence/p01-evidence.sh <env-id>`; P02 and P03 add `ops/evidence/p02-evidence.sh` and `ops/evidence/p03-evidence.sh` (with `--self-test` for exit-code propagation). See the [local foundation guide](local-foundation.md).

### Local acceptance harness (RDV2-WS-P06)

`make test-local-acceptance [MODE=fresh|retained]` runs `ops/evidence/p06-evidence.sh`; status: the final fresh (`run-20261208T194000Z-fresh`) and retained (`run-20261208T204842Z-retained`) runs passed on `064735e`. Scenarios live in `ops/evidence/p06/*.sh` and the required checks in `ops/evidence/p06/manifest.txt` (`<check-id> <scenario> <gate>`). Every check writes `pass`/`fail` and a non-empty evidence file to `checks.tsv`; a manifest check that is absent (skipped), failed or has empty evidence fails the run. `--scenario <name>` (repeatable) runs a subset and labels the run partial; `--self-test` exercises the accounting.

| Mode | Scenarios | Peers |
| --- | --- | --- |
| `MODE=fresh` (`--fresh`) | `fresh`, then recovery, isolation, build-selection, suites, candidate, lifecycle, main-protection | Created by the run: A is the preview of this checkout's branch, B of the branch in `RDV2_P06_B_CHECKOUT`, each only after a successful inspection found its record, containers, volumes, networks and private directory absent |
| `MODE=retained` (`--retained`) | `retained`, then recovery and isolation | Existing `RDV2_P06_A`/`RDV2_P06_B`; `retained` upgrades `RDV2_P06_RETAINED`, a legacy local record created by the pinned prior implementation in `RDV2_P06_BASELINE_CHECKOUT`, through `make up` and checks its preservation |
| none (development) | every scenario except `fresh`/`retained` | Existing `RDV2_P06_A`/`RDV2_P06_B` |

| Input | Meaning |
| --- | --- |
| `RDV2_P06_A`, `RDV2_P06_B` | Two different active managed previews of this checkout (A: the consolidated source) |
| `RDV2_P06_B_CHECKOUT` | B's checkout (a worktree on B's branch), used by `fresh` and `build-selection` |
| `RDV2_P06_RETAINED`, `RDV2_P06_BASELINE_CHECKOUT` | The retained legacy record and the prior implementation's checkout (`retained` only) |
| `RDV2_FIXTURE_ROOT` | Parent of the disposable fixture clone (default `/tmp/rdv2-p06-fixture`) |
| `RDV2_MAX_RUNTIMES` | Finite admission; the harness defaults it to 4 (main plus two previews, plus one fixture drill slot) and records host CPU, memory and disk |
| `RDV2_EVIDENCE_ROOT` | Output root (default `artifacts/evidence/v0.1.0/RDV2-WS-P06`) |

- **Freeze.** The run starts only from a committed tree (`artifacts/` excluded; exit 97 otherwise) and fingerprints the harness digest, `HEAD` and the tree state; a change during the run ends it with exit 98 and keeps the partial output.
- **Output.** `run-<utc>-<mode>/` with `run.txt` (source, harness digest, mode, Docker/Compose versions, admission and host headroom, peer IDs), `manifest.txt` (required checks), `checks.tsv`, `commands.tsv` (every step's own exit code and duration), per-scenario logs and `verdict.txt`. One run can span several named environments; `run.txt` names each of them.
- **Fixture.** The lifecycle, candidate and main-protection scenarios run in a disposable clone of the frozen source (`RDV2_SCOPE=p06fx`, `RDV2_FIXTURE=1`, repository key `github:0`, Compose projects `rdv2-p06fx--<id>`, its own ledger; only the CA is shared). Its `main` is a fixture-main made from the frozen revision, never pushed and never RDV2 main: results are **fixture machinery evidence** only. Its inventory is recorded in `fixture-inventory.txt`; it is never removed implicitly.

## Working loop and parallelism

Choose the next dependency-ready task, implement the smallest complete change, run the relevant checks and record the result. Use states `planned`, `in_progress`, `blocked`, `verified` and `deferred`. Assign disjoint paths to parallel agents and one writer to shared contracts, lockfiles and release metadata. Never run concurrent infrastructure applies against the same state.

Promote the same image digests that passed validation. Roll back GitOps-managed applications through their recorded desired state. Preserve data and workflow compatibility; restarting a pod does not undo an external effect.

## Implementation invariants

Follow [ADR-0006](../architecture/adr/0006-durable-workflow-and-outbox.md) for closed-workflow reuse rejection, verified running conflicts and PostgreSQL deduplication retained beyond workflow history. Include late delivery after completion in the evidence; a stable workflow ID alone is not proof of idempotency.

Follow [ADR-0011](../architecture/adr/0011-bounded-maestro-and-trust.md) for durable, execution-wide attempt reservations and the persisted preparation deadline. Activity/provider retries and crashes cannot reset limits or refund an unknown paid attempt. Keep worker concurrency bounded and use durable claims where execution paths can overlap.

Follow [ADR-0005](../architecture/adr/0005-shared-api-mcp-contracts.md) for metadata routing before Next page routing. Prove discovery and PKCE with the real MCP client over trusted localhost TLS; do not substitute a pre-injected token for that interoperability check.

## Evidence and completion

For each acceptance item, record the requirement ID, timestamp, target environment, commit/digest, command, exit status, sanitized observation and artifact location. Distinguish expected output from observed output. Local success does not prove remote deployment; mocks do not prove live inference; a backup does not prove restoration.

Update execution status at meaningful boundaries with completed work, current blocker and next action. Prioritize dependency-ready work, early integration and concrete risk resolution. Report verified, blocked and deferred items explicitly. When all mandatory gates pass, finalize the handoff without optional scope expansion or unnecessary repeated testing. Never relabel incomplete work as a complete walking skeleton.

## Native toolchains and language policy

Use one root Go module for backend workloads and pnpm workspaces for Next.js/React/TypeScript/shadcn/ui/Tailwind and tooling. Make delegates to native Go/pnpm commands; operational TypeScript scripts may remain. `make check` covers Go formatting/lint/tests, web type/lint/tests, contract generation drift and the meaningful boundary checks. See [the selected stack](../architecture/technology-stack.md).

Write code, comments, technical docs and prompts in English. Deliver owner-facing conversation, reviews and report artifacts in pt-BR. Verify that another person or agent can bootstrap the foundation and follow the documented capability-extension path.
