#!/usr/bin/env bash
# Remote journeys of a running cloud application environment (WSLAB-P08,
# P08-A09/A10): the existing browser suite (tests/e2e) and the real MCP client
# suite (tests/mcp) against the environment's public HTTPS host, with the
# study's publicly trusted certificate and no certificate override.
#
#   ops/gcp/remote-journeys.sh <environment id> e2e [playwright args...]
#   ops/gcp/remote-journeys.sh <environment id> mcp [go test args...]
#   ops/gcp/remote-journeys.sh <environment id> workflows [go test args...]
#   ops/gcp/remote-journeys.sh main live
#
# The environment must be active in this operator's lifecycle ledger; its
# realization gives the public entry, the kind and the exact build binding
# the status page must show, and the identity fixtures the engine seeded are
# the only passwords used (typed into Keycloak's login form, never printed).
# main is promoted by a reviewed change, not created by the engine: its
# record is config/environments/cloud/main.yaml, its binding the one this
# ledger bound for that record's release, and its fixtures come from
# `wslabinfra lifecycle -op seed -env main`.
#
# WSLAB_FOREIGN_ENV=<id> names a second active environment of this ledger
# whose genuine tokens the selected one must refuse (P02-A09, MCP token
# boundaries); its tenant-a-operator signs in on its own host. Without it the
# suites that need a foreign realm are not run, and the run says so.
#
# The MCP suite reads and changes fixture rows of the environment's own
# database through `kubectl exec` (KUBECONFIG of the study cluster;
# WSLAB_KUBECTL names another kubectl binary, e.g. kubectl.exe from WSL).
# Suites that stop local containers or read the local collector's file
# (outage, telemetry leak scan) are local only and are not selected here.
# The workflow suite (P08-A11, build tags mcp,workflows; WSLAB_WORKFLOWS_TEST_BIN
# for a prebuilt one) runs the expiry, approval-wait restart, scheduled
# engine restart and redelivery cases: it deletes the environment's worker pod
# and restarts its engine Deployment, so it is meant for an ephemeral
# environment, not main.
#
# live is the one bounded live model execution on main (owner decision D3,
# P08-C33): only tests/e2e/live-followup.spec.ts, with
# WSLAB_E2E_MODEL_MODE=vertex, while main's record selects mode vertex. It
# refuses any other environment, extra arguments and a second run (an
# earlier live run directory exists) unless WSLAB_LIVE_AGAIN=1 records the
# owner's approval of another paid run.
#
# Both suites log in from this one operator IP, and the study edge bans an IP
# that sends more than 30 login or token requests a minute (10 minutes, rule
# priority 1000 in infra/gcp/study/edge.tf). The suites keep at least
# WSLAB_LOGIN_INTERVAL_MS (default 10000) between their logins instead.
#
# Tools: bash, node and the tests/e2e workspace (pnpm install), a Playwright
# browser (WSLAB_E2E_CHANNEL, default chrome), and go for the MCP suite, or
# WSLAB_MCP_TEST_BIN, the suite built beforehand with
# `go test -c -tags mcp ./tests/mcp` for the platform it runs on (on Windows
# with Smart App Control: GOOS=linux, run in WSL). The results go to
# artifacts/private/gcp/journeys/<id>/<UTC time>/ (sanitized milestones and
# logs; no tokens, codes or passwords).
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

# native gives Windows programs started from Git Bash (node, Chrome) a path
# they can open; elsewhere it is the path itself.
native() { if command -v cygpath >/dev/null; then cygpath -m "$1"; else printf '%s' "$1"; fi; }

usage() { wslab_die "usage: remote-journeys.sh <environment id> e2e|mcp|workflows [args...] | main live"; }
[[ $# -ge 2 ]] || usage
id=$1 suite=$2
shift 2
[[ $id =~ ^(main|stg-[0-9a-f]{12}|pv-[a-z0-9-]+)$ ]] || wslab_die "invalid environment id $id"
[[ $suite == e2e || $suite == mcp || $suite == workflows || $suite == live ]] || usage
[[ $suite != workflows || $id != main ]] || wslab_die "the workflow suite restarts the engine: run it on an ephemeral environment"
if [[ $suite == live ]]; then
  [[ $id == main && $# -eq 0 ]] || wslab_die "the live model run is 'remote-journeys.sh main live', without arguments"
  [[ $(sed -n 's/^  mode: //p' "$WSLAB_ROOT/config/environments/cloud/main.yaml") == vertex ]] ||
    wslab_die "main's record does not select model mode vertex: no live run"
  if compgen -G "$WSLAB_PRIVATE/journeys/main/*-live" >/dev/null && [[ ${WSLAB_LIVE_AGAIN:-} != 1 ]]; then
    wslab_die "a live run of main already exists ($WSLAB_PRIVATE/journeys/main/*-live): another paid run needs the owner's approval (WSLAB_LIVE_AGAIN=1)"
  fi
fi

ledger=${WSLAB_LIFECYCLE_DIR:-$WSLAB_PRIVATE/lifecycle}

# env_facts <id>: kind, build binding, environment record and public entry
# of an active environment of this ledger, or of main, whose record is
# config/environments/cloud/main.yaml and whose binding is the one this
# ledger bound for the release that record names.
env_facts() {
  local state=$ledger/envs/$1.json kind phase real dir entry release
  if [[ $1 == main ]]; then
    dir=$WSLAB_ROOT/config/environments/cloud
    release=$(sed -n 's/^  releaseId: //p' "$dir/main.yaml")
    [[ -f $ledger/builds/$release.env ]] || wslab_die "main: release '$release' of its record is not bound in this ledger"
    printf '%s %s %s %s\n' main "$ledger/builds/$release.env" "$dir/main.yaml" https://main.wslab.tmp.site
    return
  fi
  [[ -f $state ]] || wslab_die "$1 is not in the lifecycle ledger ($state)"
  read -r kind phase real < <(node -e '
    const s = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
    console.log(s.kind, s.phase, s.realization || "-");' "$(native "$state")")
  [[ $phase == active ]] || wslab_die "$1 is $phase, not active"
  dir=$ledger/realizations/$1/$real
  [[ -f $dir/binding.env && -f $dir/environment.yaml ]] || wslab_die "$1: realization $real is incomplete ($dir)"
  entry=$(sed -n 's/^  entry: //p' "$dir/environment.yaml")
  [[ $entry == "https://$1.wslab.tmp.site" ]] || wslab_die "$1: unexpected public entry '$entry'"
  printf '%s %s %s %s\n' "$kind" "$dir/binding.env" "$dir/environment.yaml" "$entry"
}

read -r kind binding record entry < <(env_facts "$id")
fixtures=$WSLAB_PRIVATE/environments/$id/identity-fixtures
[[ -s $fixtures/tenant-a-operator ]] || wslab_die "$id: no identity fixtures in $fixtures"

foreign_args=()
if [[ -n ${WSLAB_FOREIGN_ENV:-} ]]; then
  [[ $WSLAB_FOREIGN_ENV != "$id" ]] || wslab_die "the foreign environment must differ from $id"
  read -r _ _ _ fentry < <(env_facts "$WSLAB_FOREIGN_ENV")
  ffixtures=$WSLAB_PRIVATE/environments/$WSLAB_FOREIGN_ENV/identity-fixtures
  [[ -s $ffixtures/tenant-a-operator ]] || wslab_die "$WSLAB_FOREIGN_ENV: no identity fixtures"
  foreign_args=(WSLAB_FOREIGN_ENTRY_URL="$fentry" WSLAB_FOREIGN_PERSONA=tenant-a-operator
    WSLAB_FOREIGN_PASSWORD_DIR="$(native "$ffixtures")")
fi

export WSLAB_LOGIN_INTERVAL_MS=${WSLAB_LOGIN_INTERVAL_MS:-10000}

out=$WSLAB_PRIVATE/journeys/$id/$(date -u +%Y%m%dT%H%M%SZ)-$suite
mkdir -p "$out"
{
  echo "environment=$id kind=$kind entry=$entry"
  echo "binding=$binding record=$record foreign=${WSLAB_FOREIGN_ENV:-none} login_interval_ms=$WSLAB_LOGIN_INTERVAL_MS"
  echo "source=$(git -C "$WSLAB_ROOT" rev-parse HEAD) tree=$(git -C "$WSLAB_ROOT" status --porcelain | wc -l | tr -d ' ') changed paths"
  echo "started=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
} >"$out/run.txt"
wslab_log "$suite journeys of $id ($kind) at $entry; results in $out"

status=0
case $suite in
  e2e)
    specs=(status.spec.ts auth.spec.ts session-lifecycle.spec.ts followups.spec.ts)
    [[ -n ${WSLAB_FOREIGN_ENV:-} ]] && specs+=(foreign-realm.spec.ts)
    (cd "$WSLAB_ROOT/tests/e2e" && env WSLAB_ENTRY_URL="$entry" WSLAB_ENV_ID="$id" WSLAB_ENV_KIND="$kind" \
      WSLAB_RUNTIME_TARGET=gke WSLAB_BUILD_ENV="$(native "$binding")" \
      WSLAB_FIXTURE_PASSWORD_DIR="$(native "$fixtures")" \
      WSLAB_FOREIGN_ENV="${WSLAB_FOREIGN_ENV:-}" "${foreign_args[@]}" \
      WSLAB_E2E_SCREENSHOT="$(native "$out/status-page.png")" \
      node node_modules/@playwright/test/cli.js test "${specs[@]}" "$@") >"$out/e2e.log" 2>&1 || status=$?
    ;;
  live)
    (cd "$WSLAB_ROOT/tests/e2e" && env WSLAB_ENTRY_URL="$entry" WSLAB_ENV_ID="$id" WSLAB_ENV_KIND="$kind" \
      WSLAB_RUNTIME_TARGET=gke WSLAB_BUILD_ENV="$(native "$binding")" \
      WSLAB_FIXTURE_PASSWORD_DIR="$(native "$fixtures")" WSLAB_E2E_MODEL_MODE=vertex \
      node node_modules/@playwright/test/cli.js test live-followup.spec.ts --retries=0 --workers=1) >"$out/live.log" 2>&1 || status=$?
    ;;
  mcp)
    tests='TestRealClientJourney|TestRealClientFollowupJourney|TestMCPRequestApprovedInBrowser|TestPolicyParityAndConcealment'
    tests+='|TestRevocationAndMissingAction|TestForgedAuthorityAndApproval|TestConcurrentPrincipals|TestProtocolAndEdge|TestOAuthNegatives'
    [[ -n ${WSLAB_FOREIGN_ENV:-} ]] && tests+='|TestTokenBoundaries'
    # A prebuilt suite runs in its package directory, as go test runs it.
    run=(go test -count=1 -tags mcp -run "^($tests)\$" ./tests/mcp/ -v)
    dir=$WSLAB_ROOT
    if [[ -n ${WSLAB_MCP_TEST_BIN:-} ]]; then
      run=("$WSLAB_MCP_TEST_BIN" -test.count=1 -test.run "^($tests)\$" -test.v)
      dir=$WSLAB_ROOT/tests/mcp
    fi
    (cd "$dir" && env WSLAB_ENTRY_URL="$entry" WSLAB_ENV_ID="$id" WSLAB_ENV_FILE="$(native "$record")" \
      WSLAB_FIXTURE_PASSWORD_DIR="$(native "$fixtures")" WSLAB_KUBE_NAMESPACE="wslab-$id" WSLAB_MCP_OUT="$(native "$out")" \
      WSLAB_FOREIGN_ENV="${WSLAB_FOREIGN_ENV:-}" "${foreign_args[@]}" \
      "${run[@]}" "$@") >"$out/mcp.log" 2>&1 || status=$?
    ;;
  workflows)
    tests='TestWorkflowAExpiryStart|TestWorkflowApprovalWaitRestart|TestWorkflowScheduledEngineRestart'
    tests+='|TestWorkflowRedeliveryAfterCompletion|TestWorkflowZRealExpiry'
    run=(go test -count=1 -tags mcp,workflows -timeout 30m -run "^($tests)\$" ./tests/mcp/ -v)
    dir=$WSLAB_ROOT
    if [[ -n ${WSLAB_WORKFLOWS_TEST_BIN:-} ]]; then
      run=("$WSLAB_WORKFLOWS_TEST_BIN" -test.count=1 -test.timeout 30m -test.run "^($tests)\$" -test.v)
      dir=$WSLAB_ROOT/tests/mcp
    fi
    (cd "$dir" && env WSLAB_ENTRY_URL="$entry" WSLAB_ENV_ID="$id" WSLAB_ENV_FILE="$(native "$record")" \
      WSLAB_FIXTURE_PASSWORD_DIR="$(native "$fixtures")" WSLAB_KUBE_NAMESPACE="wslab-$id" WSLAB_MCP_OUT="$(native "$out")" \
      "${run[@]}" "$@") >"$out/workflows.log" 2>&1 || status=$?
    ;;
esac
[[ -n ${WSLAB_FOREIGN_ENV:-} ]] || echo "not run: foreign-environment checks (set WSLAB_FOREIGN_ENV)" >>"$out/run.txt"
echo "finished=$(date -u +%Y-%m-%dT%H:%M:%SZ) exit=$status" >>"$out/run.txt"
wslab_log "$suite journeys of $id exited $status (log $out/$suite.log)"
exit "$status"
