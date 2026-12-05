# Release, Deployment, Rollback, and Recovery

## Delivery path

Use one private GitHub repository, one study environment and GitHub Actions for verification/image publication. Use short-lived GitHub-to-GCP federation restricted to the actual immutable repository/owner identity and intended branch/environment. Inspect current supported OIDC claims; do not copy an old hard-coded subject pattern blindly.

Build application images once, publish to Artifact Registry, and deploy by immutable digest. Record a release descriptor containing Go application, Next.js and Nginx sidecar image digests, database schema version, agent/prompt versions, workflow compatibility, tool contracts, configuration and evaluation results. References to secrets are allowed; secret values are not.

Argo CD reads the private Git repository using a dedicated read-only deploy key. Record the returned GitHub key ID, public-key fingerprint and repository ID during bootstrap, together with study release workflow/configuration identifiers. CI/cloud publication credentials are separate. The desired-state change is committed to Git; Argo reconciles it. Local CLI publication/deployment can bootstrap the first release, but CI publication and an observed GitOps reconciliation are required acceptance evidence.

Do not create an infinite workflow loop when committing image-digest changes. Separate build-trigger paths from deployment-state paths or use a dedicated explicit promotion workflow with scoped permissions.

## Deployment strategy for one node

Use rolling application deployments only where requests and limits permit temporary overlap. If capacity is tight, use an explicit zero-surge strategy and accept study downtime. The GKE node-pool profile also disables surge nodes so maintenance does not silently expand cost.

Run one goose application-migration Job before dependent application rollout. Configure its PostgreSQL session lock explicitly; do not assume default goose execution provides locking. Keep Temporal schema migration tooling separate. Protect it with a database lock, fail the rollout on migration failure, and ensure any helper sidecar exits correctly. Migrations must be idempotently recognized, not repeatedly re-applied by every pod.

Use startup/readiness/liveness probes with appropriate semantics. Drain HTTP work and handle termination signals. The dispatcher releases or expires leases safely; the workflow worker stops polling and shuts down through its SDK.

While KEDA owns dispatcher scaling, omit or appropriately ignore its replica field in GitOps reconciliation. Argo self-heal must not overwrite autoscaling decisions. Maintenance temporarily suspends those controls using the procedure below.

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

The canonical databases are `rdv2_app`, `rdv2_keycloak`, `rdv2_temporal` and `rdv2_temporal_visibility`. Independent live dumps are not an atomic multi-database snapshot. Temporal Server itself writes internal state even when application workers have stopped.

Implement this single controller-aware maintenance procedure for `make backup`:

1. Acquire the study maintenance lock and block new commands/promotions. Record the exact Git revision, workload replica counts, active migration/periodic Jobs, Argo Application/ApplicationSet auto-sync and self-heal settings, and KEDA/associated HPA state. Save enough information to resume after an interrupted command.
2. Pause auto-sync and self-heal only for the owning study applications. Apply the pause at the owning ApplicationSet or parent layer when necessary so it cannot recreate the settings. Do not stop Argo globally or alter unrelated applications.
3. Pause only the study outbox ScaledObject and its autoscaling control using the installed KEDA version's supported mechanism. Confirm that neither KEDA nor its HPA can undo the following maintenance replica changes. Suspend study periodic writers and prevent new migration Jobs.
4. Drain API commands, dispatcher deliveries and workflow activities; wait for migration writers to complete. Stop all application writer pods, Keycloak and **all Temporal Server components**, not only workers or the frontend. Leave PostgreSQL running. If safe draining fails, abort the backup and restore service rather than claiming a coordinated dump.
5. Verify quiescence: writer pods are stopped, relevant Jobs are finished/suspended, and the databases show no remaining application/identity/workflow write transactions. Record the consistency boundary before starting any dump.
6. Dump the four databases sequentially; record database/tool versions, start/end times and checksums. Retain declarative role/grant bootstrap and protect credentials separately. Publish a completed backup manifest only after every dump succeeds.
7. In a mandatory cleanup/finally path, including dump failures, restore recorded state in dependency order: confirm PostgreSQL health; restore Keycloak and Temporal Server; restore application/worker/dispatcher replicas and suspended writers; then restore the original KEDA/HPA and Argo settings. Confirm readiness before reopening commands/promotions and releasing the lock. Never assume controls were originally enabled. Report any incomplete restoration explicitly and retain the recovery record.

This baseline uses an explicit reconciler hold around maintenance changes. If a GitOps maintenance desired-state mode is implemented later, prefer it only after it reproduces these drain, hold and restoration semantics; replace this procedure rather than mixing two workflows in one backup.

Store encrypted-at-rest backup objects in the project's private GCS backup bucket with bounded retention. Keep database role/grant definitions in declarative bootstrap; protect credentials separately. Never commit a dump or secret-bearing state to Git.

Restore into one separate temporary PostgreSQL target with at most a 10 GiB PVC. Recreate roles/grants, restore all four named databases, verify known synthetic records and schemas, and demonstrate readable reference data. Keep restored workers disconnected until the consistency boundary and potential duplicated external effects have been assessed; a data-readability check does not require resuming them.

Clean up the temporary restore target after evidence collection. Do not replace the live study database during this verification.

This is logical backup/restore evidence. It is not HA, point-in-time recovery, a measured production RPO/RTO, or proof that every external side effect can be undone.

## Cloud-project teardown

The owner asked for the ability to destroy the study after use. Implement `make destroy-plan` and an exact-project guarded `make destroy-study`; do not invoke final deletion during normal implementation verification.

Export the code/release/evidence inventory outside GCP first. Keep private state/backups out of public artifacts. Owner-invoked disposal disables only the recorded study release workflows/configuration as needed and revokes the exact recorded study deploy key after validating repository identity and key fingerprint. Preserve unrelated keys, workflows and repository content. Record missing keys as already revoked; stop on identity mismatches.

Then delete only the generated project and its owned resources, verify deletion status and residual resources, and check delayed billing later. Preserve GitHub and local source. A deleted project ID cannot simply be reused for the next study. These are future disposal actions, never automatic implementation-verification steps.

## Sources

- [GitHub OIDC](https://docs.github.com/en/actions/concepts/security/openid-connect)
- [Argo CD automated sync](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/)
- [PostgreSQL logical backup](https://www.postgresql.org/docs/current/backup-dump.html)
- [Operational runbooks](../operations/runbooks.md)
