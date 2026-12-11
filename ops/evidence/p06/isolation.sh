# shellcheck shell=bash
# WSLAB-P06 scenario: isolation of the two real managed previews A and B
# ($P06_A, $P06_B), both running concurrently, with positive controls.
# Separate local services, networks and application checks; this is not a
# claim of resistance to the Docker administrator or of a shared-engine
# authorizer. Sourced by ops/evidence/p06-evidence.sh after lib.sh.

iso() { env ENV="$1" bash "$ROOT/ops/wslab.sh" "${@:2}"; }
iso_project() { echo "wslab-$1"; }
# iso_version <env> <file>: select the environment and read /version.
iso_version() {
  iso "$1" access >/dev/null 2>&1 && curl -sS --fail --cacert "$ROOT/artifacts/private/ca/rootCA.pem" https://localhost:8443/version >"$2"
}
iso_ids() { docker ps -a --filter "label=com.docker.compose.project=$(iso_project "$1")" --format '{{.Names}} {{.ID}} {{.State}}' | sort; }
# iso_backend <env> <port> <path> [curl args]: a query to the environment's
# own LGTM backend from inside its collector.
iso_backend() { iso "$1" compose exec -T otel-collector curl -sS --fail-with-body -G "http://127.0.0.1:$2$3" "${@:4}"; }

scenario_isolation() {
  SCENARIO=isolation; local d="$OUT/$SCENARIO"; mkdir -p "$d"
  local A="$P06_A" B="$P06_B" prev_access e tokdir
  prev_access="$(access_now)"
  iso_ids "$A" >"$d/a-ids-before.txt"; iso_ids "$B" >"$d/b-ids-before.txt"

  # 1. Concurrent runtimes and A -> B -> A access switching.
  iso_version "$A" "$d/version-a-1.json"; iso_version "$B" "$d/version-b.json"; iso_version "$A" "$d/version-a-2.json"
  iso_ids "$A" >"$d/a-ids-after-switch.txt"; iso_ids "$B" >"$d/b-ids-after-switch.txt"
  check P06-IS-01 "A and B run concurrently; access A->B->A serves each runtime's own identity and release; no runtime restarted" isolation/version-b.json \
    bash -c '[[ "$(jq -r .environmentId "$1")" == "$4" && "$(jq -r .environmentId "$2")" == "$5" && "$(jq -r .environmentId "$3")" == "$4" &&
      "$(jq -r .releaseId "$1")" == "$(jq -r .releaseId "$3")" && "$(jq -r .releaseId "$1")" != "$(jq -r .releaseId "$2")" ]] &&
      diff "$6" "$7" && diff "$8" "$9" && [[ "$(grep -c " running$" "$6")" -ge 9 && "$(grep -c " running$" "$8")" -ge 9 ]]' _ \
    "$d/version-a-1.json" "$d/version-b.json" "$d/version-a-2.json" "$A" "$B" \
    "$d/a-ids-before.txt" "$d/a-ids-after-switch.txt" "$d/b-ids-before.txt" "$d/b-ids-after-switch.txt"

  # 2. Same-environment journeys (positive control, one effect each) and
  #    policy/pooled-connection controls on both runtimes.
  for e in "$A" "$B"; do
    iso "$e" access >/dev/null 2>&1
    step "journey-$e" env ENV="$e" WSLAB_MCP_OUT="$d/mcp-$e" bash "$ROOT/ops/wslab.sh" test-mcp \
      -run '^(TestRealClientFollowupJourney|TestPolicyParityAndConcealment|TestConcurrentPrincipals)$'
  done
  check P06-IS-02 "in each runtime: follow-up journey completes once; tenant/action/record/field denials and pooled-connection isolation hold" isolation/journey-$A.log \
    bash -c 'for f in "$@"; do grep -q "^ok " "$f" && [[ "$(grep -c -- "^--- PASS" "$f")" == 3 ]] && ! grep -q -- "^--- \(FAIL\|SKIP\)" "$f" || exit 1; done' _ \
    "$d/journey-$A.log" "$d/journey-$B.log"

  # 3. Tokens: valid in their own runtime, refused by the peer (both
  #    directions, HTTP and MCP); the peer's execution is absent.
  tokdir="$(mktemp -d -p "$ROOT/artifacts/private" p06-tokens.XXXXXX)"; chmod 0700 "$tokdir"
  iso "$A" access >/dev/null 2>&1
  step tokens-export-a env ENV="$A" WSLAB_ISOLATION_MODE=export WSLAB_PEER_TOKEN_FILE="$tokdir/a.json" WSLAB_MCP_OUT="$d/iso-a-export" bash "$ROOT/ops/wslab.sh" test-isolation
  iso "$B" access >/dev/null 2>&1
  step tokens-verify-in-b env ENV="$B" WSLAB_ISOLATION_MODE=verify WSLAB_PEER_TOKEN_FILE="$tokdir/a.json" WSLAB_MCP_OUT="$d/iso-b-verify" bash "$ROOT/ops/wslab.sh" test-isolation
  step tokens-export-b env ENV="$B" WSLAB_ISOLATION_MODE=export WSLAB_PEER_TOKEN_FILE="$tokdir/b.json" WSLAB_MCP_OUT="$d/iso-b-export" bash "$ROOT/ops/wslab.sh" test-isolation
  iso "$A" access >/dev/null 2>&1
  step tokens-verify-in-a env ENV="$A" WSLAB_ISOLATION_MODE=verify WSLAB_PEER_TOKEN_FILE="$tokdir/b.json" WSLAB_OWN_TOKEN_FILE="$tokdir/a.json" \
    WSLAB_MCP_OUT="$d/iso-a-verify" bash "$ROOT/ops/wslab.sh" test-isolation
  local exA exB; exA="$(jq -r .execution "$tokdir/a.json" 2>/dev/null)"; exB="$(jq -r .execution "$tokdir/b.json" 2>/dev/null)"
  rm -rf "$tokdir"
  check P06-IS-03 "tokens valid in A are refused by B and vice versa (HTTP me/contact, MCP tools/list); the peer's execution is absent; A's earlier tokens survive A->B->A" isolation/tokens-verify-in-b.log \
    bash -c 'for f in "$@"; do grep -q "^--- PASS: TestIsolationPeerTokens" "$f" || exit 1; done &&
      grep -q "refused over HTTP" "$3" && grep -q "refused over HTTP" "$4" && grep -q "is absent (API 404, no row)" "$3" &&
      grep -q "is absent (API 404, no row)" "$4" && grep -q "issued before the access round trip are still accepted" "$4"' _ \
    "$d/tokens-export-a.log" "$d/tokens-export-b.log" "$d/tokens-verify-in-b.log" "$d/tokens-verify-in-a.log"

  # 4. Workflows: separate namespaces and internal networks. A's engine
  #    and tooling cannot reach B's engine (positive control: they reach
  #    A's own); B's namespace and workflow are unknown to A.
  local wfB nsA="wslab-$A" nsB="wslab-$B" ipB ip
  wfB="$(iso "$B" compose exec -T postgres psql -U postgres -X -At -d wslab_app -c "select workflow_id from wslab_customer_service.executions where execution_id = '$exB'")"
  ipB="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "$(docker ps -q --filter "label=com.docker.compose.project=wslab-$B" --filter label=com.docker.compose.service=temporal)")"
  {
    echo "A networks: $(docker network ls --filter "label=com.docker.compose.project=wslab-$A" --format '{{.Name}}' | sort | paste -sd' ')"
    echo "B networks: $(docker network ls --filter "label=com.docker.compose.project=wslab-$B" --format '{{.Name}}' | sort | paste -sd' ')"
    echo "B workflow id of execution $exB: $wfB"
    echo "B temporal addresses: $ipB"
    if iso "$A" compose exec -T temporal nc -z -w 3 127.0.0.1 7233 >/dev/null 2>&1; then echo "control: A temporal reaches its own frontend"; fi
    for ip in $ipB; do
      if iso "$A" compose exec -T temporal nc -z -w 3 "$ip" 7233 >/dev/null 2>&1; then echo "REACHABLE from A temporal: $ip:7233"; else echo "unreachable from A temporal: $ip:7233"; fi
    done
  } >"$d/workflow-network.txt"
  step a-cli-own-health iso "$A" compose --profile tools run --rm --no-deps -T temporal-cli operator cluster health --command-timeout 10s
  for ip in $ipB; do
    step "a-cli-health-b-$ip" iso "$A" compose --profile tools run --rm --no-deps -T temporal-cli operator cluster health --address "$ip:7233" --command-timeout 10s
  done
  step a-describe-b-namespace iso "$A" compose --profile tools run --rm --no-deps -T temporal-cli operator namespace describe -n "$nsB"
  step a-describe-b-workflow iso "$A" compose --profile tools run --rm --no-deps -T temporal-cli workflow describe -n "$nsA" -w "$wfB"
  step a-signal-b-workflow iso "$A" compose --profile tools run --rm --no-deps -T temporal-cli workflow signal -n "$nsA" -w "$wfB" --name decision --input '{}'
  step b-describe-own-workflow iso "$B" compose --profile tools run --rm --no-deps -T temporal-cli workflow describe -n "$nsB" -w "$wfB"
  check P06-IS-04 "A's engine and tooling cannot reach B's engine (controls reach A's own); B's namespace and workflow are unknown to A (describe, signal fail); B describes it" isolation/workflow-network.txt \
    bash -c 'd="$1"; [[ -n "$2" ]] && grep -q "^control: A temporal reaches" "$d/workflow-network.txt" && ! grep -q "^REACHABLE" "$d/workflow-network.txt" &&
      grep -q "^unreachable" "$d/workflow-network.txt" && grep -q "### exit=0" "$d/a-cli-own-health.log" &&
      for f in "$d"/a-cli-health-b-*.log "$d/a-describe-b-namespace.log" "$d/a-describe-b-workflow.log" "$d/a-signal-b-workflow.log"; do
        [[ -s "$f" ]] && ! grep -q "### exit=0" "$f" || exit 1; done && grep -q "### exit=0" "$d/b-describe-own-workflow.log"' _ "$d" "$wfB"

  # 5. Local resources: distinct projects, networks, volumes, owner tokens
  #    and private credentials; developer commands refuse managed targets.
  {
    for e in "$A" "$B"; do
      echo "$e owner $(jq -r .ownerToken "$ROOT/artifacts/private/lifecycle/envs/$e.json" | sha256sum | cut -c1-16) workspace $(jq -r .workspace "$ROOT/artifacts/private/lifecycle/envs/$e.json")"
      echo "$e volumes $(docker volume ls --filter "label=com.docker.compose.project=wslab-$e" --format '{{.Name}}' | sort | paste -sd' ')"
      echo "$e secrets $(cat "$ROOT"/artifacts/private/environments/"$e"/secrets/* | sha256sum | cut -c1-16)"
      echo "$e ports $(jq -c --arg e "$e" '.ports[$e] | {fluent, grafana}' "$ROOT/artifacts/private/lifecycle/alloc.json")"
    done
  } >"$d/resources.txt"
  expect_rc 1 migrate-refused iso "$A" migrate
  expect_rc 1 seed-refused iso "$B" seed
  check P06-IS-05 "separate owner tokens, volumes, credentials and ports; migrate/seed refuse managed targets" isolation/resources.txt \
    bash -c 'f="$1"; a="$(grep "^$2 secrets" "$f" | cut -d" " -f3)"; b="$(grep "^$3 secrets" "$f" | cut -d" " -f3)";
      ao="$(grep "^$2 owner" "$f" | cut -d" " -f3)"; bo="$(grep "^$3 owner" "$f" | cut -d" " -f3)";
      [[ -n "$a" && "$a" != "$b" && "$ao" != "$bo" ]] && [[ "$(grep "^$2 ports" "$f" | cut -d" " -f3)" != "$(grep "^$3 ports" "$f" | cut -d" " -f3)" ]] &&
      grep -q "lifecycle-managed" "$4" && grep -q "lifecycle-managed" "$5"' _ \
    "$d/resources.txt" "$A" "$B" "$d/migrate-refused.log" "$d/seed-refused.log"

  # 6. Telemetry: each runtime's sentinel execution is found in its own
  #    traces, logs and metrics and absent from the peer's.
  local start pair x tag
  start="$(($(date +%s) - 10800))"
  for pair in "$A:$exA:a-own" "$B:$exA:b-peer-of-a" "$B:$exB:b-own" "$A:$exB:a-peer-of-b"; do
    IFS=: read -r e x tag <<<"$pair"
    iso_backend "$e" 3200 /api/search --data-urlencode "q={ span.wslab.execution.id = \"$x\" }" --data-urlencode "start=$start" \
      --data-urlencode "end=$(date +%s)" >"$d/tempo-$tag.json" 2>"$d/tempo-$tag.err"
    iso_backend "$e" 3100 /loki/api/v1/query_range --data-urlencode "query={service_name=~\".+\"} | execution_id=\"$x\"" \
      --data-urlencode "start=${start}000000000" --data-urlencode "limit=50" >"$d/loki-$tag.json" 2>"$d/loki-$tag.err"
  done
  for e in "$A" "$B"; do
    iso_backend "$e" 9090 /api/v1/query --data-urlencode "query=count by (service_namespace, service_version) (wslab_process_uptime_seconds)" >"$d/prom-$e.json" 2>"$d/prom-$e.err"
  done
  check P06-IS-06 "each sentinel execution is found in its own Tempo and Loki and absent from the peer's; metrics carry only the own namespace and release" isolation/tempo-a-own.json \
    bash -c 'd="$1"; jq -e ".traces | length > 0" "$d/tempo-a-own.json" >/dev/null && jq -e ".traces | length > 0" "$d/tempo-b-own.json" >/dev/null &&
      jq -e "(.traces // []) | length == 0" "$d/tempo-b-peer-of-a.json" >/dev/null && jq -e "(.traces // []) | length == 0" "$d/tempo-a-peer-of-b.json" >/dev/null &&
      jq -e "[.data.result[].values[]] | length > 0" "$d/loki-a-own.json" >/dev/null && jq -e "[.data.result[].values[]] | length > 0" "$d/loki-b-own.json" >/dev/null &&
      jq -e "[.data.result[].values[]] | length == 0" "$d/loki-b-peer-of-a.json" >/dev/null && jq -e "[.data.result[].values[]] | length == 0" "$d/loki-a-peer-of-b.json" >/dev/null &&
      prom() { jq -e --arg ns "wslab.$1" --arg rel "$(jq -r .releaseId "$2")" "(.data.result | length > 0) and all(.data.result[]; .metric.service_namespace == \$ns and .metric.service_version == \$rel)" "$3" >/dev/null; } &&
      prom "$2" "$d/version-a-2.json" "$d/prom-$2.json" && prom "$3" "$d/version-b.json" "$d/prom-$3.json"' _ "$d" "$A" "$B"
  access_restore "$prev_access"
}

# iso_images <env>: service, image ID and container ID of the runtime.
iso_images() {
  local c
  for c in $(docker ps -q --filter "label=com.docker.compose.project=wslab-$1"); do
    docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}} {{.Image}} {{.Id}}' "$c"
  done | sort
}
# iso_data <env>: the set of stored executions and follow-ups (timers may
# legitimately advance states, so states are not compared).
iso_data() {
  iso "$1" compose exec -T postgres psql -U postgres -X -At -d wslab_app -c \
    "select (select count(*) || ' ' || md5(coalesce(string_agg(execution_id::text, ',' order by execution_id), '')) from wslab_customer_service.executions)
       || ' ' || (select count(*) from wslab_customer_service.followups)"
}

# scenario_build_selection: a new build in B's checkout replaces the global
# latest build metadata and B is updated to it; then A's application
# containers are recreated from A's bound release: A keeps its realization,
# release, images and data, and never picks up the latest global build.
scenario_build_selection() {
  SCENARIO=build-selection; local d="$OUT/$SCENARIO"; mkdir -p "$d/events"
  local A="$P06_A" B="$P06_B" co="${WSLAB_P06_B_CHECKOUT:-}" st rev rel real prev_access
  prev_access="$(access_now)"
  [[ -n "$co" && -e "$co/.git" ]] || { echo "WSLAB_P06_B_CHECKOUT must name B's checkout"; return 1; }
  st="$ROOT/artifacts/private/lifecycle/envs"
  cp "$st/$A.json" "$d/a-state-before.json"
  real="$ROOT/artifacts/private/lifecycle/realizations/$A/$(jq -r .realization "$st/$A.json")"
  iso_images "$A" >"$d/a-images-before.txt"; iso_data "$A" >"$d/a-data-before.txt"
  sha256sum "$real"/* >"$d/a-realization-before.txt"
  # A content change on B's own local branch (docs/ is a build input),
  # built in B's checkout. The branch is local-only and never pushed.
  git -C "$co" switch -q "$(jq -r .ref "$st/$B.json" | sed 's#^refs/heads/##')" || return 1
  mkdir -p "$co/docs/fixture" && printf 'Peer preview build-selection change %s (local-only).\n' "$RUN" >"$co/docs/fixture/peer-$RUN.md"
  git -C "$co" add docs/fixture || return 1
  git -C "$co" commit -q -F - <<<"docs(docs): change the peer preview content for build selection

Local-only peer preview change for the WSLAB-P06 build-selection check.

Refs: WSLAB-P06" || return 1
  rev="$(git -C "$co" rev-parse HEAD)"
  step b-build env -C "$co" make build || return 1
  rel="$(sed -n 's/^WSLAB_RELEASE_ID=//p' "$ROOT/artifacts/private/build/build.env")"
  printf 'B update %s %s\nglobal latest build.env: %s %s\nA bound release: %s\n' "$rev" "$rel" \
    "$(sed -n 's/^WSLAB_RELEASE_ID=//p' "$ROOT/artifacts/private/build/build.env")" \
    "$(sed -n 's/^WSLAB_SOURCE_REVISION=//p' "$ROOT/artifacts/private/build/build.env")" "$(jq -r .release "$st/$A.json")" >"$d/b-build.txt"
  event "$d/events/b-push.json" "$P06_KEY" "p06-b-push-$RUN" push "$(jq -r .ref "$st/$B.json")" "$rev" "$rel" \
    "$(jq -r .generation "$st/$B.json")" "$(jq -r .incarnation "$st/$B.json")"
  step b-update env EVENT="$d/events/b-push.json" bash "$ROOT/ops/wslab.sh" env-reconcile || return 1
  step a-recreate iso "$A" compose up -d --wait --wait-timeout 240 --no-deps --force-recreate api web worker dispatcher
  iso_version "$A" "$d/a-version-after.json"; iso_version "$B" "$d/b-version-after.json"
  cp "$st/$A.json" "$d/a-state-after.json"
  iso_images "$A" >"$d/a-images-after.txt"; iso_data "$A" >"$d/a-data-after.txt"
  sha256sum "$real"/* >"$d/a-realization-after.txt"
  # Same image per service, new container for every recreated service.
  join <(cut -d' ' -f1,2 "$d/a-images-before.txt" | sort -u) <(cut -d' ' -f1,2 "$d/a-images-after.txt" | sort -u) -a1 -a2 >"$d/a-images-join.txt"
  check P06-IS-07 "after B is rebuilt in its checkout (new global latest build) and updated, A's recreated application keeps A's release, images, realization and data" build-selection/a-version-after.json \
    bash -c 'd="$1" rel="$2"; [[ "$(jq -r .releaseId "$d/a-version-after.json")" == "$(jq -r .release "$d/a-state-before.json")" ]] &&
      [[ "$(jq -r .releaseId "$d/b-version-after.json")" == "$rel" && "$rel" != "$(jq -r .release "$d/a-state-before.json")" ]] &&
      [[ "$(jq -c "{realization, release, generation, incarnation}" "$d/a-state-before.json")" == "$(jq -c "{realization, release, generation, incarnation}" "$d/a-state-after.json")" ]] &&
      diff <(cut -d" " -f1,2 "$d/a-images-before.txt") <(cut -d" " -f1,2 "$d/a-images-after.txt") &&
      for s in api web worker dispatcher; do [[ "$(grep "^$s " "$d/a-images-before.txt" | cut -d" " -f3)" != "$(grep "^$s " "$d/a-images-after.txt" | cut -d" " -f3)" ]] || exit 1; done &&
      diff "$d/a-realization-before.txt" "$d/a-realization-after.txt" && diff "$d/a-data-before.txt" "$d/a-data-after.txt" &&
      grep -q "global latest build.env: $rel " "$d/b-build.txt"' _ "$d" "$rel"
  access_restore "$prev_access"
}
