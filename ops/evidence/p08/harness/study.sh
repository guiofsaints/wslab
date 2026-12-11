#!/usr/bin/env bash
# WSLAB-P08 checks of the study as a whole, all read-only:
#
#   study.sh target         P08-C03 (target, identity, owned inventory and
#                           admission), P08-C04 (no infrastructure drift),
#                           P08-C11 (keyless federation, no branch-to-platform
#                           or cross-environment authority)
#   study.sh poller         P08-C16: the scheduled poller and the events it
#                           applied for pull request 36 and the head of main
#   study.sh finops         P08-C49: resource and usage inventory against the
#                           P07 baseline (the cost estimate is written from it
#                           in finops/)
#   study.sh destroy-plan   P08-C50: `make destroy-plan` (read-only) with its
#                           policy check, exclusions and outside-state list
#
# Nothing here mutates the study: the plans are saved under the operator's
# private directory, never applied.
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/study.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"
export WSLAB_PROJECT_ID=$H_PROJECT P08_NAMESPACE=-
PRIV=${WSLAB_PRIVATE:?WSLAB_PRIVATE must name the operator private directory}
export WSLAB_LOCK=${WSLAB_LOCK:-$WSLAB_ROOT/infra/gcp/study/target.lock.json}
# OpenTofu runs from an initialized checkout (the engine's, WSLAB_INFRA_ROOT)
# whose study module must be the same tree as this source's.
INFRA_ROOT=${WSLAB_INFRA_ROOT:-$WSLAB_ROOT}
# Names the platform creates itself when the study enabled its APIs: the
# Compute Engine default service account and the GKE workload identity pool.
PLATFORM_MANAGED="google_service_account $H_NUMBER-compute|google_iam_workload_identity_pool $H_PROJECT.svc.id.goog"
REGION=southamerica-east1 ZONE=southamerica-east1-a
OP=$(jqr -r .operatorAccount "$WSLAB_ROOT/infra/gcp/study/target.lock.json")

# lockenv <command...>: a command with the target lock loaded and guarded.
lockenv() {
  (
    # shellcheck source=../../../../ops/gcp/lib.sh
    source "$WSLAB_ROOT/ops/gcp/lib.sh" && wslab_load_lock && wslab_guard_target >&2 && "$@"
  )
}
# owned: the environments this operator's ledger owns, one per line (id,
# kind, phase, generation, ...), as the poller lists them: the engine reads
# the cluster, so it gets the control plane and the operator's token.
owned() {
  (
    # shellcheck source=../../../../ops/gcp/lib.sh
    source "$WSLAB_ROOT/ops/gcp/lib.sh" && wslab_load_lock && wslab_guard_target >&2 &&
      source "$WSLAB_ROOT/ops/gcp/page-env-lib.sh" && page_env_connect && page_env_token &&
      page_env_lifecycle owned -ledger-dir "$LEDGER"
  ) | tr -d '\r'
}

c03() {
  local f=$OUT/c03-target.txt inv before new acct num ctx adm own
  a_begin "$f"
  acct=$(gc auth list --filter=status:ACTIVE --format='value(account)' | head -1)
  num=$(gc projects describe "$H_PROJECT" --format='value(projectId,projectNumber)')
  ctx=$(kc config current-context)
  inv=$(lockenv bash "$WSLAB_ROOT/ops/gcp/inventory.sh" 2>"$OUT/c03-inventory.err")
  # A failed inventory prints no JSON object: the listing assertion below
  # fails on the placeholder instead of the comparison failing in jq.
  jq -e 'type == "object"' >/dev/null 2>&1 <<<"$inv" || inv='{"_inventory_failed": null}'
  before=$(cat "$PRIV/before-inventory.json")
  echo "$inv" | jqr 'del(._meta)' >"$OUT/c03-inventory.json"
  # Names listed now that the before-inventory does not hold, per type.
  new=$(jq -n --argjson a "$inv" --argjson b "$before" \
    '[$a | to_entries[] | select(.key != "_meta" and .value != null) | .key as $t |
      .value[] | select(($b[$t] // []) | index(.) | not) | "\($t) \(.)"] | .[]' -r | tr -d '\r')
  adm=$(gc storage cat "gs://$H_BUCKET/control/admission-ledger.json")
  own=$(owned 2>>"$OUT/c03-inventory.err")
  {
    echo "# target lock"
    jqr '{projectId, projectNumber, operatorAccount, repositoryKey, region, zone, stateBucket, dnsZone, parentDnsProvider}' \
      "$WSLAB_ROOT/infra/gcp/study/target.lock.json"
    echo "# observed: active account, project id and number, kube context"
    echo "account $acct"
    echo "project $num"
    echo "context $ctx"
    echo "server $(kc config view --minify -o jsonpath='{.clusters[0].cluster.server}')"
    gc container clusters describe wslab-study --zone "$ZONE" --project "$H_PROJECT" \
      --format='value(name,status,currentMasterVersion,currentNodeCount,location)'
    echo "# guard"
    lockenv true 2>&1 | tail -3
    echo "# names now listed that the before-inventory (P07 baseline) does not hold"
    echo "${new:-none}"
    echo "# admission ledger (generation-conditional) and the engine's owned environments"
    jqr -c '{reservations: [.reservations[] | {envId, kind, incarnation, state}], released}' <<<"$adm"
    echo "$own"
  } >>"$f" 2>&1
  a "the target guard accepts the active account and project" lockenv true
  a "the active account is the locked operator" eq "$acct" "$OP"
  a "project id and number from the API are the locked ones" eq "$(tr -s '\t ' ' ' <<<"$num")" "tmp-site 791811745515"
  a "the kube context is the study cluster" has "$ctx" wslab-study
  a "the inventory listed every type (no failed listing)" jq -e 'to_entries | all(.value != null or .key == "_meta")' <<<"$inv"
  echo "# platform-managed (allowed): $PLATFORM_MANAGED" >>"$f"
  a "every name new since the baseline is the study's (wslab prefix) or platform-managed" eq \
    "$(grep -E . <<<"${new:-}" | grep -vxE "$PLATFORM_MANAGED" | grep -cvE '^[a-z_]+ wslab')" 0
  # Permanent main is reserved once (P07) and never listed as owned: the
  # engine lists the ephemeral environments it created.
  a "main's reservation is permanent main's (kind main, active)" eq \
    "$(jqr -r '[.reservations[] | select(.envId == "main") | "\(.kind) \(.state)"] | join(",")' <<<"$adm")" "main active"
  a "permanent main's Application exists" kc -n argocd get application wslab-main-app -o name
  a "every other admission reservation is an environment this ledger owns" eq \
    "$(jqr -r '.reservations[] | select(.kind != "restore" and .kind != "main") | .envId' <<<"$adm" | while read -r e; do awk -v e="$e" '$1 == e {f = 1} END {exit !f}' <<<"$own" || echo "$e"; done | wc -l | tr -d ' ')" 0
  a_end
}

c04() {
  local f=$OUT/c04-drift.txt
  a_begin "$f"
  echo "# study module: this source $(git -C "$WSLAB_ROOT" rev-parse HEAD:infra/gcp/study), OpenTofu checkout $INFRA_ROOT $(git -C "$INFRA_ROOT" rev-parse HEAD:infra/gcp/study)" >>"$f"
  a "OpenTofu runs this source's study module" eq "$(git -C "$INFRA_ROOT" rev-parse HEAD:infra/gcp/study)" "$(git -C "$WSLAB_ROOT" rev-parse HEAD:infra/gcp/study)"
  a "the OpenTofu checkout's module has no local change" git -C "$INFRA_ROOT" diff --quiet HEAD -- infra/gcp/study ops/gcp
  expect_rc 0 c04-infra-verify lockenv bash "$INFRA_ROOT/ops/gcp/infra.sh" verify
  a "the second plan reports no changes" grep -q 'second plan: no changes' "$OUT/c04-infra-verify.log"
  { echo "# state addresses per type"; grep -E '^[a-z_]+\.' "$OUT/c04-infra-verify.log" | cut -d. -f1 | sort | uniq -c; } >>"$f"
  a "the state holds the study's resources" ge "$(grep -cE '^[a-z_]+\.' "$OUT/c04-infra-verify.log")" 70
  a_end
}

c11() {
  local f=$OUT/c11-authority.txt sa keys main_pool prev_pool pol bad sec m
  a_begin "$f"
  keys=$(gc iam service-accounts list --project "$H_PROJECT" --format='value(email)' | while read -r sa; do
    gc iam service-accounts keys list --iam-account "$sa" --project "$H_PROJECT" --managed-by=user --format='value(name.basename())' | sed "s|^|$sa |"
  done)
  main_pool=$(gc iam workload-identity-pools providers list --workload-identity-pool=wslab-github --location=global --project "$H_PROJECT" --format=json)
  prev_pool=$(gc iam workload-identity-pools providers list --workload-identity-pool=wslab-github-preview --location=global --project "$H_PROJECT" --format=json)
  pol=$(gc projects get-iam-policy "$H_PROJECT" --format=json)
  {
    echo "# user-managed service account keys (none expected)"
    echo "${keys:-none}"
    echo "# federation providers: condition and attribute mapping"
    jqr '[.[] | {name: (.name | split("/") | last), attributeCondition, attributeMapping}]' <<<"$main_pool"
    jqr '[.[] | {name: (.name | split("/") | last), attributeCondition, attributeMapping}]' <<<"$prev_pool"
    echo "# Artifact Registry writers"
    for r in wslab wslab-preview; do
      echo "## $r"
      gc artifacts repositories get-iam-policy "$r" --location "$REGION" --project "$H_PROJECT" --format=json | jqr -c '.bindings[]? | {role, members}'
    done
    echo "# project roles of study principals (service accounts, workload identity, federation)"
    jqr -c '[.bindings[] | {role, members: [.members[] | select(test("wslab|principal"))]} | select(.members | length > 0)]' <<<"$pol"
  } >>"$f" 2>&1
  a "no user-managed service account key exists" eq "${keys:-}" ""
  a "main's publisher federation: this repository, main, push or dispatch, its candidate workflow" jq -e \
    'length == 1 and (.[0].attributeCondition | test("1485075807") and test("refs/heads/main") and test("publish-candidate.yml@refs/heads/main"))' <<<"$main_pool"
  a "the preview federation: this repository, dispatch only, the preview workflow on main" jq -e \
    'length == 1 and (.[0].attributeCondition | test("1485075807") and test("workflow_dispatch") and test("publish-preview.yml@refs/heads/main"))' <<<"$prev_pool"
  a "the preview identity cannot write the main registry" eq \
    "$(gc artifacts repositories get-iam-policy wslab --location "$REGION" --project "$H_PROJECT" --format=json | jqr -r '[.bindings[]?.members[] | select(test("wslab-github-preview"))] | length')" 0
  a "the main publisher cannot write the preview registry" eq \
    "$(gc artifacts repositories get-iam-policy wslab-preview --location "$REGION" --project "$H_PROJECT" --format=json | jqr -r '[.bindings[]?.members[] | select(test("workloadIdentityPools/wslab-github/"))] | length')" 0
  a "no study principal holds a primitive or IAM-admin project role" eq \
    "$(jqr -r '[.bindings[] | select(.role | test("roles/(owner|editor|iam\\.|resourcemanager\\.)")) | .members[] | select(test("wslab|principal"))] | length' <<<"$pol")" 0
  a "aiplatform.user is held by main's worker alone" eq \
    "$(jqr -r '[.bindings[] | select(.role == "roles/aiplatform.user") | .members[]] | join(",")' <<<"$pol")" \
    "principal://iam.googleapis.com/projects/791811745515/locations/global/workloadIdentityPools/tmp-site.svc.id.goog/subject/ns/wslab-main/sa/wslab-worker"
  # Every environment secret is readable only by principals of its own
  # namespace (environment secrets are labelled wslab-environment=<id>; main's
  # are named wslab-main-*).
  bad=0
  echo "# environment secret accessors" >>"$f"
  while read -r sec env; do
    [[ -n $sec ]] || continue
    m=$(gc secrets get-iam-policy "$sec" --project "$H_PROJECT" --format=json | jqr -r '[.bindings[]?.members[]] | .[]')
    echo "$sec ($env): $(tr '\n' ' ' <<<"$m")" >>"$f"
    grep -vq "/ns/wslab-$env/" <<<"$m" && bad=$((bad + 1))
  done < <({
    gc secrets list --project "$H_PROJECT" --filter='labels.wslab-environment:*' --format='value(name.basename(),labels.wslab-environment)'
    gc secrets list --project "$H_PROJECT" --filter='name~wslab-main-' --format='value(name.basename())' | sed 's/$/ main/'
  } | sort -u)
  a "every environment secret is readable only from its own namespace" eq "$bad" 0
  a_end
}

c16() {
  local f=$OUT/c16-poller.txt log=$PRIV/env-poller.log task j=$LEDGER/journal.jsonl
  a_begin "$f"
  task=$(schtasks.exe /Query /TN wslab-env-poller /V /FO LIST 2>&1 | tr -d '\r')
  {
    echo "# scheduled task"
    grep -E '^(TaskName|Status|Last Run Time|Last Result|Next Run Time|Repeat: Every|Scheduled Task State|Run As User):' <<<"$task"
    echo "# poller log: the last 12 polls (bounded)"
    grep -E 'poll done|PR #36|main [0-9a-f]{12}|staging|dispose' "$log" | tail -60
    echo "# engine journal: pull request 36 and main candidate events"
    grep -E '"eventId":"(pr36-|candidate-|dispose-)' "$j" | tail -30
  } >>"$f" 2>&1
  a "the task exists and repeats every 5 minutes" has "$(grep -E '^Repeat: Every:' <<<"$task")" "0 Hour(s), 5 Minute(s)"
  a "the task is enabled and its last run succeeded" eq "$(grep -cE '^(Scheduled Task State: +Enabled|Last Result: +0)$' <<<"$task")" 2
  local last
  last=$(grep 'poll done' "$log" | tail -1 | sed -nE 's/^\[([0-9TZ:-]+)\].*/\1/p')
  echo "last poll $last" >>"$f"
  a "a poll completed in the last 15 minutes" ge "$((900 - ($(date -u +%s) - $(date -u -d "${last:-1970-01-01T00:00:00Z}" +%s))))" 0
  a "the poller dispatched a preview publication for pull request 36" grep -q 'PR #36: preview publication of test/wslab-p08-rollout-drill' "$log"
  a "the engine applied a poller push event of pull request 36" grep -qE '"eventId":"pr36-push-[0-9a-f]{12}-g[0-9]+".*"action":"update"' "$j"
  a "the poller staged or skipped each new head of main by its rule" grep -qE 'main [0-9a-f]{12}: (only desired state|no published candidate)|"eventId":"candidate-[0-9a-f]{12}"' <(cat "$log" "$j")
  a_end
}

c49() {
  local f=$OUT/c49-inventory.txt pods pvc disks
  a_begin "$f"
  pods=$(kc get pods -A -o json)
  pvc=$(kc get pvc -A -o json)
  disks=$(gc compute disks list --project "$H_PROJECT" --format=json)
  {
    echo "# node: capacity and allocatable"
    kc get nodes -o json | jqr -c '.items[] | {name: .metadata.name, type: .metadata.labels["node.kubernetes.io/instance-type"], capacity: .status.capacity, allocatable: .status.allocatable}'
    kc top node 2>&1
    echo "# requests and limits of running pods per namespace (cpu m, memory Mi)"
    jqr -r '[.items[] | select(.status.phase == "Running") | {ns: .metadata.namespace, c: [.spec.containers[].resources]}] | group_by(.ns)[] |
      {ns: .[0].ns, pods: length,
       cpu: ([.[].c[].requests.cpu // "0" | if endswith("m") then (.[:-1] | tonumber) else (tonumber * 1000) end] | add),
       mem: ([.[].c[].requests.memory // "0" | if endswith("Mi") then (.[:-2] | tonumber) elif endswith("Gi") then ((.[:-2] | tonumber) * 1024) else 0 end] | add)} |
      "\(.ns)\t\(.pods) pods\tcpu \(.cpu)m\tmemory \(.mem)Mi"' <<<"$pods"
    echo "# dispatcher replicas per environment (scale to zero does not remove the node's cost)"
    kc get deploy -A -l app.kubernetes.io/name=wslab-dispatcher -o jsonpath='{range .items[*]}{.metadata.namespace} {.spec.replicas} {.status.readyReplicas}{"\n"}{end}'
    echo "# persistent volume claims and disks"
    jqr -r '.items[] | "\(.metadata.namespace)/\(.metadata.name) \(.spec.resources.requests.storage) \(.spec.volumeName)"' <<<"$pvc"
    jqr -r '.[] | "\(.name) \(.sizeGb)GB \(.type | split("/") | last) users=\((.users // []) | length)"' <<<"$disks"
    echo "# edge, NAT and addresses"
    gc compute addresses list --project "$H_PROJECT" --format='value(name,address,addressType,status)'
    gc compute forwarding-rules list --project "$H_PROJECT" --format='value(name,IPAddress)'
    # describe can print the policy as a one-element list
    gc compute security-policies describe wslab-edge --project "$H_PROJECT" --format=json |
      jqr -c '[(if type == "array" then .[] else . end) | .rules[] | {priority, action}]'
    gc compute routers nats list --router wslab-router --region "$REGION" --project "$H_PROJECT" --format='value(name)'
    echo "# Artifact Registry repositories (size)"
    gc artifacts repositories list --project "$H_PROJECT" --location "$REGION" --format='value(name.basename(),format,sizeBytes)'
    echo "# buckets (bytes)"
    for b in "gs://$H_BUCKET" "gs://wslab-$H_NUMBER-tfstate"; do echo "$b $(gc storage du -s "$b" | awk '{print $1}')"; done
    echo "# Secret Manager: secrets and enabled versions"
    echo "secrets $(gc secrets list --project "$H_PROJECT" --format='value(name)' | wc -l | tr -d ' ')"
    echo "# environments the engine owns and their admission"
    owned 2>&1
    echo "# namespaces"
    kc get ns -o jsonpath='{range .items[*]}{.metadata.name} {.metadata.labels.wslab\.dev/environment}{"\n"}{end}' | grep wslab
    echo "# live model usage recorded in main (provider-reported quantities and cost status)"
    psql_in wslab-main wslab-postgres-0 wslab_app \
      "SELECT model_mode || ' ' || observation || ' ' || quantity_source || ' in=' || coalesce(input_units::text, '-') || ' out=' || coalesce(output_units::text, '-') || ' cost=' || coalesce(cost_status, '-') FROM wslab_customer_service.usage_events ORDER BY recorded_at" 2>&1 | sort | uniq -c
  } >>"$f" 2>&1
  a "one node, the fixed profile's machine type" eq "$(kc get nodes -o jsonpath='{.items[*].metadata.labels.node\.kubernetes\.io/instance-type}')" e2-standard-8
  a "every PVC-backed disk is bound to a claim that exists" eq \
    "$(jqr -r '.[] | select(.name | startswith("pvc-")) | .name' <<<"$disks" | while read -r d; do jqr -e --arg d "$d" '[.items[] | select(.spec.volumeName == $d)] | length == 1' <<<"$pvc" >/dev/null || echo "$d"; done | wc -l | tr -d ' ')" 0
  a "no environment namespace without an owned environment" eq \
    "$(kc get ns -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | grep -E '^wslab-(pv|stg|rst)-' | while read -r n; do owned 2>/dev/null | awk -v e="${n#wslab-}" '$1 == e && $3 != "deleted" {f = 1} END {exit !f}' || echo "$n"; done | wc -l | tr -d ' ')" 0
  a "no unattached disk" eq "$(jqr '[.[] | select((.users // []) | length == 0)] | length' <<<"$disks")" 0
  a_end
}

c50() {
  local f=$OUT/c50-destroy-plan.txt before after
  a_begin "$f"
  before=$(lockenv bash "$WSLAB_ROOT/ops/gcp/inventory.sh" 2>/dev/null | jqr -c 'del(._meta)')
  a "OpenTofu runs this source's study module" eq "$(git -C "$INFRA_ROOT" rev-parse HEAD:infra/gcp/study)" "$(git -C "$WSLAB_ROOT" rev-parse HEAD:infra/gcp/study)"
  expect_rc 0 c50-destroy-plan lockenv bash "$INFRA_ROOT/ops/gcp/destroy.sh" plan
  after=$(lockenv bash "$WSLAB_ROOT/ops/gcp/inventory.sh" 2>/dev/null | jqr -c 'del(._meta)')
  local addr
  addr=$(ls -t "$PRIV"/destroy/destroy-*.addresses | head -1)
  {
    echo "# destroy plan addresses per type ($(basename "$addr"))"
    sed -E 's/\[[^]]*\]//g' "$addr" | awk -F. '{print $(NF-1)}' | sort | uniq -c
    echo "# outside state"
    cat "$PRIV/destroy/out-of-state.txt"
    echo "# owner token (validated by check-destroy, shown redacted)"
    echo "studyOwnerToken $(jqr -r .studyOwnerToken "$WSLAB_ROOT/infra/gcp/study/target.lock.json" | sed -E 's/^(.{4}).*(.{4})$/\1...\2/')"
  } >>"$f" 2>&1
  a "the destroy plan passed the destroy policy (check-destroy)" grep -q '^destroy plan: ' "$OUT/c50-destroy-plan.log"
  a "it deletes neither the project, billing, a project-wide policy nor the state bucket" eq \
    "$(grep -cE '(^|\.)(google_project|google_billing_[a-z_]+|google_project_iam_policy|google_project_iam_binding)\.|tfstate' "$addr")" 0
  a "the state bucket and the parent delegation stay owner steps" eq \
    "$(grep -cE '^kept: (state bucket|Vercel NS records)' "$PRIV/destroy/out-of-state.txt")" 2
  a "nothing was destroyed: the inventory before and after the plan is the same" eq "$before" "$after"
  a_end
}

mode=${1:-}
case $mode in
  target)
    p08_begin study-target main P08-C03 P08-C04 P08-C11
    check P08-C03 cloud c03-target.txt "target, identity, owned inventory and admission ledger" c03
    check P08-C04 cloud c04-drift.txt "a second infrastructure plan shows no changes" c04
    check P08-C11 cloud c11-authority.txt "keyless federation, separated publishers, per-environment secret access" c11
    ;;
  poller)
    p08_begin study-poller main P08-C16
    check P08-C16 cloud c16-poller.txt "the scheduled poller applied real pull request and main events" c16
    ;;
  finops)
    p08_begin study-finops main P08-C49
    check P08-C49 cloud c49-inventory.txt "finite resource inventory, scale-to-zero, no leaked or unowned resource" c49
    ;;
  destroy-plan)
    p08_begin study-destroy-plan main P08-C50
    check P08-C50 cloud c50-destroy-plan.txt "read-only guarded destroy plan; nothing destroyed" c50
    ;;
  *)
    echo "usage: study.sh target | poller | finops | destroy-plan" >&2
    exit 2
    ;;
esac
p08_end
