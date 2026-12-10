#!/usr/bin/env bash
# Builds the four RDV2 images of one branch commit into OCI archives, with
# SBOM and max-mode provenance attestations, without any registry or cloud
# credential (RDV2-WS-P08, ADR-0015 A5). Runs in the `build` job of
# .github/workflows/publish-preview.yml from main's copy of this script,
# with the branch checkout as the working directory; the `publish` job pushes
# the archives with the preview identity. Nothing here is pushed.
#
# Usage: build-preview.sh <out-dir> <branch> <sha>
set -euo pipefail
die() { echo "build-preview: $*" >&2; exit 1; }
out="${1:?output directory required}" branch="${2:?branch required}" sha="${3:?sha required}"
[[ $branch =~ ^[A-Za-z0-9._/-]+$ && $branch != main ]] || die "invalid branch $branch"
[[ $sha =~ ^[0-9a-f]{40}$ ]] || die "invalid sha $sha"
[[ "$(git rev-parse HEAD)" == "$sha" ]] || die "checkout is not $sha"

ids="$(go run ./ops/rdv2ctl source-id)"
val() { sed -n "s/^$1=//p" <<<"$ids"; }
[[ "$(val SOURCE_REVISION)" == "$sha" && "$(val SOURCE_STATE)" == clean ]] || die "source is not a clean checkout of $sha"
digest="$(val SOURCE_CONTENT_DIGEST)"
release="preview-${sha:0:12}"
mkdir -p "$out"
labels=(--label "dev.rdv2.release.id=$release" --label "dev.rdv2.source.revision=$sha"
  --label "dev.rdv2.source.ref=refs/heads/$branch" --label "dev.rdv2.source.state=clean"
  --label "dev.rdv2.source.content-digest=$digest" --label "org.opencontainers.image.revision=$sha"
  --label "org.opencontainers.image.source=https://github.com/${GITHUB_REPOSITORY:-guiofsaints/rdv2-lab}")
args=(--build-arg "RELEASE_ID=$release" --build-arg "SOURCE_REVISION=$sha"
  --build-arg "SOURCE_STATE=clean" --build-arg "SOURCE_CONTENT_DIGEST=$digest")
build() { # <name> <dockerfile> [build-args...]
  local n="$1" f="$2"; shift 2
  docker buildx build --platform linux/amd64 -f "$f" "${labels[@]}" "$@" --provenance mode=max --sbom true \
    --output "type=oci,dest=$out/rdv2-$n.oci.tar" . >&2
}
build api apps/api/Dockerfile "${args[@]}"
build web apps/web/Dockerfile
build entry platform/entry/Dockerfile
build worker apps/worker/Dockerfile "${args[@]}"
printf 'branch=%s\nsha=%s\nrelease=%s\ncontentDigest=%s\n' "$branch" "$sha" "$release" "$digest" >"$out/source.txt"
echo "built $release of $branch into $out"
