# `local-dev` during RDV2-WS-P04 (development runs)

`local-dev` was the development environment for P04. Its P03 baseline was built from `cfe26c7` (`p03-baseline/`) before P04 changed it. Later suites (`make test-mcp`, `make test-workflows`, integration and e2e) ran against it during development. These runs are **not** the acceptance evidence. The acceptance evidence is the full procedure on `local-p03-verify` (upgrade from a reconstructed P03 baseline) and on fresh `local-p04-verify`.

Note: migration `00003_durable_followups.sql` was edited during review to add composite foreign keys. The copy applied on `local-dev` came before that edit, so `local-dev` lacks those constraints. Both evidence environments applied the final migration.
