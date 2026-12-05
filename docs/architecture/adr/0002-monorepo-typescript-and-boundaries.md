# ADR-0002: Go Ports and Adapters in a pnpm/Next.js Monorepo

**Status:** Selected for foundation implementation; not yet implemented or verified. Revised to reflect the owner's Go/Next.js decision. The filename is retained for existing links; the earlier all-TypeScript/Express/Vite selection is superseded.

## Context

The foundation needs a reproducible monorepo for a small independent team and engineering agents. The owner selected Go with ports and adapters for the backend, pnpm for the monorepo's JavaScript/TypeScript workspaces, and Next.js, React, shadcn/ui and Tailwind for the web experience. This work demonstrates reusable building blocks rather than implementing the commercial product.

## Decision

Use one root Go module for the API/MCP host, Temporal worker, outbox dispatcher and reusable Go mechanisms. Keep capability domain/application types independent of transport, workflow, database and provider SDKs. Wire dependencies explicitly at composition roots.

Use pnpm workspaces for Next.js App Router, TypeScript, shared UI/client packages and repository tooling. Go Modules remains responsible for Go dependencies. The Makefile orchestrates native tools; neither Turborepo nor Nx is required. Keep TypeScript operational scripts when useful. Verify and pin supported compatible releases during preflight.

Use `net/http` and chi, the official MCP Go SDK, Temporal Go SDK, pgx/sqlc database adapters, goose application migrations, Go OpenTelemetry instrumentation and `google.golang.org/genai` behind the model port. Execute migrations in a serialized Job with a verified database lock.

Canonical HTTP contracts use OpenAPI 3.0.3. Generate strict Go wire DTOs/handlers using oapi-codegen and the TypeScript client using openapi-typescript/openapi-fetch. Validate requests explicitly. MCP schemas reference canonical contracts with explicit mappings and parity tests; no universal conversion is assumed. Application and domain types remain separate from generated transport types.

The four application deployables remain web, API, worker and dispatcher. Run the Next standalone Node image behind a separate Nginx entry in `platform/entry`. Preserve browser Code + PKCE with in-memory tokens and Go-owned authorization. Do not introduce authenticated SSR, a BFF session store or authorization-bearing Server Actions in this foundation slice.

## Alternatives

The previous all-TypeScript stack no longer matches the owner's decision. A separate repository or Go module for every capability adds coordination without demonstrated release independence. A BFF changes session, token and CSRF responsibilities and requires a separate decision. A capability package is not automatically a separately deployed microservice.

## Consequences

The repository uses two toolchains and generated language-neutral wire contracts. Both must be checked in CI. Domain logic has an explicit dependency direction; Go's root `internal` boundary still needs focused checks for prohibited sibling-capability imports.

Next adds a Node runtime to the resource inventory, while the TLS entry remains independently configured. Self-hosting and local/cloud parity require runtime checks; selected tools and manifests alone are not implementation evidence.

## Verification

Use [acceptance](../../delivery/acceptance.md) and the [monorepo rules](../monorepo.md): reproducible Go/pnpm builds, contract generation without drift, package-boundary checks, local and remote web/API/MCP journeys, and the unchanged authorization, workflow, telemetry, release and recovery gates. Check explicit metadata routing ahead of Next pages and actual PKCE interoperability.

## Revisit

Add Go modules, deployment separation or build orchestration only when independent ownership, measured build cost, isolation, scaling or release requirements justify them. Evaluate a BFF only when authenticated server rendering or its security/session tradeoff is required.

## Sources

- [Go dependency management](https://go.dev/doc/modules/managing-dependencies)
- [pnpm workspaces](https://pnpm.io/workspaces)
- [Next.js self-hosting](https://nextjs.org/docs/app/guides/self-hosting)
- [Official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)

## Amendment A1 — RDV2-WS-P01 (2026-12-05)

**Implemented topology (P01):** one root Go module (`go 1.26.11`, oapi-codegen pinned as a `go tool`) and one pnpm workspace (`apps/web`, `packages/ui`, `packages/api-client`, `tests/e2e`) with `pnpm-lock.yaml` and `packageManager pnpm@10.34.9`; exact versions in `config/versions.lock.yaml`. A Makefile delegates to `ops/rdv2.sh`, which calls native Go, pnpm, Docker Compose and mkcert; no Turborepo/Nx.

Layout: `apps/api` (composition roots `cmd/api`, `cmd/migrate`; inbound adapter `internal/httpapi`; generated `internal/httpgen`), `internal/platform/*` (environment/deployment/release records, buildinfo, telemetry, database adapter, `readiness` port), `database/` (goose SQL, sqlc queries), `contracts/http`, `platform/entry` (Nginx), `platform/local` (Compose). Worker and dispatcher deployables are **not created** in P01 (P04).

Boundaries actually enforced by `tests/architecture`: platform packages never import applications; the HTTP adapter depends on the `readiness` port, not on the database adapter or drivers; sqlc output is private to the database adapter; telemetry exporters are wired only in the telemetry package; test support never links into commands; out-of-scope infrastructure modules are absent. Capability boundaries do not exist yet and are **not** claimed as verified. The web boundary check forbids database clients, Server Actions, `app/api` route handlers and `NEXT_PUBLIC_*` environment values.

TypeScript `packages/api-client` is pinned to TypeScript 5.9.3 because openapi-typescript 7.13.0 declares a `^5` peer range; the rest of the workspace uses 6.0.3. Verified in [P01 evidence](../../execution/evidence-index.md).
