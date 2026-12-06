#!/bin/sh
# Guarded, idempotent provisioning of Keycloak's own database and role on the
# selected environment's PostgreSQL server (RDV2-WS-P02). Runs inside the
# postgres container as the local superuser on EVERY `make up`, so it also
# upgrades storage created before P02 (the init hook only runs on an empty
# volume). It never drops, recreates or wipes anything and never rotates the
# password of an existing role. The password is read inside psql from the
# secret file and never appears in argv, environment variables or logs.
set -eu
: "${RDV2_ENV_ID:?}" "${RDV2_DB_NAME:?}" "${RDV2_IDENTITY_DB_NAME:?}" "${RDV2_IDENTITY_DB_USER:?}"
: "${RDV2_DB_MIGRATOR_USER:?}" "${RDV2_DB_RUNTIME_USER:?}"

psql_su() { psql -v ON_ERROR_STOP=1 --no-psqlrc -q --username postgres "$@"; }

# 1. Positive target verification: this server must hold the application
#    database created for exactly this environment.
marker="$(psql_su --dbname postgres -At -v db="$RDV2_DB_NAME" <<'SQL'
SELECT coalesce(shobj_description(oid, 'pg_database'), '') FROM pg_database WHERE datname = :'db';
SQL
)"
if [ "$marker" != "rdv2:environment=$RDV2_ENV_ID" ]; then
  echo "rdv2: refusing identity provisioning: server does not hold the database of environment $RDV2_ENV_ID" >&2
  exit 1
fi

# 2. Role and database: create when absent, verify when present.
psql_su --dbname postgres -v kc_user="$RDV2_IDENTITY_DB_USER" -v kc_db="$RDV2_IDENTITY_DB_NAME" \
  -v app_db="$RDV2_DB_NAME" -v marker="rdv2:identity-environment=$RDV2_ENV_ID" <<'SQL'
\set kc_pw `cat /run/secrets/keycloak_db_password`
SELECT NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'kc_user') AS create_role \gset
\if :create_role
  CREATE ROLE :"kc_user" LOGIN PASSWORD :'kc_pw' NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
  \echo rdv2: created identity role
\endif
SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls AS privileged
FROM pg_roles WHERE rolname = :'kc_user' \gset
\if :privileged
  \echo rdv2: identity role holds cluster-wide privileges; refusing
  SELECT 1/0;
\endif
SELECT NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'kc_db') AS create_db \gset
\if :create_db
  CREATE DATABASE :"kc_db" OWNER :"kc_user";
  COMMENT ON DATABASE :"kc_db" IS :'marker';
  \echo rdv2: created identity database
\endif
SELECT coalesce(shobj_description(d.oid, 'pg_database'), '') = :'marker' AND pg_get_userbyid(d.datdba) = :'kc_user' AS owned
FROM pg_database d WHERE d.datname = :'kc_db' \gset
\if :owned
\else
  \echo rdv2: identity database exists but is not owned/marked for this environment; refusing
  SELECT 1/0;
\endif
REVOKE ALL ON DATABASE :"kc_db" FROM PUBLIC;
-- The identity principal never reaches application data.
REVOKE ALL ON DATABASE :"app_db" FROM :"kc_user";
SQL

# 3. Inside the identity database: Keycloak owns its schema; nobody else.
psql_su --dbname "$RDV2_IDENTITY_DB_NAME" -v kc_user="$RDV2_IDENTITY_DB_USER" <<'SQL'
ALTER SCHEMA public OWNER TO :"kc_user";
REVOKE ALL ON SCHEMA public FROM PUBLIC;
SQL

# 4. Verify separation: application principals cannot connect to the
#    identity database and the identity principal cannot connect to the
#    application database.
psql_su --dbname postgres -At -v kc_user="$RDV2_IDENTITY_DB_USER" -v kc_db="$RDV2_IDENTITY_DB_NAME" \
  -v app_db="$RDV2_DB_NAME" -v mig="$RDV2_DB_MIGRATOR_USER" -v rt="$RDV2_DB_RUNTIME_USER" <<'SQL'
SELECT has_database_privilege(:'rt', :'kc_db', 'CONNECT') OR has_database_privilege(:'mig', :'kc_db', 'CONNECT')
    OR has_database_privilege(:'kc_user', :'app_db', 'CONNECT') AS crossed \gset
\if :crossed
  \echo rdv2: identity and application database access is not separated; refusing
  SELECT 1/0;
\endif
SQL
echo "rdv2: identity storage verified for environment $RDV2_ENV_ID ($RDV2_IDENTITY_DB_NAME owned by $RDV2_IDENTITY_DB_USER)"
