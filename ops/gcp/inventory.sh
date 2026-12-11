#!/usr/bin/env bash
# Read-only inventory of the locked project, by OpenTofu resource type
# (WSLAB-P07 T07.0/T07.7). Any failed listing aborts: an error is never
# read as an empty inventory. A type whose API is disabled is recorded as
# null (unknown), not as empty: objects of it can exist all the same, for
# example the default compute service account while the IAM API is off.
# Output: JSON on stdout. The first run is the ownership baseline; `make
# preflight` writes it once and refuses to overwrite it.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
wslab_load_lock
wslab_guard_target >&2

P=$WSLAB_PROJECT_ID
enabled=$(gcloud services list --enabled --project="$P" --format='value(config.name)') ||
  wslab_die "cannot list the enabled APIs; inventory incomplete"
api_enabled() { grep -qxF -- "$1" <<<"$enabled"; }

# type|required API|list command (names, one per line)
specs=(
  "google_compute_network|compute.googleapis.com|gcloud compute networks list --project=$P --format=value(name)"
  "google_compute_subnetwork|compute.googleapis.com|gcloud compute networks subnets list --project=$P --format=value(name)"
  "google_compute_router|compute.googleapis.com|gcloud compute routers list --project=$P --format=value(name)"
  "google_compute_global_address|compute.googleapis.com|gcloud compute addresses list --global --project=$P --format=value(name)"
  "google_compute_address|compute.googleapis.com|gcloud compute addresses list --regions=$WSLAB_REGION --project=$P --format=value(name)"
  "google_compute_security_policy|compute.googleapis.com|gcloud compute security-policies list --project=$P --format=value(name)"
  "google_compute_ssl_policy|compute.googleapis.com|gcloud compute ssl-policies list --project=$P --format=value(name)"
  "google_service_account|iam.googleapis.com|gcloud iam service-accounts list --project=$P --format=value(email.split(@).slice(0))"
  "google_iam_workload_identity_pool|iam.googleapis.com|gcloud iam workload-identity-pools list --location=global --project=$P --format=value(name.basename())"
  "google_storage_bucket|storage.googleapis.com|gcloud storage buckets list --project=$P --format=value(name)"
  "google_container_cluster|container.googleapis.com|gcloud container clusters list --project=$P --format=value(name)"
  "google_artifact_registry_repository|artifactregistry.googleapis.com|gcloud artifacts repositories list --project=$P --location=all --format=value(name.basename())"
  "google_secret_manager_secret|secretmanager.googleapis.com|gcloud secrets list --project=$P --format=value(name.basename())"
  "google_dns_managed_zone|dns.googleapis.com|gcloud dns managed-zones list --project=$P --format=value(name)"
  "google_certificate_manager_certificate|certificatemanager.googleapis.com|gcloud certificate-manager certificates list --location=global --project=$P --format=value(name.basename())"
  "google_certificate_manager_certificate_map|certificatemanager.googleapis.com|gcloud certificate-manager maps list --location=global --project=$P --format=value(name.basename())"
  "google_certificate_manager_dns_authorization|certificatemanager.googleapis.com|gcloud certificate-manager dns-authorizations list --location=global --project=$P --format=value(name.basename())"
)

printf '{\n  "_meta": ["%s", "%s", "%s"]' "$P" "$WSLAB_PROJECT_NUMBER" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
for s in "${specs[@]}"; do
  IFS='|' read -r type api cmd <<<"$s"
  if ! api_enabled "$api"; then
    printf ',\n  "%s": null' "$type"
    echo "inventory: $type: API $api disabled -> not listed, recorded as unknown" >&2
    continue
  fi
  # shellcheck disable=SC2086 # cmd is a fixed spec above
  names=$($cmd) || wslab_die "listing $type failed; inventory incomplete"
  printf ',\n  "%s": [' "$type"
  sep=""
  while read -r n; do
    [[ -z $n ]] && continue
    [[ $n =~ ^[A-Za-z0-9._@-]+$ ]] || wslab_die "unexpected name in $type listing"
    printf '%s"%s"' "$sep" "$n"
    sep=", "
  done <<<"$names"
  printf ']'
done
printf '\n}\n'
