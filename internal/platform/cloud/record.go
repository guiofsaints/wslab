package cloud

// Environment records of cloud realizations (RDV2-WS-P08, ADR-0015 A5): the
// lifecycle engine writes one immutable record per accepted generation, the
// same rdv2.environment/v1 shape as the committed cloud profile records
// (config/environments/cloud/*.yaml), bound to the published release that
// the event names. Versions come from that release's descriptor, never from
// the engine's defaults.

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
	"github.com/guiofsaints/rdv2-lab/internal/platform/release"
)

// StudyDomain is the delegated zone every environment host lives in.
const StudyDomain = "rdv2.tmp.site"

// Records renders cloud environment records.
type Records struct {
	Bucket      string                                              // evidence bucket rdv2-<project number>-backups
	Descriptors func(releaseID string) (*release.Descriptor, error) // verified, bound releases
}

var cloudRecord = template.Must(template.New("record").Parse(`# Realized by the RDV2 lifecycle engine (RDV2-WS-P08, ADR-0015 A5) for
# release {{.Release}}; immutable.
schemaVersion: rdv2.environment/v1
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
    value: rdv2-{{.ID}}
  entry: https://{{.Host}}
  routes: ["/", "/login/callback", "/api/", "/health/", "/version", "/auth/realms/ (keycloak)", "/auth/resources/ (keycloak)", "/mcp (mcp)", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server/auth/realms/rdv2-{{.ID}}"]
  resourceProfile: study-fixed-node
  deploymentProfile: config/deployment/proposed/{{.Kind}}.yaml
isolation:
  database:
    name: rdv2_app
    runtimePrincipal: rdv2_app_runtime
    migrationPrincipal: rdv2_migrator
    secretRefs:
      runtimePassword: secretmanager:rdv2-{{.ID}}-app-runtime-password
      migrationPassword: secretmanager:rdv2-{{.ID}}-migrator-password
  identity:
    status: implemented
    value: keycloak realm rdv2-{{.ID}} of the environment's own Keycloak
    realm: rdv2-{{.ID}}
    browserClientId: rdv2-web-{{.ID}}
    apiAudience: rdv2-api-{{.ID}}
    issuer: https://{{.Host}}/auth/realms/rdv2-{{.ID}}
    jwksConnection: https://rdv2-entry.rdv2-{{.ID}}.svc.cluster.local:8443/auth/realms/rdv2-{{.ID}}/protocol/openid-connect/certs
    database: rdv2_identity
    databasePrincipal: rdv2_keycloak
    mcpClientId: rdv2-mcp-cli-{{.ID}}
    mcpResource: https://{{.Host}}/mcp
    mcpRedirectUri: http://127.0.0.1:8765/oauth/callback
  workflow:
    status: implemented
    value: temporal namespace rdv2-{{.ID}} on the environment's own engine
    namespace: rdv2-{{.ID}}
    taskQueue: rdv2-{{.ID}}-followups-v1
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
  serviceNamespace: rdv2.{{.ID}}
  deploymentTier: {{.Tier}}
  otlpEndpointRef: http://otlp.rdv2-observability.svc.cluster.local:4318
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
