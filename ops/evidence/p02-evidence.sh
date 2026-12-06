#!/usr/bin/env bash
# Reproducible RDV2-WS-P02 acceptance procedure for one local environment:
# identity storage and seed (fresh or retained), discovery/JWKS through TLS,
# authentication boundary through the entry, integration and browser suites
# (real Keycloak login, foreign-environment token, outage), telemetry
# correlation and a redaction scan. Writes sanitized evidence only.
#
#   ops/evidence/p02-evidence.sh <env-id>
#
# Output: ${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P02}/<env-id>/
#
# Non-destructive: it stops/restarts services of the selected environment
# only and never deletes volumes. Tokens, passwords and contact emails are
# never written; the final guard fails the run if one appears anywhere it
# scanned, reporting only counts.
set -uo pipefail

ENV_ID="${1:?usage: p02-evidence.sh <env-id>}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P02}/$ENV_ID"
PRIV="artifacts/private"
CA="$PRIV/ca/rootCA.pem"
ENTRY="https://localhost:8443"
OTEL_FILE="$PRIV/environments/$ENV_ID/otel/traces.jsonl"
SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT
mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"

strip() { sed -E 's/\x1b\[[0-9;]*m//g'; }
now() { TZ=America/Sao_Paulo date '+%Y-%m-%dT%H:%M:%S%z'; }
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
dc() { ./ops/rdv2.sh compose "$@"; }
rand_hex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }

# probe <want-status> <path> [curl args]: one request through the trusted
# entry; prints status, selected headers and the body (public responses only).
probe() {
  local want="$1" path="$2" status; shift 2
  status="$(curl -sS --cacert "$CA" --noproxy localhost --max-time 10 -D "$SCRATCH/h" -o "$SCRATCH/b" \
    -w '%{http_code}' "$@" "$ENTRY$path")" || { echo "FAIL: transport error for $path"; return 1; }
  printf '%s -> %s | %s | %s\n' "$path" "$status" \
    "$(grep -iE '^(content-type|cache-control|www-authenticate|strict-transport-security|x-content-type-options):' "$SCRATCH/h" | tr -d '\r' | tr '\n' ';')" \
    "$(head -c 400 "$SCRATCH/b" | tr -d '\n')"
  [[ "$status" == "$want" ]] || { echo "FAIL: $path expected $want, got $status"; return 1; }
}
body_ok() { jq -e "$1" "$SCRATCH/b" >/dev/null || { echo "FAIL: body does not satisfy $1"; return 1; }; }
header_ok() { grep -qiE "$1" "$SCRATCH/h" || { echo "FAIL: header $1 missing"; return 1; }; }

# ---------------------------------------------------------------- scenarios

discovery() {
  local realm="rdv2-$ENV_ID" bad=0
  probe 200 "/auth/realms/$realm/.well-known/openid-configuration" || bad=1
  jq -c '{issuer, authorization_endpoint, token_endpoint, jwks_uri, end_session_endpoint, code_challenge_methods_supported}' "$SCRATCH/b"
  body_ok ".issuer == \"$ENTRY/auth/realms/$realm\" and (.jwks_uri | startswith(\"$ENTRY/auth/realms/$realm/\"))" || bad=1
  header_ok '^strict-transport-security:' || bad=1
  probe 200 "/auth/realms/$realm/protocol/openid-connect/certs" >/dev/null || bad=1
  jq -c '[.keys[] | {kid, kty, alg, use}]' "$SCRATCH/b"
  body_ok '[.keys[] | select(.use == "sig" and .alg == "RS256")] | length >= 1' || bad=1
  return "$bad"
}

auth_config() {
  local bad=0 cfg
  probe 200 /api/v1/auth/config || bad=1
  header_ok '^cache-control: no-store' || bad=1
  body_ok "keys == [\"apiAudience\",\"clientId\",\"environmentId\",\"issuer\",\"realm\",\"serverUrl\"] and .environmentId == \"$ENV_ID\" and .realm == \"rdv2-$ENV_ID\" and .clientId == \"rdv2-web-$ENV_ID\" and .apiAudience == \"rdv2-api-$ENV_ID\"" || bad=1
  cfg="$(cat "$SCRATCH/b")"
  probe 200 /version >/dev/null || bad=1
  jq -e --argjson c "$cfg" '.environmentId == $c.environmentId and .contractVersion == "0.2.0"' "$SCRATCH/b" >/dev/null &&
    echo "PASS /api/v1/auth/config agrees with /version (environment, contract 0.2.0)" || { echo "FAIL: config/version disagreement"; bad=1; }
  return "$bad"
}

boundary() {
  local bad=0 c="c0a00001-0000-4000-8000-000000000001"
  probe 401 /api/v1/me || bad=1
  header_ok "^www-authenticate: Bearer realm=\"rdv2-$ENV_ID\"" || bad=1
  probe 401 "/api/v1/contacts/$c" -H 'Authorization: Bearer not.a.jwt' || bad=1
  header_ok 'error="invalid_token"' || bad=1
  header_ok '^cache-control: no-store' || bad=1
  probe 401 "/api/v1/contacts/$c?access_token=x" || bad=1
  echo "--- Keycloak administration and self-service are not published"
  for p in /auth/admin/ /auth/realms/master/.well-known/openid-configuration "/auth/realms/rdv2-$ENV_ID/account" /auth/ /auth; do
    probe 404 "$p" || bad=1
  done
  return "$bad"
}

seed_twice() {
  local bad=0 out
  for i in 1 2; do
    out="$(make seed SEED_FOREIGN=1 2>&1 | grep -vE '^ ?Container|Pulling|Pulled')" || { echo "$out"; return 1; }
    echo "--- seed run $i"; echo "$out"
  done
  grep -q 'database: 0 rows created' <<<"$out" || { echo "FAIL: second seed created rows"; bad=1; }
  grep -q 'created user' <<<"$out" && { echo "FAIL: second seed created users"; bad=1; }
  return "$bad"
}

restart_persistence() {
  local bad=0 out
  dc restart keycloak api || return 1
  dc up -d --wait --wait-timeout 180 keycloak api entry || return 1
  out="$(make seed 2>&1 | grep -vE '^ ?Container')" || { echo "$out"; return 1; }
  echo "$out"
  grep -q 'database: 0 rows created, 8 existing rows verified' <<<"$out" || { echo "FAIL: fixtures not retained"; bad=1; }
  grep -qE 'created (realm|user|client)' <<<"$out" && { echo "FAIL: identity objects recreated"; bad=1; }
  dc exec -T postgres psql -U postgres -d rdv2_app -Atc \
    "select environment_id, created_by_event, initialized_by_release, created_at from rdv2_foundation.environment_ownership; select version_id from goose_db_version where version_id > 0 order by id;"
  return "$bad"
}

TRACE_ALLOWED="$(rand_hex 16)"
TRACE_DENIED="$(rand_hex 16)"
e2e() {
  env RDV2_E2E_TRACE_ALLOWED="$TRACE_ALLOWED" RDV2_E2E_TRACE_DENIED="$TRACE_DENIED" RDV2_E2E_OUTAGE=1 \
    RDV2_E2E_SCREENSHOT="$ROOT/$OUT/ui-status.png" make test-e2e
}

trace_summary() {
  jq -c --arg t "$1" '.resourceSpans[] | . as $rs
    | [.scopeSpans[].spans[] | select(.traceId == $t)] as $sp | select($sp | length > 0)
    | { resource: ($rs.resource.attributes | map({(.key): .value.stringValue}) | add
          | {"service.name", "rdv2.environment.id", "rdv2.release.id", "deployment.environment.name"}),
        spans: ($sp | map({name, kind, attributes: (.attributes | map(select(.key | test("^(http\\.route|http\\.response\\.status_code|rdv2\\.|db\\.)"))
          | {(.key): (.value.stringValue // .value.intValue)}) | add)})) }' "$OTEL_FILE"
}
telemetry() {
  local bad=0 release
  release="$(sed -n 's/^RDV2_RELEASE_ID=//p' "$PRIV/build/build.env")"
  sleep 7
  for pair in "allowed:$TRACE_ALLOWED:200" "not_found:$TRACE_DENIED:404"; do
    IFS=: read -r outcome tid status <<<"$pair"
    echo "--- trace $tid (expected outcome $outcome)"
    trace_summary "$tid" | tee "$SCRATCH/t"
    jq -e -s --arg o "$outcome" --arg s "$status" --arg e "$ENV_ID" --arg r "$release" '
      .[0].resource["rdv2.environment.id"] == $e and .[0].resource["rdv2.release.id"] == $r
      and any(.[0].spans[]; .name == "customer_service.GetContact" and .attributes["rdv2.authz.outcome"] == $o)
      and any(.[0].spans[]; .attributes["http.route"] == "/api/v1/contacts/{contactId}" and (.attributes["http.response.status_code"] | tostring) == $s
              and .attributes["rdv2.auth.outcome"] == "authenticated")' "$SCRATCH/t" >/dev/null &&
      echo "PASS $outcome read correlated (environment $ENV_ID, release $release)" || { echo "FAIL $outcome trace"; bad=1; }
  done
  return "$bad"
}

# Redaction: known sensitive markers must not appear in any scanned source.
redaction() {
  local bad=0 src n
  dc logs --no-color api >"$SCRATCH/api.log" 2>&1
  dc logs --no-color entry >"$SCRATCH/entry.log" 2>&1
  dc logs --no-color keycloak >"$SCRATCH/keycloak.log" 2>&1
  dc logs --no-color web >"$SCRATCH/web.log" 2>&1
  # Literal markers: fixture passwords and deployment secrets (values read
  # here, never printed), synthetic contact emails, protocol secrets.
  cat "$PRIV/environments/$ENV_ID/identity-fixtures/"* "$PRIV/environments/$ENV_ID/secrets/"* >"$SCRATCH/secrets"
  printf '%s\n' '@tenant-a.rdv2.test' '@tenant-b.rdv2.test' 'code_verifier=' 'client_secret=' >"$SCRATCH/literals"
  for src in "$SCRATCH/api.log" "$SCRATCH/entry.log" "$SCRATCH/keycloak.log" "$SCRATCH/web.log" "$OTEL_FILE" "$OUT"/*.log; do
    n=$(( $(grep -cE 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}' "$src") + $(grep -cFf "$SCRATCH/secrets" "$src") + $(grep -cFf "$SCRATCH/literals" "$src") ))
    printf '%-60s sensitive-marker lines: %s\n' "${src#"$SCRATCH/"}" "$n"
    ((n == 0)) || bad=1
  done
  echo "--- identity metric labels: span attributes never carry subject/tenant/email"
  n=$(jq -r '.. | objects | select(has("key")) | .key' "$OTEL_FILE" | grep -ciE 'subject|tenant|email|user\.(id|name)|enduser' || true)
  echo "identity-bearing attribute keys: $n"
  ((n == 0)) || bad=1
  return "$bad"
}

step 00-identity bash -c "git rev-parse HEAD; git status --porcelain | wc -l | sed 's/^/dirty files: /'; cat $PRIV/build/build.env"
step 01-up make up
step 02-seed-idempotency seed_twice
step 03-discovery-jwks discovery
step 04-auth-config auth_config
step 05-auth-boundary boundary
step 06-integration make test-integration
step 07-entry-headers make test-entry
step 08-e2e e2e
step 09-telemetry telemetry
step 10-restart-persistence restart_persistence
step 11-redaction redaction

echo "done: $OUT (see commands.tsv)"
awk -F'\t' 'NR>1 && $3!=0 {bad=1; print "non-zero: " $1} END{exit bad}' "$OUT/commands.tsv"
