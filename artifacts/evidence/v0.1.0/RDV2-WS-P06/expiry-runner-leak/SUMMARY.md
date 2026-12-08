# P06 expiry runners left running (harness defect) and its fix

**Finding (2026-12-08, after the integration of PR #12).** The committed logs `run-20261208T194000Z-fresh/lifecycle/expiry-runner-{1,2}.log` kept growing in the checkout after the run had ended. Check P06-LC-10 started its two `rdv2ctl lifecycle expire -loop -interval 10s` runners as `fx bash -c 'exec setsid …' &`: the background job was the `fx` subshell, so `$!` was that subshell's pid, not the runner's session, and `kill -- -$runner || kill $runner` reached only the subshell. Both runners of every earlier lifecycle run kept looping until the agent container stopped.

| Evidence | Content |
| --- | --- |
| [`expiry-runner-1.diff`](expiry-runner-1.diff), [`expiry-runner-2.diff`](expiry-runner-2.diff) | Lines the leaked runners appended to the committed logs of the final fresh run after commit `e34ea63` (89 and 89 lines) |
| [`expiry-runner-1.after-commit.log`](expiry-runner-1.after-commit.log), [`expiry-runner-2.after-commit.log`](expiry-runner-2.after-commit.log) | The grown files (179 and 202 lines) |

Impact, as observed:

- Every appended line is `expiry: open artifacts/private/lifecycle/ledger.lock: no such file or directory`. The runners' working directory was the fixture clone that the planned disposal had removed, and the ledger path is relative, so they could reach no other ledger: no real environment, ledger or daemon object was touched.
- The expiry itself happened exactly once before the runners were orphaned, and LC-10's other conditions held, so the verdicts of the earlier runs stand. Runner 1 kept its file offset and overwrote the harness's `runner … stopped` line in its log.
- The committed evidence in `main` is left as recorded; the copies here show the growth.
- The runners stopped with the container (2026-12-08, before the genuine-main observations); `pgrep -af 'lifecycle expire'` found none afterwards.

**Fixes.** `819dfe8` (`ops/evidence/p06/lifecycle.sh`): `lc_start_runner` execs `setsid` from the background job itself, so the job's pid is the runner's session leader; `lc_stop_runner` checks that, signals the session, waits until no process of the session is left and records `runner <pid> stopped at <utc>`; LC-10 now also requires that line in both runner logs. `711deb8` (`ops/evidence/p06/dispose.sh`): P06-FX-01 accepts an empty removal only when no fixture environment was left to dispose, and the disposal records the counts in `disposal/summary.txt` (found by the first verification run below).

**Verification.**

| Run | Source | Result |
| --- | --- | --- |
| [`run-20261208T215739Z-development`](../run-20261208T215739Z-development/) (`--scenario lifecycle --dispose`) | `819dfe8` | LC-01..LC-14 all pass; LC-10 records `runner 27129 stopped at 2026-12-08T22:06:01Z (phase active)` and `runner 4120 stopped at 2026-12-08T22:07:41Z`; a process watch ([`runner-watch-run-20261208T215739Z.log`](runner-watch-run-20261208T215739Z.log), every 5 s) saw each pid only while its runner was meant to run and none after the run. **FAIL** overall on P06-FX-01: the scenario had already deleted its only fixture environment, so the disposal removed no daemon object and the check, which required at least one, failed a correct disposal (clones removed, nothing added, no `rdv2-p06fx--` object left). Fixed in `711deb8` |
| [`run-20261208T220917Z-development`](../run-20261208T220917Z-development/) (`--scenario lifecycle --dispose`) | `711deb8` | **PASS** (partial run) 15/15: LC-01..LC-14 and P06-FX-01; `runner 19574 stopped at 2026-12-08T22:17:54Z (phase active)`, `runner 29343 stopped at 2026-12-08T22:19:24Z`; the process watch ([`runner-watch-run-20261208T220917Z.log`](runner-watch-run-20261208T220917Z.log)) saw neither pid after the run; `disposal/summary.txt`: 0 fixture environments left to dispose, 0 daemon objects removed, 0 added; both fixture clones removed |
