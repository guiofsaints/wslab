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
# (RDV2-WS-P04-CORRECTIONS runs use RDV2_EVIDENCE_ROOT=
# artifacts/evidence/v0.1.0/RDV2-WS-P04/corrections.)
# RDV2_P04_BASELINE_SNAPSHOT=<file>: a snapshot taken on an earlier baseline
# (P03, or the P04 run); only the documented additive lines may differ.
# RDV2_PEER_PROJECT=<compose project>: another environment whose engine and
# databases are running, for the cross-environment isolation probe.
#
# Non-destructive: it stops/restarts services of the selected environment
# only and never deletes volumes. Tokens, passwords, contact emails and the
# instruction sentinel are never written; the redaction step fails the run
# if one appears. The run starts only from a committed source tree (exit 97
# otherwise; artifacts/ excluded), and the script and the source are frozen
# for the run: a change to either ends the attempt (exit 98) and keeps its
# partial output.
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

# Documented additive upgrade differences (P03 -> P04 -> P04 corrections);
# everything else, including any removal, is an unexpected change.
ADD_MIGRATIONS="3 4" # 00003 durable follow-ups, 00004 decision-binding repair
# Seed grant set p04-journey: "<tenant> <username> <action>" per grant.
ADD_GRANTS="$(jq -r '.grantSets[] | select(.name == "p04-journey") | .grants[] | .tenantId as $t | .username as $u | .actions[] | "\($t) \($u) \(.)"' database/seeds/p02-fixtures.json)"
[[ -n "$ADD_GRANTS" ]] || { echo "cannot read the p04-journey grant set"; exit 2; }
ADD_MCP_SCOPES="executions:read(optional) followups:request(optional)"
ADD_TABLES="rdv2_customer_service.attempts rdv2_customer_service.commands rdv2_customer_service.decisions
  rdv2_customer_service.execution_events rdv2_customer_service.executions rdv2_customer_service.followups
  rdv2_customer_service.proposals rdv2_tenancy.seed_grant_sets integration.outbox"
# Exact constraint lines of the decision-binding repair (00004).
ADD_CONSTRAINTS="constraint rdv2_customer_service.decisions decisions_execution_id_decision_id_key UNIQUE (execution_id, decision_id) valid=true
constraint rdv2_customer_service.commands commands_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES rdv2_customer_service.decisions(execution_id, decision_id) valid=true
constraint rdv2_customer_service.followups followups_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES rdv2_customer_service.decisions(execution_id, decision_id) valid=true"

SCRIPT="$ROOT/ops/evidence/p04-evidence.sh"
fingerprint() {
  printf '%s %s %s' "$(sha256sum "$SCRIPT" | cut -d' ' -f1)" "$(git rev-parse HEAD)" \
    "$(git status --porcelain --untracked-files=all -- . ':(exclude)artifacts' | sha256sum | cut -d' ' -f1)"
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
pre_snapshot() {
  local volumes
  : >"$OUT/snapshot-before.txt"; echo unknown >"$OUT/storage-before.txt"
  volumes="$(docker volume ls -q --filter "label=com.docker.compose.project=rdv2-$ENV_ID" --filter label=com.docker.compose.volume=pgdata)" ||
    { echo "FAIL: the volume query failed; the storage state is unknown, not absent"; return 1; }
  if [[ -z "$volumes" ]]; then
    echo absent >"$OUT/storage-before.txt"
    echo "no application volume for $ENV_ID: fresh environment start"
    return 0
  fi
  echo retained >"$OUT/storage-before.txt"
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
  grep -q 'grant set p04-journey' <<<"$out" && { echo "FAIL: second seed applied the grant set again"; bad=1; }
  # The grant set is applied once per environment: by this run's first seed
  # (upgrade/fresh) or by an earlier run, in which case it is not repeated.
  if grep -q 'grant set p04-journey applied' <<<"$all"; then echo "grant set p04-journey applied by this run"
  else echo "grant set p04-journey already applied earlier (not repeated)"; fi
  return "$bad"
}

compare_snapshots() {
  local before="$1" after="$2" label="$3" extra
  if [[ ! -s "$before" ]]; then
    [[ "$(cat "$OUT/storage-before.txt" 2>/dev/null)" == absent ]] || { echo "FAIL $label: no earlier snapshot although the storage was not absent"; return 1; }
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
  if [[ -n "${RDV2_P04_BASELINE_SNAPSHOT:-}" ]]; then
    cp "$RDV2_P04_BASELINE_SNAPSHOT" "$OUT/snapshot-baseline.txt"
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
  make down || return 1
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
  expect_filter fail "undocumented migration" 's/^migrations 1,2,3$/migrations 1,2,3,5/'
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
  echo absent >"$OUT/storage-before.txt"
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" absent >/dev/null || { echo "self-test FAIL: an absent environment failed"; exit 1; }
  echo retained >"$OUT/storage-before.txt"
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" retained >/dev/null && { echo "self-test FAIL: a failed retained snapshot passed"; exit 1; }
  echo unknown >"$OUT/storage-before.txt"
  compare_snapshots "$SCRATCH/empty" "$SCRATCH/after" unknown >/dev/null && { echo "self-test FAIL: an unknown storage state passed"; exit 1; }

  # Storage detection (docker, the database start and the snapshot are
  # replaced inside a subshell): a failed volume query is never a fresh start.
  expect_pre() { # expect_pre <pass|fail> <storage state> <label> <volume query body> <snapshot body>
    local rc state
    ( eval "docker() { $4; }; dc() { :; }; snapshot() { $5; }"; pre_snapshot ) >"$SCRATCH/pre.log" 2>&1
    rc=$?; state="$(cat "$OUT/storage-before.txt")"
    if [[ "$1" == pass && $rc != 0 ]] || [[ "$1" == fail && $rc == 0 ]] || [[ "$state" != "$2" ]] ||
      { [[ "$2" != absent ]] && grep -q fresh "$SCRATCH/pre.log"; }; then
      echo "self-test FAIL: storage detection, $3 (expected $1/$2, got exit $rc/$state): $(cat "$SCRATCH/pre.log")"; exit 1
    fi
  }
  expect_pre fail unknown "volume query error" 'echo "Cannot connect to the Docker daemon" >&2; return 1' 'echo x'
  expect_pre pass absent "successful query without a volume" 'return 0' 'echo x'
  expect_pre fail retained "existing volume, failed snapshot" 'echo rdv2-e_pgdata' 'return 1'
  expect_pre pass retained "existing volume, snapshot taken" 'echo rdv2-e_pgdata' 'echo snapshot-format p04d'

  # Down/up assertion and source freeze.
  same_state "execution x state=succeeded effects=1" "execution x state=succeeded effects=0" && { echo "self-test FAIL: changed state after down/up passed"; exit 1; }
  same_state "" "" && { echo "self-test FAIL: an unrecorded state passed"; exit 1; }
  same_state "execution x state=succeeded effects=1" "execution x state=succeeded effects=1" || { echo "self-test FAIL: equal state failed"; exit 1; }
  FREEZE="changed"
  ( step after-change true ) >/dev/null; [[ $? == 98 ]] || { echo "self-test FAIL: a changed source did not end the attempt"; exit 1; }
  echo "self-test OK: step exit codes are recorded and fail the verdict; the upgrade filter passes only documented additions (21 cases); a failed volume query is never a fresh start, and absent, unknown and failed snapshots differ; down/up state and the source freeze are asserted"
  exit 0
fi

if [[ -n "$(git status --porcelain --untracked-files=all -- . ':(exclude)artifacts')" ]]; then
  echo "refusing to start: uncommitted source changes (the evidence must name one commit; artifacts/ is excluded)"
  exit 97
fi
mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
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

frozen || { printf '%s\t%s\t%s\t%s\n' verdict "source-freeze check" 98 0 >>"$OUT/commands.tsv"; echo "ABORT: this script or the source changed during the run"; exit 98; }
echo "done: $OUT (see commands.tsv)"
verdict
