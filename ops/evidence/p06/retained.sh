# shellcheck shell=bash
# WSLAB-P06 retained mode (--retained): a recorded, task-owned legacy
# local environment (WSLAB_P06_RETAINED, created by the pinned prior
# implementation in WSLAB_P06_BASELINE_CHECKOUT with its real bootstrap and
# holding waiting and terminal executions) is upgraded through the
# supported path (`make up`, which binds it to the frozen build) and its
# storage, credentials, identity, workflow history and application records
# are shown preserved. The before-snapshot is read with the baseline's own
# Compose definition, databases only. Rows that may hold synthetic personal
# fields are compared by digest. Sourced by ops/evidence/p06-evidence.sh.

RT_TERMINAL="'succeeded','rejected','expired','failed'"
# rt_snapshot <compose...>: one line per preserved fact or row.
rt_snapshot() {
  local env="$RT_ENV"
  "$@" exec -T postgres psql -U postgres -d wslab_app -X -At -v ON_ERROR_STOP=1 -c "
    select 'goose ' || max(version_id) from public.goose_db_version where is_applied;
    select 'ownership ' || environment_id || ' ' || repository_key from wslab_foundation.environment_ownership;
    select 'x ' || execution_id || ' ' || request_hash || ' ' || created_at from wslab_customer_service.executions;
    select 't ' || execution_id || ' ' || state || ' ' || state_version from wslab_customer_service.executions where state in ($RT_TERMINAL);
    select 'open ' || count(*) from wslab_customer_service.executions where state not in ($RT_TERMINAL);
    select 'd ' || md5(d::text) from wslab_customer_service.decisions d;
    select 'f ' || md5(f::text) from wslab_customer_service.followups f;
    select 'u ' || md5(u::text) from wslab_customer_service.usage_events u;
    select 'c ' || md5(c::text) from wslab_customer_service.contacts c;
    select 'm ' || md5(m::text) from wslab_tenancy.memberships m;" || return 1
  "$@" exec -T postgres psql -U postgres -d wslab_identity -X -At -v ON_ERROR_STOP=1 -c "
    select 'k ' || r.name || ' ' || u.username from user_entity u join realm r on r.id = u.realm_id where r.name = 'wslab-$env';" || return 1
  "$@" exec -T temporal-postgres psql -U postgres -d temporal_visibility -X -At -v ON_ERROR_STOP=1 -c "
    select 'w ' || workflow_id || ' ' || run_id || ' ' || status from executions_visibility where status <> 1;" || return 1
}

scenario_retained() {
  SCENARIO=retained; local d="$OUT/$SCENARIO"; mkdir -p "$d"
  local R="${WSLAB_P06_RETAINED:-}" base="${WSLAB_P06_BASELINE_CHECKOUT:-}" envd prev_access rel
  RT_ENV="$R"; envd="$ROOT/artifacts/private/environments/$R"
  [[ -n "$R" && -f "$ROOT/config/environments/$R.yaml" && -s "$envd/compose.env" && -f "$base/platform/local/compose.yaml" ]] ||
    { echo "--retained needs WSLAB_P06_RETAINED (a legacy local record with private state) and WSLAB_P06_BASELINE_CHECKOUT"; return 1; }
  [[ ! -e "$ROOT/artifacts/private/lifecycle/envs/$R.json" ]] || { echo "$R is lifecycle-managed, not a legacy local record"; return 1; }
  prev_access="$(access_now)"
  local old=(docker compose -p "wslab-$R" --project-directory "$base" -f "$base/platform/local/compose.yaml" --env-file "$envd/compose.env")
  {
    echo "baseline checkout $(git -C "$base" rev-parse HEAD); bound release $(sed -n 's/^WSLAB_RELEASE_ID=//p' "$envd/compose.env")"
    docker volume inspect -f '{{.Name}} {{.CreatedAt}}' "wslab-${R}_pgdata" "wslab-${R}_temporaldata" || echo "INSPECTION FAILED: volumes"
    echo "secrets $(cat "$envd"/secrets/* | sha256sum | cut -c1-16) instance $(sha256sum <"$envd/instance.env" | cut -c1-16)"
  } >"$d/inspection-before.txt" 2>&1
  step baseline-db-start "${old[@]}" up -d --wait --wait-timeout 120 postgres temporal-postgres || return 1
  rt_snapshot "${old[@]}" >"$d/snapshot-before.txt" 2>"$d/snapshot-before.err"; local sb=$?
  step baseline-db-stop "${old[@]}" stop postgres temporal-postgres
  check P06-RT-01 "retained storage inspected: both volumes present, private state present, complete before-snapshot read with the baseline definition" retained/snapshot-before.txt \
    bash -c '[[ $3 == 0 ]] && ! grep -q "INSPECTION FAILED" "$1" && [[ "$(grep -c "^wslab-" "$1")" == 2 ]] && grep -q "^goose [0-9]" "$2" &&
      grep -q "^ownership " "$2" && grep -q "^t " "$2" && grep -q "^k " "$2" && grep -q "^w " "$2"' _ "$d/inspection-before.txt" "$d/snapshot-before.txt" "$sb" || return 1

  # The supported upgrade path: the frozen build, then `make up`.
  step build make build || return 1
  rel="$(sed -n 's/^WSLAB_RELEASE_ID=//p' "$ROOT/artifacts/private/build/build.env")"
  step upgrade env ENV="$R" make up || return 1
  step access-r env ENV="$R" make access || return 1
  curl -sS --fail --cacert "$ROOT/artifacts/private/ca/rootCA.pem" https://localhost:8443/version >"$d/version-after.json"
  rt_snapshot env ENV="$R" bash "$ROOT/ops/wslab.sh" compose >"$d/snapshot-after.txt" 2>"$d/snapshot-after.err"; local sa=$?
  {
    docker volume inspect -f '{{.Name}} {{.CreatedAt}}' "wslab-${R}_pgdata" "wslab-${R}_temporaldata" || echo "INSPECTION FAILED: volumes"
    echo "secrets $(cat "$envd"/secrets/* | sha256sum | cut -c1-16) instance $(sha256sum <"$envd/instance.env" | cut -c1-16)"
  } >"$d/inspection-after.txt" 2>&1
  comm -23 <(grep -Ev '^(open) ' "$d/snapshot-before.txt" | sort) <(sort "$d/snapshot-after.txt") >"$d/lost-or-changed.txt"
  printf 'before %s lines, after %s lines, lost or changed %s\n' "$(wc -l <"$d/snapshot-before.txt")" "$(wc -l <"$d/snapshot-after.txt")" \
    "$(wc -l <"$d/lost-or-changed.txt")" >"$d/preservation.txt"
  check P06-RT-02 "make up rebinds the legacy record to the frozen release (version: release, revision, clean source)" retained/version-after.json \
    bash -c '[[ "$(jq -r .releaseId "$1")" == "$2" && "$(jq -r .sourceRevision "$1")" == "$3" && "$(jq -r .sourceState "$1")" == clean &&
      "$(jq -r .environmentId "$1")" == "$4" ]] &&
      b() { grep -E "^WSLAB_(RELEASE_ID|SOURCE_REVISION|SOURCE_STATE|[A-Z]+_IMAGE_ID)=" "$1" | sort; } && diff <(b "$5/binding.env") <(b "$6/releases/$2.env")' _ \
    "$d/version-after.json" "$rel" "$(git -C "$ROOT" rev-parse HEAD)" "$R" "$envd" "$ROOT/artifacts/private/build"
  check P06-RT-03 "upgrade preserved volumes (same creation), credentials, ownership, schema, identity users, closed workflow histories and every application row" retained/preservation.txt \
    bash -c '[[ $5 == 0 && ! -s "$4" ]] && ! grep -q "INSPECTION FAILED" "$3" && diff <(sed 1d "$1") "$3" &&
      [[ "$(grep "^goose " "$2")" == "$(grep "^goose " "$6")" ]]' _ \
    "$d/inspection-before.txt" "$d/snapshot-before.txt" "$d/inspection-after.txt" "$d/lost-or-changed.txt" "$sa" "$d/snapshot-after.txt"
  step smoke-r env ENV="$R" make smoke
  step journey-r env ENV="$R" WSLAB_MCP_OUT="$d/mcp" bash "$ROOT/ops/wslab.sh" test-mcp -run '^TestRealClientFollowupJourney$'
  check P06-RT-04 "the upgraded retained environment passes smoke and a new MCP follow-up journey (one effect)" retained/smoke-r.log \
    bash -c 'grep -q "^ok " "$1" && ! grep -Eq -- "--- (FAIL|SKIP):" "$1" && grep -q -- "--- PASS: TestRealClientFollowupJourney" "$2" &&
      ! grep -Eq -- "--- (FAIL|SKIP):" "$2"' _ "$d/smoke-r.log" "$d/journey-r.log"
  access_restore "$prev_access"
}
