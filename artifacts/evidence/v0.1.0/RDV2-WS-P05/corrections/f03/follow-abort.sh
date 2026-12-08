#!/usr/bin/env bash
cd /home/user/rdv2-lab
SRC=ops/evidence/p05-evidence.sh
fn() { awk -v n="$1" '$0 ~ "^"n"\\(\\) \\{" {p=1} p {print} p && /^}/ {exit}' "$SRC"; }
eval "$(fn follow_logs)"
export ENV=local-p05-verify
SCRATCH=$(mktemp -d); RUN_START="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
eval "$(grep '^trap ' "$SRC")"
follow_logs; sleep 3; pgrep -f "compose logs -f" >/dev/null && echo "follower running before exit"; exit 98
