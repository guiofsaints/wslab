# Release, Deployment, Rollback, and Recovery

## Delivery path

Use one private GitHub repository, one study environment and GitHub Actions for verification/image publication. Use short-lived GitHub-to-GCP federation restricted to the actual immutable repository/owner identity and intended branch/environment. Inspect current supported OIDC claims; do not copy an old hard-coded subject pattern blindly.

Build application images once, publish to Artifact Registry, and deploy by immutable digest. Record a release descriptor containing the Go API, Go worker (the dispatcher runs the worker image with another entrypoint), Next.js and Nginx sidecar image digests, database schema version, agent/prompt versions, workflow compatibility, tool contracts, configuration and evaluation results. References to secrets are allowed; secret values are not.

Argo CD reads the private Git repository using a dedicated read-only deploy key. Record the returned GitHub key ID, public-key fingerprint and repository ID during bootstrap, together with study release workflow/configuration identifiers. CI/cloud publication credentials are separate. The desired-state change is committed to Git; Argo reconciles it. Local CLI publication/deployment can bootstrap the first release, but CI publication and an observed GitOps reconciliation are required acceptance evidence.

Do not create an infinite workflow loop when committing image-digest changes. Separate build-trigger paths from deployment-state paths or use a dedicated explicit promotion workflow with scoped permissions.

## Deployment strategy for one node

Use rolling application deployments only where requests and limits permit temporary overlap. If capacity is tight, use an explicit zero-surge strategy and accept study downtime. The GKE node-pool profile also disables surge nodes so maintenance does not silently expand cost.

Run one goose application-migration Job before dependent application rollout. Configure its PostgreSQL session lock explicitly; do not assume default goose execution provides locking. Keep Temporal schema migration tooling separate. Protect it with a database lock, fail the rollout on migration failure, and ensure any helper sidecar exits correctly. Migrations must be idempotently recognized, not repeatedly re-applied by every pod.

Use startup/readiness/liveness probes with appropriate semantics. Drain HTTP work and handle termination signals. The dispatcher releases or expires leases safely; the workflow worker stops polling and shuts down through its SDK.

While KEDA owns dispatcher scaling, omit or appropriately ignore its replica field in GitOps reconciliation. Argo self-heal must not overwrite autoscaling decisions. Maintenance temporarily suspends those controls using the procedure below.

These policies are rendered and validated offline since RDV2-WS-P06 ([deployment rendering](deployment-rendering.md): `make render-deployment`, `make check-deployment`); that is not server admission, a dry run or a rollout.

## Database compatibility

Use expand/migrate/contract for schema evolution. Add compatible fields first, deploy readers/writers that tolerate both shapes, backfill when needed, and remove old fields only in a later release after rollback compatibility expires.

For the study rollback drill, use release B with a reversible application/configuration change that does not require destructive schema changes. Do not claim that this proves arbitrary database rollback.

## Workflow and agent compatibility

Pin agent definitions per execution. A prompt/configuration change affects new executions unless an explicit migration is designed. Keep workflow changes replay-compatible for the initial A-to-B-to-A exercise. Do not terminate old workflows merely to make the deployment green.

Add small evaluations for allowed tool use, unauthorized tenant requests, required approval, output-schema validity and call/token limits. A healthy HTTP endpoint does not prove correct agent behavior.

## Rollback procedure

1. Identify the failing release and last verified compatible descriptor.
2. Stop promotion and record the affected execution IDs without exposing secrets.
3. Revert the desired application/configuration state in Git to the prior digests.
4. Observe Argo reconciliation and actual running image digests.
5. Run the authenticated reference smoke journey and inspect queued/inflight work.
6. Record state, time to recovery and remaining effects.

With auto-sync enabled, do not rely on an imperative rollback that conflicts with Git. Argo CD documents this rollback constraint. Protect stateful resources from accidental pruning; removal of a manifest is not a safe database teardown mechanism.

## Logical backup and restore

> **Scope note (2026-12-05):** the four-database list in this procedure is superseded by the per-environment database inventory in [ADR-0010](../architecture/adr/0010-data-and-recovery.md) (P01 refinement); the backup must cover the inventory recorded for the environment. The recovery procedure itself is still planned (P06/P08) and is kept as written.
>
> **Correction (2026-12-08, RDV2-WS-P06):** the names `rdv2_keycloak`, `rdv2_temporal` and `rdv2_temporal_visibility` used here earlier never existed as databases (`rdv2_keycloak` is the identity role). The actual inventory is below ([ADR-0010 A2](../architecture/adr/0010-data-and-recovery.md#amendment-a2--rdv2-ws-p04-2026-12-06-actual-per-environment-database-inventory)). The local subset of this procedure is implemented in [Local backup and restore check](#local-backup-and-restore-check-rdv2-ws-p06); its controller-aware form for the cloud `main` is [Cloud backup and restore check of main](#cloud-backup-and-restore-check-of-main-rdv2-ws-p08).

Each environment's databases are `rdv2_app` and `rdv2_identity` on its application server (PostgreSQL 18.7) and `temporal` and `temporal_visibility` on its engine server (PostgreSQL 16.16); dump and restore each with tools of the matching major version. Independent live dumps are not an atomic multi-database snapshot. Temporal Server itself writes internal state even when application workers have stopped.

Implement this single controller-aware maintenance procedure for `make backup`:

1. Acquire the study maintenance lock and block new commands/promotions. Record the exact Git revision, workload replica counts, active migration/periodic Jobs, Argo Application/ApplicationSet auto-sync and self-heal settings, and KEDA/associated HPA state. Save enough information to resume after an interrupted command.
2. Pause auto-sync and self-heal only for the owning study applications. Apply the pause at the owning ApplicationSet or parent layer when necessary so it cannot recreate the settings. Do not stop Argo globally or alter unrelated applications.
3. Pause only the study outbox ScaledObject and its autoscaling control using the installed KEDA version's supported mechanism. Confirm that neither KEDA nor its HPA can undo the following maintenance replica changes. Suspend study periodic writers and prevent new migration Jobs.
4. Drain API commands, dispatcher deliveries and workflow activities; wait for migration writers to complete. Stop all application writer pods, Keycloak and **all Temporal Server components**, not only workers or the frontend. Leave PostgreSQL running. If safe draining fails, abort the backup and restore service rather than claiming a coordinated dump.
5. Verify quiescence: writer pods are stopped, relevant Jobs are finished/suspended, and the databases show no remaining application/identity/workflow write transactions. Record the consistency boundary before starting any dump.
6. Dump every inventoried database sequentially; record database/tool versions, start/end times and checksums. Retain declarative role/grant bootstrap and protect credentials separately. Publish a completed backup manifest only after every dump succeeds.
7. In a mandatory cleanup/finally path, including dump failures, restore recorded state in dependency order: confirm PostgreSQL health; restore Keycloak and Temporal Server; restore application/worker/dispatcher replicas and suspended writers; then restore the original KEDA/HPA and Argo settings. Confirm readiness before reopening commands/promotions and releasing the lock. Never assume controls were originally enabled. Report any incomplete restoration explicitly and retain the recovery record.

This baseline uses an explicit reconciler hold around maintenance changes. If a GitOps maintenance desired-state mode is implemented later, prefer it only after it reproduces these drain, hold and restoration semantics; replace this procedure rather than mixing two workflows in one backup.

Store encrypted-at-rest backup objects in the project's private GCS backup bucket with bounded retention. Keep database role/grant definitions in declarative bootstrap; protect credentials separately. Never commit a dump or secret-bearing state to Git.

Restore into one separate temporary PostgreSQL target with at most a 10 GiB PVC. Recreate roles/grants, restore every inventoried database into a server of the matching PostgreSQL major, verify known synthetic records and schemas, and demonstrate readable reference data. Keep restored workers disconnected until the consistency boundary and potential duplicated external effects have been assessed; a data-readability check does not require resuming them.

Clean up the temporary restore target after evidence collection. Do not replace the live study database during this verification.

This is logical backup/restore evidence. It is not HA, point-in-time recovery, a measured production RPO/RTO, or proof that every external side effect can be undone.

### Local backup and restore check (RDV2-WS-P06)

Implemented locally and passed in the final fresh and retained runs on `064735e` (RC-01..07); decision record [ADR-0010 A3](../architecture/adr/0010-data-and-recovery.md#amendment-a3--rdv2-ws-p06-2026-12-08-coordinated-local-backup-and-isolated-restore-check). There is no Argo or KEDA locally; their holds are not applicable here and remain pending remotely.

```bash
make backup ENV=<id>                                                  # coordinated backup of the running environment
make restore-check BACKUP=artifacts/private/backups/<id>/<bk-id>      # the completed backup directory (holds MANIFEST.json)
```

- `make backup` takes a durable maintenance record (it fences lifecycle update/teardown/expiry and `make up` of that environment), records the prior service states, stops the entry, drains the outbox, stops web, API, dispatcher, worker, Keycloak and the Temporal server, verifies that `pg_stat_activity` shows no other client session on either server, dumps the four databases above with `pg_dump -Fc` and the roles with `pg_dumpall --roles-only --no-role-passwords`, and writes `expected.txt`, `MANIFEST.json` and `COMPLETE` only after every dump succeeded. The prior service state is restored on success, failure or interruption; after a process death the next `make backup ENV=<id>` recovers first and keeps the incomplete directory as `.failed`.
- `make restore-check` verifies the manifest and checksums, restores into tmpfs-only PostgreSQL 18 and 16 containers on an `--internal` network (`pg_restore --exit-on-error --create`), compares ownership, schemas, grants and representative records with `expected.txt`, then starts a restored Temporal server (target-only engine writes) and reads the known closed execution with the Temporal CLI. Incomplete, corrupt, missing or foreign backups and existing target names are refused. Disposal removes only the registered restore resources; the record stays in `artifacts/private/restores/<rst-id>/`.

### Cloud backup and restore check of main (RDV2-WS-P08)

Implemented in `ops/gcp/cloud-recovery.sh`; not yet run against the study cluster (the result is recorded in the P08 evidence when it is). It is the procedure above for `main` on GKE, with the local mechanics of `ops/rdv2-recovery.sh`:

```bash
ops/gcp/cloud-recovery.sh backup main          # coordinated backup; upload to gs://rdv2-<number>-backups/backups/main/<bk-id>/
ops/gcp/cloud-recovery.sh recover main         # finish the recovery of an interrupted backup
ops/gcp/cloud-recovery.sh restore-check <bk-id>  # isolated restore of the uploaded archive, verification, disposal
```

- **Backup.** The durable maintenance record of the engine's ledger (`rdv2ctl lifecycle maintenance -id main`) holds the prior state of everything the backup changes:
  - the automated sync of `rdv2-platform-root`, `rdv2-main-app` and `rdv2-main-data` (the root is held too, or it would restore its children's sync);
  - KEDA's `autoscaling.keda.sh/paused-replicas` on `rdv2-dispatcher`;
  - the replicas of `rdv2-web` (which carries the entry), `rdv2-api`, `rdv2-worker`, `rdv2-keycloak` and the Temporal server `main-workflow`.

  The steps are:
  1. The entry stops, then the outbox drains (bounded at 3 minutes).
  2. KEDA holds the dispatcher at zero, and the other writers stop.
  3. `pg_stat_activity` must show no other client session on `rdv2-postgres-0` or `main-workflow-postgres-0`.
  4. Each database (`rdv2_app` and `rdv2_identity` on PostgreSQL 18, `temporal` and `temporal_visibility` on 16) is dumped by its own server's `pg_dump -Fc`, and the roles without passwords. The representative records go into `expected.txt`.

  Every exit restores the recorded state in dependency order and waits for `https://main.rdv2.tmp.site/health/ready` before it ends the record. Only after that is the archive uploaded without overwriting, under the 90-day `backups/` lifecycle rule of the versioned backups bucket, and read back byte for byte.
- **Restore check.** The check takes the archive back from Cloud Storage and verifies it against its manifest. It reserves the restore slot of the admission ledger and creates `rdv2-<rst-id>`, a namespace with:
  - a default-deny policy that allows only in-namespace traffic and DNS;
  - no workload identity binding, so no Vertex AI or Secret Manager access, and no route;
  - the capacity profile's `transient-restore` group as its quota (two 5 GiB claims): the two servers, the restored Temporal server and the Temporal CLI pod fill it exactly, which `TestRestoreQuotaIsTheRestoreEnvelope` holds to the script.

  The check then:
  1. Restores the roles and each database with `pg_restore --exit-on-error --create` into PostgreSQL 18 and 16 pods of main's own images, once each server reports ready over TCP (the image's first-start server listens on its socket only).
  2. Requires the ownership row to name the archive's environment, and compares the records with `expected.txt`.
  3. Starts main's Temporal server image on the restored persistence (the target gets its own runtime password) and reads the known closed execution with the Temporal CLI.

  Disposal deletes the namespace and waits until its claims, volumes and disks are gone. Only then is the slot released (`rdv2infra ledger -op releasing`, then `-op release`, which frees restore slots only; each ledger call takes a fresh operator token); otherwise the slot stays `releasing` and `disposal.txt` names what remains. Incomplete, corrupt, foreign or mismatched archives, and an existing target namespace, are refused before anything is created.

### Local candidate and promotion eligibility (RDV2-WS-P06)

Verified locally (2026-12-08; fixture runs on `064735e` and the genuine main candidate of `e34ea63`); decision record [ADR-0009 A4](../architecture/adr/0009-release-and-gitops.md#amendment-a4--rdv2-ws-p06-2026-12-08-offline-rendering-local-candidate-and-promotion-eligibility). A clean `main`-source build becomes a local candidate (`rdv2.local-candidate/v1`, `artifacts/private/candidates/<release>/`: `candidate.json`, OCI layouts exported with `docker save`, write-once `acceptance.json`, optional `REVOKED`) through `go run ./ops/rdv2ctl candidate create -release <id>`. A `candidate` lifecycle event realizes it as staging `stg-<12 hex>`; after acceptance (`candidate accept`) a `dispose` event removes staging and a `promote` event runs the same images in local main. Staging and main operations verify the candidate's bytes and image IDs first; main also needs the retained passed acceptance, equal contract/schema versions, no schema downgrade and no revocation. The candidate is `publishable: false`; `make check-release … PUBLICATION_READY=1` rejects local-only images and the fixture key `github:0`. So far this path has run only in a disposable fixture; the genuine main-derived candidate follows the authorized integration.

### Cloud candidate publication (RDV2-WS-P07)

The first candidate `main-5caf451449a4` was published on 2026-12-09 (run 48340472439) after the owner integrated P07; its descriptor predates the image scan and the published facts below and is not publication-ready under the current policy. Decision record: [ADR-0015 A2](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md#amendment-a2--rdv2-ws-p07-2026-12-09-corrections-after-the-independent-review); operator steps in [runbook section 9](../operations/runbooks.md#9-cloud-study-operator-procedure-rdv2-ws-p07). `.github/workflows/publish-candidate.yml` runs `make check` and the increment check, exchanges the GitHub OIDC token without a key (the provider accepts only repository `1485075807`, owner `10600408`, `refs/heads/main`, `push` or `workflow_dispatch`, and that workflow path) and runs `ops/gcp/publish-candidate.sh`: one build of the four images, pushed as `main-<sha12>` with SBOM and max-mode provenance to the study registry (immutable tags), every image read back from the registry (digest, one `linux/amd64` image, attestation manifest, command, required files), the published bytes scanned with the pinned Grype under the policy `block-fixable-critical-high-or-known-exploited`, and an `rdv2.release/v1alpha1` candidate descriptor that records the run, the scanner and these facts ([ADR-0015 A3](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md#amendment-a3--rdv2-ws-p07-2026-12-09-image-scan-and-published-facts-in-the-candidate-descriptor)). `go run ./ops/rdv2ctl publication-ready` (also behind `make check-release … PUBLICATION_READY=1`) accepts that descriptor only for the locked repository, the locked registry, a release id that names its own revision, and complete facts with no blocking finding. `ops/gcp/rehearse-candidate.sh` runs the same steps against a local throwaway registry before an integration. Publication deploys nothing; the path from candidate to staging and `main` is P08.

## Cloud-project teardown

> **Superseded for the cloud study (2026-12-09, [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md)):** the study runs in the pre-existing project `tmp-site`, which is never deleted. `make destroy-plan` and `make destroy-study` remove only the recorded RDV2-owned resources ([runbook section 9](../operations/runbooks.md#9-cloud-study-operator-procedure-rdv2-ws-p07), "Disposal"); the paragraphs below about deleting a generated project describe the earlier plan and do not apply.

The owner asked for the ability to destroy the study after use. Implement `make destroy-plan` and an exact-project guarded `make destroy-study`; do not invoke final deletion during normal implementation verification.

Export the code/release/evidence inventory outside GCP first. Keep private state/backups out of public artifacts. Owner-invoked disposal disables only the recorded study release workflows/configuration as needed and revokes the exact recorded study deploy key after validating repository identity and key fingerprint. Preserve unrelated keys, workflows and repository content. Record missing keys as already revoked; stop on identity mismatches.

Then delete only the generated project and its owned resources, verify deletion status and residual resources, and check delayed billing later. Preserve GitHub and local source. A deleted project ID cannot simply be reused for the next study. These are future disposal actions, never automatic implementation-verification steps.

## Sources

- [GitHub OIDC](https://docs.github.com/en/actions/concepts/security/openid-connect)
- [Argo CD automated sync](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/)
- [PostgreSQL logical backup](https://www.postgresql.org/docs/current/backup-dump.html)
- [Operational runbooks](../operations/runbooks.md)
