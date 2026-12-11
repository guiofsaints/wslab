#!/usr/bin/env bash
# What the platform Keycloak needs beyond its realm import (WSLAB-P07,
# ADR-0015 and its amendment A1). Keycloak imports a realm once and never
# again, and the import cannot carry master-realm settings or users.
#
#   ops/gcp/identity-admin.sh
#       Apply and read back: the master realm frontend URL (the admin host,
#       so the console and its login stay together), and the password policy,
#       lockout values, registration and password-reset switches,
#       required-action defaults and group roles of the operator realm as
#       the Git realm file states them. The master realm gets the same
#       lockout and switches, because its login page is public on the admin
#       host. The realm-management roles of each group of the realm file are
#       made exactly those of the file: a role that is not there is removed.
#   ops/gcp/identity-admin.sh CHECK=1
#       Read back only; fail on any difference.
#   ops/gcp/identity-admin.sh USER=<name> GROUP=<group> [PASSWORD_FILE=<file>]
#       Create or update a realm user who signs in with user name and
#       password only: member of exactly that group, no pending required
#       action, no second factor. PASSWORD_FILE (one line, 14+ characters of
#       A-Z a-z 0-9 . _ ~ -) sets the password and is required to create the
#       user; without it the password is left as it is. Realm-management
#       roles mapped to the user directly are removed: administration comes
#       from the group only. With CHECK=1 nothing changes and the user's
#       state is only reported.
#
# Idempotent. kcadm runs inside the Keycloak pod with the pod's own bootstrap
# administrator; no credential is printed, and a user password reaches the
# pod on standard input only.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"

check="" user="" group="" password_file=""
for a in "$@"; do
  case $a in
    CHECK=1) check=1 ;;
    USER=*) user=${a#USER=} ;;
    GROUP=*) group=${a#GROUP=} ;;
    PASSWORD_FILE=*) password_file=${a#PASSWORD_FILE=} ;;
    *) wslab_die "unknown argument $a" ;;
  esac
done

wslab_load_lock
wslab_guard_target

# One reading of the Git realm file for this script and the tests.
settings=()
while IFS= read -r line; do
  [[ -n $line ]] && settings+=("${line%$'\r'}")
done < <(wslab_infra realm -lock "$WSLAB_LOCK" -realm-file "$WSLAB_ROOT/platform/gcp-study/components/identity/realm.yaml")
[[ ${settings[0]:-} == realm=* ]] || wslab_die "cannot read the realm file"

password=""
if [[ -n $user ]]; then
  [[ $user =~ ^[a-z][a-z0-9._-]{1,62}$ ]] || wslab_die "USER must be a lower-case account name"
  [[ " ${settings[*]} " == *" group:$group "* ]] || wslab_die "GROUP must be a group of the realm file"
  mode=user
  [[ -n $check ]] && mode=usercheck
  if [[ -n $password_file && -z $check ]]; then
    [[ -f $password_file ]] || wslab_die "PASSWORD_FILE $password_file does not exist"
    password=$(tr -d '\r\n' <"$password_file")
    [[ $password =~ ^[A-Za-z0-9._~-]{14,128}$ ]] ||
      wslab_die "the password file needs one line of 14 to 128 characters from A-Z a-z 0-9 . _ ~ -"
  fi
  remote_args=("${settings[0]#realm=}" "$user" "$group" "${password:+1}")
else
  [[ -z $group$password_file ]] || wslab_die "GROUP and PASSWORD_FILE need USER"
  mode=set
  [[ -n $check ]] && mode=check
  remote_args=("${settings[@]}")
fi

kubeconfig=$WSLAB_PRIVATE/kubeconfig
# Git Bash on Windows: path conversion is off for the exec below, so kubectl
# needs a native kubeconfig path.
if command -v cygpath >/dev/null; then kubeconfig=$(cygpath -m "$kubeconfig"); fi
export KUBECONFIG=$kubeconfig
ctx=$(kubectl config current-context)
[[ $ctx == "gke_${WSLAB_PROJECT_ID}_${WSLAB_ZONE}_wslab-study" ]] || wslab_die "unexpected context $ctx"

# The remote script takes the admin URL from the pod's own KC_HOSTNAME_ADMIN,
# so the Deployment stays the single source of that host. It is passed in
# single quotes, so it must not contain one.
remote='
set -euo pipefail
cfg=$(mktemp /tmp/kcadm.XXXXXX)
trap "rm -f \"$cfg\"" EXIT
kcadm=/opt/keycloak/bin/kcadm.sh
server=http://localhost:8080/auth
kc() { "$kcadm" "$@" --config "$cfg"; }
rows() { kc get "$@" --format csv --noquotes; }
die() { echo "$*" >&2; exit 1; }
[[ -n ${KC_HOSTNAME_ADMIN:-} ]] || die "KC_HOSTNAME_ADMIN is not set"
login() {
  KC_CLI_PASSWORD=$KC_BOOTSTRAP_ADMIN_PASSWORD kc config credentials \
    --server "$server" --realm master \
    --user "$KC_BOOTSTRAP_ADMIN_USERNAME" >/dev/null 2>&1 ||
    die "bootstrap administrator login failed"
}
mode=$1
shift
login
fail=0
joined() { # lines on standard input -> sorted, comma-separated
  local items=() line i j t out=""
  while IFS= read -r line; do
    if [[ -n $line ]]; then items+=("$line"); fi
  done
  for ((i = 0; i < ${#items[@]}; i++)); do
    for ((j = i + 1; j < ${#items[@]}; j++)); do
      if [[ ${items[j]} < ${items[i]} ]]; then
        t=${items[i]}
        items[i]=${items[j]}
        items[j]=$t
      fi
    done
  done
  for line in "${items[@]}"; do out="$out${out:+,}$line"; done
  printf "%s" "$out"
}
report() { # what, wanted, found
  echo "$1 want=$2 got=$3"
  if [[ $2 != "$3" ]]; then fail=1; fi
}

case $mode in
  set | check)
    realm="" policy=""
    for a in "$@"; do
      if [[ $a == realm=* ]]; then realm=${a#realm=}; fi
      if [[ $a == policy=* ]]; then policy=${a#policy=}; fi
    done
    [[ -n $realm ]] || die "no realm in the settings"
    [[ -n $policy ]] || die "no password policy in the settings"
    policy=${policy//,/ and }
    # What each group of the realm file may hold of realm-management, the
    # client whose roles administer the realm.
    wanted_admin() { # group -> sorted, comma-separated role names
      local g=$1 a kv role
      for a in "${all[@]}"; do
        if [[ $a == grant:$g=realm-management/* ]]; then
          kv=${a#grant:}
          role=${kv#*=}
          printf "%s\n" "${role#*/}"
        fi
      done | joined
    }
    held_admin() { # group -> sorted, comma-separated role names
      kc get-roles -r "$realm" --gname "$1" --cclientid realm-management --fields name --format csv --noquotes | joined
    }
    all=("$@")
    if [[ $mode == set ]]; then
      kc update realms/master -s "attributes.frontendUrl=$KC_HOSTNAME_ADMIN" >/dev/null
      # The update changes the master issuer, so the token above is no longer
      # accepted: sign in again before going on.
      login
      sets=()
      for a in "$@"; do
        if [[ $a == set:* ]]; then sets+=(-s "${a#set:}"); fi
      done
      kc update realms/master "${sets[@]}" >/dev/null
      kc update "realms/$realm" "${sets[@]}" -s "passwordPolicy=$policy" >/dev/null
      for a in "$@"; do
        case $a in
          action:*)
            kv=${a#action:}
            kc update "authentication/required-actions/${kv%%=*}" -r "$realm" -s "defaultAction=${kv#*=}" >/dev/null
            ;;
          grant:*)
            kv=${a#grant:}
            role=${kv#*=}
            kc add-roles -r "$realm" --gname "${kv%%=*}" --cclientid "${role%%/*}" --rolename "${role#*/}" >/dev/null
            ;;
        esac
      done
      for a in "$@"; do
        if [[ $a != group:* ]]; then continue; fi
        want=",$(wanted_admin "${a#group:}"),"
        while IFS= read -r name; do
          if [[ -n $name && $want != *",$name,"* ]]; then
            kc remove-roles -r "$realm" --gname "${a#group:}" --cclientid realm-management --rolename "$name" >/dev/null
          fi
        done <<<"$(held_admin "${a#group:}" | tr , "\n")"
      done
    fi
    got=$(kc get realms/master --fields "attributes(frontendUrl)" |
      sed -n "s/.*\"frontendUrl\" *: *\"\([^\"]*\)\".*/\1/p")
    report "master frontendUrl" "$KC_HOSTNAME_ADMIN" "$got"
    report "$realm passwordPolicy" "$policy" "$(rows "realms/$realm" --fields passwordPolicy)"
    for a in "$@"; do
      case $a in
        group:*)
          report "$realm group ${a#group:} realm-management roles" "$(wanted_admin "${a#group:}")" "$(held_admin "${a#group:}")"
          ;;
        set:*)
          kv=${a#set:}
          report "master ${kv%%=*}" "${kv#*=}" "$(rows realms/master --fields "${kv%%=*}")"
          report "$realm ${kv%%=*}" "${kv#*=}" "$(rows "realms/$realm" --fields "${kv%%=*}")"
          ;;
        action:*)
          kv=${a#action:}
          report "$realm ${kv%%=*} defaultAction" "${kv#*=}" \
            "$(rows "authentication/required-actions/${kv%%=*}" -r "$realm" --fields defaultAction)"
          ;;
        grant:*)
          kv=${a#grant:}
          role=${kv#*=}
          found=no
          while IFS= read -r name; do
            if [[ $name == "${role#*/}" ]]; then found=yes; fi
          done <<<"$(kc get-roles -r "$realm" --gname "${kv%%=*}" --cclientid "${role%%/*}" --fields name --format csv --noquotes)"
          report "$realm group ${kv%%=*} role $role" yes "$found"
          ;;
      esac
    done
    ;;

  user | usercheck)
    realm=$1 user=$2 group=$3 password=""
    if [[ -n ${4:-} ]]; then IFS= read -r password; fi
    uid=$(rows users -r "$realm" -q "username=$user" -q exact=true --fields id)
    if [[ -z $uid ]]; then
      [[ $mode == user ]] || die "user $user does not exist in $realm"
      [[ -n $password ]] || die "user $user does not exist in $realm: PASSWORD_FILE is required to create it"
      # A complete profile, so the first login is not sent to a profile form.
      # The address is synthetic, under the study domain.
      domain=${KC_HOSTNAME#*://}
      domain=${domain%%/*}
      domain=${domain#sso.}
      kc create users -r "$realm" -s "username=$user" -s enabled=true -s "email=$user@$domain" \
        -s emailVerified=true -s "firstName=$user" -s lastName=shared >/dev/null 2>&1 ||
        die "cannot create user $user"
      uid=$(rows users -r "$realm" -q "username=$user" -q exact=true --fields id)
    fi
    login_ok=unchanged
    if [[ $mode == user ]]; then
      gid=""
      while IFS=, read -r id name; do
        if [[ $name == "$group" ]]; then gid=$id; fi
      done <<<"$(rows groups -r "$realm" --fields id,name)"
      [[ -n $gid ]] || die "group $group does not exist in $realm"
      while IFS=, read -r id name; do
        if [[ -n $id && $name != "$group" ]]; then
          kc delete "users/$uid/groups/$id" -r "$realm" >/dev/null
        fi
      done <<<"$(rows "users/$uid/groups" -r "$realm" --fields id,name)"
      kc update "users/$uid/groups/$gid" -r "$realm" -n \
        -s "realm=$realm" -s "userId=$uid" -s "groupId=$gid" >/dev/null
      kc update "users/$uid" -r "$realm" -s "requiredActions=[]" >/dev/null
      while IFS= read -r name; do
        if [[ -n $name ]]; then
          kc remove-roles -r "$realm" --uusername "$user" --cclientid realm-management --rolename "$name" >/dev/null
        fi
      done <<<"$(kc get-roles -r "$realm" --uusername "$user" --cclientid realm-management --fields name --format csv --noquotes)"
      while IFS=, read -r id type; do
        if [[ $type == otp ]]; then
          kc delete "users/$uid/credentials/$id" -r "$realm" >/dev/null
        fi
      done <<<"$(rows "users/$uid/credentials" -r "$realm" --fields id,type)"
      if [[ -n $password ]]; then
        printf "{\"type\":\"password\",\"temporary\":false,\"value\":\"%s\"}" "$password" |
          kc update "users/$uid/reset-password" -r "$realm" -n -f - >/dev/null
        # A direct grant fails on a pending required action or a configured
        # second factor, so its success shows a password-only login.
        probe=$(mktemp /tmp/kcadm.XXXXXX)
        login_ok=no
        if KC_CLI_PASSWORD=$password "$kcadm" config credentials --server "$server" \
          --realm "$realm" --user "$user" --config "$probe" >/dev/null 2>&1; then
          login_ok=yes
        fi
        rm -f "$probe"
      fi
    fi
    groups="" types=""
    while IFS= read -r name; do groups="$groups${groups:+,}$name"; done \
      <<<"$(rows "users/$uid/groups" -r "$realm" --fields name)"
    while IFS= read -r type; do types="$types${types:+,}$type"; done \
      <<<"$(rows "users/$uid/credentials" -r "$realm" --fields type)"
    pending=$(kc get "users/$uid" -r "$realm" --fields requiredActions | tr -d " \n\r")
    pending=${pending#*:}
    pending=${pending%\}}
    direct=$(kc get-roles -r "$realm" --uusername "$user" --cclientid realm-management --fields name --format csv --noquotes | joined)
    report "$realm user $user groups" "$group" "$groups"
    report "$realm user $user direct realm-management roles" "" "$direct"
    report "$realm user $user requiredActions" "[]" "$pending"
    report "$realm user $user credentials" password "$types"
    if [[ $login_ok != unchanged ]]; then
      report "$realm user $user password-only login" yes "$login_ok"
    fi
    ;;

  *) die "unknown mode $mode" ;;
esac
exit "$fail"
'
# MSYS_NO_PATHCONV keeps Git Bash from rewriting the paths of the remote script.
rc=0
out=$(printf '%s\n' "$password" |
  MSYS_NO_PATHCONV=1 kubectl -n wslab-platform exec -i deploy/platform-keycloak -c keycloak -- \
    bash -c "$remote" bash "$mode" "${remote_args[@]}") || rc=$?
while IFS= read -r line; do
  [[ -n $line ]] && wslab_log "${line%$'\r'}"
done <<<"$out"
[[ $rc -eq 0 ]] || wslab_die "the platform identity state differs from what was asked (lines above)"
