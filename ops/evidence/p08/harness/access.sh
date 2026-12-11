#!/usr/bin/env bash
# WSLAB-P08 P08-C12 (P08-A06): real operator and viewer access to the
# study's tools over their public hosts, the viewer's wrong-role refusals,
# and no public route to a raw backend.
#
#   WSLAB_TOOL_OPERATOR_PASSWORD_FILE=<file> [WSLAB_TOOL_VIEWER_PASSWORD_FILE=<file>] \
#     ops/evidence/p08/harness/access.sh
#
# The files hold the passwords of the shared operator account `demo`
# (wslab-operators) and of a temporary viewer `p08-viewer` (wslab-viewers) of
# realm wslab-ops; they stay on the operator device and are never printed.
# Runs tests/e2e/tool-access.spec.ts; its only write attempt is the viewer's
# Argo CD sync with dryRun set, which the policy must refuse.
#
# Without a viewer file only the operator half and the anonymous probes run,
# and P08-C12 is recorded blocked with that reason: the owner declined the
# temporary viewer account (card answered 2026-12-10T22:06:05Z), so the
# viewer's role and refusals stay unproven and P08-A06 stays open.
set -uo pipefail
P08_SCRIPT=$(cd "$(dirname "$0")" && pwd)/access.sh
export P08_SCRIPT
# shellcheck source=common.sh
source "$(dirname "$0")/common.sh"
: "${WSLAB_TOOL_OPERATOR_PASSWORD_FILE:?}"
VIEWER=${WSLAB_TOOL_VIEWER_PASSWORD_FILE:-}
WANT=3
[[ -n $VIEWER ]] && WANT=5
export WSLAB_PROJECT_ID=$H_PROJECT P08_NAMESPACE=-

tools() {
  (cd "$WSLAB_ROOT/tests/e2e" && WSLAB_TOOL_ACCESS=1 WSLAB_ENTRY_URL="https://main.$H_DOMAIN" \
    node node_modules/@playwright/test/cli.js test tool-access.spec.ts --retries=0 --workers=1)
}

c12() {
  local f=$OUT/c12-tool-access.txt log=$OUT/c12-tools.log
  a_begin "$f"
  {
    echo "# accepted residual risk (ADR-0015 A1, owner decision 2026-12-09): one shared password-only"
    echo "# operator account without a second factor; the Keycloak admin host is public with Keycloak's own login."
    echo "# Playwright results and the observed answers"
    grep -E '(operator|viewer|anonymous) |passed|failed|skipped' "$log"
  } >>"$f"
  a "the tool access suite passed ($WANT tests) with nothing skipped" bash -c "grep -qE '^ +$WANT passed' '$log' && ! grep -qE ' (failed|skipped|flaky)' '$log'"
  a "operator is Grafana Admin and sees the WSLAB dashboards" bash -c \
    "grep -q 'operator grafana orgs roles \[\"Admin\"\]' '$log' && grep -q 'operator grafana dashboards \[\"WSLAB' '$log'"
  a "operator administers Grafana's data sources" grep -q 'operator grafana GET /api/datasources 200' "$log"
  a "operator may sync in Argo CD" grep -q 'operator argocd can-i sync wslab-probes yes' "$log"
  if [[ -n $VIEWER ]]; then
    a "viewer is Grafana Viewer" grep -q 'viewer grafana orgs roles \["Viewer"\]' "$log"
    a "the viewer is refused Grafana's data source administration" grep -q 'viewer grafana GET /api/datasources 403' "$log"
    a "the viewer may not sync in Argo CD" grep -q 'viewer argocd can-i sync wslab-probes no' "$log"
    a "the viewer's sync (dry run) is refused" grep -q 'viewer argocd POST sync (dryRun) 403' "$log"
  else
    echo "# viewer half not run: no viewer account (owner decision, card answered 2026-12-10T22:06:05Z)" >>"$f"
  fi
  a "without a session every probe is refused or unrouted" ge "$(grep -c '^anonymous ' "$log")" 9
  a_end
}

p08_begin tool-access main P08-C12
step c12-tools tools
if [[ -n $VIEWER ]]; then
  check P08-C12 public c12-tool-access.txt "operator and viewer tool access with wrong-role refusals; no public raw endpoint" c12
elif c12; then
  block P08-C12 public "operator half passed (c12-tool-access.txt: Grafana Admin, Argo CD sync, anonymous refusals); viewer half not run: the owner declined the temporary viewer account (2026-12-10T22:06:05Z)"
else
  check P08-C12 public c12-tool-access.txt "operator half of the tool access failed (no viewer account by owner decision)" false
fi
p08_end
