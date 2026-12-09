#!/usr/bin/env bash
# Builds the four RDV2 images once from a clean main revision, pushes them to
# the study Artifact Registry under an immutable main-<sha12> tag (BuildKit
# SBOM + max provenance attestations) and writes an rdv2.release/v1alpha1
# candidate descriptor whose digests are the pushed registry digests.
#
# Runs only in .github/workflows/publish-candidate.yml after the federated
# GitHub identity was exchanged (no key file). It refuses any other
# repository, ref or dirty tree, and never moves or overwrites a tag: the
# repository has immutable tags, so a repeated run of the same revision
# fails at push instead of replacing a published digest.
#
# All four images are built before the first push, so a build failure
# publishes nothing. If a push still fails midway, that revision is
# abandoned: its tags stay, no descriptor names them, and the next main
# revision publishes a complete candidate (runbook section 9). The
# descriptor is printed to the run log as well as written to the file, and
# the registry holds everything needed to write it again.
#
# Usage: ops/gcp/publish-candidate.sh <descriptor-out>
set -euo pipefail
cd "$(dirname "$0")/../.."

die() { echo "publish-candidate: $*" >&2; exit 1; }
out="${1:?descriptor output path required}"
lock=infra/gcp/study/target.lock.json

repo_key="$(jq -er .repositoryKey "$lock")"
want_repo_id="${repo_key#github:}"
project="$(jq -er .projectId "$lock")"
region="$(jq -er .region "$lock")"

# Positive identification of repository, ref and revision (never defaults).
[[ "${GITHUB_REPOSITORY_ID:-}" == "$want_repo_id" ]] || die "repository id ${GITHUB_REPOSITORY_ID:-unset} is not $want_repo_id"
[[ "${GITHUB_REF:-}" == refs/heads/main ]] || die "ref ${GITHUB_REF:-unset} is not refs/heads/main"
[[ "${GITHUB_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || die "GITHUB_SHA is not a commit SHA"
[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" ]] || die "checkout is not $GITHUB_SHA"

manifest="$(mktemp)"
ids="$(go run ./ops/rdv2ctl source-id -manifest "$manifest")"
val() { sed -n "s/^$1=//p" <<<"$ids"; }
SOURCE_REVISION="$(val SOURCE_REVISION)"
SOURCE_STATE="$(val SOURCE_STATE)"
SOURCE_CONTENT_DIGEST="$(val SOURCE_CONTENT_DIGEST)"
[[ "$SOURCE_REVISION" == "$GITHUB_SHA" ]] || die "source identity revision $SOURCE_REVISION is not $GITHUB_SHA"
[[ "$(val SOURCE_REF)" == refs/heads/main ]] || die "source identity ref is not refs/heads/main"
[[ "$SOURCE_STATE" == clean ]] || die "source tree is $SOURCE_STATE, not clean"
[[ "$SOURCE_CONTENT_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || die "content digest missing"

release="main-${GITHUB_SHA:0:12}"
registry="${region}-docker.pkg.dev/${project}/rdv2"

labels=(--label "dev.rdv2.release.id=$release" --label "dev.rdv2.source.revision=$SOURCE_REVISION"
  --label "dev.rdv2.source.ref=refs/heads/main" --label "dev.rdv2.source.state=$SOURCE_STATE"
  --label "dev.rdv2.source.content-digest=$SOURCE_CONTENT_DIGEST"
  --label "org.opencontainers.image.revision=$SOURCE_REVISION"
  --label "org.opencontainers.image.source=https://github.com/${GITHUB_REPOSITORY}")
args=(--build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$SOURCE_REVISION"
  --build-arg "SOURCE_STATE=$SOURCE_STATE" --build-arg "SOURCE_CONTENT_DIGEST=$SOURCE_CONTENT_DIGEST")

declare -A digest
build() { # nopush|push name dockerfile [build-args...]
  local mode="$1" name="$2" file="$3"; shift 3
  local common=(--platform linux/amd64 -f "$file" "${labels[@]}" "$@" --provenance mode=max --sbom true)
  if [[ $mode == nopush ]]; then
    # Fills the builder cache only; the push pass below reuses it.
    docker buildx build "${common[@]}" --output type=cacheonly . >&2
    return
  fi
  local meta; meta="$(mktemp)"
  docker buildx build "${common[@]}" \
    --tag "$registry/rdv2-$name:$release" --metadata-file "$meta" --push . >&2
  digest[$name]="$(jq -er '."containerimage.digest"' "$meta")"
  [[ "${digest[$name]}" =~ ^sha256:[0-9a-f]{64}$ ]] || die "no registry digest for $name"
}
for pass in nopush push; do
  build "$pass" api apps/api/Dockerfile "${args[@]}"
  build "$pass" web apps/web/Dockerfile
  build "$pass" entry platform/entry/Dockerfile
  build "$pass" worker apps/worker/Dockerfile "${args[@]}"
done

# Read back every digest from the registry (the descriptor never trusts the
# build output alone).
for n in api web entry worker; do
  got="$(docker buildx imagetools inspect "$registry/rdv2-$n:$release" --format '{{json .Manifest}}' | jq -er .digest)"
  [[ "$got" == "${digest[$n]}" ]] || die "registry digest of rdv2-$n:$release is $got, build reported ${digest[$n]}"
done

contract="$(sed -n 's/^  version: \([0-9]*\.[0-9]*\.[0-9]*\)$/\1/p' contracts/http/openapi.yaml | head -1)"
schema="$(find database/migrations -name '[0-9][0-9][0-9][0-9][0-9]_*.sql' -printf '%f\n' | sort | tail -1 | cut -c1-5 | sed 's/^0*//')"
workflow="$(jq -er .workflow agents/followup-assistant/definition.json)"
agent="$(jq -er '"\(.id)@\(.version)"' agents/followup-assistant/definition.json)"
[[ -n "$contract" && -n "$schema" ]] || die "contract or schema version not found"

umask 077
cat >"$out" <<EOF
# Candidate descriptor written by ops/gcp/publish-candidate.sh in
# GitHub Actions run ${GITHUB_RUN_ID:-unknown} (attempt ${GITHUB_RUN_ATTEMPT:-1}).
# Digests are registry manifest digests read back from Artifact Registry;
# each image index carries BuildKit SBOM and max-mode provenance.
schemaVersion: rdv2.release/v1alpha1
status: candidate
releaseId: $release
source:
  repositoryKey: $repo_key
  ref: refs/heads/main
  revision: $SOURCE_REVISION
  state: $SOURCE_STATE
  contentDigest: $SOURCE_CONTENT_DIGEST
components:
  - {name: api, implementation: implemented, image: $registry/rdv2-api, digest: ${digest[api]}}
  - {name: web, implementation: implemented, image: $registry/rdv2-web, digest: ${digest[web]}}
  - {name: entry, implementation: implemented, image: $registry/rdv2-entry, digest: ${digest[entry]}}
  - {name: worker, implementation: implemented, image: $registry/rdv2-worker, digest: ${digest[worker]}}
  # The dispatcher runs the worker image with another entrypoint.
  - {name: dispatcher, implementation: implemented, image: $registry/rdv2-worker, digest: ${digest[worker]}}
versions:
  contract: "$contract"
  schema: "$schema"
  workflow: $workflow
  agent: $agent
promotion:
  path: [main-revision, immutable-candidate, ephemeral-staging, main-production]
  evidence: artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/candidate/
EOF
go run ./ops/rdv2ctl validate-release "$out" >&2 || die "descriptor failed validation"
# The same binding that `make check-release ... PUBLICATION_READY=1` applies.
go run ./ops/rdv2ctl publication-ready -repository-key "$repo_key" -registry "$registry/" "$out" >&2 ||
  die "descriptor is not a published candidate of $repo_key in $registry"
echo "candidate $release published; descriptor $out"
echo "----- candidate descriptor -----"
cat "$out"
echo "----- end of candidate descriptor -----"
