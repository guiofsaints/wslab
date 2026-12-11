-- name: GetContact :one
-- Tenant-scoped before any row is returned. With an assigned record scope the
-- assignee predicate is applied in SQL too, so an unassigned row never
-- leaves the database for that caller.
SELECT contact_id::text AS contact_id, display_name, email, assigned_subject_id
FROM wslab_customer_service.contacts
WHERE tenant_id = sqlc.arg(tenant_id)::uuid
  AND contact_id = sqlc.arg(contact_id)::uuid
  AND (sqlc.narg(assigned_subject_id)::text IS NULL OR assigned_subject_id = sqlc.narg(assigned_subject_id)::text);
