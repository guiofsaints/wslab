#!/usr/bin/env bash
# Reproducible P01 acceptance procedure. Runs the documented command contract
# plus the failure, outage, restart and port-guard scenarios, and writes
# sanitized evidence to artifacts/evidence/v0.1.0/RDV2-WS-P01/<env-id>/.
#
#   ops/evidence/p01-evidence.sh local-dev      # primary environment
#   ops/evidence/p01-evidence.sh local-verify   # fresh task-owned storage
#
# Non-destructive: it stops/starts containers of the selected environment
# only, never deletes volumes, and never terminates foreign listeners.
# Evidence contains no secrets, keys, DSNs or raw telemetry dumps; a final
# guard fails the run if any private material appears in it.
set -uo pipefail

ENV_ID="${1:?usage: p01-evidence.sh <env-id>}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="artifacts/evidence/v0.1.0/RDV2-WS-P01/$ENV_ID"
PRIV="artifacts/private"
CA="$PRIV/ca/rootCA.pem"
ENTRY="https://localhost:8443"
OTEL_FILE="$PRIV/environments/$ENV_ID/otel/traces.jsonl"
mkdir -p "$OUT"
: >"$OUT/commands.tsv"
printf 'step\tcommand\texit_code\tduration_s\n' >>"$OUT/commands.tsv"

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }

# step <name> <command...>: run, keep output (ANSI stripped), record exit code.
step() {
  local name="$1"; shift
  local start rc
  start=$(date +%s)
  echo "### $(now) \$ $*" >"$OUT/$name.log"
  "$@" 2>&1 | strip >>"$OUT/$name.log"
  rc=${PIPESTATUS[0]}
  printf '%s\t%s\t%s\t%s\n' "$name" "$*" "$rc" "$(($(date +%s) - start))" >>"$OUT/commands.tsv"
  echo "### exit=$rc" >>"$OUT/$name.log"
  printf '%-28s exit=%s\n' "$name" "$rc"
  return "$rc"
}

dc() { ./ops/rdv2.sh compose "$@"; }
get() { # get <path> [extra curl args]: status, time and body through the trusted entry
  local path="$1"; shift
  curl -sS --cacert "$CA" --noproxy localhost -o /tmp/rdv2-ev-body -w '%{http_code} %{time_total}s' "$@" "$ENTRY$path"
  printf ' %s\n' "$(tr -d '\n' </tmp/rdv2-ev-body)"
}
psql_owner() {
  dc exec -T postgres psql -U postgres -d rdv2_app -Atc \
    "select environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at from rdv2_foundation.environment_ownership; select version_id, is_applied, tstamp from goose_db_version where version_id > 0 order by id;"
}
wait_ready() { # wait_ready <seconds>
  local i
  for ((i = 0; i < $1; i++)); do
    [[ "$(curl -s --cacert "$CA" --noproxy localhost -o /dev/null -w '%{http_code}' "$ENTRY/health/ready")" == 200 ]] && return 0
    sleep 1
  done
  return 1
}
trace_summary() { # trace_summary <trace-id>: services, span names, parents and resources for one trace
  jq -c --arg t "$1" '.resourceSpans[] | . as $rs
    | [.scopeSpans[].spans[] | select(.traceId == $t)] as $sp | select($sp | length > 0)
    | { resource: ($rs.resource.attributes | map({(.key): .value.stringValue}) | add),
        spans: ($sp | map({name, kind, spanId, parentSpanId})) }' "$OTEL_FILE"
}
rand_hex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

echo "P01 evidence for $ENV_ID -> $OUT"
{
  echo "prompt: RDV2-WS-P01 revision 1.0"
  echo "captured_at: $(now) (America/Sao_Paulo)"
  echo "environment_id: $ENV_ID"
  echo "repository: https://github.com/guiofsaints/rdv2-lab (repositoryKey github:1485075807)"
  echo "branch: $(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unborn)"
  echo "head: $(git rev-parse HEAD 2>/dev/null || echo unborn)"
  echo "worktree_changes: $(git status --porcelain | wc -l) paths"
  go run ./ops/rdv2ctl source-id
  echo "--- toolchain"
  echo "go: $(go version | cut -d' ' -f3-)"
  echo "node: $(node --version)"
  echo "pnpm: $(pnpm --version)"
  echo "docker: $(docker version --format '{{.Server.Version}}')"
  echo "compose: $(docker compose version --short)"
  echo "chrome: $(google-chrome --version 2>/dev/null || echo absent)"
  echo "playwright: $(cd tests/e2e && pnpm exec playwright --version)"
  echo "--- pinned images and tools (ops/rdv2.sh, platform/local/compose.yaml, Dockerfiles)"
  grep -hoE '(image|FROM)[: ]+[^ ]+@sha256:[0-9a-f]{64}' platform/local/compose.yaml apps/*/Dockerfile platform/entry/Dockerfile | sort -u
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
step 10-e2e-ready env RDV2_E2E_SCREENSHOT="$ROOT/$OUT/ui-ready.png" make test-e2e

# --- OTel: controlled traceparent through Nginx, resources, log correlation
otel() {
  local tid parent
  tid="$(rand_hex 16)"; parent="$(rand_hex 8)"
  echo "controlled traceparent: 00-$tid-$parent-01"
  get /version -H "traceparent: 00-$tid-$parent-01"
  curl -sS --cacert "$CA" --noproxy localhost -o /dev/null -w 'GET / %{http_code}\n' -H "traceparent: 00-$tid-$parent-01" "$ENTRY/"
  sleep 6
  echo "--- spans of trace $tid in the local collector file export (resource attributes per service)"
  trace_summary "$tid"
  echo "--- API log lines carrying the same trace_id (structured slog)"
  dc logs --no-color api | grep -F "\"trace_id\":\"$tid\"" | sed -E 's/^[^{]*//'
  echo "--- distinct service.instance.id per service (whole export)"
  jq -r '.resourceSpans[].resource.attributes | map({(.key): .value.stringValue}) | add | "\(."service.name") \(."service.instance.id")"' "$OTEL_FILE" | sort -u
  echo "--- check: API server span parented to the caller span $parent"
  trace_summary "$tid" | jq -e --arg p "$parent" 'select(.resource."service.name"=="rdv2-api") | .spans[] | select(.name=="GET /version" and .parentSpanId==$p and .kind==2)' >/dev/null &&
    echo "PASS api span parent=$parent" || { echo "FAIL api span not parented"; return 1; }
  trace_summary "$tid" | jq -e --arg p "$parent" 'select(.resource."service.name"=="rdv2-web") | .spans[] | select(.name=="GET /" and .parentSpanId==$p)' >/dev/null &&
    echo "PASS web request span parent=$parent" || { echo "FAIL web span not parented"; return 1; }
}
step 11-otel-propagation otel

# --- DB unavailable: liveness stays 200, readiness 503 database_unavailable, UI degraded, recovery
db_down() {
  dc stop postgres
  echo "live:  $(get /health/live)"
  echo "ready: $(get /health/ready)"
  echo "ready content-type: $(curl -sS --cacert "$CA" --noproxy localhost -o /dev/null -w '%{content_type}' "$ENTRY/health/ready")"
  echo "version: $(get /version | cut -c1-80)..."
  RDV2_E2E_EXPECT_REASON=database_unavailable RDV2_E2E_SCREENSHOT="$ROOT/$OUT/ui-degraded.png" make test-e2e 2>&1 | grep -E '✓|✘|passed|failed'
  local e2e=${PIPESTATUS[0]}
  dc start postgres
  wait_ready 60 && echo "recovered: $(get /health/ready)" || { echo "readiness did not recover"; return 1; }
  return "$e2e"
}
step 12-db-unavailable db_down

# --- Collector outage: readiness stays fast; export failure is reported, not hidden
collector_outage() {
  dc stop otel-collector
  local i worst=0 t code
  for i in $(seq 1 20); do
    read -r code t < <(curl -s --cacert "$CA" --noproxy localhost -o /dev/null -w '%{http_code} %{time_total}\n' "$ENTRY/health/ready")
    [[ "$code" == 200 ]] || { echo "request $i: $code"; return 1; }
    worst=$(awk -v a="$worst" -v b="$t" 'BEGIN{print (b>a)?b:a}')
  done
  echo "20 readiness requests during collector outage: all 200, slowest ${worst}s"
  sleep 8
  echo "--- API telemetry warnings during the outage (no success is claimed)"
  dc logs --no-color --since 30s api | grep -F 'telemetry export error' | sed -E 's/^[^{]*//' | head -3
  dc start otel-collector
  sleep 3
  local tid; tid="$(rand_hex 16)"
  get /version -H "traceparent: 00-$tid-$(rand_hex 8)-01" >/dev/null
  sleep 6
  trace_summary "$tid" | jq -c '{service: .resource."service.name", spans: [.spans[].name]}' | grep -q rdv2-api &&
    echo "after restart: new API spans reach the collector again (trace $tid)" || { echo "no export after recovery"; return 1; }
}
step 13-collector-outage collector_outage

# --- Port guard: another environment cannot take the canonical port; nothing is killed
port_guard() {
  local other=local-verify; [[ "$ENV_ID" == local-verify ]] && other=local-dev
  if ENV="$other" make up; then echo "FAIL: second environment started on the same port"; return 1; fi
  echo "expected refusal observed; $ENV_ID still serving: $(get /health/ready)"
}
step 14-port-guard port_guard

# --- Stop/start persistence and bounded shutdown flush
restart() {
  echo "--- before"; psql_owner; get /version
  dc stop api web
  echo "--- shutdown logs"
  dc logs --no-color api web | grep -E 'telemetry (flushed|shutdown)|shutting down|api stopped' | sed -E 's/^[^|]*\| //'
  make down
  make up >/dev/null
  echo "--- after down/up (volumes kept)"; psql_owner; get /version
}
step 15-restart-persistence restart

# --- Bounded logs command (redaction documented in ops/rdv2.sh cmd_logs)
step 16-logs env TAIL=5 SERVICE=entry make logs

# --- Guard: no private material in retained evidence
guard() {
  local f leaked=0
  while IFS= read -r f; do
    if grep -rqF -- "$(tr -d '\n' <"$f")" "$OUT"; then echo "LEAK: content of $f"; leaked=1; fi
  done < <(find "$PRIV/environments" -path '*/secrets/*' -type f; find "$PRIV/secrets" -type f 2>/dev/null)
  if grep -rlE 'PRIVATE KEY|postgres(ql)?://[^ ]*:[^ ]*@' "$OUT"; then echo "LEAK: key or DSN"; leaked=1; fi
  ((leaked == 0)) && echo "no secret values, private keys or credential DSNs found in $OUT"
  return "$leaked"
}
step 17-evidence-guard guard

echo "done: $OUT (see commands.tsv)"
awk -F'\t' 'NR>1 && $3!=0 {bad=1; print "non-zero: " $1} END{exit bad}' "$OUT/commands.tsv"
