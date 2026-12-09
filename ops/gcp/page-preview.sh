#!/usr/bin/env bash
# Ephemeral page environment of one branch (RDV2-WS-P07 owner request,
# 2026-12-09). Reserves a preview slot in the admission ledger, then creates
# an Argo CD Application in project rdv2-environments that follows the
# branch and builds platform/gcp-study/components/page into the namespace
# rdv2-<id>, published at https://<id>.rdv2.tmp.site. <id> is the
# environment model's preview id of refs/heads/<branch>.
#   ops/gcp/page-preview.sh <branch>          server-side dry run only
#   ops/gcp/page-preview.sh <branch> apply    reserve the slot and create
# Removing a preview is a lifecycle teardown (fence, export, remove, release),
# not part of this script.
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

export KUBECONFIG=$RDV2_PRIVATE/kubeconfig
gcloud container clusters get-credentials rdv2-study --project="$RDV2_PROJECT_ID" \
  --location="$RDV2_ZONE" --dns-endpoint >/dev/null
ctx=$(kubectl config current-context)
[[ $ctx == "gke_${RDV2_PROJECT_ID}_${RDV2_ZONE}_rdv2-study" ]] || rdv2_die "unexpected context $ctx"
if kubectl get namespace "$ns" >/dev/null 2>&1 &&
  [[ $(kubectl get namespace "$ns" -o jsonpath='{.metadata.labels.rdv2\.dev/environment}') != "$id" ]]; then
  rdv2_die "namespace $ns exists and is not this preview's"
fi

manifest=$(
  cat <<EOF
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: $ns
  namespace: argocd
  labels: {rdv2.dev/environment: $id, rdv2.dev/kind: preview}
  annotations: {rdv2.dev/branch: "$branch"}
spec:
  project: rdv2-environments
  source:
    repoURL: git@github.com:$RDV2_REPOSITORY.git
    targetRevision: $branch
    path: platform/gcp-study/components/page
    kustomize:
      namespace: $ns
      components: [../page-preview-limits]
      commonAnnotationsEnvsubst: true
      commonAnnotations: {rdv2.dev/revision: "\${ARGOCD_APP_REVISION}", rdv2.dev/app: "\${ARGOCD_APP_NAME}"}
      patches:
        - target: {kind: HTTPRoute, name: rdv2-page}
          patch: '[{"op": "replace", "path": "/spec/hostnames", "value": ["$host"]}]'
  destination: {server: https://kubernetes.default.svc, namespace: $ns}
  syncPolicy:
    automated: {prune: true, selfHeal: true}
    syncOptions: [CreateNamespace=true]
    managedNamespaceMetadata:
      labels: {study: rdv2, rdv2.dev/environment: $id, rdv2.dev/edge-routes: "true"}
EOF
)
rdv2_log "preview $id of $branch at $sha: namespace $ns, https://$host"
kubectl apply --dry-run=server -f - <<<"$manifest" >/dev/null
[[ $mode == apply ]] || { rdv2_log "dry run passed; nothing created"; exit 0; }

GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$RDV2_OPERATOR") || rdv2_die "cannot get an access token"
export GOOGLE_OAUTH_ACCESS_TOKEN
rdv2_infra ledger -lock "$RDV2_LOCK" -op reserve -env "$id" -kind preview -incarnation 1
kubectl apply -f - <<<"$manifest"
rdv2_log "created; Argo CD syncs $ns from $branch"
