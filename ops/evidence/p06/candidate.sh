# shellcheck shell=bash
# WSLAB-P06 scenario: build once, rehearse staging, promote the same
# artifacts into main, inside the disposable Git fixture (fixture-main,
# key github:0). FIXTURE MACHINERY EVIDENCE ONLY: the fixture's main is not
# WSLAB main, and nothing here is attributed to github:1485075807.
# Sourced by ops/evidence/p06-evidence.sh after lib.sh; runs before the
# lifecycle scenario, which then checks that main survives preview close,
# expiry and refused cleanup.

# cd_main_sentinel: main's persistent synthetic state (ownership row,
# seeded contacts, realm and volume identities), which promotion keeps.
cd_main_sentinel() {
  fx env ENV=main bash ops/wslab.sh compose exec -T postgres psql -U postgres -X -At -d wslab_app -c \
    "select (select environment_id || ' ' || repository_key || ' ' || created_at from wslab_foundation.environment_ownership) || ' contacts=' ||
      (select count(*) || ':' || md5(string_agg(contact_id::text || display_name, ',' order by contact_id)) from wslab_customer_service.contacts)" || return 1
  fx env ENV=main bash ops/wslab.sh compose exec -T postgres psql -U postgres -X -At -d wslab_identity -c \
    "select 'realm ' || id from realm where name = 'wslab-main'" || return 1
  docker volume ls --filter "label=com.docker.compose.project=wslab-$FX_SCOPE--main" --format '{{.Name}}' |
    while read -r v; do echo "volume $v $(docker volume inspect -f '{{.CreatedAt}}' "$v")"; done | sort
}

# cd_running_images <env>: image IDs of a fixture runtime's application containers.
cd_running_images() {
  docker ps --filter "label=com.docker.compose.project=wslab-$FX_SCOPE--$1" --format '{{.Label "com.docker.compose.service"}} {{.ID}}' |
    while read -r svc id; do
      case "$svc" in api|web|entry|worker|dispatcher) echo "$svc $(docker inspect -f '{{.Image}}' "$id")" ;; esac
    done | sort
}

# cd_version <env> <file>: /version through the selected entry.
cd_version() {
  fx env ENV="$1" bash ops/wslab.sh access >/dev/null 2>&1 &&
    curl -sS --fail --cacert "$ROOT/artifacts/private/ca/rootCA.pem" https://localhost:8443/version >"$2"
}

# cd_stage <label> <release> <revision>: staging from the existing
# candidate, smoke as its acceptance (retained), then disposal.
cd_stage() {
  local lbl="$1" rel="$2" rev="$3" d="$OUT/$SCENARIO" stg="stg-${3:0:12}" rc passed
  event "$d/events/$lbl-candidate.json" "$FXKEY" "fx-$lbl-candidate" candidate refs/heads/main "$rev" "$rel"
  step "$lbl-staging-create" fx env EVENT="$d/events/$lbl-candidate.json" bash ops/wslab.sh env-reconcile || return 1
  step "$lbl-staging-access" fx env ENV="$stg" bash ops/wslab.sh access || return 1
  step "$lbl-staging-smoke" fx env ENV="$stg" bash ops/wslab.sh smoke; rc=$?
  passed="$(grep -c -- '^--- PASS' "$d/$lbl-staging-smoke.log")"
  ((rc == 0 && passed > 0)) && ! grep -q -- '^--- \(FAIL\|SKIP\)' "$d/$lbl-staging-smoke.log" || return 1
  cd_running_images "$stg" >"$d/$lbl-staging-images.txt"
  step "$lbl-accept" fx_ctl candidate accept -release "$rel" -staging "$stg" -incarnation "$(fx_state "$stg" .incarnation)" \
    -result passed -checks "$passed" -evidence "$d/$lbl-staging-smoke.log" || return 1
  event "$d/events/$lbl-dispose.json" "$FXKEY" "fx-$lbl-dispose" dispose refs/heads/main "$rev" "$rel" \
    "$(fx_state "$stg" .generation)" "$(fx_state "$stg" .incarnation)"
  step "$lbl-staging-dispose" fx env EVENT="$d/events/$lbl-dispose.json" bash ops/wslab.sh env-reconcile || return 1
  fx_state "$stg" . >"$d/$lbl-staging-state.json"
}

# cd_candidate_json <release> <file>
cd_candidate_json() { cp "$FX/artifacts/private/candidates/$1/candidate.json" "$2"; }

scenario_candidate() {
  SCENARIO=candidate; local d="$OUT/$SCENARIO"; mkdir -p "$d/events"
  local m0 m1 r0 r1 prev_access cdir="$FX/artifacts/private/candidates"
  prev_access="$(access_now)"

  # 1. Build once from a clean fixture-main revision; candidate inventory.
  git -C "$FX" switch -q main
  m0="$(git -C "$FX" rev-parse HEAD)" && r0="$(fx_build)" || return 1
  step r0-candidate fx_ctl candidate create -release "$r0" || return 1
  cd_candidate_json "$r0" "$d/r0-candidate.json"
  step r0-candidate-recreate-refused fx_ctl candidate create -release "$r0"
  check P06-CD-01 "candidate inventory: clean main source, 5 components (dispatcher = worker image), OCI digests verified against the bound images; never recreated" candidate/r0-candidate.json \
    bash -c 'jq -e ".publishable == false and .source.state == \"clean\" and (.components | length) == 5 and
      ([.components[] | select(.ociManifestDigest != .dockerImageId and .configDigest != .ociManifestDigest)] | length) == 5 and
      ([.components[] | select(.name == \"dispatcher\" or .name == \"worker\") | .dockerImageId] | unique | length) == 1" "$1" >/dev/null &&
      grep -q "never rebuilt or replaced" "$2"' _ "$d/r0-candidate.json" "$d/r0-candidate-recreate-refused.log"

  # 2. The local inventory as a descriptor is never publication-ready.
  jq -r '"schemaVersion: wslab.release/v1alpha1\nstatus: candidate\nreleaseId: \(.releaseId)\nsource:\n  repositoryKey: \(.source.repositoryKey)\n  ref: refs/heads/main\n  revision: \(.source.revision)\n  state: clean\n  contentDigest: \(.source.contentDigest)\ncomponents:\n" +
    ([.components[] | "  - {name: \(.name), implementation: implemented, image: \(.tag | split(":")[0]), digest: \"\(.ociManifestDigest)\"}"] | join("\n")) +
    "\nversions:\n  contract: \(.versions.contract)\n  schema: \"\(.versions.schema)\"\n  workflow: not_applicable\n  agent: not_applicable\npromotion:\n  path: [main-revision, immutable-candidate, ephemeral-staging, main-production]\n  evidence: artifacts/evidence/v0.1.0/\n"' \
    "$d/r0-candidate.json" >"$d/r0-local-descriptor.yaml"
  step publication-ready-refused env RELEASE_VERSION=v0.1.0-rc.1 RELEASE_DESCRIPTOR="$d/r0-local-descriptor.yaml" PUBLICATION_READY=1 \
    bash "$ROOT/ops/wslab.sh" check-release
  check P06-CD-02 "PUBLICATION_READY=1 rejects the local candidate descriptor" candidate/publication-ready-refused.log \
    grep -q 'not publication-ready: local-only' "$d/publication-ready-refused.log"

  # 3. Staging rehearsal, acceptance retained outside the runtime, disposal.
  cd_stage r0 "$r0" "$m0" || return 1
  cp "$cdir/$r0/acceptance.json" "$d/r0-acceptance.json"
  step r0-verify-after-dispose fx_ctl candidate verify -release "$r0"
  check P06-CD-03 "staging ran the candidate images, passed acceptance (retained), was disposed; the candidate stays readable" candidate/r0-acceptance.json \
    bash -c 'jq -e ".result == \"passed\" and .checks > 0" "$1" >/dev/null && [[ "$(jq -r .phase "$2")" == deleted ]] &&
      jq -e ".tombstones[-1].retained.files | length > 0" "$2" >/dev/null &&
      while read -r svc img; do jq -e --arg s "$svc" --arg i "$img" "any(.components[]; .name == \$s and .dockerImageId == \$i)" "$3" >/dev/null || exit 1; done <"$4" &&
      [[ -s "$4" ]]' _ "$d/r0-acceptance.json" "$d/r0-staging-state.json" "$d/r0-candidate.json" "$d/r0-staging-images.txt"

  # 4. First promotion creates main.
  event "$d/events/r0-promote.json" "$FXKEY" fx-r0-promote promote refs/heads/main "$m0" "$r0"
  step r0-promote fx env EVENT="$d/events/r0-promote.json" bash ops/wslab.sh env-reconcile || return 1
  cd_main_sentinel >"$d/main-sentinel-r0.txt"

  # 5. Second main revision: build once; promotion negatives; staging;
  #    promotion of the same artifacts while main's data survives.
  m1="$(fx_commit main main m1)" && r1="$(fx_build)" || return 1
  echo "r0 $m0 $r0" >"$d/releases.txt"; echo "r1 $m1 $r1" >>"$d/releases.txt"
  step r1-candidate fx_ctl candidate create -release "$r1" || return 1
  cd_candidate_json "$r1" "$d/r1-candidate.json"
  event "$d/events/r1-promote.json" "$FXKEY" fx-r1-promote promote refs/heads/main "$m1" "$r1" 1 1
  expect_rc 4 promote-without-acceptance fx env EVENT="$d/events/r1-promote.json" bash ops/wslab.sh env-reconcile
  event "$d/events/r1-promote-wrong-source.json" "$FXKEY" fx-r1-promote-wrong promote refs/heads/main "$m0" "$r1" 1 1
  expect_rc 4 promote-mismatched-source fx env EVENT="$d/events/r1-promote-wrong-source.json" bash ops/wslab.sh env-reconcile
  cd_stage r1 "$r1" "$m1" || return 1
  # Tampered and missing artifact bytes (a layer of the api layout).
  local layer; layer="$(find "$cdir/$r1/oci/api/blobs/sha256" -type f -size +100k | head -1)"
  cp -p "$layer" "$OUT/.layer-backup"
  chmod u+w "$layer" && printf 'X' | dd of="$layer" bs=1 seek=4096 conv=notrunc 2>/dev/null
  expect_rc 4 promote-tampered-artifact fx env EVENT="$d/events/r1-promote.json" bash ops/wslab.sh env-reconcile
  mv "$layer" "$OUT/.layer-tampered"
  expect_rc 4 promote-missing-artifact fx env EVENT="$d/events/r1-promote.json" bash ops/wslab.sh env-reconcile
  cp -p "$OUT/.layer-backup" "$layer" && rm -f "$OUT/.layer-backup" "$OUT/.layer-tampered"
  check P06-CD-04 "promotion refused without acceptance, for a mismatched source, a tampered and a missing artifact" candidate/promote-tampered-artifact.log \
    bash -c 'grep -q "no retained staging acceptance" "$1" && grep -q "not the event" "$2" && grep -q "does not match" "$3" && grep -q "missing" "$4"' _ \
    "$d/promote-without-acceptance.log" "$d/promote-mismatched-source.log" "$d/promote-tampered-artifact.log" "$d/promote-missing-artifact.log"

  step r1-promote fx env EVENT="$d/events/r1-promote.json" bash ops/wslab.sh env-reconcile || return 1
  cd_main_sentinel >"$d/main-sentinel-r1.txt"
  cd_running_images main >"$d/main-images-r1.txt"
  cd_version main "$d/main-version-r1.json"
  fx_state main . >"$d/main-state-r1.json"
  check P06-CD-05 "main runs exactly the staged candidate artifacts (no rebuild) at generation 2; its data and storage survive" candidate/main-version-r1.json \
    bash -c '[[ "$(jq -r .releaseId "$1")" == "$2" && "$(jq -r .generation "$3")" == 2 ]] && diff "$4" "$5" && diff "$6" "$7" && [[ -s "$6" ]]' _ \
    "$d/main-version-r1.json" "$r1" "$d/main-state-r1.json" "$d/r1-staging-images.txt" "$d/main-images-r1.txt" \
    "$d/main-sentinel-r0.txt" "$d/main-sentinel-r1.txt"

  # 6. Rollback eligibility is held, then revoked; offline checks of a
  #    failed acceptance and a schema downgrade on copies.
  step r0-rollback-eligible fx_ctl candidate eligible -release "$r0" -main-schema "$(jq -r .versions.schema "$d/r1-candidate.json")"
  step r0-revoke fx_ctl candidate revoke -release "$r0" -reason "p06 revocation drill"
  event "$d/events/r0-rollback.json" "$FXKEY" fx-r0-rollback promote refs/heads/main "$m0" "$r0" 2 1
  expect_rc 4 rollback-revoked fx env EVENT="$d/events/r0-rollback.json" bash ops/wslab.sh env-reconcile
  local cp="$FX/artifacts/private/candidate-copies"; mkdir -p "$cp"
  cp -r "$cdir/$r1" "$cp/failed" && chmod -R u+w "$cp/failed" && jq '.result = "failed"' "$cdir/$r1/acceptance.json" >"$cp/failed/acceptance.json"
  cp -r "$cdir/$r1" "$cp/downgrade" && chmod -R u+w "$cp/downgrade" &&
    jq '.versions.schema = "7"' "$cdir/$r1/candidate.json" >"$cp/downgrade/candidate.json" &&
    jq '.versions.schema = "7"' "$cdir/$r1/acceptance.json" >"$cp/downgrade/acceptance.json"
  expect_rc 4 eligible-failed-acceptance fx_ctl candidate eligible -release "$r1" -dir "$cp/failed"
  expect_rc 4 eligible-schema-downgrade fx_ctl candidate eligible -release "$r1" -dir "$cp/downgrade" -main-schema 8
  fx_state main . >"$d/main-state-after-negatives.json"
  check P06-CD-06 "rollback candidate held, then revoked and refused; failed acceptance and schema downgrade ineligible; main unchanged" candidate/rollback-revoked.log \
    bash -c 'grep -q "eligible for promotion" "$1" && grep -q "revoked" "$2" && grep -q "is \"failed\"" "$3" && grep -q "no downgrade" "$4" &&
      [[ "$(jq -r .generation "$5")" == 2 && "$(jq -r .release "$5")" == "$6" ]]' _ \
    "$d/r0-rollback-eligible.log" "$d/rollback-revoked.log" "$d/eligible-failed-acceptance.log" "$d/eligible-schema-downgrade.log" \
    "$d/main-state-after-negatives.json" "$r1"
  access_restore "$prev_access"
}

# main_protection: run after the lifecycle scenario in the same fixture:
# main's release, data, health and a fresh authenticated-path probe survive
# preview close/expiry, refused cleanup and staging disposal.
scenario_main_protection() {
  SCENARIO=main-protection; local d="$OUT/$SCENARIO" c="$OUT/candidate"; mkdir -p "$d"
  local prev_access; prev_access="$(access_now)"
  cd_main_sentinel >"$d/main-sentinel-after.txt"
  cd_version main "$d/main-version-after.json"
  step main-smoke fx env ENV=main bash ops/wslab.sh smoke
  fx_state main . >"$d/main-state-after.json"
  check P06-CD-07 "fixture main keeps release, data and health after preview close/expiry, refused cleanup and staging disposal" main-protection/main-sentinel-after.txt \
    bash -c 'diff "$1" "$2" && [[ "$(jq -r .releaseId "$3")" == "$(jq -r .releaseId "$4")" && "$(jq -r .phase "$5")" == active ]] &&
      grep -q "^ok" "$6" && ! grep -q -- "^--- \(FAIL\|SKIP\)" "$6"' _ \
    "$c/main-sentinel-r1.txt" "$d/main-sentinel-after.txt" "$c/main-version-r1.json" "$d/main-version-after.json" "$d/main-state-after.json" "$d/main-smoke.log"
  access_restore "$prev_access"
}
