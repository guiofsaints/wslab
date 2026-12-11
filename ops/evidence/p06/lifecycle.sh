# shellcheck shell=bash
# WSLAB-P06 scenario: the durable preview lifecycle against real Docker
# resources, inside the disposable Git fixture (scope $FX_SCOPE, key
# github:0). Sourced by ops/evidence/p06-evidence.sh after lib.sh.
#
# One preview C goes through: interrupted create (simulated crash after
# materialize) and resume; a competing checkout refused; push update,
# duplicate and stale events; close with an injected export failure
# (blocked before the destructive boundary) and resume; late push refused;
# reopen (new incarnation); a partial deletion (an obstacle on its network)
# blocked and resumed; short-TTL expiry with the expiry runner restarted;
# protected/unowned teardown refusals and the teardown plan.

FXKEY="github:0"

lc_wait_phase() { # <id> <phase> <seconds>
  local deadline=$((SECONDS + $3))
  while ((SECONDS < deadline)); do
    [[ "$(fx_state "$1" .phase 2>/dev/null)" == "$2" ]] && return 0
    sleep 5
  done
  return 1
}

# lc_inventory <file> <project>: containers, networks and volumes of a project.
lc_inventory() {
  {
    echo "# $(utc) project $2"
    project_containers "$2" | sed 's/^/container /'
    docker network ls --filter "label=com.docker.compose.project=$2" --format 'network {{.Name}} {{.Label "dev.wslab.owner.token"}}' | sort
    docker volume ls --filter "label=com.docker.compose.project=$2" --format 'volume {{.Name}}' | sort
  } >"$1"
}

# lc_private_digest <id>: digests of the private state that a duplicate
# event must not touch (secrets, instance identity, deadlines).
lc_private_digest() {
  (cd "$FX/artifacts/private/environments/$1" && find secrets instance.env -type f -print0 2>/dev/null | sort -z | xargs -0 sha256sum)
  jq -r '"expiresAt " + (.expiresAt // "none")' "$FX/artifacts/private/lifecycle/envs/$1.json"
}

# lc_start_runner <log>: an expiry runner in the fixture, in its own session;
# the runner's pid (a session leader) is the pid of this background job.
lc_start_runner() { cd "$FX" && WSLAB_SCOPE="$FX_SCOPE" WSLAB_FIXTURE=1 exec setsid artifacts/private/bin/wslabctl lifecycle expire -loop -interval 10s >"$1" 2>&1; }

# lc_stop_runner <pid> <log> [note]: stops the runner's session and records
# that the process is gone; a runner left running fails the scenario.
lc_stop_runner() {
  local i
  [[ "$(ps -o sid= -p "$1" | tr -d ' ')" == "$1" ]] || { echo "runner $1 is not a session leader at $(utc)" >>"$2"; return 1; }
  kill -- "-$1" 2>/dev/null
  for i in $(seq 1 50); do
    pgrep -s "$1" >/dev/null || { wait "$1" 2>/dev/null; echo "runner $1 stopped at $(utc) ${3:-}" >>"$2"; return 0; }
    sleep 0.2
  done
  echo "runner $1 still running at $(utc)" >>"$2"; return 1
}

scenario_lifecycle() {
  SCENARIO=lifecycle; local d="$OUT/$SCENARIO"; mkdir -p "$d/events"
  local C_REF=refs/heads/feat/wslab-p06-fixture-preview
  local rev1 rev2 rel1 rel2 C proj tok1 tok2 prev_access
  prev_access="$(access_now)"

  # Untouched-resource sentinels: the real retained environments and the
  # real ledger must be identical after the scenario.
  local sentinels="$d/sentinels-before.txt"
  { docker ps -a --format '{{.Names}} {{.ID}} {{.State}}' | grep -v "^wslab-$FX_SCOPE--" | grep -v "^wslab-access " | sort
    docker volume ls --format '{{.Name}}' | grep -v "^wslab-$FX_SCOPE--" | grep -v "^wslab-access " | sort
    sha256sum "$ROOT"/artifacts/private/lifecycle/envs/*.json 2>/dev/null; } >"$sentinels"

  rev1="$(fx_commit feat/wslab-p06-fixture-preview main c1)" && rel1="$(fx_build)" || { echo "fixture build failed"; return 1; }
  echo "C1 $rev1 $rel1" >"$d/releases.txt"

  # 1. Interrupted create: the engine exits after materialize (test hook),
  #    leaving a persisted operation; resume completes it without
  #    recreating anything.
  event "$d/events/c-open.json" "$FXKEY" fx-c-open open "$C_REF" "$rev1" "$rel1"
  expect_rc 86 c-open-crash fx env WSLAB_LIFECYCLE_TEST=1 WSLAB_LIFECYCLE_CRASH_AFTER=create:materialize \
    env EVENT="$d/events/c-open.json" bash ops/wslab.sh env-reconcile
  C="$(env_id_for "$C_REF")"; proj="$(fx_state "$C" .composeProject)"
  fx_state "$C" . >"$d/c-state-after-crash.json"
  lc_inventory "$d/c-inventory-after-crash.txt" "$proj"
  step c-resume fx bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-after-resume.json"
  check P06-LC-01 "interrupted create resumed to active from the persisted step (no second create)" lifecycle/c-state-after-resume.json \
    bash -c '[[ "$(jq -r '"'"'.operation.steps[-1]'"'"' "$1")" == materialize && "$(jq -r .phase "$2")" == active && "$(jq -r .generation "$2")" == 1 ]] &&
      grep -q "^container " "$3"' _ "$d/c-state-after-crash.json" "$d/c-state-after-resume.json" "$d/c-inventory-after-crash.txt"
  tok1="$(fx_state "$C" .ownerToken)"

  # 2. A competing checkout (second fixture clone: its own ledger and
  #    workspace) opening the same ref is refused at the owner check and
  #    leaves C untouched.
  local FX2="$FX-competing"
  lc_inventory "$d/c-inventory-before-competing.txt" "$proj"
  git clone -q --no-local "$FX" "$FX2" && git -C "$FX2" switch -q feat/wslab-p06-fixture-preview &&
    mkdir -p "$FX2/artifacts/private/build" && ln -s "$ROOT/artifacts/private/ca" "$FX2/artifacts/private/ca" &&
    cp -r "$FX/artifacts/private/build/." "$FX2/artifacts/private/build/"
  echo "competing fixture $FX2 at $(utc)" >>"$OUT/fixture-inventory.txt"
  step c-competing-open bash -c 'cd "$1" && WSLAB_SCOPE="$2" WSLAB_FIXTURE=1 EVENT="$3" bash ops/wslab.sh env-reconcile' _ \
    "$FX2" "$FX_SCOPE" "$d/events/c-open.json"
  lc_inventory "$d/c-inventory-after-competing.txt" "$proj"
  check P06-LC-02 "a competing checkout cannot adopt or change C's resources" lifecycle/c-competing-open.log \
    bash -c 'grep -q "belong to another owner\|refusing to adopt" "$1" && diff <(tail -n +2 "$2") <(tail -n +2 "$3")' _ \
    "$d/c-competing-open.log" "$d/c-inventory-before-competing.txt" "$d/c-inventory-after-competing.txt"

  # Finite admission: with the configured maximum of full runtimes
  # running, one more is refused (exit 75) before anything is created.
  docker ps --filter label=com.docker.compose.service=postgres --format '{{.Label "com.docker.compose.project"}}' | sort >"$d/running-runtimes.txt"
  expect_rc 75 admission-refused fx_ctl lifecycle admit -project "wslab-$FX_SCOPE--admission-probe"
  check P06-LC-14 "admission is finite: with WSLAB_MAX_RUNTIMES full runtimes running, another is refused" lifecycle/admission-refused.log \
    bash -c '[[ "$(wc -l <"$1")" -ge "${WSLAB_MAX_RUNTIMES:-3}" ]] && grep -q "expected exit 75, observed 75" "$2"' _ "$d/running-runtimes.txt" "$d/admission-refused.log"

  # 3. Push (generation 2), duplicate, stale generation.
  rev2="$(fx_commit feat/wslab-p06-fixture-preview HEAD c2)" && rel2="$(fx_build)" || return 1
  echo "C2 $rev2 $rel2" >>"$d/releases.txt"
  event "$d/events/c-push.json" "$FXKEY" fx-c-push push "$C_REF" "$rev2" "$rel2" 1 1
  step c-push fx env EVENT="$d/events/c-push.json" bash ops/wslab.sh env-reconcile
  # Private state and deadlines before/after the duplicate: no secret
  # rotation, reseed (instance identity) or TTL renewal.
  lc_private_digest "$C" >"$d/c-private-before-duplicate.txt"
  step c-push-duplicate fx env EVENT="$d/events/c-push.json" bash ops/wslab.sh env-reconcile
  lc_private_digest "$C" >"$d/c-private-after-duplicate.txt"
  event "$d/events/c-push-stale.json" "$FXKEY" fx-c-push-stale push "$C_REF" "$rev1" "$rel1" 1 1
  expect_rc 4 c-push-stale fx env EVENT="$d/events/c-push-stale.json" bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-after-push.json"
  check P06-LC-03 "push updates C to generation 2; the duplicate is a no-op; a stale generation is rejected" lifecycle/c-state-after-push.json \
    bash -c '[[ "$(jq -r .generation "$1")" == 2 && "$(jq -r .release "$1")" == "$2" ]] && grep -q "duplicate event" "$3" && grep -q "stale update" "$4" &&
      diff "$5" "$6"' _ \
    "$d/c-state-after-push.json" "$rel2" "$d/c-push-duplicate.log" "$d/c-push-stale.log" "$d/c-private-before-duplicate.txt" "$d/c-private-after-duplicate.txt"
  check P06-LC-04 "the update runs the new release through the selected entry" lifecycle/c-version.json \
    bash -c 'cd "$1" && WSLAB_SCOPE="$2" WSLAB_FIXTURE=1 ENV="$3" bash ops/wslab.sh access >/dev/null 2>&1 &&
      curl -sS --cacert "$4/artifacts/private/ca/rootCA.pem" https://localhost:8443/version >"$5" && [[ "$(jq -r .releaseId "$5")" == "$6" ]]' _ \
    "$FX" "$FX_SCOPE" "$C" "$ROOT" "$d/c-version.json" "$rel2"

  # 4. Close with an injected export failure: teardown stops before the
  #    destructive boundary (resources intact); resume without the
  #    injection completes it and retains the evidence.
  event "$d/events/c-close.json" "$FXKEY" fx-c-close close "$C_REF" "" "" 2 1
  step c-close-export-fails fx env WSLAB_LIFECYCLE_TEST=1 WSLAB_LIFECYCLE_FAIL_EXPORT="$C" \
    env EVENT="$d/events/c-close.json" bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-export-failed.json"
  lc_inventory "$d/c-inventory-export-failed.txt" "$proj"
  check P06-LC-05 "an export failure blocks teardown before deletion; volumes and containers remain" lifecycle/c-state-export-failed.json \
    bash -c '[[ "$(jq -r .phase "$1")" != deleted ]] && grep -q "^volume " "$2" && grep -q "^container " "$2"' _ \
    "$d/c-state-export-failed.json" "$d/c-inventory-export-failed.txt"
  step c-close-resume fx bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-closed.json"
  lc_inventory "$d/c-inventory-closed.txt" "$proj"
  local retained; retained="$(jq -r '.tombstones[-1].retained.dir // empty' "$d/c-state-closed.json")"
  [[ -z "$retained" || "$retained" == /* ]] || retained="$FX/$retained"
  [[ -n "$retained" ]] && { ls -l "$retained" >"$d/c-retained-listing.txt"; cp "$retained/MANIFEST.json" "$d/c-retained-manifest.json" 2>/dev/null; }
  check P06-LC-06 "close drains, exports and deletes only C's owned resources; evidence retained with a manifest" lifecycle/c-retained-manifest.json \
    bash -c '[[ "$(jq -r .phase "$1")" == deleted ]] && [[ -z "$(grep -E "^(container|volume|network) " "$2")" ]] &&
      jq -e ".tombstones[-1].retained.files | length > 0" "$1" >/dev/null && [[ -s "$3" ]]' _ "$d/c-state-closed.json" "$d/c-inventory-closed.txt" "$d/c-retained-manifest.json"

  # 5. A late push to the tombstone is refused; reopen creates incarnation 2
  #    with a new owner token.
  event "$d/events/c-late-push.json" "$FXKEY" fx-c-late push "$C_REF" "$rev2" "$rel2" 2 1
  expect_rc 4 c-late-push fx env EVENT="$d/events/c-late-push.json" bash ops/wslab.sh env-reconcile
  event "$d/events/c-reopen.json" "$FXKEY" fx-c-reopen reopen "$C_REF" "$rev2" "$rel2"
  step c-reopen fx env EVENT="$d/events/c-reopen.json" bash ops/wslab.sh env-reconcile
  # Old incarnation retries cannot affect the new one.
  step c-old-close-replay fx env EVENT="$d/events/c-close.json" bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-reopened.json"; tok2="$(fx_state "$C" .ownerToken)"
  check P06-LC-07 "late push refused; reopen creates incarnation 2 with a new owner token" lifecycle/c-state-reopened.json \
    bash -c 'grep -q "event rejected" "$1" && [[ "$(jq -r .phase "$2")" == active && "$(jq -r .incarnation "$2")" == 2 && "$3" != "$4" ]] &&
      grep -q "duplicate event" "$5"' _ \
    "$d/c-late-push.log" "$d/c-state-reopened.json" "$tok1" "$tok2" "$d/c-old-close-replay.log"

  # 6. Partial deletion: an obstacle container (labelled as this task's,
  #    not owned by C) on C's network blocks the network removal; teardown
  #    ends teardown_blocked with residuals, the obstacle is left in place;
  #    after the operator removes it, resume completes.
  local obstacle="wslab-p06-obstacle-$FX_SCOPE"
  step c-obstacle docker run -d --name "$obstacle" --label dev.wslab.p06.obstacle=1 --network "${proj}_default" \
    --entrypoint sleep "$(docker inspect -f '{{.Config.Image}}' "$(docker ps -q --filter "label=com.docker.compose.project=$proj" --filter label=com.docker.compose.service=postgres)")" 3600
  echo "obstacle container $obstacle at $(utc)" >>"$OUT/fixture-inventory.txt"
  event "$d/events/c-merge.json" "$FXKEY" fx-c-merge merge "$C_REF" "" "" 1 2
  step c-merge-blocked fx env EVENT="$d/events/c-merge.json" bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-blocked.json"
  check P06-LC-08 "a partial deletion ends teardown_blocked with recorded residuals; unowned obstacle untouched" lifecycle/c-state-blocked.json \
    bash -c '[[ "$(jq -r .phase "$1")" == teardown_blocked ]] && jq -e ".residual | length > 0" "$1" >/dev/null &&
      [[ "$(docker inspect -f "{{.State.Running}}" "$2")" == true ]]' _ "$d/c-state-blocked.json" "$obstacle"
  step c-obstacle-remove docker rm -f -v "$obstacle"
  step c-teardown-resume fx bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-after-partial.json"
  lc_inventory "$d/c-inventory-after-partial.txt" "$proj"
  check P06-LC-09 "resume after the obstacle is removed completes the teardown with no residual" lifecycle/c-state-after-partial.json \
    bash -c '[[ "$(jq -r .phase "$1")" == deleted && "$(jq -r ".residual | length" "$1")" == 0 ]] && [[ -z "$(grep -E "^(container|volume|network) " "$2")" ]]' _ \
    "$d/c-state-after-partial.json" "$d/c-inventory-after-partial.txt"

  # 7. Short-TTL expiry with the runner restarted: a reopen with TTL 3m and
  #    grace 1m; the expiry runner is killed before the deadline and a new
  #    one expires the environment exactly once.
  event "$d/events/c-reopen-ttl.json" "$FXKEY" fx-c-reopen-ttl reopen "$C_REF" "$rev2" "$rel2"
  step c-reopen-ttl fx env EVENT="$d/events/c-reopen-ttl.json" TTL=3m GRACE=1m bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-ttl.json"
  lc_start_runner "$d/expiry-runner-1.log" &
  local runner=$!
  sleep 30; lc_stop_runner "$runner" "$d/expiry-runner-1.log" "(phase $(fx_state "$C" .phase))"
  lc_start_runner "$d/expiry-runner-2.log" &
  runner=$!
  lc_wait_phase "$C" deleted 600; local expired=$?
  lc_stop_runner "$runner" "$d/expiry-runner-2.log"
  fx_state "$C" . >"$d/c-state-expired.json"
  check P06-LC-10 "short TTL expires through a restarted expiry runner, exactly once; both runners stopped" lifecycle/c-state-expired.json \
    bash -c '[[ "$1" == 0 && "$(jq -r .phase "$2")" == deleted ]] &&
      [[ "$(grep -c "\"expire-'"$C"'-i3-g1\"" "$3")" -ge 1 ]] && [[ "$(jq "[.history[]? | select(.eventId | startswith(\"expire-\"))] | length" "$2")" == 1 ]] &&
      grep -q "^runner [0-9]* stopped at " "$4" && grep -q "^runner [0-9]* stopped at " "$5"' _ \
    "$expired" "$d/c-state-expired.json" "$FX/artifacts/private/lifecycle/journal.jsonl" "$d/expiry-runner-1.log" "$d/expiry-runner-2.log"

  # Branch deletion after the expiry converges on the same tombstone.
  event "$d/events/c-branch-delete.json" "$FXKEY" fx-c-branch-delete branch_delete "$C_REF"
  step c-branch-delete fx env EVENT="$d/events/c-branch-delete.json" bash ops/wslab.sh env-reconcile
  fx_state "$C" . >"$d/c-state-final.json"
  check P06-LC-13 "branch deletion after teardown adds no effect; tombstones are kept per incarnation" lifecycle/c-state-final.json \
    bash -c '[[ "$(jq -r .phase "$1")" == deleted && "$(jq ".tombstones | length" "$1")" == 3 ]]' _ "$d/c-state-final.json"

  # 8. Refusals: teardown of the fixture main, of an unowned id, of a
  #    legacy local record; the teardown plan of an owned preview.
  expect_rc 4 teardown-main fx env ENV=main REASON="p06 refusal drill" bash ops/wslab.sh env-teardown
  expect_rc 4 teardown-unowned fx env ENV=pv-not-owned-by-this-ledger REASON="p06 refusal drill" bash ops/wslab.sh env-teardown
  expect_rc 4 teardown-local fx env ENV=local-dev REASON="p06 refusal drill" bash ops/wslab.sh env-teardown
  check P06-LC-11 "teardown refuses main, unowned and local environments" lifecycle/teardown-main.log \
    bash -c 'for f in "$@"; do grep -q "expected exit 4, observed 4" "$f" || exit 1; done' _ \
    "$d/teardown-main.log" "$d/teardown-unowned.log" "$d/teardown-local.log"

  # 9. Real resources untouched.
  { docker ps -a --format '{{.Names}} {{.ID}} {{.State}}' | grep -v "^wslab-$FX_SCOPE--" | grep -v "^wslab-access " | grep -v "^$obstacle " | sort
    docker volume ls --format '{{.Name}}' | grep -v "^wslab-$FX_SCOPE--" | grep -v "^wslab-access " | sort
    sha256sum "$ROOT"/artifacts/private/lifecycle/envs/*.json 2>/dev/null; } >"$d/sentinels-after.txt"
  diff <(awk '{print $1, $2}' "$sentinels") <(awk '{print $1, $2}' "$d/sentinels-after.txt") >"$d/sentinels-diff.txt"
  echo "exit=$? (0: identical names, ids and ledger digests)" >>"$d/sentinels-diff.txt"
  check P06-LC-12 "no real environment, volume or ledger record changed during the fixture lifecycle" lifecycle/sentinels-diff.txt \
    grep -q '^exit=0 ' "$d/sentinels-diff.txt"
  access_restore "$prev_access"
}
