# shellcheck shell=bash
# Shared functions of the WSLAB-P06 acceptance harness
# (ops/evidence/p06-evidence.sh). Sourced, never run.
#
# Accounting: every command runs through `step`, which records its own exit
# code in commands.tsv. Every acceptance check runs through `check`, which
# records pass/fail in checks.tsv together with an evidence file that must
# exist and be non-empty: a check that is skipped, has no evidence or whose
# evidence is empty fails the run (see `manifest_verdict`).

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }
utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# step <name> <command...>: runs a command, logs its output to
# $OUT/<scenario>/<name>.log and returns the command's own exit code.
step() {
  local name="$1"; shift
  local start rc log="$OUT/$SCENARIO/$name.log"
  freeze_check "$name"
  mkdir -p "${log%/*}"
  start=$(date +%s)
  echo "### $(now) \$ $*" >>"$log"
  "$@" 2>&1 | strip >>"$log"
  rc=${PIPESTATUS[0]}
  printf '%s\t%s\t%s\t%s\t%s\n' "$SCENARIO" "$name" "$*" "$rc" "$(($(date +%s) - start))" >>"$OUT/commands.tsv"
  echo "### exit=$rc" >>"$log"
  printf '  %-40s exit=%s\n' "$SCENARIO/$name" "$rc"
  return "$rc"
}

# expect_rc <want> <name> <command...>: a step whose exit code must be want
# (refusals are expected non-zero exits). Returns 0 when it matched.
expect_rc() {
  local want="$1" name="$2" rc; shift 2
  step "$name" "$@"; rc=$?
  printf 'expected exit %s, observed %s\n' "$want" "$rc" >>"$OUT/$SCENARIO/$name.log"
  [[ "$rc" == "$want" ]]
}

# check <id> <description> <evidence-file> <command...>: an acceptance
# check. The command's success is the verdict; the evidence file (relative
# to $OUT) must exist and be non-empty afterwards.
check() {
  local id="$1" desc="$2" ev="$3" status=pass; shift 3
  freeze_check "check $id"
  if ! "$@" >>"$OUT/$SCENARIO/checks.log" 2>&1; then status=fail; fi
  if [[ ! -s "$OUT/$ev" ]]; then status=fail; desc="$desc [evidence missing or empty: $ev]"; fi
  printf '%s\t%s\t%s\t%s\t%s\n' "$id" "$SCENARIO" "$status" "$ev" "$desc" >>"$OUT/checks.tsv"
  printf '  [%s] %-12s %s\n' "$status" "$id" "$desc"
  [[ "$status" == pass ]]
}

# manifest_verdict <manifest>: every required check id appears in
# checks.tsv, exactly with status pass, and no other check failed. Missing
# ids count as skipped and fail the run.
manifest_verdict() {
  local manifest="$1" id bad=0
  while read -r id _; do
    [[ -z "$id" || "$id" == \#* ]] && continue
    if ! awk -F'\t' -v id="$id" '$1 == id {seen=1; if ($3 != "pass") bad=1} END {exit !(seen && !bad)}' "$OUT/checks.tsv"; then
      echo "required check $id: missing (skipped) or failed"; bad=1
    fi
  done <"$manifest"
  awk -F'\t' '$3 != "pass" {print "failed check: " $1 " (" $2 "): " $5; bad=1} END {exit bad}' "$OUT/checks.tsv" || bad=1
  return "$bad"
}

# ---------------------------------------------------------------- source freeze

# The run starts from a committed tree (artifacts/ excluded) and freezes the
# harness, the source revision and the tree state: a change ends the attempt
# (exit 98) and keeps its partial output.
fingerprint() {
  printf '%s %s %s' "$(cat "$ROOT"/ops/evidence/p06-evidence.sh "$ROOT"/ops/evidence/p06/*.sh | sha256sum | cut -d' ' -f1)" \
    "$(git -C "$ROOT" rev-parse HEAD)" \
    "$(git -C "$ROOT" status --porcelain --untracked-files=all -- . ':(exclude)artifacts' | sha256sum | cut -d' ' -f1)"
}
freeze_check() {
  [[ -z "${FREEZE:-}" || "$(fingerprint)" == "$FREEZE" ]] && return 0
  printf '%s\t%s\t%s\t%s\t%s\n' "$SCENARIO" "$1" "source-freeze check" 98 0 >>"$OUT/commands.tsv"
  echo "ABORT at $1: the harness or the source changed during the run; attempt ended, output kept in $OUT"
  exit 98
}

# ---------------------------------------------------------------- events

# event <file> <key> <id> <type> <ref> [revision] [release] [generation] [incarnation]
event() {
  local file="$1" key="$2" id="$3" type="$4" ref="$5" rev="${6:-}" rel="${7:-}" gen="${8:-0}" inc="${9:-0}"
  jq -n --arg id "$id" --arg t "$type" --arg key "$key" --arg ref "$ref" --arg rev "$rev" --arg rel "$rel" \
    --argjson g "$gen" --argjson i "$inc" --arg at "$(utc)" \
    '{schema:"wslab.lifecycle-event/v1", eventId:$id, type:$t, repositoryKey:$key, ref:$ref, occurredAt:$at}
     + (if $rev != "" then {revision:$rev} else {} end) + (if $rel != "" then {release:$rel} else {} end)
     + (if $g > 0 then {expectedGeneration:$g} else {} end) + (if $i > 0 then {incarnation:$i} else {} end)' >"$file"
}

# ---------------------------------------------------------------- disposable Git fixture

# The fixture is a disposable clone of the frozen source with its own
# ledger, scope (compose projects wslab-<scope>--<id>) and repository key
# github:0 (WSLAB_FIXTURE=1). Its `main` branch is a fixture-main made from
# the frozen revision: it is never the real main and is never pushed.
# Only the CA is shared (symlink, read-only use) so that the access
# selector serves the same trusted root.
fx_init() {
  FX_SCOPE="$1" FX="$2"
  [[ ! -e "$FX" ]] || { echo "fixture path $FX exists; refusing to adopt it"; return 1; }
  git clone -q --no-local "$ROOT" "$FX" || return 1
  git -C "$FX" remote remove origin
  git -C "$FX" config user.name "WSLAB lifecycle fixture"
  git -C "$FX" config user.email "fixture@wslab.invalid"
  git -C "$FX" switch -q -C main "$(git -C "$ROOT" rev-parse HEAD)" || return 1
  # One marker commit (docs/ is a build input): fixture-main never has the
  # frozen source's content, so its release id and image tags cannot
  # collide with a real build of that source in the shared Docker daemon.
  mkdir -p "$FX/docs/fixture" &&
    printf 'Fixture main of %s (disposable; never pushed).\n' "${RUN:-a P06 run}" >"$FX/docs/fixture/fixture-main.md" &&
    git -C "$FX" add docs/fixture && git -C "$FX" commit -q -m "test(docs): mark the lifecycle fixture main" || return 1
  mkdir -p "$FX/artifacts/private" && ln -s "$ROOT/artifacts/private/ca" "$FX/artifacts/private/ca"
  printf 'fixture %s scope %s from %s at %s (fixture-main %s = frozen %s + marker)\n' "$FX" "$FX_SCOPE" "$ROOT" "$(utc)" \
    "$(git -C "$FX" rev-parse HEAD)" "$(git -C "$ROOT" rev-parse HEAD)" >>"$OUT/fixture-inventory.txt"
}

# fx <command...>: runs a command inside the fixture scope.
fx() { (cd "$FX" && WSLAB_SCOPE="$FX_SCOPE" WSLAB_FIXTURE=1 "$@"); }

# fx_commit <branch> <from> <marker>: a fixture branch whose content differs
# (docs/ is a build input), so it gets its own release id.
fx_commit() {
  local branch="$1" from="$2" marker="$3"
  git -C "$FX" switch -q -C "$branch" "$from" || return 1
  mkdir -p "$FX/docs/fixture"
  printf 'Lifecycle fixture content %s (disposable; never pushed).\n' "$marker" >"$FX/docs/fixture/$marker.md"
  git -C "$FX" add docs/fixture && git -C "$FX" commit -q -m "test(docs): add lifecycle fixture content $marker" || return 1
  git -C "$FX" rev-parse HEAD
}

# fx_build: builds the fixture's checked-out source; prints the release id.
fx_build() {
  fx make build >"$OUT/$SCENARIO/build-$(git -C "$FX" rev-parse --short HEAD).log" 2>&1 || return 1
  sed -n 's/^WSLAB_RELEASE_ID=//p' "$FX/artifacts/private/build/build.env"
}

# fx_ctl <args...>: the fixture's wslabctl (exit codes preserved).
fx_ctl() { fx bash -c 'go build -o artifacts/private/bin/wslabctl ./ops/wslabctl && exec artifacts/private/bin/wslabctl "$@"' _ "$@"; }

# fx_state <id> <jq-filter>: a field of the fixture ledger's state.
fx_state() { jq -r "$2" "$FX/artifacts/private/lifecycle/envs/$1.json"; }

# env_id_for <ref>: the preview id the fixture ledger assigned to ref.
env_id_for() {
  local f
  for f in "$FX"/artifacts/private/lifecycle/envs/*.json; do
    [[ -e "$f" ]] || continue
    [[ "$(jq -r .ref "$f")" == "$1" ]] && { jq -r .id "$f"; return 0; }
  done
  return 1
}

# project_containers <project>: names and owner tokens of a project's
# containers (running or not).
project_containers() {
  docker ps -a --filter "label=com.docker.compose.project=$1" --format '{{.Names}} {{.Label "dev.wslab.owner.token"}} {{.State}}' | sort
}

# The access selector's current target (empty when none), and its
# restoration after a scenario that selected a fixture runtime.
# access_now: the compose project the access selector targets (empty if none).
access_now() { docker inspect -f '{{index .Config.Labels "dev.wslab.access.project"}}' wslab-access 2>/dev/null; }
# access_restore <project>: selects it again through the checkout that owns
# it: the fixture's for wslab-<scope>--<id>, this checkout's otherwise.
access_restore() {
  [[ -n "$1" && "$(access_now)" != "$1" ]] || return 0
  local id="${1#wslab-}"
  if [[ -n "${FX_SCOPE:-}" && "$id" == "$FX_SCOPE--"* ]]; then
    step access-restore fx env ENV="${id#"$FX_SCOPE--"}" bash ops/wslab.sh access
  else
    step access-restore env ENV="$id" bash "$ROOT/ops/wslab.sh" access
  fi
}
