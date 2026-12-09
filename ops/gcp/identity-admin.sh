#!/usr/bin/env bash
# Master-realm setting of the platform Keycloak that the realm import cannot
# carry (RDV2-WS-P07, ADR-0015). The admin console signs in through the
# master realm's frontend URL, which by default is the product-facing SSO
# host, where every master path is denied. This points the master realm at
# the IAP-protected admin host, so the console and its login stay together.
#
#   ops/gcp/identity-admin.sh            set the frontend URL and read it back
#   ops/gcp/identity-admin.sh CHECK=1    read back only, fail on a mismatch
#
# Idempotent. kcadm runs inside the Keycloak pod with the pod's own bootstrap
# administrator; no credential leaves the pod or is printed. Once a named
# administrator replaces the bootstrap one, make this change in the console.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target

check=""
for a in "$@"; do
  case $a in
    CHECK=1) check=1 ;;
    *) rdv2_die "unknown argument $a" ;;
  esac
done

kubeconfig=$RDV2_PRIVATE/kubeconfig
# Git Bash on Windows: path conversion is off for the exec below, so kubectl
# needs a native kubeconfig path.
if command -v cygpath >/dev/null; then kubeconfig=$(cygpath -m "$kubeconfig"); fi
export KUBECONFIG=$kubeconfig
ctx=$(kubectl config current-context)
[[ $ctx == "gke_${RDV2_PROJECT_ID}_${RDV2_ZONE}_rdv2-study" ]] || rdv2_die "unexpected context $ctx"

# The remote script takes the admin URL from the pod's own KC_HOSTNAME_ADMIN,
# so the Deployment stays the single source of that host.
remote='
set -euo pipefail
cfg=$(mktemp /tmp/kcadm.XXXXXX)
trap "rm -f \"$cfg\"" EXIT
kc() { /opt/keycloak/bin/kcadm.sh "$@" --config "$cfg"; }
[[ -n ${KC_HOSTNAME_ADMIN:-} ]] || { echo "KC_HOSTNAME_ADMIN is not set" >&2; exit 1; }
login() {
  KC_CLI_PASSWORD=$KC_BOOTSTRAP_ADMIN_PASSWORD kc config credentials \
    --server http://localhost:8080/auth --realm master \
    --user "$KC_BOOTSTRAP_ADMIN_USERNAME" >/dev/null 2>&1 ||
    { echo "bootstrap administrator login failed" >&2; exit 1; }
}
login
if [[ $1 != check ]]; then
  kc update realms/master -s "attributes.frontendUrl=$KC_HOSTNAME_ADMIN" >/dev/null
  # The update changes the master issuer, so the token above is no longer
  # accepted: sign in again before reading back.
  login
fi
got=$(kc get realms/master --fields "attributes(frontendUrl)" |
  sed -n "s/.*\"frontendUrl\" *: *\"\([^\"]*\)\".*/\1/p")
echo "want=$KC_HOSTNAME_ADMIN got=$got"
[[ $got == "$KC_HOSTNAME_ADMIN" ]]
'
mode=set
[[ -n $check ]] && mode=check
# MSYS_NO_PATHCONV keeps Git Bash from rewriting the paths of the remote script.
out=$(MSYS_NO_PATHCONV=1 kubectl -n rdv2-platform exec deploy/platform-keycloak -c keycloak -- bash -c "$remote" bash "$mode") ||
  rdv2_die "master realm frontend URL is not the admin host${out:+ ($out)}"
rdv2_log "master realm frontend URL: $out"
