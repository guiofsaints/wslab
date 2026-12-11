#!/usr/bin/env bash
# Event adapter of the cloud lifecycle (WSLAB-P08, ADR-0015 A5): one poll
# of the authoritative GitHub state, turned into lifecycle events for the
# single-writer engine on this operator device. Installed as a scheduled
# task (ops/gcp/env-poller-install.ps1); every run is safe to repeat and to
# miss, because event ids are derived from the GitHub state (a repeated
# event is a recorded no-op) and the engine resumes interrupted operations.
#
#   ops/gcp/env-poller.sh            one poll
#
# Trust: the engine, the renderer and this script run from a clean checkout
# of main only; branch code never runs here. A preview is built only for an
# open, non-draft pull request into main whose head branch is in this
# repository (forks are ignored), by publish-preview (defined on main) at the
# exact head commit, and only its published, scanned descriptor is bound.
# Staging follows the head of main once publish-candidate published it.
#
# One poll, in order:
#   1. expiry of persisted deadlines;
#   2. per eligible pull request: dispatch or wait for its preview
#      publication, bind it, then open / push / reopen its preview;
#   3. per owned preview whose pull request is gone: merge, close or
#      branch_delete;
#   4. the head of main: bind its candidate and create its staging, unless
#      the head changes only main's desired state or retained evidence
#      since the newest bound candidate it descends from (a promotion,
#      rollback or model switch is not a new source to accept);
#   5. per owned staging: dispose after a recorded rejection, after main
#      runs its exact api digest (promotion), or once a newer source
#      candidate at the head of main (bound, not only desired state)
#      descends from it (superseded: one staging slot, the head is staged at
#      the next poll; a passed acceptance stays retained).
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
wslab_load_lock
wslab_guard_target
wslab_guard_repository

R=$WSLAB_REPOSITORY
ledger=$WSLAB_ROOT/artifacts/private/gcp/lifecycle
mkdir -p "$ledger"

# One poll at a time; a lock older than two hours is from a dead run.
lockdir=$WSLAB_PRIVATE/env-poller.lock
if ! mkdir "$lockdir" 2>/dev/null; then
  if [[ -n $(find "$lockdir" -maxdepth 0 -mmin +120 2>/dev/null) ]]; then
    wslab_log "removing a stale poller lock"
    rmdir "$lockdir" && mkdir "$lockdir"
  else
    wslab_log "another poll is running; nothing done"
    exit 0
  fi
fi
# Scratch under the private directory, not /tmp: with WSLAB_INFRA_WSL the
# engine runs in WSL, which sees /c/... as /mnt/c/... but not Git Bash's /tmp.
mkdir -p "$WSLAB_PRIVATE"
tmp=$(mktemp -d "$WSLAB_PRIVATE/poll.XXXXXX")
trap 'rm -rf "$tmp"; rmdir "$lockdir" 2>/dev/null || true' EXIT

# Trusted source: this checkout must be exactly origin/main, clean.
git -C "$WSLAB_ROOT" fetch -q origin main
[[ -z $(git -C "$WSLAB_ROOT" status --porcelain --untracked-files=no) ]] || wslab_die "the engine checkout has local changes"
head=$(git -C "$WSLAB_ROOT" rev-parse HEAD)
if [[ $head != $(git -C "$WSLAB_ROOT" rev-parse origin/main) ]]; then
  git -C "$WSLAB_ROOT" merge -q --ff-only origin/main || wslab_die "the engine checkout cannot fast-forward to origin/main"
  wslab_log "engine checkout moved to $(git -C "$WSLAB_ROOT" rev-parse --short=12 HEAD); the next poll runs it"
  exit 0
fi

# shellcheck source=page-env-lib.sh
source "$(dirname "$0")/page-env-lib.sh"
page_env_connect
page_env_token
GH_TOKEN=$(gh auth token) || wslab_die "no GitHub token"
export GH_TOKEN
lc() { page_env_lifecycle "$@"; }
owned() { lc owned | tr -d '\r'; }

# 1. expiry
lc expire || wslab_log "expiry: $?"

# 2. eligible pull requests
gh api "repos/$R/pulls?state=open&base=main&per_page=100" \
  --jq '.[] | select(.head.repo.id == .base.repo.id and (.draft | not)) | "\(.number) \(.head.ref) \(.head.sha)"' \
  | tr -d '\r' >"$tmp/prs"
while read -r num branch sha; do
  [[ $num =~ ^[0-9]+$ && $branch =~ ^[A-Za-z0-9._/-]+$ && $branch != main && $sha =~ ^[0-9a-f]{40}$ ]] || continue
  release=preview-${sha:0:12}
  if [[ ! -f $ledger/releases/$release.yaml ]]; then
    run=$(gh api "repos/$R/actions/workflows/publish-preview.yml/runs?event=workflow_dispatch&branch=main&per_page=100" \
      --jq "[.workflow_runs[] | select(.display_title == \"publish-preview $branch $sha\")][0] | select(.) | \"\(.id) \(.status) \(.conclusion)\"" | tr -d '\r')
    if [[ -z $run ]]; then
      gh api -X POST "repos/$R/actions/workflows/publish-preview.yml/dispatches" \
        -f ref=main -f "inputs[branch]=$branch" -f "inputs[sha]=$sha" >/dev/null
      wslab_log "PR #$num: preview publication of $branch at ${sha:0:12} dispatched"
      continue
    fi
    read -r run_id status conclusion <<<"$run"
    [[ $status == completed ]] || { wslab_log "PR #$num: preview publication run $run_id is $status"; continue; }
    if [[ $conclusion != success ]]; then
      wslab_log "PR #$num: preview publication run $run_id ended $conclusion; not retried for ${sha:0:12} (push a new commit)"
      continue
    fi
    gh run download "$run_id" -R "$R" -n "preview-$sha" -D "$tmp/$sha" >/dev/null
    lc bind -descriptor "$tmp/$sha/preview.yaml"
  fi
  id=$(wslab_infra preview-id -lock "$WSLAB_LOCK" -ref "refs/heads/$branch" | tr -d '\r')
  line=$(owned | awk -v id="$id" '$1 == id')
  read -r _ _ phase gen _ _ _ <<<"${line:-x x none 0 x x x}"
  case $phase in
    none) type=open ;;
    deleted) type=reopen ;;
    active) type=push ;;
    *) wslab_log "PR #$num: preview $id is $phase; waiting"; continue ;;
  esac
  lc event -type "$type" -ref "refs/heads/$branch" -revision "$sha" -release "$release" -generation "$gen" \
    -event "pr$num-$type-${sha:0:12}-g$gen" || wslab_log "PR #$num: $type of $id not applied (see above)"
done <"$tmp/prs"

# 3. owned previews without an open pull request
owned | awk '$2 == "preview" && $3 != "deleted" {print $1, $5}' | while read -r id ref; do
  branch=${ref#refs/heads/}
  awk -v b="$branch" '$2 == b {f = 1} END {exit !f}' "$tmp/prs" && continue
  pr=$(gh api "repos/$R/pulls?state=closed&base=main&head=${R%%/*}:$branch&per_page=1" --jq '.[0] | select(.) | "\(.number) \(.merged_at)"' | tr -d '\r')
  if [[ -z $pr ]]; then
    gh api "repos/$R/branches/$branch" >/dev/null 2>&1 && continue # no pull request yet: nothing to close
    type=branch_delete num=none
  else
    read -r num merged <<<"$pr"
    type=close
    [[ $merged != null ]] && type=merge
  fi
  lc event -type "$type" -ref "$ref" -event "pr$num-$type-$id" || wslab_log "$type of $id not applied (see above)"
done

# 4. staging of the head of main
main=$(gh api "repos/$R/commits/main" --jq .sha | tr -d '\r')
release=main-${main:0:12}
if [[ ! -f $ledger/releases/$release.yaml ]]; then
  run=$(gh api "repos/$R/actions/workflows/publish-candidate.yml/runs?head_sha=$main&per_page=10" \
    --jq '[.workflow_runs[] | select(.status == "completed" and .conclusion == "success")][0] | select(.) | .id' | tr -d '\r')
  if [[ -n $run ]]; then
    gh run download "$run" -R "$R" -n "candidate-$main" -D "$tmp/$main" >/dev/null
    lc bind -descriptor "$tmp/$main/candidate.yaml"
  else
    wslab_log "main ${main:0:12}: no published candidate yet"
  fi
fi
# desired_only <head>: the head differs from the newest bound candidate it
# descends from only in main's desired state (render inputs, record,
# committed render), retained evidence or the changelog.
desired_only() {
  local base="" rev r
  for r in "$ledger"/releases/main-*.yaml; do
    [[ -f $r ]] || continue
    rev=$(awk '/revision:/ {print $2; exit}' "$r" | tr -d '\r')
    [[ $rev == "$1" ]] && continue
    git -C "$WSLAB_ROOT" merge-base --is-ancestor "$rev" "$1" 2>/dev/null || continue
    if [[ -z $base ]] || git -C "$WSLAB_ROOT" merge-base --is-ancestor "$base" "$rev"; then base=$rev; fi
  done
  [[ -n $base ]] || return 1
  ! git -C "$WSLAB_ROOT" diff --name-only "$base" "$1" |
    grep -qvE '^(config/deployment/render-inputs/cloud/main\.yaml|config/environments/cloud/main\.yaml|platform/gcp-study/main-app/|artifacts/evidence/|CHANGELOG\.md$)'
}
if [[ -f $ledger/releases/$release.yaml ]] && ! owned | awk -v id="stg-${main:0:12}" '$1 == id {f = 1} END {exit !f}'; then
  if desired_only "$main"; then
    wslab_log "main ${main:0:12}: only desired state or evidence since the candidate it follows; not staged"
  else
    lc event -type candidate -ref refs/heads/main -revision "$main" -release "$release" -event "candidate-${main:0:12}" ||
      wslab_log "staging of ${main:0:12} not created (see above)"
  fi
fi

# 5. staging disposal after rejection, promotion or supersession
head_src=
[[ -f $ledger/releases/$release.yaml ]] && ! desired_only "$main" && head_src=$main
bucket=wslab-$WSLAB_PROJECT_NUMBER-backups
main_api=$(kubectl -n wslab-main get deployment wslab-api -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null || true)
owned | awk '$2 == "staging" && $3 == "active" {print $1, $7}' | while read -r id rel; do
  reason=
  if acc=$(gcloud storage cat "gs://$bucket/acceptance/$rel.json" 2>/dev/null); then
    result=$(jq -r .result <<<"$acc")
    [[ $result == failed ]] && reason=rejection
    if [[ $result == passed ]]; then
      api=$(awk '/^ *- name: api$/ {f = 1} f && /digest:/ {print $2; exit}' "$ledger/releases/$rel.yaml")
      [[ -n $api && $main_api == *"@$api" ]] && reason=promotion
    fi
  fi
  if [[ -z $reason && -n $head_src ]]; then
    rev=$(awk '/revision:/ {print $2; exit}' "$ledger/releases/$rel.yaml" | tr -d '\r')
    [[ $rev =~ ^[0-9a-f]{40}$ && $rev != "$head_src" ]] && git -C "$WSLAB_ROOT" merge-base --is-ancestor "$rev" "$head_src" && reason=superseded
  fi
  [[ -n $reason ]] || continue
  lc event -type dispose -ref refs/heads/main -revision "$(awk '/revision:/ {print $2; exit}' "$ledger/releases/$rel.yaml")" \
    -release "$rel" -event "dispose-$reason-$id" || wslab_log "dispose of $id not applied (see above)"
done
wslab_log "poll done at main ${head:0:12}"
