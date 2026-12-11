#!/usr/bin/env bash
# Builds the four WSLAB images once from a clean main revision, pushes them to
# the study Artifact Registry under an immutable main-<sha12> tag (BuildKit
# SBOM + max provenance attestations), reads every fact back from the
# registry, scans the published bytes with the pinned scanner and writes an
# wslab.release/v1alpha1 candidate descriptor that carries the run, the
# platform, command, attestation and scan result of every image.
#
# Runs only in .github/workflows/publish-candidate.yml after the federated
# GitHub identity was exchanged (no key file). It refuses any other
# repository, ref or dirty tree, and never moves or overwrites a tag: the
# repository has immutable tags, so a repeated run of the same revision
# fails at push instead of replacing a published digest.
#
# The scanner and its database are prepared and all four images are built
# before the first push, so a scanner or build failure publishes nothing.
# If a push, a read-back check or the scan policy fails afterwards, that
# revision is abandoned: its tags stay, no descriptor names them, and the
# next main revision publishes a complete candidate (runbook section 9).
# The descriptor is printed to the run log as well as written to the file.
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
[[ "${GITHUB_RUN_ID:-}" =~ ^[0-9]+$ && "${GITHUB_RUN_ATTEMPT:-}" =~ ^[0-9]+$ ]] || die "no GitHub Actions run identity"

manifest="$(mktemp)"
ids="$(go run ./ops/wslabctl source-id -manifest "$manifest")"
val() { sed -n "s/^$1=//p" <<<"$ids"; }
SOURCE_REVISION="$(val SOURCE_REVISION)"
SOURCE_STATE="$(val SOURCE_STATE)"
SOURCE_CONTENT_DIGEST="$(val SOURCE_CONTENT_DIGEST)"
[[ "$SOURCE_REVISION" == "$GITHUB_SHA" ]] || die "source identity revision $SOURCE_REVISION is not $GITHUB_SHA"
[[ "$(val SOURCE_REF)" == refs/heads/main ]] || die "source identity ref is not refs/heads/main"
[[ "$SOURCE_STATE" == clean ]] || die "source tree is $SOURCE_STATE, not clean"
[[ "$SOURCE_CONTENT_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || die "content digest missing"

release="main-${GITHUB_SHA:0:12}"
registry="${region}-docker.pkg.dev/${project}/wslab"

# shellcheck source=ops/gcp/candidate-lib.sh
source ops/gcp/candidate-lib.sh
work="$(mktemp -d)"
cand_reports="${WSLAB_SCAN_REPORTS:-$work/reports}"
mkdir -p "$cand_reports"
cand_scanner_install "$work/scanner"
cand_build_all
for n in api web entry worker; do cand_read_back "$n"; done

run="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY}/actions/runs/${GITHUB_RUN_ID}/attempts/${GITHUB_RUN_ATTEMPT}"
cand_describe "$out" "$run" "# Candidate descriptor written by ops/gcp/publish-candidate.sh in
# GitHub Actions run ${GITHUB_RUN_ID} (attempt ${GITHUB_RUN_ATTEMPT}).
# Digests, platform, command and attestation manifest of every image are
# read back from Artifact Registry; each scan judged the published bytes."
echo "candidate $release published; descriptor $out"
echo "----- candidate descriptor -----"
cat "$out"
echo "----- end of candidate descriptor -----"
