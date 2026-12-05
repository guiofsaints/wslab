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
