# Reconstructed P03 baseline for `local-p03-verify`

This is a **reconstructed** P03 environment, not the original P03 `local-p03-verify` volume. Each agent thread starts in a fresh container, so the storage created during RDV2-WS-P03 did not survive.

Procedure (2026-12-06, UTC timestamps in the logs):

1. Temporary worktree `/tmp/p04-p03base` at `cfe26c737be7ecb099e7f27b58cddfbe873bfe25` (P03 as integrated in `main`), with the project CA copied in and `pnpm install --frozen-lockfile --offline`.
2. From that worktree: `make bootstrap ENV=local-p03-verify` (`bootstrap.log`), `make build` → release `local-77294a04a288`, source state `clean` (`build.log`), `make up` (`up.log`), `make seed ENV=local-p03-verify SEED_FOREIGN=1` (`seed.log`), `make smoke` (`smoke.log`).
3. Storage snapshot taken while P03 was running: `../snapshot-p03-baseline.txt` (tenants, memberships, contacts, ownership record, Keycloak users/clients/scopes, migrations `1,2`, volumes).
4. `make down` (`down.log`), then the P04 evidence procedure upgraded the same storage (`../04-upgrade-comparison.log`).

The upgrade comparison allows only additive P04 lines: migration `3`, the two new MCP optional scopes, the new Temporal volume. Everything else matched.
