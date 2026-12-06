# Changelog

All notable changes to the RDV2 laboratory foundation are documented here. The format follows [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/) and the product version follows [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html) under the [release policy](CONTRIBUTING.md#releases). No version has been released yet; `v0.1.0` is the roadmap target, not a published release.

## [Unreleased]

### Added

- Local foundation (RDV2-WS-P01): Go API with `GET /health/live`, `GET /health/ready` (schema- and ownership-aware) and `GET /version`, generated from the OpenAPI 3.0.3 contract with RFC 9457 problem responses.
- Next.js status page using the generated same-origin TypeScript client, with runtime-only environment identity.
- Ordered goose migrations under an advisory lock with positive environment ownership of the database, and the fixed `rdv2_migrator` / `rdv2_app_runtime` principals.
- Production images for API, web and entry; trusted local TLS at `https://localhost:8443` with a project-local CA.
- OpenTelemetry traces from the API and the Next runtime to a local collector with W3C trace propagation through the entry.
- Validated environment records (`rdv2.environment/v1`), proposed deployment and release descriptors, and the `make` command contract.
- Repository conventions (RDV2-WS-P02): `CONTRIBUTING.md`, this changelog, ADR-0014, commitlint with the project rules, `make check-conventions`, `make test-conventions`, `make check-release`, `make hooks`, and a validation-only `repository-conventions` CI workflow.

### Security

- The entry overwrites every forwarded trust header on all routes, including the Next.js catch-all (RDV2-WS-P01 closeout).
