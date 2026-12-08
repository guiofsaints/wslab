# Planned teardown of the development previews before the final fresh run

- Date: 2026-12-08T16:47Z. Source checkout at `2e2238a7f26ee322bdf665f32e4d44e9d6e69d3e`.
- Why: the final `MODE=fresh` run must create previews A and B from absent storage
  (P06-FR-01). The development previews of the same refs were removed through the
  documented guarded path, not by hand.
- Environments (both task-created previews, incarnation 1, generation 2):
  - A `pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4` (release `local-0f2708913d80`)
  - B `pv-feat-rdv2-ws-p06-peer-preview-787f6682dc` (release `local-e67d08056557`)
- Commands: `make env-teardown-plan ENV=<id>` (`plan-<id>.txt`, read-only: 10 containers,
  3 networks, 2 volumes, 1 private path each), then
  `make env-teardown ENV=<id> REASON="planned teardown before the final RDV2-WS-P06 fresh acceptance run"`
  (`teardown-<id>.log`), both exit 0.
- Result (`records-after.txt`): phase `deleted`, tombstone with 16 removed resources and the
  retained evidence (executions, events, outbox, usage, ownership, inventory) exported and
  verified under `artifacts/private/lifecycle/retained/<id>/i1/`; no residual container,
  volume or network with the project label; private directory absent.
- Daemon diff (`before-inventory.txt` vs `after-inventory.txt`): only the two preview
  projects and the access selector `rdv2-access` (removed by the teardown fence because it
  targeted A) disappeared. `local-dev`, `local-p05-verify`, `local-p05-fresh` volumes and all
  images are unchanged.
