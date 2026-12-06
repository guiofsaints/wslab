#!/usr/bin/env bash
# C11 (RDV2-WS-P02-A): first retained-storage P01 -> P02 upgrade on a
# RECONSTRUCTED fixture. The local-closeout storage is created here by the P01
# release (304864c) and then upgraded in place by the corrected P02 source.
# Nothing is deleted: the volume and private files stay for owner-approved
# cleanup. Secret values are read only by the redaction scan and never printed.
set -uo pipefail
P01=/home/user/rdv2-p01-baseline
P02=/home/user/rdv2-lab
ENV_ID=local-closeout
OUT_REL=artifacts/evidence/v0.1.0/RDV2-WS-P02-A/runtime/local-closeout-upgrade
OUT="$P02/$OUT_REL"
PRIV="$P02/artifacts/private"
SCRATCH="$(mktemp -d /tmp/rdv2-p02a-c11-XXXXXX)"
mkdir -p "$OUT"
# C11_RERUN_COMPARE=1 reruns only the read-only comparison and redaction
# steps over the retained transcripts (no runtime action).
[[ "${C11_RERUN_COMPARE:-}" == 1 ]] || printf 'step\tsource_tree\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"

# step <id> <tree> <cmd...>: run in the named source tree, keep a transcript.
step() {
  local id="$1" tree="$2"; shift 2
  local log="$OUT/$id.log" start rc
  start=$(date +%s)
  {
    echo "### $(date -u +%FT%TZ) step $id in $tree"
    echo "### source: $(git -C "$tree" rev-parse HEAD) dirty-tracked-outside-evidence: $(git -C "$tree" status --porcelain -- ':!artifacts/evidence' | wc -l)"
    echo "\$ $*"
  } >"$log"
  (cd "$tree" && "$@") >>"$log" 2>&1
  rc=$?
  echo "### exit=$rc" >>"$log"
  printf '%s\t%s\t%s\t%s\t%s\n' "$id" "$(basename "$tree")" "$*" "$rc" "$(( $(date +%s) - start ))" >>"$OUT/commands.tsv"
  printf '%-28s exit=%s\n' "$id" "$rc"
  return 0
}

dc() { ENV="$ENV_ID" ./ops/rdv2.sh compose "$@"; }

# State that must survive the upgrade. Only non-secret identity is printed.
snapshot() {
  dc exec -T postgres psql -U postgres -d rdv2_app --no-psqlrc -P pager=off <<'SQL'
\echo '--- cluster identity (same value before and after = same retained storage)'
SELECT system_identifier FROM pg_control_system();
\echo '--- applied migrations'
SELECT version_id, is_applied FROM goose_db_version WHERE version_id > 0 ORDER BY id;
\echo '--- ownership record (immutable singleton)'
SELECT environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at
FROM rdv2_foundation.environment_ownership;
\echo '--- ownership record digest'
SELECT md5(o::text) AS ownership_md5 FROM rdv2_foundation.environment_ownership o;
\echo '--- application schemas and tables'
SELECT table_schema, table_name FROM information_schema.tables
WHERE table_schema NOT IN ('pg_catalog', 'information_schema') ORDER BY 1, 2;
\echo '--- databases and markers'
SELECT datname, pg_get_userbyid(datdba) AS owner, coalesce(shobj_description(oid, 'pg_database'), '') AS marker
FROM pg_database WHERE datname NOT LIKE 'template%' ORDER BY 1;
\echo '--- rdv2 and identity roles'
SELECT rolname, rolsuper, rolcreatedb, rolcreaterole, rolbypassrls FROM pg_roles
WHERE rolname LIKE 'rdv2%' OR rolname LIKE 'keycloak%' ORDER BY 1;
SQL
}

storage_identity() {
  echo "--- volume"
  docker volume inspect "rdv2-${ENV_ID}_pgdata" --format '{{.Name}} created {{.CreatedAt}}'
  echo "--- private files (name, inode, mtime epoch, size; never contents)"
  (cd "$PRIV/environments/$ENV_ID" && find . -type f ! -path './otel/*' -printf '%p %i %T@ %s\n' | sort)
  echo "--- instance record (non-secret)"
  cat "$PRIV/environments/$ENV_ID/instance.env"
}

p01_state() {
  echo "Fixture: RECONSTRUCTED. local-closeout storage created in this container by the P01 release"
  echo "(source 304864c), not storage that existed before P02. Kept for owner-approved cleanup."
  snapshot
  storage_identity
  echo "--- served identity"
  curl -sS --cacert "$PRIV/ca/rootCA.pem" https://127.0.0.1:8443/version | jq -c .
}

p02_state() {
  snapshot
  storage_identity
  echo "--- served identity"
  curl -sS --cacert "$PRIV/ca/rootCA.pem" https://127.0.0.1:8443/version | jq -c .
}

compare() {
  local bad=0
  extract() { sed -n "/--- $2/,/^--- /p" "$1" | sed '1d;$d'; }
  for section in 'cluster identity' 'ownership record (immutable' 'ownership record digest' 'volume' 'instance record'; do
    if diff <(extract "$OUT/03-p01-state.log" "$section") <(extract "$OUT/08-p02-state.log" "$section") >/dev/null; then
      echo "unchanged: $section"
    else
      echo "CHANGED: $section"; diff <(extract "$OUT/03-p01-state.log" "$section") <(extract "$OUT/08-p02-state.log" "$section"); bad=1
    fi
  done
  echo "--- P01 secret files: same inode and mtime after the upgrade (never rotated)"
  local f
  for f in postgres_superuser_password migrator_password app_runtime_password; do
    local a b
    a="$(grep "^\./secrets/$f " "$OUT/03-p01-state.log")"; b="$(grep "^\./secrets/$f " "$OUT/08-p02-state.log")"
    if [[ -n "$a" && "$a" == "$b" ]]; then echo "unchanged: secrets/$f"; else echo "CHANGED or missing: secrets/$f"; bad=1; fi
  done
  echo "--- migrations: P01 holds v1 only; P02 holds v1 and v2"
  extract "$OUT/03-p01-state.log" 'applied migrations' | awk '/^ +[0-9]/'
  extract "$OUT/08-p02-state.log" 'applied migrations' | awk '/^ +[0-9]/'
  grep -q 'created identity role' "$OUT/06-p02-first-up.log" && echo "first up created the identity role" || { echo "FAIL: identity role not created on first up"; bad=1; }
  grep -q 'created identity database' "$OUT/06-p02-first-up.log" && echo "first up created the identity database" || { echo "FAIL: identity database not created on first up"; bad=1; }
  grep -E '"msg":"migration complete"' "$OUT/02-p01-up.log" | grep -qE '"applied":\[1\].*"version":1.*"ownership_initialized":true' && echo "P01 up applied 00001 and initialized ownership" || { echo "FAIL: P01 up did not apply 00001 with ownership"; bad=1; }
  grep -E '"msg":"migration complete"' "$OUT/06-p02-first-up.log" | grep -qE '"applied":\[2\].*"version":2.*"ownership_initialized":false' && echo "first P02 up applied only 00002 and kept the existing ownership" || { echo "FAIL: first P02 up did not apply exactly 00002 over existing ownership"; bad=1; }
  if grep -qE 'created identity (role|database)' "$OUT/09-p02-rerun-up.log"; then echo "FAIL: rerun created identity storage"; bad=1; else echo "rerun: no identity role or database created"; fi
  grep -E '"msg":"migration complete"' "$OUT/09-p02-rerun-up.log" | grep -qE '"applied":\[\].*"version":2' && echo "rerun: no migration applied, version 2" || { echo "FAIL: rerun migration not a no-op"; bad=1; }
  grep -q 'database: 0 rows created' "$OUT/10-p02-rerun-seed.log" && echo "rerun seed: 0 rows created" || { echo "FAIL: rerun seed created rows"; bad=1; }
  if grep -qE 'created (realm|user|client)' "$OUT/10-p02-rerun-seed.log"; then echo "FAIL: rerun seed created identity objects"; bad=1; else echo "rerun seed: no realm, client or user created"; fi
  return "$bad"
}

redaction() {
  local bad=0 src n
  cat "$PRIV/environments/$ENV_ID/identity-fixtures/"* "$PRIV/environments/$ENV_ID/secrets/"* >"$SCRATCH/secrets"
  printf '%s\n' '@tenant-a.rdv2.test' '@tenant-b.rdv2.test' 'code_verifier=' 'client_secret=' >"$SCRATCH/literals"
  for src in "$OUT"/*.log; do
    [[ "$(basename "$src")" == 13-redaction* ]] && continue
    n=$(( $(grep -cE 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}' "$src") + $(grep -cFf "$SCRATCH/secrets" "$src") + $(grep -cFf "$SCRATCH/literals" "$src") ))
    printf '%-40s sensitive-marker lines: %s\n' "$(basename "$src")" "$n"
    ((n == 0)) || bad=1
  done
  return "$bad"
}

source /tmp/env.sh
if [[ "${C11_RERUN_COMPARE:-}" == 1 ]]; then
  step 12-compare-rerun "$P02" compare
  step 13-redaction-rerun "$P02" redaction
  rm -f "$SCRATCH/secrets" "$SCRATCH/literals"; rmdir "$SCRATCH"
  exit 0
fi
step 00-fixture-identity "$P02" bash -c "echo 'RECONSTRUCTED fixture for C11'; git -C $P01 log -1 --format='P01 tree: %H %s'; git -C $P02 log -1 --format='P02 tree: %H %s'; echo '--- local-closeout storage before the fixture:'; docker volume ls --format '{{.Name}}' | grep -x 'rdv2-${ENV_ID}_pgdata' || echo 'volume rdv2-${ENV_ID}_pgdata: absent'; ls $PRIV/environments/"
step 01-p01-build "$P01" bash -c 'make build && cat artifacts/private/build/build.env'
step 02-p01-up "$P01" make up ENV="$ENV_ID"
step 03-p01-state "$P01" p01_state
step 04-p01-down "$P01" make down ENV="$ENV_ID"
step 05-p02-build "$P02" bash -c 'make build && cat artifacts/private/build/build.env'
step 06-p02-first-up "$P02" make up ENV="$ENV_ID"
step 07-p02-first-seed "$P02" make seed ENV="$ENV_ID"
step 08-p02-state "$P02" p02_state
step 09-p02-rerun-up "$P02" make up ENV="$ENV_ID"
step 10-p02-rerun-seed "$P02" make seed ENV="$ENV_ID"
step 11-p02-smoke "$P02" make smoke ENV="$ENV_ID"
step 12-compare "$P02" compare
step 13-redaction "$P02" redaction
step 14-p02-down "$P02" make down ENV="$ENV_ID"
rm -f "$SCRATCH/secrets" "$SCRATCH/literals"; rmdir "$SCRATCH"
echo "done: $OUT_REL"
