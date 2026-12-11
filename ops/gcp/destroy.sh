#!/usr/bin/env bash
# Guarded disposal of the WSLAB cloud study (WSLAB-P07 T07.7, ADR-0015).
#
#   ops/gcp/destroy.sh plan
#       Read-only: saved destroy plan + destroy policy check, plus the list
#       of study objects outside OpenTofu state (Gateway-created load
#       balancer parts, PVC disks, the Argo CD deploy key, the state bucket).
#
#   ops/gcp/destroy.sh study PLAN=<reviewed destroy plan> CONFIRM=<projectId>/<projectNumber>/<ownerToken>
#       Destructive. Only on the owner's explicit request. Steps:
#         0. Gates, before anything is deleted: the reviewed plan passes
#            check-destroy, a fresh destroy plan deletes exactly the same
#            addresses, and the backup bucket is empty or EMPTY_BACKUPS=1.
#         1. Kubernetes teardown: Argo CD applications (reconciliation stops;
#            they do not cascade), Gateways and routes, then the wslab-*
#            namespaces with their workloads and volume claims, so that the
#            controllers remove load balancer parts and persistent disks;
#            waits until none remain.
#         2. Unprotect: a plan whose only change is the cluster's
#            deletion_protection true->false (check-unprotect), applied.
#         3. Destroy: the destroy plan is made again, must still delete
#            exactly the reviewed addresses and pass check-destroy.
#         4. Residue: anything named wslab-* that the after-inventory still
#            lists and the before-inventory does not, and any controller
#            object left, fails the run. Other names that are new since the
#            before-inventory are printed for the owner: the study module
#            cannot create a name without the wslab prefix.
#         5. The Argo CD deploy key recorded by cluster-bootstrap is removed.
#       Never touched: the project, billing, the parent domain tmp.site, the
#       Vercel NS records (owner removes them), APIs (never disabled), any
#       resource in the before-inventory, the state bucket (kept with the
#       empty state; its removal is a separate owner step).
#       EMPTY_BACKUPS=1 also deletes the backup bucket's objects, the
#       admission ledger included (otherwise a non-empty bucket stops the
#       run at step 0: force_destroy is false).
#       A failed listing or read stops the run; it is never taken as
#       "nothing there". Load balancer parts are listed by the Gateway
#       controller's name prefix for the whole project, so a Gateway of
#       another cluster in this project also stops the run until reviewed.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

cmd=${1:-}
shift || true
for a in "$@"; do
  case $a in
    # Absolute: tofu runs with -chdir into the module directory.
    PLAN=*) plan_file=$(realpath -m "${a#PLAN=}") ;;
    CONFIRM=*) confirm=${a#CONFIRM=} ;;
    EMPTY_BACKUPS=1) empty_backups=1 ;;
    *) wslab_die "unknown argument $a" ;;
  esac
done

TF_DIR=$WSLAB_ROOT/infra/gcp/study
VARS=$WSLAB_PRIVATE/study.tfvars.json
INVENTORY=$WSLAB_PRIVATE/before-inventory.json
OUT=$WSLAB_PRIVATE/destroy
mkdir -p "$OUT"
chmod 700 "$WSLAB_PRIVATE" "$OUT" 2>/dev/null || true

wslab_load_lock
wslab_guard_target
[[ -f $INVENTORY ]] || wslab_die "missing before-inventory $INVENTORY; refusing to destroy blind"
export TF_IN_AUTOMATION=1 TF_INPUT=0
# Short-lived; taken again before each OpenTofu step of a long run.
fresh_token() {
  GOOGLE_OAUTH_ACCESS_TOKEN=$(gcloud auth print-access-token --account="$WSLAB_OPERATOR") || wslab_die "cannot get an access token"
  export GOOGLE_OAUTH_ACCESS_TOKEN
}
fresh_token
P=$WSLAB_PROJECT_ID
BACKUPS=gs://wslab-$WSLAB_PROJECT_NUMBER-backups
tofu_() { tofu -chdir="$TF_DIR" "$@"; }
write_vars() { wslab_infra tfvars -lock "$WSLAB_LOCK" -iap-admin "${WSLAB_IAP_ADMINS:-user:$WSLAB_OPERATOR}" -out "$VARS"; }

check() { # mode binary-plan
  local json=${2%.tfplan}.json
  tofu_ show -json "$2" >"$json"
  chmod 600 "$json"
  wslab_infra "$1" -lock "$WSLAB_LOCK" -plan "$json" -inventory "$INVENTORY"
}
addresses() {
  local json
  json=$(tofu_ show -json "$1") || return 1
  jq -r '.resource_changes[] | select(.mode=="managed") | .address' <<<"$json" | tr -d '\r' | sort
}

# Study objects created by controllers or scripts, not by OpenTofu. Returns
# non-zero when any listing fails; callers stop on that.
out_of_state() {
  local kind names
  listed() { # label, then the gcloud listing
    local label=$1
    shift
    names=$("$@") || return 1
    if [[ -n $names ]]; then sed "s|^|$label: |" <<<"$names"; fi
  }
  for kind in forwarding-rules target-https-proxies target-http-proxies url-maps backend-services health-checks; do
    listed "compute $kind" gcloud compute "$kind" list --global --project="$P" --filter='name~^gkegw1-' --format='value(name)' || return 1
  done
  listed "compute network-endpoint-groups" gcloud compute network-endpoint-groups list --project="$P" --filter='network~/wslab-vpc$' --format='value(name)' || return 1
  listed "compute disks" gcloud compute disks list --project="$P" --filter='name~^pvc- AND description~wslab-' --format='value(name)' || return 1
  listed "compute firewall-rules" gcloud compute firewall-rules list --project="$P" --filter='network~/wslab-vpc$' --format='value(name)' || return 1
  if [[ -s $WSLAB_PRIVATE/deploy-key.record ]]; then
    sed -n 's/^deploy_key_title=/github deploy key: /p' "$WSLAB_PRIVATE/deploy-key.record"
  fi
  echo "kept: state bucket gs://$WSLAB_STATE_BUCKET (owner step)"
  echo "kept: Vercel NS records for the wslab label of tmp.site (owner step)"
}
controller_left() { # the controller-made objects that must be gone before the cluster is
  local all
  all=$(out_of_state) || return 1
  grep -E '^compute (forwarding-rules|target-https-proxies|target-http-proxies|url-maps|backend-services|health-checks|network-endpoint-groups|disks):' <<<"$all" || true
}

case $cmd in
  plan)
    write_vars
    out=$OUT/destroy-$(date -u +%Y%m%dT%H%M%SZ).tfplan
    tofu_ plan -destroy -input=false -lock-timeout=60s -var-file="$VARS" -out="$out" >"$OUT/plan.txt"
    check check-destroy "$out"
    addresses "$out" >"${out%.tfplan}.addresses" || wslab_die "cannot read the destroy plan"
    out_of_state >"$OUT/out-of-state.txt" || wslab_die "a listing of objects outside state failed"
    echo "destroy plan: $out ($(wc -l <"${out%.tfplan}.addresses") resources)"
    echo "outside state:"; cat "$OUT/out-of-state.txt"
    ;;
  study)
    [[ -n ${plan_file:-} && -f $plan_file && -f ${plan_file%.tfplan}.addresses ]] || wslab_die "study needs PLAN=<reviewed destroy plan from 'destroy.sh plan'>"
    [[ $plan_file == "$(realpath -m "$OUT")"/* ]] || wslab_die "the plan must be one written by 'destroy.sh plan' under $OUT"
    [[ ${confirm:-} == "$WSLAB_PROJECT_ID/$WSLAB_PROJECT_NUMBER/$WSLAB_OWNER_TOKEN" ]] ||
      wslab_die "CONFIRM must be exactly <projectId>/<projectNumber>/<ownerToken> of the target lock"
    age=$(( $(date +%s) - $(stat -c %Y "$plan_file" 2>/dev/null || stat -f %m "$plan_file") ))
    (( age < 3600 )) || wslab_die "reviewed destroy plan is older than 60 minutes; run destroy.sh plan again"
    check check-destroy "$plan_file"

    wslab_log "0/5 gates (nothing is deleted before they pass)"
    write_vars
    state=$(tofu_ state list) || wslab_die "cannot read the OpenTofu state"
    final_plan() { # a destroy plan that still deletes exactly the reviewed addresses
      local now
      fin=$OUT/destroy-final-$(date -u +%Y%m%dT%H%M%SZ).tfplan
      tofu_ plan -destroy -input=false -lock-timeout=60s -var-file="$VARS" -var cluster_deletion_protection=false -out="$fin" >"$OUT/final-plan.txt"
      check check-destroy "$fin"
      now=$(addresses "$fin") || wslab_die "cannot read the destroy plan"
      diff <(printf '%s\n' "$now") "${plan_file%.tfplan}.addresses" >/dev/null ||
        wslab_die "the destroy set changed since the reviewed plan; review a new plan"
    }
    final_plan
    if grep -qx 'google_storage_bucket.backups' <<<"$state"; then
      objects=$(gcloud storage ls --all-versions "$BACKUPS") || wslab_die "cannot list $BACKUPS"
      [[ -z $objects || ${empty_backups:-} == 1 ]] ||
        wslab_die "$BACKUPS is not empty (backups, evidence or the admission ledger); pass EMPTY_BACKUPS=1 to delete its objects"
    fi
    if [[ -s $WSLAB_PRIVATE/deploy-key.record ]]; then wslab_guard_repository; fi

    wslab_log "1/5 Kubernetes teardown"
    export KUBECONFIG=$WSLAB_PRIVATE/kubeconfig
    # The state says whether the cluster exists; a failed describe is an
    # error, not an absent cluster.
    if grep -qx 'google_container_cluster.study' <<<"$state"; then
      gcloud container clusters describe wslab-study --project="$P" --location="$WSLAB_ZONE" --format='value(name)' >/dev/null ||
        wslab_die "the cluster is in state but cannot be described; not destroying under it"
      gcloud container clusters get-credentials wslab-study --project="$P" --location="$WSLAB_ZONE" --dns-endpoint >/dev/null
      [[ $(kubectl config current-context) == "gke_${P}_${WSLAB_ZONE}_wslab-study" ]] || wslab_die "unexpected kube context"
      kubectl -n argocd delete application wslab-platform-root --ignore-not-found --wait=true --timeout=10m
      kubectl -n argocd delete applications --all --wait=true --timeout=15m
      kubectl delete gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io --all-namespaces --all --wait=true --timeout=10m
      # Workloads go with their namespaces; a claim that a running pod still
      # mounts would never finish deleting.
      all_ns=$(kubectl get namespaces -o name) || wslab_die "cannot list namespaces"
      study_ns=$(grep -E '^namespace/wslab-' <<<"$all_ns" || true)
      if [[ -n $study_ns ]]; then
        # shellcheck disable=SC2086 # one name per word
        kubectl delete $study_ns --wait=true --timeout=15m
      fi
      kubectl delete pvc --all-namespaces --all --wait=true --timeout=10m
      for _ in $(seq 1 60); do
        left=$(controller_left) || wslab_die "cannot list controller-created resources"
        [[ -z $left ]] && break
        sleep 20
      done
      [[ -z ${left:-} ]] || { echo "$left"; wslab_die "controller-created resources remain after 20 minutes; not destroying under them"; }
    fi

    if [[ ${empty_backups:-} == 1 && -n ${objects:-} ]]; then
      wslab_log "emptying $BACKUPS (EMPTY_BACKUPS=1)"
      gcloud storage rm --recursive --all-versions "$BACKUPS/**"
    fi

    wslab_log "2/5 unprotect the cluster"
    fresh_token
    if grep -qx 'google_container_cluster.study' <<<"$state"; then
      unp=$OUT/unprotect-$(date -u +%Y%m%dT%H%M%SZ).tfplan
      set +e
      tofu_ plan -input=false -lock-timeout=60s -var-file="$VARS" -var cluster_deletion_protection=false -detailed-exitcode -out="$unp" >"$OUT/unprotect.txt"
      rc=$?
      set -e
      case $rc in
        0) wslab_log "cluster already unprotected" ;;
        2) check check-unprotect "$unp"; tofu_ apply -input=false -lock-timeout=60s "$unp" ;;
        *) wslab_die "unprotect plan failed (exit $rc)" ;;
      esac
    fi

    wslab_log "3/5 destroy"
    fresh_token
    final_plan
    tofu_ apply -input=false -lock-timeout=60s "$fin"

    wslab_log "4/5 residue"
    "$WSLAB_ROOT/ops/gcp/inventory.sh" >"$OUT/after-inventory.json"
    # New since the before-inventory, by type. A type the before-inventory
    # could not list (null) is not compared; the state bucket is kept.
    new_names=$(jq -r --slurpfile b "$INVENTORY" --arg keep "$WSLAB_STATE_BUCKET" '
      to_entries[] | select(.key != "_meta" and .value != null) | .key as $t
      | select($b[0][$t] != null or ($b[0] | has($t) | not))
      | .value[] | select(. != $keep) | select(. as $n | ($b[0][$t] // []) | index($n) | not)
      | "\($t): \(.)"' "$OUT/after-inventory.json") || wslab_die "cannot compare the inventories"
    residue=$(grep -E '^[a-z_]+: wslab' <<<"$new_names" || true)
    foreign=$(grep -Ev '^[a-z_]+: wslab' <<<"$new_names" | sed '/^$/d' || true)
    outside=$(out_of_state) || wslab_die "a listing of objects outside state failed"
    left=$(grep -Ev '^(kept|github deploy key):' <<<"$outside" || true)
    state_after=$(tofu_ state list) || wslab_die "cannot read the state after the destroy"

    wslab_log "5/5 deploy key"
    if [[ -s $WSLAB_PRIVATE/deploy-key.record ]]; then
      id=$(sed -n 's/^deploy_key_id=//p' "$WSLAB_PRIVATE/deploy-key.record")
      title=$(sed -n 's/^deploy_key_title=//p' "$WSLAB_PRIVATE/deploy-key.record")
      keys=$(gh api "repos/$WSLAB_REPOSITORY/keys" --jq '.[] | "\(.id) \(.title)"') || wslab_die "cannot list the deploy keys of $WSLAB_REPOSITORY"
      if grep -qxF -- "$id $title" <<<"$keys"; then
        gh api -X DELETE "repos/$WSLAB_REPOSITORY/keys/$id"
        wslab_log "deploy key $title removed"
      else
        wslab_log "deploy key $id ($title) is not registered any more; nothing to remove"
      fi
    fi

    if [[ -n $foreign ]]; then
      echo "new since the before-inventory, not named wslab-* (not created by the study module; owner review):"
      echo "$foreign"
    fi
    if [[ -n $residue || -n $left || -n $state_after ]]; then
      printf '%s\n' "$residue" "$left" "$state_after" | sed '/^$/d'
      wslab_die "residue remains; see $OUT"
    fi
    echo "destroy-study: no study resource remains outside the kept items (state bucket, Vercel NS records)"
    ;;
  *) wslab_die "usage: destroy.sh plan | study PLAN=<file> CONFIRM=<projectId>/<projectNumber>/<ownerToken> [EMPTY_BACKUPS=1]" ;;
esac
