#!/usr/bin/env bash
# Shared guards for WSLAB cloud-study commands (ADR-0015). Sourced, not run.
# Every command loads the target lock, then positively identifies the active
# account and the project ID + number before any mutation.
set -euo pipefail

WSLAB_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
WSLAB_LOCK=${WSLAB_LOCK:-$WSLAB_ROOT/infra/gcp/study/target.lock.json}
WSLAB_PRIVATE=${WSLAB_PRIVATE:-$WSLAB_ROOT/artifacts/private/gcp}

# Windows (Git Bash): gcloud prints CRLF, and `read` would keep the CR in
# identifiers (the target guard then refuses the project number). Strip it
# for every caller; exit status is preserved by pipefail.
case $(uname -s) in
  MINGW* | MSYS* | CYGWIN*) gcloud() { command gcloud "$@" | tr -d '\r'; } ;;
esac

wslab_die() { echo "wslab-gcp: $*" >&2; exit 1; }
wslab_log() { echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] $*" >&2; }

# wslab_tools_dir prints where this checkout builds the tools below: one
# directory per checkout under the private directory. Two checkouts may share
# a private directory (the scheduled poller's and an operator's second
# checkout, WSLAB-P08); with one file name per tool, a build from one tree
# replaced the binary while the other tree's process was loading it ("fatal
# error: missing stackmap").
wslab_tools_dir() {
  printf '%s/tools/%s\n' "$WSLAB_PRIVATE" "$(printf '%s' "$WSLAB_ROOT" | cksum | cut -d' ' -f1)"
}

# The policy tool. On a Windows operator device with Smart App Control, the
# unsigned executable that `go run` builds is refused. WSLAB_INFRA_WSL=<distro>
# builds the tool for Linux instead and runs it in that WSL distribution; the
# Windows policy is left as it is. Git Bash paths (/c/...) in the arguments
# become WSL paths (/mnt/c/...).
# The lifecycle engine also runs the identity seed of an application
# environment (WSLAB-P08): the seed tool is built next to it for the same
# platform and named by WSLAB_SEED_BIN; GH_TOKEN (the operator's GitHub token,
# for the state branch) is passed through when set.
wslab_infra() {
  local tools
  tools=$(wslab_tools_dir)
  mkdir -p "$tools"
  if [[ -z ${WSLAB_INFRA_WSL:-} ]]; then
    (cd "$WSLAB_ROOT" && go build -o "$tools/wslabseed" ./ops/wslabseed) || return
    (cd "$WSLAB_ROOT" && WSLAB_SEED_BIN=$tools/wslabseed go run ./ops/wslabinfra "$@")
    return
  fi
  local bin=$tools/wslabinfra-linux seed=$tools/wslabseed-linux args=() a
  (cd "$WSLAB_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$bin" ./ops/wslabinfra) || return
  (cd "$WSLAB_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$seed" ./ops/wslabseed) || return
  for a in "$@"; do
    [[ $a == /[a-zA-Z]/* ]] && a=/mnt$a
    args+=("$a")
  done
  (cd "$WSLAB_ROOT" && MSYS_NO_PATHCONV=1 WSLAB_SEED_BIN=/mnt$seed \
    WSLENV=${WSLENV:+$WSLENV:}GOOGLE_OAUTH_ACCESS_TOKEN:GH_TOKEN:WSLAB_SEED_BIN \
    wsl.exe -d "$WSLAB_INFRA_WSL" -- "/mnt$bin" "${args[@]}")
}

# The local operator tool (ops/wslabctl) on the cloud engine's ledger: the
# durable maintenance record of a cloud backup (WSLAB-P08) is the same
# record as a local one. Built and run like wslab_infra; WSLAB_LIFECYCLE_DIR
# reaches WSL as a translated path.
wslab_ctl() {
  local dir=${WSLAB_LIFECYCLE_DIR:-$WSLAB_PRIVATE/lifecycle}
  if [[ -z ${WSLAB_INFRA_WSL:-} ]]; then
    (cd "$WSLAB_ROOT" && WSLAB_LIFECYCLE_DIR=$dir go run ./ops/wslabctl "$@")
    return
  fi
  local bin args=() a
  bin=$(wslab_tools_dir)/wslabctl-linux
  mkdir -p "${bin%/*}"
  (cd "$WSLAB_ROOT" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$bin" ./ops/wslabctl) || return
  for a in "$@"; do
    [[ $a == /[a-zA-Z]/* ]] && a=/mnt$a
    args+=("$a")
  done
  (cd "$WSLAB_ROOT" && MSYS_NO_PATHCONV=1 WSLAB_LIFECYCLE_DIR=/mnt$dir WSLENV=${WSLENV:+$WSLENV:}WSLAB_LIFECYCLE_DIR \
    wsl.exe -d "$WSLAB_INFRA_WSL" -- "/mnt$bin" "${args[@]}")
}

wslab_load_lock() {
  local env_lines
  env_lines=$(wslab_infra env -lock "$WSLAB_LOCK") || wslab_die "invalid target lock $WSLAB_LOCK"
  while IFS='=' read -r k v; do
    [[ $k =~ ^WSLAB_[A-Z_]+$ ]] || wslab_die "unexpected lock key $k"
    printf -v "$k" '%s' "$v"
    export "${k?}"
  done <<<"$env_lines"
}

# Positive identification: account, project ID and number from the API, never
# from gcloud's configured default project.
wslab_guard_target() {
  local account id number
  account=$(gcloud auth list --filter=status:ACTIVE --format='value(account)' 2>/dev/null | head -n1)
  read -r id number < <(gcloud projects describe "$WSLAB_PROJECT_ID" --format='value(projectId,projectNumber)') \
    || wslab_die "cannot describe project $WSLAB_PROJECT_ID"
  wslab_infra guard -lock "$WSLAB_LOCK" -account "$account" -project-id "$id" -project-number "$number"
  # From here on every gcloud call, and the kubectl credential plugin, uses
  # the identified account and project even if the operator's gcloud
  # configuration changes while a long command runs.
  export CLOUDSDK_CORE_ACCOUNT=$WSLAB_OPERATOR CLOUDSDK_CORE_PROJECT=$WSLAB_PROJECT_ID
}

# Git operations identify the repository by its immutable id and owner id,
# with whichever GitHub account the operator's gh is signed in to.
wslab_guard_repository() {
  local got
  got=$(gh api "repos/$WSLAB_REPOSITORY" --jq '"\(.id) \(.owner.id)"') || wslab_die "cannot read repository $WSLAB_REPOSITORY"
  [[ $got == "$WSLAB_REPOSITORY_ID $WSLAB_REPOSITORY_OWNER_ID" ]] ||
    wslab_die "repository $WSLAB_REPOSITORY is not the locked repository (id or owner differs)"
}

# Billing must be enabled on the project AND its billing account must be open.
wslab_guard_billing() {
  local enabled acct open
  read -r enabled acct < <(gcloud billing projects describe "$WSLAB_PROJECT_ID" --format='value(billingEnabled,billingAccountName)')
  [[ $enabled == True ]] || wslab_die "billing is not enabled on $WSLAB_PROJECT_ID"
  open=$(gcloud billing accounts describe "${acct#billingAccounts/}" --format='value(open)') \
    || wslab_die "cannot read billing account state"
  [[ $open == True ]] || wslab_die "billing account ${acct#billingAccounts/} is closed (BILLING_DISABLED); owner action required"
}
