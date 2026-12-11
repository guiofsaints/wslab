# ADR-0010: Study data and recovery

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business model](../../product/business-context.md) requires persistent tenant, identity and workflow data. The study needs restart and recovery evidence.

## Decision

Use PostgreSQL with a 20 GiB PVC and separate `wslab_app`, `wslab_keycloak`, `wslab_temporal` and `wslab_temporal_visibility` databases/users. The [maintenance procedure](../../platform/release-and-recovery.md#logical-backup-and-restore) records and pauses study Argo auto-sync/self-heal and KEDA, drains/stops application/migration writers, Keycloak and Temporal Server, verifies quiescence, and dumps all four databases sequentially. A finally path restores original replicas/controller settings in dependency order, including after failure; unrelated applications remain untouched.

Store backups in the study project's GCS. Recreate roles/grants from declarative bootstrap, restore into an isolated temporary target bounded to a 10 GiB PVC, and validate data. Export required archives locally before project deletion, as specified in the [profile](../../platform/gcp-study-profile.md).

## Alternatives

Managed PostgreSQL remains a production candidate. A PVC is not backup evidence; independent live dumps are not coordinated snapshots.

## Consequences

The baseline offers neither HA nor PITR. Logical recovery proves only the tested data and procedure. Dumps and recovery secrets remain confidential and outside Git; CA root private keys are excluded.

## Verification

Capture dump checksums, isolated restore commands, database/schema presence and representative synthetic records for all four databases against acceptance.

## Revisit

Select production recovery objectives, managed database boundaries and continuous backup before real customer use.

## Sources

[PostgreSQL SQL dumps](https://www.postgresql.org/docs/current/backup-dump.html).

## Amendment A1 (2026-12-05): per-environment database inventory

**Refinement:** the fixed "four databases" assumption is replaced by a versioned inventory per environment and shared service. At this point each environment has only the application database `wslab_app` per environment, owned by a migration principal (`wslab_migrator`) with a separate least-privileged runtime principal (`wslab_app_runtime`). Keycloak and Temporal databases are added by the amendments that introduce them; shared-service topology, aggregate capacity and the recovery procedure come later (A3 and [ADR-0015](0015-cloud-study-target-topology-and-public-access.md)).

Migrations are ordered goose SQL files run by a one-shot command under an advisory lock held for the whole operation, with positive target/ownership validation before any mutation and no automatic destructive rollback. Readiness checks the observed schema version and ownership with a real query. Logical backup/restore is **not implemented** yet and no recovery result is claimed.

## Amendment A2 (2026-12-06): actual per-environment database inventory

Each local environment now has two PostgreSQL servers: the application server (`postgres:18.7`, databases `wslab_app` and `wslab_identity`, migration `00003` adds the durable journey tables) and the engine server (`postgres:16.16`, databases `temporal` and `temporal_visibility`). There is no fixed "four databases" architecture; the cloud consolidation of engine storage is deferred to the cloud study. `make down` preserves both volumes; recovery and restore remain unimplemented until A3.

## Amendment A3 (2026-12-08): coordinated local backup and isolated restore check

**Status:** implemented locally (`ops/wslab-recovery.sh`, `make backup`, `make restore-check`); passed in the final fresh and retained runs on `064735e` (RC-01..07). It replaces "recovery and restore remain unimplemented" in A2 for the local Compose runtime only. GCS backup storage, the controller-aware cloud procedure (Argo/KEDA holds) and the 10 GiB restore envelope are cloud work ([ADR-0015](0015-cloud-study-target-topology-and-public-access.md)).

- **Inventory.** Read from the selected runtime, not from historical names: `wslab_app` and `wslab_identity` on `postgres` (PostgreSQL 18.7), `temporal` and `temporal_visibility` on `temporal-postgres` (PostgreSQL 16.16). Each database is dumped with its own server's `pg_dump -Fc`; roles with `pg_dumpall --roles-only --no-role-passwords` per server.
- **Coordination.** `make backup ENV=<id>` takes a durable maintenance record in the lifecycle ledger (refused while a lifecycle operation is pending) that fences lifecycle update, teardown and expiry and `make up` of that environment, and stores the prior running/stopped state of the writers. It stops the entry (no new commands), drains the outbox within a bound (a failed drain aborts), records executions left waiting, stops web, API, dispatcher, worker, Keycloak and the Temporal server (all its services run in one container), keeps both PostgreSQL servers running and requires no other client session in `pg_stat_activity` on either server before the first dump. It records expected representative records (ownership, migration version, schemas, grants, counts, a known succeeded execution, realm, namespace), then writes `MANIFEST.json` (`wslab.backup/v1`: server and tool versions, start/end, sizes, sha256, stderr warnings) and the `COMPLETE` marker only after every dump succeeded. Output: `artifacts/private/backups/<env>/<bk-id>/` (directories 0700, files 0600).
- **Recovery path.** On success, failure or interruption the prior states are restored in dependency order with readiness checks before the maintenance record ends; a service that was stopped before is not started. After a process death the next `make backup ENV=<id>` recovers the source first and keeps the incomplete directory as `<bk-id>.failed`. A failed recovery keeps the record, so lifecycle mutation stays refused; a lock timeout never clears it.
- **Restore check.** `make restore-check BACKUP=<completed backup directory>` refuses an incomplete, corrupt, missing or foreign-ownership backup and existing target names (never adopted). It registers, then creates, an `--internal` network and tmpfs-only (2 GiB) PostgreSQL 18 and 16 containers from the environment's pinned images, restores roles and every archive with `pg_restore --exit-on-error --create`, requires the restored ownership row to name the manifest's environment (no remapping) and compares the expected records before any engine starts. It then starts the matching Temporal server on the restored persistence (target-only engine writes, recorded; no worker, dispatcher or source/peer route) and reads the known closed execution with the Temporal CLI (`describe`, `show`, `list`). Disposal removes only the registered, labelled restore resources and keeps the record and logs in `artifacts/private/restores/<rst-id>/`.
- **Limits.** Local logical evidence only: not HA, PITR, a production RPO/RTO or the reversal of external effects; restored workflows are not resumed. Argo/KEDA maintenance holds are not applicable locally and stay pending remotely.
