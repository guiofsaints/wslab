# Study operations runbooks

These are **implementation contracts**, not implemented commands. Attach timestamped execution evidence. Exception: the local subsets marked **RDV2-WS-P06** below (access selection, ephemeral lifecycle and teardown, backup and restore check) are implemented for the local Compose runtime; their final acceptance runs are pending, so they are not yet verified. Follow the [study profile](../platform/gcp-study-profile.md), [architecture](../architecture/overview.md), [acceptance](../delivery/acceptance.md), and [sources](../reference/sources.md).

## Command surface

| Target | Required behavior |
|---|---|
| `make preflight` | Read-only local/account checks; resolve inputs and report blockers |
| `make up` | Start the local development profile |
| `make check` | Run meaningful local checks and contract tests |
| `make infra-plan` | Validate the bounded cloud plan and attach its cost assumptions |
| `make infra-apply` | Run authorized new-project/state bootstrap if needed, then apply the reviewed foundation |
| `make build` / `make publish` | Build immutable artifacts and publish them to Artifact Registry |
| `make deploy` | Promote recorded digests/configuration through GitOps |
| `make access` | Select a profile, check port ownership, and establish owner-only access |
| `make verify` | Verify the selected runtime identity before recording acceptance results |
| `make rollback` | Revert the desired release without destructive data changes |
| `make backup` / `make restore-check` | Produce and verify a study backup in an isolated restore target |
| `make destroy-plan` / `make destroy-study` | Preview, then perform explicitly requested exact-project teardown |

No target prints secret values, tokens, private keys or raw sensitive payloads. Mutation targets must verify the locked project ID and repository identity before acting.

## 1. Preflight and first deployment

Check CLI identities/tools, certificate tooling, billing, IAM, APIs, quotas and organization restrictions. Resolve the private repository, unique project ID, region/zone and available GA Vertex model. Record versions and cost assumptions. No domain is required.

If an input is missing, complete independent local work and report the exact blocker. Keep the affected acceptance item blocked until evidence exists; do not claim cloud completion from local results. There is no fixed delivery timeline.

Use `make up` and `make check` before cloud deployment. Bootstrap only the new project/state bucket, then apply the foundation. Confirm private nodes, a single bounded node, private application Services and no unintended load balancer. Deploy dependencies in order. Record resource identifiers, digests, the study-created GitHub deploy-key ID/fingerprint, and study release workflow/configuration identifiers for later scoped disposal.

## 2. Access and health

**Local (RDV2-WS-P06):** `make access ENV=<id>` selects which running local environment answers at `https://localhost:8443`. The container `rdv2-access` publishes `127.0.0.1:8443` and forwards TLS unchanged to that environment's entry; the other environments keep running privately, and the command verifies the selected `/version` (environment and release). It never replaces a listener that is not `rdv2-access`. `make up` selects its environment only when nothing running is selected; otherwise run `make access ENV=<id>`. Smoke and test suites refuse to run against another selection. The cloud contract below (`PROFILE=…`, `make verify`) is not implemented.

Use explicit `PROFILE=local` or `PROFILE=gcp-study` for `make access` and `make verify`. Both use port 8443. Check its listener ownership, then stop only the recorded study Compose listener or port-forward when switching. An unknown listener is a blocker, never a reason for a broad process kill. Every forward binds to `127.0.0.1`.

Before verification, compare `/version` profile/project/release identity with direct inspection of the selected Compose project or locked Kubernetes context. A local response cannot satisfy cloud acceptance. Verify browser trust at `https://localhost:8443`, the exact issuer/redirects and the internal trusted JWKS/backchannel path. Do not bypass certificate checks.

Verify API health/version routes and JSON discovery responses at `https://localhost:8443/.well-known/oauth-protected-resource/mcp` and `/auth/realms/rdv2-<env>/.well-known/openid-configuration` (and its RFC 8414 alias `/.well-known/oauth-authorization-server/auth/realms/rdv2-<env>`; `make test-mcp ENV=<id>` runs the full real-client check locally). Test the RFC 8414 alias when required by the selected client; no metadata route may fall through to Next page HTML. Follow the [edge routing contract](../platform/gcp-study-profile.md#private-https-and-identity).

Verify liveness, readiness, authenticated API access and authorized MCP access. Liveness must not depend on external models; readiness checks required dependencies. Health responses expose no sensitive data. Administrative consoles retain authentication and owner-only forwards.

## 3. Deployment and rollback

Publish once and promote the same digest. Record application, migration, workflow, agent/prompt, tool-schema and configuration versions. Run compatible migrations once under a migration identity; never launch destructive schema contraction as part of routine rollback.

For rollback, identify the last accepted release, revert desired state in Git, synchronize Argo CD and verify health plus the business journey. Preserve any worker code needed by in-flight workflows. [Argo CD automated sync](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/) requires rollback to be handled consistently with the declared desired state.

Code rollback does not undo committed data or external effects. Record any compensation separately. The study must use synthetic data and controlled actions.

## 4. Dispatcher restart and zero test

Start with the dispatcher at zero. Commit a business change and outbox record, observe KEDA activation, and verify workflow creation and final completion. Outstanding leased records must continue contributing to the scaler signal. Interrupt the dispatcher after claiming work, let its lease expire and confirm safe retry with the same workflow identity. Verify no duplicate business effect, then observe return to zero after cooldown.

Keep the workflow worker running throughout. Record actual timestamps and replica counts; do not infer zero from a configuration file or claim that the node stopped billing.

## 5. Backup and restore check

Execute the single [coordinated maintenance procedure](../platform/release-and-recovery.md#logical-backup-and-restore). It records and pauses only the study's Argo auto-sync/self-heal and KEDA controls, drains/stops application and migration writers, Keycloak and Temporal Server, verifies quiescence, then dumps the environment's inventoried databases sequentially: `rdv2_app` and `rdv2_identity` (PostgreSQL 18.7), `temporal` and `temporal_visibility` (PostgreSQL 16.16); the names `rdv2_keycloak`, `rdv2_temporal` and `rdv2_temporal_visibility` written here before 2026-12-08 were wrong. A mandatory cleanup/finally path restores recorded replicas and controller settings in dependency order even when dumping fails. Do not disable unrelated applications.

Restore into an isolated temporary PostgreSQL target, using at most the additional 10 GiB PVC. Validate expected schema, synthetic row counts and representative records. Never overwrite the live study database to test restoration. Remove only the explicitly identified temporary target afterward.

This proves logical restore, not PITR, HA or production recovery objectives. Exclude CA root private keys and access tokens from archives; protect dumps/recovery secrets outside Git.

**Local procedure (RDV2-WS-P06, verified locally 2026-12-08):**

1. The environment must be running (both PostgreSQL servers up) and have at least one succeeded execution, which the restore check uses as its known record. `make backup ENV=<id>`. It records the prior service states in a durable maintenance record (lifecycle updates, teardown, expiry and `make up` of that environment are refused meanwhile), stops the entry, drains the outbox, stops web, API, dispatcher, worker, Keycloak and the Temporal server, checks that `pg_stat_activity` shows no client session on either server, dumps the four databases and the roles, and writes `MANIFEST.json` and `COMPLETE` only after every dump succeeded. Output: `artifacts/private/backups/<id>/<bk-id>/` (owner-only).
2. The prior service state is restored at the end, also after a failure. If the process died, run `make backup ENV=<id>` again: it first recovers the source from the maintenance record, keeps the incomplete directory as `<bk-id>.failed` and exits; then run it once more for a new backup. If recovery itself fails, the record stays and lifecycle mutation stays refused; fix the cause and repeat.
3. `make restore-check BACKUP=artifacts/private/backups/<id>/<bk-id>` (the backup directory). It refuses an incomplete, corrupt, missing or foreign backup and existing restore names, restores into temporary tmpfs-only PostgreSQL 18 and 16 containers on an internal network, compares the recorded expectations, starts a restored Temporal server (its own writes stay in the target) and reads the known closed execution with the Temporal CLI.
4. It then removes only the containers and network it registered; the record (`result.json`, comparison, Temporal output, logs) stays in `artifacts/private/restores/<rst-id>/`. Never point it at a live environment's storage.

## 6. Incident evidence and cost checks

Capture release ID, execution ID, relevant trace IDs, sanitized logs, pod events and outstanding outbox state. Correlate API, MCP, workflow and tool activity in the development LGTM backend. Check the durable audit and consumption records independently of sampled telemetry.

Locally (P05): open Grafana at `http://127.0.0.1:3300` (since P06 the environment's allocated port, printed by `make status`; user `rdv2-admin`, password file `artifacts/private/environments/<id>/secrets/grafana_admin_password`), dashboard *RDV2 / Reference journey*, and enter the execution ID; follow the [investigation steps](../platform/observability-and-finops.md#implemented-locally-in-rdv2-ws-p05-2026-12-07). If the collector is down, the journey continues: restart it with `./ops/rdv2.sh compose up -d --wait --no-deps otel-collector` (ENV selected) and expect a gap, not a replay. A live permit in state `uncertain` (only possible with `vertex` on `main`) blocks every later live admission until an operator records an attributable resolution with the procedure below.

### Resolving an uncertain live permit

The permit becomes `uncertain` when an execution ends while one of its model attempts is reserved or its outcome is unknown: a request may have reached the provider. Do not release it by waiting for the attempt deadline, restarting the database, failing the execution or acquiring a later generation: none of these proves that the process that confirmed the dispatch can no longer send. There is no force option, no SQL procedure and no public API for this.

1. Read the case (read-only): `make live-permit ENV=<id> EXECUTION_ID=<uuid>`. The JSON report shows the permit `generation` and state, the execution state, the bound workflow run and its engine status, each model attempt (`tracked`, the confirming `process` as `host/pid/start-time`, `confirmedAt`, `deadline`, `completion`) and the `requiredResolution`.
2. Make the run and the dispatching processes final. The execution must be terminal and its own bound run closed (`COMPLETED`, `FAILED`, `CANCELED`, `TERMINATED` or `TIMED_OUT`; `make reconcile-execution` first if the projection is behind). Every process that confirmed a dispatch must be retired: its container removed, stopped, or restarted after `confirmedAt` (for example after `make up` replaced the worker). A running, paused (`docker pause`) or restarting container is refused, and so is a host name that is not a container ID of this Docker engine.
3. Collect completion evidence when `requiredResolution` is `provider_evidence`: a confirmed attempt has no recorded completion, so the request may have been sent. Look the request up in the provider's request or usage records for the attempt window and keep a reference (ticket, export or log query ID, at most 200 characters, no secrets or payloads). The reference is recorded as operator-supplied and unverified.
4. Resolve: `make resolve-live-permit ENV=<id> EXECUTION_ID=<uuid> GENERATION=<n> RESOLUTION=<requiredResolution> OPERATOR=<name> NOTE="<8-240 characters>" [EVIDENCE_REF=<ref>]`. For an uncertain permit the wrapper gathers a `docker inspect` snapshot of the dispatching containers with the host-clock time it was taken (printed on standard error; a failed Docker or `jq` step stops the procedure; an observation from before the permit became uncertain is refused) and the worker verifies, in one transaction, the binding, environment, execution, generation, closed run, retirement of every confirmed process and the resolution the recorded attempts require:
   - `retired_without_send`: no attempt confirmed a dispatch;
   - `known_completion`: every confirmed attempt has a recorded completion (`succeeded`/`failed` by its owner, or a `late` usage observation);
   - `provider_evidence`: otherwise; `EVIDENCE_REF` is required.
5. Read the outcome. `released` records the resolution, operator, note and the evidence by origin (`machine`: database facts and the engine status the worker verified; `retirement`: the host observation matched to the recorded dispatch identities; `operator`: the reference, `verified: false`) on the permit and an audited `live.permit.resolved` event; reservations, attempts and unknown outcomes stay as recorded. A refusal exits non-zero with a bounded `finding` and changes nothing; fix the cause and repeat. Repeating an accepted resolution with the same resolution, operator and reference reports `already_resolved`; a different repeat is refused (`already_resolved_differently`).

Findings: `execution_absent`, `binding_mismatch`, `no_permit`, `generation_mismatch`, `permit_not_uncertain`, `execution_open`, `no_run`, `workflow_run_mismatch`, `engine_unverified`, `engine_open`, `dispatch_untracked` (an attempt reserved before migration `00006`, or by a worker built before it that still ran during the upgrade, including a reserved or unknown attempt without a recorded dispatch when `00008` ran: its sender is unknown and this procedure cannot resolve it; the permit stays blocked and needs an owner decision), `retirement_unverified`, `dispatch_not_retired`, `retirement_fact_missing`, `retirement_fact_unexpected`, `retirement_observed_before_block`, `resolution_requires_<type>`, `unsupported_resolution`, `evidence_ref_required`, `invalid_*` (input bounds). The procedure is exercised by `make test-maestro` against deterministic fixtures (processes and engine runs simulated in the test, labelled as such); no live permit has been resolved, since no live environment exists before P07.

Compare the current resource inventory with the fixed envelope. Report unexpected disks, load balancers, node count, model calls or retention growth. Billing records can arrive later than the study execution; label estimates and actual charges separately. Never interpret a missing billing row as zero cost.

## 7. Destroy after the study

> **RDV2-WS-P07 (2026-12-09):** the study runs in the owner's **existing** project `tmp-site` (`791811745515`), so the project itself is never deleted. The implemented commands dispose of the RDV2-owned resources only; see [section 9](#9-cloud-study-operator-procedure-rdv2-ws-p07). The text below is the original contract for a dedicated study project, kept as written; its "delete only the locked disposable GCP project" step does not apply to `tmp-site`.

`make destroy-plan` is non-destructive. List the exact project ID/number, resources, state/backups, required exports, recorded GitHub deploy-key ID/fingerprint and study workflow/configuration changes. Reject an unknown project, display-name-only target or environment-lock mismatch.

`make destroy-study` requires an explicit owner request and exact-ID confirmation. Finishing the study never authorizes deletion. Verify local exports first. Disable only the recorded study publication/deployment workflows or study configuration needed to prevent subsequent releases. Validate the repository ID and deploy-key fingerprint, then revoke exactly that recorded key; an already absent key is reported, and a mismatch stops that action. Verify revocation without altering unrelated keys or general test workflows.

Delete only the locked disposable GCP project after warning that its state, secrets and backups will become unavailable. Report pending deletion honestly and verify that the GitHub repository remains intact.

Preserve the private GitHub repository, local source, local evidence and unrelated cloud resources. Do not delete or disable the billing account. Provide a separate optional procedure to remove the project's local CA trust and private material, without affecting other development CAs. Record the final inventory and any remaining costs/resources; do not promise billing has instantly reached zero.

## 8. Local ephemeral lifecycle and teardown (RDV2-WS-P06)

Implemented for the local Compose runtime; passed in the final fresh and retained runs on `064735e`. Decision record: [ADR-0013 A3](../architecture/adr/0013-environment-identity-and-lifecycle.md#amendment-a3--rdv2-ws-p06-2026-12-08-local-lifecycle-ledger-access-and-teardown); command details in the [local foundation guide](../engineering/local-foundation.md#lifecycle-access-and-recovery-p06). Routine preview/staging disposal needs no new approval; it never applies to `main`, committed `local` records, unowned resources, the CA, source, ledger, retained evidence, images or candidates.

- **Create or update:** commit, `make build` on the clean checkout, then `make env-reconcile EVENT=<event.json>`. A refusal by the finite admission exits 75 and creates nothing (`RDV2_MAX_RUNTIMES`, default 3, and 2 GiB available memory); a rejected event exits 4 and is recorded with its reason.
- **Interrupted operation:** `make env-reconcile` without `EVENT` resumes every pending operation from its last persisted step; `go run ./ops/rdv2ctl lifecycle status -id <id>` shows the phase, the operation and its `lastError`.
- **Plan:** `make env-teardown-plan ENV=<id>` lists the incarnation, the resources that will be deleted (recorded identity matches), the resources left in place and the retention destination. It changes nothing.
- **Teardown:** a `close`, `merge`, `branch_delete` or `dispose` event, the expiry runner `make env-expire [EXPIRE_LOOP=1]`, or `make env-teardown ENV=<id> [REASON=<text>]`. The sequence fences the entry, drains within the grace, stops writers, exports and validates the evidence to `artifacts/private/lifecycle/retained/<id>/i<incarnation>/`, then removes only the owned resources. A failed export stops before any deletion. Teardown starts no container, so it does not need the release tags: it also works when the release was retagged or its images are gone from the image store (only `stop`, `exec`, `ps`, `logs` and the export skip that check).
- **Partial failure:** the phase becomes `teardown_blocked` with the residual resources recorded. Resolve the cause (an unowned resource is reported and never removed), then `make env-reconcile` or `make env-teardown ENV=<id>` again; only the remaining resources are removed.
- **Reopen:** only after the phase is `deleted` with no residual; a `reopen` event creates a new incarnation with fresh data and credentials.
- **Backup in progress:** lifecycle events and expiry for that environment are refused or skipped until `make backup ENV=<id>` releases its maintenance record.

## 9. Cloud study operator procedure (RDV2-WS-P07)

Applied on 2026-12-09 with this procedure (sanitized evidence in `artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/SUMMARY.md`). Decision record: [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md). Every command loads `infra/gcp/study/target.lock.json` and refuses to act unless the active gcloud account is `super@platform.rocks` and the API reports project ID `tmp-site` **and** number `791811745515`; the CLI default project is never used. Plans, tfvars, kubeconfig and records stay in `artifacts/private/gcp/` (ignored). Pinned tools: OpenTofu 1.13.11 (provider `hashicorp/google` 8.12.0), Helm 4.3.3, `gke-gcloud-auth-plugin`.

| Step | Command | Effect |
|---|---|---|
| 1. Before-inventory | `make preflight` | Read-only listing of every resource type the module manages; a failed listing aborts (never read as empty). |
| 2. State bucket | `make infra-bootstrap` | Creates or verifies `gs://rdv2-791811745515-tfstate` (UBLA, public access prevention, versioning, owner-token label); a foreign bucket of that name is refused. |
| 3. Plan | `make infra-plan` | Saved plan plus the review policy: refuses foreign projects, deletes/replacements, broad roles, public principals, unknown APIs, name collisions with the before-inventory and any change to the one-node `e2-standard-8` envelope. |
| 4. Apply | `make infra-apply PLAN=<file>` | Applies exactly that reviewed plan; refuses a plan older than 60 minutes. On a project where this apply enables the APIs, Google may refuse the first calls while the enablement propagates (for example IAM `SERVICE_DISABLED`): stop, plan again (only the missing creates remain) and apply that reviewed plan. |
| 5. Idempotence | `make infra-verify` | A second plan must show no changes. |
| 6. Secret values | `ops/gcp/secrets-init.sh` | Adds a first random version to each empty Secret Manager secret (values streamed, never printed or written); `ROTATE=<id>` adds a new version; `IAP_CLIENT=1` reads the IAP OAuth client secret from a hidden prompt. |
| 7. Control plane | `ops/gcp/cluster-bootstrap.sh [REVISION=<ref>]` | Dedicated kubeconfig through the DNS endpoint; read-only Argo CD deploy key (id and fingerprint recorded); Argo CD chart 10.20.6; AppProjects and the root Application. Argo CD then reconciles ESO, KEDA, the edge, identity, observability and the probes. |
| 8. DNS delegation | Owner, Vercel DNS | Four `NS` records for the label `rdv2` in the `tmp.site` zone, with the name servers printed by `tofu output delegation_name_servers`. Nothing else in `tmp.site` changes. |
| 9. Operator users | `ops/gcp/identity-admin.sh USER=<name> GROUP=<group> PASSWORD_FILE=<file>` | Creates or updates a user of realm `rdv2-ops` who signs in with user name and password only (owner decision, ADR-0015 A1): member of exactly `rdv2-operators` (Argo CD admin, Grafana Admin, Temporal UI, administrator of the realm) or `rdv2-viewers` (read-only in Argo CD and Grafana, Temporal UI), with no pending required action and no second factor; the command ends with a password-only login as that user. The password file holds one line generated on the operator device and kept outside Git, for example `openssl rand -base64 30 \| tr -dc 'A-Za-z0-9' \| cut -c1-24 > artifacts/private/gcp/<name>-password.txt`; it is the only place the password is shown, and the same command with a new file rotates it. Without `PASSWORD_FILE` the command leaves the password and only moves an existing user to the group and strips required actions and a second factor; `CHECK=1` reports the user's state and changes nothing. The shared test account is `demo`. After the first operator SSO login is verified in Argo CD, `admin.enabled` is `"false"` in `platform/gcp-study/bootstrap/argocd-values.yaml` and `argocd-initial-admin-secret` is deleted; recovery without the identity provider needs kubectl access to set it back. |
| 10. Keycloak admin console | Argo CD (`rdv2-identity-admin`), then `ops/gcp/identity-admin.sh` | `keycloak-admin.rdv2.tmp.site` routes only `/auth/admin/`, `/auth/realms/master/` and `/auth/resources/`, with Keycloak's own login and no Identity-Aware Proxy (owner decision, ADR-0015 A1). Operators administer the realm at `https://keycloak-admin.rdv2.tmp.site/auth/admin/rdv2-ops/console/` with their own user; the login itself happens on the SSO host. The `master` console (`/auth/admin/master/console/`) is for the master administrator `rdv2-bootstrap-admin` only, whose password is never shared and is copied without printing it, for example `gcloud secrets versions access latest --secret=rdv2-platform-keycloak-bootstrap-admin --project=tmp-site \| Set-Clipboard` in PowerShell. Run `ops/gcp/identity-admin.sh` after the first sync and after any change of the lockout values, required-action defaults or group roles in `platform/gcp-study/components/identity/realm.yaml` (`CHECK=1` reads back): Keycloak does not import an existing realm again, so the script carries those values to the running realm, gives `master` the same temporary lockout and sets the `master` frontend URL to the admin host, because that realm is denied on the SSO host and without it the `master` console stops at "Timeout when waiting for 3rd party check iframe message". To put the host behind IAP again, set `iap.enabled: true` in `platform/gcp-study/components/identity-admin/admin.yaml` and sync it with only `/auth/resources/` routed, check that an anonymous request is redirected to Google sign-in and that the generated backend service reports `iap.enabled`, and only then route the privileged paths. The Google-managed OAuth client needs no client ID or secret and admits organization identities on the `roles/iap.httpsResourceAccessor` allowlist from `infra/gcp/study` (`RDV2_IAP_ADMINS`, default the operator); a custom OAuth client (`IAP_CLIENT=1 ops/gcp/secrets-init.sh`, container `rdv2-platform-iap-oauth`) is needed only for identities outside the organization. |
| 11. Admission ledger | `go run ./ops/rdv2infra ledger -lock infra/gcp/study/target.lock.json -op show\|reserve\|releasing ...` | Reads or changes `gs://rdv2-791811745515-backups/control/admission-ledger.json` with generation preconditions; needs `GOOGLE_OAUTH_ACCESS_TOKEN`. `main` is never released by this path. |

Windows operator device: the scripts run in Git Bash. Smart App Control refuses the unsigned executable that `go run ./ops/rdv2infra` builds ("an Application Control policy has blocked this file"), which stops every script at the target lock. Set `RDV2_INFRA_WSL=<distro>` (for example `Ubuntu`) to build the tool for Linux and run it in that WSL distribution; the Windows policy stays as it is, and no Go installation is needed inside WSL.

Public hosts (all HTTPS with a Google-managed `*.rdv2.tmp.site` certificate, authenticated with user name and password, ADR-0015 A1): `argocd.rdv2.tmp.site` (Argo CD, SSO), `grafana.rdv2.tmp.site` (Grafana, SSO only), `temporal.rdv2.tmp.site` (Temporal UI, SSO, read-only actions), `sso.rdv2.tmp.site` (realm `rdv2-ops` only), `keycloak-admin.rdv2.tmp.site` (admin console and `master` realm only, Keycloak login, step 10). Raw PostgreSQL, Temporal gRPC, OTLP, Prometheus/Loki/Tempo, kubelet, webhooks and the Kubernetes API are not routed. Application hosts are realized in RDV2-WS-P08.

**Candidate publication.** A push to `main` (or a manual dispatch on `main`) runs `.github/workflows/publish-candidate.yml`: `make check`, then a keyless GitHub OIDC exchange accepted only for repository `1485075807`, owner `10600408`, `refs/heads/main`, events `push`/`workflow_dispatch` and this workflow path. Images are pushed once as `main-<sha12>` (immutable tags) with SBOM and max-mode provenance; digests are read back and the `rdv2.release/v1alpha1` descriptor is kept as a run artifact. Validate it with `make check-release RELEASE_VERSION=<version> RELEASE_DESCRIPTOR=<file> PUBLICATION_READY=1`. Publication never deploys or promotes.

**Disposal (owner request only).** `make destroy-plan` is read-only: a saved destroy plan checked by the destroy policy (deletes only, locked project, this study's owner token, `rdv2` names, nothing from the before-inventory) plus the study objects outside state. `make destroy-study PLAN=<reviewed plan> CONFIRM=tmp-site/791811745515/<ownerToken> [EMPTY_BACKUPS=1]` then deletes Argo CD applications, Gateways, routes and PVCs (so their controllers remove load balancer parts and disks), clears the cluster's deletion protection in a separately checked plan, destroys exactly the reviewed address set, compares the after-inventory with the before-inventory and removes the recorded deploy key. It never deletes the project, changes billing, disables APIs or touches `tmp.site` outside the owned child zone; the state bucket and the Vercel `NS` records are left for the owner. Export retained evidence before running it.

