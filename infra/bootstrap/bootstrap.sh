#!/usr/bin/env bash
# RDV2 cloud-study bootstrap (RDV2-WS-P07 T07.1, ADR-0012/0015).
# Idempotent and guarded: creates only the OpenTofu state bucket and enables
# the APIs OpenTofu needs before `tofu init`. Never creates a project, never
# changes billing, IAM policy, org policy or any pre-existing resource.
#   infra/bootstrap/bootstrap.sh            # check, then create what is missing
#   infra/bootstrap/bootstrap.sh --check    # read-only
set -euo pipefail
# shellcheck source=../../ops/gcp/lib.sh
source "$(dirname "$0")/../../ops/gcp/lib.sh"

mode=${1:-apply}
[[ $mode == apply || $mode == --check ]] || rdv2_die "usage: bootstrap.sh [--check]"

rdv2_load_lock
rdv2_guard_target
rdv2_guard_billing

# 1. APIs needed before init (additive; never disabled by RDV2).
for api in serviceusage.googleapis.com cloudresourcemanager.googleapis.com storage.googleapis.com; do
  if gcloud services list --enabled --project="$RDV2_PROJECT_ID" --filter="config.name=$api" --format='value(config.name)' | grep -qx "$api"; then
    rdv2_log "api $api: already enabled"
  elif [[ $mode == --check ]]; then
    rdv2_log "api $api: would enable"
  else
    rdv2_log "api $api: enabling (additive)"
    gcloud services enable "$api" --project="$RDV2_PROJECT_ID"
  fi
done

# 2. State bucket: adopt only if it carries this study's owner token.
bucket="gs://$RDV2_STATE_BUCKET"
if gcloud storage buckets describe "$bucket" --format='value(name)' >/dev/null 2>&1; then
  token=$(gcloud storage buckets describe "$bucket" --format='value(labels.owner-token)')
  # The project number is a field of the API resource only (--raw); the
  # default output of this command does not carry it.
  proj=$(gcloud storage buckets describe "$bucket" --raw --format='value(projectNumber)')
  [[ $token == "$RDV2_OWNER_TOKEN" && $proj == "$RDV2_PROJECT_NUMBER" ]] \
    || rdv2_die "$bucket exists without this study's owner token/project: collision, refusing"
  rdv2_log "state bucket $bucket: present and owned"
elif [[ $mode == --check ]]; then
  rdv2_log "state bucket $bucket: would create"
else
  rdv2_log "state bucket $bucket: creating"
  gcloud storage buckets create "$bucket" --project="$RDV2_PROJECT_ID" --location="$RDV2_REGION" \
    --default-storage-class=STANDARD --uniform-bucket-level-access --public-access-prevention
  lifecycle=$(mktemp)
  trap 'rm -f "$lifecycle"' EXIT
  # Finite state history: noncurrent versions kept 30 days, at most 50.
  printf '%s\n' '{"rule":[{"action":{"type":"Delete"},"condition":{"isLive":false,"daysSinceNoncurrentTime":30}},{"action":{"type":"Delete"},"condition":{"isLive":false,"numNewerVersions":50}}]}' >"$lifecycle"
  gcloud storage buckets update "$bucket" --versioning \
    --update-labels="study=rdv2,owner=rdv2-lab,owner-token=$RDV2_OWNER_TOKEN,purpose=tfstate" \
    --lifecycle-file="$lifecycle"
fi
[[ $mode == --check ]] || gcloud storage buckets describe "$bucket" \
  --format='yaml(name,location,uniform_bucket_level_access,public_access_prevention,versioning_enabled,labels)'
rdv2_log "bootstrap $mode: done"
