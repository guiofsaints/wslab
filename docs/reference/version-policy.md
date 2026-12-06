# Version and Compatibility Policy

## Goal

Make the implementation reproducible without inventing release numbers in this planning package. Architectural choices are selected; exact compatible releases must be resolved once during T00 and recorded before application work.

## Required lock record

**Status (2026-12-05):** the P01 subset is recorded in [`config/versions.lock.yaml`](../../config/versions.lock.yaml) (Go toolchain and modules, Node/pnpm and web packages, generators, images by digest, linters). Components owned by later prompts are added when those prompts select and check them.

Create `config/versions.lock.yaml` with these fields for each dependency:

- Name and role.
- Exact released version or model identifier.
- Immutable image digest or source revision when applicable.
- Official release/documentation URL matching that version.
- Selection date and compatibility notes.
- Successful minimal build/start/interoperability check.

Include the Go toolchain, chi, oapi-codegen and its validation/runtime dependencies, pgx, sqlc, goose, the official MCP Go client/server SDK, Temporal server/CLI/Go SDK, Google Gen AI Go SDK, OTel Go and instrumentation packages. Also include the supported Node runtime, pnpm, TypeScript, Next.js, React, shadcn/ui source/CLI, Tailwind, keycloak-js, openapi-typescript/openapi-fetch and web test/lint tools. Record Keycloak, PostgreSQL, the telemetry bundle, OpenTofu/provider, GKE release/channel, Helm charts, Argo CD, KEDA, ESO and GitHub Actions.

Use one root `go.mod` and `go.sum` initially. Go Modules own Go dependencies and tooling; pnpm workspaces and `pnpm-lock.yaml` own web/shared TypeScript dependencies. The root command interface delegates to the native tools through Make; pnpm does not replace Go Modules. Add `go.work` only after a demonstrated need for multiple Go modules. Pin Go code-generation tools as well as runtime libraries. Record the chosen pnpm version in `packageManager` and the toolchain configuration.

## Selected directions

| Component | Direction |
| --- | --- |
| Go | A supported release compatible with all selected SDKs and generators; record its exact patch before implementation |
| HTTP | `net/http` + chi; OpenAPI 3.0.3 as the HTTP contract; oapi-codegen strict adapter interfaces plus request/security validation middleware |
| Database access | pgx/pgxpool + sqlc; generated persistence types stay inside adapters |
| Application migrations | goose SQL migrations through one serialized job/command with a PostgreSQL lock |
| Node.js / pnpm | Supported Node release compatible with the pinned Next.js/web toolchain; pnpm workspaces for web packages and tool scripts |
| Web | Next.js App Router + React + TypeScript, shadcn/ui and Tailwind; self-hosted container output verified with the chosen versions |
| Web authentication | Pinned keycloak-js browser client with Code + PKCE and in-memory tokens; no second identity provider or BFF in this profile |
| TypeScript HTTP client | openapi-typescript/openapi-fetch generated/configured from the same versioned OpenAPI contract |
| PostgreSQL | One supported major compatible with Keycloak and Temporal; do not jump to the newest major solely because it exists. P04: the application/Keycloak server stays on 18.7; Temporal's documented test range ends at 16, so each environment's engine has its own 16.16 server |
| MCP | Official released `github.com/modelcontextprotocol/go-sdk`; record supported and actually negotiated protocol versions and the Streamable HTTP/OAuth profile. **Selected by RDV2-WS-P03:** v1.9.0, protocol `2026-07-28` only (server advertises only this version; the live test asserts the negotiated version and the absence of a legacy `initialize`), profile in [`contracts/mcp/profile.json`](../../contracts/mcp/profile.json) |
| Temporal | Released server/Go SDK pair with supported PostgreSQL persistence, deterministic workflow APIs and tested start/reuse behavior |
| GKE | Supported Standard release/channel and DNS endpoint features available in the chosen zone |
| Vertex | Google Gen AI Go SDK behind a provider port; available GA economical tool-capable model, with exact model/location recorded |
| Observability | OTel Go SDK/instrumentation + structured `log/slog` outside workflow replay; development bundle pinned by digest with its backend versions inspected |

## Specific compatibility traps

- Released SDK/generator behavior takes precedence over examples on a repository's moving default branch. Verify the installed APIs with a minimal compile/start test before adopting sample code.
- The MCP specification version, SDK version and actually negotiated protocol version are separate facts. The Go SDK documents both the legacy `initialize` lifecycle and the newer stateless discovery lifecycle. Test the selected released profile; do not unconditionally require a legacy handshake or assume all clients support newer protocol features.
- The official MCP SDK provides OAuth helpers; the application's token verifier still owns issuer/audience validation and the application still owns tenant/resource/action policy. Preserve the fixed canonical issuer and resource while verifying local TLS and trusted internal connection addresses.
- OpenAPI 3.0.3 schemas and MCP JSON Schemas are not interchangeable documents. Go DTO/schema inference can lose constraints such as ranges, string lengths, enums or nullable/required distinctions. Keep small explicit adapter mappings/schema constraints and positive/negative parity fixtures; do not build a generic schema conversion engine for the reference tools.
- oapi-codegen strict generation does not replace complete request validation or authentication. Pin compatible validation/runtime dependencies, verify the security callback and keep generated transport types outside domain code. Regenerate HTTP clients/types in CI and reject uncommitted drift.
- sqlc configuration must use the selected pgx generation target. Keep application transactions and outbox writes on the same transaction. Goose's database/sql connection can use the pgx compatibility driver; it does not require application repositories to abandon native pgx. Explicitly enable the migration lock; do not assume the library locks by default.
- Keycloak realm configuration, hostname/proxy flags and audience mappers must match the pinned server release.
- keycloak-js must execute only in browser code. Next.js server components, server rendering and server logs must not receive browser access/refresh tokens. Keep the API in Go; do not introduce a second business backend through Next.js route handlers or server actions.
- Next.js, React, shadcn/ui and Tailwind must form a tested combination. Commit imported UI component source and design tokens; record the generator/source revision. A CLI update does not retroactively update copied components. Verify browser-only integrations, CSS scanning across workspace packages and production container assets.
- Temporal database schema tooling must match the selected persistence schema/server release. Its schema job is separate from goose application migrations; neither runs from every worker. Go workflows must use deterministic SDK primitives and put model/database/network effects in activities.
- OTel signal maturity and instrumentation package versions may differ. Validate exported traces/metrics/log correlation rather than assuming all signals share one version or stability level. Use replay-aware Temporal logging inside workflows and `slog` in ordinary application/adapter code.
- Docker images and chart defaults may enable extra replicas, Redis, observability stacks or LoadBalancer services. Render and inspect before installing.
- GitHub OIDC subject/claim formats can change. Restrict federation using currently supported immutable repository/owner claims and the intended deployment context.
- Model aliases and pricing can change independently of application release. Record the requested model ID, returned model/version when available, rate-table source and observation date.

## Updating during implementation

After the first integrated build, avoid dependency upgrades unless they fix a concrete blocking defect. If a selected version fails, change the minimum compatible set, update the lock record and re-run only affected gates plus the reference smoke journey.

Do not use `latest` tags in deployed desired state. Development commands may resolve a candidate version, but the release artifact must pin the result.

## Evidence

Include the resolved version record in the final handoff and release descriptor. Never mark this policy complete merely because the table above exists.

## Sources

- [Go release policy](https://go.dev/doc/devel/release)
- [Go Modules](https://go.dev/ref/mod)
- [pnpm workspaces](https://pnpm.io/workspaces)
- [Node.js release lifecycle](https://nodejs.org/en/about/previous-releases)
- [Next.js self-hosting](https://nextjs.org/docs/app/guides/self-hosting)
- [shadcn/ui monorepo](https://ui.shadcn.com/docs/monorepo)
- [Tailwind source detection](https://tailwindcss.com/docs/detecting-classes-in-source-files)
- [Keycloak JavaScript adapter](https://www.keycloak.org/securing-apps/javascript-adapter)
- [chi](https://github.com/go-chi/chi)
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)
- [openapi-typescript and openapi-fetch](https://openapi-ts.dev/)
- [pgx](https://github.com/jackc/pgx)
- [sqlc with pgx](https://docs.sqlc.dev/en/latest/guides/using-go-and-pgx.html)
- [Goose provider and locking](https://pressly.github.io/goose/documentation/provider/)
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)
- [MCP Go lifecycle and authorization](https://go.sdk.modelcontextprotocol.io/protocol/)
- [MCP Go tool schemas](https://go.sdk.modelcontextprotocol.io/server/)
- [Temporal Go SDK](https://docs.temporal.io/develop/go)
- [Temporal small deployment](https://docs.temporal.io/self-hosted-guide/small-deployment)
- [Google Gen AI Go SDK](https://github.com/googleapis/go-genai)
- [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/)
- [GitHub OIDC](https://docs.github.com/en/actions/concepts/security/openid-connect)

## Web scaffold and lint compatibility

Select Base UI consistently for the new shadcn/ui components; do not mix primitive families through copied examples. Inspect generated scaffolding before accepting additional orchestration tools. Use the ESLint CLI with the compatible Next configuration and Prettier integration, rather than assuming a legacy Next lint wrapper exists. Resolve Node, Next, React, Vitest, DOM environment and browser-test versions as a tested set.
