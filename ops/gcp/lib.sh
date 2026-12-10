#!/usr/bin/env bash
# Shared guards for RDV2 cloud-study commands (ADR-0015). Sourced, not run.
# Every command loads the target lock, then positively identifies the active
# account and the project ID + number before any mutation.
set -euo pipefail

RDV2_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
RDV2_LOCK=${RDV2_LOCK:-$RDV2_ROOT/infra/gcp/study/target.lock.json}
RDV2_PRIVATE=${RDV2_PRIVATE:-$RDV2_ROOT/artifacts/private/gcp}

# Windows (Git Bash): gcloud prints CRLF, and `read` would keep the CR in
# identifiers (the target guard then refuses the project number). Strip it
# for every caller; exit status is preserved by pipefail.
case $(uname -s) in
  MINGW* | MSYS* | CYGWIN*) gcloud() { command gcloud "$@" | tr -d '\r'; } ;;
esac

rdv2_die() { echo "rdv2-gcp: $*" >&2; exit 1; }
rdv2_log() { echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] $*" >&2; }

# rdv2_tools_dir prints where this checkout builds the tools below: one
# directory per checkout under the private directory. Two checkouts may share
# a private directory (the scheduled poller's and an operator's second
# checkout, RDV2-WS-P08); with one file name per tool, a build from one tree
# replaced the binary while the other tree's process was loading it ("fatal
# error: missing stackmap").
rdv2_tools_dir() {
  printf '%s/tools/%s\n' "$RDV2_PRIVATE" "$(printf '%s' "$RDV2_ROOT" | cksum | cut -d' ' -f1)"
}

# The policy tool. On a Windows operator device with Smart App Control, the
# unsigned executable that `go run` builds is refused. RDV2_INFRA_WSL=<distro>
# builds the tool for Linux instead and runs it in that WSL distribution; the
# Windows policy is left as it is. Git Bash paths (/c/...) in the arguments
# become WSL paths (/mnt/c/...).
# The lifecycle engine also runs the identity seed of an application
# environment (RDV2-WS-P08): the seed tool is built next to it for the same
# platform and named by RDV2_SEED_BIN; GH_TOKEN (the operator's GitHub token,
# for the state branch) is passed through when set.
rdv2_infra() {
  local tools
  tools=$(rdv2_tools_dir)
  mkdir -p "$tools"
  if [[ -z ${RDV2_INFRA_WSL:-} ]]; then
    (cd "$RDV2_ROOT" && go build -o "$tools/rdv2seed" ./ops/rdv2seed) || return
    (cd "$RDV2_ROOT" && RDV2_SEED_BIN=$tools/rdv2seed go run ./ops/rdv2infra "$@")
    return
  fi
  local bin=$tools/rdv2infra-linux seed=$tools/rdv2seed-linux args=() a
  (cd "$RDV2_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$bin" ./ops/rdv2infra) || return
  (cd "$RDV2_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$seed" ./ops/rdv2seed) || return
  for a in "$@"; do
    [[ $a == /[a-zA-Z]/* ]] && a=/mnt$a
    args+=("$a")
  done
  (cd "$RDV2_ROOT" && MSYS_NO_PATHCONV=1 RDV2_SEED_BIN=/mnt$seed \
    WSLENV=${WSLENV:+$WSLENV:}GOOGLE_OAUTH_ACCESS_TOKEN:GH_TOKEN:RDV2_SEED_BIN \
    wsl.exe -d "$RDV2_INFRA_WSL" -- "/mnt$bin" "${args[@]}")
}

# The local operator tool (ops/rdv2ctl) on the cloud engine's ledger: the
# durable maintenance record of a cloud backup (RDV2-WS-P08) is the same
# record as a local one. Built and run like rdv2_infra; RDV2_LIFECYCLE_DIR
# reaches WSL as a translated path.
rdv2_ctl() {
  local dir=${RDV2_LIFECYCLE_DIR:-$RDV2_PRIVATE/lifecycle}
  if [[ -z ${RDV2_INFRA_WSL:-} ]]; then
    (cd "$RDV2_ROOT" && RDV2_LIFECYCLE_DIR=$dir go run ./ops/rdv2ctl "$@")
    return
  fi
  local bin args=() a
  bin=$(rdv2_tools_dir)/rdv2ctl-linux
  mkdir -p "${bin%/*}"
  (cd "$RDV2_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$bin" ./ops/rdv2ctl) || return
  for a in "$@"; do
    [[ $a == /[a-zA-Z]/* ]] && a=/mnt$a
    args+=("$a")
  done
  (cd "$RDV2_ROOT" && MSYS_NO_PATHCONV=1 RDV2_LIFECYCLE_DIR=/mnt$dir WSLENV=${WSLENV:+$WSLENV:}RDV2_LIFECYCLE_DIR \
    wsl.exe -d "$RDV2_INFRA_WSL" -- "/mnt$bin" "${args[@]}")
}

rdv2_load_lock() {
  local env_lines
  env_lines=$(rdv2_infra env -lock "$RDV2_LOCK") || rdv2_die "invalid target lock $RDV2_LOCK"
  while IFS='=' read -r k v; do
    [[ $k =~ ^RDV2_[A-Z_]+$ ]] || rdv2_die "unexpected lock key $k"
    printf -v "$k" '%s' "$v"
    export "${k?}"
  done <<<"$env_lines"
}

# Positive identification: account, project ID and number from the API, never
# from gcloud's configured default project.
rdv2_guard_target() {
  local account id number
  account=$(gcloud auth list --filter=status:ACTIVE --format='value(account)' 2>/dev/null | head -n1)
  read -r id number < <(gcloud projects describe "$RDV2_PROJECT_ID" --format='value(projectId,projectNumber)') \
    || rdv2_die "cannot describe project $RDV2_PROJECT_ID"
  rdv2_infra guard -lock "$RDV2_LOCK" -account "$account" -project-id "$id" -project-number "$number"
  # From here on every gcloud call, and the kubectl credential plugin, uses
  # the identified account and project even if the operator's gcloud
  # configuration changes while a long command runs.
  export CLOUDSDK_CORE_ACCOUNT=$RDV2_OPERATOR CLOUDSDK_CORE_PROJECT=$RDV2_PROJECT_ID
}

# Git operations identify the repository by its immutable id and owner id,
# with whichever GitHub account the operator's gh is signed in to.
rdv2_guard_repository() {
  local got
  got=$(gh api "repos/$RDV2_REPOSITORY" --jq '"\(.id) \(.owner.id)"') || rdv2_die "cannot read repository $RDV2_REPOSITORY"
  [[ $got == "$RDV2_REPOSITORY_ID $RDV2_REPOSITORY_OWNER_ID" ]] ||
    rdv2_die "repository $RDV2_REPOSITORY is not the locked repository (id or owner differs)"
}

# Billing must be enabled on the project AND its billing account must be open.
rdv2_guard_billing() {
  local enabled acct open
  read -r enabled acct < <(gcloud billing projects describe "$RDV2_PROJECT_ID" --format='value(billingEnabled,billingAccountName)')
  [[ $enabled == True ]] || rdv2_die "billing is not enabled on $RDV2_PROJECT_ID"
  open=$(gcloud billing accounts describe "${acct#billingAccounts/}" --format='value(open)') \
    || rdv2_die "cannot read billing account state"
  [[ $open == True ]] || rdv2_die "billing account ${acct#billingAccounts/} is closed (BILLING_DISABLED); owner action required"
}
