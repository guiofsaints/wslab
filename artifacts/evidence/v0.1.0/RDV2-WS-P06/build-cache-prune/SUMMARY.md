# Build cache prune before the final runs (owner-approved, 2026-12-08)

- Why: 11-12 GB of the session's disk allowance were free and the second fresh run had consumed
  about 10 GB (`run.txt` of each run records the free space at its start). The owner approved
  removing only Docker build cache, keeping the most recent cache; no image, volume, container or
  environment was to be touched.
- Before (`before.txt`): the container had rebooted (uptime 0 min at 19:35:19Z); `dockerd` was
  restarted at 19:37:46Z. 127 images, 6 volumes (the retained `local-dev`, `local-p05-fresh` and
  `local-p05-verify`), 0 containers, build cache 36.04 GB.
- Commands and results (`prune.log`):
  - `docker buildx prune -f --max-used-space 8GB`: 0 B.
  - `docker buildx prune -f --filter until=3h`: 410.1 MB (cache records unused for 3 hours).
  - `docker buildx prune -f --min-free-space 30GB --reserved-space 8GB`: 0 B (the file system's
    own free space is far above the session allowance).
- After: `after.txt` was taken after the first command (images and volumes unchanged,
  `images-*.txt` and `volumes-*.txt` identical). After the last command `df` showed 13 GB free and
  the build cache was 35.63 GB (255 records); the final fresh run started with 12487 MB free.
- Finding: with the containerd image store most build cache records back image content, so a
  build cache prune frees little while the images exist (`docker system df` reported 1.16 GB of
  the 36 GB as reclaimable). The estimate given to the owner before the approval (more than
  20 GB) was wrong.

## Later prunes (same approval)

- 19:54:55Z, during the final fresh run: `docker buildx prune -f --filter until=20m` freed
  5.9 MB (the records still backed images).
- 20:48:33Z, after the final fresh run and the approved removal of 109 superseded image tags
  (`../superseded-image-tags/`): `docker buildx prune -f --filter until=1h` freed 4.254 GB
  (6151 MB to 10209 MB free). The most recent hour of cache, including the final release's
  build records, was kept.
