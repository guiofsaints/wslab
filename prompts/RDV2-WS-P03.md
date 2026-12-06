# RDV2-WS-P03 — Real MCP and Enforceable API/Edge Contracts

| Field | Value |
| --- | --- |
| Prompt ID | `RDV2-WS-P03` |
| Revision | `1.0` |
| Prepared | 2026-12-06 · America/Sao_Paulo |
| Method | Guided Engineering, as defined in `ROADMAP.md` §2 |
| Status | Refined execution specification; P03 implementation and acceptance remain unverified |
| Target | Local increment toward the `v0.1.0` walking skeleton |
| Dependency | P02 verified and integrated; recheck the actual checkout and intervening changes |
| Repository / module | `guiofsaints/rdv2-lab` / `github.com/guiofsaints/rdv2-lab` |
| Inspected `main` | `9a33641fa4c1a56c2caae7ca51d859ac92ea0e1f` |
| Intended repository file | `prompts/RDV2-WS-P03.md` |
| Suggested work branch | `feat/rdv2-ws-p03-mcp-contracts`, validated against the current conventions |
| Primary roadmap coverage | Local P03 contribution to `WS-A02` and `WS-A04`; supporting `WS-A03`, `WS-A07`, `WS-A08`, `WS-A13` |
| Selected MCP profile | Official Go SDK/server/client `v1.9.0`; protocol `2026-07-28`; Streamable HTTP; stateless; JSON responses |
| Next increment | P04, after P03 evidence and owner review; do not start it automatically |

## 1. Assignment and working agreement

Act as the lead/principal engineer responsible for context recovery, bounded architectural decisions, implementation, verification, and explanation. Deliver one real MCP tool, `contacts_get`, over the existing authorized contact application service. Make discovery, OAuth, protocol behavior, schema constraints, and edge routing executable contracts.

This document is an execution prompt prepared for a subsequent implementation run. Creating or reviewing this file does not itself execute P03, certify its gates, integrate a branch, or start P04.

Follow the project loop: recover context → state assumptions and decisions → plan with checks → implement → inspect failures and fix their causes → verify → report. Guided Engineering is this project's working convention; no additional methodology plugin is required.

Write code, comments, technical documentation, prompts, ADRs, commit messages, and CHANGELOG entries in English. Write owner-facing conversation, assessments, and all report artifacts in pt-BR. Keep identifiers and sanitized raw evidence unchanged. Apply the same rules to delegated work.

Before edits, give a concise pt-BR assessment separating observed facts, assumptions, decisions, and unresolved inputs. State significant tradeoffs and a short plan in which every step names its verification. Resolve questions from the checkout and primary sources first. Ask only when a genuine uncertainty changes architecture, authority, resource ownership, or a destructive operation; pause the dependent operation and continue independent authorized work.

Use the smallest implementation that satisfies this prompt. Reuse the existing capability, identity verifier, authority, command layer, trusted TLS, fixtures, and telemetry. Keep one writer for contracts, dependency lockfiles, shared configuration, and the environment under test. Delegate independent review or disjoint implementation where useful. Every changed line must trace to P03 or a directly affected contract. Do not refactor adjacent working code or suppress failures for a green report.

## 2. Starting facts, source precedence, and preflight

### 2.1 Facts observed during refinement

These facts were read from the actual repository and GitHub, in addition to the attached planning documents. They are a starting point, not a substitute for execution-time inspection.

| Area | Observed state and implication |
| --- | --- |
| Integration | PR #4 is merged; `main` was read back at the complete SHA above. Its integration comment records PR-head and main-push checks. Preserve this baseline and inspect later changes if `main` advances. |
| P01/P02 | Both are `verified`. P02 includes its corrective increment and closeout maintenance. Do not restart their implementation or reopen resolved historical findings without a new regression. |
| Full checks | P01 full `make check` passed on `4ade523` in run `47582551395`; corrected P02 on `1b6d40c` in run `47629333594`; closeout maintenance on `6fa5568` in run `47658007075`. These tested source commits are distinct from workflow-helper commits and later documentation commits. |
| Current documentation | `docs/execution/status.md` at the inspected SHA still has some top-level text referring to `a8404d6`/PR #3. The later PR #4 readback/comment establishes the integration fact. Update the current summary during execution without rewriting historical evidence. |
| Remote protection | P02-A03 server-side enforcement is `deferred` by the owner's decision to address GitHub Pro later. `main.protected=false` was read back. Local hooks and the conventions workflow exist; they are not server-enforced protection. This accepted deferral does not block P03. |
| Stack | One Go module, Go `1.26.11`; existing pnpm/Next toolchain; Compose, Nginx, PostgreSQL, Keycloak, and the local OTel collector. No MCP dependency or implemented tool is present yet. |
| Identity | Per-environment realm `rdv2-<env>`, browser client `rdv2-web-<env>`, API audience `rdv2-api-<env>`, canonical issuer under `https://localhost:8443/auth/realms/`. Keycloak is `26.8.2`, pinned by digest. |
| Application | `capabilities/customer-service/public.go` exposes `GetContact(ctx, AuthContext, contactID)`. The application re-reads current membership and applies action, record, and field policy. HTTP calls this facade. |
| HTTP contracts | OAS `3.0.3`, contract version `0.2.0`, RFC 9110 semantics, and RFC 9457 problems are already selected and implemented. They are not open decisions. |
| Edge | `/mcp` and `/.well-known/` currently reach deliberate Go reserved-route errors. Keycloak discovery and its public realm routes already cross the TLS entry. Next remains the catch-all for web pages. |
| Preserved resources | Prior handoff retained branches, three PostgreSQL volumes, images, and evidence. Inventory the current runtime before touching it; do not infer that these resources still exist on another machine. |
| Closed provenance question | The old unsourced ADR-0013–0016 / OAS 3.1.2 references were resolved as a provenance correction. The legitimate ADR-0013 and ADR-0014 remain. Do not invent missing ADRs or renumber the registry. |

The old sandbox's inability to reach `vuln.go.dev` did not invalidate the successful external checks. It can still block a new P03 check and must be handled honestly on the new source identity.

### 2.2 Required context recovery

Read the actual files below, including applicable nested instructions, before their dependent changes:

- `AGENTS.md`, `ROADMAP.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`.
- `docs/execution/status.md`, `docs/execution/evidence-index.md`, and the P02/P02-A/P02-CLOSEOUT reports linked there.
- `docs/delivery/{implementation-plan,acceptance,traceability,risks-and-decisions}.md`.
- `docs/architecture/{contracts,identity-and-security,monorepo,technology-stack}.md`.
- `docs/architecture/adr/{0004-local-tls-and-identity,0005-shared-api-mcp-contracts,0013-environment-identity-and-lifecycle,0014-repository-conventions-and-release-governance}.md`, including their amendments and the ADR index.
- `docs/engineering/agent-harness.md`, `docs/engineering/playbooks/{capability-api-mcp,evidence-handoff,repository-conventions}.md`, and `docs/reference/version-policy.md`.
- `config/versions.lock.yaml`, `config/environments/`, the actual `Makefile`, `ops/rdv2.sh`, `ops/rdv2seed/`, and `prompts/RDV2-WS-P02.md` for the established prompt convention.
- The existing HTTP adapter, identity/authz packages, capability facade and implementation, canonical OAS, entry configuration, generation checks, integration tests, and browser fixtures.

Source precedence: latest owner instruction → applicable repository instructions and accepted/amended decisions → current verified code/evidence → roadmap scope → older attachment snapshots. Selected protocol specifications define wire requirements; released source verifies SDK behavior. Moving documentation examples are supporting material and cannot override the selected specification or invent RDV2 verification.

Record the actual repository root, remote, branch, base/head, dirty files, relevant ancestry, available tools, Docker context, selected environment, active listeners, CA trust, and retained resources. Preserve unrelated changes. Do not reset an advanced checkout to the inspected SHA. If the baseline is missing or diverged, identify the exact difference before dependent work.

Run the existing bounded preflight and an appropriate P02 smoke/regression baseline. Read the failures before proceeding. Do not demand cloud credentials for this local increment.

### 2.3 Existing repository workflow

Before branch/commit/push work, explicitly read `.agents/skills/rdv2-repository-workflow/SKILL.md`, `.agents/skills/committing-with-commitlint/SKILL.md`, the repository-conventions playbook, `config/repository-conventions.json`, and ADR-0014 including Amendment A2. Keep their existing policies; P03 does not rebuild governance.

Validate the branch name, install/preserve repository-local hooks, validate complete commit messages, and use `Refs: RDV2-WS-P03`. Select a scope from the real vocabulary, such as `api`, `contracts`, or `identity`; do not assume `mcp` is registered. Add a substantive `Unreleased` entry for the new capability and its limits. Keep all-commit validation, the correct event CHANGELOG range, and accurate source provenance. No hook bypass, force push, fabricated release preparation, or history rewrite.

When executing this prompt, finish authorized implementation, checks, documentation, and a reviewable branch/PR under the repository workflow. Integration into `main` follows the owner-authorized procedure in ADR-0014 A2; earlier PR authorizations do not automatically authorize this future integration. If that authorization is needed, request it only after the concrete result and exact checked head are ready. No tags, releases, image publication, cloud work, or destructive cleanup are part of P03.

## 3. Decisions for this increment

### 3.1 Fixed implementation profile

| Decision | P03 selection and reason |
| --- | --- |
| Backend boundary | MCP is an inbound adapter inside the existing `apps/api` deployable, wired to the same capability instance as HTTP. No second service or HTTP hop to the API. |
| SDK and test client | `github.com/modelcontextprotocol/go-sdk v1.9.0` for both. This is a published release, not a prerelease or moving branch. Go `1.26.11` satisfies its declared Go `1.25.0` minimum. |
| Protocol | Explicitly select only `2026-07-28` for this profile. Record the actual agreement and wire behavior; a requested version alone is not proof. |
| Transport | Streamable HTTP at `/mcp`, stateless, with JSON responses for this single bounded read. The real SDK client still supports the transport's JSON/SSE negotiation. |
| Lifecycle | Use `server/discover` in the acceptance journey. This modern profile has per-request metadata and no initialization handshake, protocol session ID, or independent GET stream. |
| OAuth | SDK Authorization Code handler; public pre-registered client; PKCE S256; exact issuer and redirect; in-memory tokens. No DCR, CIMD, password grant, client secret, or token injection in the happy path. |
| Keycloak | Keep the P02 `26.8.2` image/digest and explicit MCP audience mapping. Do not enable experimental resource-indicators or change the browser client to enable MCP. |
| Contracts | Keep OAS 3.0.3 and the existing generators. Explicit small JSON Schema mappings for one tool; validate runtime and published schemas. No universal converter. |
| Tool surface | Only `contacts_get`. No follow-up/execution/approval tool, resources, prompts, sampling, elicitation, subscriptions, tasks, or model integration. |
| Cache | No cross-principal capability/result cache. Use HTTP `Cache-Control: no-store` on MCP/resource metadata and zero-TTL/private MCP discovery/list results where applicable. |

These are P03 implementation defaults, not claims that the owner historically selected these exact SDK/profile values. Record material decisions in ADR-0004/ADR-0005 amendments and the version/profile records before dependent implementation. Allocate a new ADR only if an independently material decision cannot be represented clearly by those amendments; consult the real registry first.

The older `2025-11-25` profile is an available alternative, but would introduce a different lifecycle into this acceptance contract. A second-language SDK/Inspector is an optional later interoperability exercise. Neither is necessary to prove the selected Go client. Do not silently switch profiles or add multiple ones to work around a failed test. A verified dependency incompatibility requires a focused decision/update and rerunning affected gates, not an insecure fallback.

### 3.2 SDK use and compatibility traps

Use APIs from the pinned tag. The researched entrypoints include `mcp.NewServer` with `ServerOptions.SupportedProtocolVersions`, `mcp.NewStreamableHTTPHandler` with `Stateless: true` and `JSONResponse: true`, and `Client.Connect` with `ClientSessionOptions.ProtocolVersion`.

The client option is a preference and can fall back. Assert the selected version and capture the actual `server/discover`/`tools/list`/`tools/call` sequence. The SDK still exposes `InitializeResult().ProtocolVersion` for its compatibility state; that historical Go method name is not proof of an `initialize` wire exchange.

Set origin protection explicitly: the SDK's unset cross-origin protection is not a guarantee that an incoming `Origin` is checked. Do not disable validations with `MCPGODEBUG` or replace SDK framing/negotiation with a custom JSON-RPC server.

The existing HTTP authentication middleware derives protected operations from OAS. `/mcp` is a separate protocol mount and needs an explicit authentication boundary. The current HTTP router also has GET-only method/error defaults and an OpenAPI request validator: ensure neither intercepts MCP POSTs nor rewrites the SDK's status/body. Preserve those behaviors for HTTP operations.

## 4. Product outcome and scope

The demonstrable outcome is:

> Starting with no bearer token, the pinned real MCP client reaches the selected local TLS entry, discovers protected-resource and authorization-server metadata, completes a real browser Authorization Code + PKCE flow, uses the selected protocol, lists `contacts_get`, reads an authorized PostgreSQL contact through the shared application service, and receives the required denials and field projections.

Included work: SDK pin/wiring; registered client and scopes; discovery/edge routing; explicit token boundary; one tool; schema/error/policy mapping; deterministic contract checks; real client/browser acceptance; affected regressions; MCP telemetry/redaction; documentation and evidence.

Excluded work: commercial features; P04 follow-ups/executions/outbox/Temporal/worker/approvals; P05 complete Maestro/audit/usage/LGTM; P06 complete preview/staging lifecycle or restore; P07/P08 GCP/GitOps/live Vertex/KEDA/remote rollouts; production SSO/HA; broad external-host compatibility; another gateway or policy service; additional databases for the read-only MCP adapter.

`main` remains the only permanent delivery line. P03 consumes the environment contract; it does not implement automatic branch teardown or claim that two concurrent local browser origins work. Existing developer-controlled `kind: local` fixtures are not permanent branch deployments.

## 5. Identity, OAuth, and environment contract

### 5.1 Exact names and URLs

`<env>` is the positively validated selected environment ID, never a value taken from a token, tool argument, or forwarded header.

| Item | Required value |
| --- | --- |
| Public entry | `https://localhost:8443` |
| MCP endpoint, resource identifier, required audience | `https://localhost:8443/mcp` |
| Protected-resource metadata | `https://localhost:8443/.well-known/oauth-protected-resource/mcp` |
| Environment issuer | `https://localhost:8443/auth/realms/rdv2-<env>` |
| Existing browser/API audience | `rdv2-api-<env>`; keep its existing verifier/client policy |
| MCP public client | `rdv2-mcp-cli-<env>` |
| P03 callback default | `http://127.0.0.1:8765/oauth/callback`, exactly registered and loopback-bound |
| RFC 8414 alias | `/.well-known/oauth-authorization-server/auth/realms/rdv2-<env>` |
| Existing OIDC metadata | `/auth/realms/rdv2-<env>/.well-known/openid-configuration` |
| Public JWKS | `/auth/realms/rdv2-<env>/protocol/openid-connect/certs` |
| Trusted internal JWKS connection | Reuse the selected environment's configured TLS URL and CA; do not change the expected issuer to that internal address |

The callback port is a bounded study choice, not a universal RFC requirement. Check availability, bind only `127.0.0.1`, open it only for the authorization flow, and stop clearly on a collision. Do not kill an unknown listener or invent a wildcard redirect. The HTTP loopback callback exception does not permit HTTP for the issuer, metadata, token endpoint, or MCP endpoint.

Although selected environments reuse the same MCP resource URL, their issuer, keys, client registration, data, and runtime identity differ. Verify issuer/client binding so a token from the previously selected environment is rejected even when its `aud` contains the same MCP URL.

Extend environment records and validators only with the MCP identity information they need. Preserve the existing application/browser identity and ownership rules. Materialized local records must have valid MCP values once upgraded; planned preview/staging/cloud examples must not claim implementation or verification. Do not bake environment values into a Next bundle.

### 5.2 Registered client and least privilege

Extend the existing owned, idempotent seeding flow to register and verify the MCP client in the selected realm. Keep the browser client's callback, audience, settings, and IDs unchanged. Reuse existing synthetic users and memberships.

Configure public client authentication (`token_endpoint_auth_method=none`), standard code flow, enforced PKCE S256, exact callback, no implicit/direct-access/service-account/device/CIBA flow, no secret, and no offline access. Read back the actual registration. Existing incompatible objects must cause an actionable failure; do not silently overwrite user changes or reset realm data.

Use a dedicated MCP audience mapper for `https://localhost:8443/mcp`, scoped to the MCP client. Tokens for the browser/API must not gain that audience, and MCP tokens must not gain the application API audience through an overly broad mapper. Test both directions of token substitution.

Define `contacts:read` as the minimal OAuth scope and `contacts:read-sensitive` as an optional explicitly requested scope for the projection test. Advertise `scopes_supported: ["contacts:read"]` in protected-resource metadata and challenge with the minimal scope. Document the optional scope. Register these as client-allowed scope bounds; they do not grant database membership or business permission. Grant no approval authority.

Attach both business scopes as **optional Keycloak client scopes**, with inclusion in the signed access-token `scope` claim enabled. Do not add them to realm-default scopes or change browser-client scope assignments. The normal SDK flow explicitly requests read from the challenge. For the missing-scope negative, obtain a real separate Code+PKCE token that omits both business scopes while retaining the dedicated client audience mapper; prevent automatic OAuth reauthorization from upgrading that token during the probe.

Extend `SEED_FOREIGN=1` only within the existing test-owned identity-only foreign realm to include its environment-named MCP client and the same canonical MCP resource audience. Obtain a real token there and validate it in the test against that realm's explicit issuer/JWKS/client configuration before proving that the selected environment refuses it. Do not substitute the old foreign API-audience token for this case or provision a second application preview. Focused verifier tests separately isolate issuer, audience, signature, and client failures.

For MCP, compute:

```text
effective actions = current active database membership actions
                    intersect registered MCP client action allowlist
                    intersect validated access-token scopes
```

The existing `authz.Authority` already intersects membership actions with the trusted `AuthContext` upper bound. Build the MCP upper bound from validated scopes and the registered-client allowlist. Preserve HTTP's established token/action semantics. Unknown scopes and spoofed fields cannot widen the bound.

The real client sends `resource=https://localhost:8443/mcp` in both authorization and token requests. The retained Keycloak configuration binds the audience through its mapper. Record that authorization-server enforcement of RFC 8707 resource selection, including `invalid_target`, is not implemented or claimed in this baseline. This does not excuse a missing client `resource` parameter, an incorrect issued audience, or a resource server accepting the wrong token.

### 5.3 Token validation and request context

Instantiate the existing verifier for the MCP issuer/audience/client policy rather than accepting either audience globally. Reuse its approved algorithms, trusted key source, expiry/not-before/access-token checks, subject/client validation, timeouts, and bounded JWKS cache. Parse scopes only after signature/claim validation. Keep new protocol data out of the capability/domain types.

Authenticate every MCP request independently before parsing business arguments or invoking the capability. Accept bearer access tokens only from the Authorization header. Do not accept query/cookie credentials, an ID token, refresh token, session ID, `_meta.clientInfo`, or a supplied `AuthContext` as authority. Retain the `503 identity_unavailable` distinction for an unavailable trusted key source when verification cannot proceed; do not call it an invalid credential or leak a verifier error string.

Use `X-Rdv2-Tenant` exactly as the existing optional tenant selector. The client may attach it from explicit local configuration, outside tool arguments. No selected membership is guessed when several are active. The sole active membership may still be selected as in P02. Construct an immutable invocation context per request; never store the current principal/tenant in a global server, pooled connection, or client session.

### 5.4 Real SDK OAuth client

Use `auth.NewAuthorizationCodeHandler` with the pre-registered client ID and expected issuer, exact redirect, and the browser/callback integration. Leave DCR/CIMD configurations absent. The callback integration returns the real code, `state`, and `iss` to the SDK as `AuthorizationResult`; it does not supply a fabricated code or token.

Validate `state` and PKCE, bind registration to the expected issuer, and preserve callback `iss`. If metadata advertises authorization-response issuer support, a missing `iss` is an error; a present value must match the issuer exactly. Do not normalize away a mismatch.

Configure CA trust on both HTTP clients: the OAuth handler's metadata/token client and the Streamable client transport. The browser also trusts the CA. Clone request/transport objects where needed; do not change global defaults. Attach tenant selectors only to MCP calls, not OAuth metadata/token calls. Do not forward bearer credentials across unapproved origins or permit arbitrary metadata-driven proxy targets.

Run the client, callback listener, and existing Playwright browser harness with an explicitly documented network topology in which all can reach the canonical entry and callback. Container-local `localhost` is not automatically host-local `localhost`. Reuse the existing browser login fixtures; no second browser-auth framework is needed.

Tokens, passwords, codes, verifier/state values, and callback query strings stay in memory or existing ignored private fixture storage. Pass browser-navigation information through private IPC or a protected temporary channel, not retained stdout/logs. Disable or redact raw browser/network tracing that would capture credentials. Keep the evidence as allowlisted milestones and assertions, not a raw OAuth transcript.

## 6. Discovery, Streamable HTTP, and TLS edge

### 6.1 Metadata and discovery routing

Serve protected-resource metadata from Go without requiring a token. Its JSON includes the exact `resource`, the environment issuer in `authorization_servers`, the minimal scope profile, and header-based bearer support. `authorization_servers` contains the issuer, not a discovery-document URL. Values come from validated environment configuration.

Add the exact environment-bound RFC 8414 alias before Next routing. It may use a narrowly constrained rewrite/proxy to Keycloak's existing OIDC metadata; preserve and validate the native JSON rather than maintaining a second manually assembled authorization-server document. Use a trusted fixed upstream and validated realm. No arbitrary-URL proxy and no general well-known mapping to administrative paths.

Preserve the native Keycloak OIDC path. The intermediate OIDC-insertion candidate `/.well-known/openid-configuration/auth/realms/rdv2-<env>` can return an explicit JSON 404 because the first OAuth alias is supported. Unknown well-known paths and unknown realms must never return Next HTML or another environment's metadata. Test the actual configured path set, not only `/mcp`.

For every supported metadata URL assert status, JSON content type, and parseability. For protected-resource metadata assert the exact `resource`, environment issuer in `authorization_servers`, bearer method, and minimal scope profile. For AS/OIDC metadata assert the exact `issuer`, canonical HTTPS authorization/token/JWKS URLs, and S256 support; compare equivalent fields across the alias and native endpoint. Retain Keycloak's intentional login HTML under its login paths; the no-HTML requirement applies to metadata, protocol, and reserved error routes.

Missing/invalid authentication at `/mcp` returns an RFC 6750 Bearer challenge advertising the exact protected-resource URL. Preserve `WWW-Authenticate` through Nginx. Public metadata must remain discoverable while the tool endpoint is protected.

Expected missing-credential challenge (contract example, not captured evidence):

```http
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Bearer resource_metadata="https://localhost:8443/.well-known/oauth-protected-resource/mcp", scope="contacts:read"
```

For a presented invalid token, add the safe `error="invalid_token"` parameter. For a valid token without the required scope, use HTTP 403 and `error="insufficient_scope"` with the minimal scope and metadata linkage.

### 6.2 Routing, headers, methods, and limits

Mount MCP outside the business OAS validator while retaining shared observability and security behavior. Preserve the SDK's protocol responses. Do not declare `/mcp` a fake business REST operation or route it through Next.

Use the existing exact/prefix route boundaries. Keep `/api`, `/auth`, `/health`, `/version`, and web/static routes working. Unknown `/mcp/...` paths are deliberate errors. The unrelated `/mcpx` path retains its existing web-routing behavior. Keycloak administrative/master-realm restrictions remain intact.

Retain the entry's trusted forwarding-header overwrite policy on every added location. If a location declares any `proxy_set_header`, it does not inherit the enclosing context's `proxy_set_header` directives; inherit the complete policy or repeat the complete trusted-header set. Test the actual built entry image with spoofed forwarding headers, as in the P01 regression fixture. Advertised URLs must remain canonical or the request must be rejected; untrusted Host/forwarding values never select an issuer.

Disable response buffering and caching on `/mcp`; preserve HTTP/1.1 upstream behavior, Authorization, challenges, MCP metadata headers, response media types, and trace propagation. Keep request/output sizes and deadlines finite. Retain the existing 1 MiB edge request ceiling or a stricter documented MCP ceiling; enforce a bounded authorized tool result before emission. Do not add unbounded streams or another rate-limit service for this read-only tool.

Validate `Origin` against the exact selected public origin when present; reject foreign, `null`, malformed, or ambiguous origins with 403. A CLI request without Origin can proceed after normal bearer validation. Do not introduce permissive CORS to solve a client test. Prove denial before the capability is invoked.

### 6.3 Modern protocol checks

Use the SDK to produce and enforce the selected profile. Capture only sanitized method/header/metadata assertions.

| Authenticated request or behavior | Required observation |
| --- | --- |
| Normal protocol traffic | POST `/mcp`; JSON request; `Accept` supports JSON and SSE; selected JSON response mode works through TLS |
| Version | `MCP-Protocol-Version: 2026-07-28` agrees with request `_meta`; server advertises only this profile |
| Method/tool identity | `Mcp-Method` agrees with the JSON-RPC method; `Mcp-Name: contacts_get` agrees with the tool name |
| Missing/mismatched required protocol header | HTTP 400 / SDK `HeaderMismatch` error `-32020`; no application call |
| Unsupported modern revision, otherwise valid matching header/body metadata | HTTP 400 / `-32022` with the supported profile; use an intentionally unsupported test value such as `2099-01-01` |
| Unknown RPC method | HTTP 404 / JSON-RPC `-32601`; distinct from an ordinary edge 404 |
| Unknown tool | JSON-RPC `-32602`; it is not a successful contact result |
| GET or DELETE `/mcp` | HTTP 405 with `Allow: POST` for the selected stateless profile |
| Legacy initialize attempt | Rejected according to the pinned SDK/profile; it must not establish a legacy session |
| State | No protocol session ID, connection-scoped authority, or independent GET stream |
| Cacheable protocol results | `server/discover` and `tools/list` explicitly carry `ttlMs: 0` and `cacheScope: "private"`; no cached cross-principal tool list |

Probe malformed cases with correctly authenticated requests so authentication does not mask the protocol assertion. A legacy-version HTTP rejection can occur before JSON-RPC dispatch; record its pinned SDK response and prove no application call rather than forcing the modern error envelope onto it. Check malformed JSON/envelopes, unsupported media type, oversized bodies, and missing metadata using the pinned behavior. Do not require legacy notifications, resumability, or session lifecycle for this profile. JSON responses satisfy Streamable HTTP; do not claim that a long-lived SSE stream was exercised when it was not.

## 7. Tool, application policy, and safe errors

### 7.1 Tool contract

`contacts_get` accepts a closed JSON object with exactly one required property, `contactId`, using the canonical OAS `Uuid` semantics. It returns the authorized `ContactView`: required `contactId` and `displayName`, optional string `email` only when permitted. No token, tenant authority, SQL, internal struct, arbitrary query, or arbitrary URL is exposed.

Wire the tool to `customerservice.Service.GetContact` through the public facade. The same constructed service instance and persistence adapter serve HTTP and MCP. Do not duplicate policy logic, query PostgreSQL from MCP, call the REST endpoint internally, or add SDK types to application interfaces.

Describe the tool and use read-only/non-destructive/idempotent/closed-world annotations where the SDK supports them. Annotations are descriptive hints, never authorization controls. Do not claim the tool performs writes, approvals, or external communication.

Tool listing must be deterministic and appropriate to the caller's selected authority. Use the existing `Authority.Resolve`: return `contacts_get` only when resolution succeeds with effective read permission. Return an empty list for no active membership, unauthorized selector, no effective read action, or multiple memberships without a selector; never choose the first membership. Actual authority-store failures produce a safe protocol failure, not an empty success. A direct `tools/call` still follows `GetContact` and preserves its distinct semantic errors.

Use per-request SDK receiving middleware to filter a copied list result while keeping global registration stable; an empty result is `tools: []`, never `null`. Recheck on invocation: hiding a tool is not access control. No shared mutable list or cached authorization across users. Keep any SDK cache-policy hook pure; perform database-backed authority resolution outside callbacks that run under the SDK's registry lock.

Re-evaluate current membership/action/record/field policy on every call. Preserve action denial before record lookup and P02's concealment equivalence for absent/foreign/unassigned/no-membership/unauthorized-selector contact reads. Test revocation between two calls using the same still-valid token. Do not broaden policy to make listing and invocation agree.

### 7.2 Error mapping

Keep HTTP Problem Details and MCP error mechanisms distinct. Policy parity means the same effective permission, authorized projection, and information-disclosure behavior; it does not mean identical transport envelopes or HTTP status codes for tool execution errors.

| Condition | HTTP contract retained | MCP representation |
| --- | --- | --- |
| No credentials | 401 `unauthenticated` | HTTP 401 Bearer challenge, resource metadata, minimal scope; no tool execution |
| Invalid/expired/wrong-issuer/wrong-audience/wrong-client token | 401 `invalid_token` | HTTP 401 `invalid_token`; sanitized challenge/body |
| Trusted key source unavailable and verification impossible | 503 `identity_unavailable` | HTTP 503 safe dependency failure; no false authentication success |
| Valid MCP token missing required OAuth read scope | Existing HTTP profile unchanged | HTTP 403 `insufficient_scope`, minimal scope and metadata; never business success |
| OAuth scope sufficient, database action denied | 403 `action_forbidden` | Tool result `isError: true`, safe `action_forbidden`; no scope escalation loop |
| Several memberships, no selector | 400 `tenant_selection_required` | Tool error with the same semantic code |
| Absent/foreign/unassigned/inaccessible contact | Identical 404 `contact_not_found` representation | Identical safe tool error content/code `contact_not_found` for these cases; ignore transport request IDs when comparing |
| Invalid contact arguments | Existing 400 `invalid_request` | Tool execution error with safe `invalid_request` for arguments failing the tool schema; distinct from a malformed JSON-RPC call envelope |
| Malformed protocol envelope / unknown tool | Not a REST business case | Pinned JSON-RPC error; no fabricated contact result |
| Unexpected dependency/internal failure | Existing generic safe failure | Generic safe code/message; no raw SQL, JWT, stack, host, or private payload |

Use a small documented machine-readable error object, for example `{"code":"contact_not_found","message":"Contact not found"}`, serialized into MCP text content with `isError: true`. Reuse existing public codes where meanings match. Do not return errors as an `isError: false` payload.

The tool's `outputSchema` describes success. For errors, omit success `structuredContent`; do not emit a zero-value contact or silently broaden the success schema to arbitrary errors. On success, validate `structuredContent` and keep any SDK-generated text serialization semantically identical to that authorized object. Inspect both representations for sensitive-field leakage.

Do not return raw `err.Error()` values to the SDK. The pinned SDK can expose supplied error strings, including authentication/tool errors, and schema errors can include input details. Map them to bounded public feedback before emission; preserve useful validation feedback without reflecting secrets or unbounded input. Let the SDK retain protocol error identity and required version/header information.

Wrap the SDK dispatch boundary when sanitizing results, not only the business handler: typed-tool argument-schema failures occur before that handler, and output-validation errors also return through dispatch. Preserve already approved public errors and normalize unapproved feedback without parsing free-form text to reconstruct business rules. Preserve required protocol codes/data and avoid constructing a parallel JSON-RPC implementation.

## 8. Language-neutral schema and contract enforcement

### 8.1 Canonical mapping

Keep `contracts/http/openapi.yaml` authoritative for the HTTP wire contract. Retain generated Go adapters under `apps/api/internal/httpgen/` and the TypeScript client in `packages/api-client/`. The existing business operation is `GET /api/v1/contacts/{contactId}`; its UUID schema is a lowercase UUID-shaped string pattern with `maxLength: 36`, not a newly invented UUID-version restriction.

Create a small `contracts/mcp/` definition and mapping record. Suggested files are `README.md`, `profile.json`, `contacts_get.input.schema.json`, `contacts_get.output.schema.json`, and focused shared fixtures. Consolidate files if the existing repository convention makes that clearer; do not build a schema platform.

The profile record fixes the protocol/transport/client and links the dependency lock. The mapping record identifies canonical JSON pointers, the MCP JSON Schema dialect (2020-12), runtime validators, the error mapping, and compatibility rules. Schemas must be loaded/embedded into the registered tool or checked against what the SDK actually publishes; a separate unchecked JSON file is insufficient.

| Canonical source | MCP mapping |
| --- | --- |
| Contact path parameter → `#/components/schemas/Uuid` | Required `arguments.contactId`, string with the same pattern and bound |
| `#/components/schemas/ContactView` | Success `structuredContent` object with the same fields and required/optional semantics |
| `ContactView.email` policy | Absent without permission; present as string when permitted; never null or masked |
| Existing optional `X-Rdv2-Tenant` selection | Explicit client request header and server membership resolution; not a tool argument or OAuth grant |
| HTTP Problem/public semantic codes | Small safe MCP tool error contract, preserving semantics rather than copying HTTP envelopes |

OAS 3.0.3 and JSON Schema 2020-12 are different dialects. Preserve optional versus nullable, required fields, closed objects, types, bounds, and relevant enum/pattern constraints explicitly. Do not copy `nullable` into a dialect where it has no effect. The current contact projection has no enum/date-time input: test real constraints now rather than inventing P04 fields or redundant fixtures.

### 8.2 Required checks

Use the existing pinned OAS/Go/JSON Schema tooling where sufficient. Add `make check-contracts` as a thin wrapper for contract validation/policy/parity checks and include it in `make check`. A new broad lint framework is unnecessary if focused checks enforce the declared rules.

Checks must cover:

- OAS version, valid references, unique operations, intended public/protected operation security, response media types, and declared safe errors. Keep the existing operation-derived HTTP authentication boundary intact.
- Valid MCP schema/profile files and exact agreement with schemas returned by real `tools/list`; no inference-only claim.
- Shared semantic fixtures: valid ID; missing/null/wrong-type/empty/oversized/malformed/uppercase IDs; extra `tenantId`/`auth`/`actions` properties; optional email omitted versus null; unexpected output fields.
- HTTP/MCP behavior for matched effective permissions. HTTP fixtures use the real API audience and MCP fixtures the MCP audience; do not manufacture a dual-audience token merely to reuse it.
- Runtime input validation and successful output validation. Ensure SDK typed-output defaults cannot introduce `email: null` or extra data.
- Architecture imports: MCP and HTTP consume the capability facade; application/domain/ports do not import HTTP generation, MCP SDK, or PostgreSQL driver types.
- Existing deterministic generation checks, including changed, missing, extra, and untracked generated files. Run two isolated generations through the existing harness; do not replace this with `git diff` alone.

Prove enforcement with a few task-owned negative fixtures: intentionally invalid contract/security/schema data must make the check fail; a missing or extra generated output must fail the existing drift mechanism. Keep the checkout intact and preserve the expected failing observations. Do not write hundreds of tests that mirror generated structs.

Keep contract versions and release records accurate under the existing compatibility policy. A new MCP contract does not automatically require a business OpenAPI version bump when that document's interface is unchanged. If public HTTP operations/headers change, update their canonical contract and version accordingly. Neither operation creates a product release or tag.

## 9. Verification design and telemetry

### 9.1 Mandatory real journey

Implement a small SDK-based test client in the existing Go module, with its code revision and SDK version recorded. Reuse Playwright for the actual login page. Its happy path starts with no token, no preloaded discovery document, and no token cache from an earlier environment.

1. Verify `/version` and the selected environment/release/source identity through trusted TLS.
2. Attempt the protected MCP request and observe the 401 resource challenge.
3. Let the SDK discover/validate protected-resource and authorization-server metadata through the entry; prove which alias/path it used.
4. Complete the real registered browser authorization, S256 challenge, state/issuer checks, callback, and token exchange. Assert `resource` is present in both requests without storing credential values.
5. Execute the modern protocol discovery and assert the actual `2026-07-28` profile. Fail if the client fell back to a legacy handshake, legacy HTTP+SSE transport, independent GET stream, another protocol, or another origin. Assert JSON responses for this configured journey without misclassifying the general transport's JSON/SSE negotiation.
6. List the tool and validate its published schemas; call `contacts_get` with a real synthetic fixture ID.
7. Verify the authorized structured/text projection and the required denial cases.
8. Exit nonzero on any missing assertion and close the temporary callback listener. Report sanitized outcomes and timing, not tokens.

A manually injected token, curl-only probe, SDK in-memory transport, or direct Go-backend call may support focused tests; none replaces this complete acceptance path.

### 9.2 Focused negative and parity matrix

| Scenario | Proof required |
| --- | --- |
| Tenant A operator, read plus sensitive scopes | Authorized contact matches HTTP for the equivalent effective authority, including permitted email |
| Tenant A viewer, even with sensitive scope requested | Only an assigned contact is visible; email is absent from every output representation |
| Operator token limited to read | Database sensitive grant alone cannot widen the MCP token bound; email remains absent |
| Missing database read action | Listing is filtered and a guessed direct call is denied; no contact lookup before action approval |
| Absent, foreign-tenant, unassigned, no-membership, unauthorized-selector contact | Same safe concealment semantics; no identifying detail in errors/logs |
| Multiple active memberships without selector | Empty tool list; direct contact call requires explicit selection; never select the first row |
| Invalid signature, expiry/not-before, issuer, audience, allowed client, or token type | Fail closed; no capability call or credentials in output |
| Real API token used at MCP / real MCP token used at API | Both denied under their separate audience/client boundaries |
| Valid token from an identity-only foreign environment realm | Denied despite the shared canonical MCP resource URL |
| Valid MCP token without OAuth read scope | 403 `insufficient_scope`; do not accept the token only because its audience is correct |
| Membership/action revoked between two calls | Subsequent call reflects current database authority with the same still-valid token; restore test fixture safely |
| Concurrent operator/viewer or tenant selections | No request-context, connection-pool, list-cache, or output leakage; preserve relevant P02 pool-isolation tests |
| Forged auth/tenant/actions in arguments or protocol `_meta` | Rejected/ignored as non-authoritative; cannot widen the trusted context |
| Approval attempt | No approval tool or allowed approval action; direct unknown-tool request fails without effects |
| Wrong PKCE verifier or missing challenge; callback state/issuer mismatch; unregistered redirect | Authentication does not complete; no token accepted or credential disclosed |
| Foreign Origin, metadata issuer mismatch, unknown metadata path, protocol/header mismatch | Correct safe denial with no Next fallback or application invocation |
| Fault/recovery | Bounded identity/dependency failure and recovery preserve the original P02 behavior; teardown/restoration failure fails the scenario |

Use real Keycloak flows/tokens for the positive journey, audience separation, scope issuance, and foreign-issuer integration cases. Isolated signing keys/clocks and fake dependencies are appropriate for focused verifier/parser tests; label them as test-only evidence and never weaken the deployed verifier. Disable automatic OAuth reauthorization for invalid-token probes when necessary so an interactive retry does not hide the rejection.

### 9.3 Observability and leakage checks

Extend existing OTel and structured logging at the MCP boundary. Correlate a real authenticated call with `customer_service.GetContact`, the selected environment, source/release, safe tool/method name, and bounded auth/authz outcome. Reuse request cancellation/deadlines and the current trace propagation.

Export the span through the existing local collector fixture and retain sanitized correlation evidence. This proves P03 instrumentation, not complete P05 LGTM ingestion, durable audit, or model usage. Model mode is `none` / `not_executed`.

Do not capture Authorization, cookies, raw JWT claims, OAuth query strings, passwords, codes, verifier/state, contact email, request/response bodies, or full SDK error dumps in logs/traces/evidence. Do not use arbitrary contact/tenant/branch identifiers as unrestricted metric labels. Check logs, collector output, client/browser artifacts, and reports for leaks. Ensure error/result/list caches cannot disclose another principal's data.

## 10. Implementation sequence and file responsibilities

Execute dependency-ready tasks with early checks. The exact internal filenames may follow the checkout; preserve these ownership boundaries and report any necessary path adjustment.

| Task | Change and likely paths | Verify before proceeding |
| --- | --- | --- |
| T01 — Recover and record | Preflight, source/evidence review, branch/conventions; status and ADR-0004/0005 amendments; version/profile lock | Correct base/ancestry, scope and prior deferrals; minimal compile of pinned SDK APIs; decisions separated from verification |
| T02 — Identity and discovery | `internal/platform/environment/`, `internal/platform/identity/`, `ops/rdv2seed/`, environment records, entry metadata routes | Seed creates only owned MCP objects; repeat is idempotent; exact metadata/issuer/audience/scopes/redirect; existing browser login unchanged |
| T03 — Shared adapter and contracts | New small `apps/api/internal/mcpapi/` package, composition root/router, `contracts/mcp/`, existing facade/authz | Shared service invocation, protocol/schema/error checks, no forbidden imports, per-request auth/context, known denial behavior |
| T04 — Real client and edge proof | Focused `tests/mcp/` client/integration code, existing Playwright fixture integration, `tests/entry/` | Complete token-free → discovery → PKCE → discover/list/call journey over trusted TLS; policy and header/route negatives |
| T05 — Enforce the contract | `Makefile`, `ops/rdv2.sh`, contract/parity fixtures, generation checks, required lint build-tag coverage | `check-contracts` catches representative violations, published schemas agree, generated output set clean, test failures propagate |
| T06 — Regressions and evidence | Existing smoke/integration/browser tests, collector assertions, `ops/evidence/p03-evidence.sh` | Retained P02 environment upgrades without data loss; fresh task-owned environment works; required negative matrix, full check, no leaks |
| T07 — Review and handoff | Affected docs, CHANGELOG, execution status/evidence/traceability, pt-BR report | Every P03 acceptance item has attributable evidence or an explicit blocker; final diff is surgical; P04 remains unstarted |

Contracts/ADRs must be agreed within the implementation before dependent code, but ordinary choices already defined here do not require repeated permission. Parallel tasks must not edit the same contracts/lockfiles or mutate the same selected environment simultaneously.

Do not add a database migration unless a concrete P03 requirement cannot be met with the existing schema. OAuth client/scopes/mapper seeding is not an excuse to rebuild the realm or product memberships. Preserve the P02 upgrade/recovery path.

## 11. Commands, acceptance, and correction loop

### 11.1 Command contract

Retain `make help`, `doctor`, `bootstrap`, `trust`, `hooks`, `generate`, `check-generated`, `check-conventions`, `check`, `build`, `up`, `migrate`, `seed`, `status`, `smoke`, `test-integration`, `test-entry`, `test-e2e`, `logs`, and `down`. Do not rename working entrypoints or advertise later cloud commands as implemented.

Add only thin targets for:

| New target | Responsibility |
| --- | --- |
| `make check-contracts` | OAS/MCP/schema/policy/mapping checks and focused fixture enforcement; included in `make check` |
| `make test-mcp ENV=<id>` | Complete real-client/browser OAuth journey plus focused MCP/edge/parity integration assertions against the selected built runtime |
| `ops/evidence/p03-evidence.sh <env-id>` | Reproducible ordered capture of the applicable P03 acceptance procedure, using existing conventions and preserving command exit codes |

The new targets are requirements, not commands claimed to exist at the inspected baseline. Reuse existing lower-level wrappers. Add new test build tags to the tagged lint/compile coverage so MCP integration code cannot evade `make check`.

A representative execution order, after adapting the environment to its inspected state, is:

```bash
make doctor
make hooks
make bootstrap ENV=local-dev
make generate
make check-generated
make check-contracts
make check
make build
make up ENV=local-dev
make seed ENV=local-dev SEED_FOREIGN=1
make status ENV=local-dev
make smoke ENV=local-dev
make test-entry ENV=local-dev
make test-mcp ENV=local-dev
make test-integration ENV=local-dev
make test-e2e ENV=local-dev
make check-conventions
```

Run `make trust` only through the existing explicit trust procedure when trust is absent; never bypass certificate checks. Preserve the P02 environment before testing and verify it remains usable afterward. Use a separate newly owned local fixture, such as `local-p03-verify`, for the fresh-storage path; do not erase an existing volume to simulate freshness. Port 8443 is selected sequentially, with environment/version identity checked at each switch. This is not evidence of P06 automatic preview lifecycle.

Bind final evidence to the actual build/source identity. If source changes after a build/check, rebuild and rerun affected gates. A later documentation-only commit must be identified as such rather than claiming all runtime checks ran on it. Use existing build provenance and shell-boundary protections; do not interpolate untrusted refs into shell source.

### 11.2 Acceptance matrix

All P03 gates below are mandatory within their stated local scope. Keep older Axx/WS-Axx IDs intact; these are new prompt-local IDs.

| ID | Required proof | Commands / retained evidence | Roadmap mapping |
| --- | --- | --- | --- |
| P03-A01 | Verified P02 baseline recovered, current refs/changes inspected, decisions/limits recorded; accepted remote-protection deferral preserved | Preflight, ADR amendments, exact base/head, current source links | WS-A13 |
| P03-A02 | Released SDK/server/client pinned, compile compatibility, declared/actual protocol agrees with modern profile | Dependency/profile record, SDK compile test, sanitized wire/version assertion | WS-A04 |
| P03-A03 | MCP registration is public, PKCE-enforced, exact-redirect and audience-scoped; seeding repeats safely without modifying browser identity or existing data | `make seed`, redacted registration/scopes readback, before/after ownership checks | WS-A03, WS-A08 |
| P03-A04 | PRM, RFC 8414 alias, native OIDC, token/JWKS/authorization URLs and S256 are correct through TLS; unknown metadata never becomes Next HTML | Metadata assertions in `test-mcp`/`smoke` and route matrix | WS-A04 |
| P03-A05 | Real token-free client completes discovery and browser Code+PKCE, includes resource twice, validates state/issuer, then discovers/lists/calls | `make test-mcp`, ordered sanitized milestone report; real SDK versions and callback topology | WS-A04 |
| P03-A06 | Separate token boundaries; wrong credentials/client/type/issuer/audience/scope denied, including genuine API↔MCP and foreign-environment tokens | Verifier units plus live negative matrix; expected HTTP challenges | WS-A03, WS-A04 |
| P03-A07 | Same capability/persistence serves HTTP and MCP; policy, concealment, tenant selection, listing, sensitive projection, revocation and request isolation hold | Integration/parity fixtures, schema-valid results, relevant pool/race tests | WS-A02, WS-A03, WS-A04 |
| P03-A08 | One read tool only; guessed/forged approval or authority inputs cannot widen access | Real listing and direct-call negatives; capability/import checks | WS-A04 |
| P03-A09 | Modern headers/metadata, methods, versions and safe errors survive the real entry; origin checks and request limits enforced before use case | `test-mcp`, `test-entry`, protocol/method negative matrix | WS-A02, WS-A04 |
| P03-A10 | HTTP/OAS and MCP dialect mapping, runtime input/output validation, error semantics and published schema agreement enforced | `make check-contracts`, shared fixtures, SDK `tools/list` schema comparison | WS-A02, WS-A04 |
| P03-A11 | Generated Go/TS outputs are deterministic and complete; checks fail on representative invalid contract/output fixtures | `make generate`, `make check-generated`, negative enforcement evidence | WS-A02 |
| P03-A12 | Existing P01/P02 HTTP, browser login/logout/refresh, header trust, readiness, source identity and policy paths remain valid | `smoke`, `test-entry`, `test-integration`, `test-e2e` against built runtime | WS-A01, WS-A03 |
| P03-A13 | Retained P02 storage upgrades idempotently and a distinct fresh fixture starts/authenticates/calls successfully | P03 evidence on retained and fresh environment IDs, ownership/data comparison, recovery checks | WS-A01, WS-A08 |
| P03-A14 | Real MCP→application trace correlated through the local collector; outputs/logs/traces/evidence do not leak credentials or forbidden fields | Collector span assertions and redaction review; model mode `none` | WS-A07 |
| P03-A15 | Complete `make check` on attributable P03 source, including vulnerability, normal/tagged lint, contract and architecture checks; convention checks remain meaningful | Command exits; CI/external run URLs and tested SHA when needed; no skipped gate counted as pass | WS-A02, WS-A13 |
| P03-A16 | All affected documentation and CHANGELOG current; pt-BR report maps every gate; running resources and remaining limitations explicit | Final diff review, status/evidence-index/traceability, report and reproducible demo | WS-A13 |

`WS-A04` still has later integration/remote obligations in P04–P06/P08. Passing this local contribution does not certify complete `v0.1.0`, every MCP host, GCP, or authorization-server features excluded above.

### 11.3 Failure and warning loop

For every meaningful command, capture the command, target, source identity, exit code, stdout/stderr, and a sanitized result. Read warnings even when the command exits zero. Keep the original failure evidence and the corrected result.

Classify each finding as introduced/regression, pre-existing unrelated, external access/dependency, or explicitly deferred scope with its owning prompt. Reproduce concrete defects with a focused assertion, fix the cause surgically, then rerun the affected check and necessary regression. Do not hide findings with broad lint ignores, dependency downgrades without analysis, relaxed auth, insecure TLS, arbitrary retries, or edited expected outputs.

Evidence scripts must preserve failing exit codes through subprocesses, pipelines, `tee`, and formatting. A failed fixture restoration fails the scenario. Add a focused failure-propagation check if the new wrapper introduces a new path; reuse the P01 evidence-harness lessons rather than repeating its defects.

If `govulncheck` is denied by sandbox egress, finish useful local work and obtain the complete check through an authorized capable runner on the exact P03 source. Record tested SHA separately from workflow-helper SHA. Do not use P02's green check as evidence for new MCP dependencies. If no such check can run, P03 is `implemented`/`blocked`, not `verified`.

Stop the dependent action for a real security/contract contradiction, unidentified ownership, inaccessible mandatory input, incompatible pinned runtime, or evidence of credential leakage. Explain the exact blocker and smallest next action. Do not make the repository public, enable a paid plan, alter unrelated settings, or change deployment scope to clear a gate. Once mandatory evidence passes, stop optional expansion and finish handoff.

## 12. Evidence, documentation, and handoff

Keep sanitized evidence under `artifacts/evidence/v0.1.0/RDV2-WS-P03/<environment-id>/`; use `repository/` for checks without a runtime. Keep raw secret-bearing diagnostics and fixture credentials in the established ignored private area. Do not copy historical reports just to create new evidence volume.

Each evidence manifest records prompt/revision, timestamp and timezone, base/head or explicit dirty-tree identity, environment ID/kind, runtime `local`, release/image/source identifiers, contract/profile/SDK/client versions, model mode, command/exits, expected/observed outcomes, and artifact paths. A local image ID is not a published registry digest. Retained samples redact sensitive values even when the tested operator may read them. Compare values/projections in memory and retain presence/absence/equality assertions; do not store contact email in evidence.

Update only affected README/access/testing instructions, contracts/identity/version/profile documents, ADR amendments, environment route/status records, capability-extension playbook, CHANGELOG, delivery traceability, execution status, and evidence index. Replace P03-specific stale claims such as “MCP reserved/not implemented” where the feature now works. Preserve historical P01/P02 evidence and explicitly pending P04–P08 behavior.

Write `artifacts/evidence/v0.1.0/RDV2-WS-P03/RELATORIO-P03.md` in pt-BR. The final owner handoff must stand on its own and include:

1. State (`implemented`, `verified`, or `blocked`), prompt revision, exact source/build identities, and changes with reasons.
2. SDK/client/protocol profile, URLs/registered client, chosen audience/scopes, and the Keycloak resource-indicator limitation.
3. The reproducible real discovery→PKCE→discover/list/call demonstration and representative denials.
4. P03-A01–A16 matrix with commands, exit codes, evidence links, failures fixed, warnings assessed, and outstanding blockers.
5. HTTP/MCP policy/schema/error mapping and what remains outside the verified claim.
6. Changed files, affected docs/ADRs, CHANGELOG, branch/PR/check state, and the existing remote-protection deferral.
7. Running processes, callbacks/listeners, environment IDs, volumes/images/worktrees, evidence location, and the next exact action. P04 has not started.

Keep branches, volumes, images, source changes, and required evidence. `make down ENV=<id>` may stop the selected owned runtime while preserving its data. Optional destructive cleanup is not an acceptance gate: list exact candidates and sizes separately, and request explicit approval only after delivery if cleanup is actually proposed. No `git clean`, `reset --hard`, prune, volume removal, broad recursive deletion, or automatic branch deletion.

## 13. Source and reference register

Reviewed for this refinement on 2026-12-06. Repository paths below are canonical; numeric prefixes in attached copies are not repository paths. Public specifications and SDK source establish requirements/capabilities, not completed RDV2 tests. Recheck release/security compatibility at execution without silently adopting `latest`.

### 13.1 Project sources and provenance

- Repository baseline: <https://github.com/guiofsaints/rdv2-lab/tree/9a33641fa4c1a56c2caae7ca51d859ac92ea0e1f>.
- Latest observed integration: <https://github.com/guiofsaints/rdv2-lab/pull/4> and <https://github.com/guiofsaints/rdv2-lab/pull/4#issuecomment-7459013980>.
- PR #4 main-push conventions check: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47660777837>. This is not a claim that the full product test suite ran at that documentation head.
- Historical complete checks: <https://github.com/guiofsaints/rdv2-lab/actions/runs/47582551395>, <https://github.com/guiofsaints/rdv2-lab/actions/runs/47629333594>, <https://github.com/guiofsaints/rdv2-lab/actions/runs/47658007075>.
- Guided Engineering and scope: `ROADMAP.md` §§2–3, 4.4, 7–9; `prompts/RDV2-WS-P02.md`.
- Instruction/workflow/state: `AGENTS.md`, `CONTRIBUTING.md`, `config/repository-conventions.json`, `docs/engineering/playbooks/repository-conventions.md`, `docs/execution/{status,evidence-index}.md`.
- Governing decisions: `docs/architecture/adr/0004-local-tls-and-identity.md` (A2), `0005-shared-api-mcp-contracts.md` (A1/A2), `0013-environment-identity-and-lifecycle.md`, `0014-repository-conventions-and-release-governance.md` (A2).
- Business/security/stack: `docs/architecture/{contracts,identity-and-security,technology-stack,monorepo}.md`; `docs/reference/version-policy.md`; `config/versions.lock.yaml`.
- HTTP and capability: `contracts/http/openapi.yaml`; `apps/api/internal/httpapi/{auth,identity,router}.go`; `capabilities/customer-service/public.go`; `capabilities/customer-service/application/service.go`; `internal/platform/{identity,authz}/`.
- Runtime and fixtures: `platform/entry/nginx.conf`, `platform/local/compose.yaml`, `config/environments/`, `ops/rdv2seed/main.go`, `tests/e2e/fixtures.ts`, `tests/entry/`, `tests/integration/`, `Makefile`, `ops/rdv2.sh`.

### 13.2 Pinned MCP sources

| Source | URL / purpose |
| --- | --- |
| Go SDK released tag | <https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.9.0> — selected stable release and hardening changes |
| Go version/module | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/go.mod> — actual minimum/tool dependencies |
| Client/profile implementation | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/mcp/client.go> — profile preference, discovery/fallback and result access |
| Streamable implementation | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/mcp/streamable.go> — stateless transport/options and HTTP behavior |
| Tools/server implementation | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/mcp/server.go> and <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/mcp/tool.go> — schemas, typed handlers, safe error integration |
| Dispatch and version selection | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/mcp/shared.go> — middleware types and pinned version-selection behavior |
| OAuth client implementation | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/auth/authorization_code.go> — registered client, PKCE/resource/state/issuer flow |
| Bearer middleware | <https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.0/auth/auth.go> — verifier integration and challenge/error behavior |
| Versioned API documentation | <https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk@v1.9.0/mcp> and <https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk@v1.9.0/auth> |
| Released protocol | <https://github.com/modelcontextprotocol/modelcontextprotocol/releases/tag/2026-07-28> |
| Version agreement | <https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning> |
| Streamable HTTP | <https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http> |
| Tools/schema/errors | <https://modelcontextprotocol.io/specification/2026-07-28/server/tools> |
| Capability-list caching | <https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/caching> — credential-aware cache scope and TTL |
| OAuth profile | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization> |
| Discovery | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery> |
| Registered client choice | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration> |
| Authorization security | <https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations> |
| SDK conceptual guide | <https://go.sdk.modelcontextprotocol.io/protocol/> — supporting guide; verify examples against the tag and normative profile |

### 13.3 HTTP, OAuth, identity, schemas, and tooling

| Source | URL / use |
| --- | --- |
| HTTP semantics | <https://www.rfc-editor.org/rfc/rfc9110.html> — methods, status, headers and content semantics |
| HTTP Problem Details | <https://www.rfc-editor.org/rfc/rfc9457.html> — existing HTTP error contract; supersedes RFC 7807 |
| Bearer tokens | <https://www.rfc-editor.org/rfc/rfc6750.html> — challenges and invalid-token/insufficient-scope distinctions |
| PKCE | <https://www.rfc-editor.org/rfc/rfc7636.html> — challenge/verifier binding |
| Native/loopback clients | <https://www.rfc-editor.org/rfc/rfc8252.html> — loopback redirect and external-browser guidance |
| AS metadata | <https://www.rfc-editor.org/rfc/rfc8414.html> — path-aware well-known discovery and issuer validation |
| Resource indicators | <https://www.rfc-editor.org/rfc/rfc8707.html> — client resource parameter; distinguish AS enforcement from audience mapping |
| Callback issuer | <https://www.rfc-editor.org/rfc/rfc9207.html> — authorization-response issuer identification |
| OAuth security BCP | <https://www.rfc-editor.org/rfc/rfc9700.html> — current OAuth security requirements |
| Protected resource metadata | <https://www.rfc-editor.org/rfc/rfc9728.html> — metadata, path insertion and challenge linkage |
| OIDC Discovery | <https://openid.net/specs/openid-connect-discovery-1_0.html> — Keycloak metadata validation |
| Keycloak MCP guide | <https://www.keycloak.org/securing-apps/mcp-authz-server> — explicit audience-mapper alternative and experimental resource-indicator distinction; current guide is not proof of pinned runtime behavior |
| Keycloak edge/hostname | <https://www.keycloak.org/server/reverseproxy> and <https://www.keycloak.org/server/hostname> — trusted proxy configuration and metadata routing |
| Nginx proxy module | <https://nginx.org/en/docs/http/ngx_http_proxy_module.html> — header inheritance, buffering, timeouts and proxy behavior |
| OpenAPI 3.0.3 | <https://spec.openapis.org/oas/v3.0.3.html> — retained canonical wire schema dialect |
| JSON Schema 2020-12 | <https://json-schema.org/draft/2020-12> — selected MCP schema dialect |
| Existing generators | <https://github.com/oapi-codegen/oapi-codegen> and <https://openapi-ts.dev/> — preserve the repository's exact locked releases |
| Browser test tooling | <https://playwright.dev/docs/test-intro> — reuse the locked browser harness, not a new identity implementation |
| OTel Go | <https://opentelemetry.io/docs/languages/go/instrumentation/> — reuse existing instrumentation and propagation |
| Standards index | <https://standards.rest/> — reference index only; underlying normative specifications and accepted ADRs govern |

Do not assume every entry in Standards.REST is adopted, or that an SDK example proves a correct issuer/resource URL. This prompt selects a small explicit standards profile and requires live evidence at the boundaries where it matters.