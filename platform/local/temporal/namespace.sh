#!/bin/sh
# Waits for the environment's private Temporal frontend, then creates (once)
# and verifies the environment namespace and its retention (RDV2-WS-P04).
# There is no global default namespace: workers and the dispatcher refuse to
# start until this namespace exists.
set -eu
: "${RDV2_WORKFLOW_NAMESPACE:?}" "${RDV2_WORKFLOW_RETENTION:?}" "${TEMPORAL_ADDRESS:?}"
i=0
until temporal operator cluster health >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 90 ] || { echo "rdv2: workflow frontend not serving" >&2; exit 1; }
  sleep 2
done
if ! temporal operator namespace describe -n "$RDV2_WORKFLOW_NAMESPACE" >/dev/null 2>&1; then
  temporal operator namespace create -n "$RDV2_WORKFLOW_NAMESPACE" --retention "$RDV2_WORKFLOW_RETENTION" \
    --description "rdv2 environment workflow namespace"
  echo "rdv2: created workflow namespace $RDV2_WORKFLOW_NAMESPACE"
fi
temporal operator namespace describe -n "$RDV2_WORKFLOW_NAMESPACE" -o json >/tmp/ns.json
want_seconds=$(( ${RDV2_WORKFLOW_RETENTION%h} * 3600 ))
if ! grep -q "\"workflowExecutionRetentionTtl\": \"${want_seconds}s\"" /tmp/ns.json; then
  echo "rdv2: namespace $RDV2_WORKFLOW_NAMESPACE retention differs from ${RDV2_WORKFLOW_RETENTION}; refusing" >&2
  exit 1
fi
echo "rdv2: workflow namespace $RDV2_WORKFLOW_NAMESPACE verified (retention $RDV2_WORKFLOW_RETENTION)"
