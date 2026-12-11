#!/usr/bin/env bash
# One-time cluster bootstrap by the documented bootstrap owner (RDV2-WS-P07
# T07.2). After it, Argo CD reconciles itself and every platform component
# from Git (single owner per object). Idempotent; refuses foreign state.
#   ops/gcp/cluster-bootstrap.sh [REVISION=<git ref>]
# Uses a dedicated kubeconfig (artifacts/private/gcp/kubeconfig); the
# operator's other contexts are never modified.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target
rdv2_guard_repository

revision=main
for a in "$@"; do
  case $a in
    REVISION=*) revision=${a#REVISION=} ;;
    *) rdv2_die "unknown argument $a" ;;
  esac
done
[[ $revision =~ ^[A-Za-z0-9._/-]+$ ]] || rdv2_die "invalid revision"

ARGOCD_CHART_VERSION=10.20.6
export KUBECONFIG=$RDV2_PRIVATE/kubeconfig
mkdir -p "$RDV2_PRIVATE"
gcloud container clusters get-credentials rdv2-study --project="$RDV2_PROJECT_ID" \
  --location="$RDV2_ZONE" --dns-endpoint >/dev/null
ctx=$(kubectl config current-context)
[[ $ctx == "gke_${RDV2_PROJECT_ID}_${RDV2_ZONE}_rdv2-study" ]] || rdv2_die "unexpected context $ctx"
kubectl get nodes -o name | wc -l | grep -qx 1 || rdv2_die "expected exactly one node"

# 1. argocd namespace with the edge-route label (owned by this bootstrap).
kubectl create namespace argocd --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl label namespace argocd study=rdv2 rdv2.dev/edge-routes=true --overwrite >/dev/null

# 2. Read-only deploy key for Argo CD (private part never leaves the device
#    except into the cluster Secret).
key=$RDV2_PRIVATE/argocd-deploy-key
title="rdv2-study-argocd-${RDV2_OWNER_TOKEN:0:8}"
if [[ ! -f $key ]]; then
  ssh-keygen -q -t ed25519 -N '' -C "$title" -f "$key"
fi
chmod 600 "$key"
existing=$(gh api "repos/$RDV2_REPOSITORY/keys" --jq ".[] | select(.title==\"$title\") | .id")
if [[ -z $existing ]]; then
  existing=$(gh api -X POST "repos/$RDV2_REPOSITORY/keys" -f title="$title" -f key="$(cat "$key.pub")" -F read_only=true --jq .id)
  rdv2_log "deploy key $title created: id $existing"
fi
# The key registered under this title must be read-only and the very key
# held here; a same-titled key made elsewhere is refused, not adopted.
read -r ro registered < <(gh api "repos/$RDV2_REPOSITORY/keys/$existing" --jq '"\(.read_only) \(.key)"')
[[ $ro == true ]] || rdv2_die "deploy key $existing is not read-only"
[[ $registered == "$(cut -d' ' -f1,2 "$key.pub")" ]] || rdv2_die "deploy key $existing is not the key in $key.pub"
fp=$(ssh-keygen -lf "$key.pub" | awk '{print $2}')
printf 'deploy_key_id=%s\ndeploy_key_title=%s\ndeploy_key_fingerprint=%s\n' "$existing" "$title" "$fp" >"$RDV2_PRIVATE/deploy-key.record"

# The credential's name does not carry the repository's name, which can
# change (ADR-0015 A6); its URL comes from the target lock.
kubectl -n argocd create secret generic rdv2-repo \
  --from-literal=type=git --from-literal=url="git@github.com:$RDV2_REPOSITORY.git" \
  --from-file=sshPrivateKey="$key" --dry-run=client -o yaml |
  kubectl label --local -f - argocd.argoproj.io/secret-type=repository -o yaml |
  kubectl apply -f - >/dev/null

# 3. Argo CD itself (handed over to the rdv2-argocd Application afterwards).
helm upgrade --install argocd argo-cd --repo https://argoproj.github.io/argo-helm \
  --version "$ARGOCD_CHART_VERSION" --namespace argocd \
  -f "$RDV2_ROOT/platform/gcp-study/bootstrap/argocd-values.yaml" --wait --timeout 10m

# 4. Projects and the root application at the reviewed revision.
kubectl apply -f "$RDV2_ROOT/platform/gcp-study/argocd/projects.yaml"
[[ $(grep -c 'targetRevision:' "$RDV2_ROOT/platform/gcp-study/argocd/root.yaml") == 1 ]] || rdv2_die "root.yaml must name one targetRevision"
sed "s#^\\( *targetRevision:\\) .*#\\1 $revision#" \
  "$RDV2_ROOT/platform/gcp-study/argocd/root.yaml" | kubectl apply -f -
rdv2_log "bootstrap done: argocd chart $ARGOCD_CHART_VERSION, root revision $revision, deploy key $existing ($fp)"
