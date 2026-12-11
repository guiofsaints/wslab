# Playbook — Verify a Change and Hand Off

**Use when:** closing a task, resuming after interruption, or handing over work.

**Read:** [development guide](../development.md#checks-and-test-suites), [operations guide](../../operations/README.md), [CONTRIBUTING.md](../../../CONTRIBUTING.md).

1. State the expected observable result of the change.
2. Run the minimum meaningful verification against the intended environment and source: the affected `make` checks and suites locally, the remote journeys for a cloud change.
3. Record the command, time, exit status, source SHA, environment and release in the pull request description or the external report. Keep local and cloud, mock and live results separate.
4. Sanitize secrets, tokens, connection strings and private payloads. Raw logs, traces, screenshots and run directories are not committed; harness output goes to the ignored `artifacts/evidence/`, private material to the ignored `artifacts/private/`.
5. Call a result verified only when the observed result satisfies it. Name blocked and deferred items precisely, with the next action.
6. When an architectural decision changed, update the ADR and the living documentation in the same change.

Do not fabricate output, weaken a check to finish sooner, or repeat completed expensive or mutating cloud runs only to recreate evidence.
