#!/usr/bin/env bash
# Reproducible RDV2-WS-P03 acceptance procedure for one local environment:
# storage/ownership snapshot before and after `make up` + seed (retained
# upgrade or fresh start), seed idempotency, MCP discovery metadata through
# TLS, smoke, entry header policy, the real MCP client journey and negative
# matrix (with the identity outage), integration and browser regressions,
# fixture restoration, and a redaction scan of this run's outputs.
#
#   ops/evidence/p03-evidence.sh <env-id> [--self-test]
#
# Output: ${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P03}/<env-id>/
# RDV2_P03_BASELINE_SNAPSHOT=<file> additionally compares the result with a
# snapshot taken on the P02 baseline (only MCP client lines may differ).
#
# Non-destructive: it stops/restarts services of the selected environment
# only and never deletes volumes. Tokens, passwords and contact emails are
# never written; the redaction step fails the run if one appears.
set -uo pipefail

ENV_ID="${1:?usage: p03-evidence.sh <env-id> [--self-test]}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
export ENV="$ENV_ID"
OUT="${RDV2_EVIDENCE_ROOT:-artifacts/evidence/v0.1.0/RDV2-WS-P03}/$ENV_ID"
PRIV="artifacts/private"
CA="$PRIV/ca/rootCA.pem"
ENTRY="https://localhost:8443"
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

if [[ "${2:-}" == "--self-test" ]]; then
  # Failure propagation through step/tee/strip and the final verdict.
  OUT="$SCRATCH/self-test"; mkdir -p "$OUT"
  printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
  step ok true >/dev/null
  step fails bash -c 'echo visible; exit 7' >/dev/null && { echo "self-test FAIL: step hid exit 7"; exit 1; }
  grep -qP '^fails\tbash -c echo visible; exit 7\t7\t' "$OUT/commands.tsv" || { echo "self-test FAIL: exit code not recorded"; exit 1; }
  verdict >/dev/null && { echo "self-test FAIL: verdict passed with a failed step"; exit 1; }
  echo "self-test OK: step exit codes are recorded and fail the verdict"
  exit 0
fi

mkdir -p "$OUT"
printf 'step\tcommand\texit_code\tduration_s\n' >"$OUT/commands.tsv"
dc() { ./ops/rdv2.sh compose "$@"; }

# probe <want-status> <path> [curl args]: one public request through the
# trusted entry; prints status, selected headers and the body.
probe() {
  local want="$1" path="$2" status; shift 2
  status="$(curl -sS --cacert "$CA" --noproxy localhost --max-time 10 -D "$SCRATCH/h" -o "$SCRATCH/b" \
    -w '%{http_code}' "$@" "$ENTRY$path")" || { echo "FAIL: transport error for $path"; return 1; }
  printf '%s -> %s | %s | %s\n' "$path" "$status" \
    "$(grep -iE '^(content-type|cache-control|www-authenticate):' "$SCRATCH/h" | tr -d '\r' | tr '\n' ';')" \
    "$(head -c 600 "$SCRATCH/b" | tr -d '\n')"
  [[ "$status" == "$want" ]] || { echo "FAIL: $path expected $want, got $status"; return 1; }
}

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
  local bad=0 out
  for i in 1 2; do
    out="$(make seed SEED_FOREIGN=1 2>&1 | grep -vE '^ ?Container|Pulling|Pulled')" || { echo "$out"; return 1; }
    echo "--- seed run $i"; echo "$out"
  done
  grep -q 'database: 0 rows created' <<<"$out" || { echo "FAIL: second seed created rows"; bad=1; }
  grep -qE 'keycloak: created' <<<"$out" && { echo "FAIL: second seed created Keycloak objects"; bad=1; }
  grep -q "MCP client rdv2-mcp-cli-$ENV_ID in rdv2-$ENV_ID verified" <<<"$out" || { echo "FAIL: MCP client read-back missing"; bad=1; }
  return "$bad"
}

# compare_snapshots <before> <after> <label>: only MCP client lines may be new.
compare_snapshots() {
  local before="$1" after="$2" label="$3" extra
  [[ -s "$before" ]] || { echo "$label: no earlier snapshot (fresh start); after-state recorded"; return 0; }
  diff "$before" "$after" | tee "$SCRATCH/diff" | sed 's/^/  /'
  extra="$(grep -E '^[<>]' "$SCRATCH/diff" | grep -v '^> kc client\(-scopes\)\? rdv2-[a-z0-9-]* rdv2-mcp-cli-' || true)"
  if [[ -n "$extra" ]]; then echo "FAIL $label: unexpected storage/identity change"; return 1; fi
  echo "PASS $label: data hashes, owners, migrations, ownership record, users, browser clients, realm default scopes and volumes unchanged; only MCP client lines added (if any)"
}
post_snapshot() {
  ops/evidence/p03-snapshot.sh "$ENV_ID" >"$OUT/snapshot-after-up.txt" || return 1
  local bad=0
  compare_snapshots "$OUT/snapshot-before.txt" "$OUT/snapshot-after-up.txt" "before/after make up+seed" || bad=1
  if [[ -n "${RDV2_P03_BASELINE_SNAPSHOT:-}" ]]; then
    cp "$RDV2_P03_BASELINE_SNAPSHOT" "$OUT/snapshot-p02-baseline.txt"
    compare_snapshots "$OUT/snapshot-p02-baseline.txt" "$OUT/snapshot-after-up.txt" "P02 baseline/P03" || bad=1
  fi
  return "$bad"
}

metadata() {
  local realm="rdv2-$ENV_ID" bad=0 i
  for i in $(seq 1 30); do # the alias needs the API's first trusted fetch through the entry
    curl -sf --cacert "$CA" --noproxy localhost -o /dev/null "$ENTRY/.well-known/oauth-authorization-server/auth/realms/$realm" && break
    sleep 2
  done
  probe 200 /.well-known/oauth-protected-resource/mcp || bad=1
  jq -e --arg e "$ENTRY" --arg r "$realm" '.resource == ($e + "/mcp") and .authorization_servers == [($e + "/auth/realms/" + $r)] and .scopes_supported == ["contacts:read"] and .bearer_methods_supported == ["header"]' "$SCRATCH/b" >/dev/null || { echo "FAIL PRM"; bad=1; }
  probe 200 "/.well-known/oauth-authorization-server/auth/realms/$realm" >/dev/null || bad=1
  jq -c '{issuer, authorization_endpoint, token_endpoint, jwks_uri, code_challenge_methods_supported, authorization_response_iss_parameter_supported}' "$SCRATCH/b" | tee "$SCRATCH/alias"
  probe 200 "/auth/realms/$realm/.well-known/openid-configuration" >/dev/null || bad=1
  jq -c '{issuer, authorization_endpoint, token_endpoint, jwks_uri, code_challenge_methods_supported, authorization_response_iss_parameter_supported}' "$SCRATCH/b" >"$SCRATCH/native"
  cmp -s "$SCRATCH/alias" "$SCRATCH/native" && echo "PASS alias == native OIDC metadata on the compared fields" || { echo "FAIL alias/native differ"; bad=1; }
  probe 401 /mcp -X POST -H 'Content-Type: application/json' -d '{}' || bad=1
  grep -qi "^www-authenticate: Bearer resource_metadata=\"$ENTRY/.well-known/oauth-protected-resource/mcp\", scope=\"contacts:read\"" "$SCRATCH/h" || { echo "FAIL challenge"; bad=1; }
  for p in /mcp/ /.well-known/unknown "/.well-known/openid-configuration/auth/realms/$realm" /.well-known/oauth-authorization-server/auth/realms/master; do
    probe 404 "$p" || bad=1
    grep -qi '^content-type: application/problem+json' "$SCRATCH/h" || { echo "FAIL $p not problem+json"; bad=1; }
  done
  return "$bad"
}

mcp_suite() {
  local dir; dir="$(cd "$OUT" && pwd)/mcp"
  mkdir -p "$dir"
  RDV2_MCP_OUT="$dir" RDV2_MCP_OUTAGE=1 make test-mcp
}

restored() {
  ops/evidence/p03-snapshot.sh "$ENV_ID" >"$OUT/snapshot-after-tests.txt" || return 1
  if diff <(grep -E '^(app|owner|migrations|ownership|kc) ' "$OUT/snapshot-after-up.txt") \
          <(grep -E '^(app|owner|migrations|ownership|kc) ' "$OUT/snapshot-after-tests.txt"); then
    echo "PASS fixtures restored: data hashes and identity registrations identical to the post-seed state"
  else
    echo "FAIL fixture restoration"; return 1
  fi
}

# Redaction of this run's outputs (service logs since the run started, the
# collector export written during the run, and the evidence files).
RUN_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
OTEL_OFFSET=$( [[ -f "$OTEL_FILE" ]] && stat -c %s "$OTEL_FILE" || echo 0)
redaction() {
  local bad=0 src n
  for svc in api entry keycloak web; do dc logs --no-color --since "$RUN_START" "$svc" >"$SCRATCH/$svc.log" 2>&1; done
  tail -c +"$((OTEL_OFFSET + 1))" "$OTEL_FILE" >"$SCRATCH/collector-run.jsonl"
  cat "$PRIV/environments/$ENV_ID/identity-fixtures/"* "$PRIV/environments/$ENV_ID/secrets/"* >"$SCRATCH/secrets"
  printf '%s\n' '@tenant-a.rdv2.test' '@tenant-b.rdv2.test' 'code_verifier=' 'client_secret=' 'access_token=' >"$SCRATCH/literals"
  for src in "$SCRATCH"/{api,entry,keycloak,web}.log "$SCRATCH/collector-run.jsonl" "$OUT"/*.log "$OUT"/*.txt "$OUT"/mcp/*; do
    [[ -f "$src" ]] || continue
    n=$(( $(grep -cE 'eyJ[A-Za-z0-9_-]{10,}\.eyJ|Bearer [A-Za-z0-9._-]{20,}' "$src") + $(grep -cFf "$SCRATCH/secrets" "$src") + $(grep -cFf "$SCRATCH/literals" "$src") ))
    printf '%-60s sensitive-marker lines: %s\n' "${src#"$SCRATCH/"}" "$n"
    ((n == 0)) || bad=1
  done
  echo "--- identity attribute keys in this run's spans (subject/tenant/email never labels)"
  n=$(jq -r '.. | objects | select(has("key")) | .key' "$SCRATCH/collector-run.jsonl" | grep -ciE 'subject|tenant|email|user\.(id|name)|enduser' || true)
  echo "identity-bearing attribute keys: $n"
  ((n == 0)) || bad=1
  return "$bad"
}

step 00-identity bash -c "git rev-parse HEAD; git status --porcelain | wc -l | sed 's/^/dirty files: /'; cat $PRIV/build/build.env"
step 01-snapshot-before pre_snapshot
step 02-up make up
step 03-seed-idempotency seed_twice
step 04-upgrade-comparison post_snapshot
step 05-mcp-metadata metadata
step 06-status make status
step 07-smoke make smoke
step 08-entry-headers make test-entry
step 09-mcp-client-and-matrix mcp_suite
step 10-integration make test-integration
step 11-e2e make test-e2e
step 12-fixtures-restored restored
step 13-redaction redaction
cp "$OUT/mcp/milestones.txt" "$OUT/mcp-milestones.txt" 2>/dev/null || true

echo "done: $OUT (see commands.tsv)"
verdict
