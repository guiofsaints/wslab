# shellcheck shell=bash
# Coordinated local logical backup and isolated restore check
# (WSLAB-P06 §7.2-7.3). Sourced by ops/wslab.sh; uses its helpers
# (prepare_runtime, compose, ctl, log, die).
#
#   make backup ENV=<id>                 coordinated backup of the environment
#   make restore-check BACKUP=<dir>      verified restore into isolated targets
#
# Backup: a durable maintenance record (lifecycle ledger) fences lifecycle
# update/teardown/expiry for the environment and stores the prior service
# states. The entry is stopped first (no new commands), the outbox drains
# within a bound, then every writer stops: web, api, dispatcher, worker,
# Keycloak and the Temporal server (all its components run in the one
# `temporal` container). Both PostgreSQL servers stay up; quiescence is
# verified through pg_stat_activity before any dump. A recovery path (trap,
# and the next `make backup` after a process death) restores the recorded
# prior states in dependency order, verifies readiness and only then ends
# the maintenance record. The manifest (MANIFEST.json + COMPLETE) is
# written only after every dump succeeded.

BACKUP_WRITERS=(entry web api dispatcher worker keycloak temporal) # stop order
BACKUP_START_ORDER=(temporal keycloak api web worker dispatcher entry)
BACKUP_ROOT="$PRIVATE/backups"

bk_q() { compose exec -T "$1" psql -U postgres -v ON_ERROR_STOP=1 -X -At -d "$2" -c "$3"; }

# bk_prior: JSON object service -> running|stopped for the writer services.
bk_prior() {
  local running s
  running=" $(compose ps --status running --services | tr '\n' ' ') "
  for s in "${BACKUP_WRITERS[@]}"; do
    if [[ "$running" == *" $s "* ]]; then printf '%s running\n' "$s"; else printf '%s stopped\n' "$s"; fi
  done | jq -R -s 'split("\n") | map(select(length > 0) | split(" ") | {(.[0]): .[1]}) | add'
}

# bk_recover <maintenance-json>: restore the recorded prior states in
# dependency order, verify readiness, end the maintenance record. A service
# that was stopped before the backup is never started.
bk_recover() {
  local m="$1" s state up=()
  for s in "${BACKUP_START_ORDER[@]}"; do
    state="$(jq -r --arg s "$s" '.priorServiceStates[$s] // "stopped"' <<<"$m")"
    [[ "$state" == running ]] && up+=("$s")
  done
  log "recovery of backup $(jq -r .backupId <<<"$m") (phase $(jq -r .phase <<<"$m")): starting ${up[*]:-nothing}"
  ctl lifecycle maintenance -id "$ENV_ID" note "recovery started: ${up[*]:-nothing}" || return 1
  for s in "${up[@]}"; do
    compose start "$s" >/dev/null || { ctl lifecycle maintenance -id "$ENV_ID" note "recovery failed starting $s"; return 1; }
    bk_wait_healthy "$s" || { ctl lifecycle maintenance -id "$ENV_ID" note "recovery: $s not healthy"; return 1; }
  done
  if [[ " ${up[*]} " == *" entry "* && "$(access_target)" == "$ENV_ID "* ]]; then wait_edge_ready 120 || return 1; fi
  ctl lifecycle maintenance -id "$ENV_ID" note "recovery complete: prior service state restored" &&
    ctl lifecycle maintenance -id "$ENV_ID" end
}

bk_wait_healthy() {
  local deadline=$((SECONDS + 240)) id h
  id="$(compose ps -q "$1")"
  while ((SECONDS < deadline)); do
    h="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$id" 2>/dev/null)"
    [[ "$h" == healthy || "$h" == running ]] && return 0
    sleep 2
  done
  return 1
}

# bk_quiet: no client session other than this check on either server.
bk_quiet() {
  local n
  n="$(bk_q postgres postgres "select count(*) from pg_stat_activity where backend_type = 'client backend' and pid <> pg_backend_pid()")" || return 1
  [[ "$n" == 0 ]] || { log "postgres still has $n client sessions"; return 1; }
  n="$(bk_q temporal-postgres postgres "select count(*) from pg_stat_activity where backend_type = 'client backend' and pid <> pg_backend_pid()")" || return 1
  [[ "$n" == 0 ]] || { log "temporal-postgres still has $n client sessions"; return 1; }
}

# rec_expect <query-fn> <app-db> <identity-db> <env-id> <namespace>:
# representative records at the consistency boundary, printed one per line;
# the backup records them and the restore check asserts them again.
rec_expect() {
  local qf="$1" app="$2" idb="$3" env="$4" ns="$5"
  printf 'ownership %s\n' "$($qf postgres "$app" "select environment_id || ' ' || repository_key from wslab_foundation.environment_ownership")"
  printf 'goose %s\n' "$($qf postgres "$app" "select max(version_id) from public.goose_db_version where is_applied")"
  printf 'schemas %s\n' "$($qf postgres "$app" "select string_agg(nspname, ',' order by nspname) from pg_namespace where nspname like 'wslab_%' or nspname = 'integration'")"
  printf 'grants %s\n' "$($qf postgres "$app" "select grantee || ':' || count(*) from information_schema.role_table_grants where grantee like 'wslab_%' group by grantee order by grantee" | paste -sd,)"
  printf 'counts %s\n' "$($qf postgres "$app" "select (select count(*) from wslab_customer_service.executions) || ' ' || (select count(*) from wslab_customer_service.decisions) || ' ' || (select count(*) from wslab_customer_service.usage_events) || ' ' || (select count(*) from wslab_customer_service.execution_events)")"
  printf 'execution %s\n' "$($qf postgres "$app" "select execution_id || ' ' || state || ' ' || workflow_id from wslab_customer_service.executions where state = 'succeeded' order by updated_at desc, execution_id limit 1")"
  printf 'realm %s\n' "$($qf postgres "$idb" "select name from realm where name = 'wslab-$env'")"
  printf 'temporal-namespace %s\n' "$($qf temporal-postgres temporal "select name from namespaces where name = '$ns'")"
}
bk_expect() { rec_expect bk_q "$BK_APPDB" "$BK_IDDB" "$ENV_ID" "$(bk_ns)"; }
bk_ns() { sed -n 's/^WSLAB_WORKFLOW_NAMESPACE=//p' <<<"$RUNTIME_ENV"; }
rc_qs() { case "$1" in postgres) rc_q "$RC_PG" "$2" "$3" ;; temporal-postgres) rc_q "$RC_TPG" "$2" "$3" ;; esac; }
rc_expect() { rec_expect rc_qs "$(jq -r .appDatabase "$1")" "$(jq -r .identityDatabase "$1")" "$(jq -r .environmentId "$1")" "$(jq -r .workflowNamespace "$1")"; }

cmd_backup() {
  prepare_runtime
  BK_APPDB="$(sed -n 's/^WSLAB_DB_NAME=//p' <<<"$RUNTIME_ENV")" BK_IDDB="$(sed -n 's/^WSLAB_IDENTITY_DB_NAME=//p' <<<"$RUNTIME_ENV")"
  [[ -n "$BK_APPDB" && -n "$BK_IDDB" && -n "$(bk_ns)" ]] || die "the environment record names no databases or namespace"
  local m
  m="$(ctl lifecycle maintenance -id "$ENV_ID" get)" || die "cannot read the maintenance record of $ENV_ID"
  if [[ "$m" != "{}" ]]; then
    log "$ENV_ID holds an unfinished backup record: recovering its source state first"
    bk_recover "$m" || die "recovery of $ENV_ID failed; the maintenance record is kept (make backup ENV=$ENV_ID retries it)"
    local part="$BACKUP_ROOT/$ENV_ID/$(jq -r .backupId <<<"$m").partial"
    [[ -d "$part" ]] && mv "$part" "${part%.partial}.failed" && log "incomplete backup kept as ${part%.partial}.failed (no manifest)"
    die "recovered $ENV_ID from the interrupted backup $(jq -r .backupId <<<"$m"); run make backup again for a new backup"
  fi
  [[ -n "$(compose ps --status running -q postgres)" && -n "$(compose ps --status running -q temporal-postgres)" ]] ||
    die "both database servers of $ENV_ID must be running for a backup"
  local id dir prior
  umask 077 # dumps, manifests and records are private
  id="bk-$(date -u +%Y%m%dT%H%M%SZ)"
  dir="$BACKUP_ROOT/$ENV_ID/$id"
  (umask 077; mkdir -p "$dir.partial") || die "cannot create $dir.partial"
  prior="$dir.partial/prior-states.json"
  bk_prior >"$prior" || die "cannot record the prior service states"
  ctl lifecycle maintenance -id "$ENV_ID" begin "$id" "$prior" || die "maintenance not acquired; nothing was stopped"
  # From here every exit restores the prior state (process death is
  # recovered by the next invocation from the durable record).
  trap 'bk_finally $?' EXIT
  trap 'exit 130' INT TERM
  BK_DIR="$dir" BK_ID="$id"
  log "backup $id of $ENV_ID: fencing (entry stopped), draining, stopping writers"
  compose stop entry >/dev/null
  local deadline=$((SECONDS + 120)) open
  while ((SECONDS < deadline)); do
    open="$(bk_q postgres "$BK_APPDB" "select count(*) from integration.outbox where status in ('pending','inflight')")" || exit 1
    [[ "$open" == 0 ]] && break
    sleep 2
  done
  [[ "$open" == 0 ]] || { log "outbox still has $open open deliveries after the drain bound"; exit 1; }
  ctl lifecycle maintenance -id "$ENV_ID" note "drained: outbox open 0; waiting executions: $(bk_q postgres "$BK_APPDB" "select coalesce(string_agg(state || '=' || n, ','), 'none') from (select state, count(*) n from wslab_customer_service.executions where state not in ('succeeded','rejected','expired','failed') group by state) s")" || exit 1
  compose stop web api dispatcher worker keycloak temporal >/dev/null || exit 1
  bk_quiet || exit 1
  ctl lifecycle maintenance -id "$ENV_ID" phase quiesced || exit 1
  [[ "${WSLAB_BACKUP_TEST_CRASH:-}" == after-quiesce && "${WSLAB_LIFECYCLE_TEST:-}" == 1 ]] && { log "test: simulated process death after quiescence"; kill -9 $$; }
  bk_expect >"$dir.partial/expected.txt" || exit 1
  awk '$1 == "execution" && NF == 4 {ok=1} END {exit !ok}' "$dir.partial/expected.txt" || { log "no succeeded execution to verify after a restore"; exit 1; }
  local db srv file start
  start="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  for db in "postgres $BK_APPDB" "postgres $BK_IDDB" "temporal-postgres temporal" "temporal-postgres temporal_visibility"; do
    srv="${db%% *}" db="${db#* }" file="$dir.partial/$srv--$db.dump"
    [[ "${WSLAB_BACKUP_TEST_FAIL_DUMP:-}" == "$db" && "${WSLAB_LIFECYCLE_TEST:-}" == 1 ]] && db="wslab_missing_test_database"
    compose exec -T "$srv" pg_dump -U postgres -Fc -d "$db" >"$file" 2>"$file.stderr" || { log "dump of $srv/$db failed: $(head -c 300 "$file.stderr")"; exit 1; }
    [[ -s "$file" ]] || { log "dump of $srv/$db is empty"; exit 1; }
  done
  for srv in postgres temporal-postgres; do
    compose exec -T "$srv" pg_dumpall -U postgres --roles-only --no-role-passwords >"$dir.partial/$srv--roles.sql" 2>"$dir.partial/$srv--roles.stderr" ||
      { log "role dump of $srv failed"; exit 1; }
  done
  bk_manifest "$dir.partial" "$id" "$start" || exit 1
  mv "$dir.partial" "$dir" && : >"$dir/COMPLETE" && chmod 0400 "$dir/COMPLETE"
  ctl lifecycle maintenance -id "$ENV_ID" phase dumped || exit 1
  log "backup $id complete: $dir"
}

bk_manifest() {
  local d="$1" f
  {
    jq -n --arg id "$2" --arg env "$ENV_ID" --arg kind "$ENV_KIND" --arg rel "$WSLAB_RELEASE_ID" --arg rev "${WSLAB_SOURCE_REVISION:-}" \
      --arg start "$3" --arg end "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      --arg pg "$(bk_q postgres postgres 'show server_version')" --arg tpg "$(bk_q temporal-postgres postgres 'show server_version')" \
      --arg pgd "$(compose exec -T postgres pg_dump --version)" --arg tpgd "$(compose exec -T temporal-postgres pg_dump --version)" \
      --arg app "$BK_APPDB" --arg idb "$BK_IDDB" --arg ns "$(bk_ns)" \
      '{schema: "wslab.backup/v1", backupId: $id, environmentId: $env, kind: $kind, releaseId: $rel, sourceRevision: $rev,
        appDatabase: $app, identityDatabase: $idb, workflowNamespace: $ns,
        started: $start, finished: $end, consistency: "writers stopped (entry, web, api, dispatcher, worker, keycloak, temporal); pg_stat_activity empty",
        servers: {postgres: {version: $pg, tool: $pgd}, "temporal-postgres": {version: $tpg, tool: $tpgd}}}'
    for f in "$d"/*.dump "$d"/*.sql "$d"/expected.txt "$d"/prior-states.json; do
      jq -n --arg n "${f##*/}" --arg s "$(sha256sum "$f" | cut -d' ' -f1)" --argjson b "$(stat -c %s "$f")" '{name: $n, sha256: $s, bytes: $b}'
    done | jq -s '{files: .}'
    for f in "$d"/*.stderr; do jq -n --arg n "${f##*/}" --rawfile w "$f" '{($n): $w}'; done | jq -s '{warnings: (add // {})}'
  } | jq -s add >"$d/MANIFEST.json"
}

# bk_finally <status>: the mandatory recovery path of a backup run.
bk_finally() {
  local rc="$1" m
  trap - EXIT
  m="$(ctl lifecycle maintenance -id "$ENV_ID" get)" || { log "cannot read the maintenance record; recovery left to make backup ENV=$ENV_ID"; exit 1; }
  if [[ "$m" != "{}" ]]; then
    if bk_recover "$m"; then
      log "source state restored; maintenance released"
    else
      log "RECOVERY FAILED: the maintenance record of $ENV_ID is kept; make backup ENV=$ENV_ID retries it"; rc=1
    fi
  fi
  if ((rc != 0)) && [[ -d "${BK_DIR:-}.partial" ]]; then
    mv "$BK_DIR.partial" "$BK_DIR.failed" && log "incomplete backup kept as $BK_DIR.failed (no manifest)"
  fi
  exit "$rc"
}

# ---------------------------------------------------------------- restore check

# Restore targets are tmpfs-bounded (2 GiB): no volume of any kind, also
# not the images' anonymous VOLUME paths (PostgreSQL 18 declares
# /var/lib/postgresql, 16 /var/lib/postgresql/data).
# Pinned images of the environment's own services (compose.yaml).
rc_image() { sed -n "/^  $1:\$/,/^  [a-z]/{s/^    image: //p}" "$ROOT/$COMPOSE_FILE" | head -1; }

# rc_verify_backup <dir>: a completed backup: COMPLETE marker, parseable
# manifest, every listed file present, non-empty and matching its checksum.
rc_verify_backup() {
  local b="$1" n s
  [[ -d "$b" && ! -L "$b" ]] || { log "backup $b is not a directory"; return 1; }
  [[ -e "$b/COMPLETE" ]] || { log "backup $b has no COMPLETE marker (incomplete or failed backup)"; return 1; }
  jq -e '.schema == "wslab.backup/v1" and (.files | length) >= 7' "$b/MANIFEST.json" >/dev/null 2>&1 || { log "backup $b has no valid manifest"; return 1; }
  while read -r n s; do
    [[ "$n" =~ ^[a-z0-9_.-]+$ && -f "$b/$n" && ! -L "$b/$n" && -s "$b/$n" ]] || { log "backup file $n is missing or empty"; return 1; }
    [[ "$(sha256sum "$b/$n" | cut -d' ' -f1)" == "$s" ]] || { log "backup file $n does not match its manifest checksum"; return 1; }
  done < <(jq -r '.files[] | .name + " " + .sha256' "$b/MANIFEST.json")
  for n in "postgres--$(jq -r .appDatabase "$b/MANIFEST.json").dump" "postgres--$(jq -r .identityDatabase "$b/MANIFEST.json").dump" \
    temporal-postgres--temporal.dump temporal-postgres--temporal_visibility.dump postgres--roles.sql temporal-postgres--roles.sql expected.txt; do
    jq -e --arg n "$n" 'any(.files[]; .name == $n)' "$b/MANIFEST.json" >/dev/null || { log "backup manifest lacks $n"; return 1; }
  done
}

# rc_register <kind> <name>: records a restore-owned resource before it is
# created; disposal removes only registered resources carrying the label.
rc_register() { printf '%s %s\n' "$1" "$2" >>"$RC_DIR/resources.txt"; }

rc_dispose() {
  local kind name
  [[ -s "$RC_DIR/resources.txt" ]] || return 0
  {
    echo "# disposal $(date -u +%Y-%m-%dT%H:%M:%SZ) of restore $RC_ID"
    tac "$RC_DIR/resources.txt" | while read -r kind name; do
      case "$kind" in
        container)
          [[ "$(docker inspect -f '{{index .Config.Labels "dev.wslab.restore"}}' "$name" 2>/dev/null)" == "$RC_ID" ]] || { echo "skip $kind $name (absent or not owned)"; continue; }
          docker logs --tail 300 "$name" >"$RC_DIR/$name.log" 2>&1 # private diagnostics, kept with the record
          docker rm -f -v "$name" >/dev/null && echo "removed $kind $name" ;;
        network)
          [[ "$(docker network inspect -f '{{index .Labels "dev.wslab.restore"}}' "$name" 2>/dev/null)" == "$RC_ID" ]] || { echo "skip $kind $name (absent or not owned)"; continue; }
          docker network rm "$name" >/dev/null && echo "removed $kind $name" ;;
      esac
    done
    echo "residual: $(docker ps -aq --filter "label=dev.wslab.restore=$RC_ID" | wc -l) containers, $(docker network ls -q --filter "label=dev.wslab.restore=$RC_ID" | wc -l) networks"
  } | tee -a "$RC_DIR/disposal.txt"
}

rc_q() { docker exec -i "$1" psql -U postgres -v ON_ERROR_STOP=1 -X -At -d "$2" -c "$3"; }

cmd_restore_check() {
  umask 077
  local b="${BACKUP:?BACKUP=<completed backup directory> is required}"
  b="$(cd "$b" 2>/dev/null && pwd)" || die "BACKUP=$BACKUP does not exist"
  rc_verify_backup "$b" || die "refused: $b is not a verified complete backup"
  local m="$b/MANIFEST.json"
  RC_ID="${RESTORE_ID:-rst-$(date -u +%Y%m%d-%H%M%S)-$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')}"
  [[ "$RC_ID" =~ ^rst-[a-z0-9-]{4,40}$ ]] || die "invalid restore id $RC_ID"
  local net="wslab-restore-$RC_ID" pg="wslab-restore-$RC_ID-pg18" tpg="wslab-restore-$RC_ID-pg16" tsrv="wslab-restore-$RC_ID-temporal"
  # Never adopt: every name must be free.
  local x
  for x in "$pg" "$tpg" "$tsrv"; do [[ -z "$(docker ps -aq --filter "name=^$x\$")" ]] || die "refused: container $x already exists (not adopted)"; done
  [[ -z "$(docker network ls -q --filter "name=^$net\$")" ]] || die "refused: network $net already exists (not adopted)"
  RC_DIR="$PRIVATE/restores/$RC_ID"
  [[ ! -e "$RC_DIR" ]] || die "refused: $RC_DIR exists"
  (umask 077; mkdir -p "$RC_DIR") && : >"$RC_DIR/resources.txt"
  trap 'rc=$?; rc_dispose >/dev/null; exit $rc' EXIT
  local label=(--label "dev.wslab.restore=$RC_ID" --label "dev.wslab.restore.backup=$(jq -r .backupId "$m")")
  head -c 24 /dev/urandom | base64 | tr -d '/+=' >"$RC_DIR/pw" && chmod 0444 "$RC_DIR/pw"
  rc_register network "$net"; docker network create --internal "${label[@]}" "$net" >/dev/null || die "network"
  local img name alias
  for x in "$pg:$(rc_image postgres):restore-postgres" "$tpg:$(rc_image temporal-postgres):restore-temporal-postgres"; do
    name="${x%%:*}" alias="${x##*:}"
    img="${x#*:}"; img="${img%:*}" # the image reference itself contains ':
    rc_register container "$name"
    docker run -d --name "$name" "${label[@]}" --network "$net" --network-alias "$alias" \
      --tmpfs /var/lib/postgresql:size=2g --tmpfs /var/lib/postgresql/data:size=16m -e PGDATA=/var/lib/postgresql/restore \
      -e POSTGRES_PASSWORD_FILE=/run/restore/pw -v "$RC_DIR/pw:/run/restore/pw:ro" "$img" >/dev/null || die "start $name"
  done
  for x in "$pg" "$tpg"; do
    local deadline=$((SECONDS + 90))
    until docker exec "$x" pg_isready -U postgres -q 2>/dev/null && rc_q "$x" postgres 'select 1' >/dev/null 2>&1; do
      ((SECONDS < deadline)) || die "$x not ready"; sleep 2
    done
  done
  log "restore $RC_ID of $(jq -r .backupId "$m") ($(jq -r .environmentId "$m")): isolated targets ready"
  # Roles (no passwords in the backup), then each database with
  # --exit-on-error (pg_restore otherwise continues past errors).
  for x in "$pg:postgres" "$tpg:temporal-postgres"; do
    grep -vE '^(CREATE ROLE postgres;|ALTER ROLE postgres WITH )' "$b/${x#*:}--roles.sql" |
      docker exec -i "${x%%:*}" psql -U postgres -v ON_ERROR_STOP=1 -X -q -d postgres >/dev/null || die "role restore into ${x%%:*} failed"
  done
  local f c
  for f in "$b"/*.dump; do
    case "${f##*/}" in postgres--*) c="$pg" ;; temporal-postgres--*) c="$tpg" ;; *) die "unexpected archive $f" ;; esac
    docker exec -i "$c" pg_restore -U postgres --exit-on-error --create -d postgres <"$f" 2>"$RC_DIR/${f##*/}.restore-stderr" ||
      die "pg_restore of ${f##*/} failed: $(head -c 300 "$RC_DIR/${f##*/}.restore-stderr")"
  done
  # The restored data keeps its source identity: its ownership row must
  # name the environment the manifest claims (a foreign or relabelled
  # backup is refused, never remapped).
  local owner
  owner="$(rc_q "$pg" "$(jq -r .appDatabase "$m")" "select environment_id from wslab_foundation.environment_ownership")" || die "ownership row unreadable"
  [[ "$owner" == "$(jq -r .environmentId "$m")" ]] || die "refused: restored ownership names $owner, the manifest claims $(jq -r .environmentId "$m")"
  # SQL assertions before any engine starts.
  RC_PG="$pg" RC_TPG="$tpg" rc_expect "$m" >"$RC_DIR/observed.txt" || die "observed-record query failed"
  diff "$b/expected.txt" "$RC_DIR/observed.txt" >"$RC_DIR/expected-vs-observed.diff" ||
    die "restored records differ from the backup's recorded expectation (see $RC_DIR/expected-vs-observed.diff)"
  log "restored databases match the recorded expectation ($(wc -l <"$b/expected.txt") assertions)"
  rc_temporal "$m" "$net" "$tsrv" "$tpg" || die "restored Temporal history/visibility check failed"
  trap - EXIT
  rc_dispose
  jq -n --arg id "$RC_ID" --arg b "$(jq -r .backupId "$m")" --arg env "$(jq -r .environmentId "$m")" \
    '{schema: "wslab.restore-check/v1", restoreId: $id, backupId: $b, environmentId: $env, result: "verified"}' >"$RC_DIR/result.json"
  log "restore check $RC_ID verified; targets disposed (record $RC_DIR)"
}

# rc_temporal: the matching Temporal server on the restored persistence
# (target-only engine writes; no worker, dispatcher or source route), then
# read-only CLI queries for the known closed workflow: describe, history
# and visibility.
rc_temporal() {
  local m="$1" net="$2" tsrv="$3" tpg="$4" ns wid
  ns="$(jq -r .workflowNamespace "$m")"; wid="$(awk '$1 == "execution" {print $4}' "$(dirname "$m")/expected.txt")"
  [[ -n "$wid" && "$ns" == wslab-* ]] || { log "no known closed workflow recorded in the backup"; return 1; }
  rc_q "$tpg" postgres "alter role temporal_runtime password '$(cat "$RC_DIR/pw")'" >/dev/null || return 1
  echo "target-only engine write: temporal_runtime password set on the restored target" >>"$RC_DIR/notes.txt"
  rc_register container "$tsrv"
  docker run -d --name "$tsrv" --label "dev.wslab.restore=$RC_ID" --network "$net" --network-alias restore-temporal \
    -e DB=postgres12_pgx -e DB_PORT=5432 -e POSTGRES_SEEDS=restore-temporal-postgres -e POSTGRES_USER=temporal_runtime \
    -e POSTGRES_PWD="$(cat "$RC_DIR/pw")" -e DBNAME=temporal -e VISIBILITY_DBNAME=temporal_visibility -e BIND_ON_IP=0.0.0.0 \
    -e NUM_HISTORY_SHARDS=4 -e LOG_LEVEL=warn \
    -v "$ROOT/platform/local/temporal/dynamicconfig.yaml:/etc/temporal/config/dynamicconfig/docker.yaml:ro" \
    "$(rc_image temporal)" >/dev/null || return 1
  local cli=(docker run --rm --label "dev.wslab.restore=$RC_ID" --network "$net" -e TEMPORAL_ADDRESS=restore-temporal:7233 --entrypoint temporal "$(rc_image temporal-namespace)")
  local deadline=$((SECONDS + 120))
  until "${cli[@]}" operator cluster health >/dev/null 2>&1; do ((SECONDS < deadline)) || { log "restored Temporal not healthy"; return 1; }; sleep 3; done
  "${cli[@]}" workflow describe -n "$ns" -w "$wid" -o json >"$RC_DIR/temporal-describe.json" || return 1
  "${cli[@]}" workflow show -n "$ns" -w "$wid" -o json >"$RC_DIR/temporal-history.json" || return 1
  "${cli[@]}" workflow list -n "$ns" -q "WorkflowId = '$wid'" -o json >"$RC_DIR/temporal-visibility.json" || return 1
  local status events listed
  status="$(jq -r '.workflowExecutionInfo.status // empty' "$RC_DIR/temporal-describe.json")"
  events="$(jq '(.events // .) | length' "$RC_DIR/temporal-history.json")"
  listed="$(jq -s 'flatten | length' "$RC_DIR/temporal-visibility.json")"
  printf 'temporal workflow %s namespace %s status %s history-events %s visibility-rows %s\n' "$wid" "$ns" "$status" "$events" "$listed" | tee "$RC_DIR/temporal-summary.txt"
  [[ "$status" == WORKFLOW_EXECUTION_STATUS_COMPLETED && "$events" -gt 0 && "$listed" -ge 1 ]]
}
