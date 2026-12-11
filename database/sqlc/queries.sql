-- name: ReadinessProbe :one
-- Executed with the API runtime principal. Fails with undefined_table when the
-- schema is absent and returns no rows when ownership is not initialized.
SELECT o.environment_id,
       o.environment_kind,
       o.repository_key,
       (SELECT coalesce(max(g.version_id), 0) FROM goose_db_version g WHERE g.is_applied)::bigint AS observed_version
FROM wslab_foundation.environment_ownership o
WHERE o.singleton;

-- name: GetOwnership :one
SELECT environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at
FROM wslab_foundation.environment_ownership
WHERE singleton;

-- name: InsertOwnership :execrows
INSERT INTO wslab_foundation.environment_ownership
    (environment_id, environment_kind, repository_key, created_by_event, initialized_by_release)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (singleton) DO NOTHING;

-- name: TargetState :one
-- Inspected by the migration runner (migrator principal) before any mutation.
SELECT coalesce(shobj_description(d.oid, 'pg_database'), '')::text AS database_marker,
       (to_regclass('wslab_foundation.environment_ownership') IS NOT NULL)::boolean AS ownership_table_exists,
       (SELECT count(*)
          FROM pg_catalog.pg_class c
          JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
         WHERE n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
           AND n.nspname NOT LIKE 'pg_temp%'
           AND n.nspname NOT LIKE 'pg_toast_temp%'
           AND NOT (n.nspname = 'public' AND c.relname IN ('goose_db_version', 'goose_db_version_id_seq', 'goose_db_version_pkey'))
       )::bigint AS foreign_relations
FROM pg_catalog.pg_database d
WHERE d.datname = current_database();

-- name: ActiveMemberships :many
-- Current authority for one verified subject (WSLAB-P02), read on every
-- protected invocation with the runtime principal. Suspended memberships and
-- removed actions are absent from the result immediately.
SELECT m.tenant_id::text AS tenant_id,
       m.record_scope,
       coalesce(array_agg(a.action ORDER BY a.action) FILTER (WHERE a.action IS NOT NULL), '{}')::text[] AS actions
FROM wslab_tenancy.memberships m
LEFT JOIN wslab_tenancy.membership_actions a
       ON a.tenant_id = m.tenant_id AND a.subject_id = m.subject_id
WHERE m.subject_id = $1 AND m.status = 'active'
GROUP BY m.tenant_id, m.record_scope
ORDER BY m.tenant_id;
