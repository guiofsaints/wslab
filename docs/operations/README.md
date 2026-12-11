# Operations guide

How the private cloud study is provisioned, delivered, observed, recovered and removed. Executable procedures are in the [runbooks](runbooks.md) and in `ops/gcp/*.sh`; this guide explains how they fit together. Local development is in the [development guide](../engineering/development.md).

`production` here means the permanent, private study environment `main`. It holds synthetic data only and carries no availability commitment.

## Target and prerequisites

| Item | Value |
| --- | --- |
| Target lock | [`infra/gcp/study/target.lock.json`](../../infra/gcp/study/target.lock.json): project, project number, repository, region, state bucket, DNS zone. The operator account and the study owner token live in the untracked `infra/gcp/study/target.private.json` (copy `target.private.example.json`). Every cloud command refuses to act on anything else and never uses the CLI's default project. |
| Footprint | One GKE Standard cluster with one `e2-standard-8` node, Artifact Registry, Secret Manager, GCS buckets (OpenTofu state, backups and evidence), Cloud DNS child zone, Gateway with a Google-managed certificate ([study profile](../platform/gcp-study-profile.md), [ADR-0015](../architecture/adr/0015-cloud-study-target-topology-and-public-access.md)) |
| Operator device | gcloud with the locked account, OpenTofu 1.13.x, Helm, kubectl with `gke-gcloud-auth-plugin`, Go, Git Bash or WSL on Windows. Private material stays in the ignored `artifacts/private/gcp/` on that device. |
| Repository host | GitHub Actions with keyless OIDC federation (Workload Identity) restricted to this repository, its owner, `refs/heads/main` and the publishing workflow. No service-account key exists. |

Provisioning is outside any automatic path: `make preflight` (read-only before-inventory), `make infra-bootstrap` (guarded state bucket), `make infra-plan` (saved plan checked by a review policy), `make infra-apply PLAN=<file>` and `make infra-verify` (second plan shows no changes). Cluster bootstrap, secrets and operator users follow [runbook section 9](runbooks.md#9-cloud-study-operator-procedure-wslab-p07).

## Ownership of state

| Layer | Owner | Changed by |
| --- | --- | --- |
| Cloud resources | OpenTofu state (`infra/gcp/study`) | Reviewed saved plan |
| Platform tools (Argo CD, External Secrets, KEDA, Keycloak for operators, LGTM, edge) | Argo CD from `platform/gcp-study/` on `main` | Reviewed change on `main` |
| Permanent `main` application | Argo CD Application `wslab-main-app` from `platform/gcp-study/main-app/` | Reviewed promotion change on `main` |
| Ephemeral previews and staging | Lifecycle engine (`ops/wslabinfra lifecycle`), desired state on branch `wslab-env-state`, ledger on the operator device | `ops/gcp/env-poller.sh` events only |
| Dispatcher replicas | KEDA, from the outbox backlog (0..1) | Never by hand |
| Admission (slots per environment kind) | `gs://…-backups/control/admission-ledger.json` with generation preconditions | Lifecycle engine |

## Delivery

```mermaid
flowchart LR
    Branch["feature branch + PR"] -- "publish-preview at the PR head" --> Pv["preview pv-*: own namespace, realm, databases, host"]
    Branch -- "fast-forward to main after review" --> Main["main"]
    Main -- "publish-candidate: make check, build once, push main-sha12, read back, scan" --> Desc["release descriptor (digests, scan, provenance)"]
    Desc -- "env-poller: candidate event" --> Stg["staging stg-sha12"]
    Stg -- "remote journeys pass -> acceptance record (write-once)" --> Acc["acceptance/main-sha12.json"]
    Acc -- "promote-check + reviewed change of render inputs + render" --> Prod["main (wslab-main-app)"]
```

1. **Preview.** For every open, non-draft PR into `main` from this repository, the poller dispatches `publish-preview` at the exact head, binds the published `preview` descriptor and opens, updates or reopens the preview. Merge, close or branch deletion tears it down. Previews expire 168 hours after the last update (+24h grace).
2. **Candidate.** Each push to `main` runs `publish-candidate.yml`: `make check`, then the images are built once, pushed as immutable `main-<sha12>` tags with SBOM and provenance, read back and scanned (policy: block fixable critical/high or known-exploited). The `wslab.release/v1alpha1` descriptor is the release identity. `make check-release RELEASE_VERSION=… RELEASE_DESCRIPTOR=… PUBLICATION_READY=1` validates one.
3. **Staging.** The poller stages the newest bound candidate at the head of `main` (unless the commit only changes `main`'s desired state, `artifacts/evidence/` or `CHANGELOG.md`) and runs the remote journeys (`ops/gcp/remote-journeys.sh`). The judgement is a write-once acceptance record in the backups bucket.
4. **Promotion.** `wslabinfra lifecycle -op promote-check -release <main-sha12>` refuses a candidate without a passed acceptance of exactly its descriptor. Promotion is one reviewed change on `main` of `config/deployment/render-inputs/cloud/main.yaml`, `config/environments/cloud/main.yaml` and the render in `platform/gcp-study/main-app/` (`go run ./ops/wslabdeploy render …`). Argo CD deploys the same digests staging accepted.
5. **Rollback.** The same reviewed change pointing back to an earlier accepted descriptor whose schema version is not below the database's. Rollback restores a compatible release; it never rewinds data. A failed rollout of an ephemeral environment is reverted by the engine to the last good release.

Integration into `main` is fast-forward only, with the conventions check green on the exact head ([CONTRIBUTING](../../CONTRIBUTING.md#pull-requests-and-review)). Because every source change on `main` produces a candidate and a staging, documentation-only changes also cost one staging run.

Versioning, tags and the CHANGELOG follow [ADR-0014](../architecture/adr/0014-repository-conventions-and-release-governance.md); release mechanics are in [release and recovery](../platform/release-and-recovery.md) and the [deployment rendering](../platform/deployment-rendering.md) reference.

## Access

Public hosts under `*.wslab.tmp.site` use HTTPS with a Google-managed certificate. `main.wslab.tmp.site` and each `pv-*`/`stg-*` host serve the application with its own realm. Tool UIs (Argo CD, Grafana, Temporal UI) require single sign-on through the operator realm (`sso.wslab.tmp.site`); the Keycloak admin console is on its own host. PostgreSQL, Temporal gRPC, OTLP, the observability backends and the Kubernetes API are never routed publicly. Operator users are managed with `ops/gcp/identity-admin.sh`; passwords are generated on the operator device and never printed or committed.

## Observability, audit and usage

Each environment exports traces, metrics and logs over OTLP to the `grafana/otel-lgtm` bundle (`platform/gcp-study/components/observability`), with three provisioned dashboards: platform health, reference journey, study cost and usage. Audit and the usage ledger are durable rows in the application database, never derived from sampled telemetry. Details and the instrumentation contract: [observability and FinOps](../platform/observability-and-finops.md).

## Scaling and FinOps

The cluster has one fixed node; namespaces get a ResourceQuota and LimitRange from `platform/gcp-study/environment-limits`; admission caps concurrent previews and staging. KEDA scales only the dispatcher to zero, which saves a pod, not cloud cost: the node, disks, load balancer and registry bill continuously. The model runs as the deterministic `mock` unless `config/environments/cloud/main.yaml` is switched to Vertex by a reviewed change (bounded budget, one live permit, see [runbook section 18](runbooks.md#9-cloud-study-operator-procedure-wslab-p07)). A budget alert is not a spending cap. `ops/gcp/inventory.sh` lists the resources; cost estimates are list-price estimates until reconciled with billing.

## Backup and restore

`ops/gcp/cloud-recovery.sh backup main` takes a coordinated logical backup of `main` (Argo CD, KEDA and writers held; `main` is unavailable while it runs) and uploads it write-once to the backups bucket. `ops/gcp/cloud-recovery.sh restore-check <bk-id>` restores that archive into a temporary fenced namespace, verifies it and disposes of it; `recover main` resumes after an interruption. A backup is not a restore, and a logical restore check is not point-in-time recovery.

## Teardown

Ephemeral environments are torn down by the lifecycle engine (fence, drain, export evidence to GCS, remove only owned resources, release the slot). Removing the whole study is an owner decision: `make destroy-plan` (read-only, policy-checked) and `make destroy-study PLAN=<reviewed plan> CONFIRM=<projectId>/<projectNumber>/<ownerToken>`. It never deletes the project, changes billing or touches resources outside the study. See [runbook section 9](runbooks.md#9-cloud-study-operator-procedure-wslab-p07) before running it; export retained evidence first.

## Operator acceptance harness

`ops/evidence/p08/lib.sh` runs remote checks as labelled, frozen-source runs, and `go run ./ops/wslabinfra evidence -lock infra/gcp/study/target.lock.json -manifest ops/evidence/p08/manifest.txt -checks <checks.tsv> -releases <releases.tsv>` accounts them against the required-check manifest. Run output stays on the operator device or in the backups bucket, not in Git. The checks themselves are `ops/evidence/p08/harness/` (`stg.sh`, `preview.sh`, `main.sh`, `study.sh`, `obs.sh`, `access.sh`). Each script's header names its checks, what it changes and the operator environment it needs (`KUBECONFIG`, `WSLAB_LIFECYCLE_DIR`, `WSLAB_PRIVATE`, gcloud signed in as the locked operator). They write their runs to the ignored `artifacts/evidence/v0.1.0/WSLAB-P08/`.
