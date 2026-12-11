# shellcheck shell=bash
# WSLAB-P06 scenario: the integrated regression suites on the consolidated
# source (preview A), with no hidden skips: every Go suite must report zero
# skipped tests, and the only Playwright tests skipped by `make test-e2e`
# are the two open-execution tests that the MCP suite drives itself
# (TestMCPRequestApprovedInBrowser, "2 passed"). Outage-only scenarios run
# here (WSLAB_E2E_OUTAGE=1, WSLAB_MCP_OUTAGE=1), and the cross-environment
# workflow probe targets B. Sourced by ops/evidence/p06-evidence.sh.

# go_suite_ok <log> <min-pass>: a `go test -v` log with ok, at least
# min-pass top-level passes and no failure or skip at any level.
go_suite_ok() {
  grep -q '^ok ' "$1" && ! grep -Eq -- '--- (FAIL|SKIP):' "$1" && [[ "$(grep -c -- '^--- PASS:' "$1")" -ge "$2" ]]
}

# quiet_since <env> <seconds>: waits until no application process of the
# environment started within the last <seconds> (Prometheus' 5-minute
# lookback would otherwise count series of replaced processes together
# with their successors in the cardinality check).
quiet_since() {
  local e="$1" want="$2" c newest=0 t
  for c in $(docker ps -q --filter "label=com.docker.compose.project=wslab-$e"); do
    t="$(date -d "$(docker inspect -f '{{.State.StartedAt}}' "$c")" +%s)"
    ((t > newest)) && newest=$t
  done
  t=$((newest + want - $(date +%s)))
  echo "newest process start $(date -u -d "@$newest" +%H:%M:%SZ); waiting ${t}s"
  ((t > 0)) && sleep "$t"
  return 0
}

scenario_suites() {
  SCENARIO=suites; local d="$OUT/$SCENARIO"; mkdir -p "$d"
  local A="$P06_A" B="$P06_B" prev_access tA tD
  prev_access="$(access_now)"
  step access-a env ENV="$A" bash "$ROOT/ops/wslab.sh" access
  step smoke-a env ENV="$A" bash "$ROOT/ops/wslab.sh" smoke
  tA="$(openssl rand -hex 16)" tD="$(openssl rand -hex 16)"
  step e2e-a env ENV="$A" WSLAB_E2E_OUTAGE=1 WSLAB_E2E_TRACE_ALLOWED="$tA" WSLAB_E2E_TRACE_DENIED="$tD" \
    WSLAB_E2E_SCREENSHOT="$d/status-page-a.png" bash "$ROOT/ops/wslab.sh" test-e2e
  step mcp-a env ENV="$A" WSLAB_MCP_OUTAGE=1 WSLAB_MCP_OUT="$d/mcp" bash "$ROOT/ops/wslab.sh" test-mcp
  step workflows-a env ENV="$A" WSLAB_PEER_PROJECT="wslab-$B" WSLAB_MCP_OUT="$d/workflows" bash "$ROOT/ops/wslab.sh" test-workflows
  step maestro-a env ENV="$A" WSLAB_MCP_OUT="$d/maestro" bash "$ROOT/ops/wslab.sh" test-maestro
  step quiet-a quiet_since "$A" 330
  step observability-a env ENV="$A" WSLAB_MCP_OUT="$d/observability" bash "$ROOT/ops/wslab.sh" test-observability
  step access-b env ENV="$B" bash "$ROOT/ops/wslab.sh" access
  step smoke-b env ENV="$B" bash "$ROOT/ops/wslab.sh" smoke
  access_restore "$prev_access"

  check P06-SU-01 "smoke passes on A and B (no skips)" suites/smoke-a.log \
    bash -c 'for f in "$@"; do grep -q "^ok " "$f" && ! grep -Eq -- "--- (FAIL|SKIP):" "$f" || exit 1; done' _ "$d/smoke-a.log" "$d/smoke-b.log"
  check P06-SU-02 "real-browser e2e on A incl. identity-outage and trace scenarios; only the 2 MCP-driven open-execution tests skipped, and the MCP suite ran them (2 passed)" suites/e2e-a.log \
    bash -c 'e="$1" m="$2"; grep -Eq "[0-9]+ passed" "$e" && ! grep -Eq "[0-9]+ (failed|flaky)" "$e" && grep -Eq "^ *2 skipped" "$e" &&
      [[ "$(grep -E "^ +- +[0-9]+ " "$e" | grep -vc "open-execution.spec.ts")" == 0 && "$(grep -cE "^ +- +[0-9]+ .*open-execution.spec.ts" "$e")" == 2 ]] &&
      grep -q -- "--- PASS: TestMCPRequestApprovedInBrowser" "$m" && grep -q "2 passed" "$m"' _ "$d/e2e-a.log" "$d/mcp-a.log"
  check P06-SU-03 "real MCP client suite on A (discovery/profile, journey, independent approval, browser opening, negatives, identity outage) with no skip" suites/mcp-a.log \
    bash -c "$(declare -f go_suite_ok); go_suite_ok \"\$1\" 12 && grep -q -- '--- PASS: TestIdentityOutage' \"\$1\"" _ "$d/mcp-a.log"
  check P06-SU-04 "workflow regressions on A (restart, deadline, duplicate, revocation, unknown outcome, real expiry, cross-environment probe to B) with no skip" suites/workflows-a.log \
    bash -c "$(declare -f go_suite_ok); go_suite_ok \"\$1\" 13 && grep -q -- '--- PASS: TestWorkflowIsolation' \"\$1\"" _ "$d/workflows-a.log"
  check P06-SU-05 "Maestro budget and unknown-outcome regressions on A with no skip" suites/maestro-a.log \
    bash -c "$(declare -f go_suite_ok); go_suite_ok \"\$1\" 2" _ "$d/maestro-a.log"
  check P06-SU-06 "observability on A: known execution in traces/logs/metrics, collector outage keeps audit/usage, redaction and cardinality hold; no skip" suites/observability-a.log \
    bash -c "$(declare -f go_suite_ok); go_suite_ok \"\$1\" 4 && grep -q -- '--- PASS: TestObservabilityCollectorOutage' \"\$1\" &&
      grep -q -- '--- PASS: TestObservabilityRedactionAndCardinality' \"\$1\"" _ "$d/observability-a.log"
}
