#!/usr/bin/env bash
# Populate the first version of each RDV2 platform secret (RDV2-WS-P07 T07.2).
# Values are generated locally and streamed to Secret Manager on stdin: never
# in argv, shell history, logs, Git or OpenTofu state. Existing versions are
# never overwritten; a new version is the explicit ROTATE=<secret-id> path.
#   ops/gcp/secrets-init.sh                 add a first version where none exists
#   ops/gcp/secrets-init.sh ROTATE=<id>     add a new version of one secret
#   ops/gcp/secrets-init.sh IAP_CLIENT=1    read the IAP OAuth client secret from stdin
# The private entry's TLS leaf of main (rdv2-main-entry-tls-crt/-key) is not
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
rdv2_load_lock
rdv2_guard_target

generated=(
  rdv2-platform-keycloak-bootstrap-admin rdv2-platform-keycloak-db rdv2-platform-argocd-oidc
  rdv2-platform-grafana-oauth rdv2-platform-grafana-admin rdv2-platform-temporal-ui-oidc
  rdv2-main-workflow-superuser rdv2-main-workflow-schema rdv2-main-workflow-runtime
  rdv2-main-postgres-superuser-password rdv2-main-app-runtime-password rdv2-main-migrator-password
  rdv2-main-keda-scaler-password rdv2-main-identity-db-password rdv2-main-keycloak-bootstrap-secret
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

# A failed listing stops the run: read as "no version", it would add one and
# change a password under a running consumer.
has_version() {
  local v
  v=$(gcloud secrets versions list "$1" --project="$RDV2_PROJECT_ID" --filter=state=ENABLED --limit=1 --format='value(name)') ||
    rdv2_die "cannot list the versions of $1"
  [[ -n $v ]]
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
  printf '%s\n' "${generated[@]}" | grep -qxF -- "$rotate" || rdv2_die "$rotate is not a generated RDV2 secret"
  put_random "$rotate"
  rdv2_log "secret $rotate: its consumer still uses the old value; apply the new one there (runbook section 9, Secret rotation)"
  exit 0
fi
for s in "${generated[@]}"; do
  if has_version "$s"; then
    rdv2_log "secret $s: already has an enabled version (kept)"
  else
    put_random "$s"
  fi
done
