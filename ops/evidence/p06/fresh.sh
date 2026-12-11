# shellcheck shell=bash
# WSLAB-P06 fresh mode (--fresh): the run creates its own peers from
# absent storage. A is the preview of the frozen source's branch, B the
# preview of the branch checked out in WSLAB_P06_B_CHECKOUT. Absence is the
# result of a successful inspection: the preview record is absent or
# deleted (a verified teardown), and the daemon holds no container, volume
# or network of its compose project or environment label, nor its private
# directory. Anything else refuses the run; nothing is torn down here.
# Sourced by ops/evidence/p06-evidence.sh.

# fresh_inspect <id>: prints the inspection; fails unless storage is absent
# and every inspection command succeeded.
fresh_inspect() {
  local id="$1" st="$ROOT/artifacts/private/lifecycle/envs/$1.json" phase=absent kind f out bad=0
  if [[ -e "$st" ]]; then phase="$(jq -er .phase "$st")" || { echo "$id record unreadable"; return 1; }; fi
  echo "$id record: $phase"
  [[ "$phase" == absent || "$phase" == deleted ]] || bad=1
  for kind in "container ls -a" "volume ls" "network ls"; do
    for f in "label=com.docker.compose.project=wslab-$id" "label=dev.wslab.environment.id=$id"; do
      # shellcheck disable=SC2086 # kind is a fixed subcommand list
      out="$(docker $kind -q --filter "$f")" || { echo "inspection failed: docker $kind --filter $f"; return 1; }
      if [[ -n "$out" ]]; then echo "present: docker $kind --filter $f: $(paste -sd' ' <<<"$out")"; bad=1; else echo "absent: docker $kind --filter $f"; fi
    done
  done
  if [[ -e "$ROOT/artifacts/private/environments/$id" ]]; then echo "present: private directory"; bad=1; else echo "absent: private directory"; fi
  return "$bad"
}

# fresh_create <side> <checkout> <id> <ref>: build in the checkout, open the
# preview and wait for it to be active; prints the event file.
fresh_create() {
  local side="$1" co="$2" id="$3" ref="$4" d="$OUT/$SCENARIO" rel rev
  step "build-$side" env -C "$co" make build || return 1
  rel="$(sed -n 's/^WSLAB_RELEASE_ID=//p' "$ROOT/artifacts/private/build/build.env")"
  rev="$(git -C "$co" rev-parse HEAD)"
  [[ "$(sed -n 's/^WSLAB_SOURCE_REVISION=//p' "$ROOT/artifacts/private/build/releases/$rel.env")" == "$rev" ]] || return 1
  # A deleted record (verified teardown) is reopened explicitly; a new one is opened.
  local type=open; [[ -e "$ROOT/artifacts/private/lifecycle/envs/$id.json" ]] && type=reopen
  event "$d/events/open-$side.json" "$P06_KEY" "p06-$type-$side-$RUN" "$type" "$ref" "$rev" "$rel"
  step "open-$side" env EVENT="$d/events/open-$side.json" bash "$ROOT/ops/wslab.sh" env-reconcile || return 1
  jq -c '{id, phase, incarnation, generation, release, revision, realization}' "$ROOT/artifacts/private/lifecycle/envs/$id.json" >"$d/state-$side.json"
}

scenario_fresh() {
  SCENARIO=fresh; local d="$OUT/$SCENARIO"; mkdir -p "$d/events"
  local co="${WSLAB_P06_B_CHECKOUT:-}" refA refB idA idB start
  [[ -n "$co" && -e "$co/.git" ]] || { echo "--fresh needs WSLAB_P06_B_CHECKOUT (B's checkout)"; return 1; }
  refA="$(git -C "$ROOT" symbolic-ref -q HEAD)" && refB="$(git -C "$co" symbolic-ref -q HEAD)" || { echo "A and B checkouts must be on branches"; return 1; }
  idA="$(go run ./ops/wslabctl env-id -repository-key "$P06_KEY" -ref "$refA")" && idB="$(go run ./ops/wslabctl env-id -repository-key "$P06_KEY" -ref "$refB")" || return 1
  [[ "$idA" != "$idB" ]] || return 1
  printf 'A %s %s\nB %s %s\n' "$idA" "$refA" "$idB" "$refB" >"$d/peers.txt"
  start="$(date +%s)"
  fresh_inspect "$idA" >"$d/inspection-a.txt" 2>&1; local ia=$?
  fresh_inspect "$idB" >"$d/inspection-b.txt" 2>&1; local ib=$?
  check P06-FR-01 "storage inspection succeeded and found nothing of A or B (record absent or deleted; no container, volume, network or private directory)" fresh/inspection-a.txt \
    bash -c '[[ $1 == 0 && $2 == 0 ]]' _ "$ia" "$ib" || return 1
  fresh_create a "$ROOT" "$idA" "$refA" && fresh_create b "$co" "$idB" "$refB" || return 1
  P06_A="$idA" P06_B="$idB"
  for e in "$idA" "$idB"; do
    docker volume ls -q --filter "label=com.docker.compose.project=wslab-$e" | xargs -r docker volume inspect -f '{{.Name}} {{.CreatedAt}}'
  done >"$d/volumes-created.txt"
  check P06-FR-02 "A and B created by this run: active generation 1, new incarnation, every volume created after the run started" fresh/state-a.json \
    bash -c 'd="$1" start="$2"; for s in a b; do jq -e "select(.phase == \"active\" and .generation == 1 and .incarnation >= 1)" "$d/state-$s.json" >/dev/null || exit 1; done &&
      [[ "$(wc -l <"$d/volumes-created.txt")" -ge 4 ]] && while read -r _ c; do (( $(date -d "$c" +%s) >= start )) || exit 1; done <"$d/volumes-created.txt"' _ "$d" "$start"
  echo "fresh peers A=$P06_A B=$P06_B" >>"$OUT/run.txt"
}
