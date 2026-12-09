#!/usr/bin/env bash
# Guarded disposal of the RDV2 cloud study (RDV2-WS-P07 T07.7, ADR-0015).
#
#   ops/gcp/destroy.sh plan
#       Read-only: saved destroy plan + destroy policy check, plus the list
#       of study objects outside OpenTofu state (Gateway-created load
#       balancer parts, PVC disks, the Argo CD deploy key, the state bucket).
#
#   ops/gcp/destroy.sh study PLAN=<reviewed destroy plan> CONFIRM=<projectId>/<projectNumber>/<ownerToken>
#       Destructive. Only on the owner's explicit request. Steps:
#         1. Kubernetes teardown: Argo CD applications, Gateways, routes and
#            PVCs are deleted so their controllers remove load balancer parts
#            and persistent disks; waits until none remain.
#         2. Unprotect: a plan whose only change is the cluster's
#            deletion_protection true->false (check-unprotect), applied.
#         3. Destroy: a fresh destroy plan must delete exactly the resource
#            addresses of the reviewed PLAN and pass check-destroy.
#         4. Residue: after-inventory compared with the before-inventory and
#            the out-of-state listing; anything left is reported and fails.
#         5. The Argo CD deploy key recorded by cluster-bootstrap is removed.
#       Never touched: the project, billing, the parent domain tmp.site, the
#       Vercel NS records (owner removes them), APIs (never disabled), any
#       resource in the before-inventory, the state bucket (kept with the
#       empty state; its removal is a separate owner step).
#       EMPTY_BACKUPS=1 also deletes the backup bucket's objects (otherwise a
#       non-empty bucket stops the destroy: force_destroy is false).
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

cmd=${1:-}
shift || true
for a in "$@"; do
  case $a in
    PLAN=*) plan_file=${a#PLAN=} ;;
    CONFIRM=*) confirm=${a#CONFIRM=} ;;
    EMPTY_BACKUPS=1) empty_backups=1 ;;
    *) rdv2_die "unknown argument $a" ;;
  esac
done

TF_DIR=$RDV2_ROOT/infra/gcp/study
VARS=$RDV2_PRIVATE/study.tfvars.json
INVENTORY=$RDV2_PRIVATE/before-inventory.json
OUT=$RDV2_PRIVATE/destroy
mkdir -p "$OUT"
chmod 700 "$RDV2_PRIVATE" "$OUT" 2>/dev/null || true

rdv2_load_lock
rdv2_guard_target
[[ -f $INVENTORY ]] || rdv2_die "missing before-inventory $INVENTORY; refusing to destroy blind"
export TF_IN_AUTOMATION=1 TF_INPUT=0
GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$RDV2_OPERATOR")
export GOOGLE_OAUTH_ACCESS_TOKEN
P=$RDV2_PROJECT_ID
tofu_() { tofu -chdir="$TF_DIR" "$@"; }
write_vars() { rdv2_infra tfvars -lock "$RDV2_LOCK" -iap-admin "${RDV2_IAP_ADMINS:-user:$RDV2_OPERATOR}" -out "$VARS"; }

check() { # mode binary-plan
  local json=${2%.tfplan}.json
  tofu_ show -json "$2" >"$json"
  chmod 600 "$json"
  rdv2_infra "$1" -lock "$RDV2_LOCK" -plan "$json" -inventory "$INVENTORY"
}
addresses() { tofu_ show -json "$1" | jq -r '.resource_changes[] | select(.mode=="managed") | .address' | sort; }

# Study objects created by controllers or scripts, not by OpenTofu.
out_of_state() {
  local f
  for f in forwarding-rules target-https-proxies target-http-proxies url-maps backend-services health-checks; do
    gcloud compute "$f" list --global --project="$P" --filter='name~^gkegw1-' --format="value(name)" | sed "s|^|compute $f: |"
  done
  gcloud compute network-endpoint-groups list --project="$P" --filter='network~/rdv2-vpc$' --format='value(name)' | sed 's|^|compute network-endpoint-groups: |'
  gcloud compute disks list --project="$P" --filter='name~^pvc- AND description~rdv2-' --format='value(name)' | sed 's|^|compute disks: |'
  gcloud compute firewall-rules list --project="$P" --filter='network~/rdv2-vpc$' --format='value(name)' | sed 's|^|compute firewall-rules: |'
  [[ -s $RDV2_PRIVATE/deploy-key.record ]] && sed -n 's/^deploy_key_title=/github deploy key: /p' "$RDV2_PRIVATE/deploy-key.record"
  echo "kept: state bucket gs://$RDV2_STATE_BUCKET (owner step)"
  echo "kept: Vercel NS records for the rdv2 label of tmp.site (owner step)"
  return 0
}

case $cmd in
  plan)
    write_vars
    out=$OUT/destroy-$(date -u +%Y%m%dT%H%M%SZ).tfplan
    tofu_ plan -destroy -input=false -lock-timeout=60s -var-file="$VARS" -out="$out" >"$OUT/plan.txt"
    check check-destroy "$out"
    addresses "$out" >"${out%.tfplan}.addresses"
    out_of_state >"$OUT/out-of-state.txt"
    echo "destroy plan: $out ($(wc -l <"${out%.tfplan}.addresses") resources)"
    echo "outside state:"; cat "$OUT/out-of-state.txt"
    ;;
  study)
    [[ -n ${plan_file:-} && -f $plan_file && -f ${plan_file%.tfplan}.addresses ]] || rdv2_die "study needs PLAN=<reviewed destroy plan from 'destroy.sh plan'>"
    [[ ${confirm:-} == "$RDV2_PROJECT_ID/$RDV2_PROJECT_NUMBER/$RDV2_OWNER_TOKEN" ]] ||
      rdv2_die "CONFIRM must be exactly <projectId>/<projectNumber>/<ownerToken> of the target lock"
    age=$(( $(date +%s) - $(stat -c %Y "$plan_file" 2>/dev/null || stat -f %m "$plan_file") ))
    (( age < 3600 )) || rdv2_die "reviewed destroy plan is older than 60 minutes; run destroy.sh plan again"
    check check-destroy "$plan_file"

    rdv2_log "1/5 Kubernetes teardown"
    export KUBECONFIG=$RDV2_PRIVATE/kubeconfig
    if gcloud container clusters describe rdv2-study --project="$P" --location="$RDV2_ZONE" --format='value(name)' >/dev/null 2>&1; then
      gcloud container clusters get-credentials rdv2-study --project="$P" --location="$RDV2_ZONE" --dns-endpoint >/dev/null
      [[ $(kubectl config current-context) == "gke_${P}_${RDV2_ZONE}_rdv2-study" ]] || rdv2_die "unexpected kube context"
      kubectl -n argocd delete application rdv2-platform-root --ignore-not-found --wait=true --timeout=10m
      kubectl -n argocd delete applications --all --wait=true --timeout=15m
      kubectl delete gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io --all-namespaces --all --wait=true --timeout=10m
      kubectl delete pvc --all-namespaces --all --wait=true --timeout=10m
      for _ in $(seq 1 60); do
        left=$(out_of_state | grep -E '^compute (forwarding-rules|target-https-proxies|url-maps|backend-services|network-endpoint-groups|disks):' || true)
        [[ -z $left ]] && break
        sleep 20
      done
      [[ -z ${left:-} ]] || { echo "$left"; rdv2_die "controller-created resources remain after 20 minutes; not destroying under them"; }
    fi

    if [[ ${empty_backups:-} == 1 ]]; then
      rdv2_log "emptying gs://rdv2-$RDV2_PROJECT_NUMBER-backups (EMPTY_BACKUPS=1)"
      gcloud storage rm --recursive --all-versions "gs://rdv2-$RDV2_PROJECT_NUMBER-backups/**" || true
    fi

    rdv2_log "2/5 unprotect the cluster"
    write_vars
    if tofu_ state list | grep -qx 'google_container_cluster.study'; then
      unp=$OUT/unprotect-$(date -u +%Y%m%dT%H%M%SZ).tfplan
      set +e
      tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -var cluster_deletion_protection=false -detailed-exitcode -out="$unp" >"$OUT/unprotect.txt"
      rc=$?
      set -e
      case $rc in
        0) rdv2_log "cluster already unprotected" ;;
        2) check check-unprotect "$unp"; tofu_ apply -input=false -lock-timeout=60s "$unp" ;;
        *) rdv2_die "unprotect plan failed (exit $rc)" ;;
      esac
    fi

    rdv2_log "3/5 destroy"
    fin=$OUT/destroy-final-$(date -u +%Y%m%dT%H%M%SZ).tfplan
    tofu_ plan -destroy -input=false -lock-timeout=60s -var-file="$VARS" -var cluster_deletion_protection=false -out="$fin" >"$OUT/final-plan.txt"
    check check-destroy "$fin"
    diff <(addresses "$fin") "${plan_file%.tfplan}.addresses" >/dev/null ||
      rdv2_die "the destroy set changed since the reviewed plan; review a new plan"
    tofu_ apply -input=false -lock-timeout=60s "$fin"

    rdv2_log "4/5 residue"
    "$RDV2_ROOT/ops/gcp/inventory.sh" >"$OUT/after-inventory.json"
    residue=$(jq -r --slurpfile b "$INVENTORY" 'to_entries[] | select(.key != "_meta") | .key as $t | .value[] | select(. as $n | ($b[0][$t] // []) | index($n) | not) | "\($t): \(.)"' "$OUT/after-inventory.json")
    residue+=$(out_of_state | grep -Ev '^(kept|github deploy key):' || true)
    tofu_ state list >"$OUT/state-after.txt" || true

    rdv2_log "5/5 deploy key"
    if [[ -s $RDV2_PRIVATE/deploy-key.record ]]; then
      id=$(sed -n 's/^deploy_key_id=//p' "$RDV2_PRIVATE/deploy-key.record")
      title=$(sed -n 's/^deploy_key_title=//p' "$RDV2_PRIVATE/deploy-key.record")
      got=$(gh api "repos/$RDV2_REPOSITORY/keys/$id" --jq .title 2>/dev/null || true)
      if [[ $got == "$title" ]]; then
        gh api -X DELETE "repos/$RDV2_REPOSITORY/keys/$id" && rdv2_log "deploy key $title removed"
      else
        rdv2_log "deploy key $id not found or retitled ($got); left untouched"
      fi
    fi

    if [[ -n $residue || -s $OUT/state-after.txt ]]; then
      echo "$residue"; cat "$OUT/state-after.txt"
      rdv2_die "residue remains; see $OUT"
    fi
    echo "destroy-study: no study resource remains outside the kept items (state bucket, Vercel NS records)"
    ;;
  *) rdv2_die "usage: destroy.sh plan | study PLAN=<file> CONFIRM=<projectId>/<projectNumber>/<ownerToken> [EMPTY_BACKUPS=1]" ;;
esac
