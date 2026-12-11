#!/usr/bin/env bash
# WSLAB local command layer. The Makefile is the documented entrypoint; every
# function here is a thin wrapper over native Go, pnpm, Docker Compose and
# mkcert. Nothing here calls a cloud API or requires cloud credentials.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PINNED_GO="go1.26.12"
PINNED_NODE="v24.23.0"
PINNED_PNPM="10.34.9"
MKCERT_MODULE="filippo.io/mkcert@v1.4.4"
SQLC_IMAGE="sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537"
GOLANGCI_IMAGE="golangci/golangci-lint:v2.15.0-alpine@sha256:2ba875b990f1d8501ad4ec19be1ea0701e316ec3a4b764f7b129f62f01318bbf"
GOVULNCHECK_MODULE="golang.org/x/vuln/cmd/govulncheck@v1.10.0"
ENTRY_URL="https://localhost:8443"

PRIVATE="$ROOT/artifacts/private"
CAROOT_DIR="$PRIVATE/ca"
TLS_DIR="$PRIVATE/tls"
BUILD_DIR="$PRIVATE/build"
COMPOSE_FILE="platform/local/compose.yaml"

log() { printf '\033[1m==>\033[0m %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# ctl runs the repository's wslabctl, built (cached) into the private bin
# directory: `go run` would turn every non-zero exit into 1, hiding the
# rejection (4) and admission (75) codes of the lifecycle commands.
ctl() {
  local bin="$ROOT/artifacts/private/bin/wslabctl"
  (umask 077; mkdir -p "${bin%/*}") && go build -o "$bin" ./ops/wslabctl || return 1
  "$bin" "$@"
}

# Reads KEY=VALUE lines from stdin as data: a key must equal one of the
# listed names, and its value is assigned literally, never evaluated or
# expanded. Used for `wslabctl source-id` output and for build.env, which
# carry Git-derived text.
read_assignments() { # read_assignments <label> <key>... <input
  local label="$1" line key allowed known
  shift
  while IFS= read -r line || [[ -n "$line" ]]; do
    key="${line%%=*}" known=""
    if [[ "$line" == *=* ]]; then
      for allowed in "$@"; do [[ "$key" == "$allowed" ]] && known=1; done
    fi
    [[ -n "$known" ]] || die "$label: unexpected key '$(printf '%.40s' "${key//[^A-Za-z0-9_]/?}")'"
    printf -v "$key" '%s' "${line#*=}"
  done
}
mkcert() { CAROOT="$CAROOT_DIR" go run "$MKCERT_MODULE" "$@"; }

# ---------------------------------------------------------------------------
# Environment selection: explicit, validated, never inferred from the folder.
# ---------------------------------------------------------------------------
# A developer record config/environments/<id>.yaml is "unmanaged"; any other
# id must be owned by the lifecycle ledger (WSLAB-P06), whose immutable
# realization supplies the record and the release binding.
select_env() {
  local id="${ENV:-}"
  [[ -n "$id" ]] || die "select an environment explicitly, e.g. ENV=local-dev"
  [[ "$id" =~ ^[a-z][a-z0-9-]{1,61}[a-z0-9]$ ]] || die "invalid ENV value"
  ENV_ID="$id"
  ENV_DIR="$PRIVATE/environments/$ENV_ID"
  MANAGED="" LC_TOKEN="unmanaged" LC_WORKSPACE="unmanaged"
  ENV_FILE="config/environments/$id.yaml"
  BINDING="$ENV_DIR/binding.env"
  if [[ ! -f "$ENV_FILE" ]]; then
    local lc
    lc="$(ctl lifecycle resolve -id "$id")" || die "no environment record $ENV_FILE and no lifecycle realization for $id"
    read_assignments "wslabctl lifecycle resolve" LC_RECORD LC_BINDING LC_PROJECT LC_TOKEN LC_WORKSPACE LC_INCARNATION LC_PHASE LC_REALIZATION LC_KIND <<<"$lc"
    MANAGED=1 ENV_FILE="${LC_RECORD#"$ROOT/"}" BINDING="$ROOT/${LC_BINDING#"$ROOT/"}" ENV_KIND="$LC_KIND"
    # The banner goes to interactive terminals only: harnesses parse output.
    if [[ -t 2 ]]; then log "$id: lifecycle-managed $LC_KIND, incarnation $LC_INCARNATION, realization $LC_REALIZATION ($LC_PHASE)"; fi
  fi
  # Validate before any mutation, then render non-secret runtime variables.
  ctl validate-env "$ENV_FILE" >/dev/null || die "environment record $ENV_FILE is invalid"
  RUNTIME_ENV="$(ctl runtime-env "$ENV_FILE")" || die "environment $ENV_ID is not runnable locally"
}

ensure_private_dirs() {
  umask 077
  mkdir -p "$PRIVATE" "$ENV_DIR/secrets" "$ENV_DIR/otel" "$ENV_DIR/observability" "$BUILD_DIR"
  chmod 0700 "$PRIVATE" "$PRIVATE/environments" "$ENV_DIR" "$ENV_DIR/secrets"
  # The collector writes its fixture file here as the host user.
  chmod 0700 "$ENV_DIR/otel"
  # Prometheus, Loki, Tempo and Grafana data (WSLAB-P05), as the host user.
  chmod 0700 "$ENV_DIR/observability"
}

# Commands that only observe or stop an environment never create its
# private state: missing material means it was never materialized here.
require_materialized() {
  local f
  for f in "$ENV_DIR/instance.env" "$ENV_DIR/secrets/postgres_superuser_password" "$ENV_DIR/secrets/grafana_admin_password" \
    "$CAROOT_DIR/rootCA.pem" "$TLS_DIR/entry.pem"; do
    [[ -s "$f" ]] || die "$ENV_ID is not materialized here ($f missing); nothing was created (run make up ENV=$ENV_ID)"
  done
}

# Secrets are generated once and never overwritten. Files are 0644 inside a
# 0700 directory: only the owner can reach them on the host, while the
# non-root container users (postgres, distroless nonroot) can read the
# individual bind-mounted files.
ensure_secrets() {
  ensure_private_dirs
  local name path
  for name in postgres_superuser_password migrator_password app_runtime_password keycloak_db_password keycloak_bootstrap_secret \
    temporal_superuser_password temporal_schema_password temporal_runtime_password grafana_admin_password; do
    path="$ENV_DIR/secrets/$name"
    if [[ ! -s "$path" ]]; then
      (umask 022; openssl rand -hex 24 >"$path")
      log "generated local secret $name for $ENV_ID (not printed)"
    fi
    chmod 0644 "$path"
  done
  # Synthetic fixture-user passwords (WSLAB-P02): generated once, never
  # rotated by a rerun, never printed. Read by `make seed` and the E2E login.
  mkdir -p "$ENV_DIR/identity-fixtures"; chmod 0700 "$ENV_DIR/identity-fixtures"
  for name in tenant-a-operator tenant-a-viewer tenant-b-operator multi-tenant-operator foreign-operator; do
    path="$ENV_DIR/identity-fixtures/$name"
    if [[ ! -s "$path" ]]; then
      (umask 022; openssl rand -hex 16 >"$path")
      log "generated fixture password for $name in $ENV_ID (not printed)"
    fi
    chmod 0644 "$path"
  done
  # The record's secret references must point at these files.
  grep -q "WSLAB_SECRET_RUNTIME_PASSWORD=artifacts/private/environments/$ENV_ID/secrets/app_runtime_password" <<<"$RUNTIME_ENV" ||
    die "record secretRefs.runtimePassword must reference artifacts/private/environments/$ENV_ID/secrets/app_runtime_password"
  grep -q "WSLAB_SECRET_MIGRATOR_PASSWORD=artifacts/private/environments/$ENV_ID/secrets/migrator_password" <<<"$RUNTIME_ENV" ||
    die "record secretRefs.migrationPassword must reference artifacts/private/environments/$ENV_ID/secrets/migrator_password"
}

# The instance record is materialized once; rerunning `up` keeps its identity.
ensure_instance() {
  local f="$ENV_DIR/instance.env"
  if [[ ! -s "$f" ]]; then
    local uuid
    uuid="$(cat /proc/sys/kernel/random/uuid 2>/dev/null || openssl rand -hex 16)"
    printf 'WSLAB_CREATED_BY_EVENT=%s-%s\nWSLAB_INSTANCE_MATERIALIZED_AT=%s\n' \
      "$([[ -n "$MANAGED" ]] && echo "lifecycle-$ENV_ID-i$LC_INCARNATION" || echo local-bootstrap)" "$uuid" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$f"
    log "materialized instance record $f"
  fi
}

ensure_tls() {
  umask 077
  mkdir -p "$CAROOT_DIR" "$TLS_DIR"
  chmod 0700 "$CAROOT_DIR" "$TLS_DIR"
  local leaf="$TLS_DIR/entry.pem" key="$TLS_DIR/entry-key.pem"
  if [[ ! -s "$CAROOT_DIR/rootCA.pem" || ! -s "$leaf" || "$CAROOT_DIR/rootCA.pem" -nt "$leaf" ]]; then
    log "issuing local TLS leaf (project-local mkcert CA in $CAROOT_DIR; root key stays there)"
    mkcert -cert-file "$leaf" -key-file "$key" \
      localhost 127.0.0.1 ::1 wslab-entry.wslab.svc.cluster.local entry >/dev/null 2>&1 ||
      die "mkcert failed"
  fi
  # Leaf key: see ensure_secrets for the permission rationale. Root key stays 0600.
  chmod 0644 "$leaf" "$key"
  # The root certificate is public (no key material); containers running as
  # non-root users (API JWKS client, tester) must be able to read it.
  chmod 0644 "$CAROOT_DIR/rootCA.pem"
  chmod 0600 "$CAROOT_DIR/rootCA-key.pem"
}

# Release binding (WSLAB-P06). Each environment runs the release bound to
# it, never "whichever build is newest": a developer record is (re)bound to
# the current build only by `make up`/`make migrate` (rebind=1); a managed
# environment's binding is the immutable realization's binding.env, changed
# only by an accepted lifecycle update. The bound image IDs must still be
# the local images tagged with the release.
BUILD_KEYS=(WSLAB_RELEASE_ID WSLAB_SOURCE_REVISION WSLAB_SOURCE_REF WSLAB_SOURCE_STATE WSLAB_SOURCE_CONTENT_DIGEST
  WSLAB_SOURCE_FILE_COUNT WSLAB_API_IMAGE_ID WSLAB_WEB_IMAGE_ID WSLAB_ENTRY_IMAGE_ID WSLAB_WORKER_IMAGE_ID WSLAB_BUILT_AT)
NO_CREATE= # set only by `prepare_runtime no-create`, never inherited from the caller
load_build() { # load_build [rebind]
  if [[ "${1:-}" == rebind && -z "$MANAGED" ]]; then
    [[ -s "$BUILD_DIR/build.env" ]] || die "no local build found: run make build"
    read_assignments "$BUILD_DIR/build.env" "${BUILD_KEYS[@]}" <"$BUILD_DIR/build.env"
    if [[ ! -s "$BINDING" ]] || ! cmp -s "$BUILD_DIR/build.env" "$BINDING"; then
      (umask 077; mkdir -p "$ENV_DIR"; cp "$BUILD_DIR/build.env" "$BINDING.tmp" && mv "$BINDING.tmp" "$BINDING")
      log "bound $ENV_ID to release $WSLAB_RELEASE_ID"
    fi
  fi
  [[ -s "$BINDING" ]] || die "$ENV_ID has no release binding ($BINDING); run make up ENV=$ENV_ID${MANAGED:+ through env-reconcile}"
  read_assignments "$BINDING" "${BUILD_KEYS[@]}" <"$BINDING"
  export "${BUILD_KEYS[@]}"
  [[ -n "${WSLAB_RELEASE_ID:-}" ]] || die "$BINDING has no WSLAB_RELEASE_ID"
  # A command that creates no container (stop, exec, ps, logs, the
  # teardown export) never starts an image by its tag, so it does not need
  # the tags: a teardown must work even if the release was retagged or its
  # images are gone from the image store.
  [[ "${NO_CREATE:-}" == 1 ]] && return 0
  local img var id
  for img in api web entry worker; do
    var="WSLAB_${img^^}_IMAGE_ID"
    docker image inspect "wslab-$img:$WSLAB_RELEASE_ID" >/dev/null 2>&1 ||
      die "image wslab-$img:$WSLAB_RELEASE_ID missing (bound release of $ENV_ID)"
    id="$(docker image inspect -f '{{.Id}}' "wslab-$img:$WSLAB_RELEASE_ID")"
    [[ "$id" == "${!var:-}" ]] || die "image wslab-$img:$WSLAB_RELEASE_ID is $id, not the bound ${!var} (retagged or rebuilt)"
  done
}

write_compose_env() {
  COMPOSE_ENV="$ENV_DIR/compose.env"
  {
    printf '%s\n' "$RUNTIME_ENV"
    grep -E '^WSLAB_(RELEASE_ID|SOURCE_REVISION|API_IMAGE_ID|WORKER_IMAGE_ID)=' "$BINDING"
    printf 'WSLAB_ENV_RECORD_REL=%s\n' "$ENV_FILE"
    printf '%s\n' "$PORTS"
    printf 'WSLAB_OWNER_WORKSPACE=%s\nWSLAB_OWNER_TOKEN=%s\n' "$LC_WORKSPACE" "$LC_TOKEN"
    cat "$ENV_DIR/instance.env"
    printf 'WSLAB_SECRETS_DIR=%s\n' "$ENV_DIR/secrets"
    printf 'WSLAB_TLS_DIR=%s\n' "$TLS_DIR"
    printf 'WSLAB_CA_PUBLIC=%s\n' "$CAROOT_DIR/rootCA.pem"
    printf 'WSLAB_FIXTURE_PASSWORD_DIR=%s\n' "$ENV_DIR/identity-fixtures"
    printf 'WSLAB_OTEL_DIR=%s\n' "$ENV_DIR/otel"
    printf 'WSLAB_OBSERVABILITY_DIR=%s\n' "$ENV_DIR/observability"
    printf 'WSLAB_HOST_UID=%s\nWSLAB_HOST_GID=%s\n' "$(id -u)" "$(id -g)"
    printf 'WSLAB_GOMODCACHE=%s\n' "$(go env GOMODCACHE)"
  } >"$COMPOSE_ENV"
}

compose() {
  docker compose --project-directory "$ROOT" -f "$COMPOSE_FILE" --env-file "$COMPOSE_ENV" "$@"
}

# prepare_runtime [materialize|no-create]: only `up`, `migrate`, `seed`
# (developer records) and a lifecycle create may create private state or
# bind a release; every other command reads what exists and fails otherwise.
# no-create: the command creates no container (see load_build).
prepare_runtime() {
  select_env
  [[ "${1:-}" == no-create ]] && NO_CREATE=1
  if [[ "${1:-}" == materialize ]]; then
    [[ -n "$MANAGED" && "${WSLAB_LIFECYCLE_OP:-}" != create && ! -s "$ENV_DIR/instance.env" ]] &&
      die "$ENV_ID is managed: its private state is created only by its lifecycle create"
    load_build rebind
    ensure_secrets
    ensure_instance
    ensure_tls
    PORTS="$(ctl lifecycle ports -id "$ENV_ID")" || die "no local port slot for $ENV_ID"
  else
    load_build
    require_materialized
    PORTS="$(ctl lifecycle ports -id "$ENV_ID" -lookup)" || die "$ENV_ID has no port allocation; nothing was created"
  fi
  write_compose_env
  GRAFANA_URL="http://127.0.0.1:$(sed -n 's/^WSLAB_GRAFANA_PORT=//p' <<<"$PORTS")"
  export WSLAB_GRAFANA_URL="$GRAFANA_URL"
}

# ---------------------------------------------------------------------------
# Access selector (WSLAB-P06): one container, wslab-access, publishes the
# canonical https://localhost:8443 on 127.0.0.1 and forwards TCP (TLS stays
# end to end with the selected environment's entry) over that environment's
# private network. Switching replaces only this forwarder; every runtime
# keeps running privately. The daemon's container labels are the record of
# the selection, so every checkout on this daemon sees the same one.
# ---------------------------------------------------------------------------
ACCESS_NAME="wslab-access"
ACCESS_IMAGE="nginxinc/nginx-unprivileged:1.30.3-alpine3.23@sha256:b3f2436575bd5be7386518084d842dac414ab4962712afa31e99e0942a56e3b2"

access_target() { # prints "<env-id> <compose project>" of the selection, or nothing
  docker ps --filter "name=^${ACCESS_NAME}\$" --filter label=dev.wslab.access=1 \
    --format '{{.Label "dev.wslab.access.target"}} {{.Label "dev.wslab.access.project"}}'
}

project_name() { grep '^COMPOSE_PROJECT_NAME=' <<<"$RUNTIME_ENV" | cut -d= -f2; }

# Never terminate or silently replace an unrelated listener on 8443.
check_port() {
  if [[ -z "$(docker ps -a --filter "name=^${ACCESS_NAME}\$" -q)" ]] && (exec 3<>/dev/tcp/127.0.0.1/8443) 2>/dev/null; then
    local who="unknown process"
    command -v lsof >/dev/null && who="$(lsof -nP -iTCP:8443 -sTCP:LISTEN 2>/dev/null | awk 'NR==2{print $1" pid "$2}')"
    die "127.0.0.1:8443 is already in use by ${who:-unknown process} (not the WSLAB access selector); the canonical port is not reassigned"
  fi
}

select_access() {
  local project net conf
  project="$(project_name)"
  [[ -n "$(compose ps --status running -q entry)" ]] || die "$ENV_ID has no running entry: make up ENV=$ENV_ID first"
  check_port
  net="${project}_default"
  conf="$PRIVATE/access/nginx.conf"
  (umask 022; mkdir -p "$PRIVATE/access"; chmod 0755 "$PRIVATE/access"
   # Passthrough holds two connections per client session; size for the concurrency suites (80+ parallel calls).
   printf '%s\n' 'worker_processes 1;' 'pid /tmp/nginx.pid;' 'events { worker_connections 4096; }' \
     'stream {' '  resolver 127.0.0.11 valid=5s ipv6=off;' '  server {' '    listen 8443;' '    set $entry entry:8443;' \
     '    proxy_pass $entry;' '    proxy_connect_timeout 5s;' '  }' '}' >"$conf.tmp" && mv "$conf.tmp" "$conf"; chmod 0644 "$conf")
  docker rm -f "$ACCESS_NAME" >/dev/null 2>&1 || true
  docker run -d --name "$ACCESS_NAME" --label dev.wslab.access=1 --label "dev.wslab.access.target=$ENV_ID" \
    --label "dev.wslab.access.project=$project" --network "$net" -p 127.0.0.1:8443:8443 --read-only --tmpfs /tmp \
    --restart unless-stopped -v "$conf:/etc/nginx/nginx.conf:ro" "$ACCESS_IMAGE" >/dev/null ||
    die "could not start the access selector for $ENV_ID"
  wait_edge_ready 60
  verify_access
}

# The selected entry must answer as this environment (TLS verified).
verify_access() {
  local v
  v="$(curl -sS --fail --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/version")" || die "access check: /version failed"
  [[ "$(jq -r '.environmentId // empty' <<<"$v")" == "$ENV_ID" && "$(jq -r '.releaseId // empty' <<<"$v")" == "$WSLAB_RELEASE_ID" ]] ||
    die "access check: https://localhost:8443 answers as $(jq -r '"\(.environmentId) \(.releaseId)"' <<<"$v"), not $ENV_ID $WSLAB_RELEASE_ID"
  log "access: https://localhost:8443 -> $(jq -r '"\(.environmentId) (\(.environmentKind), target \(.runtimeTarget), release \(.releaseId), source \(.sourceRevision // "unborn"))"' <<<"$v")"
}

# Commands that act through the public entry require it to be this
# environment: a test can never run against another selection.
require_access() {
  local t
  t="$(access_target)"
  [[ "${t%% *}" == "$ENV_ID" && "${t#* }" == "$(project_name)" ]] ||
    die "https://localhost:8443 is not selected for $ENV_ID (selected: ${t:-none}); run make access ENV=$ENV_ID"
  verify_access
}

cmd_access() { prepare_runtime; select_access; }

wait_edge_ready() {
  local deadline=$((SECONDS + ${1:-90})) code
  while ((SECONDS < deadline)); do
    code="$(curl -sS -o /dev/null -w '%{http_code}' --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/health/ready" 2>/dev/null || true)"
    [[ "$code" == "200" ]] && { log "edge readiness: 200 (TLS verified)"; return 0; }
    sleep 2
  done
  die "edge readiness did not reach 200 within the bounded wait (last: ${code:-none})"
}

# ---------------------------------------------------------------------------
# Commands
# ---------------------------------------------------------------------------
cmd_doctor() {
  local ok=1
  check() { printf '  %-28s %s\n' "$1" "$2"; }
  echo "WSLAB doctor (local only; no cloud calls)"
  check "os" "$(uname -srm)$(grep -qi microsoft /proc/version 2>/dev/null && echo ' (WSL)')"
  check "shell" "${SHELL:-unknown}"
  local gov; gov="$(go env GOVERSION 2>/dev/null || echo missing)"
  check "go (effective in repo)" "$gov (pinned $PINNED_GO)"; [[ "$gov" == "$PINNED_GO" ]] || ok=0
  local nodev; nodev="$(node --version 2>/dev/null || echo missing)"
  check "node" "$nodev (pinned $PINNED_NODE)"; [[ "$nodev" == "$PINNED_NODE" ]] || ok=0
  local pnpmv; pnpmv="$(pnpm --version 2>/dev/null || echo missing)"
  check "pnpm" "$pnpmv (pinned $PINNED_PNPM)"; [[ "$pnpmv" == "$PINNED_PNPM" ]] || ok=0
  check "docker context" "$(docker context show 2>/dev/null || echo unavailable)"
  if docker info >/dev/null 2>&1; then
    check "docker engine" "$(docker version --format '{{.Server.Version}}')"
    check "docker resources" "$(docker info --format '{{.NCPU}} CPU, {{.MemTotal}} bytes')"
  else check "docker engine" "UNAVAILABLE"; ok=0; fi
  check "compose" "$(docker compose version --short 2>/dev/null || echo missing)"
  docker compose version >/dev/null 2>&1 || ok=0
  local tool
  for tool in curl jq openssl git; do
    check "$tool" "$(command -v "$tool" >/dev/null && echo present || echo MISSING)"
    command -v "$tool" >/dev/null || ok=0
  done
  check "mkcert" "$MKCERT_MODULE via go run"
  check "local CA" "$([[ -s "$CAROOT_DIR/rootCA.pem" ]] && echo "present ($CAROOT_DIR)" || echo 'absent (make bootstrap)')"
  check "NSS certutil" "$(command -v certutil >/dev/null && echo present || echo 'absent (browser trust on Linux needs libnss3-tools)')"
  # The browser suites (make test-e2e, make test-mcp) use Playwright channel
  # chrome: Google Chrome itself, not a bundled Chromium. Not needed for up.
  local chrome=absent
  [[ -x /opt/google/chrome/chrome || -d "/Applications/Google Chrome.app" ]] && chrome=present
  command -v google-chrome >/dev/null && chrome=present
  check "Google Chrome" "$([[ $chrome == present ]] && echo present || echo 'absent (make test-e2e and make test-mcp need it)')"
  if (exec 3<>/dev/tcp/127.0.0.1/8443) 2>/dev/null; then
    check "127.0.0.1:8443" "IN USE: $(docker ps --filter publish=8443 --format '{{.Names}} -> {{.Label "dev.wslab.access.target"}}' | head -1)"
  else check "127.0.0.1:8443" "free"; fi
  check "memory available" "$(awk '/MemAvailable/{printf "%d MiB", $2/1024}' /proc/meminfo 2>/dev/null)"
  check "disk free (repo)" "$(df -h "$ROOT" | awk 'NR==2{print $4}')"
  ((ok)) && echo "doctor: OK" || { echo "doctor: prerequisites missing or mismatched"; return 1; }
}

cmd_bootstrap() {
  log "Go modules (locked by go.sum)"; go mod download && go mod verify
  log "pnpm workspace (frozen lockfile)"; pnpm install --frozen-lockfile
  ensure_tls
  if [[ -n "${ENV:-}" ]]; then select_env; ensure_secrets; ensure_instance; fi
  cat <<EOF
bootstrap: done. Existing secrets and certificates were not overwritten.
Trust (explicit, changes OS/browser trust stores; run once): make trust
EOF
}

cmd_trust() {
  ensure_tls
  log "installing the project-local CA into the OS/NSS trust stores of THIS machine"
  mkcert -install
  cat <<EOF
Public CA certificate: $CAROOT_DIR/rootCA.pem (share only this file with clients).
Windows host browsers with WSL: import rootCA.pem into the Windows "Trusted Root
Certification Authorities" store (see docs/engineering/development.md).
Node clients: NODE_EXTRA_CA_CERTS=$CAROOT_DIR/rootCA.pem (does not affect browsers).
EOF
}

# Declared generated outputs: <directory> <glob of generated files>.
GENERATED=(
  "apps/api/internal/httpgen|*.gen.go"
  "internal/platform/database/dbgen|*"
  "packages/api-client/src|*.gen.ts"
  "capabilities/customer-service/adapters/postgres/sqlcgen|*"
)

generate_into() { # $1 = absolute output root ($ROOT for in-place)
  local out="$1"
  mkdir -p "$out/apps/api/internal/httpgen" "$out/internal/platform/database/dbgen" "$out/packages/api-client/src" \
    "$out/capabilities/customer-service/adapters/postgres/sqlcgen"
  # The config's `output:` wins over -o, so render a per-target copy.
  local ocfg; ocfg="$(mktemp -p "$ROOT" .gen-oapi-XXXXXX.yaml)"
  sed "s#^output: .*#output: ${out:-$ROOT}/apps/api/internal/httpgen/httpgen.gen.go#" \
    apps/api/internal/httpgen/oapi-codegen.yaml >"$ocfg"
  go tool oapi-codegen -config "$ocfg" contracts/http/openapi.yaml || { rm -f "$ocfg"; return 1; }
  rm -f "$ocfg"
  local cfg; cfg="$(mktemp -p "$ROOT" .sqlc-XXXXXX.yaml)"
  local rel="${out#"$ROOT"}"; rel="${rel#/}"
  sed -E "s#^( +out: )#\1${rel:+$rel/}#" sqlc.yaml >"$cfg"
  docker run --rm -v "$ROOT:/src" -w /src -u "$(id -u):$(id -g)" "$SQLC_IMAGE" generate -f "/src/$(basename "$cfg")" >&2 ||
    { rm -f "$cfg"; return 1; }
  rm -f "$cfg"
  (cd packages/api-client && pnpm exec openapi-typescript ../../contracts/http/openapi.yaml \
    --output "${out:-$ROOT}/packages/api-client/src/schema.gen.ts" >/dev/null)
}

cmd_generate() {
  log "generating Go (oapi-codegen, sqlc) and TypeScript (openapi-typescript) outputs"
  generate_into "$ROOT"
  gofmt -l apps internal | grep . && die "generated Go is not gofmt-clean" || true
  log "generated: ${GENERATED[*]}"
}

list_outputs() { # $1 root -> relative paths of declared outputs present
  local root="$1" spec dir glob
  for spec in "${GENERATED[@]}"; do
    dir="${spec%%|*}"; glob="${spec##*|}"
    [[ -d "$root/$dir" ]] || continue
    (cd "$root/$dir" && find . -maxdepth 1 -type f -name "$glob" ! -name 'generate.go' ! -name 'oapi-codegen.yaml' ! -name 'index.ts' | sed "s#^\./#$dir/#")
  done | sort
}

cmd_check_generated() {
  # Two isolated regenerations under task-owned temporary directories, removed
  # afterwards whatever the result.
  local a b rc=0
  a="$(mktemp -d -p "$ROOT" .gen-a-XXXXXX)"; b="$(mktemp -d -p "$ROOT" .gen-b-XXXXXX)"
  compare_generated "$a" "$b" || rc=$?
  rm -rf -- "$a" "$b"
  return "$rc"
}
compare_generated() {
  local a="$1" b="$2" fail=0 f
  generate_into "$a" || return 1
  generate_into "$b" || return 1
  if ! diff -r "$a" "$b" >/dev/null; then echo "generation is not deterministic between two runs"; fail=1; fi
  if ! diff <(list_outputs "$a") <(list_outputs "$ROOT") >"$a.set.diff"; then
    echo "generated output set differs (< expected, > present):"; cat "$a.set.diff"; fail=1
  fi
  rm -f "$a.set.diff"
  while read -r f; do
    [[ -f "$ROOT/$f" ]] || continue
    cmp -s "$a/$f" "$ROOT/$f" || { echo "modified generated file: $f"; fail=1; }
  done < <(list_outputs "$a")
  if ((fail)); then
    echo "error: generated outputs drifted: run make generate" >&2
    return 1
  fi
  echo "check-generated: $(list_outputs "$a" | wc -l) declared outputs match two isolated regenerations"
}

cmd_check() {
  # Every step runs even after a failure so one blocked step (for example a
  # network-restricted vulnerability database) cannot hide other results; the
  # command still fails if any step failed. No step can be skipped.
  local failed=()
  step() {
    local name="$1" rc; shift; log "$name"
    # A subshell keeps errexit effective inside the step and contains `die`.
    set +e; (set -e; "$@"); rc=$?; set -e
    ((rc == 0)) || failed+=("$name")
  }
  step "contracts" cmd_check_contracts
  step "Go formatting" check_gofmt
  step "go vet" go vet ./...
  step "golangci-lint" docker run --rm -v "$ROOT:/src" -v "$(go env GOMODCACHE):/go/pkg/mod:ro" -w /src \
    -e GOFLAGS=-mod=mod -e GOPROXY=off -e GOTOOLCHAIN=local "$GOLANGCI_IMAGE" golangci-lint run ./...
  # Build-tagged test code (entry, integration, smoke) needs a live stack to
  # run but is compiled and linted here, so its findings cannot hide behind
  # the untagged result.
  step "golangci-lint (tagged tests)" docker run --rm -v "$ROOT:/src" -v "$(go env GOMODCACHE):/go/pkg/mod:ro" -w /src \
    -e GOFLAGS=-mod=mod -e GOPROXY=off -e GOTOOLCHAIN=local "$GOLANGCI_IMAGE" golangci-lint run --build-tags entry,integration,smoke,mcp ./tests/...
  step "go test (unit, contract, architecture)" go test -count=1 ./...
  step "govulncheck" go run "$GOVULNCHECK_MODULE" ./...
  step "records and proposals" check_records
  step "prettier" pnpm format:check
  step "eslint" pnpm lint
  step "tsc" pnpm typecheck
  step "web unit tests" pnpm --filter @wslab/web test
  step "web boundary" cmd_web_boundary
  step "generated outputs" cmd_check_generated
  step "convention fixtures" cmd_test_conventions
  step "repository conventions" cmd_check_conventions
  if ((${#failed[@]})); then
    printf 'check: FAILED steps: %s\n' "$(IFS=,; echo "${failed[*]}")" >&2
    return 1
  fi
  echo "check: OK"
}
# Canonical contract gate (WSLAB-P03): OpenAPI policy, the MCP profile and
# its JSON Schema 2020-12 schemas/fixtures, OpenAPI<->MCP mapping, the
# schemas the MCP server actually publishes, and negative mutations.
cmd_check_contracts() {
  go test -count=1 ./contracts/ ./apps/api/internal/httpgen/ ./apps/api/internal/mcpapi/
}
check_gofmt() {
  local out; out="$(gofmt -l apps capabilities contracts internal ops database tests)"
  [[ -z "$out" ]] || { echo "$out"; return 1; }
}
check_records() {
  ctl validate-env config/environments/*.yaml config/environments/examples/*.yaml >/dev/null &&
    ctl validate-deploy config/deployment/proposed/*.yaml >/dev/null &&
    ctl validate-release releases/examples/*.yaml >/dev/null
}

# Next must not gain database access, Go internals or a competing backend path.
cmd_web_boundary() {
  local bad
  bad="$(grep -rEn --include='*.ts' --include='*.tsx' --include='*.mjs' \
    -e "from ['\"](pg|postgres|@prisma|drizzle-orm|mysql2)" -e 'WSLAB_DB_' -e "['\"]use server['\"]" \
    apps/web/app apps/web/*.ts apps/web/*.mjs packages 2>/dev/null || true)"
  [[ -z "$bad" ]] || { echo "$bad"; die "web boundary violation (database/server action in Next or shared packages)"; }
  [[ ! -d apps/web/app/api ]] || die "Next route handlers under app/api would compete with the Go API"
  grep -rqE "NEXT_PUBLIC_" apps/web packages --include='*.ts' --include='*.tsx' --include='*.mjs' \
    --exclude-dir=node_modules --exclude-dir=.next && die "NEXT_PUBLIC_* would bake environment values into the bundle" || true
  echo "web boundary: OK"
}

# ---------------------------------------------------------------------------
# Repository conventions (ADR-0014, CONTRIBUTING.md). Read-only: no commit,
# tag, release or remote setting is created or changed here.
# ---------------------------------------------------------------------------
CONVENTIONS="ops/conventions/conventions.mjs"

# A vendored skill is usable only when its bytes match the pinned lock entry.
check_skill_pins() {
  local dir name want got
  for dir in .agents/skills/*/; do
    name="$(basename "$dir")"
    want="$(jq -r --arg n "$name" '.skills[$n].computedHash // empty' skills-lock.json)"
    [[ -n "$want" ]] || continue # repository-owned wrapper, not an upstream pin
    got="$(sha256sum "$dir/SKILL.md" | cut -d' ' -f1)"
    [[ "$got" == "$want" ]] || die "vendored skill $name does not match skills-lock.json ($got != $want)"
    echo "skill $name: pinned content verified ($(jq -r --arg n "$name" '.skills[$n].source + "@" + .skills[$n].commit' skills-lock.json))"
  done
}

cmd_check_conventions() {
  check_skill_pins
  node "$CONVENTIONS" check
}

cmd_test_conventions() { node --test "ops/conventions/conventions.test.mjs"; }

cmd_check_release() {
  [[ -n "${RELEASE_VERSION:-}" ]] || die "pass RELEASE_VERSION=vX.Y.Z or vX.Y.Z-rc.N"
  local args=(release "$RELEASE_VERSION")
  [[ -n "${RELEASE_DESCRIPTOR:-}" ]] && args+=(--descriptor "$RELEASE_DESCRIPTOR")
  [[ "${PUBLICATION_READY:-}" == "1" ]] && args+=(--publication-ready)
  node "$CONVENTIONS" "${args[@]}"
}

cmd_hooks() { ops/conventions/install-hooks.sh; }

cmd_build() {
  ensure_private_dirs_build() { umask 077; mkdir -p "$BUILD_DIR"; chmod 0700 "$PRIVATE" "$BUILD_DIR" 2>/dev/null || true; }
  ensure_private_dirs_build
  local ids SOURCE_REVISION SOURCE_REF SOURCE_STATE SOURCE_CONTENT_DIGEST SOURCE_FILE_COUNT
  ids="$(ctl source-id -manifest "$BUILD_DIR/source-manifest.txt")"
  read_assignments "wslabctl source-id" SOURCE_REVISION SOURCE_REF SOURCE_STATE SOURCE_CONTENT_DIGEST SOURCE_FILE_COUNT <<<"$ids"
  local release="local-${SOURCE_CONTENT_DIGEST#sha256:}"; release="${release:0:18}"
  local secret_args=()
  if [[ -n "${WSLAB_BUILD_EXTRA_CA:-}" ]]; then
    [[ -s "$WSLAB_BUILD_EXTRA_CA" ]] || die "WSLAB_BUILD_EXTRA_CA does not name a CA bundle"
    secret_args=(--secret "id=extra_ca,src=$WSLAB_BUILD_EXTRA_CA")
  fi
  local labels=(--label "dev.wslab.release.id=$release" --label "dev.wslab.source.revision=${SOURCE_REVISION:-unborn}"
    --label "dev.wslab.source.ref=$SOURCE_REF"
    --label "dev.wslab.source.state=$SOURCE_STATE" --label "dev.wslab.source.content-digest=$SOURCE_CONTENT_DIGEST")
  # Images carry their source labels, so one release id (content) built
  # from another source would get other image IDs and move the release's
  # tags under bound environments. Refuse that before any tag moves.
  local kept="$BUILD_DIR/releases/$release.env" k
  if [[ -s "$kept" ]]; then
    for k in REF:"$SOURCE_REF" REVISION:"$SOURCE_REVISION" STATE:"$SOURCE_STATE"; do
      [[ "$(sed -n "s/^WSLAB_SOURCE_${k%%:*}=//p" "$kept")" == "${k#*:}" ]] ||
        die "release $release was built from another source ($(sed -n 's/^WSLAB_SOURCE_\(REF\|REVISION\|STATE\)=//p' "$kept" | paste -sd' ')); its images carry that source. Rebuild from that source, or change the content"
    done
  fi
  # The Docker daemon is shared by every checkout (worktrees, clones, the
  # acceptance fixture): a clean image of this release from another source
  # may be bound by an environment of that checkout, so its tag never moves.
  # A dirty image is never bound by a lifecycle event and may be replaced.
  local img have
  for img in api web entry worker; do
    have="$(docker image inspect --format '{{index .Config.Labels "dev.wslab.source.ref"}} {{index .Config.Labels "dev.wslab.source.revision"}} {{index .Config.Labels "dev.wslab.source.state"}}' "wslab-$img:$release" 2>/dev/null)" || continue
    [[ "${have##* }" != clean || "$have" == "$SOURCE_REF ${SOURCE_REVISION:-unborn} $SOURCE_STATE" ]] ||
      die "image wslab-$img:$release in the Docker daemon is a clean build of the same content from another source ($have); an environment of that checkout may be bound to it. Rebuild from that source, or change the content"
  done
  # A retained clean release whose four tags still resolve to its retained
  # images is reused, not rebuilt: BuildKit attaches a provenance
  # attestation (invocation id, timestamps) to each image index, so a
  # rebuild of the same content gets new image IDs, would move the tags
  # under the environments bound to the release, and would then be refused.
  if [[ "$SOURCE_STATE" == clean && -s "$kept" ]] &&
    [[ "$(sed -n 's/^WSLAB_SOURCE_CONTENT_DIGEST=//p' "$kept")" == "$SOURCE_CONTENT_DIGEST" ]]; then
    local reuse=1 want got
    for img in api web entry worker; do
      want="$(sed -n "s/^WSLAB_${img^^}_IMAGE_ID=//p" "$kept")"
      got="$(docker image inspect -f '{{.Id}}' "wslab-$img:$release" 2>/dev/null)" || got=
      [[ -n "$want" && "$got" == "$want" ]] || { reuse=; break; }
    done
    if [[ -n "$reuse" ]]; then
      log "release $release is retained and its images are present: reusing them, nothing rebuilt"
      cat "$kept" >"$BUILD_DIR/build.env"
      cat "$BUILD_DIR/build.env"
      echo "Local image IDs are not registry digests; nothing was published."
      return 0
    fi
  fi
  log "building release $release (source $SOURCE_REF $SOURCE_STATE ${SOURCE_REVISION:-<unborn>}, $SOURCE_FILE_COUNT inputs)"
  docker build -q -f apps/api/Dockerfile -t "wslab-api:$release" "${labels[@]}" "${secret_args[@]}" \
    --build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION" \
    --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST" . >/dev/null
  docker build -q -f apps/web/Dockerfile -t "wslab-web:$release" "${labels[@]}" "${secret_args[@]}" . >/dev/null
  docker build -q -f platform/entry/Dockerfile -t "wslab-entry:$release" "${labels[@]}" . >/dev/null
  # Worker and dispatcher (WSLAB-P04): same source identity and release.
  docker build -q -f apps/worker/Dockerfile -t "wslab-worker:$release" "${labels[@]}" "${secret_args[@]}" \
    --build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION" \
    --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST" . >/dev/null
  local api_id web_id entry_id worker_id
  api_id="$(docker image inspect -f '{{.Id}}' "wslab-api:$release")"
  web_id="$(docker image inspect -f '{{.Id}}' "wslab-web:$release")"
  entry_id="$(docker image inspect -f '{{.Id}}' "wslab-entry:$release")"
  worker_id="$(docker image inspect -f '{{.Id}}' "wslab-worker:$release")"
  cat >"$BUILD_DIR/build.env" <<EOF
WSLAB_RELEASE_ID=$release
WSLAB_SOURCE_REVISION=$SOURCE_REVISION
WSLAB_SOURCE_REF=$SOURCE_REF
WSLAB_SOURCE_STATE=$SOURCE_STATE
WSLAB_SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST
WSLAB_SOURCE_FILE_COUNT=$SOURCE_FILE_COUNT
WSLAB_API_IMAGE_ID=$api_id
WSLAB_WEB_IMAGE_ID=$web_id
WSLAB_ENTRY_IMAGE_ID=$entry_id
WSLAB_WORKER_IMAGE_ID=$worker_id
WSLAB_BUILT_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
EOF
  # Retained per-release binding (WSLAB-P06), the input of lifecycle
  # events: clean builds only (a lifecycle event never accepts a dirty
  # one), written once per release (same source, checked above); a rebuild
  # must reproduce the same images, otherwise it is refused instead of
  # silently replacing the binding.
  mkdir -p "$BUILD_DIR/releases"
  if [[ "$SOURCE_STATE" != clean ]]; then
    log "dirty build: not retained for lifecycle events"
  elif [[ -s "$kept" ]]; then
    diff <(grep -v '^WSLAB_BUILT_AT=' "$kept") <(grep -v '^WSLAB_BUILT_AT=' "$BUILD_DIR/build.env") >/dev/null ||
      die "release $release was retained with different images ($kept); refusing to rebind it"
  else
    cp "$BUILD_DIR/build.env" "$kept.tmp" && chmod 0444 "$kept.tmp" && mv "$kept.tmp" "$kept"
  fi
  cat "$BUILD_DIR/build.env"
  echo "Local image IDs are not registry digests; nothing was published."
}

# Keycloak's own database/role on this environment's server: guarded and
# idempotent, also for storage created before P02.
provision_identity_storage() {
  log "verifying/provisioning identity storage for $ENV_ID"
  compose exec -T postgres sh /usr/local/bin/wslab-provision-identity.sh
}

# Environment-owned workflow engine (WSLAB-P04): private persistence,
# guarded role/database provisioning, pinned schema job, engine, namespace
# job, then the worker and dispatcher (which verify database ownership and
# the namespace before polling or claiming).
workflow_up() {
  log "starting the workflow engine of $ENV_ID"
  compose up -d --wait --wait-timeout 120 temporal-postgres
  compose exec -T temporal-postgres sh /usr/local/bin/wslab-provision-workflow.sh
  compose --profile workflow-setup run --rm --no-deps temporal-schema
  compose up -d --wait --wait-timeout 180 temporal
  compose --profile workflow-setup run --rm --no-deps temporal-namespace
  compose up -d --wait --wait-timeout 180 worker dispatcher
}

cmd_migrate() {
  select_env
  [[ -z "$MANAGED" ]] || die "$ENV_ID is lifecycle-managed: migrations run through make env-reconcile"
  prepare_runtime materialize
  compose up -d --wait --wait-timeout 120 postgres
  log "running the serialized migration job for $ENV_ID"
  compose --profile migrate run --rm --no-deps migrate
}

cmd_up() {
  [[ -z "${WSLAB_LIFECYCLE_OP:-}" ]] || die "internal: use lifecycle-up"
  select_env
  [[ -z "$MANAGED" ]] || die "$ENV_ID is lifecycle-managed: it changes only through make env-reconcile"
  [[ "$(ctl lifecycle maintenance -id "$ENV_ID" get)" == "{}" ]] ||
    die "$ENV_ID is under backup maintenance: make backup ENV=$ENV_ID recovers it first"
  prepare_runtime materialize
  up_inner
}

# Finite local admission (WSLAB-P06): a new full runtime is refused when the
# daemon already runs WSLAB_MAX_RUNTIMES (default 3) or memory is short.
up_inner() {
  ctl lifecycle admit -project "$(project_name)" || die "not started: admission refused"
  log "starting $ENV_ID (release $WSLAB_RELEASE_ID)"
  compose up -d --wait --wait-timeout 120 postgres
  provision_identity_storage
  compose up -d otel-collector
  compose --profile migrate run --rm --no-deps migrate
  # Keycloak starts with the application; realm/client/users are created by
  # `make seed`, so nothing here waits for a realm that does not exist yet.
  compose up -d --wait --wait-timeout 240 keycloak api web entry
  workflow_up
  # The public entry: selected for this environment when nothing (running)
  # is selected; an existing selection is never taken over implicitly.
  local t; t="$(access_target)"
  if [[ -z "$t" || "${t#* }" == "$(project_name)" ]] ||
    [[ -z "$(docker ps -q --filter "label=com.docker.compose.project=${t#* }" --filter label=com.docker.compose.service=entry)" ]]; then
    select_access
  else
    log "https://localhost:8443 stays selected for ${t%% *}; select this one with make access ENV=$ENV_ID"
  fi
  cmd_status_inner
  [[ -n "$MANAGED" ]] || echo "next: make seed ENV=$ENV_ID (realm, client, fixture users and memberships; idempotent)"
}

# Lifecycle effect (WSLAB-P06), run by `wslabctl lifecycle` under the ledger
# lock with WSLAB_REALIZATION and WSLAB_LIFECYCLE_OP=create|update: start or
# update the realization's runtime. Only create materializes the
# incarnation's private state and seeds; update never rotates or reseeds.
cmd_lifecycle_up() {
  [[ -n "${WSLAB_REALIZATION:-}" && "${WSLAB_LIFECYCLE_OP:-}" =~ ^(create|update)$ ]] || die "lifecycle-up is run by wslabctl lifecycle"
  select_env
  [[ -n "$MANAGED" ]] || die "lifecycle-up needs a managed environment"
  local marker="$ENV_DIR/.owner"
  if [[ -s "$marker" ]]; then
    [[ "$(cat "$marker")" == "$LC_TOKEN" ]] || die "$ENV_DIR belongs to another incarnation; refusing to adopt it"
  else
    [[ "$WSLAB_LIFECYCLE_OP" == create ]] || die "$ENV_DIR has no owner marker; an update never adopts private state"
    [[ ! -e "$ENV_DIR" ]] || die "$ENV_DIR exists without an owner marker; refusing to adopt it"
    (umask 077; mkdir -p "$ENV_DIR"; printf '%s\n' "$LC_TOKEN" >"$marker")
  fi
  prepare_runtime materialize
  # Never adopt daemon resources of another owner (a second checkout, or an
  # incarnation that was not torn down through this ledger).
  local foreign
  foreign="$(docker ps -a --filter "label=com.docker.compose.project=$(project_name)" --format '{{.Names}} {{.Label "dev.wslab.owner.token"}}' |
    awk -v t="$LC_TOKEN" '$2 != t {print $1}')"
  [[ -z "$foreign" ]] || die "containers of $(project_name) belong to another owner: $foreign"
  foreign="$(docker network ls --filter "label=com.docker.compose.project=$(project_name)" --format '{{.Name}} {{.Label "dev.wslab.owner.token"}}' |
    awk -v t="$LC_TOKEN" '$2 != t {print $1}')"
  [[ -z "$foreign" ]] || die "networks of $(project_name) belong to another owner: $foreign"
  if [[ "$WSLAB_LIFECYCLE_OP" == create && -z "$(compose ps -a -q)" ]]; then
    [[ -z "$(docker volume ls -q --filter "label=com.docker.compose.project=$(project_name)")" ]] ||
      die "volumes of $(project_name) exist without this incarnation's containers; refusing to adopt them"
  fi
  up_inner
  if [[ "$WSLAB_LIFECYCLE_OP" == create ]]; then
    compose --profile tools run --rm --no-deps tester go run ./ops/wslabseed -foreign
  fi
}

# Lifecycle effect: export the retained evidence of the environment (its
# databases still running, writers stopped) to WSLAB_EXPORT_DIR as JSON.
# Only identifiers, states, counts and checksums: no tokens, instructions,
# contact data or payloads. wslabctl validates it by reading it back.
cmd_lifecycle_export() {
  [[ -n "${WSLAB_EXPORT_DIR:-}" && -d "$WSLAB_EXPORT_DIR" ]] || die "lifecycle-export is run by wslabctl lifecycle"
  prepare_runtime no-create
  q() { compose exec -T postgres psql -U postgres -v ON_ERROR_STOP=1 -X -At -d wslab_app -c "$1"; }
  q "select coalesce(json_agg(o), '[]') from (select environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at from wslab_foundation.environment_ownership) o" >"$WSLAB_EXPORT_DIR/ownership.json"
  q "select coalesce(json_agg(e order by e.created_at), '[]') from (select execution_id, tenant_id, state, error_code, workflow_id, workflow_run_id, created_at, updated_at,
      case when state in ('succeeded','rejected','expired','failed') then 'terminal' else 'left_waiting_at_teardown' end as disposition
      from wslab_customer_service.executions) e" >"$WSLAB_EXPORT_DIR/executions.json"
  q "select coalesce(json_agg(x), '[]') from (select execution_id, sequence, actor_kind, action, from_state, to_state, outcome_code, occurred_at from wslab_customer_service.execution_events order by execution_id, sequence) x" >"$WSLAB_EXPORT_DIR/execution-events.json"
  q "select coalesce(json_agg(u), '[]') from (select execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode, provider from wslab_customer_service.usage_events order by execution_id, attempt_kind, attempt_ordinal, observation) u" >"$WSLAB_EXPORT_DIR/usage-events.json"
  q "select coalesce(json_agg(o), '[]') from (select kind, status, count(*) as n from integration.outbox group by kind, status order by kind, status) o" >"$WSLAB_EXPORT_DIR/outbox.json"
  compose ps -a --format json | jq -s 'map({Name, Service, State, Image})' >"$WSLAB_EXPORT_DIR/inventory.json"
  cp "$ROOT/$ENV_FILE" "$WSLAB_EXPORT_DIR/environment.yaml"
  cp "$BINDING" "$WSLAB_EXPORT_DIR/binding.env"
  log "exported retained evidence of $ENV_ID to $WSLAB_EXPORT_DIR"
}

# Reconciles only owned synthetic fixtures: the environment realm, browser
# client, four users and their memberships/contacts. Safe to rerun; never
# recreates a realm, rotates a password or reinstates a revoked grant.
cmd_seed() {
  select_env
  [[ -z "$MANAGED" ]] || die "$ENV_ID is lifecycle-managed: it is seeded once by its lifecycle create"
  prepare_runtime materialize
  compose up -d --wait --wait-timeout 240 postgres keycloak
  local args=()
  [[ "${SEED_FOREIGN:-}" == 1 ]] && args+=(-foreign)
  compose --profile tools run --rm --no-deps tester go run ./ops/wslabseed "${args[@]}" "$@"
}

cmd_status_inner() {
  compose ps
  # Identity first (WSLAB-P06): environment, kind, runtime target, source
  # and the bound release, read from the record and the binding only.
  printf 'environment: %s kind %s target %s%s\n' "$ENV_ID" "$(sed -n 's/^WSLAB_ENV_KIND=//p' <<<"$RUNTIME_ENV")" \
    "$(sed -n 's/^WSLAB_RUNTIME_TARGET=//p' <<<"$RUNTIME_ENV")" "${MANAGED:+ (lifecycle-managed, realization $(basename "$(dirname "$BINDING")"))}"
  printf 'bound release: %s from %s at %s (%s)\n' "$WSLAB_RELEASE_ID" "${WSLAB_SOURCE_REF:-<not recorded>}" \
    "${WSLAB_SOURCE_REVISION:-<unborn>}" "$WSLAB_SOURCE_STATE"
  printf 'host ports: %s; grafana %s\n' "$(tr '\n' ' ' <<<"$PORTS")" "$GRAFANA_URL"
  local t; t="$(access_target)"
  if [[ "${t%% *}" == "$ENV_ID" ]]; then
    curl -sS --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/version" | jq .
    curl -sS --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/health/ready" | jq -c .
  else
    echo "public entry: not selected (https://localhost:8443 -> ${t:-none}); the runtime is private"
  fi
  # Durable-journey discrepancies (WSLAB-P04): the worker's bounded,
  # read-only diagnostic, summarized; only when its database and engine run.
  local running
  running="$(compose ps --status running --services)"
  if grep -qx postgres <<<"$running" && grep -qx temporal <<<"$running"; then
    compose run --rm --no-deps -T worker diagnose | jq -c '{journey: {outboxOpen, outboxDead, limit, truncated,
      open: (.executions | length), findings: (reduce .executions[] as $e ({}; .[$e.finding] += 1)),
      actions: [.executions[] | select(.action) | {executionId, finding, action}]}}'
  else
    echo '{"journey":"not checked: postgres or temporal is not running"}'
  fi
}

cmd_status() { prepare_runtime; cmd_status_inner; }

cmd_smoke() {
  prepare_runtime
  require_access
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_BUILD_ENV="$BINDING" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" \
    go test -count=1 -tags smoke ./tests/smoke/ -v "$@"
}

cmd_test_integration() {
  prepare_runtime
  compose up -d --wait --wait-timeout 120 postgres
  compose --profile tools run --rm --no-deps tester go test -count=1 -tags integration ./tests/integration/... -v "$@"
}

cmd_test_entry() {
  # Header-policy check of the built entry image against an echo upstream in a
  # separate task-owned project; never touches the selected environment.
  prepare_runtime
  # -p is mandatory: the env file sets COMPOSE_PROJECT_NAME for the selected
  # environment, and that must never be the target of this test project.
  local ec=(docker compose -p wslab-entrytest --project-directory "$ROOT" -f platform/local/entry-test.compose.yaml --env-file "$COMPOSE_ENV")
  local rc=0
  WSLAB_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" up -d --wait --wait-timeout 180 upstream entry || rc=$?
  if ((rc == 0)); then
    WSLAB_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" --profile tools run --rm --no-deps tester || rc=$?
  fi
  WSLAB_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" --profile tools down >/dev/null 2>&1 || true
  return "$rc"
}
# Real MCP client journey against the selected environment's trusted entry:
# official SDK client, OAuth Authorization Code + PKCE S256 completed in a
# real browser, plus the MCP negative matrix. Tokens and codes stay in process
# memory; nothing secret is printed.
cmd_test_mcp() {
  prepare_runtime
  require_access
  mkdir -p "${WSLAB_MCP_OUT:-$ENV_DIR/mcp}"
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" WSLAB_MCP_OUT="${WSLAB_MCP_OUT:-$ENV_DIR/mcp}" \
    go test -count=1 -tags mcp ./tests/mcp/ -v "$@"
}
# Cross-environment isolation phases (WSLAB-P06), driven by
# ops/evidence/p06/isolation.sh with WSLAB_ISOLATION_MODE and
# WSLAB_PEER_TOKEN_FILE; not a public target.
cmd_test_isolation() {
  prepare_runtime
  require_access
  mkdir -p "${WSLAB_MCP_OUT:-$ENV_DIR/mcp}"
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" WSLAB_MCP_OUT="${WSLAB_MCP_OUT:-$ENV_DIR/mcp}" \
    go test -count=1 -tags 'mcp isolation' -run '^TestIsolation' ./tests/mcp/ -v
}
# Workflow suite (WSLAB-P04): the real-client harness of tests/mcp plus
# the files tagged `workflows`, which kill/replace the worker, restart the
# engine and stop the application database of the SELECTED environment.
cmd_test_workflows() {
  prepare_runtime
  require_access
  local out="${WSLAB_MCP_OUT:-$ENV_DIR/workflows}"
  mkdir -p "$out"
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" WSLAB_MCP_OUT="$out" \
    go test -count=1 -timeout 30m -tags 'mcp workflows' -run '^TestWorkflow' ./tests/mcp/ -v "$@"
}

# Bounded Maestro suite (WSLAB-P05): unit tests of the budgets, the
# deterministic provider and the Vertex adapter against local transport
# fixtures (no request leaves the process), the P05 integration tests on
# task-owned databases, then the live crash/outage checks on the SELECTED
# environment (deterministic mode; stops and restarts its worker/database).
cmd_test_maestro() {
  prepare_runtime
  require_access
  local out="${WSLAB_MCP_OUT:-$ENV_DIR/maestro}"
  mkdir -p "$out"
  go test -count=1 ./internal/platform/maestro/... ./internal/platform/procid/ ./capabilities/customer-service/... ./apps/worker/internal/runtime/
  cmd_test_integration -run 'TestLivePermitStudyWide|TestLastSlotContention|TestToolLimitAndExcessReservation|TestUsageLedgerIntegrity|TestToolAuthorityAtPreparation|TestDecisionAuditAndRevocation|TestMaestroMigrationOnRetainedRows|TestUsageRead|TestPreparationProposalAndBudgets|TestDatabaseOutageBeforeReservation|TestStaleOwnerPreSendBoundary|TestStaleOwnerRecovery|TestPermitRecoveryProcedure|TestDispatchMigrationOnRetainedRows|TestOldWorkerReservationAtSchema6|TestDispatchGuards|TestClaimantProcessesThroughDueAt'
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" WSLAB_MCP_OUT="$out" \
    go test -count=1 -timeout 30m -tags 'mcp workflows maestro' -run '^TestMaestro' ./tests/mcp/ -v "$@"
}

# Observability suite (WSLAB-P05): exporter bound/drop/unsampled unit
# tests, then real ingestion, dashboards, investigation, collector outage and
# redaction/cardinality checks on the SELECTED environment (stops and
# restarts its collector, API and worker).
cmd_test_observability() {
  prepare_runtime
  require_access
  local out="${WSLAB_MCP_OUT:-$ENV_DIR/observability-tests}" # not $ENV_DIR/observability: that is the LGTM data
  mkdir -p "$out"
  go test -count=1 ./internal/platform/telemetry/
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_CA_FILE="$CAROOT_DIR/rootCA.pem" WSLAB_ENV_FILE="$ROOT/$ENV_FILE" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" WSLAB_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  WSLAB_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" WSLAB_MCP_OUT="$out" \
    go test -count=1 -timeout 30m -tags 'mcp workflows observability' -run '^TestObservability' ./tests/mcp/ -v "$@"
}

# Scoped operator recovery of one execution through the worker's command
# layer; refuses active, mismatched or unverifiable runs.
cmd_reconcile_execution() {
  prepare_runtime
  [[ "${EXECUTION_ID:-}" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ ]] || die "EXECUTION_ID=<uuid> is required"
  compose run --rm --no-deps worker reconcile "$EXECUTION_ID"
}

# Live permit diagnostics and the evidence-bound release of an uncertain
# permit (WSLAB-P05-CORRECTIONS F04; docs/operations/runbooks.md). The
# retirement evidence comes from this host's Docker engine: for each process
# that confirmed a dispatch, every container whose ID starts with its host
# name, with its state, and the host-clock instant taken before Docker was
# queried (the store accepts it only after the permit became uncertain). A
# failed Docker or jq step stops the procedure; it is never read as an
# absent container. Docker is queried only for an uncertain permit; any
# other case is passed on with an empty snapshot for the worker to answer
# (a repeat of an accepted resolution, or a bounded refusal).
valid_execution_id() {
  [[ "${EXECUTION_ID:-}" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ ]] || die "EXECUTION_ID=<uuid> is required"
}

cmd_live_permit() {
  prepare_runtime
  valid_execution_id
  compose run --rm --no-deps -T worker live-permit "$EXECUTION_ID"
}

# docker_retirement_snapshot <live-permit JSON>: the worker's snapshot input.
docker_retirement_snapshot() {
  local at hosts host all id state entries="" containers
  at=$(date -u +%Y-%m-%dT%H:%M:%S.%NZ) || return 1
  if [[ "$(jq -r '.permit // ""' <<<"$1")" != uncertain ]]; then
    jq -cn --arg at "$at" '{source: "docker_inspect", capturedAt: $at, hosts: []}'
    return
  fi
  hosts=$(jq -r '[.dispatches[]? | select(.process != null) | .process | split("/")[0]] | unique | .[]' <<<"$1") || return 1
  all=$(docker ps -a --no-trunc --format '{{.ID}}') || return 1
  for host in $hosts; do
    containers=""
    if [[ "$host" =~ ^[0-9a-f]{12}$ ]]; then
      for id in $(grep "^$host" <<<"$all" || true); do
        state=$(docker inspect --format '{{json .State}}' "$id") || return 1
        containers+=$(jq -ec --arg id "$id" '{id: $id, status: .Status, paused: .Paused, restarting: .Restarting, startedAt: .StartedAt}' \
          <<<"$state")$'\n' || return 1
      done
    fi
    entries+=$(jq -c -s --arg host "$host" '{host: $host, containers: .}' <<<"$containers")$'\n' || return 1
  done
  jq -c -s --arg at "$at" '{source: "docker_inspect", capturedAt: $at, hosts: .}' <<<"$entries"
}

cmd_resolve_live_permit() {
  prepare_runtime
  valid_execution_id
  [[ "${GENERATION:-}" =~ ^[1-9][0-9]{0,17}$ ]] || die "GENERATION=<permit generation> is required"
  [[ -n "${RESOLUTION:-}" && -n "${OPERATOR:-}" && -n "${NOTE:-}" ]] || die "RESOLUTION, OPERATOR and NOTE are required"
  local found snapshot
  found=$(compose run --rm --no-deps -T worker live-permit "$EXECUTION_ID") || die "live permit read failed: $found"
  snapshot=$(docker_retirement_snapshot "$found") || die "retirement evidence could not be gathered from Docker"
  printf 'retirement evidence: %s\n' "$snapshot" >&2
  local args=(-execution "$EXECUTION_ID" -generation "$GENERATION" -resolution "$RESOLUTION" -operator "$OPERATOR" -note "$NOTE")
  [[ -n "${EVIDENCE_REF:-}" ]] && args+=(-evidence-ref "$EVIDENCE_REF")
  compose run --rm --no-deps -T worker resolve-permit "${args[@]}" <<<"$snapshot"
}

cmd_test_e2e() {
  prepare_runtime
  require_access
  mkdir -p "$ENV_DIR/e2e"
  WSLAB_ENTRY_URL="$ENTRY_URL" WSLAB_BUILD_ENV="$BINDING" WSLAB_ENV_ID="$ENV_ID" \
  WSLAB_ENV_KIND="$(sed -n 's/^WSLAB_ENV_KIND=//p' <<<"$RUNTIME_ENV")" \
  WSLAB_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" \
  WSLAB_E2E_SCREENSHOT="${WSLAB_E2E_SCREENSHOT:-$ENV_DIR/e2e/status-page.png}" \
    pnpm --filter @wslab/e2e test "$@"
}

cmd_logs() {
  prepare_runtime
  # Services log no secrets, tokens, request bodies, headers or query strings.
  compose logs --no-color --timestamps --tail "${TAIL:-200}" ${SERVICE:-}
}

cmd_down() {
  prepare_runtime
  log "stopping $ENV_ID; volumes, secrets, certificates and evidence are preserved"
  compose --profile migrate --profile tools down --remove-orphans
}

# Lifecycle (WSLAB-P06): one trusted event, or resume pending operations.
cmd_env_reconcile() {
  local args=()
  [[ -n "${TTL:-}" ]] && args+=(-ttl "$TTL")
  [[ -n "${GRACE:-}" ]] && args+=(-grace "$GRACE")
  if [[ -n "${EVENT:-}" ]]; then
    [[ -f "$EVENT" ]] || die "EVENT=$EVENT is not a file"
    ctl lifecycle apply -event "$EVENT" "${args[@]}"
  else
    ctl lifecycle resume
  fi
}

# Deployment rendering (WSLAB-P06 §7.5): offline, never deployable while
# render inputs are pending.
DEPLOY_KINDS=(preview staging main)
cmd_render_deployment() {
  local out="${OUT:-artifacts/private/deployment}" k
  for k in "${DEPLOY_KINDS[@]}"; do go run ./ops/wslabdeploy render -inputs "config/deployment/render-inputs/$k.yaml" -out "$out"; done
  # Deployable cloud profiles (WSLAB-P07-A17): published candidate digests.
  for k in "${DEPLOY_KINDS[@]}"; do go run ./ops/wslabdeploy render -inputs "config/deployment/render-inputs/cloud/$k.yaml" -out "$out/cloud"; done
  ls -lR "$out"
}
cmd_check_deployment() {
  local k
  for k in "${DEPLOY_KINDS[@]}"; do go run ./ops/wslabdeploy check -inputs "config/deployment/render-inputs/$k.yaml"; done
  for k in "${DEPLOY_KINDS[@]}"; do go run ./ops/wslabdeploy check -inputs "config/deployment/render-inputs/cloud/$k.yaml"; done
}

# Coordinated backup and isolated restore check (WSLAB-P06 §7.2-7.3).
# shellcheck source=ops/wslab-recovery.sh
source "$ROOT/ops/wslab-recovery.sh"

main() {
  local cmd="${1:-}"; shift || true
  case "$cmd" in
    doctor|bootstrap|trust|generate|check|build|up|migrate|seed|status|smoke|logs|down|access) "cmd_$cmd" "$@" ;;
    lifecycle-up) cmd_lifecycle_up ;;
    env-reconcile) cmd_env_reconcile ;;
    env-expire) ctl lifecycle expire ${EXPIRE_LOOP:+-loop} ;;
    env-teardown-plan) [[ -n "${ENV:-}" ]] || die "ENV=<id> is required"; ctl lifecycle teardown-plan -id "$ENV" ;;
    env-teardown) [[ -n "${ENV:-}" ]] || die "ENV=<id> is required"; ctl lifecycle teardown -id "$ENV" -reason "${REASON:-operator teardown}" ;;
    render-deployment) cmd_render_deployment ;;
    check-deployment) cmd_check_deployment ;;
    test-isolation) cmd_test_isolation ;;
    test-lifecycle) go test -count=1 ./internal/platform/lifecycle/ ./internal/platform/environment/ ./ops/wslabctl/ &&
      exec ops/evidence/p06-evidence.sh --scenario lifecycle ;;
    test-local-acceptance)
      case "${MODE:-}" in fresh | retained) exec ops/evidence/p06-evidence.sh "--$MODE" ;; "") exec ops/evidence/p06-evidence.sh ;; *) die "MODE must be fresh or retained" ;; esac ;;
    backup) cmd_backup ;;
    restore-check) cmd_restore_check ;;
    lifecycle-export) cmd_lifecycle_export ;;
    check-generated) cmd_check_generated ;;
    check-conventions) cmd_check_conventions ;;
    test-conventions) cmd_test_conventions ;;
    check-release) cmd_check_release ;;
    check-contracts) cmd_check_contracts ;;
    test-mcp) cmd_test_mcp "$@" ;;
    hooks) cmd_hooks ;;
    web-boundary) cmd_web_boundary ;;
    test-integration) cmd_test_integration "$@" ;;
    test-e2e) cmd_test_e2e "$@" ;;
    test-workflows) cmd_test_workflows "$@" ;;
    test-maestro) cmd_test_maestro "$@" ;;
    test-observability) cmd_test_observability "$@" ;;
    reconcile-execution) cmd_reconcile_execution ;;
    live-permit) cmd_live_permit ;;
    resolve-live-permit) cmd_resolve_live_permit ;;
    test-entry) cmd_test_entry ;;
    compose) # operator passthrough for the selected environment
      case "${1:-}" in stop | exec | ps | logs) prepare_runtime no-create ;; *) prepare_runtime ;; esac
      compose "$@" ;;
    *) die "unknown command: $cmd (see make help)" ;;
  esac
}

main "$@"
