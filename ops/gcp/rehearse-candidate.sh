#!/usr/bin/env bash
# Rehearses candidate publication against a throwaway local registry: the
# same builds, registry read-back, file checks, pinned scanner, scan policy
# and descriptor checks as ops/gcp/publish-candidate.sh, for any commit, so
# that a blocking finding or a broken image is found before a change is
# integrated into main. It never touches the study registry: the registry
# must be on localhost, and the descriptor it writes is not a candidate
# (it is marked as a rehearsal and names a source that may not be on main).
#
# Needs a buildx builder that can push to the local registry (for example
# the docker-container driver with network=host and plain HTTP for it).
#
# Usage: ops/gcp/rehearse-candidate.sh <localhost:PORT/path> <descriptor-out>
set -euo pipefail
cd "$(dirname "$0")/../.."

die() { echo "rehearse-candidate: $*" >&2; exit 1; }
registry="${1:?local registry prefix required}"
out="${2:?descriptor output path required}"
[[ "$registry" =~ ^(localhost|127\.0\.0\.1):[0-9]+/[a-z0-9/_-]+$ ]] || die "$registry is not a local registry path"

repo_key="$(jq -er .repositoryKey infra/gcp/study/target.lock.json)"
ids="$(go run ./ops/rdv2ctl source-id)"
val() { sed -n "s/^$1=//p" <<<"$ids"; }
SOURCE_REVISION="$(val SOURCE_REVISION)"
SOURCE_STATE="$(val SOURCE_STATE)"
SOURCE_CONTENT_DIGEST="$(val SOURCE_CONTENT_DIGEST)"
SOURCE_REF="$(val SOURCE_REF)"
[[ "$SOURCE_REVISION" =~ ^[0-9a-f]{40}$ && "$SOURCE_STATE" == clean ]] || die "rehearse a clean commit (state $SOURCE_STATE)"
release="main-${SOURCE_REVISION:0:12}"

# shellcheck source=ops/gcp/candidate-lib.sh
source ops/gcp/candidate-lib.sh
work="$(mktemp -d)"
cand_reports="${RDV2_SCAN_REPORTS:-$work/reports}"
mkdir -p "$cand_reports"
cand_scanner_install "$work/scanner"
cand_build_all
for n in api web entry worker; do cand_read_back "$n"; done
cand_describe "$out" "https://github.com/rehearsal/rdv2-lab/actions/runs/0/attempts/1" \
  "# REHEARSAL ONLY, NOT A CANDIDATE: source $SOURCE_REVISION ($SOURCE_REF),
# pushed to the throwaway registry $registry by ops/gcp/rehearse-candidate.sh."
echo "rehearsal of $SOURCE_REVISION passed; descriptor $out"
cat "$out"
