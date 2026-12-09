# P07-A25 — image scan and published facts in the candidate descriptor

Branch `feat/rdv2-ws-p07-candidate-scan-provenance`; decision record [ADR-0015 A3](../../../../../docs/architecture/adr/0015-cloud-study-target-topology-and-public-access.md#amendment-a3--rdv2-ws-p07-2026-12-09-image-scan-and-published-facts-in-the-candidate-descriptor). The publisher itself runs only on a push to `main`; until the owner integrates this branch, the evidence is a rehearsal of the same steps against a throwaway registry on a hosted runner (`ops/gcp/rehearse-candidate.sh`, helper branch `ci/rdv2-ws-p07-source-check`).

| File | Source | Result |
| --- | --- | --- |
| [`local-readback-test.txt`](local-readback-test.txt) | `29c74f0`, agent container | Read-back against a local registry: platform, command, attestation, required files; negatives for a missing file and a wrong command |
| [`rehearsal-29c74f0-…`](rehearsal-29c74f0-run48349858294-job148467088193.log) | `29c74f0`, run 48349858294 | Web blocked: 44 fixable Critical or High findings (npm bundled `tar` 7.5.22 and others, Alpine `busybox`, OpenSSL, `zlib`); fixed in `4ffd516` |
| [`rehearsal-4ffd516-…`](rehearsal-4ffd516-run48353739030-job148481085957.log) | `4ffd516`, run 48353739030 | Web passes; entry blocked by Nginx 1.30.6 (five Critical, one High, fixed in 1.30.7); fixed in `836ca9d` |
| [`rehearsal-836ca9d-…`](rehearsal-836ca9d-run48357128196-job148493329124.log) | `836ca9d`, run 48357128196 | All four images pass; web answers `200`; entry starts as uid 101 with a read-only root and no capabilities, health `ok`, Nginx 1.30.8, verified TLS (`502` without upstream, as expected) |
| [`rehearsal-043cc80-…`](rehearsal-043cc80-run48360735945-job148506262196.log) | `043cc80` (final code), run 48360735945 | Same as `836ca9d`; the rehearsal header names the source ref again |

Final rehearsal (`043cc80`): Grype `v0.122.1`, database schema `v6.1.10` built 2026-12-09; blocking findings 0 for every image. Residuals without a fixed version: web 9 High (`busybox` 1.38.0-r9: CVE-2026-38753, -38754, -38755 in `busybox`, `busybox-binsh`, `ssl_client`), entry 3 Medium (`busybox` 1.37.0-r32: CVE-2025-60876); api and worker none. The rehearsal descriptor passed `validate-release` and `publication-ready`.

Complete `make check` on `043cc80`: [`../hosted-check/make-check-043cc80-run48360735945-job148506263307.log`](../hosted-check/make-check-043cc80-run48360735945-job148506263307.log) (`check: OK`).

Open: P07-C46, the first candidate published with these facts after the integration. The logs are trimmed to the job steps; the workflow event payload line (account e-mail addresses) is removed.
