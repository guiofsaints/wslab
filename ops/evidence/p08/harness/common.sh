# shellcheck shell=bash
# Shared helpers of the WSLAB-P08 evidence harness (sourced, never run).
# The harness runs on the operator device from a clean checkout, in Git Bash
# or Linux, with the operator's p08 environment: KUBECONFIG of the study
# cluster, WSLAB_LIFECYCLE_DIR (the engine's ledger), WSLAB_PRIVATE (private
# operator files) and gcloud signed in as the locked operator. It only reads,
# except where a check says what it changes. Nothing here prints a secret
# value: secret contents are compared, never shown.
#
# Results go through ops/evidence/p08/lib.sh (run directory, commands.tsv,
# checks.tsv, verdict). An assertion file of a check lists one line per
# assertion, "ok" or "FAIL", so the artifact shows what was compared.

H_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# The shell's own form of the path (/c/... in Git Bash, where Git for
# Windows prints C:/...): ops/gcp/lib.sh turns only /c/... arguments into
# WSL paths for the engine.
WSLAB_ROOT=$(cd "$(git -C "$H_DIR" rev-parse --show-toplevel)" && pwd)
export WSLAB_ROOT
# shellcheck source=../../../../ops/evidence/p08/lib.sh
source "$WSLAB_ROOT/ops/evidence/p08/lib.sh"

H_PROJECT=tmp-site
H_NUMBER=791811745515
H_BUCKET=wslab-$H_NUMBER-backups
H_DOMAIN=wslab.tmp.site
K=${WSLAB_KUBECTL:-kubectl}
LEDGER=${WSLAB_LIFECYCLE_DIR:?WSLAB_LIFECYCLE_DIR must name the engine ledger}

# Windows tools print CRLF; every helper strips it.
gc() { gcloud "$@" | tr -d '\r'; }
kc() { "$K" "$@" | tr -d '\r'; }
jqr() { jq "$@" | tr -d '\r'; }
curl_s() { curl -sS --max-time 20 "$@"; }

# psql_in <namespace> <pod> <database> <sql>: one read-only statement as the
# database superuser inside the environment's own PostgreSQL pod.
psql_in() {
  "$K" -n "$1" exec "$2" -c postgres -- psql -U postgres -d "$3" -qXAt -v ON_ERROR_STOP=1 -c "$4" | tr -d '\r'
}

# Assertions: a_begin <file>, then a <description> <command...> (the
# command's success is the assertion; its output is discarded), a_end
# returns 0 only if every assertion held.
a_begin() { A_FILE=$1 A_FAIL=0; : >>"$A_FILE"; }
a() {
  local d=$1
  shift
  if "$@" >/dev/null 2>&1; then
    echo "ok   $d" >>"$A_FILE"
  else
    echo "FAIL $d" >>"$A_FILE"
    A_FAIL=1
  fi
}
a_end() { [[ $A_FAIL == 0 ]]; }
eq() { [[ "$1" == "$2" ]]; }
ne() { [[ "$1" != "$2" ]]; }
ge() { [[ "$1" =~ ^[0-9]+$ && "$1" -ge "$2" ]]; }
has() { [[ "$1" == *"$2"* ]]; }
hasnt() { [[ "$1" != *"$2"* ]]; }

# env_state <id>: the ledger record of an environment of this operator.
env_state() { cat "$LEDGER/envs/$1.json"; }

# bind_release <id>: P08_RELEASE and P08_DESCRIPTOR from the environment's
# ledger record unless set, and P08_GITOPS from its Argo CD Application.
bind_release() {
  local rel
  rel=$(env_state "$1" | jqr -r .release)
  export P08_RELEASE=${P08_RELEASE:-$rel}
  export P08_DESCRIPTOR=${P08_DESCRIPTOR:-$LEDGER/releases/$P08_RELEASE.yaml}
  export P08_NAMESPACE=wslab-$1 WSLAB_PROJECT_ID=$H_PROJECT
  P08_GITOPS=$(kc -n argocd get application "wslab-$1" -o jsonpath='{.status.sync.revision}' 2>/dev/null || true)
  export P08_GITOPS
}
