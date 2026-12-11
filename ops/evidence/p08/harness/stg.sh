#!/usr/bin/env bash
# WSLAB-P08 checks of one active staging (or preview) environment.
#
#   ops/evidence/p08/harness/stg.sh <env id> <check>...
#
# Checks: P08-C05 (materialized by the engine), P08-C07 (public HTTPS host,
# issuer, metadata, JWKS, MCP challenge), P08-C08 (admin and private paths,
# unreleased host refused), P08-C10 (own secrets only; no network path to
# main), P08-C18 (browser journeys), P08-C22 (durable workflow cases: they
# delete the worker pod and restart the engine of this environment),
# P08-C31 (KEDA 0 -> 1 -> 0 from the approved follow-up journey).
# P08_RELEASE / P08_DESCRIPTOR default to the environment's bound release.
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/stg.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"

eid=${1:-}
shift || true
[[ $eid =~ ^(stg-[0-9a-f]{12}|pv-[a-z0-9-]+)$ && $# -gt 0 ]] || { echo "usage: stg.sh <stg-id|pv-id> P08-Cnn..." >&2; exit 2; }
ns=wslab-$eid host=https://$eid.$H_DOMAIN realm=wslab-$eid
state=$(env_state "$eid") || { echo "$eid is not in the ledger $LEDGER" >&2; exit 2; }
[[ $(jqr -r .phase <<<"$state") == active ]] || { echo "$eid is not active" >&2; exit 2; }
bind_release "$eid"
p08_begin "env-$eid" "$eid" "$@"

c05() {
  local f=$OUT/c05-materialized.txt app adm secrets fixtures
  a_begin "$f"
  app=$(kc -n argocd get application "wslab-$eid" -o jsonpath='{.status.sync.status} {.status.sync.revision} {.status.health.status}')
  adm=$(gc storage cat "gs://$H_BUCKET/control/admission-ledger.json" | jqr -c --arg eid "$eid" '[.reservations[] | select(.envId == $eid)]')
  secrets=$(gc secrets list --project="$H_PROJECT" --filter="labels.wslab-environment=$eid" --format='value(name.basename())' | sort)
  fixtures=$(ls "$WSLAB_PRIVATE/environments/$eid/identity-fixtures" 2>/dev/null | sort | tr '\n' ' ')
  {
    echo "# ledger record"
    jqr '{id, kind, phase, incarnation, generation, revision, release, realization, ttl, grace, expiresAt,
      history: [.history[] | {eventId, type, action, reason, at}]}' <<<"$state"
    echo "# admission reservation: $adm"
    echo "# application wslab-$eid: $app"
    echo "# secrets (names only):"
    echo "$secrets"
    echo "# identity fixtures (names only): $fixtures"
    echo "# workloads"
    kc -n "$ns" get deploy,statefulset,job -o wide
    echo "# external secrets"
    kc -n "$ns" get externalsecrets
  } >>"$f" 2>&1
  a "ledger: active, created by an accepted event" jq -e '.phase == "active" and ([.history[] | select(.action == "create")] | length) >= 1' <<<"$state"
  a "admission: one active reservation of this incarnation" jq -e --argjson inc "$(jqr .incarnation <<<"$state")" \
    'length == 1 and .[0].state == "active" and .[0].incarnation == $inc' <<<"$adm"
  a "argo: Synced and Healthy at the desired-state commit" eq "$app" "Synced $P08_GITOPS Healthy"
  a "secret manager: the environment's 11 secrets" eq "$(wc -l <<<"$secrets" | tr -d ' ')" 11
  a "identity fixtures seeded" has "$fixtures" tenant-a-operator
  a "readiness over the public host" eq "$(curl_s -o /dev/null -w '%{http_code} %{ssl_verify_result}' "$host/health/ready")" "200 0"
  a_end
}

c07() {
  local f=$OUT/c07-public.txt ver oidc alias prm jwks chal iss="$host/auth/realms/$realm"
  a_begin "$f"
  ver=$(curl_s "$host/version")
  oidc=$(curl_s "$iss/.well-known/openid-configuration")
  alias=$(curl_s "$host/.well-known/oauth-authorization-server/auth/realms/$realm")
  prm=$(curl_s "$host/.well-known/oauth-protected-resource/mcp")
  jwks=$(curl_s "$(jqr -r .jwks_uri <<<"$oidc")")
  chal=$(curl_s -o /dev/null -D - -X POST -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    --data '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}' "$host/mcp" | tr -d '\r' | grep -iE '^(HTTP/|www-authenticate:)')
  {
    echo "# $host/version"
    echo "$ver"
    echo "# issuer, endpoints and the RFC 8414 alias"
    jqr '{issuer, authorization_endpoint, token_endpoint, jwks_uri}' <<<"$oidc"
    jqr '{issuer}' <<<"$alias"
    echo "# protected resource metadata"
    echo "$prm"
    echo "# JWKS (public keys: kid, kty, alg, use)"
    jqr '[.keys[] | {kid, kty, alg, use}]' <<<"$jwks"
    echo "# unauthenticated MCP initialize"
    echo "$chal"
  } >>"$f" 2>&1
  a "TLS verified and ready" eq "$(curl_s -o /dev/null -w '%{http_code} %{ssl_verify_result}' "$host/health/ready")" "200 0"
  a "version: this environment on gke with its release" jq -e --arg eid "$eid" --arg rel "$P08_RELEASE" \
    '.environmentId == $eid and .runtimeTarget == "gke" and .releaseId == $rel and .sourceState == "clean"' <<<"$ver"
  a "issuer is the environment's own realm on its host" jq -e --arg iss "$iss" '.issuer == $iss and (.jwks_uri | startswith($iss))' <<<"$oidc"
  a "RFC 8414 alias names the same issuer" jq -e --arg iss "$iss" '.issuer == $iss' <<<"$alias"
  a "protected resource is this host's /mcp, served by this issuer" jq -e --arg r "$host/mcp" --arg iss "$iss" \
    '.resource == $r and (.authorization_servers | index($iss))' <<<"$prm"
  a "JWKS publishes only public keys" jq -e '(.keys | length) > 0 and all(.keys[]; .kid and (has("d") | not))' <<<"$jwks"
  a "MCP without a token: 401 with the resource metadata challenge" has "$chal" "resource_metadata=\"$host/.well-known/oauth-protected-resource/mcp\""
  a "MCP without a token: status 401" has "$(head -1 <<<"$chal")" " 401"
  a_end
}

c08() {
  local f=$OUT/c08-refusals.txt p code
  a_begin "$f"
  for p in /auth/admin/ /auth/admin/master/console/ /auth/realms/master/.well-known/openid-configuration; do
    code=$(curl_s -o /dev/null -w '%{http_code}' "$host$p")
    echo "$host$p -> $code" >>"$f"
    a "$p is not served by Keycloak on the application host ($code)" eq "$code" 404
  done
  code=$(curl_s -o /dev/null -w '%{http_code}' "https://pv-unreleased-0000000000.$H_DOMAIN/health/ready")
  echo "unreleased host -> $code" >>"$f"
  a "an unreleased host has no route ($code)" eq "$code" 404
  a_end
}

c10() {
  local f=$OUT/c10-isolation.txt owner member s pol bad=0 rc
  owner=$(jqr -r '.ownerToken | ascii_downcase' <<<"$state")
  member="principal://iam.googleapis.com/projects/$H_NUMBER/locations/global/workloadIdentityPools/$H_PROJECT.svc.id.goog/subject/ns/$ns/sa/wslab-secrets"
  a_begin "$f"
  for s in $(gc secrets list --project="$H_PROJECT" --filter="labels.wslab-environment=$eid" --format='value(name.basename())'); do
    pol=$(gc secrets get-iam-policy "$s" --project="$H_PROJECT" --format=json)
    a "$s: owner label of this incarnation" eq "$(gc secrets describe "$s" --project="$H_PROJECT" --format='value(labels.wslab-owner)')" "$owner"
    a "$s: the namespace's secret identity is the only member" jq -e --arg m "$member" '[.bindings[]?.members[]?] == [$m]' <<<"$pol"
  done
  for s in $(gc secrets list --project="$H_PROJECT" --filter='name~wslab-main- OR name~wslab-platform-' --format='value(name.basename())'); do
    gc secrets get-iam-policy "$s" --project="$H_PROJECT" --format=json | grep -q "/ns/$ns/" && { echo "grant of $ns on $s" >>"$f"; bad=1; }
  done
  a "no main or platform secret grants this namespace" eq "$bad" 0
  echo "# network policies of $ns" >>"$f"
  kc -n "$ns" get networkpolicy >>"$f" 2>&1
  a "default deny in the namespace" kc -n "$ns" get networkpolicy default-deny
  echo "# from $ns/wslab-postgres-0 (control: its own loopback)" >>"$f"
  "$K" -n "$ns" exec wslab-postgres-0 -c postgres -- pg_isready -h 127.0.0.1 -t 5 >>"$f" 2>&1
  a "control: the probe works inside the pod" eq "$?" 0
  for s in wslab-postgres.wslab-main.svc.cluster.local main-workflow-postgres.wslab-main.svc.cluster.local; do
    "$K" -n "$ns" exec wslab-postgres-0 -c postgres -- pg_isready -h "$s" -t 5 >>"$f" 2>&1
    rc=$?
    a "no route to main's $s (pg_isready exit $rc, 2 = no response)" eq "$rc" 2
  done
  "$K" -n "$ns" exec wslab-postgres-0 -c postgres -- nc -z -w 5 main-workflow.wslab-main.svc.cluster.local 7233 >>"$f" 2>&1
  rc=$?
  a "no route to main's engine frontend (nc exit $rc)" ne "$rc" 0
  echo "# engine address of this environment's worker and dispatcher" >>"$f"
  for s in wslab-worker wslab-dispatcher; do
    kc -n "$ns" get deploy "$s" -o json | jqr -c '[.spec.template.spec.containers[0].env[]? | select(.name | test("TEMPORAL")) | {name, value}]' >>"$f"
  done
  a "the worker uses its own engine" hasnt "$(kc -n "$ns" get deploy wslab-worker -o json)" "wslab-main"
  a_end
}

c18() { journey c18-e2e e2e; }
c22() { journey c22-workflows workflows; }

# journey <name> <suite>: runs remote-journeys.sh and copies its newest
# result (sanitized log and run.txt) next to the step log, with the pass and
# fail lines; passes when the suite passed with no failed test.
journey() {
  local d rc
  step "$1" bash "$WSLAB_ROOT/ops/gcp/remote-journeys.sh" "$eid" "$2"
  rc=$?
  d=$(ls -d "$WSLAB_PRIVATE/journeys/$eid/"*-"$2" | sort | tail -1)
  cp "$d/run.txt" "$OUT/$1-journey-run.txt" && cp "$d/$2.log" "$OUT/$1-journey.log"
  grep -E '^ +[0-9]+ (passed|failed|flaky|skipped)|^(--- (PASS|FAIL)|PASS$|FAIL$|ok )' "$OUT/$1-journey.log" >"$OUT/$1-summary.txt"
  [[ $rc == 0 && -s $OUT/$1-summary.txt ]] && ! grep -qE ' failed|^--- FAIL|^FAIL' "$OUT/$1-summary.txt"
}

c31() {
  local f=$OUT/c31-keda.tsv sum=$OUT/c31-keda.txt w end peak saw_out
  a_begin "$sum"
  {
    echo "# ScaledObject, TriggerAuthentication and the scaler's grants"
    kc -n "$ns" get scaledobject wslab-dispatcher -o json | jqr '{spec: .spec | {minReplicaCount, maxReplicaCount, pollingInterval, cooldownPeriod,
      triggers: [.triggers[] | {type, metadata: (.metadata | {host, dbName, query, userName, activationTargetQueryValue, targetQueryValue}), authenticationRef}]},
      conditions: [.status.conditions[]? | {type, status, reason}]}'
    kc -n "$ns" get triggerauthentication -o json | jqr '[.items[] | {name: .metadata.name, secretTargetRef: [.spec.secretTargetRef[]? | {parameter, name, key}]}]'
    echo "# scaler grants: table level, then column level (database/provisioning/keda-scaler.sql)"
    psql_in "$ns" wslab-postgres-0 wslab_app "SELECT 'table ' || table_schema || '.' || table_name || ' ' || string_agg(privilege_type, ',' ORDER BY privilege_type)
      FROM information_schema.role_table_grants WHERE grantee = 'wslab_keda_scaler' GROUP BY table_schema, table_name"
    psql_in "$ns" wslab-postgres-0 wslab_app "SELECT 'column ' || table_schema || '.' || table_name || '.' || column_name || ' ' || privilege_type
      FROM information_schema.column_privileges WHERE grantee = 'wslab_keda_scaler' ORDER BY 1"
    echo "# horizontal pod autoscalers"
    kc -n "$ns" get hpa
  } >>"$sum" 2>&1
  a "the scaler reads only its environment's outbox" kc -n "$ns" get scaledobject wslab-dispatcher -o json
  a "query counts pending and inflight of this environment only" has "$(kc -n "$ns" get scaledobject wslab-dispatcher -o jsonpath='{.spec.triggers[0].metadata.query}')" \
    "environment_id = '$eid' AND status IN ('pending', 'inflight')"
  a "the scaler connects to this namespace's database" eq "$(kc -n "$ns" get scaledobject wslab-dispatcher -o jsonpath='{.spec.triggers[0].metadata.host}')" \
    "wslab-postgres.$ns.svc.cluster.local"
  # The scaler's grant is column level (keda-scaler.sql), which
  # role_table_grants does not list: no table-level privilege at all, and
  # exactly SELECT on the two backlog columns of integration.outbox.
  a "the scaler principal holds no table-level privilege" eq \
    "$(psql_in "$ns" wslab-postgres-0 wslab_app "SELECT count(*) FROM information_schema.role_table_grants WHERE grantee = 'wslab_keda_scaler'")" 0
  a "the scaler principal holds SELECT on integration.outbox (environment_id, status) only" eq \
    "$(psql_in "$ns" wslab-postgres-0 wslab_app "SELECT string_agg(table_schema || '.' || table_name || '.' || column_name || ':' || privilege_type, ','
      ORDER BY table_schema, table_name, column_name, privilege_type) FROM information_schema.column_privileges WHERE grantee = 'wslab_keda_scaler'")" \
    "integration.outbox.environment_id:SELECT,integration.outbox.status:SELECT"
  a "one HPA (KEDA's) for the dispatcher" eq "$(kc -n "$ns" get hpa -o name | wc -l | tr -d ' ')" 1
  a "start: dispatcher at zero replicas" eq "$(kc -n "$ns" get deploy wslab-dispatcher -o jsonpath='{.spec.replicas}/{.status.replicas}')" "0/"
  printf 'utc\tspec_replicas\tready_pods\tso_active\tpending\tinflight\tdelivered\tdead\n' >"$f"
  (
    while :; do
      printf '%s\t%s\t%s\t%s\t%s\n' "$(p08_utc)" "$(kc -n "$ns" get deploy wslab-dispatcher -o jsonpath='{.spec.replicas}')" \
        "$(kc -n "$ns" get pods -l app.kubernetes.io/name=wslab-dispatcher --no-headers 2>/dev/null | grep -c ' Running ')" \
        "$(kc -n "$ns" get scaledobject wslab-dispatcher -o jsonpath='{.status.conditions[?(@.type=="Active")].status}')" \
        "$(psql_in "$ns" wslab-postgres-0 wslab_app "SELECT count(*) FILTER (WHERE status = 'pending') || E'\t' || count(*) FILTER (WHERE status = 'inflight')
          || E'\t' || count(*) FILTER (WHERE status = 'delivered') || E'\t' || count(*) FILTER (WHERE status = 'dead') FROM integration.outbox")" >>"$f"
      sleep 3
    done
  ) &
  w=$!
  step c31-journey bash "$WSLAB_ROOT/ops/gcp/remote-journeys.sh" "$eid" e2e --grep 'request, immutable proposal, human approval and one follow-up'
  a "the approved follow-up journey passed (a real authenticated command)" eq "$?" 0
  end=$(($(date +%s) + 900))
  until [[ $(kc -n "$ns" get deploy wslab-dispatcher -o jsonpath='{.spec.replicas}') == 0 ]] || (($(date +%s) > end)); do sleep 15; done
  sleep 10
  kill "$w" 2>/dev/null
  wait "$w" 2>/dev/null
  peak=$(awk -F'\t' 'NR > 1 && $2 > m {m = $2} END {print m + 0}' "$f")
  saw_out=$(awk -F'\t' 'NR > 1 && $5 + $6 > 0 {n++} END {print n + 0}' "$f")
  a "KEDA scaled the dispatcher to one replica (peak $peak)" eq "$peak" 1
  a "outstanding pending or inflight work was observed ($saw_out samples)" ge "$saw_out" 1
  a "back to zero replicas after the cooldown" eq "$(tail -1 "$f" | cut -f2)" 0
  a "nothing outstanding at the end" eq "$(tail -1 "$f" | cut -f5,6)" "$(printf '0\t0')"
  a "no dead command" eq "$(tail -1 "$f" | cut -f8)" 0
  kc -n "$ns" get events --field-selector involvedObject.name=wslab-dispatcher --sort-by=.lastTimestamp >>"$sum" 2>&1
  a_end
}

for c in "$@"; do
  case $c in
    P08-C05) check P08-C05 cloud c05-materialized.txt "engine-materialized staging: admitted, secrets, render, synced, seeded, ready" c05 ;;
    P08-C07) check P08-C07 public c07-public.txt "public host, issuer, RFC 8414 alias, protected resource, JWKS, MCP challenge" c07 ;;
    P08-C08) check P08-C08 public c08-refusals.txt "admin and master paths and an unreleased host refused" c08 ;;
    P08-C10) check P08-C10 cloud c10-isolation.txt "own secrets only; no network path to main's databases or engine" c10 ;;
    P08-C18) check P08-C18 public c18-e2e-summary.txt "browser journeys over the public host" c18 ;;
    P08-C22) check P08-C22 public c22-workflows-summary.txt "durable workflow cases with worker and engine restarts" c22 ;;
    P08-C31) check P08-C31 cloud c31-keda.tsv "KEDA 0-1-0 from a real authenticated command; scaler scope and grants" c31 ;;
    *) block "$c" cloud "not a check of stg.sh" ;;
  esac
done
p08_end
