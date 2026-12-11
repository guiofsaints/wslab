# shellcheck shell=bash
# WSLAB-P06 planned fixture disposal (--dispose), after every scenario of
# the run: the daemon and fixture-ledger inventories are recorded, each
# fixture environment (the fixture main included) is removed by the fixture
# ledger's ownership-checked disposal (`wslabctl lifecycle dispose-fixture`,
# github:0 only), and finally the fixture clone recorded in
# fixture-inventory.txt. Images and everything outside the fixture scope
# stay. Sourced by ops/evidence/p06-evidence.sh.

daemon_inventory() {
  {
    docker ps -a --format 'container {{.Names}} {{.Label "com.docker.compose.project"}}' &&
      docker volume ls --format 'volume {{.Name}} {{.Label "com.docker.compose.project"}}' &&
      docker network ls --format 'network {{.Name}} {{.Label "com.docker.compose.project"}}' &&
      docker image ls --no-trunc --format 'image {{.Repository}}:{{.Tag}} {{.ID}}'
  } | sort
}

scenario_dispose() {
  SCENARIO=disposal; local d="$OUT/$SCENARIO" f id; mkdir -p "$d"
  [[ -n "${FX:-}" && "$FX" == "$FX_ROOT/$RUN" && -d "$FX/.git" ]] && grep -q "^fixture $FX scope $FX_SCOPE " "$OUT/fixture-inventory.txt" ||
    { echo "no fixture of this run to dispose"; return 1; }
  daemon_inventory >"$d/daemon-before.txt" || return 1
  for f in "$FX"/artifacts/private/lifecycle/envs/*.json; do
    [[ -e "$f" ]] && jq -c '{id, kind, phase, incarnation, generation, repositoryKey, composeProject, resources}' "$f"
  done >"$d/fixture-ledger-before.jsonl"
  local failed=0 live
  live="$(jq -r 'select(.phase != "deleted") | .id' "$d/fixture-ledger-before.jsonl" | wc -l)"
  while read -r id; do
    step "dispose-$id" fx_ctl lifecycle dispose-fixture -id "$id" || failed=1
  done < <(jq -r 'select(.phase != "deleted") | .id' "$d/fixture-ledger-before.jsonl")
  daemon_inventory >"$d/daemon-after.txt" || return 1
  comm -23 "$d/daemon-before.txt" "$d/daemon-after.txt" >"$d/removed.txt"
  comm -13 "$d/daemon-before.txt" "$d/daemon-after.txt" >"$d/added.txt"
  # A run whose scenarios already deleted every fixture environment (such as
  # --scenario lifecycle) leaves nothing in the daemon to remove.
  echo "fixture environments not deleted before the disposal: $live; daemon objects removed: $(wc -l <"$d/removed.txt"); added: $(wc -l <"$d/added.txt")" >"$d/summary.txt"
  for f in "$FX"/artifacts/private/lifecycle/envs/*.json; do jq -c '{id, phase, tombstones}' "$f"; done >"$d/fixture-ledger-after.jsonl"
  # The clone holds the fixture ledger: it stays while any fixture
  # environment is not deleted, so a later dispose-fixture can finish.
  if ((failed)) || jq -e 'select(.phase != "deleted")' "$d/fixture-ledger-after.jsonl" | grep -q .; then
    echo "fixture $FX kept at $(utc): disposal incomplete (see disposal/)" >>"$OUT/fixture-inventory.txt"
  else
    # Realization directories are read-only (0500) by design; restore owner write
    # permission inside the fixture clones only, so removal also works without root.
    for f in "$FX" "$FX-competing"; do
      [[ "$f" == "$FX" ]] || { [[ -d "$f/.git" ]] && grep -q "^competing fixture $f at " "$OUT/fixture-inventory.txt"; } || continue
      step "make-writable-${f##*/}" chmod -R u+w -- "$f"
      step "remove-${f##*/}" rm -rf -- "$f"
    done
    echo "fixture $FX disposed at $(utc): $(wc -l <"$d/removed.txt") daemon objects removed" >>"$OUT/fixture-inventory.txt"
  fi
  check P06-FX-01 "planned fixture disposal: every fixture environment deleted by its ledger; only wslab-$FX_SCOPE-- objects removed, none left, no image removed; clones removed" disposal/summary.txt \
    bash -c 'd="$1" p="wslab-$2--"; [[ -s "$d/removed.txt" || "$4" == 0 ]] && [[ ! -s "$d/added.txt" && ! -e "$3" && ! -e "$3-competing" ]] &&
      ! awk -v p="$p" "\$1 == \"image\" || index(\$3, p) != 1" "$d/removed.txt" | grep -q . &&
      ! awk -v p="$p" "index(\$3, p) == 1" "$d/daemon-after.txt" | grep -q . &&
      ! jq -e "select(.phase != \"deleted\")" "$d/fixture-ledger-after.jsonl" | grep -q .' _ "$d" "$FX_SCOPE" "$FX" "$live"
}
