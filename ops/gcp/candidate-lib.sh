# shellcheck shell=bash disable=SC2154 # registry, release, repo_key and cand_reports are set by the caller
# Shared steps of candidate publication (WSLAB-P07): build the four images
# once, read every published fact back from the registry, scan the published
# bytes and write the wslab.release/v1alpha1 descriptor. Sourced by
# ops/gcp/publish-candidate.sh (study registry, main only) and
# ops/gcp/rehearse-candidate.sh (a throwaway local registry, any commit).
# The caller sets: registry (image prefix without the trailing /), release,
# repo_key, SOURCE_REVISION, SOURCE_STATE, SOURCE_CONTENT_DIGEST, and
# defines die().

# Pinned scanner, built from its checksum-verified Go module (the same
# mechanism as govulncheck in ops/wslab.sh). Grype, not Trivy: Trivy releases
# and actions were compromised in March 2026 (GHSA-69fq-xp46-6x23).
GRYPE_MODULE="github.com/anchore/grype/cmd/grype@v0.122.1"
GRYPE_TOOL="github.com/anchore/grype@v0.122.1"

# Files every image must hold: the command of each component and the
# overrides the deployment renderer uses (dispatcher, migration).
declare -A cand_paths=(
  [api]="usr/local/bin/api usr/local/bin/migrate"
  [web]="usr/local/bin/docker-entrypoint.sh app/apps/web/server.js"
  [entry]="docker-entrypoint.sh usr/sbin/nginx etc/nginx/nginx.conf etc/nginx/wslab-upstreams.conf"
  [worker]="usr/local/bin/worker usr/local/bin/dispatcher"
)
declare -A digest provenance command scan
cand_scanner_db=""

# cand_scanner_install <dir>: builds the pinned scanner, checks the module
# version it was built from, and downloads its database once, so every image
# is judged against the same database. Runs before anything is pushed.
# The build verifies some hundred modules against sum.golang.org; publish
# runs 48378025064 and 48396797602 lost the build to an HTTP/2 stream reset
# of that service. A failed build is retried at most twice (the module cache
# keeps what was verified, and every module is still checksum-verified).
cand_scanner_install() {
  local dir="$1" attempt
  for attempt in 1 2 3; do
    GOBIN="$dir" go install "$GRYPE_MODULE" >&2 && break
    [[ $attempt == 3 ]] && die "scanner build failed after 3 attempts"
    echo "candidate: scanner build attempt $attempt failed; retrying in $((attempt * 20))s" >&2
    sleep $((attempt * 20))
  done
  go version -m "$dir/grype" | grep -Eq "^[[:space:]]+mod[[:space:]]+github.com/anchore/grype[[:space:]]+v0\.122\.1[[:space:]]" ||
    die "the scanner binary is not built from github.com/anchore/grype v0.122.1"
  export GRYPE="$dir/grype" GRYPE_CHECK_FOR_APP_UPDATE=false GRYPE_DB_CACHE_DIR="$dir/db"
  GRYPE_DB_AUTO_UPDATE=true "$GRYPE" db update >&2 || die "scanner database download failed"
  export GRYPE_DB_AUTO_UPDATE=false GRYPE_DB_VALIDATE_AGE=true GRYPE_DB_MAX_ALLOWED_BUILT_AGE=120h
  cand_scanner_db="$("$GRYPE" db status -o json)" || die "scanner database is not valid"
  jq -e '.valid == true' <<<"$cand_scanner_db" >/dev/null || die "scanner database is not valid"
}

# cand_build <nopush|push> <name> <dockerfile> [build-args...]
cand_build() {
  local mode="$1" name="$2" file="$3"; shift 3
  local common=(--platform linux/amd64 -f "$file" "${cand_labels[@]}" "$@" --provenance mode=max --sbom true)
  if [[ $mode == nopush ]]; then
    # Fills the builder cache only; the push pass below reuses it.
    docker buildx build "${common[@]}" --output type=cacheonly . >&2
    return
  fi
  local meta; meta="$(mktemp)"
  docker buildx build "${common[@]}" \
    --tag "$registry/wslab-$name:$release" --metadata-file "$meta" --push . >&2
  digest[$name]="$(jq -er '."containerimage.digest"' "$meta")"
  [[ "${digest[$name]}" =~ ^sha256:[0-9a-f]{64}$ ]] || die "no registry digest for $name"
}

# cand_build_all: both passes for the four images, so a build failure
# publishes nothing.
cand_build_all() {
  cand_labels=(--label "dev.wslab.release.id=$release" --label "dev.wslab.source.revision=$SOURCE_REVISION"
    --label "dev.wslab.source.ref=refs/heads/main" --label "dev.wslab.source.state=$SOURCE_STATE"
    --label "dev.wslab.source.content-digest=$SOURCE_CONTENT_DIGEST"
    --label "org.opencontainers.image.revision=$SOURCE_REVISION"
    --label "org.opencontainers.image.source=https://github.com/${GITHUB_REPOSITORY:-guiofsaints/wslab}")
  local args=(--build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION"
    --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST")
  local pass
  for pass in nopush push; do
    cand_build "$pass" api apps/api/Dockerfile "${args[@]}"
    cand_build "$pass" web apps/web/Dockerfile
    cand_build "$pass" entry platform/entry/Dockerfile
    cand_build "$pass" worker apps/worker/Dockerfile "${args[@]}"
  done
}

# cand_kv <key> <text>: the value of a key=value line (its own name, so the
# scripts that source this library keep their own helpers).
cand_kv() { sed -n "s/^$1=//p" <<<"$2"; }

# cand_read_back <name>: everything the descriptor says about an image is
# read from the registry, never from the build output alone: the tag
# resolves to the pushed index; the index holds exactly one linux/amd64
# image and its attestation manifest with an SPDX SBOM and SLSA provenance;
# the image config gives the command; the pulled filesystem holds every
# required file; the scanner judges the pulled bytes.
cand_read_back() {
  local n="$1" ref="$registry/wslab-$1" idx pm att cfg got
  idx="${digest[$n]}"
  got="$(docker buildx imagetools inspect "$ref:$release" --format '{{json .Manifest}}' | jq -er .digest)"
  [[ "$got" == "$idx" ]] || die "registry digest of wslab-$n:$release is $got, build reported $idx"
  local index; index="$(docker buildx imagetools inspect --raw "$ref@$idx")"
  pm="$(jq -er '[.manifests[] | select(.platform.os != "unknown")] |
    if length == 1 and .[0].platform.os == "linux" and .[0].platform.architecture == "amd64" and (.[0].platform.variant // "") == ""
    then .[0].digest else error("expected exactly one linux/amd64 image, found \(map(.platform))") end' <<<"$index")" ||
    die "wslab-$n: the index is not one linux/amd64 image"
  att="$(jq -er --arg pm "$pm" '[.manifests[] | select(.annotations["vnd.docker.reference.type"] == "attestation-manifest"
    and .annotations["vnd.docker.reference.digest"] == $pm)] | if length == 1 then .[0].digest else error("no single attestation manifest") end' <<<"$index")" ||
    die "wslab-$n: no attestation manifest for $pm"
  docker buildx imagetools inspect --raw "$ref@$att" | jq -e '[.layers[].annotations["in-toto.io/predicate-type"]] as $t |
    ($t | index("https://spdx.dev/Document")) != null and ($t | map(startswith("https://slsa.dev/provenance/")) | any)' >/dev/null ||
    die "wslab-$n: the attestation manifest lacks the SPDX SBOM or the SLSA provenance"
  cfg="$(docker buildx imagetools inspect "$ref@$pm" --format '{{json .Image}}')"
  command[$n]="$(jq -ec 'if has("config") then . else .["linux/amd64"] end |
    if .os == "linux" and .architecture == "amd64" then (.config.Entrypoint // []) + (.config.Cmd // []) else error("platform \(.os)/\(.architecture)") end' <<<"$cfg")" ||
    die "wslab-$n: image config is not linux/amd64"
  provenance[$n]="$att"

  docker pull --quiet --platform linux/amd64 "$ref@$idx" >&2
  local cid files p; cid="$(docker create --platform linux/amd64 "$ref@$idx")"
  files="$(docker export "$cid" | tar -tf -)"; docker rm "$cid" >/dev/null
  for p in ${cand_paths[$n]}; do
    grep -qxF "$p" <<<"$files" || die "wslab-$n: $p is missing from the published image"
  done

  local report="$cand_reports/wslab-$n.grype.json"
  "$GRYPE" -q -o json "docker:$ref@$idx" >"$report" || die "wslab-$n: scan failed"
  echo "--- scan of wslab-$n@$idx (policy: block fixable Critical/High or known-exploited) ---" >&2
  local out; out="$(go run ./ops/wslabctl scan-result "$report")" || die "wslab-$n: the scan blocks the publication"
  scan[$n]="{critical: $(cand_kv critical "$out"), high: $(cand_kv high "$out"), medium: $(cand_kv medium "$out"), low: $(cand_kv low "$out"), negligible: $(cand_kv negligible "$out"), unknown: $(cand_kv unknown "$out"), blocking: $(cand_kv blocking "$out"), report: \"$(cand_kv report "$out")\"}"
  cand_db_schema="$(cand_kv databaseSchema "$out")"; cand_db_built="$(cand_kv databaseBuilt "$out")"
}

# cand_component <name> <repo>: one descriptor entry (the dispatcher is the
# worker image with the renderer's command).
cand_component() {
  local n="$1" img="$2" cmd="${command[$2]}"
  [[ $n == dispatcher ]] && cmd='["/usr/local/bin/dispatcher"]'
  cat <<ENTRY
  - name: $n
    implementation: implemented
    image: $registry/wslab-$img
    digest: ${digest[$img]}
    platform: linux/amd64
    command: $cmd
    provenance: ${provenance[$img]}
    scan: ${scan[$img]}
ENTRY
}

# cand_describe <out> <run-url> <header>: writes and checks the descriptor.
cand_describe() {
  local out="$1" run="$2" header="$3" contract schema workflow agent published n
  contract="$(sed -n 's/^  version: \([0-9]*\.[0-9]*\.[0-9]*\)$/\1/p' contracts/http/openapi.yaml | head -1)"
  schema="$(find database/migrations -name '[0-9][0-9][0-9][0-9][0-9]_*.sql' -printf '%f\n' | sort | tail -1 | cut -c1-5 | sed 's/^0*//')"
  workflow="$(jq -er .workflow agents/followup-assistant/definition.json)"
  agent="$(jq -er '"\(.id)@\(.version)"' agents/followup-assistant/definition.json)"
  [[ -n "$contract" && -n "$schema" ]] || die "contract or schema version not found"
  published="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  umask 077
  {
    printf '%s\n' "$header"
    cat <<EOF2
schemaVersion: wslab.release/v1alpha1
status: ${CAND_STATUS:-candidate}
releaseId: $release
source:
  repositoryKey: $repo_key
  ref: ${CAND_REF:-refs/heads/main}
  revision: $SOURCE_REVISION
  state: $SOURCE_STATE
  contentDigest: $SOURCE_CONTENT_DIGEST
build:
  workflow: ${CAND_WORKFLOW:-.github/workflows/publish-candidate.yml}
  run: $run
  publishedAt: "$published"
scanner:
  tool: $GRYPE_TOOL
  databaseSchema: $cand_db_schema
  databaseBuilt: "$cand_db_built"
  policy: block-fixable-critical-high-or-known-exploited
components:
EOF2
    cand_component api api
    cand_component web web
    cand_component entry entry
    cand_component worker worker
    cand_component dispatcher worker
    cat <<EOF2
migration:
  image: $registry/wslab-api
  digest: ${digest[api]}
  command: ["/usr/local/bin/migrate"]
versions:
  contract: "$contract"
  schema: "$schema"
  workflow: $workflow
  agent: $agent
promotion:
  path: ${CAND_PATH:-[main-revision, immutable-candidate, ephemeral-staging, main-production]}
  evidence: ${CAND_EVIDENCE:-artifacts/evidence/v0.1.0/WSLAB-P07/cloud/candidate/}
EOF2
  } >"$out"
  go run ./ops/wslabctl validate-release "$out" >&2 || die "descriptor failed validation"
  # The same binding that `make check-release ... PUBLICATION_READY=1`
  # applies, including the observed facts and the scan policy.
  go run ./ops/wslabctl "${CAND_READY:-publication-ready}" -repository-key "$repo_key" -registry "$registry/" "$out" >&2 ||
    die "descriptor is not a published ${CAND_STATUS:-candidate} of $repo_key in $registry"
}
