# Preview rollout drill (RDV2-WS-P08)

This branch exists only to exercise a trusted branch preview on the study
cluster (P08-C13, P08-C14, P08-C39, P08-C41, P08-C43). It is never merged;
its pull request is closed at the end of the drill.

| Step | Commit | What the preview shows |
| --- | --- | --- |
| 1 | this file | publication at the exact head, materialization by the engine |
| 2 | step 2 line below | the same preview id serves the new commit; RollingUpdate (web) and Recreate (api) |
| 3 | readiness fault | a non-ready rollout fails and the engine reverts to step 2 |
| 4 | revert of step 3 | Git recovery; close and expiry dispose the preview |

Step 2: a new commit on the same branch, so the same preview id must serve it
after a rolling update of web and a recreate of the API.
