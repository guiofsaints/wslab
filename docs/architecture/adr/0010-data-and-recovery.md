# ADR-0010: Study data and recovery

Status: Selected for study implementation; not yet implemented or verified

## Context

The [business model](../../product/business-context.md) requires persistent tenant, identity and workflow data. The study needs restart and recovery evidence.

## Decision

Use PostgreSQL with a 20 GiB PVC and separate `rdv2_app`, `rdv2_keycloak`, `rdv2_temporal` and `rdv2_temporal_visibility` databases/users. The [maintenance procedure](../../platform/release-and-recovery.md#logical-backup-and-restore) records and pauses study Argo auto-sync/self-heal and KEDA, drains/stops application/migration writers, Keycloak and Temporal Server, verifies quiescence, and dumps all four databases sequentially. A finally path restores original replicas/controller settings in dependency order, including after failure; unrelated applications remain untouched.

Store backups in the study project's GCS. Recreate roles/grants from declarative bootstrap, restore into an isolated temporary target bounded to a 10 GiB PVC, and validate data. Export required archives locally before project deletion, as specified in the [profile](../../platform/gcp-study-profile.md).

## Alternatives

Managed PostgreSQL remains a production candidate. A PVC is not backup evidence; independent live dumps are not coordinated snapshots.

## Consequences

The baseline offers neither HA nor PITR. Logical recovery proves only the tested data and procedure. Dumps and recovery secrets remain confidential and outside Git; CA root private keys are excluded.

## Verification

Capture dump checksums, isolated restore commands, database/schema presence and representative synthetic records for all four databases against [acceptance](../../delivery/acceptance.md).

## Revisit

Select production recovery objectives, managed database boundaries and continuous backup before real customer use.

## Sources

[PostgreSQL SQL dumps](https://www.postgresql.org/docs/current/backup-dump.html).

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Refinement (P01):** the fixed "four databases" assumption is replaced by a versioned inventory per environment and shared service. P01 creates only the application database `rdv2_app` per environment, owned by a migration principal (`rdv2_migrator`) with a separate least-privileged runtime principal (`rdv2_app_runtime`). Keycloak and Temporal databases are added by their owning prompts; shared-service topology, aggregate capacity and the recovery procedure stay with P06/P08.

Migrations are ordered goose SQL files run by a one-shot command under an advisory lock held for the whole operation, with positive target/ownership validation before any mutation and no automatic destructive rollback. Readiness checks the observed schema version and ownership with a real query. Logical backup/restore is **not implemented** in P01 and no recovery result is claimed. Verified in [P01 evidence](../../execution/evidence-index.md).

## Amendment A2 — RDV2-WS-P04 (2026-12-06): actual per-environment database inventory

Each local environment now has two PostgreSQL servers: the application server (`postgres:18.7`, databases `rdv2_app` and `rdv2_identity`, migration `00003` adds the durable journey tables) and the engine server (`postgres:16.16`, databases `temporal` and `temporal_visibility`). There is no fixed "four databases" architecture; the cloud consolidation of engine storage is deferred to P07/P08. `make down` preserves both volumes; recovery and restore remain unimplemented (P06).
