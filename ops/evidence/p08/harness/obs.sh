#!/usr/bin/env bash
# WSLAB-P08 telemetry checks against the study's shared LGTM bundle, from
# known executions of main:
#
#   obs.sh <execution id> <unsampled execution id> <unsampled trace id>
#
# The first execution is a normal one (the live run or a mock journey); the
# second comes from tests/e2e/unsampled-followup.spec.ts, whose request
# trace context was unsampled on purpose (a fault scoped to that request).
#
#   P08-C37  the execution's request trace, its dispatcher, worker, tool and
#            model spans, its Go logs and the WSLAB metrics, queried in the
#            remote Tempo, Loki and Prometheus with main's identity, and the
#            provisioned dashboards' queries populated for main
#   P08-C38  the unsampled execution has its complete durable audit, usage
#            and effect while its request trace is absent from Tempo; no
#            credential, header or customer payload in the execution's
#            telemetry; bounded label sets
#
# Read-only: the backends are reached through a port-forward of the bundle
# pod (never published); every query and its time window are recorded.
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/obs.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"

ID=${1:?usage: obs.sh <execution id> <unsampled execution id> <unsampled trace id>}
UID2=${2:?usage: obs.sh <execution id> <unsampled execution id> <unsampled trace id>}
UTRACE=${3:?usage: obs.sh <execution id> <unsampled execution id> <unsampled trace id>}
NS=wslab.main
LOKI=http://127.0.0.1:13100 TEMPO=http://127.0.0.1:13200 PROM=http://127.0.0.1:19090
rel=$(sed -n 's/^  releaseId: //p' "$WSLAB_ROOT/config/environments/cloud/main.yaml" | tr -d '\r')
export P08_RELEASE=${P08_RELEASE:-$rel} P08_NAMESPACE=wslab-main WSLAB_PROJECT_ID=$H_PROJECT
export P08_DESCRIPTOR=${P08_DESCRIPTOR:-$LEDGER/releases/$P08_RELEASE.yaml}
P08_GITOPS=$(kc -n argocd get application wslab-main-app -o jsonpath='{.status.sync.revision}')
export P08_GITOPS

pf_start() {
  kc -n wslab-observability port-forward deploy/lgtm 13100:3100 13200:3200 19090:9090 >"$OUT/port-forward.log" 2>&1 &
  PF=$!
  for _ in $(seq 30); do curl_s -o /dev/null "$PROM/-/ready" && return 0; sleep 1; done
  return 1
}
pf_stop() { kill "$PF" 2>/dev/null; wait "$PF" 2>/dev/null; }

sql() { psql_in wslab-main wslab-postgres-0 wslab_app "$1"; }
# q <file> <url> <curl -G args...>: one recorded backend query.
q() {
  local f=$1 url=$2
  shift 2
  echo "### $(p08_utc) GET $url $*" >>"$OUT/queries.log"
  curl_s -G "$url" "$@" | tee "$OUT/$f"
}

START=$(($(date +%s) - 6 * 3600)) END=$(($(date +%s) + 600))
# The bundle's processing configuration (WSLAB ConfigMaps, 7d0a0ca) applies
# from the start of its pod; data written before that, under the bundle's
# defaults, is still retained and is not what the label checks judge.
CONFIG_SINCE=$(kc -n wslab-observability get pod -l app=lgtm -o jsonpath='{.items[0].status.startTime}')
CONFIG_SINCE_S=$(date -u -d "$CONFIG_SINCE" +%s 2>/dev/null || echo "$START")
# Metric reads take each series' last sample since then: the dispatcher
# reports the execution and outbox gauges and scales to zero once its
# backlog is empty, so an instant value goes stale after 5 minutes.
WINDOW=$(($(date +%s) - CONFIG_SINCE_S))s

c37() {
  local f=$OUT/c37-correlation.txt row rtrace search ids tr svcs logs n name expr pop total d
  a_begin "$f"
  row=$(sql "SELECT state || ' ' || coalesce(trace_id, '-') || ' ' || created_at FROM wslab_customer_service.executions WHERE execution_id = '$ID'")
  rtrace=$(awk '{print $2}' <<<"$row")
  search=$(q c37-tempo-search.json "$TEMPO/api/search" --data-urlencode "q={ span.wslab.execution.id = \"$ID\" }" \
    --data-urlencode "start=$START" --data-urlencode "end=$END" --data-urlencode limit=100)
  ids=$(jqr -r '.traces[]?.traceID' <<<"$search")
  : >"$OUT/c37-spans.tsv"
  for tr in $rtrace $ids; do
    q "c37-trace-$tr.json" "$TEMPO/api/traces/$tr" >/dev/null
    jqr -r --arg t "$tr" '(.batches // .resourceSpans)[]? | (.resource.attributes | map({(.key): (.value.stringValue // .value.intValue // "")}) | add) as $r |
      (.scopeSpans // .instrumentationLibrarySpans)[]?.spans[]? |
      [$t, $r["service.name"], $r["service.namespace"], $r["deployment.environment.name"], $r["wslab.environment.id"],
       $r["wslab.release.id"], $r["wslab.runtime.target"], .name] | @tsv' "$OUT/c37-trace-$tr.json" >>"$OUT/c37-spans.tsv"
  done
  svcs=$(cut -f2 "$OUT/c37-spans.tsv" | sort -u | tr '\n' ' ')
  logs=$(q c37-loki-execution.json "$LOKI/loki/api/v1/query_range" --data-urlencode "query={service_namespace=\"$NS\"} | execution_id=\"$ID\"" \
    --data-urlencode "start=${START}000000000" --data-urlencode "end=${END}000000000" --data-urlencode limit=500)
  {
    echo "# execution $ID: state, request trace, created"
    echo "$row"
    echo "# TraceQL { span.wslab.execution.id = \"$ID\" } over the last 6 hours: $(wc -w <<<"$ids" | tr -d ' ') traces"
    echo "# spans (trace, service, namespace, tier, environment, release, target, span)"
    sort -u "$OUT/c37-spans.tsv"
    echo "# Loki {service_namespace=\"$NS\"} | execution_id=\"$ID\""
    jqr -r '.data.result[]? | "\(.stream.service_name) \(.values | length) records"' <<<"$logs"
    echo "# Prometheus (main's service namespace)"
  } >>"$f" 2>&1
  echo "# each series' last sample since the bundle configuration ($CONFIG_SINCE, window $WINDOW)" >>"$f"
  for name in "succeeded executions|sum(last_over_time(wslab_executions{service_namespace=\"$NS\", wslab_execution_state=\"succeeded\"}[$WINDOW]))" \
    "outbox status|sum by (wslab_outbox_status) (last_over_time(wslab_outbox_commands{service_namespace=\"$NS\"}[$WINDOW]))" \
    "usage attempts|sum by (wslab_model_mode, wslab_attempt_kind) (last_over_time(wslab_usage_attempts{service_namespace=\"$NS\"}[$WINDOW]))" \
    "followups route|sum(last_over_time(http_server_request_duration_seconds_count{service_namespace=\"$NS\", http_route=\"/api/v1/followups\"}[$WINDOW]))" \
    "model calls|sum by (wslab_model_mode) (last_over_time(wslab_maestro_model_calls_total{service_namespace=\"$NS\"}[$WINDOW]))" \
    "approval wait|sum(last_over_time(wslab_journey_approval_wait_seconds_count{service_namespace=\"$NS\"}[$WINDOW]))" \
    "dispatcher deliveries|sum by (wslab_outcome) (last_over_time(wslab_outbox_deliveries_total{service_namespace=\"$NS\"}[$WINDOW]))" \
    "processes|max by (service_name, service_version) (last_over_time(wslab_process_uptime_seconds{service_namespace=\"$NS\"}[$WINDOW]))"; do
    expr=${name#*|} name=${name%%|*}
    n=$(q "c37-prom-${name// /-}.json" "$PROM/api/v1/query" --data-urlencode "query=$expr" | jqr '.data.result | length')
    echo "$name: $n series ($expr)" >>"$f"
    jqr -c '.data.result[]? | {metric, value: .value[1]}' "$OUT/c37-prom-${name// /-}.json" >>"$f"
  done
  # The provisioned dashboards: each Prometheus panel query evaluated for main.
  pop=0 total=0
  echo "# dashboards mounted in the bundle" >>"$f"
  kc -n wslab-observability exec deploy/lgtm -- ls /otel-lgtm/wslab-dashboards >>"$f" 2>&1
  for d in "$WSLAB_ROOT"/platform/local/observability/dashboards/*.json; do
    while IFS= read -r expr; do
      [[ -n $expr ]] || continue
      total=$((total + 1))
      expr=${expr//\$namespace/$NS}
      expr=${expr//\$__rate_interval/5m}
      expr=${expr//\$__range/6h}
      expr=${expr//\$__interval/1m}
      n=$(curl_s -G "$PROM/api/v1/query" --data-urlencode "query=$expr" | jqr '.data.result | length' 2>/dev/null)
      [[ ${n:-0} -gt 0 ]] && pop=$((pop + 1))
      printf '%s\t%s\t%s\n' "$(basename "$d")" "${n:-error}" "$expr" >>"$OUT/c37-dashboard-panels.tsv"
    done < <(jqr -r '.panels[] | select(.datasource.type == "prometheus") | .targets[]?.expr // empty' "$d")
  done
  echo "dashboard Prometheus panel queries populated for $NS: $pop of $total (c37-dashboard-panels.tsv)" >>"$f"

  a "the execution exists in main with a stored request trace" bash -c "[[ '$rtrace' =~ ^[0-9a-f]{32}$ ]]"
  a "Tempo finds the execution's spans by wslab.execution.id" ge "$(wc -w <<<"$ids" | tr -d ' ')" 1
  a "the request trace is in Tempo with API spans" bash -c "awk -F'\t' -v t='$rtrace' '\$1 == t && \$2 == \"wslab-api\"' '$OUT/c37-spans.tsv' | grep -q ."
  for d in wslab-api wslab-dispatcher wslab-worker; do
    a "$d spans carry main's identity on gke with the promoted release" bash -c \
      "awk -F'\t' '\$2 == \"$d\"' '$OUT/c37-spans.tsv' | awk -F'\t' '\$3 != \"$NS\" || \$5 != \"main\" || \$6 != \"$P08_RELEASE\" || \$7 != \"gke\" {bad = 1} END {exit bad || NR == 0}'"
  done
  a "worker spans include the model call" bash -c "awk -F'\t' '\$2 == \"wslab-worker\" && \$8 == \"maestro.model.generate\"' '$OUT/c37-spans.tsv' | grep -q ."
  a "Loki holds Go logs of the execution by execution_id" ge "$(jqr '[.data.result[]?.values | length] | add // 0' <<<"$logs")" 1
  a "Prometheus counts succeeded executions in main" ge "$(jqr '.data.result | length' "$OUT/c37-prom-succeeded-executions.json")" 1
  a "Prometheus has api, worker and dispatcher processes of main" ge "$(jqr '[.data.result[].metric.service_name] | unique | length' "$OUT/c37-prom-processes.json")" 3
  a "most dashboard queries are populated for main" ge "$((pop * 2))" "$total"
  echo "services seen: $svcs" >>"$f"
  a_end
}

c38() {
  local f=$OUT/c38-durable-and-redaction.txt rec gone ctrl labels rlabels llabels hits
  a_begin "$f"
  rec=$(sql "SELECT e.state, e.trace_id,
      (SELECT count(*) FROM wslab_customer_service.execution_events v WHERE v.execution_id = e.execution_id),
      (SELECT count(*) FROM wslab_customer_service.usage_events u WHERE u.execution_id = e.execution_id),
      (SELECT count(*) FROM wslab_customer_service.followups x WHERE x.execution_id = e.execution_id),
      (SELECT count(*) FROM integration.outbox o WHERE o.execution_id = e.execution_id AND o.status = 'delivered')
    FROM wslab_customer_service.executions e WHERE e.execution_id = '$UID2'")
  gone=$(curl_s -o "$OUT/c38-unsampled-trace.json" -w '%{http_code}' "$TEMPO/api/traces/$UTRACE")
  echo "### $(p08_utc) GET $TEMPO/api/traces/$UTRACE -> $gone" >>"$OUT/queries.log"
  ctrl=$(q c38-unsampled-execution-spans.json "$TEMPO/api/search" --data-urlencode "q={ span.wslab.execution.id = \"$UID2\" }" \
    --data-urlencode "start=$START" --data-urlencode "end=$END" | jqr '.traces | length')
  # Every label name in the store (any source, any time: context only), then
  # the label names of main's live series (an instant query sees only
  # samples of the last 5 minutes, all written under the current
  # configuration).
  labels=$(q c38-prom-labels.json "$PROM/api/v1/labels" | jqr -r '.data[]')
  rlabels=$(q c38-prom-main-series.json "$PROM/api/v1/query" --data-urlencode "query={service_namespace=\"$NS\"}" |
    jqr -r '[.data.result[].metric | keys[]] | unique | .[]')
  # Loki's series endpoint filters by time (the label-names endpoint may
  # also answer from index periods outside the window, as P05 found): the
  # index label sets of main's streams with data from a minute after the
  # bundle's configuration started.
  llabels=$(q c38-loki-series.json "$LOKI/loki/api/v1/series" --data-urlencode "match[]={service_namespace=\"$NS\"}" \
    --data-urlencode "start=$((CONFIG_SINCE_S + 60))000000000" --data-urlencode "end=${END}000000000" |
    jqr -r '[.data[] | keys[]] | unique | .[]')
  # Credential, header and payload patterns in the execution's spans and logs
  # (-e: the token patterns begin with dashes).
  hits=$(cat "$OUT"/c37-trace-*.json "$OUT/c37-loki-execution.json" 2>/dev/null |
    grep -oiE -e "$P08_TOKENS|bearer [a-z0-9._-]{8,}|\"(http\\.request\\.header\\.[a-z_-]+|authorization|cookie|set-cookie|gen_ai\\.(prompt|completion)[a-z_.]*)\"|@example\\.(com|org|invalid)" | sort | uniq -c)
  {
    echo "# unsampled execution $UID2 (request trace context $UTRACE, sampled flag 00)"
    echo "state|trace_id|execution_events|usage_events|followups|outbox_delivered"
    echo "$rec"
    echo "# Tempo GET /api/traces/$UTRACE: HTTP $gone"
    echo "# execution spans of the dispatcher and worker (their own sampled roots): $ctrl traces"
    echo "# processing configuration in effect since $CONFIG_SINCE (lgtm pod start)"
    echo "# Prometheus label names in the store (all sources, all retained time; context)"
    tr '\n' ' ' <<<"$labels"
    echo
    echo "# label names of main's live series ($NS, instant query)"
    tr '\n' ' ' <<<"$rlabels"
    echo
    echo "# Loki index labels of main's streams since $CONFIG_SINCE"
    tr '\n' ' ' <<<"$llabels"
    echo
    echo "# wslab_* series per metric (bounded)"
    curl_s -G "$PROM/api/v1/query" --data-urlencode "query=sort_desc(count by (__name__) ({__name__=~\"wslab_.*\", service_namespace=\"$NS\"}))" |
      jqr -r '.data.result[] | "\(.metric.__name__) \(.value[1])"'
    echo "# credential, header or payload patterns in the execution's spans and logs (count, pattern)"
    echo "${hits:-none}"
  } >>"$f" 2>&1
  a "the unsampled execution succeeded with the caller's trace context stored" eq "$(cut -d'|' -f1,2 <<<"$rec")" "succeeded|$UTRACE"
  a "its durable audit, usage, effect and delivery exist" jq -ne --arg r "$rec" '($r | split("|") | .[2:] | map(tonumber)) as $n | $n[0] > 0 and $n[1] > 0 and $n[2] == 1 and $n[3] > 0'
  a "its request trace was not exported (absent from Tempo)" eq "$gone" 404
  a "main has live series to judge" ge "$(grep -c . <<<"$rlabels")" 3
  a "no per-execution, per-trace, per-request, per-process or per-user label on main's series" eq \
    "$(grep -cxE 'execution_id|trace_id|span_id|user_id|tenant_id|contact_id|service_instance_id|instance_id|url_path|url_full|url_query|http_target' <<<"$rlabels")" 0
  a "main's streams exist in Loki since the configuration" has "$llabels" service_namespace
  a "Loki indexes only bounded identity labels" eq "$(grep -cvxE 'service_name|service_namespace|deployment_environment|deployment_environment_name|__stream_shard__' <<<"$llabels")" 0
  a "the payload scan ran over the execution's spans and logs" bash -c "cat '$OUT'/c37-trace-*.json '$OUT/c37-loki-execution.json' | grep -q '$ID'"
  a "no credential, header, prompt or contact payload in the execution's telemetry" eq "${hits:-}" ""
  a_end
}

p08_begin telemetry main P08-C37 P08-C38
if step port-forward pf_start; then
  check P08-C37 cloud c37-correlation.txt "known execution found in the remote Tempo, Loki and Prometheus with main's identity; dashboards populated" c37
  check P08-C38 cloud c38-durable-and-redaction.txt "durable audit/usage without the request trace; redaction and bounded labels" c38
else
  block P08-C37 cloud "the bundle's backends could not be reached through a port-forward"
  block P08-C38 cloud "the bundle's backends could not be reached through a port-forward"
fi
pf_stop
p08_end
