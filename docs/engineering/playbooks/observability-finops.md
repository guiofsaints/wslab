# Playbook — Verify Telemetry and Cost Behavior

**Use when:** instrumenting a path, investigating a failed journey, or evaluating study cost/consumption.

**Read:** [observability and FinOps](../../platform/observability-and-finops.md), [Maestro limits](../../architecture/maestro-and-workflows.md).

1. Select a known execution and record whether it is local/GCP and mock/live.
2. Query the trace, structured logs, metrics, audit and usage records by their appropriate correlation keys.
3. Check where time was spent: ingress, outbox, workflow wait, model, tool or database.
4. Confirm that errors, retries and uncertain provider attempts are visible without exposing secrets or full prompts.
5. Reconcile usage events for duplicate ingestion, actual paid retries, rate version and estimation status.
6. Verify node/replica/storage/concurrency limits against the resource inventory and regional estimate.
7. Record actual billing as available, delayed or inaccessible. Treat budget alert configuration separately from enforced resource limits.

Do not count a blank dashboard as instrumentation, sampled traces as a ledger, mock tokens as paid consumption, or zero dispatcher pods as zero infrastructure cost.
