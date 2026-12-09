# Risks, inputs, and decisions

**Status:** specification; account access and deployment outcomes remain unverified. Use the [business context](../product/business-context.md), [study profile](../platform/gcp-study-profile.md), [acceptance matrix](acceptance.md), and [source register](../reference/sources.md) together.

## Resolved scope and deliberate revisions

The owner requested a new `rdv2` project and private repository, a disposable owner-only study, local Docker/GitHub/GCP CLI operation, and destruction support. No existing repository or public domain is required. The latest instruction is to complete the agreed scope as soon as possible without compromising quality, with no deadline or fixed duration target. These are confirmed intentions, not proof that accounts or CLIs are authenticated.

The current study baseline deliberately replaces the earlier production-oriented managed PostgreSQL recommendation with one self-hosted PostgreSQL PVC. It uses the development LGTM bundle. Both choices accept downtime and a shared failure boundary; neither establishes production readiness. Strict local-CA HTTPS remains required. The CA root private key stays local.

## Business decisions still open

These do not block synthetic study deployment.

| ID | Ambiguity | Treatment |
| --- | --- | --- |
| OPEN001 | MRR versus accumulated/annual revenue. [SRC-M p. 1; SRC-O p. 1] | Preserve both statements; do not infer pricing or invoicing rules. |
| OPEN002 | March/Q1 availability versus April public reveal. [SRC-O pp. 1–2] | Separate readiness, beta, sale, and announcement. |
| OPEN003 | TOTVS-first versus RD leads/former-customers-first. [SRC-O pp. 1, 3] | Leave commercial audience selection open. |
| OPEN004 | Mandatory screen per capability versus conversation-first. [SRC-A; SRC-M p. 1] | Deliver the minimal conversation/approval interface. |
| OPEN005 | Any-stack ambition versus deferred agnostic journey. [SRC-A] | Defer external CRM connectors; label fixtures. |

## Inputs required before the affected operation

Resolve authenticated identities, repository ownership/collisions, a valid new project ID, billing association, required permissions, organization policies, APIs, quotas, and region availability before provisioning. Record selected locations and current rates; proposed locations are assumptions until checked.

Complete local CA trust and verify issuer, audience, certificate names, and internal backchannel before authenticated acceptance. Missing trust is not permission for HTTP authorization or TLS-verification bypass.

Resolve ADC/workload identity, available Vertex model, model location, and access before live inference. A mock pass cannot substitute for this evidence. Follow [input resolution rules](../../PROJECT_INPUTS.md).

No numeric spending cap was supplied. Its absence is not an invented approval requirement, approved budget, or configured alert. Record the finite resource estimate and limits. An owner-specified alert threshold is needed before creating that alert. Customer SLOs and commercial decisions remain future inputs.

## Risk register

| Risk | Mitigation and required evidence |
| --- | --- |
| All services share one failure boundary | Accept study downtime; demonstrate restart/recovery and document what is lost. Production needs a separate topology decision. |
| Late integration or missing authentication causes avoidable rework | Test sign-in, MCP authorization, private access, and live model access early; report exact blockers and continue dependency-ready work. |
| Chart defaults silently add HA replicas or dependencies | Render manifests, pin values, and check actual resource requests against the fixed envelope before apply. |
| Wrong-project destruction | Match project ID, number, ownership record, and inventory; delete only after owner invocation. Export evidence first and verify residual resources afterward. |
| Mutable SDK/chart/image behavior | Lock versions/digests and exercise protocol and release contracts. An untested version change invalidates prior compatibility evidence. |
| Outbox worker scales down during delivery | KEDA counts pending and leased/in-flight work. Test lease-expiry recovery and duplicate dispatch with stable workflow identity. Keep the Temporal worker running; do not add its scaler. |
| Durable engine and business state diverge | PostgreSQL owns business state, Temporal owns orchestration only ([ADR-0006 A2](../architecture/adr/0006-durable-workflow-and-outbox.md)); the outbox claims with a lease and fencing token, spends one attempt per claim, and dead-letters exhausted commands without sending; a start is acknowledged only after its accepted run is recorded, and a spent start the engine accepted is settled, not discarded ([ADR-0006 A3](../architecture/adr/0006-durable-workflow-and-outbox.md)); `make reconcile-execution` finds the execution by exact ID, records a terminal failure only for a verifiably closed run (typed status) and refuses running, paused, unknown, mismatched or unverifiable ones. Evidence: P04-A04..A06, A15, P04-C02..C05. |
| Workflow history leaks sensitive data | Workflow inputs carry IDs only; a sentinel scan of decoded history payloads, logs, traces and evidence is part of `make test-workflows` (P04-A21). |
| Engine traffic is plaintext gRPC on the private Compose network | Accepted for the local study only: `workflow`/`workflow-db` networks are internal, no port is published, API and web are on neither network; TLS/mTLS for the engine is a P07/P08 cloud decision. |
| Model spend or delayed billing obscures cost | Bound calls/retries, record live usage separately from fixtures, timestamp estimates, and distinguish them from later actual billing. |
| Shared operator account with a password only, and a public Keycloak admin host (owner decision 2026-12-09, [ADR-0015 A1](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md#amendment-a1--rdv2-ws-p07-2026-12-09-password-only-operator-login-and-a-public-keycloak-admin-host)) | Accepted by the owner for the test period: whoever holds the shared password can change what the cluster runs and administer the operator realm. Kept: edge rate limit, temporary lockout on both realms, 14-character minimum, an unshared random password for `master`, no `master` role for realm users, synthetic data only. Reversal is a Git change plus `ops/gcp/identity-admin.sh` (rotate or demote `demo`, default required actions, `iap.enabled: true`). |
| Residual exposure of the cloud study after the independent review (2026-12-09, [review record](../../artifacts/evidence/v0.1.0/RDV2-WS-P07/review/README.md), [ADR-0015 A2](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md#amendment-a2--rdv2-ws-p07-2026-12-09-corrections-after-the-independent-review)) | Known and not removed in P07, each a P08 obligation before application environments exist: the Temporal UI admits any user of the operator realm (read-only for all); a namespace that carries the edge label can attach a route for any host of the zone, so the environment reconciler must be the only writer of that label; `external-secrets` and `keda` have no NetworkPolicy; the tools' own logs take the client address from a header a client can prefix (the load balancer log is the reference); the gcloud release, the BuildKit image and the SBOM scanner of the publication job are not pinned; the registry cleanup stays a dry run until a published candidate shows that no child of a kept index is listed; no secret rotation and no `destroy-study` run has been exercised. |
| `main` is not a protected branch on the repository host (plan limit, owner decision 2026-12-06) | Fast-forward only is a convention checked in CI and before each integration, not enforced by GitHub. Publishing is still bound to `refs/heads/main` and the exact workflow path by the workload identity condition, and a candidate names the revision it was built from. |
| Zero dispatcher replicas are mistaken for zero cost | Inventory persistent compute, storage, networking, and services; verify cleanup instead of relying on autoscaling claims. |

## Closure discipline

Label each result as assumption, observed evidence, blocked, or deferred. Passing source review does not prove runtime behavior. Missing mandatory evidence remains visible in [acceptance](acceptance.md); the priority to finish promptly never authorizes weakening controls or omitting required evidence.
