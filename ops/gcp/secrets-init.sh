#!/usr/bin/env bash
# Populate the first version of each RDV2 platform secret (RDV2-WS-P07 T07.2).
# Values are generated locally and streamed to Secret Manager on stdin: never
# in argv, shell history, logs, Git or OpenTofu state. Existing versions are
# never overwritten; rotation is the explicit ROTATE=<secret-id> path.
#   ops/gcp/secrets-init.sh                 add a first version where none exists
#   ops/gcp/secrets-init.sh ROTATE=<id>     add a new version of one secret
#   ops/gcp/secrets-init.sh IAP_CLIENT=1    read the IAP OAuth client secret from stdin
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target

generated=(
  rdv2-platform-keycloak-bootstrap-admin rdv2-platform-keycloak-db rdv2-platform-argocd-oidc
  rdv2-platform-grafana-oauth rdv2-platform-grafana-admin rdv2-platform-temporal-ui-oidc
  rdv2-main-workflow-superuser rdv2-main-workflow-schema rdv2-main-workflow-runtime
  rdv2-probe-a-synthetic rdv2-probe-b-synthetic
)
rotate=""
iap=""
for a in "$@"; do
  case $a in
    ROTATE=*) rotate=${a#ROTATE=} ;;
    IAP_CLIENT=1) iap=1 ;;
    *) rdv2_die "unknown argument $a" ;;
  esac
done

has_version() {
  [[ -n $(gcloud secrets versions list "$1" --project="$RDV2_PROJECT_ID" --filter=state=ENABLED --limit=1 --format='value(name)') ]]
}
put_random() { # 32 random bytes, URL-safe base64, straight into Secret Manager
  openssl rand -base64 48 | tr -d '\n=+/' | head -c 40 |
    gcloud secrets versions add "$1" --project="$RDV2_PROJECT_ID" --data-file=- --format='value(name)' >/dev/null
  rdv2_log "secret $1: new version added (value not shown)"
}

if [[ -n $iap ]]; then
  read -r -s -p "IAP OAuth client secret: " v; echo
  [[ -n $v ]] || rdv2_die "empty value"
  printf '%s' "$v" | gcloud secrets versions add rdv2-platform-iap-oauth --project="$RDV2_PROJECT_ID" --data-file=- >/dev/null
  unset v
  rdv2_log "secret rdv2-platform-iap-oauth: version added"
  exit 0
fi
if [[ -n $rotate ]]; then
  printf '%s\n' "${generated[@]}" | grep -qx "$rotate" || rdv2_die "$rotate is not a generated RDV2 secret"
  put_random "$rotate"
  exit 0
fi
for s in "${generated[@]}"; do
  if has_version "$s"; then
    rdv2_log "secret $s: already has an enabled version (kept)"
  else
    put_random "$s"
  fi
done
