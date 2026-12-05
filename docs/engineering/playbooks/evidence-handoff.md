# Playbook — Verify a Requirement and Hand Off

**Use when:** closing a task, resuming after interruption, or preparing the final delivery.

**Read:** [acceptance matrix](../../delivery/acceptance.md), [status](../../execution/status.md), [evidence index](../../execution/evidence-index.md).

1. Identify the exact requirement and its expected observable result.
2. Run the minimum meaningful verification against the intended environment and release.
3. Record command/procedure, timestamp, exit/result, project ID, release and evidence path.
4. Sanitize secrets, tokens, connection strings and private payloads. Raw browser trace archives may contain credentials; exclude them unless sanitized.
5. Mark the requirement verified only when the actual result satisfies it. Name blockers/deferred scope precisely.
6. Update the current task, completed work, next action, running resources/processes and evidence timestamps.
7. At final handoff, provide owner access, resource/cost inventory, version/release record, live/mock status, recovery evidence and the guarded post-study teardown procedure.

Do not fabricate output, weaken mandatory verification to finish sooner, rerun all completed work after context loss, or install personal/global skills merely to use these portable procedures. Completion is based on evidence, with no fixed delivery timeline.
