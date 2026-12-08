# Pinned schemas for offline manifest validation

Embedded by `check.go` and used by `ops/rdv2deploy check` (RDV2-WS-P06). One
pinned Kubernetes minor and one pinned KEDA version; nothing is fetched at
validation time. `TestPinnedSchemas` fails if a file's bytes change.
Fetched 2026-12-08.

## Kubernetes v1.35.0 (strict standalone JSON schemas)

Source: [yannh/kubernetes-json-schema](https://github.com/yannh/kubernetes-json-schema),
commit `e62c03bd5a52fd34ff6ac28d083e2a300e0ae7c1`, directory `v1.35.0-standalone-strict`
(generated from the upstream Kubernetes OpenAPI; `strict` rejects unknown
fields). Files are byte-for-byte copies of
`https://raw.githubusercontent.com/yannh/kubernetes-json-schema/e62c03bd5a52fd34ff6ac28d083e2a300e0ae7c1/v1.35.0-standalone-strict/<file>`.

| File | Kind | sha256 |
|---|---|---|
| `namespace-v1.json` | v1 Namespace | `324fae677b98d1a6d54340db0c334d053e8ffbafceb3f73326e41de2610d5843` |
| `configmap-v1.json` | v1 ConfigMap | `e0eaddebd677c08aa092b2da2264d86ac4fc34eed112b9fac2945b3f00c1e9b1` |
| `service-v1.json` | v1 Service | `8bf019854daed511e7c174896a898173fa65d88ec5937c687a37303d4cc9351b` |
| `deployment-apps-v1.json` | apps/v1 Deployment | `46dc7cc4bec2c9a62400491e2b8057635afbfa6838999c518f7bea5c621a989b` |
| `job-batch-v1.json` | batch/v1 Job | `514d04ed5540a4d6354bff1ace0bd5155c98c58bcd33a030d1500427387fa97f` |

## KEDA v2.21.1 (CRD openAPIV3Schema)

Source: `https://github.com/kedacore/keda/releases/download/v2.21.1/keda-2.21.1-crds.yaml`
(sha256 `a4da97cdcb2ed132de343221aea13e505f0e5151e063840b0eca775cd4e17cfb`).
Each file is the `spec.versions[name=v1alpha1].schema.openAPIV3Schema` of one
CRD, written as JSON with `json.dump(..., indent=2, sort_keys=True)` plus a
trailing newline; no other change. CRD schemas are not strict: unknown fields
pass the schema, so the Go policy checks cover every field the renderer uses.

| File | Kind | sha256 |
|---|---|---|
| `scaledobject-keda-v1alpha1.json` | keda.sh/v1alpha1 ScaledObject | `87b41524f960902bc03b2966c7d2be0043b9e27c39efa5913bab9de192efd33f` |
| `triggerauthentication-keda-v1alpha1.json` | keda.sh/v1alpha1 TriggerAuthentication | `dc233f5b5e96a3ac8634ef62ea9be1851837af40ebe39619d4a6f25192815d83` |

Changing a pin: replace the files from the new pinned source, update this
table and the hashes in `render_test.go`, and record the change in
`docs/platform/deployment-rendering.md`.
