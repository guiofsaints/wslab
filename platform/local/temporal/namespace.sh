#!/bin/sh
# Waits for the environment's private Temporal frontend, then creates (once)
# and verifies the environment namespace and its retention (WSLAB-P04).
# There is no global default namespace: workers and the dispatcher refuse to
# start until this namespace exists.
set -eu
: "${WSLAB_WORKFLOW_NAMESPACE:?}" "${WSLAB_WORKFLOW_RETENTION:?}" "${TEMPORAL_ADDRESS:?}"
i=0
until temporal operator cluster health >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 90 ] || { echo "wslab: workflow frontend not serving" >&2; exit 1; }
  sleep 2
done
if ! temporal operator namespace describe -n "$WSLAB_WORKFLOW_NAMESPACE" >/dev/null 2>&1; then
  temporal operator namespace create -n "$WSLAB_WORKFLOW_NAMESPACE" --retention "$WSLAB_WORKFLOW_RETENTION" \
    --description "wslab environment workflow namespace"
  echo "wslab: created workflow namespace $WSLAB_WORKFLOW_NAMESPACE"
fi
temporal operator namespace describe -n "$WSLAB_WORKFLOW_NAMESPACE" -o json >/tmp/ns.json
want_seconds=$(( ${WSLAB_WORKFLOW_RETENTION%h} * 3600 ))
if ! grep -q "\"workflowExecutionRetentionTtl\": \"${want_seconds}s\"" /tmp/ns.json; then
  echo "wslab: namespace $WSLAB_WORKFLOW_NAMESPACE retention differs from ${WSLAB_WORKFLOW_RETENTION}; refusing" >&2
  exit 1
fi
echo "wslab: workflow namespace $WSLAB_WORKFLOW_NAMESPACE verified (retention $WSLAB_WORKFLOW_RETENTION)"
