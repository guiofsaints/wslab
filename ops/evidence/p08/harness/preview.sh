#!/usr/bin/env bash
# WSLAB-P08 checks of the preview rollout drill: pull request #36, branch
# test/wslab-p08-rollout-drill, preview pv-test-wslab-p08-rollout-drill-8a6bf036c9.
# Each mode is one run, started at its step of the drill:
#
#   preview.sh publish <sha>   P08-C13, after the poller or the operator has
#                              bound the publication of <sha> (the first head)
#   preview.sh update <sha>    P08-C14 and P08-C39: start it before pushing
#                              <sha>; it watches the API and web pods until the
#                              preview serves <sha> (at most 60 minutes)
#   preview.sh fault <sha> <good sha>
#                              P08-C41: after pushing the faulty <sha>; waits
#                              (at most 60 minutes) until the engine has
#                              reverted to <good sha>, then shows the failed
#                              release refused for promotion and re-apply
#   preview.sh dispose <reason> <incarnation>
#                              P08-C43: after the engine disposed that
#                              incarnation (reason expiry or close)
#
# It only reads, except the two refusals of fault (a promotion check and a
# re-applied push of the failed release, both refused without a change).
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/preview.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"

BRANCH=test/wslab-p08-rollout-drill
PR=36
PV=pv-test-wslab-p08-rollout-drill-8a6bf036c9
ns=wslab-$PV host=https://$PV.$H_DOMAIN
REPO=guiofsaints/wslab
REGISTRY=southamerica-east1-docker.pkg.dev/$H_PROJECT/wslab-preview/
export WSLAB_PROJECT_ID=$H_PROJECT P08_NAMESPACE=$ns

state() { env_state "$PV"; }
version() { curl_s "$host/version"; }
app() { kc -n argocd get application "wslab-$PV" -o jsonpath='{.status.sync.status} {.status.health.status} {.status.sync.revision}' 2>/dev/null; }

# lc <op> <args...>: the lifecycle engine on this operator's ledger (the
# operator's guards and token, as the poller runs it).
lc() {
  (
    # shellcheck source=../../../../ops/gcp/lib.sh
    source "$WSLAB_ROOT/ops/gcp/lib.sh" && wslab_load_lock &&
      source "$WSLAB_ROOT/ops/gcp/page-env-lib.sh" && page_env_connect && page_env_token &&
      page_env_lifecycle "$@" -ledger-dir "$LEDGER"
  )
}

# ctl <args...>: the local operator tool, built and run like the engine
# (in WSL on a Windows operator device).
ctl() {
  (
    # shellcheck source=../../../../ops/gcp/lib.sh
    source "$WSLAB_ROOT/ops/gcp/lib.sh" && wslab_ctl "$@"
  )
}

# reg_digest <component> <tag>: the registry's digest of that preview tag.
reg_digest() {
  gc artifacts docker images describe "${REGISTRY}wslab-$1:$2" --format='value(image_summary.digest)' 2>/dev/null
}

# descriptor_digests <file>: "<component> <digest>" of the four images.
descriptor_digests() {
  awk '/^  - name: / {n = $3} /^    digest: / && n != "" {print n, $2; n = ""}' "$1" | grep -vE '^dispatcher ' | sort
}

c13() {
  local sha=$1 f=$OUT/c13-publication.txt run d rel=preview-${1:0:12} n reg
  a_begin "$f"
  run=$(gh api "repos/$REPO/actions/workflows/publish-preview.yml/runs?event=workflow_dispatch&branch=main&per_page=100" \
    --jq "[.workflow_runs[] | select(.display_title == \"publish-preview $BRANCH $sha\" and .conclusion == \"success\")][0] | select(.)" | tr -d '\r')
  d=$OUT/c13-descriptor
  mkdir -p "$d"
  gh run download "$(jqr -r .id <<<"$run")" -R "$REPO" -n "preview-$sha" -D "$d" >/dev/null 2>&1
  jqr '{id, display_title, event, head_branch, path, conclusion, created_at, updated_at, html_url}' <<<"$run" >"$OUT/c13-run.json"
  {
    echo "# registry tags $rel"
    for n in api web entry worker; do echo "$n $(reg_digest "$n" "$rel")"; done
    echo "# descriptor digests"
    descriptor_digests "$d/preview.yaml"
  } >>"$f"
  a "a successful publish-preview run for exactly $BRANCH at $sha" jq -e '.conclusion == "success" and .event == "workflow_dispatch"' "$OUT/c13-run.json"
  a "the run used main's definition" jq -e '.head_branch == "main" and .path == ".github/workflows/publish-preview.yml"' "$OUT/c13-run.json"
  a "the descriptor is a preview of the exact head" bash -c "grep -q '^status: preview$' '$d/preview.yaml' && grep -q '^  ref: refs/heads/$BRANCH$' '$d/preview.yaml' && grep -q '^  revision: $sha$' '$d/preview.yaml' && grep -q '^releaseId: $rel$' '$d/preview.yaml'"
  a "preview-ready accepts it for this repository and the preview registry" \
    ctl preview-ready -repository-key github:1485075807 -registry "$REGISTRY" "$d/preview.yaml"
  a "every component has provenance and a non-blocking scan" eq "$(grep -cE '^    provenance: .+' "$d/preview.yaml")/$(grep -cE '^    scan: \{.*blocking: 0,' "$d/preview.yaml")" "5/5"
  for n in api web entry worker; do
    a "registry tag $rel of wslab-$n is the descriptor's digest" eq "$(reg_digest "$n" "$rel")" \
      "$(descriptor_digests "$d/preview.yaml" | awk -v n="$n" '$1 == n {print $2}')"
  done
  a "the operator's ledger bound that release" test -s "$LEDGER/releases/$rel.yaml"
  a_end
}

# pods <component>: "<template hash>:<ready>" of each pod not being deleted.
pods() {
  kc -n "$ns" get pods -l "app.kubernetes.io/name=wslab-$1" -o json |
    jqr -r '[.items[] | select(.metadata.deletionTimestamp == null) | "\(.metadata.labels["pod-template-hash"]):\([.status.containerStatuses[]?.ready] | all)"] | sort | join(",")'
}

c14_c39_watch() {
  local sha=$1 end w
  printf 'utc\tapi\tweb\tversion\n' >"$OUT/c39-pods.tsv"
  (
    while :; do
      printf '%s\t%s\t%s\t%s\n' "$(p08_utc)" "$(pods api)" "$(pods web)" "$(version | jqr -r '.sourceRevision // "-"' 2>/dev/null | cut -c1-12)" >>"$OUT/c39-pods.tsv"
      sleep 2
    done
  ) &
  w=$!
  end=$(($(date +%s) + 3600))
  until [[ $(version | jqr -r '.sourceRevision // empty' 2>/dev/null) == "$sha" ]] || (($(date +%s) > end)); do sleep 10; done
  sleep 60
  kill "$w" 2>/dev/null
  wait "$w" 2>/dev/null
}

c14() {
  local sha=$1 f=$OUT/c14-update.txt st
  a_begin "$f"
  st=$(state)
  {
    jqr '{id, incarnation, generation, revision, release, phase, history: [.history[-4:][] | {eventId, type, action, at}]}' <<<"$st"
    echo "# version"
    version
    echo
    echo "# application: $(app)"
  } >>"$f" 2>&1
  a "the same preview id is active" eq "$(jqr -r '.id + " " + .phase' <<<"$st")" "$PV active"
  a "its state names the new commit and release" eq "$(jqr -r '.revision + " " + .release' <<<"$st")" "$sha preview-${sha:0:12}"
  a "the public host serves the new commit" eq "$(version | jqr -r '.sourceRevision + " " + .releaseId')" "$sha preview-${sha:0:12}"
  a "the host answers ready with a verified certificate" eq "$(curl_s -o /dev/null -w '%{http_code} %{ssl_verify_result}' "$host/health/ready")" "200 0"
  a "Argo CD is Synced and Healthy" has "$(app)" "Synced Healthy"
  a_end
}

c39() {
  local f=$OUT/c39-strategies.txt t=$OUT/c39-pods.tsv
  a_begin "$f"
  {
    echo "# declared strategies"
    kc -n "$ns" get deploy wslab-api wslab-web -o json | jqr -c '.items[] | {name: .metadata.name, strategy: .spec.strategy, progressDeadlineSeconds: .spec.progressDeadlineSeconds}'
    echo "# replica set events"
    kc -n "$ns" get events --sort-by=.lastTimestamp | grep -E 'ScalingReplicaSet' | tail -20
  } >>"$f" 2>&1
  a "api declares Recreate" eq "$(kc -n "$ns" get deploy wslab-api -o jsonpath='{.spec.strategy.type}')" Recreate
  a "web declares RollingUpdate with surge 1 and no unavailability" eq \
    "$(kc -n "$ns" get deploy wslab-web -o jsonpath='{.spec.strategy.type} {.spec.strategy.rollingUpdate.maxSurge} {.spec.strategy.rollingUpdate.maxUnavailable}')" "RollingUpdate 1 0"
  a "the watch covered the rollout (samples)" ge "$(($(wc -l <"$t") - 1))" 30
  a "api: its template changed" ge "$(tail -n +2 "$t" | cut -f2 | tr ',' '\n' | cut -d: -f1 | grep -v '^$' | sort -u | wc -l | tr -d ' ')" 2
  a "api: old and new pods never ran together (Recreate)" eq "$(awk -F'\t' 'NR > 1 {split($2, p, ","); delete h; n = 0; for (i in p) {split(p[i], x, ":"); if (!(x[1] in h)) {h[x[1]]; n++}} if (n > 1) c++} END {print c + 0}' "$t")" 0
  a "api: an interval without a ready API pod was observed" ge "$(awk -F'\t' 'NR > 1 && $2 !~ /:true/ {c++} END {print c + 0}' "$t")" 1
  a "web: old and new pods ran together (surge)" ge "$(awk -F'\t' 'NR > 1 {split($3, p, ","); delete h; n = 0; for (i in p) {split(p[i], x, ":"); if (!(x[1] in h)) {h[x[1]]; n++}} if (n > 1) c++} END {print c + 0}' "$t")" 1
  a "web: a ready pod in every sample (no unavailability)" eq "$(awk -F'\t' 'NR > 1 && $3 !~ /:true/ {c++} END {print c + 0}' "$t")" 0
  a_end
}

c41() {
  local bad=$1 good=$2 f=$OUT/c41-failed-rollout.txt end st gen
  a_begin "$f"
  end=$(($(date +%s) + 3600))
  until jq -e --arg r "preview-${bad:0:12}" '(.failedRollouts // []) | any(.release == $r)' <<<"$(state)" >/dev/null 2>&1 &&
    [[ $(state | jqr -r '.operation // empty') == "" && $(version | jqr -r '.sourceRevision // empty' 2>/dev/null) == "$good" ]] ||
    (($(date +%s) > end)); do
    sleep 20
  done
  st=$(state)
  gen=$(jqr -r .generation <<<"$st")
  {
    jqr '{id, incarnation, generation, revision, release, phase, failedRollouts, history: [.history[-6:][] | {eventId, type, action, reason, at}]}' <<<"$st"
    echo "# version"
    version
    echo
    echo "# application: $(app)"
  } >>"$f" 2>&1
  a "the failed release is recorded with its diagnostics" jq -e --arg r "preview-${bad:0:12}" \
    '(.failedRollouts // []) | map(select(.release == $r)) | length == 1 and (.[0].diagnostics | tostring | test("ProgressDeadlineExceeded"))' <<<"$st"
  a "the engine reverted in a new generation" jq -e '[.history[] | select(.type == "rollout_revert")] | length >= 1' <<<"$st"
  a "the state is back on the good release, nothing pending" eq "$(jqr -r '.revision + " " + .release + " " + .phase + " " + ((.operation // null) | tostring)' <<<"$st")" \
    "$good preview-${good:0:12} active null"
  a "the public host serves the good commit again, ready" eq "$(version | jqr -r .sourceRevision) $(curl_s -o /dev/null -w '%{http_code}' "$host/health/ready")" "$good 200"
  a "Argo CD is Synced and Healthy again" has "$(app)" "Synced Healthy"
  expect_rc 1 c41-promote-refused lc promote-check -release "preview-${bad:0:12}"
  a "the failed preview release is refused by main's promotion gate" eq "$?" 0
  expect_rc 1 c41-reapply-refused lc event -type push -ref "refs/heads/$BRANCH" -revision "$bad" -release "preview-${bad:0:12}" \
    -generation "$gen" -event "p08-c41-reapply-${bad:0:12}-g$gen"
  a "a push of the failed release is refused" eq "$?" 0
  a "the refusal names the failed rollout" grep -q "failed its rollout" "$OUT/c41-reapply-refused.log"
  a "the refusals changed nothing" eq "$(state | jqr -r '.generation|tostring')" "$gen"
  a_end
}

c43() {
  local reason=$1 inc=$2 f=$OUT/c43-disposal-$1.txt st ev adm typ
  typ=$reason
  [[ $reason == expiry ]] && typ=expire
  a_begin "$f"
  st=$(state)
  ev=$(gc storage ls -l "gs://$H_BUCKET/evidence/$PV/i$inc/**" 2>&1)
  adm=$(gc storage cat "gs://$H_BUCKET/control/admission-ledger.json")
  {
    jqr --argjson i "$inc" '{id, incarnation, phase, residual, tombstone: [.tombstones[]? | select(.incarnation == $i)],
      history: [.history[] | select(.incarnation == $i) | {eventId, type, action, reason, at}][-4:]}' <<<"$st"
    echo "# write-once evidence of incarnation $inc"
    echo "$ev"
    echo "# admission ledger: reservations and last released incarnation of $PV"
    jqr -c --arg e "$PV" '[.reservations[] | select(.envId == $e)], (.released // {})[$e]' <<<"$adm"
  } >>"$f" 2>&1
  a "incarnation $inc is deleted, nothing residual" jq -e --argjson i "$inc" '.phase == "deleted" and .incarnation == $i and ((.residual // []) | length == 0)' <<<"$st"
  a "the teardown came from the $typ event" jq -e --arg t "$typ" --argjson i "$inc" \
    '[.history[] | select(.incarnation == $i and .type == $t and .action == "teardown")] | length == 1' <<<"$st"
  a "its tombstone keeps the verified evidence, exported before the deletion" jq -e --argjson i "$inc" --arg dir "gs://$H_BUCKET/evidence/$PV/i$inc/" \
    '[.tombstones[]? | select(.incarnation == $i)] | length == 1 and (.[0].retained.dir == $dir) and ((.[0].retained.files | length) > 0)
      and ((.[0].retained.verified | sub("\\.[0-9]+"; "") | fromdate) <= (.[0].deletedAt | sub("\\.[0-9]+"; "") | fromdate))' <<<"$st"
  a "the evidence objects exist in the bucket" ge "$(grep -c "gs://$H_BUCKET/evidence/$PV/i$inc/" <<<"$ev")" 1
  a "no namespace remains" eq "$(kc get ns "$ns" -o name 2>/dev/null | wc -l | tr -d ' ')" 0
  a "no Argo CD Application remains" eq "$(kc -n argocd get application "wslab-$PV" -o name 2>/dev/null | wc -l | tr -d ' ')" 0
  a "no secret of the preview remains" eq "$(gc secrets list --project="$H_PROJECT" --filter="labels.wslab-environment=$PV" --format='value(name)' | wc -l | tr -d ' ')" 0
  a "the slot of incarnation $inc is released" jq -e --arg e "$PV" --argjson i "$inc" \
    '([.reservations[] | select(.envId == $e and .incarnation == $i)] | length == 0) and ((.released // {})[$e] // 0) >= $i' <<<"$adm"
  a "the host no longer serves the preview" ne "$(curl_s -o /dev/null -w '%{http_code}' "$host/health/ready")" 200
  a_end
}

mode=${1:-}
case $mode in
  publish)
    sha=${2:?usage: preview.sh publish <sha>}
    export P08_RELEASE=preview-${sha:0:12} P08_DESCRIPTOR=$LEDGER/releases/preview-${sha:0:12}.yaml
    p08_begin preview-publish "$PV" P08-C13
    check P08-C13 github c13-publication.txt "trusted branch preview published at its exact head, with provenance and scan" c13 "$sha"
    ;;
  update)
    sha=${2:?usage: preview.sh update <sha>}
    p08_begin preview-update "$PV" P08-C14 P08-C39
    step c39-watch c14_c39_watch "$sha"
    export P08_RELEASE=preview-${sha:0:12}
    check P08-C14 cloud c14-update.txt "the same preview id serves the new commit" c14 "$sha"
    check P08-C39 cloud c39-pods.tsv "Recreate (api) and RollingUpdate (web) observed from the declared strategies" c39
    ;;
  fault)
    bad=${2:?usage: preview.sh fault <bad sha> <good sha>} good=${3:?usage: preview.sh fault <bad sha> <good sha>}
    p08_begin preview-fault "$PV" P08-C41
    check P08-C41 cloud c41-failed-rollout.txt "a non-ready rollout fails with diagnostics, is reverted from Git and stays refused" c41 "$bad" "$good"
    ;;
  dispose)
    reason=${2:?usage: preview.sh dispose expiry|close <incarnation>} inc=${3:?usage: preview.sh dispose expiry|close <incarnation>}
    p08_begin "preview-$reason" "$PV" P08-C43
    check P08-C43 cloud "c43-disposal-$reason.txt" "preview disposed on $reason with write-once evidence first" c43 "$reason" "$inc"
    ;;
  *)
    echo "usage: preview.sh publish <sha> | update <sha> | fault <bad> <good> | dispose expiry|close <incarnation>" >&2
    exit 2
    ;;
esac
p08_end
