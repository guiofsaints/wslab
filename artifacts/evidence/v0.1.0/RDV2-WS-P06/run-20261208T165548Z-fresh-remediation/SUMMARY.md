# Remediation after the failed fresh run run-20261208T165548Z-fresh

The run is kept as recorded (verdict FAIL, 40 of 45 required checks passed). Five checks
failed: P06-RC-01, RC-04, RC-05, RC-06 and P06-FX-01. Causes and fixes:

| Failure | Cause | Fix |
| --- | --- | --- |
| RC-01 (and RC-04..06, which build on its backup) | `make backup` needs one succeeded execution as the restore check's known closed workflow (runbook); a freshly created preview A had none when the recovery scenario ran | `17f3e7b`: the recovery scenario first creates one through the real client journey (`TestRealClientFollowupJourney`) when A has none |
| `candidate/access-restore`, then `lifecycle/access-restore` (steps, not checks) | the fixture main was built from the frozen source, so its release id equalled A's; its build moved A's release tags in the shared Docker daemon, and switching access back to A failed the bound-image check | `17f3e7b`: `make build` refuses when the daemon holds a clean image of the same release from another source; the fixture main gets a marker commit |
| FX-01 | access stayed on the fixture main, so its network could not be removed while the access selector was attached; the harness then removed the fixture clone, ledger included | `17f3e7b`: disposal detaches the access selector first and keeps the clone when any disposal fails; access is restored through the checkout that owns the target |
| (found while repairing) | with the containerd image store, moving the only tag of an image drops the image record; a rebuild of the same clean source is not bit-reproducible; every teardown step then failed the bound-image check | `cd1f465`: commands that create no container (`compose stop/exec/ps/logs`, teardown export) do not need the release tags |

Remediation steps (all recorded here, nothing outside the P06 previews and the fixture scope
was touched):

1. `01-retag-a-release.txt`: the fixture-main images were kept under the tag
   `rdv2-<component>:p06fx-main-run-20261208T165548Z` (nothing deleted). A rebuild of A's
   source produced other image IDs (not bit-reproducible), so A's tags could not be
   restored; the retained-release guard refused to rebind it.
2. `02-fixture-network.txt`: after an ownership check (fixture project label and the owner
   token recorded by the run's disposal log), the access selector container `rdv2-access`
   that targeted the disposed fixture main and then the network
   `rdv2-p06fx--main_default` were removed. No `p06fx` object remains.
3. `../pre-fresh-teardown-2/`: previews A and B were torn down with `make env-teardown` on
   `cd1f465` (exit 0, 16 resources each, evidence retained), which also verifies the
   `cd1f465` fix on the broken A.

Cleanup candidates created by this run: the four `p06fx-main-run-20261208T165548Z` image
tags, the competing fixture clone `/tmp/rdv2-p06-fixture/run-20261208T165548Z-fresh-competing`.
