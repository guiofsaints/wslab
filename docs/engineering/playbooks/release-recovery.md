# Playbook — Release, Roll Back, and Restore

**Use when:** publishing an application/configuration/agent change or exercising recovery.

**Read:** [release and recovery](../../platform/release-and-recovery.md), [runbooks](../../operations/runbooks.md), [acceptance](../../delivery/acceptance.md).

1. Identify the current release and the intended code/schema/agent/tool changes.
2. Verify compatibility and focused tests/evaluations. Build once and record immutable digests.
3. Publish using the scoped identity and update Git desired state. Apply one serialized migration job when needed.
4. Observe actual deployment state and run the authenticated reference smoke; distinguish accepted deployment from verified behavior.
5. To roll back, select a compatible descriptor, revert desired state in Git, observe reconciliation and rerun smoke.
6. To rehearse data recovery, quiesce the stated writers, make protected dumps, restore into the separate bounded target and verify data/schema.
7. Remove the temporary restore target, resume the study, and retain sanitized evidence.

**Local rehearsal (RDV2-WS-P06; passed on `064735e` as fixture machinery and on `e34ea63` with the genuine main candidate):** build a clean `main`-source release with `make build`, record it with `go run ./ops/rdv2ctl candidate create -release <id>` (local OCI layouts, `publishable: false`), realize staging with a `candidate` event (`make env-reconcile EVENT=<file>`), run its acceptance, record it with `candidate accept`, dispose of staging with a `dispose` event and promote the same images into local main with a `promote` event; no image is rebuilt and no database is copied. `candidate revoke` withdraws eligibility. For data recovery use `make backup ENV=<id>` and `make restore-check BACKUP=<backup dir>`; `make check-deployment` validates the rendered manifests offline. Procedures: [release and recovery](../../platform/release-and-recovery.md#local-backup-and-restore-check-rdv2-ws-p06), [runbooks](../../operations/runbooks.md#8-local-ephemeral-lifecycle-and-teardown-rdv2-ws-p06). Fixture runs (key `github:0`) are machinery evidence; the genuine RDV2 main candidate of `e34ea63` followed this path after the integration of PR #12 ([post-integration evidence](../../../artifacts/evidence/v0.1.0/RDV2-WS-P06/post-integration/SUMMARY.md)).

**Versioning, tags and changelog ([ADR-0014](../../architecture/adr/0014-repository-conventions-and-release-governance.md), [CONTRIBUTING.md](../../../CONTRIBUTING.md#releases)):**

| Concern | Policy |
| --- | --- |
| Product version | One coordinated RDV2 release under SemVer 2.0.0; no independent package releases. `v0.1.0` remains the target until the roadmap gates pass. |
| Initial development | Changes accumulate in `## [Unreleased]`; a `feat` commit does not publish or change the target. After an initial `0.x` release: compatible fixes take a patch increment, new functionality or incompatible changes the next minor with migration notes (project policy). |
| Stable API | From `1.0.0`, normal SemVer patch/minor/major rules. Breaking markers are mandatory before 1.0 too. |
| Tags | Immutable annotated `vX.Y.Z`; candidates `vX.Y.Z-rc.N` from 1, ordered by SemVer precedence (`rc.9` < `rc.10` < stable). A new version must advance beyond every existing tag. Never move or reuse a published tag. Sign only with a real signing setup. |
| Distinct identities | Product SemVer, local `releaseId`, source SHA/content digest, contract/config/schema versions, prompt revision and OCI digest stay separate; P01's `local-<content-digest-prefix>` build identity is kept. |
| Candidate and promotion | Build once from an attributable `main` revision, validate the immutable candidate in ephemeral staging, promote the same digests; keep candidate provenance when assigning the stable reference. No rebuild to change environment or prerelease label. |
| Preparation and publication | Freeze version/changelog text and source commit before building: the release-preparation commit adds the `## [X.Y.Z] - date` section below `Unreleased` and sets `release.prepared` in `config/repository-conventions.json`, which makes the untagged section valid for ordinary checks ([ADR-0009 A3](../../architecture/adr/0009-release-and-gitops.md), [ADR-0014 A1](../../architecture/adr/0014-repository-conventions-and-release-governance.md)); assemble the final descriptor from observed digests after building; record descriptor/config commits separately from artifact source; the stable tag points to the accepted artifact-source commit. A later change to any of these needs a new candidate. Publish only after mandatory acceptance and owner release authority. |
| Rollback | Restore a known compatible descriptor/digest; never rewind committed data, rewrite a release or delete a changelog entry. |

Before step 2, run the read-only `make check-release RELEASE_VERSION=<version>`; with `RELEASE_DESCRIPTOR=<file> PUBLICATION_READY=1` it rejects templates and `pending` digests and, since P06, local-only images (no registry host) and the fixture repository key `github:0`.

Never treat code rollback as reversal of external effects, mix incompatible schema versions, let Argo prune the database accidentally, or overwrite the live database to prove a restore.
