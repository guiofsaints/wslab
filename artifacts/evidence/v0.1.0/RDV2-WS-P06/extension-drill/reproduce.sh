#!/usr/bin/env bash
# RDV2-WS-P06 capability-extension drill: runnable reproduction.
#
# Rebuilds the drill from a fresh clone, verifies it, and makes the real
# authenticated HTTP and MCP calls of the new contact card operation against
# https://localhost:8443. Run it step by step, or as a whole on a host that
# meets README.md "Prerequisites" (Linux: Docker Engine + Compose plugin,
# Go via the go.mod toolchain, Node 24 + Corepack, certutil, Chrome).
#
# Inputs (override with environment variables):
#   SRC    repository to clone            (default /home/user/rdv2-lab)
#   BASE   base branch / commit           (default feat/rdv2-ws-p06-local-acceptance-lifecycle, 970417289518)
#   PATCH  the drill patch in this folder (default: next to this script)
#   DIR    new isolated clone             (default /tmp/rdv2-drill-repro)
#   ENVID  environment record             (default local-dev; must not already be used by
#          another checkout on the same Docker daemon)
#   RETURN_ENV  environment to give https://localhost:8443 back to at the end (optional)
#
# Behind a TLS-intercepting proxy also export RDV2_BUILD_EXTRA_CA=/path/to/proxy-ca.pem
# (environment-specific; docs/engineering/local-foundation.md Troubleshooting).
# Never disable TLS verification. Nothing here pushes, publishes or deploys.
set -euo pipefail

SRC="${SRC:-/home/user/rdv2-lab}"
BASE="${BASE:-feat/rdv2-ws-p06-local-acceptance-lifecycle}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PATCH="${PATCH:-$HERE/0001-feat-api-add-the-contact-card-read-for-the-extension.patch}"
DIR="${DIR:-/tmp/rdv2-drill-repro}"
ENVID="${ENVID:-local-dev}"

step() { printf '\n==> %s\n' "$*"; }

step "1. Isolated clone of the verified base (no private state copied)"
git clone --no-local "$SRC" "$DIR"
cd "$DIR"
git switch "$BASE"
git rev-parse HEAD                     # drill base: 970417289518a047a9ee83cf5351b2da04ed4ea1

step "2. Documented onboarding (README.md Onboarding sequence + CONTRIBUTING.md hooks)"
corepack enable
make doctor
make hooks
make bootstrap ENV="$ENVID"
make trust                             # changes this machine's trust stores; undo: CAROOT=artifacts/private/ca go run filippo.io/mkcert@v1.4.4 -uninstall

step "3. Drill branch and the contract-first change (the commit under test)"
node ops/conventions/conventions.mjs branch feat/rdv2-ws-p06-extension-drill
git switch -c feat/rdv2-ws-p06-extension-drill
git am --keep-cr "$PATCH"              # hooks validate the message; never --no-verify
git log -1 --format='%H %s'            # the original run produced eb3e2bf1217e8232a68e2930010c8e98ee84358a
                                       # (git am records a new committer date, so the SHA can differ; the tree is identical)

step "4. Offline verification"
make generate && git diff --exit-code  # generated outputs are committed and current
make check-contracts
make check-generated
go vet ./...
go vet -tags 'entry integration smoke mcp' ./tests/...
go test -count=1 ./...
go test -count=1 -v -run 'Card' ./capabilities/customer-service/application/ ./apps/api/internal/httpapi/ ./apps/api/internal/mcpapi/
make check-conventions

step "5. Build the drill release and (re)bind the environment"
make build                             # original run: release local-5a41933b6888 (clean, 439 inputs)
make up ENV="$ENVID"                   # admission: at most RDV2_MAX_RUNTIMES (3) runtimes per daemon
make seed ENV="$ENVID" SEED_FOREIGN=1
make access ENV="$ENVID"               # only needed when another environment holds https://localhost:8443
curl -sS --fail --cacert artifacts/private/ca/rootCA.pem https://localhost:8443/version   # releaseId/sourceRevision of the drill

step "6. Real authenticated HTTP call + real MCP SDK client call (browser PKCE), denial and parity cases"
START=$(date -u +%s)
ENV="$ENVID" bash ops/rdv2.sh test-mcp -run '^TestContactCardExtensionDrill$'   # the Make target forwards no -run
make smoke ENV="$ENVID"
make test-mcp ENV="$ENVID"            # full suite: the tests that pin tools/list now include contacts_card

step "7. Telemetry: the new spans in the environment's Tempo"
sleep 10
for Q in '{ name = "customer_service.GetContactCard" }' \
         '{ span.rdv2.mcp.tool = "contacts_card" }' \
         '{ span.http.route = "/api/v1/contacts/{contactId}/card" }' \
         '{ name = "customer_service.GetContactCard" && span.rdv2.authz.outcome = "action_forbidden" }'; do
  n=$(ENV="$ENVID" bash ops/rdv2.sh compose exec -T otel-collector curl -sS --fail-with-body -G http://127.0.0.1:3200/api/search \
        --data-urlencode "q=$Q" --data-urlencode "start=$((START - 300))" --data-urlencode "end=$(( $(date -u +%s) + 60 ))" \
        --data-urlencode limit=100 | jq '.traces | length')
  printf '%s\ttraces=%s\n' "$Q" "$n"   # original run: 14, 8, 6, 2 (from the drill test alone)
done

step "8. Stop (non-destructive) and hand the entry back"
make down ENV="$ENVID"                 # keeps volumes, secrets, certificates and evidence
if [[ -n "${RETURN_ENV:-}" ]]; then ENV="$RETURN_ENV" bash ops/rdv2.sh access; fi
docker ps --format '{{.Names}}\t{{.Status}}'
