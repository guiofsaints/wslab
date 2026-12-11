package cloud

// Environment records of cloud realizations (WSLAB-P08, ADR-0015 A5): the
// lifecycle engine writes one immutable record per accepted generation, the
// same wslab.environment/v1 shape as the committed cloud profile records
// (config/environments/cloud/*.yaml), bound to the published release that
// the event names. Versions come from that release's descriptor, never from
// the engine's defaults.

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
	"github.com/guiofsaints/wslab/internal/platform/release"
)

// StudyDomain is the delegated zone every environment host lives in.
const StudyDomain = "wslab.tmp.site"

// Records renders cloud environment records.
type Records struct {
	Bucket      string                                              // evidence bucket wslab-<project number>-backups
	Descriptors func(releaseID string) (*release.Descriptor, error) // verified, bound releases
}

var cloudRecord = template.Must(template.New("record").Parse(`# Realized by the WSLAB lifecycle engine (WSLAB-P08, ADR-0015 A5) for
# release {{.Release}}; immutable.
schemaVersion: wslab.environment/v1
status: materialized
id: {{.ID}}
kind: {{.Kind}}
configVersion: "p08-{{.Realization}}"
owner:
  repositoryKey: {{.RepositoryKey}}
  repository: {{.Repository}}
source:
  ref: {{.Ref}}
  revision: {{.Revision}}
release:
  releaseId: {{.Release}}
  contractVersion: "{{.Contract}}"
  schemaVersion: "{{.Schema}}"
runtime:
  target: gke
  namespace:
    status: implemented
    value: wslab-{{.ID}}
  entry: https://{{.Host}}
  routes: ["/", "/login/callback", "/api/", "/health/", "/version", "/auth/realms/ (keycloak)", "/auth/resources/ (keycloak)", "/mcp (mcp)", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server/auth/realms/wslab-{{.ID}}"]
  resourceProfile: study-fixed-node
  deploymentProfile: config/deployment/proposed/{{.Kind}}.yaml
isolation:
  database:
    name: wslab_app
    runtimePrincipal: wslab_app_runtime
    migrationPrincipal: wslab_migrator
    secretRefs:
      runtimePassword: secretmanager:wslab-{{.ID}}-app-runtime-password
      migrationPassword: secretmanager:wslab-{{.ID}}-migrator-password
  identity:
    status: implemented
    value: keycloak realm wslab-{{.ID}} of the environment's own Keycloak
    realm: wslab-{{.ID}}
    browserClientId: wslab-web-{{.ID}}
    apiAudience: wslab-api-{{.ID}}
    issuer: https://{{.Host}}/auth/realms/wslab-{{.ID}}
    jwksConnection: https://wslab-entry.wslab-{{.ID}}.svc.cluster.local:8443/auth/realms/wslab-{{.ID}}/protocol/openid-connect/certs
    database: wslab_identity
    databasePrincipal: wslab_keycloak
    mcpClientId: wslab-mcp-cli-{{.ID}}
    mcpResource: https://{{.Host}}/mcp
    mcpRedirectUri: http://127.0.0.1:8765/oauth/callback
  workflow:
    status: implemented
    value: temporal namespace wslab-{{.ID}} on the environment's own engine
    namespace: wslab-{{.ID}}
    taskQueue: wslab-{{.ID}}-followups-v1
    frontend: workflow:7233
    retentionHours: 72
  outbox:
    status: implemented
    value: postgres integration.outbox of {{.ID}}
lifecycle:
  state: active
  ephemeral: true
  protection: none
  createdByEvent: {{.CreatedByEvent}}
  expiry:
    ttl: {{.TTL}}
    grace: {{.Grace}}
  evidenceRetention:
    location: gs://{{.Bucket}}/evidence/{{.ID}}/
    retainFor: {{.RetainFor}}
observability:
  serviceNamespace: wslab.{{.ID}}
  deploymentTier: {{.Tier}}
  otlpEndpointRef: http://otlp.wslab-observability.svc.cluster.local:4318
model:
  # Deterministic mock provider; live inference only on main.
  mode: mock
  status: deterministic
  provider: mock-followup@1
`))

// Record renders the record of an ephemeral cloud realization. Main is not
// realized by the engine: its record is the reviewed config/environments/cloud/main.yaml.
func (r Records) Record(f lifecycle.RecordFields) ([]byte, error) {
	if !f.Ephemeral || (f.Kind != environment.KindPreview && f.Kind != environment.KindStaging) {
		return nil, fmt.Errorf("%s %s: only preview and staging records are rendered by the engine", f.Kind, f.ID)
	}
	if r.Bucket == "" || r.Descriptors == nil {
		return nil, errors.New("cloud records need the evidence bucket and the bound descriptors")
	}
	d, err := r.Descriptors(f.Release)
	if err != nil {
		return nil, fmt.Errorf("release %s: %w", f.Release, err)
	}
	if d.ReleaseID != f.Release || d.Source.Revision != f.Revision {
		return nil, fmt.Errorf("descriptor %s (%s) does not describe release %s of %s", d.ReleaseID, d.Source.Revision, f.Release, f.Revision)
	}
	tier := "development"
	if f.Kind == environment.KindStaging {
		tier = "staging"
	}
	var b bytes.Buffer
	err = cloudRecord.Execute(&b, map[string]any{
		"ID": f.ID, "Kind": f.Kind, "Realization": f.Realization, "RepositoryKey": f.RepositoryKey, "Repository": f.Repository,
		"Ref": f.Ref, "Revision": f.Revision, "Release": f.Release, "Contract": d.Versions.Contract, "Schema": d.Versions.Schema,
		"Host": f.ID + "." + StudyDomain, "CreatedByEvent": f.CreatedByEvent, "TTL": f.TTL, "Grace": f.Grace,
		"Bucket": r.Bucket, "RetainFor": lifecycle.RetainEvidenceFor.String(), "Tier": tier,
	})
	if err != nil {
		return nil, err
	}
	if strings.Contains(b.String(), "<no value>") {
		return nil, errors.New("cloud record: a field is missing")
	}
	return b.Bytes(), nil
}
