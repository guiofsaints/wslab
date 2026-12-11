#!/bin/sh
# Temporal persistence/visibility schema job (admin-tools image, schema role).
# Sets up the schema on empty databases and applies pinned versioned updates;
# reruns are no-ops. The password is read from the secret file into the
# tool's environment variable, never argv.
set -eu
SQL_PASSWORD="$(cat /run/secrets/temporal_schema_password)"
export SQL_PLUGIN=postgres12 SQL_HOST=temporal-postgres SQL_PORT=5432 SQL_USER=temporal_schema SQL_PASSWORD
base=/etc/temporal/schema/postgresql/v12
for pair in temporal:temporal temporal_visibility:visibility; do
  db="${pair%%:*}" dir="${pair##*:}"
  if ! SQL_DATABASE="$db" temporal-sql-tool update-schema -d "$base/$dir/versioned" >/tmp/update.log 2>&1; then
    # Only an empty database (no schema_version table yet) is set up here.
    if grep -q 'schema_version' /tmp/update.log; then
      SQL_DATABASE="$db" temporal-sql-tool setup-schema -v 0.0 >/tmp/setup.log 2>&1 || { tail -5 /tmp/setup.log >&2; exit 1; }
      SQL_DATABASE="$db" temporal-sql-tool update-schema -d "$base/$dir/versioned" >/tmp/update.log 2>&1 || { tail -5 /tmp/update.log >&2; exit 1; }
      echo "wslab: workflow schema of $db set up from empty"
    else
      echo "wslab: schema update of $db failed" >&2
      tail -5 /tmp/update.log >&2
      exit 1
    fi
  fi
  echo "wslab: workflow schema of $db is current"
done
