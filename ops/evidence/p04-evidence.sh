#!/usr/bin/env bash
# Reproducible RDV2-WS-P04 acceptance procedure for one local environment:
# storage/ownership snapshot before and after `make up` + seed (retained
# P03 -> P04 upgrade or fresh start), seed idempotency, workflow-engine
# boundary and idempotent provisioning, smoke, entry headers, the real MCP
# client suite (P03 regressions + the follow-up journey), integration,
# browser, the workflow suite (restart, outage + reconciliation, real
# expiry, redelivery, replay, sentinels, isolation), `down` preservation,
# and a redaction scan of this run's outputs.
#
#   ops/evidence/p04-evidence.sh <env-id> [--self-test]
#
# Output: ${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P04}/<env-id>/
# RDV2_P04_BASELINE_SNAPSHOT=<file>: a p03-snapshot.sh snapshot taken on the
# P03 baseline; only the additive P04 lines may differ from it.
# RDV2_PEER_PROJECT=<compose project>: another environment whose engine and
# databases are running, for the cross-environment isolation probe.
#
# Non-destructive: it stops/restarts services of the selected environment
# only and never deletes volumes. Tokens, passwords, contact emails and the
# instruction sentinel are never written; the redaction step fails the run
# if one appears.
set -uo pipefail

ENV_ID="${1:?usage: p04-evidence.sh <env-id> [--self-test]}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P04}/$ENV_ID"
PRIV="artifacts/private"
OTEL_FILE="$PRIV/environments/$ENV_ID/otel/traces.jsonl"
SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }
# step <name> <command...>: logs output, records the command's own exit code
# (PIPESTATUS, never the pipeline's tail) in commands.tsv and returns it.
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
verdict() { awk -F'\t' 'NR>1 && $3!=0 {bad=1; print "non-zero: " $1} END{exit bad}' "$OUT/commands.tsv"; }

# unexpected <before> <after>: changed lines other than the additive P04
# ones (migration 3 and its tables, the journey grant set and its actions,
# the new MCP optional scopes and the engine's own volume).
unexpected() {
  diff "$1" "$2" | grep -E '^[<>]' |
    grep -vE '^[<>] (migrations |app rdv2_tenancy\.membership_actions |app public\.goose_db_version |kc client-scopes rdv2-[a-z0-9-]* rdv2-mcp-cli-)' |
    grep -vE '^> owner (rdv2_customer_service|rdv2_tenancy|integration)\.' |
    grep -vE '^> volume rdv2-[a-z0-9-]*_temporaldata ' || true
}

if [[ "${2:-}" == "--self-test" ]]; then
  # Failure propagation through step/tee/strip, the snapshot filter and the
  # final verdict.
  OUT="$SCRATCH/self-test"; mkdir -p "$OUT"
  printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
  step ok true >/dev/null
  step fails bash -c 'echo visible; exit 7' >/dev/null && { echo "self-test FAIL: step hid exit 7"; exit 1; }
  grep -qP '^fails\tbash -c echo visible; exit 7\t7\t' "$OUT/commands.tsv" || { echo "self-test FAIL: exit code not recorded"; exit 1; }
  verdict >/dev/null && { echo "self-test FAIL: verdict passed with a failed step"; exit 1; }
  printf 'app rdv2_tenancy.tenants rows=2 md5=a\n' >"$SCRATCH/b"; printf 'app rdv2_tenancy.tenants rows=3 md5=b\n' >"$SCRATCH/a"
  unexpected "$SCRATCH/b" "$SCRATCH/a" >/dev/null 2>&1 || true
  [[ -n "$(unexpected "$SCRATCH/b" "$SCRATCH/a")" ]] || { echo "self-test FAIL: a changed tenant row passed the upgrade filter"; exit 1; }
  echo "self-test OK: step exit codes are recorded and fail the verdict; the upgrade filter rejects a changed P03 row"
  exit 0
fi

mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
dc() { ./ops/rdv2.sh compose "$@"; }

# ---------------------------------------------------------------- scenarios

pre_snapshot() {
  if ops/evidence/p03-snapshot.sh "$ENV_ID" >"$OUT/snapshot-before.txt" 2>"$SCRATCH/snap.err"; then
    echo "retained storage: snapshot taken before make up"; cat "$OUT/snapshot-before.txt"
  else
    : >"$OUT/snapshot-before.txt"
    echo "no running storage to snapshot (fresh environment start)"
  fi
}

seed_twice() {
  local bad=0 out all=""
  for i in 1 2; do
    out="$(make seed SEED_FOREIGN=1 2>&1 | grep -vE '^ ?Container|Pulling|Pulled')" || { echo "$out"; return 1; }
    echo "--- seed run $i"; echo "$out"; all+="$out"$'\n'
  done
  grep -q 'database: 0 rows created' <<<"$out" || { echo "FAIL: second seed created rows"; bad=1; }
  grep -qE 'keycloak: created' <<<"$out" && { echo "FAIL: second seed created Keycloak objects"; bad=1; }
  grep -q 'grant set p04-journey' <<<"$out" && { echo "FAIL: second seed applied the grant set again"; bad=1; }
  # The grant set is applied once per environment: by this run's first seed
  # (upgrade/fresh) or by an earlier run, in which case it is not repeated.
  if grep -q 'grant set p04-journey applied' <<<"$all"; then echo "grant set p04-journey applied by this run"
  else echo "grant set p04-journey already applied earlier (not repeated)"; fi
  return "$bad"
}

compare_snapshots() {
  local before="$1" after="$2" label="$3" extra
  [[ -s "$before" ]] || { echo "$label: no earlier snapshot (fresh start); after-state recorded"; return 0; }
  diff "$before" "$after" | sed 's/^/  /'
  extra="$(unexpected "$before" "$after")"
  if [[ -n "$extra" ]]; then echo "FAIL $label: unexpected storage/identity change:"; echo "$extra"; return 1; fi
  echo "PASS $label: tenants, memberships, contacts, ownership record, Keycloak users, browser clients, realm default scopes and the application volume unchanged; only additive P04 lines differ"
}
post_snapshot() {
  ops/evidence/p03-snapshot.sh "$ENV_ID" >"$OUT/snapshot-after-up.txt" || return 1
  local bad=0
  compare_snapshots "$OUT/snapshot-before.txt" "$OUT/snapshot-after-up.txt" "before/after make up+seed" || bad=1
  if [[ -n "${RDV2_P04_BASELINE_SNAPSHOT:-}" ]]; then
    cp "$RDV2_P04_BASELINE_SNAPSHOT" "$OUT/snapshot-p03-baseline.txt"
    compare_snapshots "$OUT/snapshot-p03-baseline.txt" "$OUT/snapshot-after-up.txt" "P03 baseline/P04" || bad=1
  fi
  return "$bad"
}

# The engine boundary of this environment: internal networks, no published
# engine port, API/web/entry off the workflow networks, runtime role without
# DDL, ownership markers, namespace retention, and idempotent provisioning.
workflow_boundary() {
  local bad=0 p net svc
  p="$(grep '^COMPOSE_PROJECT_NAME=' "$PRIV/environments/$ENV_ID/compose.env" | cut -d= -f2)"
  for net in workflow workflow-db; do
    [[ "$(docker network inspect -f '{{.Internal}}' "${p}_$net")" == true ]] && echo "network ${p}_$net internal=true" || { echo "FAIL ${p}_$net not internal"; bad=1; }
  done
  for svc in api web entry keycloak; do
    nets="$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$p-$svc-1")"
    echo "$svc networks: $nets"
    grep -q "_workflow" <<<"$nets" && { echo "FAIL $svc is on a workflow network"; bad=1; }
  done
  for svc in temporal temporal-postgres worker dispatcher; do
    ports="$(docker port "$p-$svc-1" 2>/dev/null)"
    echo "$svc published ports: ${ports:-none}"
    [[ -z "$ports" ]] || bad=1
  done
  dc exec -T temporal-postgres psql -U postgres -XAtc "select 'db ' || datname || ' owner=' || pg_get_userbyid(datdba) || ' marker=' || coalesce(shobj_description(oid, 'pg_database'), '-') from pg_database where datname like 'temporal%' order by 1" || bad=1
  dc exec -T temporal-postgres psql -U postgres -d temporal -XAtc "select 'runtime CREATE on schema public=' || has_schema_privilege('temporal_runtime', 'public', 'CREATE') || ' superuser=' || rolsuper || ' createdb=' || rolcreatedb from pg_roles where rolname = 'temporal_runtime'" | tee "$SCRATCH/role"
  grep -q 'public=false superuser=false createdb=false' "$SCRATCH/role" || { echo "FAIL runtime role privileges"; bad=1; }
  echo "--- provisioning, schema and namespace jobs rerun (must be no-ops)"
  dc exec -T temporal-postgres sh /usr/local/bin/rdv2-provision-workflow.sh || bad=1
  dc --profile workflow-setup run --rm --no-deps temporal-schema 2>&1 | grep -E '^rdv2:' || bad=1
  dc --profile workflow-setup run --rm --no-deps temporal-namespace 2>&1 | grep -E '^rdv2:' || bad=1
  return "$bad"
}

mcp_suite() {
  local dir; dir="$(cd "$OUT" && pwd)/mcp"
  mkdir -p "$dir"
  # RDV2_MCP_OUTAGE=1 keeps the P03 identity-outage regression in the procedure.
  RDV2_MCP_OUT="$dir" RDV2_MCP_OUTAGE=1 make test-mcp
}

workflows_suite() {
  local dir; dir="$(cd "$OUT" && pwd)/workflows"
  mkdir -p "$dir"
  RDV2_MCP_OUT="$dir" RDV2_PEER_PROJECT="${RDV2_PEER_PROJECT:-}" make test-workflows
}

diagnose() {
  dc run --rm --no-deps worker diagnose 2>/dev/null | tail -1 | tee "$SCRATCH/diag"
  jq -e '.outboxOpen == 0 and .outboxDead == 0 and ([.executions[] | select(.action != null)] | length == 0)' "$SCRATCH/diag" >/dev/null ||
    { echo "FAIL: open outbox commands or executions needing reconciliation"; return 1; }
  echo "PASS: no open/dead outbox command; every open execution has a running engine run"
}

# `down` preserves data and history: a completed execution is still found in
# the application database and in the engine after down + up.
down_preserves() {
  local id wid run
  read -r id wid run < <(dc exec -T postgres psql -U postgres -d rdv2_app -XAtc \
    "select execution_id || ' ' || workflow_id || ' ' || workflow_run_id from rdv2_customer_service.executions where state = 'succeeded' order by updated_at desc limit 1" | tr -d '\r')
  [[ -n "$id" ]] || { echo "FAIL: no succeeded execution"; return 1; }
  make down || return 1
  docker volume ls -q --filter "label=com.docker.compose.project=$(grep '^COMPOSE_PROJECT_NAME=' "$PRIV/environments/$ENV_ID/compose.env" | cut -d= -f2)" | sort
  make up >/dev/null || return 1
  dc exec -T postgres psql -U postgres -d rdv2_app -XAtc "select 'execution after down/up: state=' || state || ' effects=' || (select count(*) from rdv2_customer_service.followups f where f.execution_id = e.execution_id) from rdv2_customer_service.executions e where execution_id = '$id'"
  dc --profile tools run --rm --no-deps -T temporal-cli workflow describe -w "$wid" -r "$run" -o json 2>/dev/null |
    jq -r '"engine history after down/up: " + .workflowExecutionInfo.status' | tee "$SCRATCH/eng"
  grep -q COMPLETED "$SCRATCH/eng" || { echo "FAIL: engine history lost"; return 1; }
}

# Redaction of this run's outputs (service logs since the run started, the
# collector export written during the run, and the evidence files).
RUN_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OTEL_OFFSET=$( [[ -f "$OTEL_FILE" ]] && stat -c %s "$OTEL_FILE" || echo 0)
redaction() {
  local bad=0 src n
  for svc in api entry keycloak web worker dispatcher temporal; do dc logs --no-color --since "$RUN_START" "$svc" >"$SCRATCH/$svc.log" 2>&1; done
  tail -c +"$((OTEL_OFFSET + 1))" "$OTEL_FILE" >"$SCRATCH/collector-run.jsonl"
  cat "$PRIV/environments/$ENV_ID/identity-fixtures/"* "$PRIV/environments/$ENV_ID/secrets/"* >"$SCRATCH/secrets"
  printf '%s\n' '@tenant-a.rdv2.test' '@tenant-b.rdv2.test' 'code_verifier=' 'client_secret=' 'access_token=' 'RDV2-P04-SENTINEL-' >"$SCRATCH/literals"
  for src in "$SCRATCH"/{api,entry,keycloak,web,worker,dispatcher,temporal}.log "$SCRATCH/collector-run.jsonl" "$OUT"/*.log "$OUT"/*.txt "$OUT"/mcp/* "$OUT"/workflows/*; do
    [[ -f "$src" ]] || continue
    n=$(( $(grep -cE 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}' "$src") + $(grep -cFf "$SCRATCH/secrets" "$src") + $(grep -cFf "$SCRATCH/literals" "$src") ))
    printf '%-60s sensitive-marker lines: %s\n' "${src#"$SCRATCH/"}" "$n"
    ((n == 0)) || bad=1
  done
  echo "--- identity attribute keys in this run's spans (subject/tenant/email never labels)"
  n=$(jq -r '.. | objects | select(has("key")) | .key' "$SCRATCH/collector-run.jsonl" | grep -ciE 'subject|tenant|email|user\.(id|name)|enduser' || true)
  echo "identity-bearing attribute keys: $n"
  ((n == 0)) || bad=1
  echo "--- query strings in exported web span names/attributes (P03 F02 residual)"
  n=$(jq -r '.resourceSpans[]? | select(any(.resource.attributes[]?; .key == "service.name" and .value.stringValue == "rdv2-web")) | .scopeSpans[].spans[] | .name, (.attributes[]? | .value.stringValue // empty)' "$SCRATCH/collector-run.jsonl" | grep -c '?' || true)
  echo "web span names/attribute values containing '?': $n"
  ((n == 0)) || bad=1
  return "$bad"
}

step 00-identity bash -c "git rev-parse HEAD; git status --porcelain | wc -l | sed 's/^/dirty files: /'; cat $PRIV/build/build.env"
step 01-snapshot-before pre_snapshot
step 02-up make up
step 03-seed-idempotency seed_twice
step 04-upgrade-comparison post_snapshot
step 05-workflow-boundary workflow_boundary
step 06-status make status
step 07-smoke make smoke
step 08-entry-headers make test-entry
step 09-mcp-client-and-matrix mcp_suite
step 10-integration make test-integration
step 11-e2e make test-e2e
step 12-workflows workflows_suite
step 13-diagnose diagnose
step 14-down-preserves down_preserves
step 15-redaction redaction
cp "$OUT/mcp/milestones.txt" "$OUT/mcp-milestones.txt" 2>/dev/null || true
cp "$OUT/workflows/milestones.txt" "$OUT/workflows-milestones.txt" 2>/dev/null || true

echo "done: $OUT (see commands.tsv)"
verdict
