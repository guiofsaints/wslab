# Deployment rendering and offline validation (WSLAB-P06, WSLAB-P07)

Status: implemented and checked offline (P06). In P07 the cloud inputs below
render deployable manifests bound to the published candidate
`main-b825505bf6f3`, and the API server of the study cluster admitted the
`main` and preview renders in a server-side dry run (2026-12-09). Nothing
rendered here was applied, reconciled by Argo CD or scaled by KEDA: the
application rollout is WSLAB-P08.

`ops/wslabdeploy` turns one environment's proposed deployment policy
(`config/deployment/proposed/<kind>.yaml`, `wslab.deployment/v1alpha1`) plus
explicit render inputs into the Kubernetes objects of that environment, and
validates rendered objects offline. It reads no kubeconfig and contacts no
cluster or registry. Code: `internal/platform/deployment/{inputs,render,check}.go`.

```sh
go run ./ops/wslabdeploy render -inputs config/deployment/render-inputs/<kind>.yaml -out <dir>
go run ./ops/wslabdeploy check  -inputs config/deployment/render-inputs/<kind>.yaml -dir <dir>
go run ./ops/wslabdeploy check  -inputs config/deployment/render-inputs/<kind>.yaml   # fresh in-memory render
```

`render` writes `<dir>/<environment-id>.yaml` (one multi-document stream, fixed
object order, sorted keys: byte-identical across runs). `check` exits non-zero
on any schema or policy failure. Rendered output is not committed; the
regression tests render in memory.

## Inputs

`config/deployment/render-inputs/{preview,staging,main}.yaml` (templates) and
`config/deployment/render-inputs/cloud/{main,staging,preview}.yaml` (the
study, see "Cloud inputs" below) (`wslab.render-inputs/v1alpha1`, strict:
unknown fields fail) name:

- `environment.id` / `environment.kind`, which must match the referenced
  environment record and the policy kind; the record must target `gke` with
  namespace `wslab-<id>`;
- `environmentRecord` and `policy`, paths relative to the inputs file;
- `releaseId` (a label-safe value, or `pending`);
- `images`: one `sha256:<64 hex>` digest each for `api`, `web`, `entry` and
  `worker`, with `status: fixture | published`. The dispatcher runs the worker
  image (`/usr/local/bin/dispatcher`) and the migration Job the api image
  (`/usr/local/bin/migrate`); there is no fifth image;
- `cloud`: `gcpProject`, `region`, `registry`
  (`<region>-docker.pkg.dev/<gcpProject>/<repository>`), `postgresHost` and
  `scalerPrincipal` (the read-only KEDA scaler role,
  `database/provisioning/keda-scaler.sql`); for the cloud inputs also
  `clusterDNS` (the kube-dns ClusterIP the entry resolves with), `zone` and
  `cluster` (the Workload Identity cluster of an ephemeral SecretStore). Their
  presence makes the render **stacked** (see below).

The inputs directly under `render-inputs/` are **non-deployable templates**: synthetic fixture
digests (`a1a1…`, `b2b2…`, `c3c3…`, `d4d4…`), `releaseId: pending`, every cloud
value `pending`, and template environment records. Every pending item is
listed in the output header and in the `wslab-environment` ConfigMap
(`render.deployable: "false"`, `render.pending`). While the registry is
pending, image references use `pending.invalid/wslab/...` (`.invalid` never
resolves), so such output cannot pull an image. The renderer never invents a
project ID, registry, host or secret value.

## Cloud inputs (WSLAB-P07)

`render-inputs/cloud/{main,staging,preview}.yaml` bind the materialized
cloud records `config/environments/cloud/*.yaml` (environment ids `main`,
`stg-b825505bf6f3` and `pv-feat-wslab-p07-page-change-805c20bfff`) to the
candidate `main-b825505bf6f3`: the four digests with `status: published`,
project `tmp-site`, region `southamerica-east1`, registry
`southamerica-east1-docker.pkg.dev/tmp-site/wslab`, PostgreSQL host
`wslab-postgres.wslab-<id>.svc.cluster.local` and scaler principal
`wslab_keda_scaler`. They render `deployable: true` with nothing pending
(`TestCloudInputsAreDeployable`), and `ops/wslab.sh render-deployment` /
`check-deployment` include them.

The KEDA scaler principal is a login role with column `SELECT` on
`integration.outbox (environment_id, status)` only, `USAGE` on schema
`integration`, `CONNECT` on `wslab_app`, read-only transactions by default, a
5 s statement timeout and two connections at most
(`database/provisioning/keda-scaler.sql`, `TestScalerPrincipalIsReadOnlyBacklogScope`).

Observed on 2026-12-09 (operator device, study cluster v1.36.4-gke): `kubectl
apply --dry-run=server` admitted the 11 objects of the `main` and preview
renders (rc 0; the preview printed the usual missing
`last-applied-configuration` warning for the namespace Argo CD created). The
staging namespace did not exist, so only its Namespace was admitted and the
namespaced objects returned NotFound, as expected for an environment that
was not created. The controllers were Argo CD 3.6.4, External Secrets 2.15.0
and KEDA 2.21.1; offline schemas stay pinned to Kubernetes 1.35.0.

The renders are byte-identical across runs and checkouts: SHA-256 `9fc831d5…`
(main), `097ec46c…` (staging) and `94752361…` (preview) for the inputs of
2026-12-09 (main was `ed9cb5af…` before its record switched the live model to
`gemini-3.5-flash-lite`; only the embedded record differs). The device's dry run used a Git for Windows checkout (CRLF), which
then embedded the record with CRLF and produced other digests (`40583a06…` for
main) for the same objects; the record is normalized to LF since
(`TestRenderIgnoresCheckoutLineEndings`).

What the render does not include, by design: the environment's data and
identity servers (application PostgreSQL, product Keycloak, Temporal), the
Secret Manager secrets and their ExternalSecrets, the entry TLS leaf, the
HTTPRoute and the application NetworkPolicies. The records and the render fix
their names (Secrets by name and key only); the environment reconciler that
creates them and the application rollout are WSLAB-P08.

## Environment stack (WSLAB-P08, ADR-0015 A5)

A stacked render appends the environment stack from
`internal/platform/deployment/stack.yaml.tmpl` to the workloads, so one file
holds everything the environment owns:

| Object | Ephemeral (`pv-*`, `stg-*`) | `main` |
|---|---|---|
| ServiceAccounts `wslab-data`, `wslab-app`, `wslab-worker` (no token automount) | yes | yes |
| ServiceAccount `wslab-secrets` + SecretStore `gcp-secret-manager` | own | the platform's (adopted) |
| ExternalSecrets from `wslab-<id>-<name>` in Secret Manager | yes | yes |
| ConfigMap `wslab-stack` (internal CA, entry upstreams, provisioning scripts) | yes | yes |
| PostgreSQL 18 StatefulSet + PVC + Service `wslab-postgres`, Jobs `wslab-data-provision` (Sync hook) and `wslab-scaler-provision` (Sync hook, sync-wave 0: after the migration, before the ScaledObject that logs in with it) | 2Gi | 5Gi, `Prune=false,Delete=false` |
| Keycloak Deployment + Service `wslab-keycloak` (`https://<host>/auth`) | yes | yes |
| Temporal tier (PostgreSQL 16, schema/namespace Jobs, frontend `workflow`) | own | `components/temporal-main` (adopted) |
| NetworkPolicies (data, entry, app, clients, telemetry; default-deny and DNS for ephemerals) | yes | yes; `wslab-worker-vertex` egress |
| HTTPRoute `wslab-entry` for `<id>.wslab.tmp.site`, HealthCheckPolicy, GCPBackendPolicy (`wslab-edge`) | yes | yes |

The secret IDs the stack reads are listed by `deployment.StackSecretIDs`; the
lifecycle engine creates them for an ephemeral environment, the study module
for `main`. The internal CA certificate is `config/cloud/internal-ca.pem`
(public; its key stays on the operator device, `ops/gcp/entry-tls.sh`).
Stack objects carry `app.kubernetes.io/managed-by: wslabdeploy-stack`.

## Output (per environment, namespace `wslab-<id>`)

| Object | Notes |
|---|---|
| Namespace `wslab-<id>` | sync-wave -10; not rendered for a stacked `main` |
| ConfigMap `wslab-environment` | the environment record (`environment.yaml`, mounted at `/etc/wslab`), derived scope names (`identity.realm` = `wslab-<id>`, `workflow.namespace` = `wslab-<id>`, `workflow.taskQueue` = `wslab-<id>-followups-v1`, `database.name`), render status |
| TriggerAuthentication `wslab-dispatcher-scaler` | `secretTargetRef` to Secret `wslab-keda-scaler-password` |
| Job `wslab-migrate` | api image, goose with the PostgreSQL session lock (`WSLAB_MIGRATION_LOCK_WAIT=60s`), `backoffLimit: 0`, `restartPolicy: Never`; Argo CD `Sync` hook, sync-wave -1, `BeforeHookCreation` |
| Deployment + Service `wslab-api` | strategy/replicas/grace/progress deadline from policy; readiness `/health/ready`, liveness `/health/live` on port 8080 |
| Deployment `wslab-web` + Service `wslab-entry` | one pod: Next.js (`wslab-web`, port 3000, readiness on the policy path) and the Nginx sidecar (`wslab-entry`, port 8443, exec probe on its loopback `/entry-health`); TLS leaf from Secret `wslab-entry-tls` |
| Deployment `wslab-worker` | replicas 1, RollingUpdate maxSurge 0 / maxUnavailable 1, grace 60 s, exec `worker healthcheck` probes |
| Deployment `wslab-dispatcher` | **no `replicas` and no strategy** (KEDA owns its scale), exec `dispatcher healthcheck` probes |
| ScaledObject `wslab-dispatcher` | min 0 / max 1, PostgreSQL trigger counting this environment's `pending` and `inflight` outbox rows; sync-wave 1, after the scaler principal is provisioned |

Every object carries `app.kubernetes.io/{name,instance,component,part-of,managed-by,version}`,
`dev.wslab.environment.id`, `dev.wslab.environment.kind` and `dev.wslab.release.id`.
Selectors use only the stable `name`/`instance` labels. Services are
`ClusterIP`; no Ingress, LoadBalancer or NodePort exists. Every container has
CPU/memory requests and limits (proposed study values: they must still be
summed against the single-node envelope in P07). Secrets are never rendered:
the Go binaries read passwords from files, so database passwords are mounted
from named Secrets (`wslab-app-runtime-password`, `wslab-migrator-password`, key
`password`) and passed as `*_PASSWORD_FILE` paths. Those Secrets are expected
to be materialized by the cloud secret path (ESO), which the P08 environment
reconciler sets up per environment.

The worker's one-activity limit is compiled into the binary
(`apps/worker/cmd/worker/main.go`, `MaxConcurrentActivityExecutionSize: 1`); the
worker has no environment knob for it, so the render records it as the pod
annotation `dev.wslab.worker/max-concurrent-activities: "1"` (checked against
the policy) rather than inventing an environment variable the binary ignores.

The API, worker and dispatcher read the environment record once at start, so
their pod templates carry its SHA-256 as `dev.wslab.environment/record-sha256`
(WSLAB-P08): a record change, such as main's model mode, rolls them out from
Git like an image change instead of waiting for an unrelated restart
(`TestRecordChangeRollsTheRuntimes`).

## Checks (`check`)

1. **Pinned schemas** ([schemas/README.md](../../internal/platform/deployment/schemas/README.md)):
   Kubernetes **v1.35.0** strict standalone JSON schemas (yannh/kubernetes-json-schema
   at commit `e62c03bd5a52fd34ff6ac28d083e2a300e0ae7c1`) for Namespace, ConfigMap,
   Service, Deployment and Job, and the **KEDA v2.21.1** CRD schemas for
   ScaledObject and TriggerAuthentication, validated with
   `github.com/santhosh-tekuri/jsonschema/v6`. Source URLs and sha256 are
   recorded there and enforced by `TestPinnedSchemas`.
2. **Policy**: allowed apiVersion/kind list; unique (apiVersion, kind,
   namespace, name); namespace `wslab-<id>` on every object; required labels with
   this environment's id/kind/release (an object labelled for another
   environment fails as shared ownership); the expected object counts;
   selector ⊆ pod-template labels; Service selectors match a Deployment and
   target named container ports; private exposure; requests and limits;
   readiness and liveness probes on every Deployment container; images exactly
   `<repository>@sha256:<64 hex>` and equal to the render input per container;
   no literal secret-looking env values (only `*_FILE` paths under
   `/run/secrets/`, `secretKeyRef`, `configMapKeyRef`, `fieldRef`); volumes only
   configMap, emptyDir or named Secret; scope names in the ConfigMap; strategy
   validity (`Recreate` without `rollingUpdate`, `RollingUpdate` not 0/0) and
   equality with the policy; worker replicas 1 / maxSurge 0 / maxUnavailable 1;
   dispatcher without `replicas` and with exactly one ScaledObject owner, min 0
   / max 1, in sync-wave 1; exactly one migration Job, `backoffLimit: 0`, before the wave-0
   rollout.

3. **Stack** (`CheckStack`, stacked renders only): allowed stack kinds;
   pinned schemas where vendored; ownership labels and namespace; no rendered
   Secret; every image pinned by digest; ExternalSecrets read only
   `wslab-<id>-*`; Service selectors select a stack workload; the HTTPRoute
   names only the environment's own host; every stack Job is an Argo CD Sync
   hook (a PostSync hook runs only after every Sync-phase object is healthy,
   so nothing in the sync can wait for it). A stacked render without its stack,
   or a stack without cluster facts, fails. For a stacked `main` the
   Namespace is the platform's and is not rendered.

Negative mutation tests (`internal/platform/deployment/render_test.go`,
`stack_test.go`) cover each rule above; the committed inputs must render and
pass.

## Limits (what this does not prove)

- Rendering and offline validation are **not server admission, a dry run or a
  rollout**. Defaulting, admission webhooks, quota and scheduling are not
  exercised.
- The Argo CD hook/sync-wave annotations express the intended order
  (environment ConfigMap → migration Job → workloads); they are **not proof**
  that Argo CD runs them that way or blocks the rollout on a failed Job.
- `maxSurge: 0` on the worker limits pod overlap during a controller-driven
  rollout only; it **does not replace the P05 durable concurrency controls**
  (claims, permits, idempotency), which remain the safety mechanism.
- KEDA activation, scale to zero and lease behavior during dispatcher
  replacement are not exercised. The dispatcher keeps the default Deployment
  strategy, so a rollout may briefly overlap two dispatchers; leases (ADR-0007)
  are what make that safe.
- The `wslab-entry` image's Nginx configuration is Compose-specific (Docker DNS
  resolver, `api`/`web`/`keycloak` upstream names); a Kubernetes variant is a
  P07 prerequisite. Environment records for `gke` still mark identity and
  workflow `not_implemented`, so the API's CA/JWKS wiring and the worker's
  Temporal frontend are not rendered; KEDA `sslmode` is `disable`, matching the
  current private-network runtime.

Remaining **P08** scenarios (controller behavior, not covered here): a real
RollingUpdate and Recreate rollout; an intentionally non-ready candidate that
must not replace the ready release; a promotion block on failed evidence; and a
compatible GitOps rollback (revert the desired state and synchronize).
