#!/usr/bin/env bash
set -uo pipefail
cd /home/user/rdv2-lab
SRC=ops/evidence/p05-evidence.sh
fn() { awk -v n="$1" '$0 ~ "^"n"\\(\\) \\{" {p=1} p {print} p && /^}/ {exit}' "$SRC"; }
eval "$(fn follow_logs)"; eval "$(fn follower_done)"
export ENV=local-p05-verify
SCRATCH=$(mktemp -d); RUN_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
trap '[[ -n "${FOLLOWER:-}" ]] && kill -- -"$FOLLOWER" 2>/dev/null; rm -rf "$SCRATCH"' EXIT
follow_logs; echo "follower pid $FOLLOWER (pgid $(ps -o pgid= -p "$FOLLOWER" | tr -d ' '))"
sleep 3; ./ops/rdv2.sh compose up -d --wait --force-recreate --no-deps temporal >/dev/null 2>&1; sleep 3
kill -0 "$FOLLOWER" && echo "alive after recreating temporal"
./ops/rdv2.sh compose --profile migrate --profile tools down --remove-orphans >/dev/null 2>&1
follower_done; echo "follower_done exit=$?"
grep -cE "^temporal-[0-9]+ +[|]" "$SCRATCH/logs-run.log" | sed 's/^/temporal lines: /'
grep -E "has been recreated|exited with code" "$SCRATCH/logs-run.log" | tr -d '\033' | head -5
