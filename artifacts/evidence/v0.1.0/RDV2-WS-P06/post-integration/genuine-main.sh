#!/usr/bin/env bash
# RDV2-WS-P06 post-integration genuine-main observations (P06 prompt 7.1
# step 4). Runs in the real checkout on branch main after the authorized
# fast-forward. Builds the main-derived local candidate once, rehearses
# ephemeral staging, promotes the same artifacts into the genuine local
# main and checks main's protection while a real preview closes. Nothing is
# published; nothing uses the fixture key. Evidence goes to $E.
set -uo pipefail
ROOT=/home/user/rdv2-lab
E="$ROOT/artifacts/evidence/v0.1.0/RDV2-WS-P06/post-integration"
KEY=github:1485075807
B=pv-feat-rdv2-ws-p06-peer-preview-787f6682dc
cd "$ROOT" || exit 1
export PATH=/opt/node24/bin:/usr/local/go/bin:$HOME/go/bin:$PATH RDV2_BUILD_EXTRA_CA=$HOME/.ccr/ca-bundle.crt RDV2_MAX_RUNTIMES=4
mkdir -p "$E/events"
: >"$E/checks.tsv"
utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }
step() {
  local name="$1"; shift
  { echo "### $(utc) \$ $*"; "$@"; echo "### exit=$?"; } >"$E/$name.log" 2>&1
  local rc; rc="$(sed -n 's/^### exit=//p' "$E/$name.log" | tail -1)"
  printf '  %-40s exit=%s\n' "$name" "$rc"
  return "$rc"
}
expect_rc() { local want="$1" name="$2" rc; shift 2; step "$name" "$@"; rc=$?; echo "expected exit $want, observed $rc" >>"$E/$name.log"; [[ "$rc" == "$want" ]]; }
check() {
  local id="$1" desc="$2" ev="$3"; shift 3
  if "$@" >>"$E/checks.log" 2>&1; then r=pass; else r=FAIL; fi
  printf '%s\t%s\t%s\n' "$id" "$r" "$ev" >>"$E/checks.tsv"
  printf '  [%s] %-10s %s\n' "$r" "$id" "$desc"
}
event() {
  local file="$1" id="$2" type="$3" ref="$4" rev="${5:-}" rel="${6:-}" gen="${7:-0}" inc="${8:-0}"
  jq -n --arg id "$id" --arg t "$type" --arg key "$KEY" --arg ref "$ref" --arg rev "$rev" --arg rel "$rel" \
    --argjson g "$gen" --argjson i "$inc" --arg at "$(utc)" \
    '{schema:"rdv2.lifecycle-event/v1", eventId:$id, type:$t, repositoryKey:$key, ref:$ref, occurredAt:$at}
     + (if $rev != "" then {revision:$rev} else {} end) + (if $rel != "" then {release:$rel} else {} end)
     + (if $g > 0 then {expectedGeneration:$g} else {} end) + (if $i > 0 then {incarnation:$i} else {} end)' >"$file"
}
ctl() { artifacts/private/bin/rdv2ctl "$@"; }
state() { jq -r "$2" "artifacts/private/lifecycle/envs/$1.json"; }
# dump <id>: the ledger state for evidence, without the owner token.
dump() { jq 'del(.ownerToken)' "artifacts/private/lifecycle/envs/$1.json"; }
images() {
  docker ps --filter "label=com.docker.compose.project=rdv2-$1" --format '{{.Label "com.docker.compose.service"}} {{.ID}}' |
    while read -r svc id; do case "$svc" in api|web|entry|worker|dispatcher) echo "$svc $(docker inspect -f '{{.Image}}' "$id")" ;; esac; done | sort
}
version() { env ENV="$1" make access >/dev/null 2>&1 && curl -sS --fail --cacert artifacts/private/ca/rootCA.pem https://localhost:8443/version >"$2"; }
main_sentinel() {
  env ENV=main bash ops/rdv2.sh compose exec -T postgres psql -U postgres -X -At -d rdv2_app -c \
    "select (select environment_id || ' ' || repository_key || ' ' || created_at from rdv2_foundation.environment_ownership) || ' contacts=' ||
      (select count(*) || ':' || md5(string_agg(contact_id::text || display_name, ',' order by contact_id)) from rdv2_customer_service.contacts)" || return 1
  env ENV=main bash ops/rdv2.sh compose exec -T postgres psql -U postgres -X -At -d rdv2_identity -c \
    "select 'realm ' || id from realm where name = 'rdv2-main'" || return 1
  docker volume ls --filter "label=com.docker.compose.project=rdv2-main" --format '{{.Name}}' |
    while read -r v; do echo "volume $v $(docker volume inspect -f '{{.CreatedAt}}' "$v")"; done | sort
}

echo "== post-integration genuine-main observations ($(utc))"
REV="$(git rev-parse HEAD)"
{
  echo "started $(utc)"
  echo "checkout $ROOT branch $(git branch --show-current) head $REV"
  echo "origin/main $(git rev-parse origin/main)"
  echo "status: $(git status --porcelain --untracked-files=no | wc -l) tracked changes"
  echo "running before: $(docker ps --format '{{.Label "com.docker.compose.project"}}' | sort -u | grep -v '^$' | tr '\n' ' ')"
  echo "access before: $(docker inspect -f '{{index .Config.Labels "dev.rdv2.access.target"}}' rdv2-access 2>/dev/null)"
  echo "disk free $(df -BM --output=avail / | tail -1); RDV2_MAX_RUNTIMES=$RDV2_MAX_RUNTIMES"
} >"$E/run.txt"
[[ "$(git branch --show-current)" == main && "$REV" == "$(git rev-parse origin/main)" && -z "$(git status --porcelain --untracked-files=no)" ]] ||
  { echo "not a clean checkout of main at origin/main"; exit 1; }
step rdv2ctl go build -o artifacts/private/bin/rdv2ctl ./ops/rdv2ctl || exit 1

# 1. Build once from the genuine main; candidate inventory.
step build make build || exit 1
cp artifacts/private/build/build.env "$E/build.env"
R="$(sed -n 's/^RDV2_RELEASE_ID=//p' "$E/build.env")"
echo "release $R" >>"$E/run.txt"
step candidate-create ctl candidate create -release "$R" || exit 1
cp "artifacts/private/candidates/$R/candidate.json" "$E/candidate.json"
expect_rc 4 candidate-recreate-refused ctl candidate create -release "$R"
check P06-PI-01 "genuine main candidate: clean refs/heads/main build of $REV for $KEY, 5 components (dispatcher = worker image), OCI digests distinct from Docker IDs, publishable false, never recreated" candidate.json \
  bash -c 'jq -e --arg k "$3" --arg r "$4" ".publishable == false and .source.repositoryKey == \$k and .source.ref == \"refs/heads/main\" and .source.revision == \$r and .source.state == \"clean\" and (.components | length) == 5 and
    ([.components[] | select(.ociManifestDigest != .dockerImageId and .configDigest != .ociManifestDigest)] | length) == 5 and
    ([.components[] | select(.name == \"dispatcher\" or .name == \"worker\") | .dockerImageId] | unique | length) == 1" "$1" >/dev/null &&
    grep -q "never rebuilt or replaced" "$2" && grep -q "^RDV2_SOURCE_REF=refs/heads/main$" "$5" && grep -q "^RDV2_SOURCE_STATE=clean$" "$5"' _ \
  "$E/candidate.json" "$E/candidate-recreate-refused.log" "$KEY" "$REV" "$E/build.env"

jq -r '"schemaVersion: rdv2.release/v1alpha1\nstatus: candidate\nreleaseId: \(.releaseId)\nsource:\n  repositoryKey: \(.source.repositoryKey)\n  ref: refs/heads/main\n  revision: \(.source.revision)\n  state: clean\n  contentDigest: \(.source.contentDigest)\ncomponents:\n" +
  ([.components[] | "  - {name: \(.name), implementation: implemented, image: \(.tag | split(":")[0]), digest: \"\(.ociManifestDigest)\"}"] | join("\n")) +
  "\nversions:\n  contract: \(.versions.contract)\n  schema: \"\(.versions.schema)\"\n  workflow: not_applicable\n  agent: not_applicable\npromotion:\n  path: [main-revision, immutable-candidate, ephemeral-staging, main-production]\n  evidence: artifacts/evidence/v0.1.0/\n"' \
  "$E/candidate.json" >"$E/local-descriptor.yaml"
step publication-ready-refused env RELEASE_VERSION=v0.1.0-rc.1 RELEASE_DESCRIPTOR="$E/local-descriptor.yaml" PUBLICATION_READY=1 bash ops/rdv2.sh check-release
check P06-PI-02 "PUBLICATION_READY=1 rejects the genuine local candidate descriptor (local-only images)" publication-ready-refused.log \
  grep -q 'not publication-ready: local-only' "$E/publication-ready-refused.log"

# 2. Promotion negatives before any acceptance: nothing is created.
event "$E/events/promote.json" gm-promote promote refs/heads/main "$REV" "$R"
expect_rc 4 promote-without-acceptance env EVENT="$E/events/promote.json" bash ops/rdv2.sh env-reconcile
event "$E/events/promote-wrong-source.json" gm-promote-wrong-source promote refs/heads/main 07b0c4a463663b00103feab64f0ce59ec910e685 "$R"
expect_rc 4 promote-mismatched-source env EVENT="$E/events/promote-wrong-source.json" bash ops/rdv2.sh env-reconcile

# 3. Ephemeral staging from the candidate, smoke as its acceptance, disposal.
STG="stg-${REV:0:12}"
event "$E/events/candidate.json" gm-candidate candidate refs/heads/main "$REV" "$R"
step staging-create env EVENT="$E/events/candidate.json" bash ops/rdv2.sh env-reconcile || exit 1
step staging-access env ENV="$STG" make access || exit 1
step staging-smoke env ENV="$STG" bash ops/rdv2.sh smoke; rc=$?
passed="$(grep -c -- '^--- PASS' "$E/staging-smoke.log")"
((rc == 0 && passed > 0)) && ! grep -q -- '^--- \(FAIL\|SKIP\)' "$E/staging-smoke.log" || { echo "staging smoke failed"; exit 1; }
images "$STG" >"$E/staging-images.txt"
dump "$STG" >"$E/staging-state-active.json"
step accept ctl candidate accept -release "$R" -staging "$STG" -incarnation "$(state "$STG" .incarnation)" \
  -result passed -checks "$passed" -evidence "$E/staging-smoke.log" || exit 1
cp "artifacts/private/candidates/$R/acceptance.json" "$E/acceptance.json"
event "$E/events/dispose.json" gm-dispose dispose refs/heads/main "$REV" "$R" "$(state "$STG" .generation)" "$(state "$STG" .incarnation)"
step staging-dispose env EVENT="$E/events/dispose.json" bash ops/rdv2.sh env-reconcile || exit 1
dump "$STG" >"$E/staging-state.json"
step verify-after-dispose ctl candidate verify -release "$R"
check P06-PI-03 "staging $STG ran the candidate images, passed acceptance (retained), was disposed with retained evidence; the candidate stays verifiable" acceptance.json \
  bash -c 'jq -e ".result == \"passed\" and .checks > 0" "$1" >/dev/null && [[ "$(jq -r .phase "$2")" == deleted ]] &&
    jq -e ".tombstones[-1].retained.files | length > 0" "$2" >/dev/null && [[ -s "$4" ]] &&
    while read -r svc img; do jq -e --arg s "$svc" --arg i "$img" "any(.components[]; .name == \$s and .dockerImageId == \$i)" "$3" >/dev/null || exit 1; done <"$4" &&
    grep -q "^### exit=0" "$5"' _ "$E/acceptance.json" "$E/staging-state.json" "$E/candidate.json" "$E/staging-images.txt" "$E/verify-after-dispose.log"

# 4. Changed and missing bytes are detected before main exists; the blob is restored.
layer="$(find "artifacts/private/candidates/$R/oci/api/blobs/sha256" -type f -size +100k | head -1)"
bk="$(mktemp -p "$ROOT/artifacts/private")"
cp -p "$layer" "$bk"
chmod u+w "$layer" && printf 'X' | dd of="$layer" bs=1 seek=4096 conv=notrunc 2>/dev/null
expect_rc 4 promote-tampered-artifact env EVENT="$E/events/promote.json" bash ops/rdv2.sh env-reconcile
mv "$layer" "$bk.tampered"
expect_rc 4 promote-missing-artifact env EVENT="$E/events/promote.json" bash ops/rdv2.sh env-reconcile
cp -p "$bk" "$layer" && rm -f "$bk" "$bk.tampered"
step verify-restored ctl candidate verify -release "$R"
[[ -e artifacts/private/lifecycle/envs/main.json ]] && echo "main exists before promotion" >"$E/main-before-promotion.txt" || echo "main absent before promotion" >"$E/main-before-promotion.txt"
check P06-PI-04 "promotion refused without acceptance, for a mismatched source, a changed and a missing artifact byte; nothing created; candidate verifies after restore" promote-tampered-artifact.log \
  bash -c 'grep -q "no retained staging acceptance" "$1" && grep -q "not the event" "$2" && grep -q "does not match" "$3" && grep -q "missing" "$4" &&
    grep -q "^### exit=0" "$5" && grep -q "^main absent" "$6"' _ \
  "$E/promote-without-acceptance.log" "$E/promote-mismatched-source.log" "$E/promote-tampered-artifact.log" "$E/promote-missing-artifact.log" \
  "$E/verify-restored.log" "$E/main-before-promotion.txt"

# 5. Promotion of the same artifacts creates the genuine local main.
step promote env EVENT="$E/events/promote.json" bash ops/rdv2.sh env-reconcile || exit 1
dump main >"$E/main-state.json"
images main >"$E/main-images.txt"
version main "$E/main-version.json"
main_sentinel >"$E/main-sentinel-before.txt"
check P06-PI-05 "genuine local main (kind main, target local, $KEY) runs exactly the staged candidate images at generation 1; /version reports the candidate release and source" main-version.json \
  bash -c '[[ "$(jq -r .releaseId "$1")" == "$2" && "$(jq -r .environmentKind "$1")" == main && "$(jq -r .sourceRevision "$1")" == "$3" ]] &&
    [[ "$(jq -r ".generation, .kind, .repositoryKey, .phase" "$4" | paste -sd" ")" == "1 main $5 active" ]] && [[ -s "$6" ]] && diff "$6" "$7"' _ \
  "$E/main-version.json" "$R" "$REV" "$E/main-state.json" "$KEY" "$E/staging-images.txt" "$E/main-images.txt"

# 6. Eligibility: the promoted candidate is eligible; offline negatives on copies.
step eligible ctl candidate eligible -release "$R" -main-schema "$(jq -r .versions.schema "$E/candidate.json")"
cp_dir="$(mktemp -d -p "$ROOT/artifacts/private")"
cp -r "artifacts/private/candidates/$R" "$cp_dir/failed" && chmod -R u+w "$cp_dir/failed" &&
  jq '.result = "failed"' "artifacts/private/candidates/$R/acceptance.json" >"$cp_dir/failed/acceptance.json"
cp -r "artifacts/private/candidates/$R" "$cp_dir/downgrade" && chmod -R u+w "$cp_dir/downgrade" &&
  jq '.versions.schema = "7"' "artifacts/private/candidates/$R/candidate.json" >"$cp_dir/downgrade/candidate.json" &&
  jq '.versions.schema = "7"' "artifacts/private/candidates/$R/acceptance.json" >"$cp_dir/downgrade/acceptance.json"
expect_rc 4 eligible-failed-acceptance ctl candidate eligible -release "$R" -dir "$cp_dir/failed"
expect_rc 4 eligible-schema-downgrade ctl candidate eligible -release "$R" -dir "$cp_dir/downgrade" -main-schema 8
chmod -R u+w "$cp_dir" && rm -rf "$cp_dir"
check P06-PI-06 "the promoted candidate is eligible; a failed acceptance and a schema downgrade (copies) are not" eligible.log \
  bash -c 'grep -q "eligible for promotion" "$1" && grep -q "is \"failed\"" "$2" && grep -q "no downgrade" "$3"' _ \
  "$E/eligible.log" "$E/eligible-failed-acceptance.log" "$E/eligible-schema-downgrade.log"

# 7. Main protection: refused teardown, then a real preview closes; main keeps release, data and health.
step teardown-plan-main env ENV=main make env-teardown-plan
expect_rc 4 teardown-main env ENV=main REASON="p06 refusal drill" bash ops/rdv2.sh env-teardown
event "$E/events/close-b.json" gm-close-b close refs/heads/feat/rdv2-ws-p06-peer-preview "" "" "$(state "$B" .generation)" "$(state "$B" .incarnation)"
step close-b env EVENT="$E/events/close-b.json" bash ops/rdv2.sh env-reconcile
dump "$B" >"$E/b-state-after-close.json"
docker ps -aq --filter "label=com.docker.compose.project=rdv2-$B" | wc -l >"$E/b-residual-containers.txt"
docker volume ls -q --filter "label=com.docker.compose.project=rdv2-$B" | wc -l >>"$E/b-residual-containers.txt"
main_sentinel >"$E/main-sentinel-after.txt"
version main "$E/main-version-after.json"
step main-smoke env ENV=main bash ops/rdv2.sh smoke
dump main >"$E/main-state-after.json"
check P06-PI-07 "main teardown refused before mutation; preview B closed (deleted, no residual); main keeps release, data, storage and health" main-sentinel-after.txt \
  bash -c 'grep -q "^### exit=0" "$1" && [[ "$(jq -r .phase "$2")" == deleted ]] && [[ "$(paste -sd" " "$3")" == "0 0" ]] &&
    diff "$4" "$5" && [[ -s "$4" ]] && [[ "$(jq -r .releaseId "$6")" == "$(jq -r .releaseId "$7")" && "$(jq -r ".phase, .generation" "$8" | paste -sd" ")" == "active 1" ]] &&
    grep -q "^### exit=0" "$9" && ! grep -q -- "^--- \(FAIL\|SKIP\)" "$9"' _ \
  "$E/close-b.log" "$E/b-state-after-close.json" "$E/b-residual-containers.txt" "$E/main-sentinel-before.txt" "$E/main-sentinel-after.txt" \
  "$E/main-version.json" "$E/main-version-after.json" "$E/main-state-after.json" "$E/main-smoke.log"
grep -q 'refus\|never' "$E/teardown-main.log" || echo "note: teardown-main log lacks a refusal reason" >>"$E/checks.log"

{
  echo "finished $(utc)"
  echo "running after: $(docker ps --format '{{.Label "com.docker.compose.project"}}' | sort -u | grep -v '^$' | tr '\n' ' ')"
  echo "access after: $(docker inspect -f '{{index .Config.Labels "dev.rdv2.access.target"}}' rdv2-access 2>/dev/null)"
  echo "disk free $(df -BM --output=avail / | tail -1)"
} >>"$E/run.txt"
fails="$(awk -F'\t' '$2 != "pass"' "$E/checks.tsv" | wc -l)"
total="$(wc -l <"$E/checks.tsv")"
if ((fails == 0 && total == 7)); then echo "PASS  $(utc)  $total/7" >"$E/verdict.txt"; else echo "FAIL  $(utc)  $((total - fails))/$total of 7" >"$E/verdict.txt"; fi
cat "$E/verdict.txt"
