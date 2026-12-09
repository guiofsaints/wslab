#!/usr/bin/env bash
# Guarded OpenTofu wrapper for the RDV2 cloud study (RDV2-WS-P07 T07.1).
#   ops/gcp/infra.sh init
#   ops/gcp/infra.sh plan                 saved plan + policy check (no changes)
#   ops/gcp/infra.sh apply PLAN=<file>    apply exactly one reviewed saved plan
#   ops/gcp/infra.sh verify               second plan must show no changes
# The first apply only creates. A later change of an owned resource needs
# RDV2_ALLOW_UPDATE=1 on both plan and apply; replacements, deletions and
# imports are refused either way.
# Plans, plan JSON and tfvars stay in artifacts/private/gcp (never committed);
# a PLAN= path must be inside that directory.
# Credentials: a short-lived access token of the guarded gcloud account,
# held only in this process's environment.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

cmd=${1:-}
shift || true
for a in "$@"; do
  case $a in
    # Absolute: tofu runs with -chdir into the module directory.
    PLAN=*) plan_file=$(realpath -m "${a#PLAN=}") ;;
    *) rdv2_die "unknown argument $a" ;;
  esac
done

TF_DIR=$RDV2_ROOT/infra/gcp/study
mkdir -p "$RDV2_PRIVATE/plans"
chmod 700 "$RDV2_PRIVATE" 2>/dev/null || true
VARS=$RDV2_PRIVATE/study.tfvars.json
INVENTORY=$RDV2_PRIVATE/before-inventory.json

rdv2_load_lock
rdv2_guard_target
export TF_IN_AUTOMATION=1 TF_INPUT=0
GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$RDV2_OPERATOR")
export GOOGLE_OAUTH_ACCESS_TOKEN

tofu_() { tofu -chdir="$TF_DIR" "$@"; }

write_vars() {
  rdv2_infra tfvars -lock "$RDV2_LOCK" -iap-admin "${RDV2_IAP_ADMINS:-user:$RDV2_OPERATOR}" -out "$VARS"
}

check_plan() { # $1 = binary plan
  local json=${1%.tfplan}.json
  tofu_ show -json "$1" >"$json"
  chmod 600 "$json"
  [[ -f $INVENTORY ]] || rdv2_die "missing before-inventory $INVENTORY (preflight record); refusing to check a plan blind"
  rdv2_infra check-plan -lock "$RDV2_LOCK" -plan "$json" -inventory "$INVENTORY" ${RDV2_ALLOW_UPDATE:+-allow-update}
}

case $cmd in
  init)
    write_vars
    tofu_ init -input=false \
      -backend-config="bucket=$RDV2_STATE_BUCKET" -backend-config="prefix=$RDV2_STATE_PREFIX" \
      ${RDV2_LOCKFILE_MODE:+-lockfile=$RDV2_LOCKFILE_MODE}
    tofu_ validate
    ;;
  plan)
    rdv2_guard_billing
    [[ -f $INVENTORY ]] || rdv2_die "missing before-inventory $INVENTORY (preflight record); refusing to plan blind"
    write_vars
    out=$RDV2_PRIVATE/plans/$(date -u +%Y%m%dT%H%M%SZ).tfplan
    tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -out="$out"
    check_plan "$out"
    echo "reviewed plan: $out"
    ;;
  apply)
    [[ -n ${plan_file:-} && -f $plan_file ]] || rdv2_die "apply needs PLAN=<saved plan file>"
    [[ $plan_file == "$(realpath -m "$RDV2_PRIVATE")"/* ]] || rdv2_die "the plan must be a file under $RDV2_PRIVATE (its JSON is written beside it)"
    rdv2_guard_billing
    age=$(( $(date +%s) - $(stat -c %Y "$plan_file" 2>/dev/null || stat -f %m "$plan_file") ))
    (( age < 3600 )) || rdv2_die "plan is older than 60 minutes; plan again"
    check_plan "$plan_file"
    # OpenTofu itself refuses a saved plan whose state changed since planning.
    tofu_ apply -input=false -lock-timeout=60s "$plan_file"
    ;;
  verify)
    write_vars
    set +e
    tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -detailed-exitcode >"$RDV2_PRIVATE/verify-plan.txt" 2>&1
    rc=$?
    set -e
    case $rc in
      0) echo "second plan: no changes" ;;
      2) tail -n 40 "$RDV2_PRIVATE/verify-plan.txt"; rdv2_die "second plan shows changes" ;;
      *) tail -n 40 "$RDV2_PRIVATE/verify-plan.txt"; rdv2_die "plan failed (exit $rc)" ;;
    esac
    tofu_ state list
    ;;
  *) rdv2_die "usage: infra.sh init|plan|apply PLAN=<file>|verify" ;;
esac
