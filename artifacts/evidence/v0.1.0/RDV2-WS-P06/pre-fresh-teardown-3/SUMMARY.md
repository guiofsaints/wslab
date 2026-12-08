# Planned teardown of the second fresh run's previews before the final fresh run

- Date: 2026-12-08T19:22:41Z, source `064735ecb5a38b4f07c5606f6acfc3ad8c1135f8`.
- A `pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4` (incarnation 3, generation 1,
  release `local-315b48fb3afb`) and B `pv-feat-rdv2-ws-p06-peer-preview-787f6682dc`
  (incarnation 3, generation 2), both created by the second fresh run `run-20261208T181343Z-fresh`
  on `cd1f465`.
- `make env-teardown-plan` and `make env-teardown ENV=<id> REASON=...`: exit 0 each; phase
  `deleted`, 16 resources removed each, retained evidence under
  `artifacts/private/lifecycle/retained/<id>/i3`, no residual container, volume or network, private
  directory absent (`records-after.txt`).
- A's fence removed the access selector `rdv2-access`, which targeted A. The daemon diff touches
  only the two preview projects and that selector (`before-inventory.txt`, `after-inventory.txt`).
