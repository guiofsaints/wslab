#!/usr/bin/env bash
# Lifecycle of the cloud page environments (WSLAB-P07-A20, ADR-0015 A4).
# The engine's ledger lives on the operator device (one writer); admission
# is the shared ledger in the backups bucket; teardown fences, exports the
# evidence write-once to gs://wslab-<number>-backups/evidence/<id>/i<n>/,
# removes and verifies before it releases the slot.
#   page-lifecycle.sh staging <main-sha> [apply]  dry run, or admit + create the staging page of a main commit
#   page-lifecycle.sh adopt-staging <main-sha>    take ownership of that staging page
#   page-lifecycle.sh adopt-preview <branch>      take ownership of a preview made by page-preview.sh
#   page-lifecycle.sh admit <id> <kind>           admission only (refused when the kind is full)
#   page-lifecycle.sh dispose <main-sha> <event>  staging teardown event
#   page-lifecycle.sh close <branch> <event>      preview close event
#   page-lifecycle.sh teardown <id>               operator teardown
#   page-lifecycle.sh show <id>                   the engine's record
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=page-env-lib.sh
source "$(dirname "$0")/page-env-lib.sh"
wslab_load_lock
wslab_guard_target
wslab_guard_repository

cmd=${1:-}
main_commit() {
  [[ $1 =~ ^[0-9a-f]{40}$ ]] || wslab_die "need a full 40-hex main commit"
  local cmp
  cmp=$(gh api "repos/$WSLAB_REPOSITORY/compare/$1...main" --jq .status) || wslab_die "$1 is not in $WSLAB_REPOSITORY"
  [[ $cmp == identical || $cmp == ahead ]] || wslab_die "$1 is not on main ($cmp)"
}
preview_id() {
  [[ $1 =~ ^[A-Za-z0-9._/-]+$ && $1 != main ]] || wslab_die "bad branch $1"
  wslab_infra preview-id -lock "$WSLAB_LOCK" -ref "refs/heads/$1" | tr -d '\r'
}

page_env_connect
page_env_token
case $cmd in
  staging)
    sha=${2:-}
    mode=${3:-dry-run}
    main_commit "$sha"
    id=stg-${sha:0:12}
    ns=wslab-$id
    if kubectl get namespace "$ns" >/dev/null 2>&1; then wslab_die "namespace $ns already exists"; fi
    manifest=$(page_env_app "$id" staging "$sha" "wslab.dev/main-revision: \"$sha\"")
    wslab_log "staging $id of main at $sha: namespace $ns, https://$id.$WSLAB_DNS_ZONE"
    kubectl apply --dry-run=server -f - <<<"$manifest" >/dev/null
    [[ $mode == apply ]] || { wslab_log "dry run passed; nothing created"; exit 0; }
    inc=$(page_env_lifecycle admit -env "$id" -kind staging | tr -d '\r')
    wslab_log "admitted $id incarnation $inc"
    kubectl apply -f - <<<"$manifest"
    wslab_log "applied; adopt it with: ops/gcp/page-lifecycle.sh adopt-staging $sha"
    ;;
  adopt-staging)
    sha=${2:-}
    main_commit "$sha"
    page_env_lifecycle adopt -env "stg-${sha:0:12}" -kind staging -ref refs/heads/main -revision "$sha" -release "page-${sha:0:12}"
    ;;
  adopt-preview)
    branch=${2:-}
    id=$(preview_id "$branch")
    sha=$(gh api "repos/$WSLAB_REPOSITORY/branches/$branch" --jq .commit.sha) || wslab_die "branch $branch is not in $WSLAB_REPOSITORY"
    page_env_lifecycle adopt -env "$id" -kind preview -ref "refs/heads/$branch" -revision "$sha" -release "page-${sha:0:12}"
    ;;
  admit) page_env_lifecycle admit -env "${2:?id}" -kind "${3:?kind}" ;;
  dispose) page_env_lifecycle dispose -revision "${2:?main sha}" -event "${3:?event id}" ;;
  close) page_env_lifecycle close -ref "refs/heads/${2:?branch}" -event "${3:?event id}" ;;
  teardown) page_env_lifecycle teardown -env "${2:?id}" ;;
  show) page_env_lifecycle show -env "${2:?id}" ;;
  *) wslab_die "usage: page-lifecycle.sh staging|adopt-staging|adopt-preview|admit|dispose|close|teardown|show ..." ;;
esac
