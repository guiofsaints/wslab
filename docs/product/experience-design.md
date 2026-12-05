# Reference experience and design

**Status:** specification for the disposable `rdv2` study. See the [business context](business-context.md), [GCP study profile](../platform/gcp-study-profile.md), and [acceptance matrix](../delivery/acceptance.md).

## Reference journey

> An authenticated person asks the assistant to inspect a synthetic contact, propose a customer-service follow-up, wait for human approval, and record the approved action.

This technical slice follows the architecture's “Customer service first” direction without committing commercial MVP scope. It demonstrates the foundation and extension path that teams and agents will use later; it is not an implementation of the business product. The other source journeys retain their qualifications. [SRC-A](../reference/sources.md)

## Minimum screen flow

| Surface | Required behavior |
| --- | --- |
| Sign-in | Use the configured identity provider. Show authentication errors without leaking credentials. |
| Workspace | Display the active synthetic tenant and identity; offer a short request input and example request. |
| Proposal | Display the contact, proposed follow-up, intended action, and need for approval. Make fixture provenance visible. |
| Approval | Allow an authorized person to approve or reject the exact persisted proposal. |
| Execution | Show current state, outcome or error, timestamps, execution identifier, and correlated diagnostic links. |

One application is sufficient. A separate portal, visual workflow editor, and full design system are outside scope.

## Web implementation boundary

Use Next.js App Router with React and TypeScript, shadcn/ui and Tailwind. Serve the self-hosted standalone Node application behind the Nginx entry sidecar in the same web pod. Next owns presentation and the public shell; Go owns application data, use cases and authorization. Do not duplicate capability logic in Route Handlers, Server Actions or frontend packages.

Wrap `keycloak-js` in a client-only auth boundary using the registered public client and Code + PKCE S256. Keep access/refresh tokens in memory, initialize once and test callback, refresh and logout. The skeleton uses browser calls to the same-origin Go API; it introduces no Auth.js/BFF session or authenticated SSR. Keep tenant-specific data out of shared response caches and preserve loading/error states while authentication initializes.

## Interaction rules

- Seed two synthetic tenants and suitable test identities to demonstrate isolation, even though the owner is the only actual study user.
- Derive tenant and actor identity on the server. Tenant selectors and tool arguments cannot confer access.
- Present the proposal before execution. Bind approval to its persisted version and contents; changing it requires a fresh approval.
- An agent's tool call cannot satisfy a human-approval requirement. Record the human decision separately from the execution identity.
- Keep execution state on the server so browser refresh, disconnect, or worker restart does not erase the workflow.
- Use explicit pending, waiting-for-approval, rejected, running, completed, and failed presentations consistent with the implementation's state machine.
- Show actionable failures for unavailable models, invalid inputs, denied actions, exhausted budgets, and execution errors. Do not silently convert a failed live call into a successful mock result.

## Mock and live model modes

Deterministic mode supplies reproducible test proposals. Live mode uses the selected Vertex adapter. The interface and evidence must distinguish them. Mock usage must not be presented as real provider usage or spend. A successful mock journey does not verify the live adapter; the acceptance matrix must record their results separately.

The model proposes structured actions. The application validates them and applies permissions, budgets, and approval rules. The model must not generate unrestricted SQL or receive authority to bypass these controls.

## Small reusable design foundation

Create a few reusable components for buttons, inputs, status messages, approval cards, and execution summaries in `packages/ui`. Use shadcn/ui with Tailwind design tokens, explicit package exports/aliases and one pinned primitive family. Select Base UI for this new foundation, consistent with the current shadcn default; Radix remains a supported alternative, not an additional mandatory dependency. Do not mix primitive-specific examples silently. Keep application-specific composition in `apps/web` and use semantic HTML, keyboard navigation, visible focus, readable contrast, and explicit loading/error states.

Use an OpenAPI-generated TypeScript contract and a typed fetch client for Go API calls. UI validation improves feedback but does not replace server validation or authorization. Test reusable components with Vitest/React Testing Library and the authenticated reference journey with Playwright. Resolve compatible runtime/dependency versions together; do not assume every server-rendered feature is covered by unit tests.

Display business outcomes first and diagnostics separately. Exclude secrets, tokens, and unrestricted raw prompts; retain an execution identifier.

## Evidence

Capture the successful mock and live paths, rejection, forbidden access, cross-tenant denial, repeated submission, and resume after interruption. Store sanitized evidence using the [acceptance process](../delivery/acceptance.md). Screenshots alone do not establish server-side enforcement.

Also verify the adoption path: another person or agent can start the local environment, access the private cloud example, reuse a UI building block and follow the documented path to add a capability. Code, comments and technical design documentation are English. Reviews and reports delivered to Gui are pt-BR, including Markdown report files; retain quoted commands and identifiers unchanged.

## Sources

- [Next.js server and client boundaries](https://nextjs.org/docs/app/getting-started/server-and-client-components)
- [shadcn/ui monorepo](https://ui.shadcn.com/docs/monorepo)
- [shadcn Base UI default and supported Radix option](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default)
- [Tailwind with Next.js](https://tailwindcss.com/docs/installation/framework-guides/nextjs)
- [Typed OpenAPI fetch client](https://openapi-ts.dev/openapi-fetch/)
- [Keycloak JavaScript adapter](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Next.js Vitest guide](https://nextjs.org/docs/app/guides/testing/vitest)
- [Next.js Playwright guide](https://nextjs.org/docs/app/guides/testing/playwright)
