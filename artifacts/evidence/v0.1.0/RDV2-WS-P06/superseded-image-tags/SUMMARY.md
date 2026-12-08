# Removal of superseded rdv2 image tags before the final retained run (owner-approved)

- Approval (2026-12-08, decision card): if less than 4 GB remained after the final fresh run,
  remove the 109 `rdv2-*` tags of development releases bound to no environment, keeping the
  releases of `local-p05-verify`/`local-p05-fresh` (`local-b359bc9a820e`), `local-dev`
  (`local-5a41933b6888`) and the final release. The list was frozen before the final fresh run
  (`approved-tags.txt`, from `../build-cache-prune/images-before.txt`).
- When: 2026-12-08T20:48Z, after the final fresh run `run-20261208T194000Z-fresh` had ended
  (PASS) with 3079 MB free, before the final retained run. Nothing was removed during a run.
- How: `docker rmi <tag>` for each listed tag, without `--force`, so an image used by a container
  could not be removed (`rmi.log`: 109 of 109 exit 0). The final releases `local-5eddcefb7d89`
  (A) and `local-dfdf0cb33af3` (B) were not in the list.
- Result: exactly the 109 listed tags are gone and no tag was added (`images-before.txt`,
  `images-after.txt`); the 10 third-party images and every running container are unchanged.
  Free space went from 3079 MB to 6151 MB; the build cache records that had backed those images
  were then pruned (`../build-cache-prune/prune.log`, 4.254 GB, 10209 MB free).
- Left in place (cleanup candidates): the five fixture releases of the final fresh run
  (`local-3fa4bf960773`, `local-44ca0c11756f`, `local-ac14e6f20ac8`, `local-c0d68a7edde3`,
  `local-d618e5874131`), created after the approval list was frozen.
