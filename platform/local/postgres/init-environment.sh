#!/bin/sh
# PostgreSQL first-initialization hook (runs only on an empty data volume).
# Creates the environment's application database, the migration owner and the
# least-privileged runtime principal, and marks the database as created for
# exactly this environment. Passwords are read inside psql from secret files
# and never appear in argv, environment variables or logs.
set -eu
: "${WSLAB_ENV_ID:?}" "${WSLAB_DB_NAME:?}" "${WSLAB_DB_MIGRATOR_USER:?}" "${WSLAB_DB_RUNTIME_USER:?}"

psql -v ON_ERROR_STOP=1 --no-psqlrc --username "$POSTGRES_USER" --dbname postgres \
  -v db="$WSLAB_DB_NAME" -v mig_user="$WSLAB_DB_MIGRATOR_USER" -v rt_user="$WSLAB_DB_RUNTIME_USER" \
  -v marker="wslab:environment=$WSLAB_ENV_ID" <<'SQL'
\set mig_pw `cat /run/secrets/migrator_password`
\set rt_pw `cat /run/secrets/app_runtime_password`
CREATE ROLE :"mig_user" LOGIN PASSWORD :'mig_pw';
CREATE ROLE :"rt_user" LOGIN PASSWORD :'rt_pw';
CREATE DATABASE :"db" OWNER :"mig_user";
COMMENT ON DATABASE :"db" IS :'marker';
REVOKE ALL ON DATABASE :"db" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"db" TO :"rt_user";
\c :"db"
ALTER SCHEMA public OWNER TO :"mig_user";
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO :"rt_user";
SQL
echo "wslab: initialized database for environment $WSLAB_ENV_ID"
