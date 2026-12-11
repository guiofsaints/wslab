# shellcheck shell=bash
# WSLAB-P06 scenario: coordinated logical backup and isolated restore of
# a running managed runtime ($P06_A), with the peer ($P06_B) observed as a
# sentinel. Sourced by ops/evidence/p06-evidence.sh after lib.sh.
# Dumps, restore targets' credentials and diagnostics stay in
# artifacts/private; the evidence keeps manifests, checksums, assertions
# and summaries only.

# rec_running <env>: the running services of an environment (sorted names).
rec_running() { env ENV="$1" bash "$ROOT/ops/wslab.sh" compose ps --status running --services 2>/dev/null | sort | paste -sd' '; }
# rec_sentinel <env>: data sentinel of a runtime (ownership, counts).
rec_sentinel() {
  env ENV="$1" bash "$ROOT/ops/wslab.sh" compose exec -T postgres psql -U postgres -X -At -d wslab_app -c \
    "select (select environment_id from wslab_foundation.environment_ownership) || ' executions=' || (select count(*) from wslab_customer_service.executions) || ' usage=' || (select count(*) from wslab_customer_service.usage_events)"
}
rec_containers() { docker ps -a --filter "label=com.docker.compose.project=$1" --format '{{.Names}} {{.ID}}' | sort; }
# rec_succeeded <env>: number of succeeded executions of a runtime.
rec_succeeded() {
  env ENV="$1" bash "$ROOT/ops/wslab.sh" compose exec -T postgres psql -U postgres -X -At -d wslab_app -c \
    "select count(*) from wslab_customer_service.executions where state = 'succeeded'"
}

scenario_recovery() {
  SCENARIO=recovery; local d="$OUT/$SCENARIO"; mkdir -p "$d"
  local A="$P06_A" B="$P06_B" broot="$ROOT/artifacts/private/backups/$P06_A" bk rc
  local projB="wslab-$B"
  # make backup needs one succeeded execution, the restore check's known
  # closed workflow (runbook). A fresh A has none yet: create it through the
  # real client journey on A before the sentinels are taken.
  rec_succeeded "$A" >"$d/a-succeeded-before.txt"
  if [[ "$(cat "$d/a-succeeded-before.txt")" == 0 ]]; then
    step access-a env ENV="$A" bash "$ROOT/ops/wslab.sh" access
    step known-execution env ENV="$A" bash "$ROOT/ops/wslab.sh" test-mcp -run '^TestRealClientFollowupJourney$'
  fi
  rec_running "$A" >"$d/a-running-before.txt"; rec_sentinel "$A" >"$d/a-sentinel-before.txt"
  rec_sentinel "$B" >"$d/b-sentinel-before.txt"; rec_containers "$projB" >"$d/b-containers-before.txt"
  docker volume ls -q | sort >"$d/volumes-before.txt"

  # 1. Successful coordinated backup.
  ls "$broot" 2>/dev/null | sort >"$d/backups-before.txt"
  step backup env ENV="$A" bash "$ROOT/ops/wslab.sh" backup
  bk="$(comm -13 "$d/backups-before.txt" <(ls "$broot" | sort) | grep -E '^bk-[0-9TZ]+$' | head -1)"
  [[ -n "$bk" ]] && { cp "$broot/$bk/MANIFEST.json" "$d/backup-manifest.json"; cp "$broot/$bk/expected.txt" "$d/backup-expected.txt"
    ls -l "$broot/$bk" >"$d/backup-listing.txt"; }
  rec_running "$A" >"$d/a-running-after-backup.txt"
  check P06-RC-01 "backup of all four databases at verified quiescence; manifest complete; prior service state restored" recovery/backup-manifest.json \
    bash -c 'm="$1"; [[ -e "$2/COMPLETE" ]] && jq -e ".servers.postgres.version == \"18.7\" and .servers[\"temporal-postgres\"].version == \"16.16\" and
      ([.files[] | select(.name | endswith(\".dump\")) | select(.bytes > 0)] | length) == 4" "$m" >/dev/null &&
      grep -q "writers stopped" "$m" && diff "$3" "$4"' _ \
    "$d/backup-manifest.json" "$broot/$bk" "$d/a-running-before.txt" "$d/a-running-after-backup.txt"

  # 2. A failed dump: no manifest, prior state restored, maintenance released.
  ls "$broot" | sort >"$d/backups-before-fail.txt"
  expect_rc 1 backup-failed-dump env ENV="$A" WSLAB_LIFECYCLE_TEST=1 WSLAB_BACKUP_TEST_FAIL_DUMP=temporal bash "$ROOT/ops/wslab.sh" backup
  local failed; failed="$(comm -13 "$d/backups-before-fail.txt" <(ls "$broot" | sort) | head -1)"
  { echo "new: $failed"; ls -l "$broot/$failed"; } >"$d/failed-backup-listing.txt" 2>&1
  rec_running "$A" >"$d/a-running-after-failed.txt"
  check P06-RC-02 "a failed dump publishes no manifest and restores the prior service state" recovery/failed-backup-listing.txt \
    bash -c '[[ "$1" == *.failed && ! -e "$2/$1/COMPLETE" && ! -e "$2/$1/MANIFEST.json" ]] && diff "$3" "$4" &&
      grep -q "maintenance released" "$5"' _ "$failed" "$broot" "$d/a-running-before.txt" "$d/a-running-after-failed.txt" "$d/backup-failed-dump.log"

  # 3. Process death after quiescence: the record survives, lifecycle
  #    mutation is refused, the next backup invocation recovers first.
  step backup-crash env ENV="$A" WSLAB_LIFECYCLE_TEST=1 WSLAB_BACKUP_TEST_CRASH=after-quiesce bash "$ROOT/ops/wslab.sh" backup
  "$ROOT/artifacts/private/bin/wslabctl" lifecycle maintenance -id "$A" get >"$d/maintenance-after-crash.json" 2>&1
  rec_running "$A" >"$d/a-running-after-crash.txt"
  event "$d/push-during-maintenance.json" "$P06_KEY" "p06-maint-$(date +%s)" push "$(jq -r .ref "$ROOT/artifacts/private/lifecycle/envs/$A.json")" \
    "$(jq -r .revision "$ROOT/artifacts/private/lifecycle/envs/$A.json")" "$(jq -r .release "$ROOT/artifacts/private/lifecycle/envs/$A.json")" \
    "$(jq -r .generation "$ROOT/artifacts/private/lifecycle/envs/$A.json")" "$(jq -r .incarnation "$ROOT/artifacts/private/lifecycle/envs/$A.json")"
  expect_rc 4 lifecycle-during-maintenance env EVENT="$d/push-during-maintenance.json" bash "$ROOT/ops/wslab.sh" env-reconcile
  expect_rc 1 backup-recovers env ENV="$A" bash "$ROOT/ops/wslab.sh" backup
  rec_running "$A" >"$d/a-running-after-recovery.txt"
  check P06-RC-03 "process death after quiescence is recovered from the durable record before another backup; lifecycle refused meanwhile" recovery/maintenance-after-crash.json \
    bash -c '[[ "$(jq -r .phase "$1")" == quiesced ]] && ! diff -q "$2" "$3" >/dev/null && grep -q "under maintenance" "$4" &&
      grep -q "recovered .* from the interrupted backup" "$5" && diff "$2" "$6"' _ \
    "$d/maintenance-after-crash.json" "$d/a-running-before.txt" "$d/a-running-after-crash.txt" "$d/lifecycle-during-maintenance.log" \
    "$d/backup-recovers.log" "$d/a-running-after-recovery.txt"

  # 4. Verified isolated restore of the completed backup.
  step restore-check env BACKUP="$broot/$bk" bash "$ROOT/ops/wslab.sh" restore-check
  local rst; rst="$(sed -n 's/.*restore check \(rst-[a-z0-9-]*\) verified.*/\1/p' "$d/restore-check.log" | tail -1)"
  local rdir="$ROOT/artifacts/private/restores/$rst"
  [[ -n "$rst" ]] && for f in result.json observed.txt expected-vs-observed.diff temporal-summary.txt disposal.txt resources.txt notes.txt; do
    cp "$rdir/$f" "$d/restore-$f" 2>/dev/null; done
  check P06-RC-04 "isolated restore: databases, roles, ownership, records and Temporal history/visibility match the backup" recovery/restore-temporal-summary.txt \
    bash -c '[[ "$(jq -r .result "$1")" == verified ]] && diff "$2" "$3" && grep -q "status WORKFLOW_EXECUTION_STATUS_COMPLETED" "$4"' _ \
    "$d/restore-result.json" "$d/backup-expected.txt" "$d/restore-observed.txt" "$d/restore-temporal-summary.txt"

  # 5. Refusals: incomplete, corrupt, missing archive, relabelled
  #    (foreign) ownership and a pre-existing target name.
  local neg="$ROOT/artifacts/private/backups/p06-negative-$RUN"
  mkdir -p "$neg" && chmod 0700 "$neg"
  cp -r "$broot/$bk" "$neg/corrupt" && chmod -R u+w "$neg/corrupt" && printf 'X' | dd of="$neg/corrupt/postgres--wslab_app.dump" bs=1 seek=100 conv=notrunc 2>/dev/null
  cp -r "$broot/$bk" "$neg/missing" && chmod -R u+w "$neg/missing" && rm "$neg/missing/temporal-postgres--temporal.dump"
  cp -r "$broot/$bk" "$neg/foreign" && chmod -R u+w "$neg/foreign" &&
    jq '.environmentId = "pv-foreign-environment-0000000000"' "$broot/$bk/MANIFEST.json" >"$neg/foreign/MANIFEST.json"
  echo "negative backup copies in $neg at $(utc)" >>"$OUT/fixture-inventory.txt"
  expect_rc 1 restore-incomplete env BACKUP="$broot/$failed" bash "$ROOT/ops/wslab.sh" restore-check
  expect_rc 1 restore-corrupt env BACKUP="$neg/corrupt" bash "$ROOT/ops/wslab.sh" restore-check
  expect_rc 1 restore-missing env BACKUP="$neg/missing" bash "$ROOT/ops/wslab.sh" restore-check
  expect_rc 1 restore-foreign env BACKUP="$neg/foreign" bash "$ROOT/ops/wslab.sh" restore-check
  local decoy="rst-p06-decoy-${RUN#run-}"; decoy="${decoy,,}"
  step decoy-network docker network create --label dev.wslab.p06.decoy=1 "wslab-restore-$decoy"
  echo "decoy network wslab-restore-$decoy at $(utc)" >>"$OUT/fixture-inventory.txt"
  expect_rc 1 restore-existing-target env BACKUP="$broot/$bk" RESTORE_ID="$decoy" bash "$ROOT/ops/wslab.sh" restore-check
  docker network inspect -f '{{.Name}} {{json .Labels}}' "wslab-restore-$decoy" >"$d/decoy-after.txt" 2>&1
  check P06-RC-05 "incomplete, corrupt, missing, foreign-ownership backups and an existing target are refused" recovery/restore-corrupt.log \
    bash -c 'grep -q "no COMPLETE marker" "$1" && grep -q "does not match its manifest checksum" "$2" && grep -q "missing or empty\|lacks" "$3" &&
      grep -q "restored ownership names" "$4" && grep -q "already exists (not adopted)" "$5" && grep -q "p06.decoy" "$6"' _ \
    "$d/restore-incomplete.log" "$d/restore-corrupt.log" "$d/restore-missing.log" "$d/restore-foreign.log" "$d/restore-existing-target.log" "$d/decoy-after.txt"
  step decoy-network-remove docker network rm "wslab-restore-$decoy"

  # 6. Disposal removed only registered restore resources.
  docker volume ls -q | sort >"$d/volumes-after.txt"
  check P06-RC-06 "restore-target disposal removed only registered resources; no residual, no new volume; record readable" recovery/restore-disposal.txt \
    bash -c 'grep -q "^residual: 0 containers, 0 networks" "$1" && [[ -z "$(docker ps -aq --filter label=dev.wslab.restore)" ]] &&
      diff "$2" "$3" && [[ -s "$4" ]]' _ "$d/restore-disposal.txt" "$d/volumes-before.txt" "$d/volumes-after.txt" "$d/restore-resources.txt"

  # 7. Source and peer unchanged.
  rec_sentinel "$A" >"$d/a-sentinel-after.txt"; rec_sentinel "$B" >"$d/b-sentinel-after.txt"; rec_containers "$projB" >"$d/b-containers-after.txt"
  check P06-RC-07 "source data and service state, and the peer, are unchanged by backup and restore" recovery/a-sentinel-after.txt \
    bash -c 'diff "$1" "$2" && diff "$3" "$4" && diff "$5" "$6" && [[ -s "$1" && -s "$3" ]]' _ \
    "$d/a-sentinel-before.txt" "$d/a-sentinel-after.txt" "$d/b-sentinel-before.txt" "$d/b-sentinel-after.txt" "$d/b-containers-before.txt" "$d/b-containers-after.txt"
}
