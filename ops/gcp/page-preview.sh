#!/usr/bin/env bash
# Ephemeral page environment of one branch (WSLAB-P07 owner request,
# 2026-12-09). Reserves a preview slot in the admission ledger, then creates
# an Argo CD Application in project wslab-environments that follows the
# branch and builds platform/gcp-study/components/page into the namespace
# wslab-<id>, published at https://<id>.wslab.tmp.site, with the environment
# limits of main (page-env-lib.sh). <id> is the environment model's preview
# id of refs/heads/<branch>. Re-running apply updates the Application.
#   ops/gcp/page-preview.sh <branch>          server-side dry run only
#   ops/gcp/page-preview.sh <branch> apply    reserve the slot and create
# Removing a preview is a lifecycle teardown (fence, export, remove, release)
# through ops/gcp/page-lifecycle.sh, not part of this script.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
wslab_load_lock
wslab_guard_target
wslab_guard_repository

branch=${1:-}
mode=${2:-dry-run}
[[ $branch =~ ^[A-Za-z0-9._/-]+$ && $branch != main ]] || wslab_die "usage: page-preview.sh <branch> [apply]"
[[ $mode == dry-run || $mode == apply ]] || wslab_die "unknown mode $mode"
sha=$(gh api "repos/$WSLAB_REPOSITORY/branches/$branch" --jq .commit.sha) || wslab_die "branch $branch is not in $WSLAB_REPOSITORY"
id=$(wslab_infra preview-id -lock "$WSLAB_LOCK" -ref "refs/heads/$branch" | tr -d '\r')
[[ $id =~ ^pv-[a-z0-9-]+$ ]] || wslab_die "unexpected preview id $id"
ns=wslab-$id
host=$id.$WSLAB_DNS_ZONE

# shellcheck source=page-env-lib.sh
source "$(dirname "$0")/page-env-lib.sh"
page_env_connect
if kubectl get namespace "$ns" >/dev/null 2>&1 &&
  [[ $(kubectl get namespace "$ns" -o jsonpath='{.metadata.labels.wslab\.dev/environment}') != "$id" ]]; then
  wslab_die "namespace $ns exists and is not this preview's"
fi
manifest=$(page_env_app "$id" preview "$branch" "wslab.dev/branch: \"$branch\"")
wslab_log "preview $id of $branch at $sha: namespace $ns, https://$host"
kubectl apply --dry-run=server -f - <<<"$manifest" >/dev/null
[[ $mode == apply ]] || { wslab_log "dry run passed; nothing created"; exit 0; }

page_env_token
if [[ $(kubectl get application -n argocd "$ns" -o name 2>/dev/null) ]]; then
  wslab_log "updating the existing Application $ns (its admission slot is unchanged)"
else
  inc=$(page_env_lifecycle admit -env "$id" -kind preview | tr -d '\r')
  wslab_log "admitted $id incarnation $inc"
fi
kubectl apply -f - <<<"$manifest"
wslab_log "applied; Argo CD syncs $ns from $branch. Adopt it with: ops/gcp/page-lifecycle.sh adopt-preview $branch"
