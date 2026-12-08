#!/usr/bin/env bash
# Reproducible RDV2-WS-P05 acceptance procedure for one local environment,
# derived from the P04 procedure (same storage/identity snapshot, H01
# storage detection, step accounting and source freeze): retained P04 -> P05
# upgrade or fresh start, seed idempotency, workflow-engine boundary,
# smoke, entry headers, the real MCP client suite, integration, browser, the
# workflow suite, the bounded Maestro suite (real worker crash and database
# outage after a reservation), the observability suite (LGTM ingestion,
# dashboards, investigation of a known execution, collector outage,
# unsampled/dropped telemetry, marker and cardinality scan), `down`
# preservation and a redaction scan of this run's outputs. Deterministic
# model mode only: no request reaches a model provider.
#
#   ops/evidence/p05-evidence.sh <env-id> [--self-test]
#
# Output: ${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P05}/<env-id>/
# RDV2_P05_BASELINE_SNAPSHOT=<file>: a snapshot taken on an earlier baseline
# (P04, or a P05 run); only the documented additive lines may differ.
# RDV2_PEER_PROJECT=<compose project>: another environment whose engine and
# databases are running, for the cross-environment isolation probe.
#
# Non-destructive: it stops/restarts services of the selected environment
# only and never deletes volumes. Tokens, passwords, contact emails and the
# instruction sentinel are never written; the redaction step fails the run
# if one appears. The run starts only from a committed source tree (exit 97
# otherwise; artifacts/ excluded), and the script, the source and the built
# release identity (build.env) are frozen for the run: a change to any of
# them ends the attempt (exit 98) and keeps its partial output.
set -uo pipefail

ENV_ID="${1:?usage: p05-evidence.sh <env-id> [--self-test]}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P05}/$ENV_ID"
PRIV="artifacts/private"
OTEL_FILE="$PRIV/environments/$ENV_ID/otel/traces.jsonl"
SCRATCH="$(mktemp -d)"
trap '[[ -n "${FOLLOWER:-}" ]] && kill -- -"$FOLLOWER" 2>/dev/null; rm -rf "$SCRATCH"' EXIT

# Documented additive upgrade differences (P03 -> P04 -> P05 -> P05 corrections); everything
# else, including any removal, is an unexpected change.
ADD_MIGRATIONS="3 4 5 6 7 8" # 00003 durable follow-ups, 00004 decision-binding repair, 00005 bounded Maestro accounting, 00006 dispatch identity and permit evidence, 00007 its guards, 00008 untracks schema-6 reservations
# Seed grant sets p04-journey and p05-usage: "<tenant> <username> <action>" per grant.
ADD_GRANTS="$(jq -r '.grantSets[] | select(.name == "p04-journey" or .name == "p05-usage") | .grants[] | .tenantId as $t | .username as $u | .actions[] | "\($t) \($u) \(.)"' database/seeds/p02-fixtures.json)"
grep -q ' usage:read$' <<<"$ADD_GRANTS" || { echo "cannot read the p04-journey/p05-usage grant sets"; exit 2; }
ADD_MCP_SCOPES="executions:read(optional) followups:request(optional)"
ADD_TABLES="rdv2_customer_service.attempts rdv2_customer_service.commands rdv2_customer_service.decisions
  rdv2_customer_service.execution_events rdv2_customer_service.executions rdv2_customer_service.followups
  rdv2_customer_service.proposals rdv2_tenancy.seed_grant_sets integration.outbox
  rdv2_customer_service.usage_events rdv2_customer_service.live_permits rdv2_foundation.live_binding"
# Exact constraint lines of the decision-binding repair (00004).
ADD_CONSTRAINTS="constraint rdv2_customer_service.decisions decisions_execution_id_decision_id_key UNIQUE (execution_id, decision_id) valid=true
constraint rdv2_customer_service.commands commands_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES rdv2_customer_service.decisions(execution_id, decision_id) valid=true
constraint rdv2_customer_service.followups followups_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES rdv2_customer_service.decisions(execution_id, decision_id) valid=true"

SCRIPT="$ROOT/ops/evidence/p05-evidence.sh"
BUILD_ENV="$PRIV/build/build.env"
fingerprint() {
  printf '%s %s %s %s' "$(sha256sum "$SCRIPT" | cut -d' ' -f1)" "$(git rev-parse HEAD)" \
    "$(git status --porcelain --untracked-files=all -- . ':(exclude)artifacts' | sha256sum | cut -d' ' -f1)" \
    "$(sha256sum "$BUILD_ENV" 2>/dev/null | cut -d' ' -f1)"
}
FREEZE="$(fingerprint)"
frozen() { [[ "$(fingerprint)" == "$FREEZE" ]]; }

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }
# step <name> <command...>: logs output, records the command's own exit code
# (PIPESTATUS, never the pipeline's tail) in commands.tsv and returns it.
step() {
  local name="$1"; shift
  local start rc
  if ! frozen; then
    printf '%s\t%s\t%s\t%s\n' "$name" "source-freeze check" 98 0 >>"$OUT/commands.tsv"
    echo "ABORT before $name: this script or the source changed during the run; attempt ended, output kept in $OUT"
    exit 98
  fi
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

# in_list <word> <space-separated list>
in_list() { local w; for w in $2; do [[ "$w" == "$1" ]] && return 0; done; return 1; }
# in_lines <line> <newline-separated list>: exact whole-line membership.
in_lines() { grep -qxF -- "$1" <<<"$2"; }

# migrations_ok <before> <after>: the after list strictly extends the before
# list with documented migrations only.
migrations_ok() {
  local b a v
  b="$(sed -n 's/^migrations //p' "$1")"; a="$(sed -n 's/^migrations //p' "$2")"
  [[ -n "$b" && -n "$a" && "$a" == "$b,"* ]] || return 1
  local last="${b##*,}"
  for v in $(tr ',' ' ' <<<"${a#"$b,"}"); do
    in_list "$v" "$ADD_MIGRATIONS" && ((v > last)) || return 1 # distinct and increasing
    last="$v"
  done
}

# scopes_ok <client> <before> <after>: the client's scope set only gains
# documented MCP scopes (and only on an MCP client).
scopes_ok() {
  local b a
  b="$(grep -F " $1 " "$2" | sed -n 's/^kc client-scopes [^ ]* [^ ]* //p' | tr ',' '\n' | sort)"
  a="$(grep -F " $1 " "$3" | sed -n 's/^kc client-scopes [^ ]* [^ ]* //p' | tr ',' '\n' | sort)"
  [[ -n "$b" && -n "$a" && "$1" == rdv2-mcp-cli-* ]] || return 1
  [[ -z "$(comm -23 <(echo "$b") <(echo "$a"))" ]] || return 1
  while read -r sc; do [[ -z "$sc" ]] || in_list "$sc" "$ADD_MCP_SCOPES" || return 1; done < <(comm -13 <(echo "$b") <(echo "$a"))
}

# changes <before> <after>: diff output (diff's "files differ" status is not
# a failure here; pipelines run under pipefail).
changes() { diff "$1" "$2" || true; }

# actions_added <before> <after>: the membership change is itemized by
# row-level lines in both snapshots and consists of additions only.
actions_added() {
  grep -q '^snapshot-format p04d$' "$1" || return 1
  changes "$1" "$2" | grep -q '^> action ' && ! changes "$1" "$2" | grep -q '^< action '
}

# unexpected <before> <after>: changed lines other than the documented
# additive ones. Row-level lines (action, constraint) are compared only when
# both snapshots carry them; a membership change the before snapshot cannot
# itemize is unexpected.
unexpected() {
  local before="$1" after="$2" line t f
  if ! grep -q '^snapshot-format p04d$' "$before"; then
    f="$(mktemp)"; grep -vE '^(snapshot-format|action|constraint) ' "$after" >"$f"; after="$f"
  fi
  changes "$before" "$after" | grep -E '^[<>]' | while IFS= read -r line; do
    case "$line" in
      "< migrations "* | "> migrations "* | "< app public.goose_db_version "* | "> app public.goose_db_version "*)
        migrations_ok "$before" "$after" || echo "$line" ;;
      "< app rdv2_tenancy.membership_actions "* | "> app rdv2_tenancy.membership_actions "*)
        actions_added "$before" "$after" || echo "$line" ;;
      "> action "*) in_lines "${line#> action }" "$ADD_GRANTS" || echo "$line" ;;
      "> owner "*) t="${line#> owner }"; in_list "${t%% *}" "$ADD_TABLES" || echo "$line" ;;
      "> constraint "*)
        t="${line#> constraint }"
        in_lines "${line#> }" "$ADD_CONSTRAINTS" || changes "$before" "$after" | grep -q "^> owner ${t%% *} " || echo "$line" ;;
      "> volume rdv2-"*"_temporaldata "*) ;;
      "< kc client-scopes "* | "> kc client-scopes "*)
        t="${line#? kc client-scopes }"; t="${t#* }"; scopes_ok "${t%% *}" "$before" "$after" || echo "$line" ;;
      *) echo "$line" ;;
    esac
  done
}

# snapshot: the P03 storage/identity snapshot plus row-level lines for the
# grants ("action <tenant> <fixture username> <action>"; a subject that is
# not a user of this environment's realm is shown as md5:<hash>) and the
# effective decision-binding keys.
snapshot() {
  local users
  echo "snapshot-format p04d"
  ops/evidence/p03-snapshot.sh "$ENV_ID" || return 1
  users="$(./ops/rdv2.sh compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -X -At -F ' ' -d rdv2_identity -c \
    "select u.id, u.username from user_entity u join realm r on r.id = u.realm_id where r.name = 'rdv2-$ENV_ID'")" || return 1
  ./ops/rdv2.sh compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -X -At -F ' ' -d rdv2_app -c \
    "select tenant_id, subject_id, md5(subject_id), action from rdv2_tenancy.membership_actions" |
    awk 'NR == FNR { if (NF == 2) user[$1] = $2; next }
         { print "action " $1 " " (($2 in user) ? user[$2] : "md5:" $3) " " $4 }' <(printf '%s\n' "$users") - | LC_ALL=C sort
  [[ "${PIPESTATUS[0]}" == 0 ]] || return 1
  ./ops/rdv2.sh compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -X -At -d rdv2_app -c "
    select 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid) || ' valid=' || convalidated
    from pg_constraint where contype in ('p', 'u', 'f') and conrelid in (select c.oid from pg_class c
      where c.relnamespace = 'rdv2_customer_service'::regnamespace and c.relname in ('decisions', 'commands', 'followups'))
    order by 1" || return 1
}

# same_state <before> <after>: the application state recorded around down/up.
same_state() { [[ -n "$1" && "$1" == "$2" ]]; }


dc() { ./ops/rdv2.sh compose "$@"; }

# ---------------------------------------------------------------- scenarios

# The environment is fresh only when a successful volume query finds no
# application volume; a failed query fails the step with the storage state
# unknown (never absent). Retained storage is snapshotted from its own
# database server (started if stopped), and a failed snapshot fails the step.
# storage-before.txt records "<absent|retained|unknown> <env-id>" for this
# run's output directory; only pre_snapshot writes it.
storage_state() { printf '%s %s\n' "$1" "$ENV_ID" >"$OUT/storage-before.txt"; }
# fresh_start: a successful inspection of this run recorded absent storage
# for this exact target (the only case in which an empty before-snapshot is
# legitimate).
fresh_start() { [[ "$(cat "$OUT/storage-before.txt" 2>/dev/null)" == "absent $ENV_ID" ]]; }
pre_snapshot() {
  local volumes
  : >"$OUT/snapshot-before.txt"; storage_state unknown
  volumes="$(docker volume ls -q --filter "label=com.docker.compose.project=rdv2-$ENV_ID" --filter label=com.docker.compose.volume=pgdata)" ||
    { echo "FAIL: the volume query failed; the storage state is unknown, not absent"; return 1; }
  if [[ -z "$volumes" ]]; then
    storage_state absent
    echo "no application volume for $ENV_ID: fresh environment start"
    return 0
  fi
  storage_state retained
  dc up -d --wait --wait-timeout 120 postgres >/dev/null 2>&1 || { echo "FAIL: retained storage present but its database did not start"; return 1; }
  snapshot >"$OUT/snapshot-before.txt" || { echo "FAIL: snapshot of the retained storage failed"; return 1; }
  echo "retained storage: snapshot taken before make up"; cat "$OUT/snapshot-before.txt"
}

seed_twice() {
  local bad=0 out all=""
  for i in 1 2; do
    out="$(make seed SEED_FOREIGN=1 2>&1 | grep -vE '^ ?Container|Pulling|Pulled')" || { echo "$out"; return 1; }
    echo "--- seed run $i"; echo "$out"; all+="$out"$'\n'
  done
  grep -q 'database: 0 rows created' <<<"$out" || { echo "FAIL: second seed created rows"; bad=1; }
  grep -qE 'keycloak: created' <<<"$out" && { echo "FAIL: second seed created Keycloak objects"; bad=1; }
  grep -qE 'grant set (p04-journey|p05-usage)' <<<"$out" && { echo "FAIL: second seed applied a grant set again"; bad=1; }
  # Each grant set is applied once per environment: by this run's first seed
  # (upgrade/fresh) or by an earlier run, in which case it is not repeated.
  local gs
  for gs in p04-journey p05-usage; do
    if grep -q "grant set $gs applied" <<<"$all"; then echo "grant set $gs applied by this run"
    else echo "grant set $gs already applied earlier (not repeated)"; fi
  done
  return "$bad"
}

compare_snapshots() {
  local before="$1" after="$2" label="$3" extra
  if [[ ! -s "$before" ]]; then
    fresh_start || { echo "FAIL $label: no earlier snapshot although the storage was not absent"; return 1; }
    echo "$label: no earlier snapshot (fresh start); after-state recorded"; return 0
  fi
  diff "$before" "$after" | sed 's/^/  /'
  extra="$(unexpected "$before" "$after")"
  if [[ -n "$extra" ]]; then echo "FAIL $label: unexpected storage/identity change:"; echo "$extra"; return 1; fi
  echo "PASS $label: tenants, memberships, contacts, ownership record, Keycloak users, browser clients, realm default scopes and the application volume unchanged; only documented additive lines differ"
}
post_snapshot() {
  local bad=0 c
  snapshot >"$OUT/snapshot-after-up.txt" || return 1
  # The decision-binding repair (00004): composite keys present and validated
  # with exactly the documented definition.
  while IFS= read -r c; do
    grep -qxF -- "$c" "$OUT/snapshot-after-up.txt" && echo "decision binding present and valid: $c" ||
      { echo "FAIL decision binding missing, different or not valid: $c"; bad=1; }
  done <<<"$ADD_CONSTRAINTS"
  compare_snapshots "$OUT/snapshot-before.txt" "$OUT/snapshot-after-up.txt" "before/after make up+seed" || bad=1
  if [[ -n "${RDV2_P05_BASELINE_SNAPSHOT:-}" ]]; then
    cp "$RDV2_P05_BASELINE_SNAPSHOT" "$OUT/snapshot-baseline.txt"
    [[ -s "$OUT/snapshot-baseline.txt" ]] || { echo "FAIL: baseline snapshot is empty"; return 1; }
    compare_snapshots "$OUT/snapshot-baseline.txt" "$OUT/snapshot-after-up.txt" "baseline/after" || bad=1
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

maestro_suite() {
  local dir; dir="$(cd "$OUT" && pwd)/maestro"
  mkdir -p "$dir"
  RDV2_MCP_OUT="$dir" make test-maestro
}

observability_suite() {
  local dir; dir="$(cd "$OUT" && pwd)/observability"
  mkdir -p "$dir"
  RDV2_MCP_OUT="$dir" make test-observability
}

# The observability suite must have recorded non-empty answers for the
# investigation queries of its known execution; an empty result is a
# failure, never a pass.
investigation() {
  local q="$OUT/observability/observability-queries.jsonl" bad=0 name
  [[ -s "$q" ]] || { echo "FAIL: no recorded observability queries"; return 1; }
  for name in "execution traces" "execution logs (go)" "execution logs (entry)" "succeeded executions" "usage attempts" "model calls"; do
    if jq -e --arg n "$name" 'select(.name == $n) | .result | fromjson |
        ((.traces // .data.result // []) | length) > 0' "$q" 2>/dev/null | grep -q true; then
      echo "PASS non-empty: $name"
    else
      echo "FAIL empty or missing: $name"; bad=1
    fi
  done
  jq -r 'select(.name | startswith("trace ")) | .name' "$q" | head -3
  return "$bad"
}

diagnose() {
  dc run --rm --no-deps worker diagnose 2>/dev/null | tail -1 | tee "$SCRATCH/diag"
  jq -e '.outboxOpen == 0 and .outboxDead == 0 and ([.executions[] | select(.action != null)] | length == 0)' "$SCRATCH/diag" >/dev/null ||
    { echo "FAIL: open outbox commands or executions needing reconciliation"; return 1; }
  echo "PASS: no open/dead outbox command; every open execution has a running engine run"
}

# `down` preserves data and history: a completed execution is still found in
# the application database and in the engine after down + up; every
# execution and outbox command recorded before down still exists; and every
# execution that was terminal before down keeps its state, version, events
# and effect. Open executions may legitimately move (a real expiry) while the
# environment restarts, so their state is not compared. The compared sets are
# the IDs read before down, so a transition committing meanwhile cannot make
# the two readings differ.
down_preserves() {
  local id wid run terminal executions outbox before after
  read -r id wid run < <(dc exec -T postgres psql -U postgres -d rdv2_app -XAtc \
    "select execution_id || ' ' || workflow_id || ' ' || workflow_run_id from rdv2_customer_service.executions where state = 'succeeded' order by updated_at desc limit 1" | tr -d '\r')
  [[ -n "$id" ]] || { echo "FAIL: no succeeded execution"; return 1; }
  ids() { # ids <table> <column> [where]: SQL list of quoted IDs ('' when none)
    dc exec -T postgres psql -U postgres -d rdv2_app -v ON_ERROR_STOP=1 -XAtc \
      "select coalesce(string_agg(quote_literal($2::text), ',' order by $2), '''''') from $1 ${3:-}" | tr -d '\r'
  }
  terminal="$(ids rdv2_customer_service.executions execution_id "where state in ('succeeded', 'rejected', 'expired', 'failed')")"
  executions="$(ids rdv2_customer_service.executions execution_id)"
  outbox="$(ids integration.outbox id)"
  [[ -n "$terminal" && -n "$executions" && -n "$outbox" ]] || { echo "FAIL: could not read the recorded IDs"; return 1; }
  app_state() {
    dc exec -T postgres psql -U postgres -d rdv2_app -XAtc "select 'execution ' || execution_id || ' state=' || state || ' version=' || state_version ||
      ' effects=' || (select count(*) from rdv2_customer_service.followups f where f.execution_id = e.execution_id) ||
      ' events=' || (select count(*) from rdv2_customer_service.execution_events v where v.execution_id = e.execution_id)
      from rdv2_customer_service.executions e where execution_id = '$id';
      select 'recorded before down still present: executions=' ||
        (select count(*) from rdv2_customer_service.executions where execution_id::text in ($executions)) ||
        ' outbox=' || (select count(*) from integration.outbox where id::text in ($outbox));
      select 'terminal before down: executions=' || count(*) || ' effects=' || coalesce(sum(x.effects), 0) || ' events=' || coalesce(sum(x.events), 0) ||
        ' md5=' || coalesce(md5(string_agg(x.execution_id || ':' || x.state || ':' || x.state_version || ':' || x.effects || ':' || x.events, '|' order by x.execution_id)), '-')
      from (select e.execution_id::text, e.state, e.state_version,
          (select count(*) from rdv2_customer_service.followups f where f.execution_id = e.execution_id) effects,
          (select count(*) from rdv2_customer_service.execution_events v where v.execution_id = e.execution_id) events
        from rdv2_customer_service.executions e
        where e.execution_id::text in ($terminal)) x" | tr -d '\r'
  }
  before="$(app_state)"; echo "before down: $before"
  kill -0 "${FOLLOWER:-}" 2>/dev/null || { echo "FAIL: the service log follower is not running (the run's logs are not all captured)"; return 1; }
  make down || return 1
  follower_done || return 1
  docker volume ls -q --filter "label=com.docker.compose.project=$(grep '^COMPOSE_PROJECT_NAME=' "$PRIV/environments/$ENV_ID/compose.env" | cut -d= -f2)" | sort
  make up >/dev/null || return 1
  after="$(app_state)"; echo "after up:    $after"
  same_state "$before" "$after" || { echo "FAIL: recorded executions/commands or terminal state, events or effects changed across down/up"; return 1; }
  echo "PASS: every execution and command recorded before down is still present, and every terminal execution keeps its state, version, events and effect across down/up"
  dc --profile tools run --rm --no-deps -T temporal-cli workflow describe -w "$wid" -r "$run" -o json 2>/dev/null |
    jq -r '"engine history after down/up: " + .workflowExecutionInfo.status' | tee "$SCRATCH/eng"
  grep -q COMPLETED "$SCRATCH/eng" || { echo "FAIL: engine history lost"; return 1; }
}

# Redaction of this run's outputs (service logs since the run started, the
# collector export written during the run, and the evidence files).
RUN_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OTEL_OFFSET=$( [[ -f "$OTEL_FILE" ]] && stat -c %s "$OTEL_FILE" || echo 0)
SERVICES="api entry keycloak web worker dispatcher temporal otel-collector"
# Service logs of this run (owner review of RDV2-WS-P05-CORRECTIONS, F03).
# The suites stop, restart and recreate containers, and step 17 removes
# them, so a later `docker compose logs` no longer shows their earlier
# output: the logs are followed from step 2 to the `down` of step 17
# (`logs -f` attaches to recreated containers), and captured again after
# its `up`. A follower that stopped early, ended with an error or saw no
# line of a service, and a failed or empty capture, fail.
follow_logs() {
  setsid bash -c './ops/rdv2.sh compose logs -f --no-color --since "$1" >"$2/logs-run.log" 2>"$2/logs-run.err"; echo $? >"$2/logs-run.rc"' \
    _ "$RUN_START" "$SCRATCH" &
  FOLLOWER=$!
}
follower_done() { # after `down`: the follower ends with the containers
  local i
  for i in $(seq 60); do [[ -s "$SCRATCH/logs-run.rc" ]] && break; sleep 1; done
  [[ "$(cat "$SCRATCH/logs-run.rc" 2>/dev/null)" == 0 ]] ||
    { echo "FAIL: the service log follower did not end cleanly: $(head -c 300 "$SCRATCH/logs-run.err" 2>/dev/null)"; return 1; }
  echo "followed logs of the run: $(wc -l <"$SCRATCH/logs-run.log") lines"
}
capture_logs() { # capture_logs <phase>
  local svc f bad=0
  for svc in $SERVICES; do
    f="$SCRATCH/logs-$1-$svc.log"
    if ! dc logs --no-color --since "$RUN_START" "$svc" >"$f" 2>"$f.err"; then
      echo "FAIL: the $1 logs of $svc could not be read: $(head -c 300 "$f.err")"; bad=1
    elif [[ ! -s "$f" ]]; then
      echo "FAIL: the $1 logs of $svc are empty (nothing inspected)"; bad=1
    else
      echo "$1 logs of $svc: $(wc -l <"$f") lines"
    fi
  done
  return "$bad"
}
# The secret and fixture values to look for, one per line: a missing or
# empty file fails instead of leaving nothing to match.
patterns() {
  local f files=0
  : >"$SCRATCH/secrets"
  for f in "$PRIV/environments/$ENV_ID/identity-fixtures/"* "$PRIV/environments/$ENV_ID/secrets/"*; do
    [[ -s "$f" ]] || { echo "FAIL: secret or fixture value $f is missing or empty"; return 1; }
    awk 'NF' "$f" >>"$SCRATCH/secrets" || return 1
    files=$((files + 1))
  done
  (($(wc -l <"$SCRATCH/secrets") >= files)) || { echo "FAIL: a secret or fixture file holds no value"; return 1; }
  echo "secret and fixture values: $(wc -l <"$SCRATCH/secrets") from $files files"
  printf '%s\n' '@tenant-a.rdv2.test' '@tenant-b.rdv2.test' 'code_verifier=' 'client_secret=' 'access_token=' 'RDV2-P04-SENTINEL-' 'rdv2p05marker' >"$SCRATCH/literals"
}
count() { local n; n=$(grep -c "$@"); (($? < 2)) && echo "$n"; } # a grep error (exit 2) fails
# scan <file>: lines with a token, a secret or fixture value or a literal
# marker. A missing, empty or unreadable file fails like a finding.
scan() {
  local name="${1#"$SCRATCH/"}" a b c
  [[ -s "$1" ]] || { echo "FAIL: $name is missing or empty (nothing inspected)"; return 1; }
  a=$(count -E 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}' "$1") && b=$(count -Ff "$SCRATCH/secrets" "$1") &&
    c=$(count -Ff "$SCRATCH/literals" "$1") || { echo "FAIL: $name could not be scanned"; return 1; }
  printf '%-60s sensitive-marker lines: %s\n' "$name" "$((a + b + c))"
  ((a + b + c == 0))
}
redaction() {
  local bad=0 src svc
  capture_logs after-up || bad=1
  run_export "$OTEL_FILE" "$OTEL_OFFSET" "$SCRATCH/collector-run.jsonl" || bad=1
  patterns || return 1
  # Required: the followed logs with lines of every service, the capture of
  # every service after step 17 and the raw bytes of the run's export,
  # including a partial first record the decoded checks drop.
  for svc in $SERVICES; do
    grep -qE "^$svc-[0-9]+ +[|]" "$SCRATCH/logs-run.log" 2>/dev/null ||
      { echo "FAIL: the followed logs have no line of $svc (nothing inspected)"; bad=1; }
  done
  scan "$SCRATCH/logs-run.log" || bad=1
  for svc in $SERVICES; do scan "$SCRATCH/logs-after-up-$svc.log" || bad=1; done
  scan "$SCRATCH/collector-run.jsonl.raw" || bad=1
  for src in "$OUT"/*.log "$OUT"/*.txt "$OUT"/mcp/* "$OUT"/workflows/* "$OUT"/maestro/* "$OUT"/observability/*; do
    [[ -e "$src" ]] || continue # a pattern without a match
    if [[ "$src" == "$OUT/snapshot-before.txt" && -f "$src" && ! -s "$src" ]] && fresh_start; then
      echo "snapshot-before.txt: intentionally empty (inspection succeeded, no storage for $ENV_ID)"; continue
    fi
    scan "$src" || bad=1
  done
  export_checks "$SCRATCH/collector-run.jsonl" || bad=1
  return "$bad"
}

# The run's part of the collector's trace export: the bytes after the offset
# recorded at the run start, kept raw in <out>.raw for the redaction scan.
# In <out> a partial first record (the offset fell inside a line) is
# dropped, so every remaining line is a whole record for the decoded checks.
# A file shorter than the offset (truncated or replaced) fails instead of
# yielding nothing.
run_export() { # run_export <file> <offset> <out>
  local size prev
  [[ -f "$1" ]] || { echo "FAIL: trace export $1 is missing"; return 1; }
  size=$(stat -c %s "$1") || return 1
  ((size > $2)) || { echo "FAIL: trace export has $size bytes, not more than the run-start offset $2 (truncated, replaced or empty)"; return 1; }
  tail -c +"$(($2 + 1))" "$1" >"$3.raw" || return 1
  prev=$( (($2 == 0)) && echo 0a || tail -c +"$2" "$1" | head -c 1 | od -An -tx1 | tr -d ' \n')
  if [[ "$prev" == 0a ]]; then cp "$3.raw" "$3"; else tail -n +2 "$3.raw" >"$3"; fi
  echo "trace export of this run: $((size - $2)) bytes from offset $2, $(wc -l <"$3") whole records"
}

# Identity-bearing attribute keys and query strings in web spans. A decode
# error, or an export without attribute keys or web spans, fails: an empty
# result is evidence only when the input was read (RDV2-WS-P05-CORRECTIONS
# F03).
export_checks() { # export_checks <jsonl>
  local keys web n
  echo "--- identity attribute keys in this run's spans (subject/tenant/email never labels)"
  keys=$(jq -r '.. | objects | select(has("key")) | .key' "$1") || { echo "FAIL: the run's trace export could not be decoded"; return 1; }
  [[ -n "$keys" ]] || { echo "FAIL: no attribute keys in the run's trace export (nothing inspected)"; return 1; }
  n=$(grep -ciE 'subject|tenant|email|user\.(id|name)|enduser' <<<"$keys" || true)
  echo "attribute keys inspected: $(wc -l <<<"$keys"); identity-bearing attribute keys: $n"
  ((n == 0)) || return 1
  echo "--- query strings in exported web span names/attributes (P03 F02 residual)"
  web=$(jq -r '.resourceSpans[]? | select(any(.resource.attributes[]?; .key == "service.name" and .value.stringValue == "rdv2-web")) | .scopeSpans[].spans[] | .name, (.attributes[]? | .value.stringValue // empty)' "$1") ||
    { echo "FAIL: the run's trace export could not be decoded"; return 1; }
  [[ -n "$web" ]] || { echo "FAIL: no rdv2-web spans in the run's trace export (nothing inspected)"; return 1; }
  n=$(grep -c '?' <<<"$web" || true)
  echo "web span names/attribute values inspected: $(wc -l <<<"$web"); containing '?': $n"
  ((n == 0))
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
  [[ -n "$(unexpected "$SCRATCH/b" "$SCRATCH/a")" ]] || { echo "self-test FAIL: a changed tenant row passed the upgrade filter"; exit 1; }

  # Upgrade filter: documented additions pass; removals, mutations and
  # undocumented additions do not.
  TA=0a000000-0000-4000-8000-00000000000a
  base() {
    printf '%s\n' 'snapshot-format p04d' 'app rdv2_tenancy.membership_actions rows=2 md5=m1' 'app public.goose_db_version rows=3 md5=g1' \
      'migrations 1,2,3' "action $TA tenant-a-operator contacts:read" "action $TA tenant-a-viewer contacts:read" \
      'constraint rdv2_customer_service.followups followups_decision_id_fkey FOREIGN KEY (decision_id) valid=true' \
      'kc client-scopes rdv2-e rdv2-mcp-cli-e contacts:read(optional),email(default)' 'kc client-scopes rdv2-e rdv2-web-e email(default)'
  }
  expect_filter() { # expect_filter <pass|fail> <label> <sed expression>
    base >"$SCRATCH/b"; base | sed -E "$3" >"$SCRATCH/a"
    local out; out="$(unexpected "$SCRATCH/b" "$SCRATCH/a")"
    if [[ "$1" == pass && -n "$out" ]] || [[ "$1" == fail && -z "$out" ]]; then
      echo "self-test FAIL: upgrade filter, $2 (expected $1): $out"; exit 1
    fi
  }
  repair="$(sed -n 3p <<<"$ADD_CONSTRAINTS")"
  expect_filter pass "documented migration, grant and repair constraint" "s/^migrations 1,2,3\$/migrations 1,2,3,4/; s/rows=3 md5=g1/rows=4 md5=g2/; s/rows=2 md5=m1/rows=3 md5=m2/; \$a action $TA tenant-a-operator executions:read
\$a $repair"
  expect_filter pass "documented MCP scope" '/rdv2-mcp-cli-e /s/$/,followups:request(optional)/'
  expect_filter fail "removed migration record" 's/^migrations 1,2,3$/migrations 1,2/'
  expect_filter fail "replaced migration record" 's/^migrations 1,2,3$/migrations 1,2,4/'
  expect_filter fail "undocumented migration" 's/^migrations 1,2,3$/migrations 1,2,3,9/'
  expect_filter fail "renumbered last migration" 's/^migrations 1,2,3$/migrations 1,2,34/'
  expect_filter fail "repeated documented migration" 's/^migrations 1,2,3$/migrations 1,2,3,4,4/; s/rows=3 md5=g1/rows=5 md5=g2/'
  expect_filter fail "migration table changed without a new migration" 's/rows=3 md5=g1/rows=3 md5=g9/'
  expect_filter fail "removed membership action" "/^action $TA tenant-a-viewer contacts:read\$/d; s/rows=2 md5=m1/rows=1 md5=m2/"
  expect_filter fail "undocumented membership action" "s/rows=2 md5=m1/rows=3 md5=m2/; \$a action $TA tenant-a-operator contacts:delete"
  expect_filter fail "viewer escalated to a documented action" "s/rows=2 md5=m1/rows=3 md5=m2/; \$a action $TA tenant-a-viewer followups:approve"
  expect_filter fail "grant to a subject outside the realm" "s/rows=2 md5=m1/rows=3 md5=m2/; \$a action $TA md5:0123 executions:read"
  expect_filter fail "mutated membership rows" 's/rows=2 md5=m1/rows=2 md5=m3/'
  expect_filter fail "removed MCP scope" 's/rdv2-mcp-cli-e contacts:read\(optional\),email/rdv2-mcp-cli-e email/'
  expect_filter fail "undocumented MCP scope" 's/rdv2-mcp-cli-e contacts:read\(optional\)/rdv2-mcp-cli-e admin(optional),contacts:read(optional)/'
  expect_filter fail "scope added to the web client" '/rdv2-web-e /s/$/,followups:request(optional)/'
  expect_filter fail "removed constraint" '/followups_decision_id_fkey/d'
  expect_filter fail "repair constraint with another definition" "\$a ${repair/ valid=true/ ON DELETE CASCADE valid=true}"
  expect_filter fail "repair constraint not validated" "\$a ${repair/valid=true/valid=false}"
  # A baseline without row-level lines cannot vouch for a membership change.
  base | grep -vE '^(snapshot-format|action|constraint) ' >"$SCRATCH/b"; base | sed 's/rows=2 md5=m1/rows=3 md5=m2/' >"$SCRATCH/a"
  [[ -n "$(unexpected "$SCRATCH/b" "$SCRATCH/a")" ]] || { echo "self-test FAIL: an unitemized membership change passed"; exit 1; }

  # Absent versus failed baseline snapshot.
  : >"$SCRATCH/empty"; printf 'x\n' >"$SCRATCH/after"
  storage_state absent
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" absent >/dev/null || { echo "self-test FAIL: an absent environment failed"; exit 1; }
  storage_state retained
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" retained >/dev/null && { echo "self-test FAIL: a failed retained snapshot passed"; exit 1; }
  storage_state unknown
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" unknown >/dev/null && { echo "self-test FAIL: an unknown storage state passed"; exit 1; }

  # Storage detection (docker, the database start and the snapshot are
  # replaced inside a subshell): a failed volume query is never a fresh start.
  expect_pre() { # expect_pre <pass|fail> <storage state> <label> <volume query body> <snapshot body>
    local rc state
    ( eval "docker() { $4; }; dc() { :; }; snapshot() { $5; }"; pre_snapshot ) >"$SCRATCH/pre.log" 2>&1
    rc=$?; state="$(cat "$OUT/storage-before.txt")"; [[ "${state#* }" == "$ENV_ID" ]] && state="${state%% *}"
    if [[ "$1" == pass && $rc != 0 ]] || [[ "$1" == fail && $rc == 0 ]] || [[ "$state" != "$2" ]] ||
      { [[ "$2" != absent ]] && grep -q fresh "$SCRATCH/pre.log"; }; then
      echo "self-test FAIL: storage detection, $3 (expected $1/$2, got exit $rc/$state): $(cat "$SCRATCH/pre.log")"; exit 1
    fi
  }
  expect_pre fail unknown "volume query error" 'echo "Cannot connect to the Docker daemon" >&2; return 1' 'echo x'
  expect_pre pass absent "successful query without a volume" 'return 0' 'echo x'
  expect_pre fail retained "existing volume, failed snapshot" 'echo rdv2-e_pgdata' 'return 1'
  expect_pre pass retained "existing volume, snapshot taken" 'echo rdv2-e_pgdata' 'echo snapshot-format p04d'

  # Investigation: an empty or missing query result fails; recorded data passes.
  mkdir -p "$OUT/observability"
  for name in "execution traces" "execution logs (go)" "execution logs (entry)" "succeeded executions" "usage attempts" "model calls"; do
    jq -cn --arg n "$name" '{name: $n, result: ({data: {result: [{x: 1}]}} | tojson)}'
  done >"$OUT/observability/observability-queries.jsonl"
  investigation >/dev/null || { echo "self-test FAIL: recorded non-empty investigation failed"; exit 1; }
  sed -i 's/\[{\\"x\\":1}\]/[]/' "$OUT/observability/observability-queries.jsonl"
  grep -q 'x' <<<"$(head -1 "$OUT/observability/observability-queries.jsonl" | jq -r .result)" && { echo "self-test FAIL: fixture not emptied"; exit 1; }
  investigation >/dev/null && { echo "self-test FAIL: an empty investigation result passed"; exit 1; }
  : >"$OUT/observability/observability-queries.jsonl"
  investigation >/dev/null && { echo "self-test FAIL: missing investigation queries passed"; exit 1; }

  # Down/up assertion and source freeze.
  same_state "execution x state=succeeded effects=1" "execution x state=succeeded effects=0" && { echo "self-test FAIL: changed state after down/up passed"; exit 1; }
  same_state "" "" && { echo "self-test FAIL: an unrecorded state passed"; exit 1; }
  same_state "execution x state=succeeded effects=1" "execution x state=succeeded effects=1" || { echo "self-test FAIL: equal state failed"; exit 1; }
  FREEZE="changed"
  ( step after-change true ) >/dev/null; [[ $? == 98 ]] || { echo "self-test FAIL: a changed source did not end the attempt"; exit 1; }
  # Trace export of the run: aligned to whole records, decode errors and
  # empty inspections fail, findings fail.
  span() { printf '{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"%s"}}]},"scopeSpans":[{"spans":[{"name":"%s","attributes":[{"key":"%s","value":{"stringValue":"v"}}]}]}]}]}\n' "$@"; }
  { span rdv2-api "GET /old" http.route; span rdv2-web "GET /cut?q=1" enduser.id; span rdv2-web "GET /" http.route; } >"$SCRATCH/otel.jsonl"
  off=$(( $(head -1 "$SCRATCH/otel.jsonl" | wc -c) + 7 ))
  run_export "$SCRATCH/otel.jsonl" "$off" "$SCRATCH/run.jsonl" >/dev/null && export_checks "$SCRATCH/run.jsonl" >/dev/null ||
    { echo "self-test FAIL: an offset inside a record was not aligned to whole records"; exit 1; }
  [[ "$(wc -l <"$SCRATCH/run.jsonl")" == 1 ]] || { echo "self-test FAIL: the partial first record was kept or the next one lost"; exit 1; }
  run_export "$SCRATCH/otel.jsonl" "$(stat -c %s "$SCRATCH/otel.jsonl")" "$SCRATCH/run.jsonl" >/dev/null &&
    { echo "self-test FAIL: an export no longer than the offset passed"; exit 1; }
  run_export "$SCRATCH/missing.jsonl" 0 "$SCRATCH/run.jsonl" >/dev/null && { echo "self-test FAIL: a missing export passed"; exit 1; }
  printf 'not json\n' >>"$SCRATCH/run.jsonl"
  export_checks "$SCRATCH/run.jsonl" >/dev/null 2>&1 && { echo "self-test FAIL: an undecodable export passed"; exit 1; }
  span rdv2-api "GET /x" http.route >"$SCRATCH/run.jsonl"
  export_checks "$SCRATCH/run.jsonl" >/dev/null 2>&1 && { echo "self-test FAIL: an export without web spans passed"; exit 1; }
  : >"$SCRATCH/run.jsonl"
  export_checks "$SCRATCH/run.jsonl" >/dev/null 2>&1 && { echo "self-test FAIL: an empty export passed"; exit 1; }
  { span rdv2-web "GET /" enduser.id; } >"$SCRATCH/run.jsonl"
  export_checks "$SCRATCH/run.jsonl" >/dev/null 2>&1 && { echo "self-test FAIL: an identity-bearing key passed"; exit 1; }
  { span rdv2-web "GET /?q=1" http.route; } >"$SCRATCH/run.jsonl"
  export_checks "$SCRATCH/run.jsonl" >/dev/null 2>&1 && { echo "self-test FAIL: a web query string passed"; exit 1; }
  # Redaction inputs (owner review, F03): a failed or empty log capture, a
  # finding in the collector's own log, missing secret values, a finding in
  # the partial first record of the export and an unreadable source fail.
  expect_redaction() { # expect_redaction <pass|fail> <label> <setup>
    local rc
    ( PRIV="$SCRATCH/rp"; ENV_ID=e; OUT="$SCRATCH/ro"; OTEL_FILE="$SCRATCH/ro.jsonl"; SCRATCH="$SCRATCH/rs"
      rm -rf "$PRIV" "$OUT" "$SCRATCH"; mkdir -p "$PRIV/environments/e/identity-fixtures" "$PRIV/environments/e/secrets" "$OUT" "$SCRATCH"
      printf 'fixture-subject-0001\n' >"$PRIV/environments/e/identity-fixtures/u"; printf 'secret-value-0001\n' >"$PRIV/environments/e/secrets/s"
      echo clean >"$OUT/00-identity.log"
      { span rdv2-api "GET /old" http.route; span rdv2-api "GET /cut/run" http.route; span rdv2-web "GET /" http.route; } >"$OTEL_FILE"
      OTEL_OFFSET=$(( $(head -1 "$OTEL_FILE" | wc -c) + 7 ))
      for svc in $SERVICES; do echo "$svc-1  | followed line"; done >"$SCRATCH/logs-run.log"
      dc() { echo "$5 log line"; }
      eval "$3"
      redaction ) >"$SCRATCH/redaction.log" 2>&1
    rc=$?
    if [[ "$1" == pass && $rc != 0 ]] || [[ "$1" == fail && $rc == 0 ]]; then
      echo "self-test FAIL: redaction, $2 (expected $1): $(cat "$SCRATCH/redaction.log")"; exit 1
    fi
  }
  expect_redaction pass "clean inputs" ''
  expect_redaction fail "secret value in a service log" 'dc() { echo "$5 secret-value-0001"; }'
  expect_redaction fail "log capture error" 'dc() { echo "Cannot connect to the Docker daemon" >&2; return 1; }'
  expect_redaction fail "empty log capture" 'dc() { :; }'
  expect_redaction fail "finding only in the followed logs of the run" 'echo "api-1  | secret-value-0001" >>"$SCRATCH/logs-run.log"'
  expect_redaction fail "followed logs without a service" 'sed -i "/^temporal-1 /d" "$SCRATCH/logs-run.log"'
  expect_redaction fail "followed logs missing" 'rm "$SCRATCH/logs-run.log"'
  expect_redaction fail "finding in the collector log" 'dc() { [[ $5 == otel-collector ]] && echo "access_token=x" || echo "$5 ok"; }'
  expect_redaction fail "missing secret values" 'rm "$PRIV/environments/e/secrets/s"'
  expect_redaction fail "finding in the partial first record" 'sed -i "2s|/cut/run|/cut/secret-value-0001|" "$OTEL_FILE"'
  expect_redaction fail "unreadable evidence source" 'mkdir "$OUT/x.log"'
  # Fresh-start before-snapshot (RDV2-WS-P06 §4): empty only after a
  # successful inspection recorded absent storage for this run and target.
  expect_redaction pass "fresh start, empty before-snapshot after absent inspection" ': >"$OUT/snapshot-before.txt"; printf "absent %s\n" "$ENV_ID" >"$OUT/storage-before.txt"'
  expect_redaction pass "retained storage, complete before-snapshot" 'echo "snapshot-format p04d" >"$OUT/snapshot-before.txt"; printf "retained %s\n" "$ENV_ID" >"$OUT/storage-before.txt"'
  expect_redaction fail "retained storage, empty before-snapshot" ': >"$OUT/snapshot-before.txt"; printf "retained %s\n" "$ENV_ID" >"$OUT/storage-before.txt"'
  expect_redaction fail "unknown storage, empty before-snapshot" ': >"$OUT/snapshot-before.txt"; printf "unknown %s\n" "$ENV_ID" >"$OUT/storage-before.txt"'
  expect_redaction fail "absent recorded for another target" ': >"$OUT/snapshot-before.txt"; echo "absent other" >"$OUT/storage-before.txt"'
  expect_redaction fail "empty before-snapshot without a storage record" ': >"$OUT/snapshot-before.txt"'
  expect_redaction fail "absent storage but a before-snapshot with a finding" 'echo secret-value-0001 >"$OUT/snapshot-before.txt"; printf "absent %s\n" "$ENV_ID" >"$OUT/storage-before.txt"'
  echo "self-test OK: step exit codes are recorded and fail the verdict; the upgrade filter passes only documented additions (21 cases); a failed volume query is never a fresh start, and absent, unknown and failed snapshots differ; empty or missing investigation results fail; down/up state and the source/release freeze are asserted; the run's trace export is aligned to whole records, and a missing, truncated, undecodable or empty export fails like a finding (8 cases); the redaction scan fails on a failed or empty log capture, followed logs that are missing or lack a service, missing secret values, an unreadable source and findings in the followed or later service logs or in the raw export (11 cases); an empty before-snapshot passes only after a successful inspection recorded absent storage for the same run and target (7 cases)"
  exit 0
fi

if [[ -n "$(git status --porcelain --untracked-files=all -- . ':(exclude)artifacts')" ]]; then
  echo "refusing to start: uncommitted source changes (the evidence must name one commit; artifacts/ is excluded)"
  exit 97
fi
mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
step 00-identity bash -c "git rev-parse HEAD; git status --porcelain | wc -l | sed 's/^/dirty files: /'; cat $BUILD_ENV; sha256sum $BUILD_ENV"
step 01-snapshot-before pre_snapshot
step 02-up make up
follow_logs # until the down of step 17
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
step 13-maestro maestro_suite
step 14-observability observability_suite
step 15-investigation investigation
step 16-diagnose diagnose
step 17-down-preserves down_preserves
step 18-redaction redaction
for s in mcp workflows maestro observability; do cp "$OUT/$s/milestones.txt" "$OUT/$s-milestones.txt" 2>/dev/null || true; done

frozen || { printf '%s\t%s\t%s\t%s\n' verdict "source-freeze check" 98 0 >>"$OUT/commands.tsv"; echo "ABORT: this script or the source changed during the run"; exit 98; }
echo "done: $OUT (see commands.tsv)"
verdict
