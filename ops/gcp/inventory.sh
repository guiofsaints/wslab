#!/usr/bin/env bash
# Read-only inventory of the locked project, by OpenTofu resource type
# (RDV2-WS-P07 T07.0/T07.7). Any failed listing (403, disabled API) aborts:
# an error is never read as an empty inventory. Output: JSON on stdout.
#   ops/gcp/inventory.sh > artifacts/private/gcp/before-inventory.json
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target >&2

P=$RDV2_PROJECT_ID
api_enabled() {
  gcloud services list --enabled --project="$P" --filter="config.name=$1" --format='value(config.name)' | grep -qx "$1"
}

# type|required API|list command (names, one per line)
specs=(
  "google_compute_network|compute.googleapis.com|gcloud compute networks list --project=$P --format=value(name)"
  "google_compute_subnetwork|compute.googleapis.com|gcloud compute networks subnets list --project=$P --format=value(name)"
  "google_compute_router|compute.googleapis.com|gcloud compute routers list --project=$P --format=value(name)"
  "google_compute_global_address|compute.googleapis.com|gcloud compute addresses list --global --project=$P --format=value(name)"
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

printf '{\n  "_meta": ["%s", "%s", "%s"]' "$P" "$RDV2_PROJECT_NUMBER" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
for s in "${specs[@]}"; do
  IFS='|' read -r type api cmd <<<"$s"
  if ! api_enabled "$api"; then
    # A disabled API cannot hold resources of its type; recorded explicitly.
    printf ',\n  "%s": []' "$type"
    echo "inventory: $type: API $api disabled -> no resources possible" >&2
    continue
  fi
  # shellcheck disable=SC2086 # cmd is a fixed spec above
  names=$($cmd) || rdv2_die "listing $type failed; inventory incomplete"
  printf ',\n  "%s": [' "$type"
  sep=""
  while read -r n; do
    [[ -z $n ]] && continue
    [[ $n =~ ^[A-Za-z0-9._@-]+$ ]] || rdv2_die "unexpected name in $type listing"
    printf '%s"%s"' "$sep" "$n"
    sep=", "
  done <<<"$names"
  printf ']'
done
printf '\n}\n'
