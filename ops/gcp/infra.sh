#!/usr/bin/env bash
# Guarded OpenTofu wrapper for the WSLAB cloud study (WSLAB-P07 T07.1).
#   ops/gcp/infra.sh init
#   ops/gcp/infra.sh plan                 saved plan + policy check (no changes)
#   ops/gcp/infra.sh apply PLAN=<file>    apply exactly one reviewed saved plan
#   ops/gcp/infra.sh verify               second plan must show no changes
# The first apply only creates. A later change of an owned resource needs
# WSLAB_ALLOW_UPDATE=1 on both plan and apply; replacements, deletions and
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
    *) wslab_die "unknown argument $a" ;;
  esac
done

TF_DIR=$WSLAB_ROOT/infra/gcp/study
mkdir -p "$WSLAB_PRIVATE/plans"
chmod 700 "$WSLAB_PRIVATE" 2>/dev/null || true
VARS=$WSLAB_PRIVATE/study.tfvars.json
INVENTORY=$WSLAB_PRIVATE/before-inventory.json

wslab_load_lock
wslab_guard_target
export TF_IN_AUTOMATION=1 TF_INPUT=0
GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$WSLAB_OPERATOR")
export GOOGLE_OAUTH_ACCESS_TOKEN

tofu_() { tofu -chdir="$TF_DIR" "$@"; }

write_vars() {
  wslab_infra tfvars -lock "$WSLAB_LOCK" -iap-admin "${WSLAB_IAP_ADMINS:-user:$WSLAB_OPERATOR}" -out "$VARS"
}

check_plan() { # $1 = binary plan
  local json=${1%.tfplan}.json
  tofu_ show -json "$1" >"$json"
  chmod 600 "$json"
  [[ -f $INVENTORY ]] || wslab_die "missing before-inventory $INVENTORY (preflight record); refusing to check a plan blind"
  wslab_infra check-plan -lock "$WSLAB_LOCK" -plan "$json" -inventory "$INVENTORY" ${WSLAB_ALLOW_UPDATE:+-allow-update}
}

case $cmd in
  init)
    write_vars
    tofu_ init -input=false \
      -backend-config="bucket=$WSLAB_STATE_BUCKET" -backend-config="prefix=$WSLAB_STATE_PREFIX" \
      ${WSLAB_LOCKFILE_MODE:+-lockfile=$WSLAB_LOCKFILE_MODE}
    tofu_ validate
    ;;
  plan)
    wslab_guard_billing
    [[ -f $INVENTORY ]] || wslab_die "missing before-inventory $INVENTORY (preflight record); refusing to plan blind"
    write_vars
    out=$WSLAB_PRIVATE/plans/$(date -u +%Y%m%dT%H%M%SZ).tfplan
    tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -out="$out"
    check_plan "$out"
    echo "reviewed plan: $out"
    ;;
  apply)
    [[ -n ${plan_file:-} && -f $plan_file ]] || wslab_die "apply needs PLAN=<saved plan file>"
    [[ $plan_file == "$(realpath -m "$WSLAB_PRIVATE")"/* ]] || wslab_die "the plan must be a file under $WSLAB_PRIVATE (its JSON is written beside it)"
    wslab_guard_billing
    age=$(( $(date +%s) - $(stat -c %Y "$plan_file" 2>/dev/null || stat -f %m "$plan_file") ))
    (( age < 3600 )) || wslab_die "plan is older than 60 minutes; plan again"
    check_plan "$plan_file"
    # OpenTofu itself refuses a saved plan whose state changed since planning.
    tofu_ apply -input=false -lock-timeout=60s "$plan_file"
    ;;
  verify)
    write_vars
    set +e
    tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -detailed-exitcode >"$WSLAB_PRIVATE/verify-plan.txt" 2>&1
    rc=$?
    set -e
    case $rc in
      0) echo "second plan: no changes" ;;
      2) tail -n 40 "$WSLAB_PRIVATE/verify-plan.txt"; wslab_die "second plan shows changes" ;;
      *) tail -n 40 "$WSLAB_PRIVATE/verify-plan.txt"; wslab_die "plan failed (exit $rc)" ;;
    esac
    tofu_ state list
    ;;
  *) wslab_die "usage: infra.sh init|plan|apply PLAN=<file>|verify" ;;
esac
