#!/usr/bin/env bash
# Populate the first version of each WSLAB platform secret (WSLAB-P07 T07.2).
# Values are generated locally and streamed to Secret Manager on stdin: never
# in argv, shell history, logs, Git or OpenTofu state. Existing versions are
# never overwritten; a new version is the explicit ROTATE=<secret-id> path.
#   ops/gcp/secrets-init.sh                 add a first version where none exists
#   ops/gcp/secrets-init.sh ROTATE=<id>     add a new version of one secret
#   ops/gcp/secrets-init.sh IAP_CLIENT=1    read the IAP OAuth client secret from stdin
# The private entry's TLS leaf of main (wslab-main-entry-tls-crt/-key) is not
# random: ops/gcp/entry-tls.sh issues it from the operator-held internal CA.
# ROTATE only stores the new value; External Secrets copies it into the
# cluster within an hour. Every consumer still holds the old one until the
# operator applies the new value there as well (docs/operations/runbooks.md
# section 9, "Secret rotation"): the Keycloak clients keep the secret they
# were imported with, and PostgreSQL and the Keycloak bootstrap administrator
# keep the password of their first start.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
wslab_load_lock
wslab_guard_target

generated=(
  wslab-platform-keycloak-bootstrap-admin wslab-platform-keycloak-db wslab-platform-argocd-oidc
  wslab-platform-grafana-oauth wslab-platform-grafana-admin wslab-platform-temporal-ui-oidc
  wslab-main-workflow-superuser wslab-main-workflow-schema wslab-main-workflow-runtime
  wslab-main-postgres-superuser-password wslab-main-app-runtime-password wslab-main-migrator-password
  wslab-main-keda-scaler-password wslab-main-identity-db-password wslab-main-keycloak-bootstrap-secret
  wslab-probe-a-synthetic wslab-probe-b-synthetic
)
rotate=""
iap=""
for a in "$@"; do
  case $a in
    ROTATE=*) rotate=${a#ROTATE=} ;;
    IAP_CLIENT=1) iap=1 ;;
    *) wslab_die "unknown argument $a" ;;
  esac
done

# A failed listing stops the run: read as "no version", it would add one and
# change a password under a running consumer.
has_version() {
  local v
  v=$(gcloud secrets versions list "$1" --project="$WSLAB_PROJECT_ID" --filter=state=ENABLED --limit=1 --format='value(name)') ||
    wslab_die "cannot list the versions of $1"
  [[ -n $v ]]
}
put_random() { # 32 random bytes, URL-safe base64, straight into Secret Manager
  openssl rand -base64 48 | tr -d '\n=+/' | head -c 40 |
    gcloud secrets versions add "$1" --project="$WSLAB_PROJECT_ID" --data-file=- --format='value(name)' >/dev/null
  wslab_log "secret $1: new version added (value not shown)"
}

if [[ -n $iap ]]; then
  read -r -s -p "IAP OAuth client secret: " v; echo
  [[ -n $v ]] || wslab_die "empty value"
  printf '%s' "$v" | gcloud secrets versions add wslab-platform-iap-oauth --project="$WSLAB_PROJECT_ID" --data-file=- >/dev/null
  unset v
  wslab_log "secret wslab-platform-iap-oauth: version added"
  exit 0
fi
if [[ -n $rotate ]]; then
  printf '%s\n' "${generated[@]}" | grep -qxF -- "$rotate" || wslab_die "$rotate is not a generated WSLAB secret"
  put_random "$rotate"
  wslab_log "secret $rotate: its consumer still uses the old value; apply the new one there (runbook section 9, Secret rotation)"
  exit 0
fi
for s in "${generated[@]}"; do
  if has_version "$s"; then
    wslab_log "secret $s: already has an enabled version (kept)"
  else
    put_random "$s"
  fi
done
