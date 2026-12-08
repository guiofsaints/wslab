#!/usr/bin/env bash
# Runs the redaction step of ops/evidence/p05-evidence.sh (functions taken
# from the given procedure file) against synthetic inputs, one case at a
# time, and prints the step's exit code. Owner review of PR #10, F03.
# Service logs are what the dc stub shows; a recreated container's earlier
# output (LOST_LINE) is visible only to the corrected procedure's follower.
#   harness.sh <procedure file>
set -uo pipefail
SRC="$1"
fn() { awk -v n="$1" '$0 ~ "^"n"\\(\\) \\{" {p=1} p {print} p && /^}/ {exit}' "$SRC"; }
FUNCS=""
for f in count scan patterns capture_logs run_export export_checks redaction; do FUNCS+="$(fn "$f")"$'\n'; done
grep -q '^SERVICES=' "$SRC" && FUNCS="$(grep '^SERVICES=' "$SRC")"$'\n'"$FUNCS"
W="$(mktemp -d)"; trap 'rm -rf "$W"' EXIT
span() { printf '{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"%s"}}]},"scopeSpans":[{"spans":[{"name":"%s","attributes":[{"key":"http.route","value":{"stringValue":"v"}}]}]}]}]}\n' "$@"; }
run_case() { # run_case <label> <setup>
  local rc
  rm -rf "$W/c"; mkdir -p "$W/c/priv/environments/e/identity-fixtures" "$W/c/priv/environments/e/secrets" "$W/c/out" "$W/c/scratch"
  printf 'fixture-subject-0000000000000001\n' >"$W/c/priv/environments/e/identity-fixtures/u"
  printf 'secret-value-00000000000000000000000000000000001\n' >"$W/c/priv/environments/e/secrets/s"
  echo "step output without findings" >"$W/c/out/00-identity.log"
  { span rdv2-api "GET /before-the-run"; span rdv2-api "GET /during-the-run/ok"; span rdv2-web "GET /"; } >"$W/c/otel.jsonl"
  (
    ENV_ID=e; PRIV="$W/c/priv"; OUT="$W/c/out"; SCRATCH="$W/c/scratch"; OTEL_FILE="$W/c/otel.jsonl"; RUN_START=2026-12-07T00:00:00Z
    OTEL_OFFSET=$(( $(head -1 "$OTEL_FILE" | wc -c) + 7 ))
    dc() { echo "$5 service log line"; }
    eval "$FUNCS"
    eval "$2"
    # The corrected procedure follows the logs from step 2 to step 17's
    # down; here the followed stream is what the dc stub shows, plus
    # LOST_LINE: output of a container recreated during the run, which a
    # later `docker compose logs` (the only source of the prior procedure)
    # no longer shows.
    if grep -q '^follow_logs()' "$SRC"; then
      for svc in $SERVICES; do dc logs --no-color --since "$RUN_START" "$svc" 2>/dev/null | sed "s/^/$svc-1  | /"; done >"$SCRATCH/logs-run.log"
      [[ -n "${LOST_LINE:-}" ]] && echo "api-1  | $LOST_LINE" >>"$SCRATCH/logs-run.log"
    elif declare -F capture_logs >/dev/null; then
      capture_logs before-down >/dev/null # 4e773d5: one capture before step 17's down
    fi
    redaction
  ) >"$W/out.log" 2>&1
  rc=$?
  printf '%-62s redaction exit=%s\n' "$1" "$rc"
  [[ -n "${VERBOSE:-}" ]] && sed 's/^/    | /' "$W/out.log"
  return 0
}
run_case "clean inputs (control)" ''
run_case "secret value in the api log (positive control)" 'dc() { echo "$5 secret-value-00000000000000000000000000000000001"; }'
run_case "service logs cannot be read (docker error)" 'dc() { echo "Cannot connect to the Docker daemon" >&2; return 1; }'
run_case "service logs empty (containers recreated by down/up)" 'dc() { :; }'
run_case "secret value in the otel-collector service log" 'dc() { if [[ $5 == otel-collector ]]; then echo "secret-value-00000000000000000000000000000000001"; else echo "$5 ok"; fi; }'
run_case "secret files missing, a secret value in the api log" 'rm -f "$PRIV/environments/e/secrets/s" "$PRIV/environments/e/identity-fixtures/u"; dc() { echo "$5 secret-value-00000000000000000000000000000000001"; }'
run_case "secret value only in a container recreated during the run" 'LOST_LINE="secret-value-00000000000000000000000000000000001"'
run_case "secret value in the dropped partial record of the export" '{ span rdv2-api "GET /before-the-run"; span rdv2-api "GET /during-the-run/secret-value-00000000000000000000000000000000001"; span rdv2-web "GET /"; } >"$OTEL_FILE"'
