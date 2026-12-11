#!/bin/sh
# Guarded, idempotent provisioning of the environment-owned Temporal
# persistence server (WSLAB-P04). Runs inside the temporal-postgres
# container as its local superuser on EVERY `make up`. It creates, when
# absent, a schema role (owner of the persistence and visibility databases,
# used only by the schema job) and a runtime role (DML only, used by the
# engine), marks both databases with the environment identity and refuses a
# server marked for another environment. It never drops, recreates, wipes or
# rotates anything. Passwords are read inside psql from secret files and
# never appear in argv, environment variables or logs.
set -eu
: "${WSLAB_ENV_ID:?}"
SCHEMA_ROLE=temporal_schema
RUNTIME_ROLE=temporal_runtime
MARKER="wslab:workflow-environment=$WSLAB_ENV_ID"

psql_su() { psql -v ON_ERROR_STOP=1 --no-psqlrc -q --username postgres "$@"; }

psql_su --dbname postgres -v schema_role="$SCHEMA_ROLE" -v runtime_role="$RUNTIME_ROLE" -v marker="$MARKER" <<'SQL'
\set schema_pw `cat /run/secrets/temporal_schema_password`
\set runtime_pw `cat /run/secrets/temporal_runtime_password`
SELECT NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'schema_role') AS create_schema_role \gset
\if :create_schema_role
  CREATE ROLE :"schema_role" LOGIN PASSWORD :'schema_pw' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
  \echo wslab: created workflow schema role
\endif
SELECT NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'runtime_role') AS create_runtime_role \gset
\if :create_runtime_role
  CREATE ROLE :"runtime_role" LOGIN PASSWORD :'runtime_pw' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
  \echo wslab: created workflow runtime role
\endif
SELECT bool_or(rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls) AS privileged
FROM pg_roles WHERE rolname IN (:'schema_role', :'runtime_role') \gset
\if :privileged
  \echo wslab: a workflow role holds cluster-wide privileges; refusing
  SELECT 1/0;
\endif
SELECT NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'temporal') AS create_db \gset
\if :create_db
  CREATE DATABASE temporal OWNER :"schema_role";
  COMMENT ON DATABASE temporal IS :'marker';
  \echo wslab: created workflow persistence database
\endif
SELECT NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'temporal_visibility') AS create_vis \gset
\if :create_vis
  CREATE DATABASE temporal_visibility OWNER :"schema_role";
  COMMENT ON DATABASE temporal_visibility IS :'marker';
  \echo wslab: created workflow visibility database
\endif
SELECT count(*) = 2 AS owned FROM pg_database d
WHERE d.datname IN ('temporal', 'temporal_visibility')
  AND coalesce(shobj_description(d.oid, 'pg_database'), '') = :'marker' AND pg_get_userbyid(d.datdba) = :'schema_role' \gset
\if :owned
\else
  \echo wslab: workflow databases exist but are not owned/marked for this environment; refusing
  SELECT 1/0;
\endif
REVOKE ALL ON DATABASE temporal, temporal_visibility FROM PUBLIC;
GRANT CONNECT ON DATABASE temporal, temporal_visibility TO :"runtime_role";
SQL

for db in temporal temporal_visibility; do
  psql_su --dbname "$db" -v schema_role="$SCHEMA_ROLE" -v runtime_role="$RUNTIME_ROLE" <<'SQL'
ALTER SCHEMA public OWNER TO :"schema_role";
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO :"runtime_role";
-- The engine reads and writes rows; only the schema job changes the schema.
ALTER DEFAULT PRIVILEGES FOR ROLE :"schema_role" IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO :"runtime_role";
ALTER DEFAULT PRIVILEGES FOR ROLE :"schema_role" IN SCHEMA public GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO :"runtime_role";
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO :"runtime_role";
GRANT USAGE, SELECT, UPDATE ON ALL SEQUENCES IN SCHEMA public TO :"runtime_role";
SELECT has_schema_privilege(:'runtime_role', 'public', 'CREATE') AS can_create \gset
\if :can_create
  \echo wslab: workflow runtime role can change the schema; refusing
  SELECT 1/0;
\endif
SQL
done
echo "wslab: workflow storage verified for environment $WSLAB_ENV_ID (schema role $SCHEMA_ROLE, runtime role $RUNTIME_ROLE)"
