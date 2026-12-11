#!/usr/bin/env bash
# Reproducible WSLAB-P06 local acceptance procedure (`make
# test-local-acceptance`). Scenarios live in ops/evidence/p06/*.sh; each
# acceptance check records pass/fail and a non-empty evidence file in
# checks.tsv, and the run passes only when every check of the scenario
# manifest (ops/evidence/p06/manifest.txt) passed: a missing check is a
# skipped check and fails the run, as does empty or missing evidence.
#
#   ops/evidence/p06-evidence.sh [--fresh | --retained] [--scenario <name>]... [--dispose] [--self-test]
#
# Modes (final acceptance runs both on the same frozen commit):
#   --fresh     the run first creates its own peers A and B from storage
#               that a successful inspection found absent (scenario fresh),
#               then runs every scenario against them.
#   --retained  upgrade and preservation of a recorded legacy local
#               environment (scenario retained), then recovery and
#               isolation on the existing peers WSLAB_P06_A and WSLAB_P06_B.
#   neither     development run of every scenario on WSLAB_P06_A/B.
#
# Output: ${WSLAB_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/WSLAB-P06}/run-<utc>/
# The run starts only from a committed source tree (exit 97 otherwise;
# artifacts/ excluded); the harness, the revision and the tree are frozen
# for the run (exit 98 on change, partial output kept). Without --scenario
# every scenario runs and the whole manifest is required; with --scenario
# only the manifest lines of the selected scenarios are required, and the
# run is labelled partial.
#
# Peers: the recovery, isolation, build-selection and suites scenarios use
# two real managed previews of this checkout, WSLAB_P06_A (the consolidated
# source) and WSLAB_P06_B; build-selection also needs B's checkout
# (WSLAB_P06_B_CHECKOUT, a worktree on B's local-only branch).
#
# Fixtures: the lifecycle and candidate scenarios work in a disposable Git
# fixture (a clone of the frozen source under $WSLAB_FIXTURE_ROOT, default
# /tmp/wslab-p06-fixture, scope p06fx, repository key github:0). Its
# inventory is recorded in fixture-inventory.txt; it is removed only by
# the planned disposal at the end of a run (`--dispose`), never implicitly.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
# shellcheck source=ops/evidence/p06/lib.sh
source ops/evidence/p06/lib.sh
for f in ops/evidence/p06/[a-z]*.sh; do
  [[ "$f" == */lib.sh ]] || source "$f" # shellcheck disable=SC1090
done

SCENARIOS=() SELF_TEST=0 MODE=development DISPOSE=0
while (($#)); do
  case "$1" in
    --scenario) SCENARIOS+=("${2:?--scenario needs a name}"); shift 2 ;;
    --fresh) MODE=fresh; shift ;;
    --retained) MODE=retained; shift ;;
    --dispose) DISPOSE=1; shift ;;
    --self-test) SELF_TEST=1; shift ;;
    *) echo "usage: p06-evidence.sh [--fresh | --retained] [--scenario <name>]... [--dispose] [--self-test]"; exit 2 ;;
  esac
done
ALL_SCENARIOS=(recovery isolation build-selection suites candidate lifecycle main-protection)
case "$MODE" in
  fresh) ALL_SCENARIOS=(fresh "${ALL_SCENARIOS[@]}") ;;
  retained) ALL_SCENARIOS=(retained recovery isolation) ;;
esac
PARTIAL=0
if ((${#SCENARIOS[@]} == 0)); then SCENARIOS=("${ALL_SCENARIOS[@]}"); else PARTIAL=1; fi

MANIFEST_SRC="$ROOT/ops/evidence/p06/manifest.txt"

if ((SELF_TEST)); then
  OUT="$(mktemp -d)"; trap 'rm -rf "$OUT"' EXIT
  SCENARIO=self; mkdir -p "$OUT/self"; : >"$OUT/checks.tsv"
  printf 'evidence\n' >"$OUT/self/ev.txt"
  check T-1 "passing check with evidence" self/ev.txt true >/dev/null || { echo "self-test FAIL: a passing check failed"; exit 1; }
  check T-2 "failing command" self/ev.txt false >/dev/null && { echo "self-test FAIL: a failing check passed"; exit 1; }
  : >"$OUT/self/empty.txt"
  check T-3 "empty evidence" self/empty.txt true >/dev/null && { echo "self-test FAIL: empty evidence passed"; exit 1; }
  check T-4 "missing evidence" self/none.txt true >/dev/null && { echo "self-test FAIL: missing evidence passed"; exit 1; }
  printf 'T-1 a\nT-9 skipped\n' >"$OUT/m.txt"
  : >"$OUT/checks.tsv"; check T-1 "ok" self/ev.txt true >/dev/null
  manifest_verdict "$OUT/m.txt" >/dev/null && { echo "self-test FAIL: a skipped (absent) check passed the manifest"; exit 1; }
  printf 'T-1 a\n' >"$OUT/m.txt"
  manifest_verdict "$OUT/m.txt" >/dev/null || { echo "self-test FAIL: a complete manifest failed"; exit 1; }
  step rc7 bash -c 'exit 7' >/dev/null; [[ $? == 7 ]] || { echo "self-test FAIL: step hid an exit code"; exit 1; }
  expect_rc 4 rc4 bash -c 'exit 4' >/dev/null || { echo "self-test FAIL: an expected exit was not accepted"; exit 1; }
  expect_rc 4 rc0 true >/dev/null && { echo "self-test FAIL: an unexpected success was accepted"; exit 1; }
  echo "self-test OK"; exit 0
fi

if [[ -n "$(git status --porcelain --untracked-files=all -- . ':(exclude)artifacts')" ]]; then
  echo "refusing to run: the source tree has uncommitted changes (commit first; artifacts/ excluded)"; exit 97
fi
FREEZE="$(fingerprint)"
RUN="run-$(date -u +%Y%m%dT%H%M%SZ)-$MODE"
OUT="${WSLAB_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/WSLAB-P06}/$RUN"
mkdir -p "$OUT"; OUT="$(cd "$OUT" && pwd)"
: >"$OUT/checks.tsv"; printf 'scenario\tname\tcommand\texit\tseconds\n' >"$OUT/commands.tsv"
{
  echo "run $RUN started $(utc) ($(now))"
  echo "source $(git rev-parse HEAD) ($(git rev-parse --abbrev-ref HEAD)); harness digest ${FREEZE%% *}"
  echo "mode $MODE; scenarios ${SCENARIOS[*]}$( ((PARTIAL)) && echo ' (partial run)')"
  echo "docker $(docker version -f '{{.Server.Version}}' 2>/dev/null); compose $(docker compose version --short 2>/dev/null)"
  echo "memory available $(awk '/MemAvailable/ {print int($2/1024) " MiB"}' /proc/meminfo)"
} >"$OUT/run.txt"
# Required checks: the manifest lines of the selected scenarios.
awk -v s=" ${SCENARIOS[*]} " '$0 !~ /^#/ && NF >= 2 && index(s, " " $2 " ")' "$MANIFEST_SRC" >"$OUT/manifest.txt"

# Finite local admission for this run: two real previews, the fixture main
# and one fixture preview or staging (P06 §5.4 profile plus the fixture
# drill slot), recorded with the host headroom.
export WSLAB_MAX_RUNTIMES="${WSLAB_MAX_RUNTIMES:-4}"
echo "admission WSLAB_MAX_RUNTIMES=$WSLAB_MAX_RUNTIMES; cpus $(nproc); memory total $(awk '/MemTotal/ {print int($2/1024) " MiB"}' /proc/meminfo); disk free $(df -h --output=avail "$ROOT" | tail -1 | tr -d ' ')" >>"$OUT/run.txt"

FX_ROOT="${WSLAB_FIXTURE_ROOT:-/tmp/wslab-p06-fixture}"
FX_SCOPE=p06fx
need_fixture() {
  [[ -n "${FX:-}" ]] && return 0
  SCENARIO=fixture; mkdir -p "$OUT/fixture"
  step init fx_init "$FX_SCOPE" "$FX_ROOT/$RUN"
  FX="$FX_ROOT/$RUN"
}

# The two real managed previews of the run (WSLAB_P06_A, WSLAB_P06_B): both
# must be active lifecycle records of this checkout; missing peers fail.
P06_KEY="github:1485075807"
need_peers() {
  [[ -n "${PEERS_OK:-}" ]] && return 0
  P06_A="${P06_A:-${WSLAB_P06_A:-}}" P06_B="${P06_B:-${WSLAB_P06_B:-}}"
  local e
  for e in "$P06_A" "$P06_B"; do
    [[ -n "$e" && "$(jq -r .phase "artifacts/private/lifecycle/envs/$e.json" 2>/dev/null)" == active ]] ||
      { echo "WSLAB_P06_A and WSLAB_P06_B must name two active managed previews (got '${e}')"; return 1; }
  done
  [[ "$P06_A" != "$P06_B" ]] || { echo "WSLAB_P06_A and WSLAB_P06_B must differ"; return 1; }
  echo "peers A=$P06_A B=$P06_B" >>"$OUT/run.txt"
  PEERS_OK=1
}

for s in "${SCENARIOS[@]}"; do
  echo "== scenario $s ($(now))"
  case "$s" in
    fresh) scenario_fresh || { echo "fresh peers not created: run ended"; break; } ;;
    retained) scenario_retained ;;
    lifecycle) need_fixture && scenario_lifecycle ;;
    recovery) need_peers && scenario_recovery ;;
    isolation) need_peers && scenario_isolation ;;
    build-selection) need_peers && scenario_build_selection ;;
    suites) need_peers && scenario_suites ;;
    candidate) need_fixture && scenario_candidate ;;
    main-protection) need_fixture && scenario_main_protection ;;
    *) echo "unknown scenario $s"; exit 2 ;;
  esac
done

# Planned fixture disposal, only when asked (--dispose) and only of this
# run's own fixture; its check joins the verdict.
if ((DISPOSE)) && [[ -n "${FX:-}" ]]; then echo "== fixture disposal ($(now))"; scenario_dispose; fi

SCENARIO=verdict
if manifest_verdict "$OUT/manifest.txt" >"$OUT/verdict.txt" 2>&1; then
  echo "PASS $( ((PARTIAL)) && echo '(partial run)') $(utc)" >>"$OUT/verdict.txt"; echo "verdict: PASS ($OUT)"; exit 0
fi
echo "FAIL $(utc)" >>"$OUT/verdict.txt"; cat "$OUT/verdict.txt"; exit 1
