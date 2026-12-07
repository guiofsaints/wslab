# Interrupted attempt: local-p05c-fresh (kept as recorded)

- Prompt: RDV2-WS-P05-CORRECTIONS rev 1.0. Started 2026-12-07 17:17 -03:00 on source `182fcf9160a5677b1d35a2e36fdd99966fb96ac8`, release `local-3cdc5870affc`, fresh storage (`storage-before.txt`), isolation peer `rdv2-local-p05-verify`, model mode `mock`.
- Steps 00-06 and 08 exited 0. Step `07-smoke` exited 2: `TestVersionMatchesBuildAndEnvironmentRecord` still expected schema version `5`, while migrations `00006` and `00007` raise it to `7` (`07-smoke.log`). The product reported `schemaVersion: 7` correctly; the defect was in the smoke test.
- The run was stopped by the agent after step 08 (no further step started), because the fix changes the source and the procedure freezes the source for the run. The output directory was renamed from `local-p05c-fresh` to `local-p05c-fresh-attempt1`; no file inside was changed.
- Correction: `d6bbdc1` (smoke expects `7`). The rerun uses the new empty environment `local-p05c-fresh2` (`f6af80b`), because this attempt's storage is no longer empty. Its volumes (`rdv2-local-p05c-fresh_*`) are kept for the owner's cleanup decision.
