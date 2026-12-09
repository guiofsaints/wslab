#!/usr/bin/env bash
# Ephemeral page environment of one branch (RDV2-WS-P07 owner request,
# 2026-12-09). Reserves a preview slot in the admission ledger, then creates
# an Argo CD Application in project rdv2-environments that follows the
# branch and builds platform/gcp-study/components/page into the namespace
# rdv2-<id>, published at https://<id>.rdv2.tmp.site, with the environment
# limits of main (page-env-lib.sh). <id> is the environment model's preview
# id of refs/heads/<branch>. Re-running apply updates the Application.
#   ops/gcp/page-preview.sh <branch>          server-side dry run only
#   ops/gcp/page-preview.sh <branch> apply    reserve the slot and create
# Removing a preview is a lifecycle teardown (fence, export, remove, release)
# through ops/gcp/page-lifecycle.sh, not part of this script.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target
rdv2_guard_repository

branch=${1:-}
mode=${2:-dry-run}
[[ $branch =~ ^[A-Za-z0-9._/-]+$ && $branch != main ]] || rdv2_die "usage: page-preview.sh <branch> [apply]"
[[ $mode == dry-run || $mode == apply ]] || rdv2_die "unknown mode $mode"
sha=$(gh api "repos/$RDV2_REPOSITORY/branches/$branch" --jq .commit.sha) || rdv2_die "branch $branch is not in $RDV2_REPOSITORY"
id=$(rdv2_infra preview-id -lock "$RDV2_LOCK" -ref "refs/heads/$branch" | tr -d '\r')
[[ $id =~ ^pv-[a-z0-9-]+$ ]] || rdv2_die "unexpected preview id $id"
ns=rdv2-$id
host=$id.$RDV2_DNS_ZONE

# shellcheck source=page-env-lib.sh
source "$(dirname "$0")/page-env-lib.sh"
page_env_connect
if kubectl get namespace "$ns" >/dev/null 2>&1 &&
  [[ $(kubectl get namespace "$ns" -o jsonpath='{.metadata.labels.rdv2\.dev/environment}') != "$id" ]]; then
  rdv2_die "namespace $ns exists and is not this preview's"
fi
manifest=$(page_env_app "$id" preview "$branch" "rdv2.dev/branch: \"$branch\"")
rdv2_log "preview $id of $branch at $sha: namespace $ns, https://$host"
kubectl apply --dry-run=server -f - <<<"$manifest" >/dev/null
[[ $mode == apply ]] || { rdv2_log "dry run passed; nothing created"; exit 0; }

page_env_token
if [[ $(kubectl get application -n argocd "$ns" -o name 2>/dev/null) ]]; then
  rdv2_log "updating the existing Application $ns (its admission slot is unchanged)"
else
  inc=$(page_env_lifecycle admit -env "$id" -kind preview | tr -d '\r')
  rdv2_log "admitted $id incarnation $inc"
fi
kubectl apply -f - <<<"$manifest"
rdv2_log "applied; Argo CD syncs $ns from $branch. Adopt it with: ops/gcp/page-lifecycle.sh adopt-preview $branch"
