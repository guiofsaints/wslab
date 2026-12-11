#!/usr/bin/env bash
# Shared parts of the cloud page environments (WSLAB-P07, ADR-0015 A4):
# the cluster connection and the Argo CD Application of one preview or
# staging page environment. Sourced by page-preview.sh and page-lifecycle.sh
# after lib.sh, wslab_load_lock and the target guards.

# page_env_connect writes the dedicated kubeconfig through the cluster's DNS
# endpoint, checks the context, and sets PAGE_KUBE_SERVER and PAGE_KUBE_CA
# (a PEM file, empty when the endpoint's certificate is publicly trusted).
page_env_connect() {
  export KUBECONFIG=$WSLAB_PRIVATE/kubeconfig
  gcloud container clusters get-credentials wslab-study --project="$WSLAB_PROJECT_ID" \
    --location="$WSLAB_ZONE" --dns-endpoint >/dev/null
  local ctx ca
  ctx=$(kubectl config current-context)
  [[ $ctx == "gke_${WSLAB_PROJECT_ID}_${WSLAB_ZONE}_wslab-study" ]] || wslab_die "unexpected context $ctx"
  PAGE_KUBE_SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
  [[ $PAGE_KUBE_SERVER =~ ^https://[a-z0-9.-]+$ ]] || wslab_die "unexpected control plane $PAGE_KUBE_SERVER"
  PAGE_KUBE_CA=
  ca=$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')
  if [[ -n $ca ]]; then
    PAGE_KUBE_CA=$WSLAB_PRIVATE/kube-ca.pem
    base64 -d <<<"$ca" >"$PAGE_KUBE_CA"
  fi
}

# page_env_token exports the operator's short-lived access token for the
# Kubernetes API, the admission ledger and the evidence bucket.
page_env_token() {
  GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$WSLAB_OPERATOR") || wslab_die "cannot get an access token"
  export GOOGLE_OAUTH_ACCESS_TOKEN
}

# page_env_app <id> <kind> <revision> <annotations> prints the Application
# of one page environment: source 1 is components/page at <revision> (a
# branch or a main commit) published at https://<id>.<zone>; source 2 is the
# environment limits at main, out of the branch's reach. While main has no
# environment-limits (before WSLAB-P07 PR B) the namespace gets no quota
# and a warning; the admission ledger still bounds the count.
page_env_app() {
  local id=$1 kind=$2 revision=$3 note=$4 ns=wslab-$1 host=$1.$WSLAB_DNS_ZONE limits=
  if gh api "repos/$WSLAB_REPOSITORY/contents/platform/gcp-study/environment-limits/limits.yaml?ref=main" --jq .sha >/dev/null 2>&1; then
    limits="
    - repoURL: git@github.com:$WSLAB_REPOSITORY.git
      targetRevision: main
      path: platform/gcp-study/environment-limits
      kustomize: {namespace: $ns}"
  else
    wslab_log "WARNING: main has no environment-limits yet; $ns gets no ResourceQuota or LimitRange" >&2
  fi
  cat <<APP
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: $ns
  namespace: argocd
  labels: {wslab.dev/environment: $id, wslab.dev/kind: $kind}
  annotations: {$note}
spec:
  project: wslab-environments
  sources:
    - repoURL: git@github.com:$WSLAB_REPOSITORY.git
      targetRevision: $revision
      path: platform/gcp-study/components/page
      kustomize:
        namespace: $ns
        commonAnnotationsEnvsubst: true
        commonAnnotations: {wslab.dev/revision: "\${ARGOCD_APP_REVISION}", wslab.dev/app: "\${ARGOCD_APP_NAME}"}
        patches:
          - target: {kind: HTTPRoute, name: wslab-page}
            patch: '[{"op": "replace", "path": "/spec/hostnames", "value": ["$host"]}]'$limits
  destination: {server: https://kubernetes.default.svc, namespace: $ns}
  syncPolicy:
    automated: {prune: true, selfHeal: true}
    syncOptions: [CreateNamespace=true]
    managedNamespaceMetadata:
      labels: {study: wslab, wslab.dev/environment: $id, wslab.dev/edge-routes: "true"}
APP
}

# page_env_lifecycle <op> [flags] runs the lifecycle engine (wslabinfra
# lifecycle) against this cluster with the operator's token; its ledger is
# artifacts/private/gcp/lifecycle on the operator device (the single writer).
page_env_lifecycle() {
  local op=$1 extra=()
  shift
  [[ -n $PAGE_KUBE_CA ]] && extra=(-kube-ca "$PAGE_KUBE_CA")
  wslab_infra lifecycle -lock "$WSLAB_LOCK" -op "$op" -kube-server "$PAGE_KUBE_SERVER" "${extra[@]}" "$@"
}
