# Planned teardown of the first fresh run's previews before the second fresh run

- Date: 2026-12-08T18:12Z, source `cd1f465f6e9f46cd718b924702025b90041a2864`.
- A `pv-feat-rdv2-ws-p06-local-acceptance-lifecy-c20a61d7f4` (incarnation 2, release
  `local-d1099d9ff2d8`, whose release tags had been moved by the failed run's fixture build)
  and B `pv-feat-rdv2-ws-p06-peer-preview-787f6682dc` (incarnation 2, generation 2).
- `make env-teardown-plan` and `make env-teardown ENV=<id> REASON=...`: exit 0 each; phase
  `deleted`, 16 resources removed each, no residual container, volume or network, private
  directory absent (`records-after.txt`). The daemon diff touches only the two preview
  projects (`before-inventory.txt`, `after-inventory.txt`).
- A's teardown succeeded although its release tags no longer resolve to its bound images:
  this is the real-Docker verification of `cd1f465`.
