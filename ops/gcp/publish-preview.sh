#!/usr/bin/env bash
# Publishes one branch preview built by build-preview.sh (WSLAB-P08,
# ADR-0015 A5): pushes the OCI archives with their attestations, digests
# preserved, to the separate preview repository under the immutable tag
# preview-<sha12>, then reads every fact back from the registry and scans
# the published bytes exactly as a main candidate (candidate-lib.sh). The
# descriptor has status `preview`: it is never promotion-eligible.
# Runs only in the `publish` job of .github/workflows/publish-preview.yml,
# from main's checkout, after the preview identity was federated.
#
# Usage: ops/gcp/publish-preview.sh <archive-dir> <descriptor-out>
set -euo pipefail
cd "$(dirname "$0")/../.."
die() { echo "publish-preview: $*" >&2; exit 1; }
in="${1:?archive directory required}" out="${2:?descriptor output path required}"
lock=infra/gcp/study/target.lock.json
repo_key="$(jq -er .repositoryKey "$lock")"
project="$(jq -er .projectId "$lock")"
region="$(jq -er .region "$lock")"
[[ "${GITHUB_REPOSITORY_ID:-}" == "${repo_key#github:}" ]] || die "repository id ${GITHUB_REPOSITORY_ID:-unset} is not ${repo_key#github:}"
[[ "${GITHUB_REF:-}" == refs/heads/main ]] || die "the preview publisher runs from main's definition only"
[[ "${GITHUB_RUN_ID:-}" =~ ^[0-9]+$ && "${GITHUB_RUN_ATTEMPT:-}" =~ ^[0-9]+$ ]] || die "no GitHub Actions run identity"

src() { sed -n "s/^$1=//p" "$in/source.txt"; }
branch="$(src branch)" sha="$(src sha)" release="$(src release)"
[[ $branch =~ ^[A-Za-z0-9._/-]+$ && $branch != main && $sha =~ ^[0-9a-f]{40}$ && $release == "preview-${sha:0:12}" ]] ||
  die "source.txt does not name a branch preview"
[[ "$branch" == "${WSLAB_PREVIEW_BRANCH:-}" && "$sha" == "${WSLAB_PREVIEW_SHA:-}" ]] || die "archives are not the requested $WSLAB_PREVIEW_BRANCH@$WSLAB_PREVIEW_SHA"
SOURCE_REVISION=$sha SOURCE_STATE=clean SOURCE_CONTENT_DIGEST="$(src contentDigest)"
[[ $SOURCE_CONTENT_DIGEST =~ ^sha256:[0-9a-f]{64}$ ]] || die "content digest missing"
registry="${region}-docker.pkg.dev/${project}/wslab-preview"

# shellcheck source=ops/gcp/candidate-lib.sh
source ops/gcp/candidate-lib.sh
work="$(mktemp -d)"
cand_reports="${WSLAB_SCAN_REPORTS:-$work/reports}"
mkdir -p "$cand_reports"
cand_scanner_install "$work/scanner"
for n in api web entry worker; do
  f="$in/wslab-$n.oci.tar"
  [[ -s $f ]] || die "missing archive $f"
  skopeo copy --quiet --all --preserve-digests --digestfile "$work/$n.digest" \
    --dest-creds "oauth2accesstoken:$(gcloud auth print-access-token)" \
    "oci-archive:$f" "docker://$registry/wslab-$n:$release" >&2
  digest[$n]="$(cat "$work/$n.digest")"
  [[ "${digest[$n]}" =~ ^sha256:[0-9a-f]{64}$ ]] || die "no registry digest for $n"
done
for n in api web entry worker; do cand_read_back "$n"; done

run="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}/attempts/${GITHUB_RUN_ATTEMPT}"
CAND_STATUS=preview CAND_REF="refs/heads/$branch" CAND_WORKFLOW=.github/workflows/publish-preview.yml \
  CAND_PATH="[branch-revision, preview]" CAND_READY=preview-ready CAND_EVIDENCE=artifacts/evidence/v0.1.0/WSLAB-P08/preview/ \
  cand_describe "$out" "$run" "# Branch preview descriptor written by ops/gcp/publish-preview.sh in
# GitHub Actions run ${GITHUB_RUN_ID} (attempt ${GITHUB_RUN_ATTEMPT}); never promotion-eligible.
# Digests, platform, command and attestation manifest of every image are
# read back from Artifact Registry; each scan judged the published bytes."
echo "preview $release of $branch published; descriptor $out"
echo "----- preview descriptor -----"
cat "$out"
echo "----- end of preview descriptor -----"
