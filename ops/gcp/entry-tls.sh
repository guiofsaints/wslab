#!/usr/bin/env bash
# Private entry TLS of a cloud environment (RDV2-WS-P08, ADR-0015 A5).
# The study's internal CA lives only on the operator device, under
# artifacts/private/gcp/internal-ca/ (ignored): its key never reaches GCP,
# Git, an image or a backup. Its certificate is public and committed as
# config/cloud/internal-ca.pem; workloads trust it for the JWKS backchannel.
# The leaf names rdv2-entry.rdv2-<id>.svc.cluster.local only, and its key
# and certificate are streamed to Secret Manager on stdin (never argv).
#   ops/gcp/entry-tls.sh init-ca        create the CA once (refuses to replace it)
#   ops/gcp/entry-tls.sh issue <env-id> add a leaf to rdv2-<id>-entry-tls-{crt,key}
# `issue` refuses when the secret already holds an enabled version, unless
# ROTATE=1 is set; the secret containers must exist (IaC for main, the
# lifecycle engine for previews and staging).
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "$0")/lib.sh"
rdv2_load_lock
rdv2_guard_target

ca_dir=$RDV2_PRIVATE/internal-ca
ca_pub=$RDV2_ROOT/config/cloud/internal-ca.pem
cmd=${1:-}

case $cmd in
  init-ca)
    [[ ! -e $ca_dir/ca-key.pem ]] || rdv2_die "the internal CA already exists in $ca_dir; never replaced"
    mkdir -p "$ca_dir"
    chmod 700 "$ca_dir"
    umask 077
    openssl ecparam -name prime256v1 -genkey -noout -out "$ca_dir/ca-key.pem"
    openssl req -x509 -new -key "$ca_dir/ca-key.pem" -sha256 -days 825 \
      -subj "/O=RDV2 study/CN=RDV2 study internal CA ($RDV2_PROJECT_ID)" \
      -addext "basicConstraints=critical,CA:TRUE,pathlen:0" \
      -addext "keyUsage=critical,keyCertSign,cRLSign" -out "$ca_dir/ca.pem"
    cp "$ca_dir/ca.pem" "$ca_pub"
    rdv2_log "internal CA created; commit its public certificate $ca_pub (the key stays in $ca_dir)"
    ;;
  issue)
    id=${2:-}
    [[ $id =~ ^(main|pv-[a-z0-9-]+|stg-[0-9a-f]{12})$ ]] || rdv2_die "usage: entry-tls.sh issue <environment id>"
    [[ -f $ca_dir/ca-key.pem ]] || rdv2_die "no internal CA in $ca_dir (run init-ca once)"
    cmp -s "$ca_dir/ca.pem" "$ca_pub" || rdv2_die "$ca_pub is not the certificate of the CA in $ca_dir"
    crt=rdv2-$id-entry-tls-crt key=rdv2-$id-entry-tls-key
    for s in "$crt" "$key"; do
      v=$(gcloud secrets versions list "$s" --project="$RDV2_PROJECT_ID" --filter=state=ENABLED --limit=1 --format='value(name)') ||
        rdv2_die "cannot list the versions of $s (does the secret exist?)"
      [[ -z $v || ${ROTATE:-} == 1 ]] || rdv2_die "$s already has an enabled version (ROTATE=1 adds a new one)"
    done
    host=rdv2-entry.rdv2-$id.svc.cluster.local
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    umask 077
    openssl ecparam -name prime256v1 -genkey -noout -out "$tmp/key.pem"
    openssl req -new -key "$tmp/key.pem" -subj "/O=RDV2 study/CN=$host" -out "$tmp/req.csr"
    printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:%s\n' "$host" >"$tmp/ext.cnf"
    openssl x509 -req -in "$tmp/req.csr" -CA "$ca_dir/ca.pem" -CAkey "$ca_dir/ca-key.pem" -CAcreateserial \
      -CAserial "$ca_dir/ca.srl" -days 90 -sha256 -extfile "$tmp/ext.cnf" -out "$tmp/crt.pem"
    openssl verify -CAfile "$ca_dir/ca.pem" -verify_hostname "$host" "$tmp/crt.pem" >/dev/null ||
      rdv2_die "the issued leaf does not verify for $host"
    gcloud secrets versions add "$crt" --project="$RDV2_PROJECT_ID" --data-file=- --format='value(name)' <"$tmp/crt.pem" >/dev/null
    gcloud secrets versions add "$key" --project="$RDV2_PROJECT_ID" --data-file=- --format='value(name)' <"$tmp/key.pem" >/dev/null
    rdv2_log "entry TLS of $id: leaf for $host (90 days) added to $crt and $key (key not shown)"
    ;;
  *) rdv2_die "usage: entry-tls.sh init-ca | issue <environment id>" ;;
esac
