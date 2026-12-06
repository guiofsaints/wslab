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
- Identity (RDV2-WS-P02): Keycloak 26.8.2 per environment with its own PostgreSQL database and role (`rdv2_identity` / `rdv2_keycloak`), realm `rdv2-<env>`, public browser client `rdv2-web-<env>` (Authorization Code + PKCE S256) and API audience `rdv2-api-<env>`, published through the TLS entry under `/auth/realms/` and `/auth/resources/` only.
- `make seed ENV=<id> [SEED_FOREIGN=1]`: idempotent reconciliation of the realm, client, four synthetic users (one with memberships in both tenants, added by RDV2-WS-P02-A), tenant memberships and contacts; never recreates a realm, resets a password or reinstates a revoked grant.
- Server-owned tenancy (`rdv2_tenancy`) with memberships, actions (`contacts:read`, `contacts:read-sensitive`) and record scope (`all`, `assigned`), decided from current PostgreSQL state on every request.
- First reference capability `customer-service` with the shared `GetContact` facade and `GET /api/v1/contacts/{contactId}`; contract `0.2.0` adds `GET /api/v1/auth/config` (public) and `GET /api/v1/me`.
- Browser sign-in with keycloak-js 26.2.5 (tokens in memory only), current subject, memberships and a contact read on the status page.
- Real MCP endpoint (RDV2-WS-P03): `POST https://localhost:8443/mcp` serves the single read-only tool `contacts_get` over the official MCP Go SDK 1.9.0 (protocol `2026-07-28`, stateless Streamable HTTP with JSON responses, `server/discover`), backed by the same `customer-service` facade and policy as `GET /api/v1/contacts/{contactId}`. Protected-resource metadata at `/.well-known/oauth-protected-resource/mcp` and an RFC 8414 alias of the selected realm's metadata; RFC 6750 challenges (`invalid_token`, `insufficient_scope`); exact-origin check; bounded request and result sizes (the 1 MiB edge ceiling answers `/mcp` with `application/problem+json`); empty, private, non-cached tool lists for callers without effective read authority.
- MCP identity (RDV2-WS-P03): per-environment public client `rdv2-mcp-cli-<env>` (Authorization Code + PKCE S256 only, exact loopback redirect `http://127.0.0.1:8765/oauth/callback`, no secret, no offline access), a dedicated audience mapper for `https://localhost:8443/mcp`, and the optional client scopes `contacts:read` / `contacts:read-sensitive`. MCP effective actions are database membership ∩ client allowlist ∩ token scopes. `make seed` reconciles and reads them back; browser client and realm defaults are unchanged.
- Canonical MCP contract under `contracts/mcp/` (profile, JSON Schema 2020-12 input/output/error schemas, shared fixtures) and `make check-contracts` (part of `make check`): OpenAPI policy, OpenAPI↔MCP mapping, fixtures and representative violations that must fail; the server publishes exactly these schemas. `contracts/mcp/README.md` documents the files, the OpenAPI↔MCP mapping and the compatibility rules (which changes are breaking and need a new profile version).
- `make test-mcp ENV=<id>`: real SDK client journey (token-free start, discovery, browser login with PKCE through the loopback callback, discover/list/call) and the MCP negative/parity matrix; `ops/evidence/p03-evidence.sh <env-id>` records the P03 acceptance procedure.
- Durable reference journey (RDV2-WS-P04): `POST /api/v1/followups`, `GET /api/v1/executions/{executionId}` and `POST /api/v1/executions/{executionId}/decision` (contract `0.3.0`) and the MCP tools `followups_request` and `executions_get`. A request records the execution and one `workflow.start` command atomically; the deterministic `mock-followup@1` provider prepares one immutable proposal (300-second approval window on the database clock); only a human through the registered web client approves or rejects; an approved execution creates one internal follow-up at its due time. No live inference and no external message.
- Environment-owned workflow engine per local environment: Temporal Server 1.32.2 with its own PostgreSQL 16.16, a pinned schema job, the namespace `rdv2-<env>` (72-hour retention) on internal networks the API and web cannot reach, the `worker` (activities, `diagnose`, `reconcile`) and the `dispatcher` (leased, fenced outbox delivery) images.
- Durable PostgreSQL records (migration `00003`): executions, request/decision command ledgers, immutable proposals, decisions, attempt reservations with 3 model / 3 tool / 6 step budgets and a fixed 90-second preparation deadline, effects, transition events and the outbox, with guard triggers.
- `make test-workflows ENV=<id>` (worker replacement, engine restart, database outage and reconciliation, redelivery, real 300-second expiry, history replay, sentinel scan, isolation probe), `make reconcile-execution ENV=<id> EXECUTION_ID=<uuid>` and `ops/evidence/p04-evidence.sh <env-id> [--self-test]`.
- Web journey on the status page: request, execution polling, approve/reject from `allowedActions` only, one request identity per intent.
- Repository conventions (RDV2-WS-P02): `CONTRIBUTING.md`, this changelog, ADR-0014, commitlint with the project rules, `make check-conventions`, `make test-conventions`, `make check-release`, `make hooks`, and a validation-only `repository-conventions` CI workflow.

### Changed

- `make check` also compiles and lints the build-tagged Go test code (`entry`, `integration`, `smoke`) with the pinned golangci-lint, and runs the web unit tests (RDV2-WS-P02-A). RDV2-WS-P03 adds the `mcp` tag and the contract checks.
- Environment records (config version `2026-12-06.3`) mark the workflow and outbox scopes `implemented` and add `model.provider`; a fresh local environment `local-p04-verify` is added (RDV2-WS-P04).
- `make seed` applies the `p04-journey` grant set (`followups:request`, `executions:read`, `followups:approve`) once and attaches the new optional MCP scopes to existing clients (RDV2-WS-P04).
- Environment records gain `identity.mcpClientId`, `mcpResource` and `mcpRedirectUri` (validated; required for implemented local records) and the `/mcp` and discovery routes replace the reserved MCP placeholders (RDV2-WS-P03).

### Fixed

- Web telemetry (RDV2-WS-P04, P03 residual F02): spans exported by the Next runtime no longer carry query strings or fragments in span names or URL attributes (`http.target`, `url.full` and similar); reproduced with a synthetic marker in `http.target`, then verified absent.
- API telemetry (RDV2-WS-P03): request query strings are no longer recorded in HTTP span attributes (`url.query`), so a credential a client misplaces in a URL cannot reach traces; the application still receives the query unchanged.
- Browser sign-out (RDV2-WS-P02-A): the RP-initiated logout is sent as a POST, so the ID token hint is never part of a URL that the entry, browser history or proxies can log; the local session ends before the remote request, and the temporary logout form and its values are removed when the page survives.
- Browser session lifecycle (RDV2-WS-P02-A): a token refresh or initialization that completes after sign-out or session end can no longer leave tokens in the retired keycloak-js adapter or affect a newer session.
- Release checks (RDV2-WS-P02-A): a prepared stable release (declared in `release.prepared` with its frozen section) now passes `make check-conventions` and `make check-release` before its tag exists, while undeclared untagged sections and tag reuse still fail; versions follow SemVer precedence including the release-candidate number (`rc.9` < `rc.10` < stable).
- CHANGELOG gate (RDV2-WS-P02-A): pushes are checked against the push's previous SHA and pull requests against their target-branch base, so a later `main` push with a `feat`/`fix` but no new entry fails; the workflow and pre-push hook pass these trusted inputs and inconsistent inputs are rejected.
- Build provenance (RDV2-WS-P02-A): local environment records no longer claim `refs/heads/main`; they declare `source.ref: from-build`, and `make build` records the ref actually built (`refs/heads/<branch>` or `detached`) in `build.env` and the `dev.rdv2.source.ref` image label.
- Status page (RDV2-WS-P02-A): editing or submitting the contact identifier before the profile loads no longer discards the profile; the tenant selector appears for several memberships, and reads wait for the profile.
- Build source ref (RDV2-WS-P02 closeout): `make build` treats the Git ref as data. A branch name outside letters, digits and `. _ / -` is refused before it reaches the shell, and the build identity and `build.env` are read as allowlisted literal assignments instead of being evaluated or sourced, so a crafted branch name or `build.env` value can no longer run shell code or add environment variables. Supported branches, detached and unborn checkouts are recorded as before.
- Commit checks (RDV2-WS-P02 closeout): when commitlint is not installed (for example in a fresh clone or worktree), the commit hook and `make check-conventions` now stop with "commitlint is not installed" and the install command (`make bootstrap`) instead of an internal TypeError; nothing is installed automatically.

### Security

- Bearer access tokens are validated in Go (RS256 from the realm JWKS over verified TLS, exact issuer, API audience, expiry, token type and allowed client); missing or invalid tokens get `401` with a Bearer challenge, an unavailable key source `503`. Tokens from another environment realm are rejected.
- Inaccessible and absent contacts share one `404 contact_not_found`; the email field is omitted without `contacts:read-sensitive`.
- Keycloak's master realm, admin console and account console are not published through the entry.
- The entry overwrites every forwarded trust header on all routes, including the Next.js catch-all (RDV2-WS-P01 closeout).
