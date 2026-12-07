#!/usr/bin/env bash
# RDV2 local command layer. The Makefile is the documented entrypoint; every
# function here is a thin wrapper over native Go, pnpm, Docker Compose and
# mkcert. Nothing here calls a cloud API or requires cloud credentials.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PINNED_GO="go1.26.11"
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

ctl() { go run ./ops/rdv2ctl "$@"; }

# Reads KEY=VALUE lines from stdin as data: a key must equal one of the
# listed names, and its value is assigned literally, never evaluated or
# expanded. Used for `rdv2ctl source-id` output and for build.env, which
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
select_env() {
  local id="${ENV:-}"
  [[ -n "$id" ]] || die "select an environment explicitly, e.g. ENV=local-dev"
  [[ "$id" =~ ^[a-z][a-z0-9-]{1,61}[a-z0-9]$ ]] || die "invalid ENV value"
  ENV_FILE="config/environments/$id.yaml"
  [[ -f "$ENV_FILE" ]] || die "no environment record $ENV_FILE"
  ENV_ID="$id"
  ENV_DIR="$PRIVATE/environments/$ENV_ID"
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
  # Prometheus, Loki, Tempo and Grafana data (RDV2-WS-P05), as the host user.
  chmod 0700 "$ENV_DIR/observability"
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
  # Synthetic fixture-user passwords (RDV2-WS-P02): generated once, never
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
  grep -q "RDV2_SECRET_RUNTIME_PASSWORD=artifacts/private/environments/$ENV_ID/secrets/app_runtime_password" <<<"$RUNTIME_ENV" ||
    die "record secretRefs.runtimePassword must reference artifacts/private/environments/$ENV_ID/secrets/app_runtime_password"
  grep -q "RDV2_SECRET_MIGRATOR_PASSWORD=artifacts/private/environments/$ENV_ID/secrets/migrator_password" <<<"$RUNTIME_ENV" ||
    die "record secretRefs.migrationPassword must reference artifacts/private/environments/$ENV_ID/secrets/migrator_password"
}

# The instance record is materialized once; rerunning `up` keeps its identity.
ensure_instance() {
  local f="$ENV_DIR/instance.env"
  if [[ ! -s "$f" ]]; then
    local uuid
    uuid="$(cat /proc/sys/kernel/random/uuid 2>/dev/null || openssl rand -hex 16)"
    printf 'RDV2_CREATED_BY_EVENT=local-bootstrap-%s\nRDV2_INSTANCE_MATERIALIZED_AT=%s\n' \
      "$uuid" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >"$f"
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
      localhost 127.0.0.1 ::1 rdv2-entry.rdv2.svc.cluster.local entry >/dev/null 2>&1 ||
      die "mkcert failed"
  fi
  # Leaf key: see ensure_secrets for the permission rationale. Root key stays 0600.
  chmod 0644 "$leaf" "$key"
  # The root certificate is public (no key material); containers running as
  # non-root users (API JWKS client, tester) must be able to read it.
  chmod 0644 "$CAROOT_DIR/rootCA.pem"
  chmod 0600 "$CAROOT_DIR/rootCA-key.pem"
}

load_build() {
  [[ -s "$BUILD_DIR/build.env" ]] || die "no local build found: run make build"
  local keys=(RDV2_RELEASE_ID RDV2_SOURCE_REVISION RDV2_SOURCE_REF RDV2_SOURCE_STATE RDV2_SOURCE_CONTENT_DIGEST
    RDV2_SOURCE_FILE_COUNT RDV2_API_IMAGE_ID RDV2_WEB_IMAGE_ID RDV2_ENTRY_IMAGE_ID RDV2_WORKER_IMAGE_ID RDV2_BUILT_AT)
  read_assignments "$BUILD_DIR/build.env" "${keys[@]}" <"$BUILD_DIR/build.env"
  export "${keys[@]}"
  [[ -n "${RDV2_RELEASE_ID:-}" ]] || die "$BUILD_DIR/build.env has no RDV2_RELEASE_ID: run make build"
  local img
  for img in rdv2-api rdv2-web rdv2-entry rdv2-worker; do
    docker image inspect "$img:$RDV2_RELEASE_ID" >/dev/null 2>&1 || die "image $img:$RDV2_RELEASE_ID missing: run make build"
  done
}

write_compose_env() {
  COMPOSE_ENV="$ENV_DIR/compose.env"
  {
    printf '%s\n' "$RUNTIME_ENV"
    grep -E '^RDV2_(RELEASE_ID|SOURCE_REVISION|API_IMAGE_ID|WORKER_IMAGE_ID)=' "$BUILD_DIR/build.env"
    cat "$ENV_DIR/instance.env"
    printf 'RDV2_SECRETS_DIR=%s\n' "$ENV_DIR/secrets"
    printf 'RDV2_TLS_DIR=%s\n' "$TLS_DIR"
    printf 'RDV2_CA_PUBLIC=%s\n' "$CAROOT_DIR/rootCA.pem"
    printf 'RDV2_FIXTURE_PASSWORD_DIR=%s\n' "$ENV_DIR/identity-fixtures"
    printf 'RDV2_OTEL_DIR=%s\n' "$ENV_DIR/otel"
    printf 'RDV2_OBSERVABILITY_DIR=%s\n' "$ENV_DIR/observability"
    printf 'RDV2_HOST_UID=%s\nRDV2_HOST_GID=%s\n' "$(id -u)" "$(id -g)"
    printf 'RDV2_GOMODCACHE=%s\n' "$(go env GOMODCACHE)"
  } >"$COMPOSE_ENV"
}

compose() {
  docker compose --project-directory "$ROOT" -f "$COMPOSE_FILE" --env-file "$COMPOSE_ENV" "$@"
}

prepare_runtime() {
  select_env
  load_build
  ensure_secrets
  ensure_instance
  ensure_tls
  write_compose_env
}

# Never terminate or silently replace an unrelated listener.
check_port() {
  local project owner
  project="$(grep '^COMPOSE_PROJECT_NAME=' <<<"$RUNTIME_ENV" | cut -d= -f2)"
  owner="$(docker ps --filter publish=8443 --format '{{.Label "com.docker.compose.project"}} {{.Names}}' | head -1)"
  if [[ -n "$owner" ]]; then
    [[ "${owner%% *}" == "$project" ]] && return 0
    die "port 8443 is published by another runtime ($owner); stop it with its own make down ENV=<id>"
  fi
  if (exec 3<>/dev/tcp/127.0.0.1/8443) 2>/dev/null; then
    local who="unknown process"
    command -v lsof >/dev/null && who="$(lsof -nP -iTCP:8443 -sTCP:LISTEN 2>/dev/null | awk 'NR==2{print $1" pid "$2}')"
    die "127.0.0.1:8443 is already in use by ${who:-unknown process}; the canonical port is not reassigned"
  fi
}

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
  echo "RDV2 doctor (local only; no cloud calls)"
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
  check "mkcert" "$MKCERT_MODULE via go run"
  check "local CA" "$([[ -s "$CAROOT_DIR/rootCA.pem" ]] && echo "present ($CAROOT_DIR)" || echo 'absent (make bootstrap)')"
  check "NSS certutil" "$(command -v certutil >/dev/null && echo present || echo 'absent (browser trust on Linux needs libnss3-tools)')"
  if (exec 3<>/dev/tcp/127.0.0.1/8443) 2>/dev/null; then
    check "127.0.0.1:8443" "IN USE: $(docker ps --filter publish=8443 --format '{{.Names}}' | head -1)"
  else check "127.0.0.1:8443" "free"; fi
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
Certification Authorities" store (see docs/engineering/local-foundation.md).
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
  step "web unit tests" pnpm --filter @rdv2/web test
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
# Canonical contract gate (RDV2-WS-P03): OpenAPI policy, the MCP profile and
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
    -e "from ['\"](pg|postgres|@prisma|drizzle-orm|mysql2)" -e 'RDV2_DB_' -e "['\"]use server['\"]" \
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
  read_assignments "rdv2ctl source-id" SOURCE_REVISION SOURCE_REF SOURCE_STATE SOURCE_CONTENT_DIGEST SOURCE_FILE_COUNT <<<"$ids"
  local release="local-${SOURCE_CONTENT_DIGEST#sha256:}"; release="${release:0:18}"
  local secret_args=()
  if [[ -n "${RDV2_BUILD_EXTRA_CA:-}" ]]; then
    [[ -s "$RDV2_BUILD_EXTRA_CA" ]] || die "RDV2_BUILD_EXTRA_CA does not name a CA bundle"
    secret_args=(--secret "id=extra_ca,src=$RDV2_BUILD_EXTRA_CA")
  fi
  local labels=(--label "dev.rdv2.release.id=$release" --label "dev.rdv2.source.revision=${SOURCE_REVISION:-unborn}"
    --label "dev.rdv2.source.ref=$SOURCE_REF"
    --label "dev.rdv2.source.state=$SOURCE_STATE" --label "dev.rdv2.source.content-digest=$SOURCE_CONTENT_DIGEST")
  log "building release $release (source $SOURCE_REF $SOURCE_STATE ${SOURCE_REVISION:-<unborn>}, $SOURCE_FILE_COUNT inputs)"
  docker build -q -f apps/api/Dockerfile -t "rdv2-api:$release" "${labels[@]}" "${secret_args[@]}" \
    --build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION" \
    --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST" . >/dev/null
  docker build -q -f apps/web/Dockerfile -t "rdv2-web:$release" "${labels[@]}" "${secret_args[@]}" . >/dev/null
  docker build -q -f platform/entry/Dockerfile -t "rdv2-entry:$release" "${labels[@]}" . >/dev/null
  # Worker and dispatcher (RDV2-WS-P04): same source identity and release.
  docker build -q -f apps/worker/Dockerfile -t "rdv2-worker:$release" "${labels[@]}" "${secret_args[@]}" \
    --build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION" \
    --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST" . >/dev/null
  local api_id web_id entry_id worker_id
  api_id="$(docker image inspect -f '{{.Id}}' "rdv2-api:$release")"
  web_id="$(docker image inspect -f '{{.Id}}' "rdv2-web:$release")"
  entry_id="$(docker image inspect -f '{{.Id}}' "rdv2-entry:$release")"
  worker_id="$(docker image inspect -f '{{.Id}}' "rdv2-worker:$release")"
  cat >"$BUILD_DIR/build.env" <<EOF
RDV2_RELEASE_ID=$release
RDV2_SOURCE_REVISION=$SOURCE_REVISION
RDV2_SOURCE_REF=$SOURCE_REF
RDV2_SOURCE_STATE=$SOURCE_STATE
RDV2_SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST
RDV2_SOURCE_FILE_COUNT=$SOURCE_FILE_COUNT
RDV2_API_IMAGE_ID=$api_id
RDV2_WEB_IMAGE_ID=$web_id
RDV2_ENTRY_IMAGE_ID=$entry_id
RDV2_WORKER_IMAGE_ID=$worker_id
RDV2_BUILT_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
EOF
  cat "$BUILD_DIR/build.env"
  echo "Local image IDs are not registry digests; nothing was published."
}

# Keycloak's own database/role on this environment's server: guarded and
# idempotent, also for storage created before P02.
provision_identity_storage() {
  log "verifying/provisioning identity storage for $ENV_ID"
  compose exec -T postgres sh /usr/local/bin/rdv2-provision-identity.sh
}

# Environment-owned workflow engine (RDV2-WS-P04): private persistence,
# guarded role/database provisioning, pinned schema job, engine, namespace
# job, then the worker and dispatcher (which verify database ownership and
# the namespace before polling or claiming).
workflow_up() {
  log "starting the workflow engine of $ENV_ID"
  compose up -d --wait --wait-timeout 120 temporal-postgres
  compose exec -T temporal-postgres sh /usr/local/bin/rdv2-provision-workflow.sh
  compose --profile workflow-setup run --rm --no-deps temporal-schema
  compose up -d --wait --wait-timeout 180 temporal
  compose --profile workflow-setup run --rm --no-deps temporal-namespace
  compose up -d --wait --wait-timeout 180 worker dispatcher
}

cmd_migrate() {
  prepare_runtime
  compose up -d --wait --wait-timeout 120 postgres
  log "running the serialized migration job for $ENV_ID"
  compose --profile migrate run --rm --no-deps migrate
}

cmd_up() {
  prepare_runtime
  check_port
  log "starting $ENV_ID (release $RDV2_RELEASE_ID)"
  compose up -d --wait --wait-timeout 120 postgres
  provision_identity_storage
  compose up -d otel-collector
  compose --profile migrate run --rm --no-deps migrate
  # Keycloak starts with the application; realm/client/users are created by
  # `make seed`, so nothing here waits for a realm that does not exist yet.
  compose up -d --wait --wait-timeout 240 keycloak api web entry
  wait_edge_ready 90
  workflow_up
  cmd_status_inner
  echo "next: make seed ENV=$ENV_ID (realm, client, fixture users and memberships; idempotent)"
}

# Reconciles only owned synthetic fixtures: the environment realm, browser
# client, four users and their memberships/contacts. Safe to rerun; never
# recreates a realm, rotates a password or reinstates a revoked grant.
cmd_seed() {
  prepare_runtime
  compose up -d --wait --wait-timeout 240 postgres keycloak
  local args=()
  [[ "${SEED_FOREIGN:-}" == 1 ]] && args+=(-foreign)
  compose --profile tools run --rm --no-deps tester go run ./ops/rdv2seed "${args[@]}" "$@"
}

cmd_status_inner() {
  compose ps
  # Build provenance (local records select the profile; the build records its source).
  printf 'build: release %s from %s at %s (%s)\n' "$RDV2_RELEASE_ID" "${RDV2_SOURCE_REF:-<not recorded>}" \
    "${RDV2_SOURCE_REVISION:-<unborn>}" "$RDV2_SOURCE_STATE"
  curl -sS --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/version" | jq .
  curl -sS --cacert "$CAROOT_DIR/rootCA.pem" "$ENTRY_URL/health/ready" | jq -c .
  # Durable-journey discrepancies (RDV2-WS-P04): the worker's bounded,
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
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_CA_FILE="$CAROOT_DIR/rootCA.pem" RDV2_ENV_FILE="$ROOT/$ENV_FILE" \
  RDV2_BUILD_ENV="$BUILD_DIR/build.env" RDV2_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" RDV2_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" \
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
  local ec=(docker compose -p rdv2-entrytest --project-directory "$ROOT" -f platform/local/entry-test.compose.yaml --env-file "$COMPOSE_ENV")
  local rc=0
  RDV2_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" up -d --wait --wait-timeout 180 upstream entry || rc=$?
  if ((rc == 0)); then
    RDV2_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" --profile tools run --rm --no-deps tester || rc=$?
  fi
  RDV2_CA_PUBLIC="$CAROOT_DIR/rootCA.pem" "${ec[@]}" --profile tools down >/dev/null 2>&1 || true
  return "$rc"
}
# Real MCP client journey against the selected environment's trusted entry:
# official SDK client, OAuth Authorization Code + PKCE S256 completed in a
# real browser, plus the MCP negative matrix. Tokens and codes stay in process
# memory; nothing secret is printed.
cmd_test_mcp() {
  prepare_runtime
  mkdir -p "${RDV2_MCP_OUT:-$ENV_DIR/mcp}"
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_CA_FILE="$CAROOT_DIR/rootCA.pem" RDV2_ENV_FILE="$ROOT/$ENV_FILE" RDV2_ENV_ID="$ENV_ID" \
  RDV2_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" RDV2_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  RDV2_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" RDV2_MCP_OUT="${RDV2_MCP_OUT:-$ENV_DIR/mcp}" \
    go test -count=1 -tags mcp ./tests/mcp/ -v "$@"
}
# Workflow suite (RDV2-WS-P04): the real-client harness of tests/mcp plus
# the files tagged `workflows`, which kill/replace the worker, restart the
# engine and stop the application database of the SELECTED environment.
cmd_test_workflows() {
  prepare_runtime
  local out="${RDV2_MCP_OUT:-$ENV_DIR/workflows}"
  mkdir -p "$out"
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_CA_FILE="$CAROOT_DIR/rootCA.pem" RDV2_ENV_FILE="$ROOT/$ENV_FILE" RDV2_ENV_ID="$ENV_ID" \
  RDV2_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" RDV2_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  RDV2_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" RDV2_MCP_OUT="$out" \
    go test -count=1 -timeout 30m -tags 'mcp workflows' -run '^TestWorkflow' ./tests/mcp/ -v "$@"
}

# Bounded Maestro suite (RDV2-WS-P05): unit tests of the budgets, the
# deterministic provider and the Vertex adapter against local transport
# fixtures (no request leaves the process), the P05 integration tests on
# task-owned databases, then the live crash/outage checks on the SELECTED
# environment (deterministic mode; stops and restarts its worker/database).
cmd_test_maestro() {
  prepare_runtime
  local out="${RDV2_MCP_OUT:-$ENV_DIR/maestro}"
  mkdir -p "$out"
  go test -count=1 ./internal/platform/maestro/... ./internal/platform/procid/ ./capabilities/customer-service/... ./apps/worker/internal/runtime/
  cmd_test_integration -run 'TestLivePermitStudyWide|TestLastSlotContention|TestToolLimitAndExcessReservation|TestUsageLedgerIntegrity|TestToolAuthorityAtPreparation|TestDecisionAuditAndRevocation|TestMaestroMigrationOnRetainedRows|TestUsageRead|TestPreparationProposalAndBudgets|TestDatabaseOutageBeforeReservation|TestStaleOwnerPreSendBoundary|TestStaleOwnerRecovery|TestPermitRecoveryProcedure|TestDispatchMigrationOnRetainedRows|TestOldWorkerReservationAtSchema6|TestDispatchGuards|TestClaimantProcessesThroughDueAt'
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_CA_FILE="$CAROOT_DIR/rootCA.pem" RDV2_ENV_FILE="$ROOT/$ENV_FILE" RDV2_ENV_ID="$ENV_ID" \
  RDV2_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" RDV2_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  RDV2_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" RDV2_MCP_OUT="$out" \
    go test -count=1 -timeout 30m -tags 'mcp workflows maestro' -run '^TestMaestro' ./tests/mcp/ -v "$@"
}

# Observability suite (RDV2-WS-P05): exporter bound/drop/unsampled unit
# tests, then real ingestion, dashboards, investigation, collector outage and
# redaction/cardinality checks on the SELECTED environment (stops and
# restarts its collector, API and worker).
cmd_test_observability() {
  prepare_runtime
  local out="${RDV2_MCP_OUT:-$ENV_DIR/observability-tests}" # not $ENV_DIR/observability: that is the LGTM data
  mkdir -p "$out"
  go test -count=1 ./internal/platform/telemetry/
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_CA_FILE="$CAROOT_DIR/rootCA.pem" RDV2_ENV_FILE="$ROOT/$ENV_FILE" RDV2_ENV_ID="$ENV_ID" \
  RDV2_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" RDV2_OTEL_FILE="$ENV_DIR/otel/traces.jsonl" \
  RDV2_COMPOSE_PROJECT="$(grep '^COMPOSE_PROJECT_NAME=' "$COMPOSE_ENV" | cut -d= -f2)" RDV2_MCP_OUT="$out" \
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
# permit (RDV2-WS-P05-CORRECTIONS F04; docs/operations/runbooks.md). The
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
  mkdir -p "$ENV_DIR/e2e"
  RDV2_ENTRY_URL="$ENTRY_URL" RDV2_BUILD_ENV="$BUILD_DIR/build.env" RDV2_ENV_ID="$ENV_ID" \
  RDV2_FIXTURE_PASSWORD_DIR="$ENV_DIR/identity-fixtures" \
  RDV2_E2E_SCREENSHOT="${RDV2_E2E_SCREENSHOT:-$ENV_DIR/e2e/status-page.png}" \
    pnpm --filter @rdv2/e2e test "$@"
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

main() {
  local cmd="${1:-}"; shift || true
  case "$cmd" in
    doctor|bootstrap|trust|generate|check|build|up|migrate|seed|status|smoke|logs|down) "cmd_$cmd" "$@" ;;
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
    compose) prepare_runtime; compose "$@" ;; # operator passthrough for the selected environment
    *) die "unknown command: $cmd (see make help)" ;;
  esac
}

main "$@"
