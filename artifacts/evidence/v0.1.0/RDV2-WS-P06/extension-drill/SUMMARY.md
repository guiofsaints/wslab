# RDV2-WS-P06 capability-extension drill (P06-A25)

- Date: 2026-12-08. Clone `/tmp/rdv2-onboarding` (see `../onboarding/`), local branch
  `feat/rdv2-ws-p06-extension-drill` (not pushed), commit
  `eb3e2bf1217e8232a68e2930010c8e98ee84358a` on parent
  `970417289518a047a9ee83cf5351b2da04ed4ea1`.
- Patch: `0001-feat-api-add-the-contact-card-read-for-the-extension.patch`; replay with
  `reproduce.sh`. Release `local-5a41933b6888` (`build.env`), environment `local-dev`.
- Commands, exit codes and durations: `commands.tsv`; output: `logs/`.

## What was added through the documented extension path

- Contract first: `GET /api/v1/contacts/{contactId}/card` in `contracts/http/openapi.yaml`;
  MCP tool `contacts_card` with input/output schemas, fixtures and profile entry under
  `contracts/mcp/`; `contracts/check.go` tool and path registries.
- One capability use case `GetContactCard` in `capabilities/customer-service` (application,
  domain, public facade) shared by the HTTP and MCP adapters; no duplicated business logic.
- Generated code refreshed with `make generate` (Go server, TypeScript client).
- Unit tests for the use case and both adapters; live test `TestContactCardExtensionDrill`.

## Verification

| Step | Exit |
| --- | --- |
| `make check-contracts` before the checklist was followed (step 02a) | 2, expected: the drill showed that `contracts/check.go` must be updated too (finding E1) |
| `make generate`, `make check-contracts`, `make check-generated` | 0 |
| `go vet` (plain and tagged), `go test ./...`, focused `-run Card` tests | 0 |
| golangci-lint on changed packages and MCP tests, prettier, `pnpm typecheck` | 0 |
| commit with hooks, `make check-conventions` | 0 |
| `make build`, `make up`, `make seed`, `/version` reports `local-5a41933b6888` | 0 |
| live `TestContactCardExtensionDrill` (real HTTP + real MCP client, allowed / not found / forbidden) | 0 |
| `make smoke`, full `make test-mcp` | 0 |
| `make down ENV=local-dev`, access switched back to preview A | 0 |

Telemetry (`telemetry/tempo-search-counts.tsv`): 14 `customer_service.GetContactCard`
traces in `rdv2.local-dev` at version `local-5a41933b6888`: 8 through the MCP tool and 6
through the HTTP route; authorization outcomes allowed 5, not_found 7, action_forbidden 2.

## Documentation findings (fixed in the branch)

- E1: the capability guide did not name the `Tool*` constants, `ToolPolicy` and the
  `OpenAPIPaths`/`CommandPaths` registries in `contracts/check.go`.
- E2: tests that pin the `tools/list` result must be updated with a new tool.
- E3: README "extending" covered HTTP only; it now covers the capability facade and MCP.
- E4: local-foundation.md extension steps now include the MCP contract, `check.go` and the
  full verification list including `make access`.
- E5: single live tests run with `ENV=<id> ./ops/rdv2.sh test-mcp -run '^TestName$'`.

The drill branch is evidence only; it is not part of the P06 delivery.
