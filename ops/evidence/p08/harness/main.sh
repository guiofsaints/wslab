#!/usr/bin/env bash
# WSLAB-P08 drills of main (each needs the owner's card; see runbooks 17
# and 18 in docs/operations/runbooks.md).
#
#   ops/evidence/p08/harness/main.sh backup
#       P08-C46 coordinated backup, then P08-C47 a backup that fails on
#       purpose (WSLAB_BACKUP_TEST_FAIL_DUMP): main is unavailable while each
#       runs. The env poller keeps running: it never changes main.
#   ops/evidence/p08/harness/main.sh restore <bk-id>
#       P08-C48 isolated restore check of that archive (run env rst-<bk-id>).
#   ops/evidence/p08/harness/main.sh live
#       P08-C33 and P08-C36: the one bounded live run (main's record in mode
#       vertex, its live binding written; remote-journeys.sh main live).
#   ops/evidence/p08/harness/main.sh mock
#       P08-C34 after the reviewed return to mode mock.
#
# P08_GITOPS is wslab-main-app's synced revision; main's record (its model
# mode and release) is read at that revision, not from this checkout. Archives and dumps stay in $WSLAB_PRIVATE; only the
# manifest, expected records, prior states, listings and the maintenance
# record (all synthetic, no credentials) are copied into the run.
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/main.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"

mode=${1:-}
ns=wslab-main host=https://main.$H_DOMAIN
P08_GITOPS=$(kc -n argocd get application wslab-main-app -o jsonpath='{.status.sync.revision}')
export P08_GITOPS
# main's records as deployed: the files at wslab-main-app's synced revision.
# main moves during the drills (the model switch and its return) while this
# checkout stays frozen.
[[ $P08_GITOPS =~ ^[0-9a-f]{40}$ ]] || { echo "main.sh: wslab-main-app has no synced revision" >&2; exit 2; }
git -C "$WSLAB_ROOT" cat-file -e "$P08_GITOPS^{commit}" 2>/dev/null || git -C "$WSLAB_ROOT" fetch -q origin main
deployed() { git -C "$WSLAB_ROOT" show "$P08_GITOPS:$1"; }
record=$(mktemp)
trap 'rm -f "$record"' EXIT
deployed config/environments/cloud/main.yaml >"$record" || { echo "main.sh: no main record at $P08_GITOPS" >&2; exit 2; }
rel=$(sed -n 's/^  releaseId: //p' "$record" | tr -d '\r')
export P08_RELEASE=${P08_RELEASE:-$rel} P08_NAMESPACE=$ns WSLAB_PROJECT_ID=$H_PROJECT
export P08_DESCRIPTOR=${P08_DESCRIPTOR:-$LEDGER/releases/$P08_RELEASE.yaml}
WORKER_PRINCIPAL="principal://iam.googleapis.com/projects/$H_NUMBER/locations/global/workloadIdentityPools/$H_PROJECT.svc.id.goog/subject/ns/wslab-main/sa/wslab-worker"

ready() { curl_s -o /dev/null -w '%{http_code} %{ssl_verify_result}' "$host/health/ready"; }
app_state() { kc -n argocd get application wslab-main-app -o jsonpath='{.status.sync.status}/{.status.health.status}'; }
sql() { psql_in "$ns" wslab-postgres-0 wslab_app "$1"; }

# controllers: what a backup holds, one sorted line per key, in the form of
# the archive's prior-states.json.
controllers() {
  local a d
  for a in wslab-platform-root wslab-main-app wslab-main-data; do
    printf 'argo/%s %s\n' "$a" "$(kc -n argocd get application "$a" -o json | jqr -c '.spec.syncPolicy.automated // null')"
  done
  printf 'keda/wslab-dispatcher %s\n' "$(kc -n "$ns" get scaledobject wslab-dispatcher -o json |
    jqr -r '.metadata.annotations["autoscaling.keda.sh/paused-replicas"] // "none"')"
  for d in wslab-web wslab-api wslab-worker wslab-keycloak main-workflow; do
    printf 'deploy/%s %s\n' "$d" "$(kc -n "$ns" get deployment "$d" -o jsonpath='{.spec.replicas}')"
  done
}
prior_lines() { jqr -r 'to_entries[] | "\(.key) \(.value)"' "$1" | sort; }

# watch <file>: main's readiness every 5 s until the caller kills it.
watch() {
  printf 'utc\tready\n' >"$1"
  while :; do
    printf '%s\t%s\n' "$(p08_utc)" "$(curl_s -o /dev/null -w '%{http_code}' --max-time 5 "$host/health/ready")" >>"$1"
    sleep 5
  done
}

newest() { # <dir> <regex>: newest entry whose name matches
  find "$1" -maxdepth 1 -mindepth 1 -printf '%f\n' 2>/dev/null | grep -E "$2" | sort | tail -1
}

sums_match() { # <archive dir>: every manifest file has its checksum
  local n s
  while read -r n s; do
    [[ $(sha256sum "$1/$n" | cut -d' ' -f1) == "$s" ]] || return 1
  done < <(jqr -r '.files[] | .name + " " + .sha256' "$1/MANIFEST.json")
}

remote_md5_match() { # <archive dir> <id>: every object's MD5 equals the local file's
  local f l r
  for f in "$1"/*; do
    l=$(gc storage hash "$f" --skip-crc32c --format='value(md5_hash)')
    r=$(gc storage objects describe "gs://$H_BUCKET/backups/main/$2/${f##*/}" --format='value(md5_hash)')
    [[ -n $l && $l == "$r" ]] || return 1
  done
}

c46() {
  local f=$OUT/c46-backup.txt before rc w d id
  a_begin "$f"
  before=$(controllers | sort)
  echo "$before" >"$OUT/c46-controllers-before.txt"
  watch "$OUT/c46-availability.tsv" &
  w=$!
  step c46-backup bash "$WSLAB_ROOT/ops/gcp/cloud-recovery.sh" backup main
  rc=$?
  sleep 15
  kill "$w" 2>/dev/null
  wait "$w" 2>/dev/null
  id=$(newest "$WSLAB_PRIVATE/backups/main" '^bk-[0-9]{8}T[0-9]{6}Z$')
  d=$WSLAB_PRIVATE/backups/main/$id
  mkdir -p "$OUT/c46-archive"
  cp "$d/MANIFEST.json" "$d/expected.txt" "$d/prior-states.json" "$OUT/c46-archive/" 2>/dev/null
  cp "$d.upload.txt" "$OUT/c46-archive/upload-listing.txt" 2>/dev/null
  cp "$LEDGER/maintenance/history/main-$id.json" "$OUT/c46-archive/maintenance-record.json" 2>/dev/null
  echo "$id" >"$OUT/c46-backup-id.txt"
  {
    echo "# backup $id"
    echo "# controllers after"
    controllers | sort
    echo "# availability: $(awk -F'\t' 'NR > 1 && $2 != 200 {n++} END {print n + 0}' "$OUT/c46-availability.tsv") of $(($(wc -l <"$OUT/c46-availability.tsv") - 1)) samples not 200"
  } >>"$f"
  a "cloud-recovery.sh backup main exited 0" eq "$rc" 0
  a "the archive is complete (COMPLETE marker)" test -e "$d/COMPLETE"
  a "the manifest names main on gke with the seven archive files" jq -e '.schema == "wslab.backup/v1" and .target == "gke" and .environmentId == "main" and (.files | length) >= 7' "$d/MANIFEST.json"
  a "the local files match the manifest checksums" sums_match "$d"
  a "every file is in protected storage with the same MD5" remote_md5_match "$d" "$id"
  a "the maintenance record ended (kept in history)" test ! -e "$LEDGER/maintenance/main.json" -a -s "$OUT/c46-archive/maintenance-record.json"
  a "the controllers equal the recorded prior state" eq "$(controllers | sort)" "$(prior_lines "$d/prior-states.json")"
  a "the controllers equal the state before the backup" eq "$(controllers | sort)" "$before"
  a "main was fenced while it ran (non-200 samples)" ge "$(awk -F'\t' 'NR > 1 && $2 != 200 {n++} END {print n + 0}' "$OUT/c46-availability.tsv")" 1
  a "main answers ready again over its public host" eq "$(ready)" "200 0"
  a "wslab-main-app is Synced/Healthy" eq "$(app_state)" "Synced/Healthy"
  a_end
}

c47() {
  local f=$OUT/c47-failed-backup.txt before id d
  a_begin "$f"
  before=$(controllers | sort)
  echo "$before" >"$OUT/c47-controllers-before.txt"
  expect_rc 1 c47-backup-fails env WSLAB_LIFECYCLE_TEST=1 WSLAB_BACKUP_TEST_FAIL_DUMP=wslab_identity \
    bash "$WSLAB_ROOT/ops/gcp/cloud-recovery.sh" backup main
  a "the backup failed with exit 1 (dump of wslab_identity made to fail)" eq "$?" 0
  sleep 15
  id=$(newest "$WSLAB_PRIVATE/backups/main" '^bk-[0-9]{8}T[0-9]{6}Z\.failed$')
  id=${id%.failed}
  d=$WSLAB_PRIVATE/backups/main/$id
  cp "$LEDGER/maintenance/history/main-$id.json" "$OUT/c47-maintenance-record.json" 2>/dev/null
  {
    echo "# failed backup $id"
    echo "# controllers after"
    controllers | sort
    echo "# objects under gs://$H_BUCKET/backups/main/$id/:"
    gc storage ls "gs://$H_BUCKET/backups/main/$id/" 2>&1 | head -5
  } >>"$f"
  a "the incomplete archive is kept as .failed, without a manifest" test -d "$d.failed" -a ! -e "$d.failed/MANIFEST.json"
  a "nothing of it was uploaded" eq "$(gc storage ls "gs://$H_BUCKET/backups/main/$id/" 2>/dev/null | wc -l | tr -d ' ')" 0
  a "the maintenance record ended after the recovery" test ! -e "$LEDGER/maintenance/main.json" -a -s "$OUT/c47-maintenance-record.json"
  a "the controllers, routes and services equal the state before" eq "$(controllers | sort)" "$before"
  a "main answers ready again over its public host" eq "$(ready)" "200 0"
  a "wslab-main-app is Synced/Healthy" eq "$(app_state)" "Synced/Healthy"
  a_end
}

c48() {
  local f=$OUT/c48-restore.txt bid=$1 rc d rs exec_before exec_after pods_before pods_after
  a_begin "$f"
  exec_before=$(sql "SELECT count(*) FROM wslab_customer_service.executions")
  pods_before=$(kc -n "$ns" get pods -o jsonpath='{range .items[*]}{.metadata.name} {.metadata.uid}{"\n"}{end}' | sort)
  step c48-restore-check bash "$WSLAB_ROOT/ops/gcp/cloud-recovery.sh" restore-check "$bid"
  rc=$?
  rs=$(newest "$WSLAB_PRIVATE/restores" '^rst-[0-9]{8}-[0-9]{6}-[0-9a-f]{6}$')
  d=$WSLAB_PRIVATE/restores/$rs
  mkdir -p "$OUT/c48-restore"
  for x in result.json disposal.txt temporal-summary.txt observed.txt expected-vs-observed.diff notes.txt resources.txt; do
    [[ -e $d/$x ]] && cp "$d/$x" "$OUT/c48-restore/$x"
  done
  exec_after=$(sql "SELECT count(*) FROM wslab_customer_service.executions")
  pods_after=$(kc -n "$ns" get pods -o jsonpath='{range .items[*]}{.metadata.name} {.metadata.uid}{"\n"}{end}' | sort)
  {
    echo "# restore $rs of $bid"
    echo "# admission ledger reservations of $rs:"
    gc storage cat "gs://$H_BUCKET/control/admission-ledger.json" | jqr -c --arg r "$rs" '[.reservations[] | select(.envId == $r)]'
    echo "# main executions before=$exec_before after=$exec_after"
  } >>"$f"
  a "restore-check exited 0" eq "$rc" 0
  a "the result is verified for this backup and main" jq -e --arg b "$bid" '.result == "verified" and .backupId == $b and .environmentId == "main"' "$d/result.json"
  a "the restored records equal the archive's expectation" test -e "$d/expected-vs-observed.diff" -a ! -s "$d/expected-vs-observed.diff"
  a "the restored Temporal read the closed execution" grep -q 'status WORKFLOW_EXECUTION_STATUS_COMPLETED' "$d/temporal-summary.txt"
  a "the target is gone: no namespace, no volume" grep -q '^residual: namespace 0, volumes 0$' "$d/disposal.txt"
  a "no wslab-rst namespace remains" eq "$(kc get ns -o name | grep -c '^namespace/wslab-rst-')" 0
  a "the restore slot was released after the disposal" grep -q "^slot $rs released" "$d/disposal.txt"
  a "the admission ledger holds no active restore reservation" eq \
    "$(gc storage cat "gs://$H_BUCKET/control/admission-ledger.json" | jqr '[.reservations[] | select(.kind == "restore" and .state != "released")] | length')" 0
  a "main is unaffected: same pods" eq "$pods_after" "$pods_before"
  a "main is unaffected: ready" eq "$(ready)" "200 0"
  a "main is unaffected: no execution lost" ge "$exec_after" "$exec_before"
  a_end
}

iam_vertex() {
  gc projects get-iam-policy "$H_PROJECT" --flatten='bindings[].members' \
    --filter='bindings.role:roles/aiplatform.user' --format='value(bindings.members)' | sort
}

mode_checks() { # <mode>: the repository record, the running ConfigMap and the worker pods agree
  local want=$1 sum cm
  sum=$(tr -d '\r' <"$record" | sha256sum | cut -d' ' -f1)
  cm=$(kc -n "$ns" get configmap wslab-environment -o jsonpath='{.data.environment\.yaml}' | sed -n 's/^  mode: //p')
  a "main's record selects mode $want" eq "$(sed -n 's/^  mode: //p' "$record" | tr -d '\r')" "$want"
  a "the running ConfigMap selects mode $want" eq "$cm" "$want"
  a "the worker's pod template carries this record's digest" eq \
    "$(kc -n "$ns" get deploy wslab-worker -o jsonpath='{.spec.template.metadata.annotations.dev\.wslab\.environment/record-sha256}')" "$sum"
  a "the worker rolled out (one ready replica, updated)" eq \
    "$(kc -n "$ns" get deploy wslab-worker -o jsonpath='{.status.updatedReplicas}/{.status.readyReplicas}')" "1/1"
  a "only main's worker identity holds roles/aiplatform.user" eq "$(iam_vertex)" "$WORKER_PRINCIPAL"
}

c33() {
  local f=$OUT/c33-live.txt rc log ex n
  a_begin "$f"
  mode_checks vertex
  a "main's live binding is written" eq "$(sql "SELECT live_environment_id FROM wslab_foundation.live_binding")" main
  a "no live permit is held or uncertain before the run" eq "$(sql "SELECT count(*) FROM wslab_customer_service.live_permits WHERE state <> 'released'")" 0
  step c33-live-journey bash "$WSLAB_ROOT/ops/gcp/remote-journeys.sh" main live
  rc=$?
  log=$(newest "$WSLAB_PRIVATE/journeys/main" '-live$')
  cp "$WSLAB_PRIVATE/journeys/main/$log/run.txt" "$OUT/c33-journey-run.txt"
  cp "$WSLAB_PRIVATE/journeys/main/$log/live.log" "$OUT/c33-journey.log"
  ex=$(sed -n 's/.*live execution \([0-9a-f-]\{36\}\).*/\1/p' "$OUT/c33-journey.log" | head -1)
  echo "$ex" >"$OUT/c33-execution-id.txt"
  {
    echo "# execution $ex"
    sql "SELECT state, model_mode, model_id, provider, budget_version, rate_version FROM wslab_customer_service.executions WHERE execution_id = '$ex'"
    echo "# usage events (kind ordinal observation outcome mode provider model request source reserved_in reserved_out in out reasoning cost currency micros)"
    sql "SELECT attempt_kind, attempt_ordinal, observation, outcome, model_mode, provider, coalesce(model_id, '-'), coalesce(provider_request_id, '-'),
      quantity_source, reserved_input_units, reserved_output_units, coalesce(input_units::text, '-'), coalesce(output_units::text, '-'),
      coalesce(reasoning_units::text, '-'), cost_status, coalesce(currency, '-'), coalesce(amount_micros::text, '-')
      FROM wslab_customer_service.usage_events WHERE execution_id = '$ex' ORDER BY recorded_at"
    echo "# worker log lines of the run"
    kc -n "$ns" logs deploy/wslab-worker --since=20m | grep -iE 'vertex|model|attempt' | tail -40
  } >>"$f" 2>&1
  a "the live journey passed (approval, one effect, provider-reported usage)" eq "$rc" 0
  a "the execution succeeded in mode vertex on $(sed -n 's/^    model: //p' "$record" | tr -d '\r')" eq \
    "$(sql "SELECT state || ' ' || model_mode || ' ' || coalesce(model_id, '-') FROM wslab_customer_service.executions WHERE execution_id = '$ex'")" \
    "succeeded vertex $(sed -n 's/^    model: //p' "$record" | tr -d '\r')"
  n=$(sql "SELECT count(DISTINCT attempt_ordinal) FROM wslab_customer_service.usage_events WHERE execution_id = '$ex' AND attempt_kind = 'model'")
  a "between one and three model attempts ($n)" test "${n:-0}" -ge 1 -a "${n:-0}" -le 3
  a "a completed attempt with provider-reported usage and a provider request id" ge \
    "$(sql "SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = '$ex' AND attempt_kind = 'model'
      AND observation = 'completed' AND quantity_source = 'provider_reported' AND input_units > 0 AND output_units BETWEEN 1 AND 512
      AND provider_request_id IS NOT NULL")" 1
  a "no attempt reserved more than 512 output tokens" eq \
    "$(sql "SELECT count(*) FROM wslab_customer_service.usage_events WHERE execution_id = '$ex' AND reserved_output_units > 512")" 0
  a_end
}

c36() {
  local f=$OUT/c36-permit.txt ex
  ex=$(cat "$OUT/c33-execution-id.txt" 2>/dev/null)
  a_begin "$f"
  sql "SELECT generation, environment_id, state, acquired_at, coalesce(released_at::text, '-'), coalesce(resolution, '-')
    FROM wslab_customer_service.live_permits ORDER BY generation" >>"$f" 2>&1
  a "the live execution held exactly one permit" eq "$(sql "SELECT count(*) FROM wslab_customer_service.live_permits WHERE execution_id = '$ex'")" 1
  a "that permit was released with the terminal state" eq "$(sql "SELECT state FROM wslab_customer_service.live_permits WHERE execution_id = '$ex'")" released
  a "no permit is held or uncertain" eq "$(sql "SELECT count(*) FROM wslab_customer_service.live_permits WHERE state <> 'released'")" 0
  a "every permit belongs to main" eq "$(sql "SELECT count(*) FROM wslab_customer_service.live_permits WHERE environment_id <> 'main'")" 0
  a_end
}

c34() {
  local f=$OUT/c34-mock.txt
  a_begin "$f"
  {
    echo "# roles/aiplatform.user members"
    iam_vertex
    echo "# preview and staging records at $P08_GITOPS"
    for k in preview staging; do echo "## $k"; deployed "config/environments/cloud/$k.yaml" | grep -A3 '^model:'; done
  } >>"$f" 2>&1
  mode_checks mock
  a "preview's record runs the mock" bash -c "git -C '$WSLAB_ROOT' show '$P08_GITOPS:config/environments/cloud/preview.yaml' | grep -q '^  mode: mock'"
  a "staging's record runs the mock" bash -c "git -C '$WSLAB_ROOT' show '$P08_GITOPS:config/environments/cloud/staging.yaml' | grep -q '^  mode: mock'"
  step c34-mock-journey bash "$WSLAB_ROOT/ops/gcp/remote-journeys.sh" main e2e --grep 'request, immutable proposal, human approval and one follow-up'
  a "a new execution on main runs the mock again (usage mode mock, not priced)" eq "$?" 0
  a_end
}

case $mode in
  backup)
    p08_begin main-backup main P08-C46 P08-C47
    check P08-C46 cloud c46-backup.txt "coordinated backup of main: archive, checksums, protected storage, controllers restored" c46
    check P08-C47 cloud c47-failed-backup.txt "a backup failing in its dump restores controllers, routes and services" c47
    ;;
  restore)
    bid=${2:-}
    [[ $bid =~ ^bk-[0-9]{8}T[0-9]{6}Z$ ]] || { echo "usage: main.sh restore bk-<UTC time>" >&2; exit 2; }
    export P08_NAMESPACE="wslab-rst-* (temporary; named in c48-restore/resources.txt)"
    p08_begin main-restore "rst-$(tr 'A-Z' 'a-z' <<<"$bid")" P08-C48
    check P08-C48 cloud c48-restore.txt "isolated PG18 and PG16 restore verified, target disposed, slot released, main unaffected" c48 "$bid"
    ;;
  live)
    export P08_MODEL=live
    p08_begin main-live main P08-C33 P08-C36
    check P08-C33 cloud c33-live.txt "one bounded live Vertex execution by main's worker identity, usage recorded" c33
    check P08-C36 cloud c36-permit.txt "the live permit after the run: one permit, released" c36
    ;;
  mock)
    export P08_MODEL=mock
    p08_begin main-mock main P08-C34
    check P08-C34 cloud c34-mock.txt "main back on the mock; preview and staging have no live access" c34
    ;;
  *)
    echo "usage: main.sh backup | restore <bk-id> | live | mock" >&2
    exit 2
    ;;
esac
p08_end
