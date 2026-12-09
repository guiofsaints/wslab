# RDV2-WS-P07 — closing gates A14, A16, A17, A20, A22, A27 (2026-12-09, UTC)

Scope: the work after the owner's renewed gcloud login on C3P0 (19:44:57 UTC: "Confirme os quatro digests ... Conclua os gates A14, A16, A17, A20, A22, A27 e A29 ... Não inicie o P08, não promova a aplicação e não execute limpeza destrutiva"), plus the owner's page request (project chat, 19:51:05 UTC). Cloud commands ran on the operator device C3P0 through the Remote Control session, with the target lock (`tmp-site` / `791811745515`, operator account, cluster context `gke_tmp-site_southamerica-east1-a_rdv2-study`) checked first. Raw outputs stay on the device under `artifacts/private/gcp/review/` (not in Git); this file records the sanitized results the device reported. Code: branch `feat/rdv2-ws-p07-cloud-env-records`.

## Candidates

| Candidate | Source | Run | Result |
| --- | --- | --- | --- |
| `main-b825505bf6f3` | `b825505` (PR #16) | 48378025064 attempt 2 | Published, scanned, `publication-ready` (descriptor and logs in `../candidate/`). Device read-back at 19:45 with the operator token: the four index digests in Artifact Registry equal the descriptor (api `e088765c…`, web `f260f55d…`, entry `e0a37c25…`, worker/dispatcher `0fc758a3…`); `main-5caf451449a4` unchanged. |
| `main-8466e35d8539` | `8466e35` (PR #17, page) | 48393687734 | Published (success, 20:28). |
| `main-0c3d0d95ccb0` | `0c3d0d9` (page ConfigMap fix) | 48396797602 attempt 2 | Attempt 1 failed while building the scanner (`sum.golang.org` HTTP/2 `INTERNAL_ERROR`, nothing pushed); one re-run succeeded (publish job 148643527793, 20:33–20:47); api `1b14bfd1…`, web `e9b03683…` (9 High residual, 0 blocking), entry `7fe5abaa…` (3 Medium residual), worker `604767d7…`. The scanner build now retries three times (`fix(release)` on the branch). |

The cloud records stay bound to `main-b825505bf6f3`: the later candidates differ only by the page component, which runs the entry image of `main-b825505bf6f3`.

## Page on main and branch environment (owner request, 19:51:05)

| Time | Step | Result |
| --- | --- | --- |
| 20:02 | Server dry run of `components/page` and Application `rdv2-main-page` on `8466e35` | Admitted |
| 20:06–20:21 | Integration of PR #17 (`b825505..8466e35`, 20:06), Argo CD sync | Pod stuck: the ConfigMap generator had no namespace, so the volume named the unhashed ConfigMap. Fixed in Git (`namespace: rdv2-main`, `TestKustomizeGeneratorsShareTheNamespace`), `main` fast-forwarded to `0c3d0d9` (20:21) |
| 20:23–20:25 | `rdv2-main-page` Synced/Healthy on `0c3d0d9`; `ops/gcp/page-preview.sh feat/rdv2-ws-p07-page-change apply` | Preview slot reserved (incarnation 1, 20:25:24, ledger generation 1796847924802994); Application `rdv2-pv-feat-rdv2-ws-p07-page-change-e9eeb73d57` Synced/Healthy at `a5b0c56` |
| 20:31 | `curl -sS -o /dev/null -w '%{http_code} %{ssl_verify_result}'` (no `-k`) | `https://main.rdv2.tmp.site/` and `https://pv-feat-rdv2-ws-p07-page-change-e9eeb73d57.rdv2.tmp.site/`: `200 0`; each page shows its own revision |

Later in Git (not yet on the cluster): every other path returns 404 (`location / { return 404; }`, `TestPageServesOnlyItself`), and an ephemeral page environment takes `environment-limits` from `main` as a second source.

## Vertex AI (owner card 19:49:45, "Habilitar via IaC e confirmar")

| Time | Step | Result |
| --- | --- | --- |
| 20:32 | `ops/gcp/infra.sh plan` on `17dea87` | 1 to add (`google_project_service.required["aiplatform.googleapis.com"]`), 0 to change, 0 to destroy; plan policy ok |
| 20:33:37 | `infra.sh apply PLAN=20261209T203256Z.tfplan`, then `infra.sh verify` | Applied; second plan: no changes; 74 resources in state; `gcloud services list --enabled` shows `aiplatform.googleapis.com` |
| 20:34–20:36 | Publisher model metadata (`GET .../v1beta1/publishers/google/models/<model>`, operator token, verified TLS; no inference endpoint called) | `us-central1`: `gemini-2.5-flash-lite`, `gemini-3.1-flash-lite` and `gemini-3.5-flash-lite` answer 200 with `launchStage` GA. `southamerica-east1`: 404 for the same requests |

Selection: `gemini-3.5-flash-lite` in `us-central1` (list price outside the global endpoint US$ 0.33 / 0.033 / 2.75 per million input / cached input / output tokens, read 2026-12-09; [`../finops/live-model-selection.md`](../finops/live-model-selection.md)). The record first named `gemini-2.5-flash-lite`; it was changed because the Vertex AI model lifecycle lists that model's retirement on 2026-10-20 although its metadata still answers GA, so the metadata check alone is not proof that a model can be called. No paid inference in P07; the worker's `roles/aiplatform.user` is granted by P08 (ADR-0015 A4).

## Cloud renders and server dry run (A17, 20:41)

Source `1fdba37`. `ops/rdv2deploy render` of `config/deployment/render-inputs/cloud/{main,staging,preview}.yaml`: `deployable: true`, nothing pending, 11 objects each. The device checkout has CRLF line endings, so its renders had other digests (main `40583a06…`, staging `cee0af42…`, preview `aa6d3339…`) than the LF renders Argo CD would read (`ed9cb5af…`, `097ec46c…`, `94752361…`); the difference is only the line endings of the embedded record, and the renderer now normalizes it (`ce42153`, `TestRenderIgnoresCheckoutLineEndings`). The model switch to `gemini-3.5-flash-lite` changed only the embedded main record: the LF main render is now `9fc831d5…`; staging and preview are unchanged. Re-run on the device before integration (21:54, source `101e5eb`, [`a17-dryrun.txt`](a17-dryrun.txt)): the device renders now equal the Linux renders (`9fc831d5…`, `097ec46c…`, `94752361…`), the `main` render is admitted (11 objects, rc 0), and the GitOps changes Argo CD would sync from this branch (page 404 outside `/`, environment limits, projects) pass the server dry run.

`kubectl apply --dry-run=server`:

- `main.yaml` (namespace `rdv2-main`): 11 objects admitted, rc 0.
- `pv-feat-rdv2-ws-p07-page-change-e9eeb73d57.yaml`: 11 objects admitted, rc 0; one warning that the namespace (created by Argo CD) lacks the `last-applied-configuration` annotation.
- `stg-b825505bf6f3.yaml`: the namespace does not exist (that staging environment was never created), so only the Namespace was admitted and the namespaced objects returned NotFound, as expected. Not created.

Controllers and APIs observed: Kubernetes `v1.36.4-gke.2377003` (offline schemas pinned to 1.35.0); Argo CD `quay.io/argoproj/argocd:v3.6.4` (Redis `8.6.4-alpine`), External Secrets `v2.15.0`, KEDA `2.21.1`. Stored CRD versions: `argoproj.io` v1alpha1; `keda.sh` v1alpha1; `external-secrets.io` v1; `gateway.networking.k8s.io` v1 (ReferenceGrant v1beta1); `networking.gke.io` v1 (some v1beta1/v1alpha1). `rdv2-main` quota used with the page: 510m CPU requests, 1296Mi memory requests, 2112Mi memory limits. The preview namespace had no ResourceQuota or LimitRange, which led to `environment-limits`.

## Cloud lifecycle probe (A20, owner card 21:15:10, "Liberar a sonda completa")

A staging page environment of `main` `0c3d0d9` (`stg-0c3d0d95ccb0`, the page component only, never the application) was created, admitted, adopted and disposed on the cluster, twice; full log in [`a20-probe.txt`](a20-probe.txt).

| Time | Step | Result |
| --- | --- | --- |
| 21:06:59 | Pre-state (read-only) | Ledger generation 1796847924802994: `main` and the page preview; 14 Applications Synced/Healthy |
| 21:17:02–21:17:39 | Main protection and capacity admission | `teardown main` refused ("not owned by this ledger; nothing changed"), `admit main main` refused (not ephemeral), a second preview refused ("no free slot"); ledger generation unchanged |
| 21:17:53–21:23:03 | Staging create (round 1, source `ce42153`) | Dry run, admission of incarnation 1, Application Synced/Healthy in 40 s, `https://stg-0c3d0d95ccb0.rdv2.tmp.site/` `200 0` once the load balancer routed it; a second staging refused |
| 21:23:23 | Adoption | Incarnation 1 with the Application and namespace (uids recorded) |
| 21:23:52–21:34 | Dispose `a20-probe-dispose-1` | Fence, drain, writer stop, write-once export to `evidence/stg-0c3d0d95ccb0/i1/` with read-back, Application removed; the namespace stayed Terminating past the 10-minute wait (GKE `networking.gke.io/neg-finalizer` on the page's ServiceNetworkEndpointGroup), so the teardown stopped as `teardown_blocked` with the slot still `releasing`. Nothing was removed by hand |
| 21:36:54–21:38:20 | Resume with the same event, duplicates, post-state | The namespace was gone about 13 minutes after its delete; the same event resumed and released the slot; repeated events had no effect; staging host `404`, `main` and the page preview `200`, the same 14 Applications |
| | Defects found | `httproutes.json` was empty (the fence deleted the routes before the export); a resumed teardown would have read the API server's 409 for a namespace already Terminating as a residual without waiting. Fixed in `101e5eb` (`TestCloudTeardownResumesAHeldNamespace`) |
| 21:41:41–21:53:34 | Round 2 (source `101e5eb`) | Incarnation 2 admitted, served `200`, adopted and disposed in one run of 265 s (the removal waited for the Terminating namespace); `i2/httproutes.json` holds the route written before its deletion; tombstones i1 and i2; ledger generation 1796853186166252 with `released` 2; `main`, the page preview and the 14 Applications unchanged |

What stays by design: the write-once evidence objects `gs://rdv2-791811745515-backups/evidence/stg-0c3d0d95ccb0/i1/` and `i2/` (8 objects each) and the engine ledger on the operator device. The owner's page preview was not touched and stays outside the engine ledger until it is closed.
