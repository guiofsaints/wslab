#!/usr/bin/env bash
# Reproducible P01 acceptance procedure. Runs the documented command contract
# plus the failure, outage, restart, port-guard and focused regression
# scenarios, and writes sanitized evidence.
#
#   ops/evidence/p01-evidence.sh <env-id>              # full acceptance run
#   ops/evidence/p01-evidence.sh <env-id> --self-test  # injected failures must fail
#
# Output: ${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P01}/<env-id>/
#
# Every scenario returns nonzero when a required operation or assertion fails,
# while still attempting bounded restoration of what it stopped; `step`
# records the scenario's own exit code. Non-destructive: it stops/starts
# containers of the selected environment only, never deletes volumes and never
# terminates foreign listeners. A final guard fails the run if private
# material appears in the evidence.
set -uo pipefail

ENV_ID="${1:?usage: p01-evidence.sh <env-id> [--self-test]}"
MODE="${2:-run}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P01}/$ENV_ID"
[[ "$MODE" == --self-test ]] && OUT="$OUT/harness-self-test"
PRIV="artifacts/private"
CA="$PRIV/ca/rootCA.pem"
ENTRY="https://localhost:8443"
OTEL_FILE="$PRIV/environments/$ENV_ID/otel/traces.jsonl"
BODY="$(mktemp)"
trap 'rm -f "$BODY"' EXIT
FAULT="" # --self-test only: name of one mandatory operation to fail
mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }

# step <name> <command...>: run, keep output (ANSI stripped), record the
# command's own exit code.
step() {
  local name="$1"; shift
  local start rc
  start=$(date +%s)
  echo "### $(now) \$ $*" >"$OUT/$name.log"
  "$@" 2>&1 | strip >>"$OUT/$name.log"
  rc=${PIPESTATUS[0]}
  printf '%s\t%s\t%s\t%s\n' "$name" "$*" "$rc" "$(($(date +%s) - start))" >>"$OUT/commands.tsv"
  echo "### exit=$rc" >>"$OUT/$name.log"
  printf '%-30s exit=%s\n' "$name" "$rc"
  return "$rc"
}

# op <name> <command...>: a mandatory operation (fails on demand in --self-test).
op() {
  local name="$1"; shift
  [[ "$FAULT" == "$name" ]] && { echo "injected fault: $name"; return 1; }
  "$@"
}

dc() { ./ops/rdv2.sh compose "$@"; }

# http_probe <path> [curl args]: one request through the trusted entry; sets
# HTTP_STATUS, HTTP_TIME, HTTP_CTYPE, HTTP_BODY. A transport/TLS failure
# returns curl's code with HTTP_STATUS=000 and an empty body (never a stale
# one). Any HTTP status is a completed probe; callers assert what they expect.
http_probe() {
  local path="$1" meta rc; shift
  HTTP_STATUS=000 HTTP_TIME=0 HTTP_CTYPE="" HTTP_BODY=""
  : >"$BODY"
  meta="$(curl -sS --cacert "$CA" --noproxy localhost --max-time 10 -o "$BODY" \
    -w '%{http_code} %{time_total} %{content_type}' "$@" "$ENTRY$path")"
  rc=$?
  ((rc == 0)) || { echo "transport failure: curl exit $rc for $path"; return "$rc"; }
  read -r HTTP_STATUS HTTP_TIME HTTP_CTYPE <<<"$meta"
  HTTP_BODY="$(tr -d '\n' <"$BODY")"
}

# expect <status> <path> [curl args]: probe, print, require that exact status.
expect() {
  local want="$1" path="$2"; shift 2
  http_probe "$path" "$@" || return 1
  printf '%s -> %s %ss %s %s\n' "$path" "$HTTP_STATUS" "$HTTP_TIME" "$HTTP_CTYPE" "$HTTP_BODY"
  [[ "$HTTP_STATUS" == "$want" ]] || { echo "FAIL: $path expected HTTP $want, got $HTTP_STATUS"; return 1; }
}

# expect_json <jq-expression>: assert on the last response body.
expect_json() {
  jq -e "$1" >/dev/null 2>&1 <<<"$HTTP_BODY" || { echo "FAIL: body does not satisfy $1"; return 1; }
}

psql_snapshot() { # ownership row and applied migrations (persistent, not instance-specific)
  dc exec -T postgres psql -U postgres -d rdv2_app -v ON_ERROR_STOP=1 -Atc \
    "select environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at from rdv2_foundation.environment_ownership; select version_id, is_applied, tstamp from goose_db_version where version_id > 0 order by id;"
}
wait_ready() { # wait_ready <seconds>
  local i
  for ((i = 0; i < $1; i++)); do
    http_probe /health/ready >/dev/null && [[ "$HTTP_STATUS" == 200 ]] && return 0
    sleep 1
  done
  return 1
}
trace_summary() { # trace_summary <trace-id>: services, spans, parents and resources of one trace
  jq -c --arg t "$1" '.resourceSpans[] | . as $rs
    | [.scopeSpans[].spans[] | select(.traceId == $t)] as $sp | select($sp | length > 0)
    | { resource: ($rs.resource.attributes | map({(.key): .value.stringValue}) | add),
        spans: ($sp | map({name, kind, spanId, parentSpanId})) }' "$OTEL_FILE"
}
rand_hex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

# ---------------------------------------------------------------- scenarios

otel() {
  local tid parent bad=0
  tid="$(rand_hex 16)"; parent="$(rand_hex 8)"
  echo "controlled traceparent: 00-$tid-$parent-01"
  expect 200 /version -H "traceparent: 00-$tid-$parent-01" || bad=1
  http_probe / -H "traceparent: 00-$tid-$parent-01" && [[ "$HTTP_STATUS" == 200 ]] || { echo "FAIL: GET / $HTTP_STATUS"; bad=1; }
  sleep 6
  echo "--- spans of trace $tid in the local collector file export"
  trace_summary "$tid"
  echo "--- API log lines carrying the same trace_id"
  dc logs --no-color api | grep -F "\"trace_id\":\"$tid\"" | sed -E 's/^[^{]*//'
  echo "--- distinct service.instance.id per service (whole export)"
  jq -r '.resourceSpans[].resource.attributes | map({(.key): .value.stringValue}) | add | "\(."service.name") \(."service.instance.id")"' "$OTEL_FILE" | sort -u
  trace_summary "$tid" | jq -e --arg p "$parent" 'select(.resource."service.name"=="rdv2-api") | .spans[] | select(.name=="GET /version" and .parentSpanId==$p and .kind==2)' >/dev/null &&
    echo "PASS api span parent=$parent" || { echo "FAIL api span not parented"; bad=1; }
  trace_summary "$tid" | jq -e --arg p "$parent" 'select(.resource."service.name"=="rdv2-web") | .spans[] | select(.name=="GET /" and .parentSpanId==$p)' >/dev/null &&
    echo "PASS web request span parent=$parent" || { echo "FAIL web span not parented"; bad=1; }
  return "$bad"
}

db_down() {
  local bad=0 e2e
  op db-stop dc stop postgres || bad=1
  expect 200 /health/live || bad=1
  { expect 503 /health/ready && expect_json '.reason == "database_unavailable" and .code == "not_ready"'; } || bad=1
  [[ "$HTTP_CTYPE" == application/problem+json* ]] || { echo "FAIL: readiness content type '$HTTP_CTYPE'"; bad=1; }
  expect 200 /version >/dev/null || bad=1
  RDV2_E2E_EXPECT_REASON=database_unavailable RDV2_E2E_SCREENSHOT="$ROOT/$OUT/ui-degraded.png" make test-e2e 2>&1 | grep -E '✓|✘|passed|failed'
  e2e=${PIPESTATUS[0]}
  ((e2e == 0)) || { echo "FAIL: degraded e2e exit $e2e"; bad=1; }
  # Restoration runs even after a failed assertion.
  op db-start dc start postgres || bad=1
  if wait_ready 60; then expect 200 /health/ready || bad=1; else echo "FAIL: readiness did not recover"; bad=1; fi
  return "$bad"
}

collector_outage() {
  local bad=0 i worst=0 tid warn
  op collector-stop dc stop otel-collector || bad=1
  for i in $(seq 1 20); do
    if ! http_probe /health/ready || [[ "$HTTP_STATUS" != 200 ]]; then
      echo "FAIL: request $i during outage: $HTTP_STATUS"; bad=1; break
    fi
    worst=$(awk -v a="$worst" -v b="$HTTP_TIME" 'BEGIN{print (b>a)?b:a}')
  done
  ((bad)) || echo "20 readiness requests during collector outage: all 200, slowest ${worst}s"
  sleep 8
  echo "--- API telemetry warnings during the outage (no success is claimed)"
  warn="$(dc logs --no-color --since 30s api | grep -F 'telemetry export error' | sed -E 's/^[^{]*//')"
  if [[ -n "$warn" ]]; then head -3 <<<"$warn"; else echo "FAIL: no export error was reported"; bad=1; fi
  op collector-start dc start otel-collector || bad=1
  sleep 3
  tid="$(rand_hex 16)"
  expect 200 /version -H "traceparent: 00-$tid-$(rand_hex 8)-01" >/dev/null || bad=1
  sleep 6
  if trace_summary "$tid" | grep -q '"service.name":"rdv2-api"'; then
    echo "after restart: new API spans reach the collector again (trace $tid)"
  else
    echo "FAIL: no export after recovery"; bad=1
  fi
  return "$bad"
}

# port_guard: the other environment must be refused because of the occupied
# canonical port (any other failure fails the scenario), and this environment
# must stay ready with the same identity.
port_guard() {
  local other="${OTHER_ENV:-local-verify}" out rc bad=0
  [[ "$other" == "$ENV_ID" ]] && other=local-dev
  out="$(ENV="$other" make up 2>&1)"; rc=$?
  printf '%s\n' "$out" | strip | tail -3
  if ((rc == 0)); then
    echo "FAIL: $other started while $ENV_ID holds the canonical port"; bad=1
  elif ! grep -qF "port 8443 is published by another runtime (rdv2-$ENV_ID " <<<"$out"; then
    echo "FAIL: $other failed for a reason other than the occupied port (exit $rc)"; bad=1
  else
    echo "expected refusal observed for $other (exit $rc)"
  fi
  { expect 200 /health/ready && expect_json ".environmentId == \"$ENV_ID\""; } || bad=1
  { expect 200 /version >/dev/null && expect_json ".environmentId == \"$ENV_ID\""; } || bad=1
  return "$bad"
}

# restart: stop/down/up preserves ownership/migration metadata and the served
# identity. Runtime instance IDs may change.
restart() {
  local bad=0 before after vbefore vafter
  before="$(psql_snapshot)" || { echo "FAIL: snapshot before restart"; bad=1; }
  echo "--- before"; printf '%s\n' "$before"
  expect 200 /version || bad=1
  vbefore="$HTTP_BODY"
  op restart-stop dc stop api web || bad=1
  echo "--- shutdown logs"
  dc logs --no-color api web | grep -E 'telemetry (flushed|shutdown)|shutting down|api stopped' | sed -E 's/^[^|]*\| //'
  op restart-down make down || bad=1
  op restart-up make up >/dev/null || bad=1
  if ((bad)); then
    echo "restoring $ENV_ID after a failed restart operation"
    make up >/dev/null 2>&1 || echo "FAIL: restoration did not complete"
    return 1
  fi
  after="$(psql_snapshot)" || { echo "FAIL: snapshot after restart"; bad=1; }
  [[ "$FAULT" == restart-snapshot ]] && after="$after (injected change)"
  echo "--- after down/up (volumes kept)"; printf '%s\n' "$after"
  if [[ -n "$before" && "$before" == "$after" ]]; then echo "PASS ownership and migration metadata unchanged"
  else echo "FAIL: persisted snapshot changed"; bad=1; fi
  expect 200 /version || bad=1
  vafter="$HTTP_BODY"
  if [[ -n "$vbefore" && "$vbefore" == "$vafter" ]]; then echo "PASS /version identity unchanged"
  else echo "FAIL: /version changed"; bad=1; fi
  { expect 200 /health/ready && expect_json ".environmentId == \"$ENV_ID\" and .observedSchemaVersion == .expectedSchemaVersion"; } || bad=1
  return "$bad"
}

# alt_principal (F02): an otherwise-valid record naming an unsupported runtime
# principal is rejected before any runtime mutation.
alt_principal() {
  local id=local-altprincipal rec=config/environments/local-altprincipal.yaml out rc bad=0
  sed -e "s/$ENV_ID/$id/g" -e 's/runtimePrincipal: rdv2_app_runtime/runtimePrincipal: rdv2_reporting_runtime/' \
    "config/environments/$ENV_ID.yaml" >"$rec"
  out="$(ENV=$id make up 2>&1)"; rc=$?
  rm -f "$rec"
  printf '%s\n' "$out" | strip | tail -3
  ((rc != 0)) || { echo "FAIL: unsupported principal accepted"; bad=1; }
  grep -qF "environment record $rec is invalid" <<<"$out" && grep -qF "principals must be rdv2_app_runtime" <<<"$out" ||
    { echo "FAIL: not rejected by record validation for the principal"; bad=1; }
  if docker ps -a --format '{{.Names}}' | grep -q "^rdv2-$id-" || docker volume ls -q | grep -q "^rdv2-${id}_" ||
    [[ -e "$PRIV/environments/$id" ]]; then
    echo "FAIL: runtime state was created for $id"; bad=1
  else
    echo "PASS rejected before mutation: no containers, volumes or private state for $id"
  fi
  return "$bad"
}

guard() {
  local f leaked=0
  while IFS= read -r f; do
    if grep -rqF -- "$(tr -d '\n' <"$f")" "$OUT"; then echo "LEAK: content of $f"; leaked=1; fi
  done < <(find "$PRIV/environments" -path '*/secrets/*' -type f)
  if grep -rlE 'PRIVATE KEY|postgres(ql)?://[^ ]*:[^ ]*@' "$OUT"; then echo "LEAK: key or DSN"; leaked=1; fi
  ((leaked == 0)) && echo "no secret values, private keys or credential DSNs found in $OUT"
  return "$leaked"
}

# ---------------------------------------------------------------- self-test
# Each case injects one failure in a subshell; the helper or scenario must
# return nonzero, and the environment must be ready again afterwards.
self_test() {
  local bad=0 rc
  must_fail() {
    local name="$1"; shift
    echo "### case: $name"
    ("$@"); rc=$?
    if ((rc != 0)); then echo "OK: returned $rc"; else echo "HARNESS DEFECT: returned 0"; bad=1; fi
    wait_ready 120 && echo "environment ready after case" || { echo "environment NOT ready after case"; bad=1; }
  }
  curl_tls_failure() {
    printf 'stale body\n' >"$BODY"; HTTP_BODY="stale body"
    CA=/dev/null expect 200 /health/ready; local r=$?
    [[ -z "$HTTP_BODY" ]] || { echo "stale body reported: $HTTP_BODY"; return 0; }
    return "$r"
  }
  must_fail "curl TLS failure (untrusted CA) cannot report a stale body" curl_tls_failure
  must_fail "HTTP 200 where 503 is expected" expect 503 /health/ready
  echo "### control: an expected 503 is a valid response, distinct from a transport failure"
  dc stop postgres >/dev/null 2>&1
  if expect 503 /health/ready; then echo "OK: 503 accepted when expected"; else echo "HARNESS DEFECT"; bad=1; fi
  dc start postgres >/dev/null 2>&1
  wait_ready 60 || bad=1
  must_fail "other environment fails for an unrelated reason" env_unrelated_failure
  must_fail "mandatory restart operation fails (make down)" fault restart-down restart
  must_fail "persisted snapshot changes across restart" fault restart-snapshot restart
  return "$bad"
}
env_unrelated_failure() { OTHER_ENV=local-missing port_guard; }
fault() { FAULT="$1"; shift; "$@"; }

if [[ "$MODE" == --self-test ]]; then
  step 00-self-test self_test
  exit $?
fi

# ---------------------------------------------------------------- full run
echo "P01 evidence for $ENV_ID -> $OUT"
{
  echo "prompt: RDV2-WS-P01 revision 1.0; corrective follow-up RDV2-WS-P01-CLOSEOUT 1.0"
  echo "captured_at: $(now) (America/Sao_Paulo)"
  echo "environment_id: $ENV_ID"
  echo "repository: https://github.com/guiofsaints/rdv2-lab (repositoryKey github:1485075807)"
  echo "branch: $(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unborn)"
  echo "head: $(git rev-parse HEAD 2>/dev/null || echo unborn)"
  echo "worktree_changes (excluding artifacts/): $(git status --porcelain -- . ':(exclude)artifacts' | wc -l) paths"
  go run ./ops/rdv2ctl source-id
  echo "--- toolchain"
  echo "go: $(go version | cut -d' ' -f3-)"
  echo "node: $(node --version)"
  echo "pnpm: $(pnpm --version)"
  echo "docker: $(docker version --format '{{.Server.Version}}')"
  echo "compose: $(docker compose version --short)"
  echo "chrome: $(google-chrome --version 2>/dev/null || echo absent)"
  echo "playwright: $(cd tests/e2e && pnpm exec playwright --version)"
  echo "--- pinned images and tools (ops/rdv2.sh, platform/local/*.yaml, Dockerfiles)"
  grep -hoE '(image|FROM)[: ]+[^ ]+@sha256:[0-9a-f]{64}' platform/local/*.yaml apps/*/Dockerfile platform/entry/Dockerfile | sort -u
  grep -E '^(PINNED_|MKCERT_|SQLC_|GOLANGCI_|GOVULNCHECK_)' ops/rdv2.sh
  echo "--- model and cloud"
  echo "model: not executed (P01 needs no inference)"
  echo "cloud: not executed (no GCP project, registry or remote workload)"
} 2>&1 | strip >"$OUT/00-source-and-tools.txt"

step 01-help make help
step 02-doctor make doctor
step 03-check make check
step 04-build make build
# Identity only: release, source, local image IDs, and the list + hashes of
# the source inputs behind the content digest (no file contents).
cp "$PRIV/build/build.env" "$OUT/build.env"
cp "$PRIV/build/source-manifest.txt" "$OUT/source-manifest.txt"
step 05-up make up
step 06-status make status
step 07-migrate-rerun make migrate
step 08-smoke make smoke
step 09-integration make test-integration
step 10-entry-headers make test-entry
step 11-e2e-ready env RDV2_E2E_SCREENSHOT="$ROOT/$OUT/ui-ready.png" make test-e2e
step 12-otel-propagation otel
step 13-db-unavailable db_down
step 14-collector-outage collector_outage
step 15-port-guard port_guard
step 16-restart-persistence restart
step 17-unsupported-principal alt_principal
step 18-logs env TAIL=5 SERVICE=entry make logs
step 19-evidence-guard guard

echo "done: $OUT (see commands.tsv)"
awk -F'\t' 'NR>1 && $3!=0 {bad=1; print "non-zero: " $1} END{exit bad}' "$OUT/commands.tsv"
