#!/usr/bin/env bash
# Coordinated logical backup of the cloud main environment and its isolated
# restore check on the study cluster (WSLAB-P08 T08.7). The cloud form of
# `make backup` / `make restore-check` (ops/wslab-recovery.sh, WSLAB-P06):
#
#   ops/gcp/cloud-recovery.sh backup main          quiesce, dump, recover, upload
#   ops/gcp/cloud-recovery.sh recover main         finish an interrupted backup's recovery
#   ops/gcp/cloud-recovery.sh restore-check <id>   restore gs://…/backups/main/<id>/ into
#                                                  a temporary namespace, verify, dispose
#
# Backup. The durable maintenance record of the engine's ledger (wslabctl
# lifecycle maintenance) holds the prior state of every controller and
# writer it changes: the automated sync of the Argo CD root Application and
# of wslab-main-app and wslab-main-data (the root would undo a hold on a
# child), KEDA's control of the dispatcher, and the replicas of each
# writer. The entry stops first (wslab-web carries it, so main's host stops
# answering), the outbox drains within a bound, KEDA holds the dispatcher
# at zero, then the API, worker, Keycloak and the Temporal server stop. Both
# PostgreSQL servers stay up; quiescence is pg_stat_activity without any
# other client session. PostgreSQL 18 (wslab_app, wslab_identity) and 16
# (temporal, temporal_visibility) are dumped with their own pg_dump -Fc, the
# roles without passwords, and the representative records are written to
# expected.txt. Every exit restores the recorded prior state in dependency
# order and checks main's readiness; a process death is recovered by
# `recover` (and by the next `backup`, which refuses until it is done).
# Only then is the archive uploaded write-once to
# gs://wslab-<number>-backups/backups/main/<id>/ and read back byte for byte.
#
# Restore check. The archive is read back from Cloud Storage and checked
# against its manifest. A restore slot is reserved in the admission ledger,
# and a namespace wslab-<restore id> is created that nothing routes to: a
# default-deny network policy with only in-namespace and DNS traffic, no
# workload identity binding (so no Vertex AI or Secret Manager access), and
# the restore group of config/cloud/gcp-study-capacity.yaml as its quota.
# Each resource is registered before it is created. The roles are restored
# without the live passwords, then each database with pg_restore
# --exit-on-error. The restored ownership must name the archive's
# environment, and the records must equal expected.txt. A Temporal server of
# main's image then reads the known closed workflow (describe, history,
# visibility) from the restored persistence. Disposal deletes the namespace,
# waits until its claims, volumes and disks are gone, and only then
# releases the slot.
#
# Private results: $WSLAB_PRIVATE/backups/main/<id>/ and
# $WSLAB_PRIVATE/restores/<restore id>/. They are never committed.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

cmd=${1:-}
arg=${2:-}
case $cmd in
  backup | recover) [[ $arg == main ]] || wslab_die "usage: cloud-recovery.sh backup|recover main (only main is backed up this way)" ;;
  restore-check) [[ $arg =~ ^bk-[0-9]{8}T[0-9]{6}Z$ ]] || wslab_die "usage: cloud-recovery.sh restore-check bk-<UTC time>" ;;
  *) wslab_die "usage: cloud-recovery.sh backup main | recover main | restore-check <backup id>" ;;
esac

wslab_load_lock
wslab_guard_target
command -v kubectl >/dev/null || wslab_die "kubectl is required"
command -v jq >/dev/null || wslab_die "jq is required"

ENV_ID=main
NS=wslab-main
APP_DB=wslab_app
ID_DB=wslab_identity
WF_NS=wslab-main
PG_POD=wslab-postgres-0
TPG_POD=main-workflow-postgres-0
ENTRY=https://main.wslab.tmp.site
BUCKET=gs://wslab-$WSLAB_PROJECT_NUMBER-backups
ARGO_HOLD=(wslab-platform-root wslab-main-app wslab-main-data) # hold order; release is the reverse
WRITERS_STOP=(wslab-web wslab-api wslab-worker wslab-keycloak main-workflow)
WRITERS_START=(main-workflow wslab-keycloak wslab-api wslab-web wslab-worker)
KEDA_PAUSE=autoscaling.keda.sh/paused-replicas

k() { kubectl "$@"; }
pq() { k exec -n "$NS" "$1" -c postgres -- psql -U postgres -v ON_ERROR_STOP=1 -X -At -d "$2" -c "$3" | tr -d '\r'; }
maint() { wslab_ctl lifecycle maintenance -id "$ENV_ID" "$@" | tr -d '\r'; }

# ------------------------------------------------------------------ backup

# prior: the state the backup changes, as a flat JSON object of strings.
prior() {
  local a d
  {
    for a in "${ARGO_HOLD[@]}"; do
      printf 'argo/%s\t%s\n' "$a" "$(k get application -n argocd "$a" -o json | jq -c '.spec.syncPolicy.automated // null')"
    done
    printf 'keda/wslab-dispatcher\t%s\n' "$(k get scaledobject -n "$NS" wslab-dispatcher -o json | jq -r --arg a "$KEDA_PAUSE" '.metadata.annotations[$a] // "none"')"
    for d in "${WRITERS_STOP[@]}"; do
      printf 'deploy/%s\t%s\n' "$d" "$(k get deployment -n "$NS" "$d" -o jsonpath='{.spec.replicas}')"
    done
  } | jq -R -s 'split("\n") | map(select(length > 0) | split("\t") | {(.[0]): .[1]}) | add'
}

wait_pods_gone() { # <deployment>
  local sel deadline=$((SECONDS + 240))
  sel=$(k get deployment -n "$NS" "$1" -o json | jq -r '.spec.selector.matchLabels | to_entries | map("\(.key)=\(.value)") | join(",")')
  while [[ -n $(k get pods -n "$NS" -l "$sel" -o name) ]]; do
    ((SECONDS < deadline)) || { wslab_log "$1 still has pods"; return 1; }
    sleep 3
  done
}

# quiet: no client session but this check's own on either server.
quiet() {
  local p n deadline=$((SECONDS + 90))
  for p in "$PG_POD" "$TPG_POD"; do
    while :; do
      n=$(pq "$p" postgres "select count(*) from pg_stat_activity where backend_type = 'client backend' and pid <> pg_backend_pid()")
      [[ $n == 0 ]] && break
      if ((SECONDS >= deadline)); then
        wslab_log "$p still has $n client sessions: $(pq "$p" postgres "select string_agg(coalesce(usename, '?') || '/' || coalesce(application_name, '') || '/' || coalesce(datname, ''), ', ') from pg_stat_activity where backend_type = 'client backend' and pid <> pg_backend_pid()")"
        return 1
      fi
      sleep 3
    done
  done
}

# expect <query-fn>: the representative records at the consistency boundary
# (the queries of ops/wslab-recovery.sh rec_expect), one per line.
expect() {
  local q=$1
  printf 'ownership %s\n' "$($q pg "$APP_DB" "select environment_id || ' ' || repository_key from wslab_foundation.environment_ownership")"
  printf 'goose %s\n' "$($q pg "$APP_DB" "select max(version_id) from public.goose_db_version where is_applied")"
  printf 'schemas %s\n' "$($q pg "$APP_DB" "select string_agg(nspname, ',' order by nspname) from pg_namespace where nspname like 'wslab_%' or nspname = 'integration'")"
  printf 'grants %s\n' "$($q pg "$APP_DB" "select grantee || ':' || count(*) from information_schema.role_table_grants where grantee like 'wslab_%' group by grantee order by grantee" | paste -sd,)"
  printf 'counts %s\n' "$($q pg "$APP_DB" "select (select count(*) from wslab_customer_service.executions) || ' ' || (select count(*) from wslab_customer_service.decisions) || ' ' || (select count(*) from wslab_customer_service.usage_events) || ' ' || (select count(*) from wslab_customer_service.execution_events)")"
  printf 'outbox %s\n' "$($q pg "$APP_DB" "select coalesce(string_agg(status || '=' || n, ',' order by status), 'none') from (select status, count(*) n from integration.outbox group by status) s")"
  printf 'execution %s\n' "$($q pg "$APP_DB" "select execution_id || ' ' || state || ' ' || workflow_id from wslab_customer_service.executions where state = 'succeeded' order by updated_at desc, execution_id limit 1")"
  printf 'realm %s\n' "$($q pg "$ID_DB" "select name from realm where name = 'wslab-$ENV_ID'")"
  printf 'realm-users %s\n' "$($q pg "$ID_DB" "select count(*) from user_entity u join realm r on r.id = u.realm_id where r.name = 'wslab-$ENV_ID'")"
  printf 'temporal-namespace %s\n' "$($q tpg temporal "select name from namespaces where name = '$WF_NS'")"
}
live_q() { case $1 in pg) pq "$PG_POD" "$2" "$3" ;; tpg) pq "$TPG_POD" "$2" "$3" ;; esac; }

recover() { # <maintenance json>
  local m=$1 d r a v
  wslab_log "recovery of backup $(jq -r .backupId <<<"$m") (phase $(jq -r .phase <<<"$m"))"
  maint note "recovery started" >/dev/null
  for d in "${WRITERS_START[@]}"; do
    r=$(jq -r --arg k "deploy/$d" '.priorServiceStates[$k] // "0"' <<<"$m")
    [[ $r =~ ^[0-9]+$ ]] || r=0
    k scale deployment -n "$NS" "$d" --replicas="$r" >/dev/null
    if ((r > 0)); then
      k rollout status deployment -n "$NS" "$d" --timeout=300s >/dev/null || { maint note "recovery: $d not ready" >/dev/null; return 1; }
    fi
  done
  v=$(jq -r '.priorServiceStates["keda/wslab-dispatcher"] // "none"' <<<"$m")
  if [[ $v == none ]]; then
    k annotate scaledobject -n "$NS" wslab-dispatcher "$KEDA_PAUSE-" >/dev/null
  else
    k annotate scaledobject -n "$NS" wslab-dispatcher --overwrite "$KEDA_PAUSE=$v" >/dev/null
  fi
  for ((i = ${#ARGO_HOLD[@]} - 1; i >= 0; i--)); do
    a=${ARGO_HOLD[i]}
    v=$(jq -c --arg k "argo/$a" '.priorServiceStates[$k] // "null" | fromjson' <<<"$m")
    k patch application -n argocd "$a" --type merge -p "{\"spec\":{\"syncPolicy\":{\"automated\":$v}}}" >/dev/null
  done
  local deadline=$((SECONDS + 300)) code=000
  while ((SECONDS < deadline)); do
    code=$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$ENTRY/health/ready" || true)
    [[ $code == 200 ]] && break
    sleep 5
  done
  [[ $code == 200 ]] || { maint note "recovery: $ENTRY/health/ready answered $code" >/dev/null; return 1; }
  maint note "recovery complete: prior state restored; $ENTRY/health/ready 200" >/dev/null
  maint end >/dev/null
}

finally() { # <status>
  local rc=$1 m
  trap - EXIT
  m=$(maint get) || { wslab_log "cannot read the maintenance record; run cloud-recovery.sh recover main"; exit 1; }
  if [[ $m != "{}" ]]; then
    if recover "$m"; then
      wslab_log "prior state restored; maintenance released"
    else
      wslab_log "RECOVERY FAILED: the maintenance record is kept; run cloud-recovery.sh recover main"
      rc=1
    fi
  fi
  if ((rc != 0)) && [[ -d ${BK_DIR:-/nonexistent}.partial ]]; then
    mv "$BK_DIR.partial" "$BK_DIR.failed" && wslab_log "incomplete backup kept as $BK_DIR.failed (no manifest)"
  fi
  exit "$rc"
}

manifest() { # <dir> <id> <start>
  local d=$1 f
  {
    jq -n --arg id "$2" --arg env "$ENV_ID" --arg start "$3" --arg end "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      --arg rel "$(k get deployment -n "$NS" wslab-api -o jsonpath='{.metadata.labels.dev\.wslab\.release\.id}')" \
      --arg img "$(k get deployment -n "$NS" wslab-api -o jsonpath='{.spec.template.spec.containers[0].image}')" \
      --arg pg "$(pq "$PG_POD" postgres 'show server_version')" --arg tpg "$(pq "$TPG_POD" postgres 'show server_version')" \
      --arg pgd "$(k exec -n "$NS" "$PG_POD" -c postgres -- pg_dump --version | tr -d '\r')" \
      --arg tpgd "$(k exec -n "$NS" "$TPG_POD" -c postgres -- pg_dump --version | tr -d '\r')" \
      --arg pgimg "$(k get pod -n "$NS" "$PG_POD" -o jsonpath='{.spec.containers[0].image}')" \
      --arg tpgimg "$(k get pod -n "$NS" "$TPG_POD" -o jsonpath='{.spec.containers[0].image}')" \
      --arg tsrv "$(k get deployment -n "$NS" main-workflow -o jsonpath='{.spec.template.spec.containers[0].image}')" \
      --arg cluster "$(k config current-context)" \
      '{schema: "wslab.backup/v1", target: "gke", backupId: $id, environmentId: $env, kind: "main", namespace: "wslab-main",
        cluster: $cluster, releaseId: $rel, apiImage: $img,
        appDatabase: "wslab_app", identityDatabase: "wslab_identity", workflowNamespace: "wslab-main",
        started: $start, finished: $end,
        consistency: "entry, web, api, dispatcher (KEDA paused at 0), worker, keycloak and the Temporal server stopped; Argo CD automated sync held; pg_stat_activity without other client sessions",
        servers: {postgres: {version: $pg, tool: $pgd, image: $pgimg}, "temporal-postgres": {version: $tpg, tool: $tpgd, image: $tpgimg}},
        temporalServerImage: $tsrv}'
    for f in "$d"/*.dump "$d"/*.sql "$d"/expected.txt "$d"/prior-states.json; do
      jq -n --arg n "${f##*/}" --arg s "$(sha256sum "$f" | cut -d' ' -f1)" --argjson b "$(wc -c <"$f" | tr -d ' ')" '{name: $n, sha256: $s, bytes: $b}'
    done | jq -s '{files: .}'
    for f in "$d"/*.stderr; do jq -n --arg n "${f##*/}" --rawfile w "$f" '{($n): $w}'; done | jq -s '{warnings: (add // {})}'
  } | jq -s add >"$d/MANIFEST.json"
}

upload() { # <dir> <id>
  local d=$1 id=$2 dest="$BUCKET/backups/main/$2" f back
  back=$(mktemp -d "$WSLAB_PRIVATE/readback.XXXXXX")
  for f in "$d"/*; do
    gcloud storage cp --no-clobber --quiet "$f" "$dest/${f##*/}" >/dev/null 2>&1 || { rm -rf "$back"; wslab_log "upload of ${f##*/} failed"; return 1; }
  done
  gcloud storage cp --quiet "$dest/*" "$back/" >/dev/null 2>&1 || { rm -rf "$back"; wslab_log "read-back of $dest failed"; return 1; }
  for f in "$d"/*; do
    cmp -s "$f" "$back/${f##*/}" || { rm -rf "$back"; wslab_log "read-back of ${f##*/} differs from the local archive"; return 1; }
  done
  rm -rf "$back"
  gcloud storage ls -l "$dest/" | tr -d '\r' >"$d.upload.txt"
  wslab_log "archive uploaded and read back: $dest/ ($(grep -c "$dest/" "$d.upload.txt") objects)"
}

cmd_recover() {
  local m
  m=$(maint get)
  [[ $m != "{}" ]] || { wslab_log "main holds no maintenance record: nothing to recover"; return 0; }
  recover "$m" || wslab_die "recovery failed; the maintenance record is kept"
  local part=$WSLAB_PRIVATE/backups/main/$(jq -r .backupId <<<"$m").partial
  [[ -d $part ]] && mv "$part" "${part%.partial}.failed" && wslab_log "incomplete backup kept as ${part%.partial}.failed"
  wslab_log "recovered main from backup $(jq -r .backupId <<<"$m")"
}

cmd_backup() {
  local m
  m=$(maint get) || wslab_die "cannot read the maintenance record of main"
  if [[ $m != "{}" ]]; then
    wslab_log "main holds the unfinished backup $(jq -r .backupId <<<"$m"): recovering it first"
    cmd_recover
    wslab_die "recovered main from an interrupted backup; run the backup again for a new one"
  fi
  local sync health
  # The template ends the line: without a newline `read` returns 1 under set -e.
  read -r sync health < <(k get application -n argocd wslab-main-app -o jsonpath='{.status.sync.status} {.status.health.status}{"\n"}')
  [[ $sync == Synced && $health == Healthy ]] || wslab_die "wslab-main-app is $sync/$health: back up a synced, healthy main only"
  for p in "$PG_POD" "$TPG_POD"; do
    [[ $(k get pod -n "$NS" "$p" -o jsonpath='{.status.phase}') == Running ]] || wslab_die "$p is not running"
  done
  local id dir start open
  umask 077
  id=bk-$(date -u +%Y%m%dT%H%M%SZ)
  BK_DIR=$WSLAB_PRIVATE/backups/main/$id
  dir=$BK_DIR.partial
  mkdir -p "$dir"
  prior >"$dir/prior-states.json" || wslab_die "cannot record the prior state"
  maint begin "$id" "$dir/prior-states.json" >/dev/null || wslab_die "maintenance not acquired; nothing was changed"
  trap 'finally $?' EXIT
  trap 'exit 130' INT TERM
  wslab_log "backup $id of main: holding Argo CD, fencing the entry, draining"
  for a in "${ARGO_HOLD[@]}"; do
    k patch application -n argocd "$a" --type merge -p '{"spec":{"syncPolicy":{"automated":null}}}' >/dev/null
    [[ $(k get application -n argocd "$a" -o json | jq -c '.spec.syncPolicy.automated // null') == null ]] || { wslab_log "$a still syncs automatically"; exit 1; }
  done
  maint note "argo held: ${ARGO_HOLD[*]}" >/dev/null
  k scale deployment -n "$NS" wslab-web --replicas=0 >/dev/null
  wait_pods_gone wslab-web || exit 1
  local deadline=$((SECONDS + 180))
  while ((SECONDS < deadline)); do
    open=$(pq "$PG_POD" "$APP_DB" "select count(*) from integration.outbox where status in ('pending','inflight')")
    [[ $open == 0 ]] && break
    sleep 3
  done
  [[ $open == 0 ]] || { wslab_log "outbox still has $open open deliveries after the drain bound"; exit 1; }
  maint note "fenced (entry stopped); drained: outbox open 0; waiting executions: $(pq "$PG_POD" "$APP_DB" "select coalesce(string_agg(state || '=' || n, ','), 'none') from (select state, count(*) n from wslab_customer_service.executions where state not in ('succeeded','rejected','expired','failed') group by state) s")" >/dev/null
  k annotate scaledobject -n "$NS" wslab-dispatcher --overwrite "$KEDA_PAUSE=0" >/dev/null
  wait_pods_gone wslab-dispatcher || exit 1
  for d in "${WRITERS_STOP[@]:1}"; do
    k scale deployment -n "$NS" "$d" --replicas=0 >/dev/null
  done
  for d in "${WRITERS_STOP[@]:1}"; do wait_pods_gone "$d" || exit 1; done
  quiet || exit 1
  maint phase quiesced >/dev/null
  if [[ ${WSLAB_BACKUP_TEST_CRASH:-} == after-quiesce && ${WSLAB_LIFECYCLE_TEST:-} == 1 ]]; then
    wslab_log "test: simulated process death after quiescence"
    kill -9 $$
  fi
  expect live_q >"$dir/expected.txt" || exit 1
  awk '$1 == "execution" && NF == 4 {ok = 1} END {exit !ok}' "$dir/expected.txt" || { wslab_log "no succeeded execution to verify after a restore"; exit 1; }
  start=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  local spec pod db file
  for spec in "$PG_POD:postgres:$APP_DB" "$PG_POD:postgres:$ID_DB" "$TPG_POD:temporal-postgres:temporal" "$TPG_POD:temporal-postgres:temporal_visibility"; do
    IFS=: read -r pod srv db <<<"$spec"
    file=$dir/$srv--$db.dump
    [[ ${WSLAB_BACKUP_TEST_FAIL_DUMP:-} == "$db" && ${WSLAB_LIFECYCLE_TEST:-} == 1 ]] && db=wslab_missing_test_database
    k exec -n "$NS" "$pod" -c postgres -- pg_dump -U postgres -Fc -d "$db" >"$file" 2>"$file.stderr" ||
      { wslab_log "dump of $srv/$db failed: $(head -c 300 "$file.stderr")"; exit 1; }
    [[ -s $file ]] || { wslab_log "dump of $srv/$db is empty"; exit 1; }
  done
  for spec in "$PG_POD:postgres" "$TPG_POD:temporal-postgres"; do
    pod=${spec%%:*} srv=${spec#*:}
    k exec -n "$NS" "$pod" -c postgres -- pg_dumpall -U postgres --roles-only --no-role-passwords >"$dir/$srv--roles.sql" 2>"$dir/$srv--roles.stderr" ||
      { wslab_log "role dump of $srv failed"; exit 1; }
  done
  manifest "$dir" "$id" "$start" || exit 1
  mv "$dir" "$BK_DIR" && : >"$BK_DIR/COMPLETE" && chmod 0400 "$BK_DIR/COMPLETE"
  maint phase dumped >/dev/null
  wslab_log "backup $id dumped; restoring main's prior state"
  trap - EXIT
  m=$(maint get)
  recover "$m" || wslab_die "RECOVERY FAILED after a complete dump: the maintenance record is kept; run cloud-recovery.sh recover main"
  upload "$BK_DIR" "$id" || wslab_die "backup $id is complete locally ($BK_DIR) but not uploaded"
  wslab_log "backup $id complete: $BK_DIR, $BUCKET/backups/main/$id/"
}

# ------------------------------------------------------------ restore check

verify_archive() { # <dir>
  local b=$1 n s
  [[ -e $b/COMPLETE ]] || { wslab_log "archive has no COMPLETE marker"; return 1; }
  jq -e '.schema == "wslab.backup/v1" and .target == "gke" and (.files | length) >= 7' "$b/MANIFEST.json" >/dev/null 2>&1 ||
    { wslab_log "archive has no valid manifest"; return 1; }
  while read -r n s; do
    [[ $n =~ ^[a-z0-9_.-]+$ && -f $b/$n && -s $b/$n ]] || { wslab_log "archive file $n is missing or empty"; return 1; }
    [[ $(sha256sum "$b/$n" | cut -d' ' -f1) == "$s" ]] || { wslab_log "archive file $n does not match its manifest checksum"; return 1; }
  done < <(jq -r '.files[] | .name + " " + .sha256' "$b/MANIFEST.json" | tr -d '\r')
  for n in "postgres--$APP_DB.dump" "postgres--$ID_DB.dump" temporal-postgres--temporal.dump temporal-postgres--temporal_visibility.dump \
    postgres--roles.sql temporal-postgres--roles.sql expected.txt; do
    jq -e --arg n "$n" 'any(.files[]; .name == $n)' "$b/MANIFEST.json" >/dev/null || { wslab_log "archive manifest lacks $n"; return 1; }
  done
}

RS_ID="" RS_NS="" RS_DIR=""
register() { printf '%s %s\n' "$1" "$2" >>"$RS_DIR/resources.txt"; }

# slot <op> [kind]: the restore slot in the admission ledger, with a fresh
# short-lived operator token for each call (the check can outlast one).
slot() {
  GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$WSLAB_OPERATOR") || return
  export GOOGLE_OAUTH_ACCESS_TOKEN
  wslab_infra ledger -lock "$WSLAB_LOCK" -op "$1" -env "$RS_ID" ${2:+-kind "$2"} -incarnation 1 >/dev/null
}

dispose() {
  [[ -s $RS_DIR/resources.txt ]] || return 0
  local pvs disks n deadline
  {
    echo "# disposal $(date -u +%Y-%m-%dT%H:%M:%SZ) of restore $RS_ID"
    if [[ $(k get namespace "$RS_NS" -o jsonpath='{.metadata.labels.dev\.wslab\.restore}' 2>/dev/null) != "$RS_ID" ]]; then
      echo "namespace $RS_NS absent or not owned by $RS_ID: nothing deleted"
    else
      pvs=$(k get pv -o json | jq -r --arg ns "$RS_NS" '.items[] | select(.spec.claimRef.namespace == $ns) | .metadata.name + " " + (.spec.csi.volumeHandle // "")')
      printf '%s\n' "$pvs" | sed '/^$/d; s/^/volume /'
      k get pods -n "$RS_NS" -o name 2>/dev/null | while read -r p; do # private diagnostics, kept with the record
        k logs -n "$RS_NS" "$p" --all-containers --tail=200 >"$RS_DIR/${p##*/}.log" 2>&1 || true
      done
      k delete namespace "$RS_NS" --wait=false >/dev/null && echo "namespace $RS_NS deleted"
      deadline=$((SECONDS + 900))
      while k get namespace "$RS_NS" >/dev/null 2>&1; do
        ((SECONDS < deadline)) || { echo "namespace $RS_NS still present after 15 minutes"; break; }
        sleep 10
      done
      while read -r n disks; do
        [[ -n $n ]] || continue
        deadline=$((SECONDS + 600))
        while k get pv "$n" >/dev/null 2>&1; do
          ((SECONDS < deadline)) || { echo "volume $n still present"; break; }
          sleep 10
        done
        if [[ -n $disks ]] && gcloud compute disks list --filter="name=${disks##*/}" --format='value(name)' | grep -q .; then
          echo "disk ${disks##*/} still present"
        fi
      done <<<"$pvs"
    fi
    n=$( (k get namespace "$RS_NS" -o name 2>/dev/null || true) | wc -l | tr -d ' ')
    echo "residual: namespace $n, volumes $(k get pv -o json | jq --arg ns "$RS_NS" '[.items[] | select(.spec.claimRef.namespace == $ns)] | length')"
  } | tee -a "$RS_DIR/disposal.txt"
  grep -q '^residual: namespace 0, volumes 0$' "$RS_DIR/disposal.txt" &&
    ! grep -q 'still present' "$RS_DIR/disposal.txt"
}

# release_slot: on every exit after the reservation, dispose of the target
# and free the slot only when the listings show nothing left; otherwise the
# slot stays releasing and the disposal record says what remains.
release_slot() {
  slot releasing ||
    { wslab_log "cannot mark the restore slot $RS_ID releasing"; return 1; }
  dispose || { wslab_log "disposal of $RS_NS is not verified; the slot stays releasing"; return 1; }
  slot release ||
    { wslab_log "cannot release the restore slot $RS_ID"; return 1; }
  echo "slot $RS_ID released $(date -u +%Y-%m-%dT%H:%M:%SZ)" >>"$RS_DIR/disposal.txt"
}

rs_q() { k exec -n "$RS_NS" "$1" -c postgres -- psql -U postgres -v ON_ERROR_STOP=1 -X -At -d "$2" -c "$3" | tr -d '\r'; }
restored_q() { case $1 in pg) rs_q restore-pg18 "$2" "$3" ;; tpg) rs_q restore-pg16 "$2" "$3" ;; esac; }

# target manifests: the namespace, its fence and the two database servers.
target_yaml() { # <pg18 image> <pg16 image>
  local l="dev.wslab.restore: $RS_ID"
  cat <<EOF
apiVersion: v1
kind: Namespace
metadata: {name: $RS_NS, labels: {$l, app.kubernetes.io/part-of: wslab}}
---
apiVersion: v1
kind: ResourceQuota
# The sums of the transient-restore group of config/cloud/gcp-study-capacity.yaml:
# the two servers, restore-temporal and restore-cli fill it exactly.
metadata: {name: restore, namespace: $RS_NS, labels: {$l}}
spec:
  hard: {requests.cpu: 350m, requests.memory: 1Gi, limits.memory: 2Gi, requests.storage: 10Gi, persistentvolumeclaims: "2", services.loadbalancers: "0", services.nodeports: "0"}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: fence, namespace: $RS_NS, labels: {$l}}
spec:
  podSelector: {}
  policyTypes: [Ingress, Egress]
  ingress: [{from: [{podSelector: {}}]}]
  egress:
    - to: [{podSelector: {}}]
    - to:
        - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: kube-system}}
          podSelector: {matchLabels: {k8s-app: kube-dns}}
        - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: kube-system}}
          podSelector: {matchLabels: {k8s-app: node-local-dns}}
      ports: [{protocol: UDP, port: 53}, {protocol: TCP, port: 53}]
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: restore, namespace: $RS_NS, labels: {$l}}
automountServiceAccountToken: false
EOF
  local name img mount pgdata
  for x in "restore-pg18|$1|/var/lib/postgresql|" "restore-pg16|$2|/var/lib/postgresql/data|/var/lib/postgresql/data/pgdata"; do
    IFS='|' read -r name img mount pgdata <<<"$x"
    cat <<EOF
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: $name, namespace: $RS_NS, labels: {$l}}
spec: {accessModes: [ReadWriteOnce], storageClassName: standard-rwo, resources: {requests: {storage: 5Gi}}}
---
apiVersion: v1
kind: Pod
metadata: {name: $name, namespace: $RS_NS, labels: {$l, app: $name}}
spec:
  serviceAccountName: restore
  automountServiceAccountToken: false
  securityContext: {runAsNonRoot: true, runAsUser: 70, runAsGroup: 70, fsGroup: 70, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: postgres
      image: $img
      env:
        - {name: POSTGRES_PASSWORD_FILE, value: /run/restore/pw}
$([[ -n $pgdata ]] && echo "        - {name: PGDATA, value: $pgdata}")
      # Over TCP: the image's first-start server listens on the socket only,
      # so a socket probe would report ready before initialization ends.
      readinessProbe: {exec: {command: [pg_isready, -U, postgres, -h, 127.0.0.1]}, periodSeconds: 5}
      resources: {requests: {cpu: 100m, memory: 256Mi}, limits: {cpu: 500m, memory: 512Mi}}
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
      volumeMounts:
        - {name: data, mountPath: $mount}
        - {name: pw, mountPath: /run/restore, readOnly: true}
  volumes:
    - {name: data, persistentVolumeClaim: {claimName: $name}}
    - {name: pw, secret: {secretName: restore-pw, defaultMode: 0444}}
---
apiVersion: v1
kind: Service
metadata: {name: $name, namespace: $RS_NS, labels: {$l}}
spec: {selector: {app: $name}, ports: [{port: 5432, targetPort: 5432}]}
EOF
  done
}

temporal_yaml() { # <server image> <admin-tools image>
  local l="dev.wslab.restore: $RS_ID"
  cat <<EOF
apiVersion: v1
kind: Pod
metadata: {name: restore-temporal, namespace: $RS_NS, labels: {$l, app: restore-temporal}}
spec:
  serviceAccountName: restore
  automountServiceAccountToken: false
  securityContext: {runAsNonRoot: true, runAsUser: 1000, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: temporal
      image: $1
      command: [sh, -c, 'export POSTGRES_PWD="\$(cat /run/restore/pw)"; exec /etc/temporal/entrypoint.sh']
      env:
        - {name: DB, value: postgres12_pgx}
        - {name: DB_PORT, value: "5432"}
        - {name: POSTGRES_SEEDS, value: restore-pg16}
        - {name: POSTGRES_USER, value: temporal_runtime}
        - {name: DBNAME, value: temporal}
        - {name: VISIBILITY_DBNAME, value: temporal_visibility}
        - {name: BIND_ON_IP, value: 0.0.0.0}
        - {name: NUM_HISTORY_SHARDS, value: "4"}
        - {name: LOG_LEVEL, value: warn}
      readinessProbe: {tcpSocket: {port: 7233}, periodSeconds: 5}
      resources: {requests: {cpu: 140m, memory: 448Mi}, limits: {cpu: 500m, memory: 768Mi}}
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
      volumeMounts:
        - {name: pw, mountPath: /run/restore, readOnly: true}
        - {name: dyn, mountPath: /etc/temporal/config/dynamicconfig/docker.yaml, subPath: dynamicconfig.yaml, readOnly: true}
  volumes:
    - {name: pw, secret: {secretName: restore-pw, defaultMode: 0444}}
    - {name: dyn, configMap: {name: restore-dynamicconfig}}
---
apiVersion: v1
kind: Service
metadata: {name: restore-temporal, namespace: $RS_NS, labels: {$l}}
spec: {selector: {app: restore-temporal}, ports: [{port: 7233, targetPort: 7233}]}
---
apiVersion: v1
kind: Pod
metadata: {name: restore-cli, namespace: $RS_NS, labels: {$l}}
spec:
  serviceAccountName: restore
  automountServiceAccountToken: false
  securityContext: {runAsNonRoot: true, runAsUser: 1000, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: cli
      image: $2
      command: [sh, -c, 'sleep 3600']
      env: [{name: TEMPORAL_ADDRESS, value: "restore-temporal:7233"}]
      resources: {requests: {cpu: 10m, memory: 64Mi}, limits: {cpu: 200m, memory: 128Mi}}
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
EOF
}

cmd_restore_check() {
  local bid=$1 src="$BUCKET/backups/main/$1" b m
  umask 077
  RS_ID=rst-$(date -u +%Y%m%d-%H%M%S)-$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')
  RS_NS=wslab-$RS_ID
  RS_DIR=$WSLAB_PRIVATE/restores/$RS_ID
  [[ ! -e $RS_DIR ]] || wslab_die "refused: $RS_DIR exists"
  mkdir -p "$RS_DIR/archive"
  : >"$RS_DIR/resources.txt"
  b=$RS_DIR/archive
  gcloud storage cp --quiet "$src/*" "$b/" >/dev/null 2>&1 || wslab_die "cannot read $src/"
  verify_archive "$b" || wslab_die "refused: $src is not a verified complete archive"
  m=$b/MANIFEST.json
  [[ $(jq -r '.backupId + " " + .environmentId' "$m") == "$bid main" ]] || wslab_die "refused: the manifest names $(jq -r '.backupId + " " + .environmentId' "$m")"
  k get namespace "$RS_NS" >/dev/null 2>&1 && wslab_die "refused: namespace $RS_NS already exists (never adopted)"
  slot reserve restore ||
    wslab_die "no restore slot: the admission ledger refused $RS_ID (queued or busy); nothing was created"
  echo "slot $RS_ID 1" >>"$RS_DIR/resources.txt"
  trap 'rc=$?; release_slot || rc=1; exit $rc' EXIT
  wslab_log "restore $RS_ID of $bid: creating the isolated target $RS_NS"
  register namespace "$RS_NS"
  target_yaml "$(jq -r .servers.postgres.image "$m")" "$(jq -r '.servers["temporal-postgres"].image' "$m")" >"$RS_DIR/target.yaml"
  k apply -f - >/dev/null <<<"$(sed -n '1,/^---$/p' "$RS_DIR/target.yaml" | sed '$d')" # the namespace first
  k create secret generic restore-pw -n "$RS_NS" --from-literal=pw="$(head -c 24 /dev/urandom | base64 | tr -d '/+=')" >/dev/null
  k label secret restore-pw -n "$RS_NS" "dev.wslab.restore=$RS_ID" >/dev/null
  k apply -f "$RS_DIR/target.yaml" >/dev/null
  local p
  for p in restore-pg18 restore-pg16; do
    k wait -n "$RS_NS" --for=condition=Ready "pod/$p" --timeout=600s >/dev/null || wslab_die "$p not ready"
  done
  wslab_log "restore targets ready (PostgreSQL $(rs_q restore-pg18 postgres 'show server_version') and $(rs_q restore-pg16 postgres 'show server_version'))"
  local x
  for x in "restore-pg18:postgres" "restore-pg16:temporal-postgres"; do
    grep -vE '^(CREATE ROLE postgres;|ALTER ROLE postgres WITH )' "$b/${x#*:}--roles.sql" | tr -d '\r' |
      k exec -i -n "$RS_NS" "${x%%:*}" -c postgres -- psql -U postgres -v ON_ERROR_STOP=1 -X -q -d postgres >/dev/null ||
      wslab_die "role restore into ${x%%:*} failed"
  done
  local f c
  for f in "$b"/*.dump; do
    case ${f##*/} in postgres--*) c=restore-pg18 ;; temporal-postgres--*) c=restore-pg16 ;; *) wslab_die "unexpected archive $f" ;; esac
    k exec -i -n "$RS_NS" "$c" -c postgres -- pg_restore -U postgres --exit-on-error --create -d postgres <"$f" 2>"$RS_DIR/${f##*/}.restore-stderr" ||
      wslab_die "pg_restore of ${f##*/} failed: $(head -c 300 "$RS_DIR/${f##*/}.restore-stderr")"
  done
  local owner
  owner=$(rs_q restore-pg18 "$APP_DB" "select environment_id from wslab_foundation.environment_ownership") || wslab_die "ownership row unreadable"
  [[ $owner == "$(jq -r .environmentId "$m")" ]] || wslab_die "refused: restored ownership names $owner, the manifest claims $(jq -r .environmentId "$m")"
  expect restored_q >"$RS_DIR/observed.txt" || wslab_die "observed-record query failed"
  diff <(tr -d '\r' <"$b/expected.txt") "$RS_DIR/observed.txt" >"$RS_DIR/expected-vs-observed.diff" ||
    wslab_die "restored records differ from the archive's expectation (see $RS_DIR/expected-vs-observed.diff)"
  wslab_log "restored databases match the archive's expectation ($(wc -l <"$RS_DIR/observed.txt" | tr -d ' ') assertions)"
  # Target-only engine write: the restored runtime role gets this target's
  # own password (the archive carries none).
  rs_q restore-pg16 postgres "alter role temporal_runtime password '$(k get secret -n "$RS_NS" restore-pw -o jsonpath='{.data.pw}' | base64 -d)'" >/dev/null
  echo "target-only engine write: temporal_runtime password set on the restored target" >>"$RS_DIR/notes.txt"
  k create configmap restore-dynamicconfig -n "$RS_NS" --from-file=dynamicconfig.yaml="$WSLAB_ROOT/platform/local/temporal/dynamicconfig.yaml" >/dev/null
  temporal_yaml "$(jq -r .temporalServerImage "$m")" "$(k get job -n "$NS" workflow-namespace -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null ||
    sed -n 's/^ *image: \(temporalio\/admin-tools:.*\)$/\1/p' "$WSLAB_ROOT/platform/gcp-study/components/temporal-main/data.yaml" | head -1)" >"$RS_DIR/temporal.yaml"
  k apply -f "$RS_DIR/temporal.yaml" >/dev/null
  k wait -n "$RS_NS" --for=condition=Ready pod/restore-temporal pod/restore-cli --timeout=600s >/dev/null || wslab_die "restored Temporal not ready"
  local wid status events listed tq=(k exec -n "$RS_NS" restore-cli -c cli -- temporal)
  wid=$(awk '$1 == "execution" {print $4}' "$RS_DIR/observed.txt")
  local deadline=$((SECONDS + 180))
  until "${tq[@]}" operator cluster health >/dev/null 2>&1; do ((SECONDS < deadline)) || wslab_die "restored Temporal not healthy"; sleep 5; done
  "${tq[@]}" workflow describe -n "$WF_NS" -w "$wid" -o json | tr -d '\r' >"$RS_DIR/temporal-describe.json" || wslab_die "describe failed"
  "${tq[@]}" workflow show -n "$WF_NS" -w "$wid" -o json | tr -d '\r' >"$RS_DIR/temporal-history.json" || wslab_die "history failed"
  "${tq[@]}" workflow list -n "$WF_NS" -q "WorkflowId = '$wid'" -o json | tr -d '\r' >"$RS_DIR/temporal-visibility.json" || wslab_die "visibility failed"
  status=$(jq -r '.workflowExecutionInfo.status // empty' "$RS_DIR/temporal-describe.json")
  events=$(jq '(.events // .) | length' "$RS_DIR/temporal-history.json")
  listed=$(jq -s 'flatten | length' "$RS_DIR/temporal-visibility.json")
  printf 'temporal workflow %s namespace %s status %s history-events %s visibility-rows %s\n' "$wid" "$WF_NS" "$status" "$events" "$listed" |
    tee "$RS_DIR/temporal-summary.txt"
  [[ $status == WORKFLOW_EXECUTION_STATUS_COMPLETED && $events -gt 0 && $listed -ge 1 ]] || wslab_die "restored Temporal history/visibility check failed"
  trap - EXIT
  release_slot || wslab_die "disposal of $RS_NS is not verified; the slot stays releasing (see $RS_DIR/disposal.txt)"
  jq -n --arg id "$RS_ID" --arg b "$bid" --arg w "$wid" --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    '{schema: "wslab.restore-check/v1", target: "gke", restoreId: $id, backupId: $b, environmentId: "main", workflowId: $w, result: "verified", at: $at}' \
    >"$RS_DIR/result.json"
  wslab_log "restore check $RS_ID verified; target disposed and slot released (record $RS_DIR)"
}

case $cmd in
  backup) cmd_backup ;;
  recover) cmd_recover ;;
  restore-check) cmd_restore_check "$arg" ;;
esac
