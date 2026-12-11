# shellcheck shell=bash
# Remote evidence runner of WSLAB-P08 (prompt section 8). Sourced, never
# run. One run observes one environment for a planned list of checks of
# ops/evidence/p08/manifest.txt:
#
#   source ops/evidence/p08/lib.sh
#   p08_begin <scope> <environment id|-> <planned check id>...
#   step <name> <command...>                  # a command, its own exit code recorded
#   expect_rc <want> <name> <command...>      # a refusal: the exit code must be want
#   check <id> <scope> <artifact> <note> <command...>
#   p08_end                                    # verdict; returns 0 only on PASS
#
# Identity of the run (run.txt): the frozen source and tree state, the
# harness hash, P08_RELEASE (main-<12 hex>) with the sha256 of
# P08_DESCRIPTOR (the published descriptor file), the environment with its
# kind and incarnation from the operator's lifecycle ledger, P08_GITOPS (the
# desired-state revision), the project, cluster and namespace, P08_MODEL
# (mock|live) and P08_MODE (real, or fixture/dry-run, which no remote check
# accepts). A change of the source or harness during the run ends it
# (exit 98, labelled PARTIAL).
#
# Output: ${WSLAB_P08_EVIDENCE:-artifacts/evidence/v0.1.0/WSLAB-P08}/<scope>/<UTC run id>/
# with run.txt, commands.tsv, checks.tsv, verdict.txt and the step logs. A run
# whose files match a credential pattern is moved to
# artifacts/private/evidence-quarantine/ and fails: evidence is scanned
# before it can be published. The accounting of all runs is
# `wslabinfra evidence -manifest ops/evidence/p08/manifest.txt
# -checks <root>/checks.tsv -releases <root>/releases.tsv` (VerifyRunEvidence).

P08_ROOT=${WSLAB_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}

p08_utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# The credential patterns of internal/platform/cloud/evidence_run.go: tokens
# and keys (case-sensitive), assigned passwords and client secrets (any case).
P08_TOKENS='-----BEGIN [A-Z ]*PRIVATE KEY-----|ya29\.[0-9A-Za-z_-]{20,}|AIza[0-9A-Za-z_-]{35}|gh[pousr]_[0-9A-Za-z]{30,}|github_pat_[0-9A-Za-z_]{30,}|eyJ[0-9A-Za-z_-]{8,}\.eyJ[0-9A-Za-z_-]{8,}\.[0-9A-Za-z_-]{8,}'
P08_ASSIGNED='(password|passwd|client_secret|secret_key)["'"'"']?[[:space:]]*[:=][[:space:]]*["'"'"']?[^[:space:]"'"'"'*<>$[{]{6,}'

p08_fingerprint() {
  printf '%s %s %s' "$(cat "${BASH_SOURCE[0]}" "${P08_SCRIPT:-/dev/null}" | sha256sum | cut -d' ' -f1)" \
    "$(git -C "$P08_ROOT" rev-parse HEAD)" \
    "$(git -C "$P08_ROOT" status --porcelain --untracked-files=all -- . ':(exclude)artifacts' | sha256sum | cut -d' ' -f1)"
}

p08_freeze_check() {
  [[ "$(p08_fingerprint)" == "$P08_FREEZE" ]] && return 0
  printf '%s\t%s\t%s\t%s\t%s\n' "$P08_SCOPE" "$1" "source-freeze check" 98 0 >>"$OUT/commands.tsv"
  echo "ABORT at $1: the harness or the source changed during the run; output kept in $OUT" >&2
  p08_finish PARTIAL
  exit 98
}

# p08_begin <scope> <environment id|-> <planned check id>...
p08_begin() {
  local scope=$1 env=$2 kind=- inc=- desc=- state
  shift 2
  [[ $# -gt 0 ]] || { echo "p08_begin: no planned check" >&2; return 2; }
  P08_SCOPE=$scope
  OUT=${WSLAB_P08_EVIDENCE:-$P08_ROOT/artifacts/evidence/v0.1.0/WSLAB-P08}/$scope/$(date -u +%Y%m%dT%H%M%SZ)
  mkdir -p "$OUT" || return
  : >"$OUT/commands.tsv"
  printf 'check\tscope\tstatus\tartifact\tnote\n' >"$OUT/checks.tsv"
  P08_FREEZE=$(p08_fingerprint)
  state=${WSLAB_LIFECYCLE_DIR:-$P08_ROOT/artifacts/private/gcp/lifecycle}/envs/$env.json
  if [[ -f $state ]]; then
    kind=$(sed -n 's/.*"kind": *"\([a-z]*\)".*/\1/p' "$state" | head -1)
    inc=$(sed -n 's/.*"incarnation": *\([0-9]*\).*/\1/p' "$state" | head -1)
  elif [[ $env == main ]]; then
    kind=main
  fi
  [[ -n ${P08_DESCRIPTOR:-} ]] && desc=$(sha256sum <"$P08_DESCRIPTOR" | cut -d' ' -f1)
  local tree=clean
  [[ -z $(git -C "$P08_ROOT" status --porcelain --untracked-files=all -- . ':(exclude)artifacts') ]] || tree=dirty
  {
    echo "run=$scope/${OUT##*/}"
    echo "scope=$scope"
    echo "mode=${P08_MODE:-real}"
    echo "source=$(git -C "$P08_ROOT" rev-parse HEAD)"
    echo "tree=$tree"
    echo "harness=${P08_FREEZE%% *}"
    echo "release=${P08_RELEASE:--}"
    echo "descriptor=$desc"
    echo "env=$env"
    echo "kind=${kind:--}"
    echo "incarnation=${inc:--}"
    echo "gitops=${P08_GITOPS:--}"
    echo "project=${WSLAB_PROJECT_ID:--}"
    echo "cluster=${P08_CLUSTER:-wslab-study}"
    echo "namespace=${P08_NAMESPACE:-wslab-$env}"
    echo "model=${P08_MODEL:--}"
    echo "tz=America/Sao_Paulo"
    echo "planned=$*"
    echo "started=$(p08_utc)"
  } >"$OUT/run.txt"
  echo "run $OUT"
}

# step <name> <command...>: output to <name>.log, which ends with the
# command's own exit status; returns that status.
step() {
  local name=$1 start rc log
  shift
  p08_freeze_check "$name"
  log=$OUT/$name.log
  start=$(date +%s)
  echo "### $(p08_utc) \$ $*" >>"$log"
  "$@" >>"$log" 2>&1
  rc=$?
  printf '%s\t%s\t%s\t%s\t%s\n' "$P08_SCOPE" "$name" "$*" "$rc" "$(($(date +%s) - start))" >>"$OUT/commands.tsv"
  echo "### exit=$rc" >>"$log"
  return "$rc"
}

# expect_rc <want> <name> <command...>: a step whose exit code must be want.
expect_rc() {
  local want=$1 name=$2 rc
  shift 2
  step "$name" "$@"
  rc=$?
  echo "expected exit $want, observed $rc" >>"$OUT/$name.expect"
  [[ $rc == "$want" ]]
}

# check <id> <scope> <artifact> <note> <command...>: the command's success
# is the verdict; the artifact (relative to the run) must exist and not be
# empty afterwards.
check() {
  local id=$1 scope=$2 artifact=$3 note=$4 status=pass
  shift 4
  p08_freeze_check "check $id"
  "$@" || status=fail
  if [[ ! -s $OUT/$artifact ]]; then
    status=fail
    note="$note [artifact missing or empty: $artifact]"
  fi
  printf '%s\t%s\t%s\t%s\t%s\n' "$id" "$scope" "$status" "$artifact" "$note" >>"$OUT/checks.tsv"
  printf '  [%s] %-10s %s\n' "$status" "$id" "$note"
  [[ $status == pass ]]
}

# block <id> <scope> <reason>: a planned check that could not run.
block() {
  printf '%s\t%s\t%s\t%s\t%s\n' "$1" "$2" blocked "" "$3" >>"$OUT/checks.tsv"
  printf '  [blocked] %-10s %s\n' "$1" "$3"
}

p08_finish() {
  echo "finished=$(p08_utc)" >>"$OUT/run.txt"
  echo "$1" >"$OUT/verdict.txt"
}

# p08_end: label the run by its rows (FAIL, BLOCKED, PARTIAL when a planned
# check is missing, else PASS), scan it for credentials and return 0 only
# for a clean PASS.
p08_end() {
  local verdict planned id hits q
  verdict=$(awk -F'\t' 'NR > 1 && $3 == "fail" {f = 1} NR > 1 && $3 == "blocked" {b = 1}
    END {print f ? "FAIL" : b ? "BLOCKED" : "PASS"}' "$OUT/checks.tsv")
  planned=$(sed -n 's/^planned=//p' "$OUT/run.txt")
  if [[ $verdict == PASS ]]; then
    for id in $planned; do
      awk -F'\t' -v id="$id" '$1 == id {found = 1} END {exit !found}' "$OUT/checks.tsv" || verdict=PARTIAL
    done
  fi
  hits=$({ grep -rnoE -- "$P08_TOKENS" "$OUT"; grep -rnoiE -- "$P08_ASSIGNED" "$OUT"; } 2>/dev/null | cut -d: -f1,2 | sort -u)
  if [[ -n $hits ]]; then
    verdict=FAIL
    p08_finish "$verdict"
    q=${WSLAB_P08_QUARANTINE:-$P08_ROOT/artifacts/private/evidence-quarantine}/$P08_SCOPE
    mkdir -p "$q" && mv "$OUT" "$q/"
    echo "REDACTION: credential patterns in (file:line, content not shown):" >&2
    printf '%s\n' "$hits" | sed "s#^$OUT/##" >&2
    echo "run moved to $q/${OUT##*/}; it is not evidence" >&2
    return 1
  fi
  p08_finish "$verdict"
  echo "verdict $verdict ($OUT)"
  [[ $verdict == PASS ]]
}
