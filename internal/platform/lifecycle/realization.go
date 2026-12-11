package lifecycle

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

// Build is one retained build binding: the release identity and the local
// image IDs it consists of (Docker image/config IDs, not registry digests).
type Build struct {
	ReleaseID      string
	SourceRevision string
	SourceRef      string
	SourceState    string
	ContentDigest  string
	FileCount      string
	APIImage       string
	WebImage       string
	EntryImage     string
	WorkerImage    string
	BuiltAt        string
}

var (
	buildKeys = map[string]bool{
		"WSLAB_RELEASE_ID": true, "WSLAB_SOURCE_REVISION": true, "WSLAB_SOURCE_REF": true, "WSLAB_SOURCE_STATE": true,
		"WSLAB_SOURCE_CONTENT_DIGEST": true, "WSLAB_SOURCE_FILE_COUNT": true, "WSLAB_API_IMAGE_ID": true, "WSLAB_WEB_IMAGE_ID": true,
		"WSLAB_ENTRY_IMAGE_ID": true, "WSLAB_WORKER_IMAGE_ID": true, "WSLAB_BUILT_AT": true,
	}
	imageIDPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// LoadBuild strictly parses a build binding (build.env format): known keys
// only, values taken literally.
func LoadBuild(path string) (*Build, error) {
	data, err := os.ReadFile(path) //nolint:gosec // operator-selected binding
	if err != nil {
		return nil, err
	}
	v := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		k, val, ok := strings.Cut(sc.Text(), "=")
		if !ok || !buildKeys[k] {
			return nil, fmt.Errorf("%s: unexpected line", path)
		}
		v[k] = val
	}
	b := &Build{
		ReleaseID: v["WSLAB_RELEASE_ID"], SourceRevision: v["WSLAB_SOURCE_REVISION"], SourceRef: v["WSLAB_SOURCE_REF"],
		SourceState: v["WSLAB_SOURCE_STATE"], ContentDigest: v["WSLAB_SOURCE_CONTENT_DIGEST"], FileCount: v["WSLAB_SOURCE_FILE_COUNT"],
		APIImage: v["WSLAB_API_IMAGE_ID"], WebImage: v["WSLAB_WEB_IMAGE_ID"], EntryImage: v["WSLAB_ENTRY_IMAGE_ID"],
		WorkerImage: v["WSLAB_WORKER_IMAGE_ID"], BuiltAt: v["WSLAB_BUILT_AT"],
	}
	if !releasePattern.MatchString(b.ReleaseID) {
		return nil, fmt.Errorf("%s: invalid release id", path)
	}
	for _, id := range []string{b.APIImage, b.WebImage, b.EntryImage, b.WorkerImage} {
		if !imageIDPattern.MatchString(id) {
			return nil, fmt.Errorf("%s: invalid image id", path)
		}
	}
	return b, nil
}

// Env renders the binding back in build.env form (stable key order).
func (b *Build) Env() string {
	return fmt.Sprintf("WSLAB_RELEASE_ID=%s\nWSLAB_SOURCE_REVISION=%s\nWSLAB_SOURCE_REF=%s\nWSLAB_SOURCE_STATE=%s\nWSLAB_SOURCE_CONTENT_DIGEST=%s\n"+
		"WSLAB_SOURCE_FILE_COUNT=%s\nWSLAB_API_IMAGE_ID=%s\nWSLAB_WEB_IMAGE_ID=%s\nWSLAB_ENTRY_IMAGE_ID=%s\nWSLAB_WORKER_IMAGE_ID=%s\nWSLAB_BUILT_AT=%s\n",
		b.ReleaseID, b.SourceRevision, b.SourceRef, b.SourceState, b.ContentDigest, b.FileCount, b.APIImage, b.WebImage,
		b.EntryImage, b.WorkerImage, b.BuiltAt)
}

// CheckSource verifies that a build was made from the event's exact source:
// a clean tree at the revision, from the ref for previews. Staging and main
// candidates come from main-source builds (the ref may be detached in CI).
func (b *Build) CheckSource(e *Event, kind environment.Kind) error {
	if b.SourceState != "clean" {
		return errors.New("build source is not clean")
	}
	if b.SourceRevision != e.Revision {
		return fmt.Errorf("build revision %s differs from event revision %s", b.SourceRevision, e.Revision)
	}
	if kind == environment.KindPreview && b.SourceRef != e.Ref {
		return fmt.Errorf("build ref %s differs from event ref %s", b.SourceRef, e.Ref)
	}
	if kind != environment.KindPreview && b.SourceRef != MainRef && b.SourceRef != "detached" {
		return fmt.Errorf("%s needs a main-source build, got ref %s", kind, b.SourceRef)
	}
	return nil
}

// RealizationInput is everything one immutable realization fixes.
type RealizationInput struct {
	State           *State
	Build           *Build
	Repository      string
	ContractVersion string
	SchemaVersion   string
	CreatedByEvent  string
	// Record renders the environment record for a non-local target (nil:
	// the local Compose record below).
	Record func(RecordFields) ([]byte, error)
}

// RecordFields are the values every environment record of a realization is
// derived from.
type RecordFields struct {
	ID, Realization, RepositoryKey, Repository, Ref, Revision, Release string
	ContractVersion, SchemaVersion, CreatedByEvent, TTL, Grace         string
	Kind                                                               environment.Kind
	Ephemeral                                                          bool
}

// Realization is the manifest of one accepted generation (realization.json).
type Realization struct {
	Schema         string    `json:"schema"`
	Name           string    `json:"name"`
	EnvironmentID  string    `json:"environmentId"`
	Kind           string    `json:"kind"`
	Incarnation    int       `json:"incarnation"`
	Generation     int       `json:"generation"`
	ComposeProject string    `json:"composeProject"`
	Workspace      string    `json:"workspace"`
	OwnerToken     string    `json:"ownerToken"`
	Release        string    `json:"release"`
	Revision       string    `json:"revision"`
	Ref            string    `json:"ref"`
	PrivateDir     string    `json:"privateDir"`
	Files          []string  `json:"files"`
	Digest         string    `json:"digest"`
	CreatedAt      time.Time `json:"createdAt"`
}

// RealizationName names generation g of incarnation i.
func RealizationName(i, g int) string { return fmt.Sprintf("i%d-g%d", i, g) }

var recordTemplate = template.Must(template.New("record").Parse(`# Realized by the WSLAB lifecycle engine (WSLAB-P06); immutable.
schemaVersion: wslab.environment/v1
status: materialized
id: {{.ID}}
kind: {{.Kind}}
configVersion: "p06-{{.Realization}}"
owner:
  repositoryKey: {{.RepositoryKey}}
  repository: {{.Repository}}
source:
  ref: {{.Ref}}
  revision: {{.Revision}}
release:
  releaseId: {{.Release}}
  contractVersion: "{{.ContractVersion}}"
  schemaVersion: "{{.SchemaVersion}}"
runtime:
  target: local
  composeProject: {{.ComposeProject}}
  namespace:
    status: not_applicable
  entry: https://localhost:8443
  routes: ["/", "/login/callback", "/api/", "/health/", "/version", "/auth/realms/ (keycloak)", "/auth/resources/ (keycloak)", "/mcp (mcp)", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server/auth/realms/wslab-{{.ID}}"]
  resourceProfile: local-compose
  deploymentProfile: not_applicable-compose
isolation:
  database:
    name: wslab_app
    runtimePrincipal: wslab_app_runtime
    migrationPrincipal: wslab_migrator
    secretRefs:
      runtimePassword: file:artifacts/private/environments/{{.ID}}/secrets/app_runtime_password
      migrationPassword: file:artifacts/private/environments/{{.ID}}/secrets/migrator_password
  identity:
    status: implemented
    value: keycloak realm wslab-{{.ID}} (P02)
    realm: wslab-{{.ID}}
    browserClientId: wslab-web-{{.ID}}
    apiAudience: wslab-api-{{.ID}}
    issuer: https://localhost:8443/auth/realms/wslab-{{.ID}}
    jwksConnection: https://entry:8443/auth/realms/wslab-{{.ID}}/protocol/openid-connect/certs
    database: wslab_identity
    databasePrincipal: wslab_keycloak
    mcpClientId: wslab-mcp-cli-{{.ID}}
    mcpResource: https://localhost:8443/mcp
    mcpRedirectUri: http://127.0.0.1:8765/oauth/callback
  workflow:
    status: implemented
    value: temporal namespace wslab-{{.ID}} (P04)
    namespace: wslab-{{.ID}}
    taskQueue: wslab-{{.ID}}-followups-v1
    frontend: temporal:7233
    retentionHours: 72
  outbox:
    status: implemented
    value: postgres integration.outbox of {{.ID}} (P04)
lifecycle:
  state: active
  ephemeral: {{.Ephemeral}}
  protection: {{.Protection}}
  createdByEvent: {{.CreatedByEvent}}
{{- if .Ephemeral}}
  expiry:
    ttl: {{.TTL}}
    grace: {{.Grace}}
{{- end}}
  evidenceRetention:
    location: artifacts/private/lifecycle/retained/{{.ID}}/
    retainFor: {{.RetainFor}}
observability:
  serviceNamespace: wslab.{{.ID}}
  deploymentTier: {{.Tier}}
  otlpEndpointRef: http://otel-collector:4318
model:
  # Every P06 runtime, local main included, uses the deterministic provider.
  mode: mock
  status: deterministic
  provider: mock-followup@1
`))

// WriteRealization writes the immutable realization of the operation's
// generation under root/<id>/<name>: environment.yaml (validated),
// binding.env and realization.json, read-only. Writing it again with the
// same content is a no-op; different content is refused.
func WriteRealization(root string, in RealizationInput) (*Realization, error) {
	st, op := in.State, in.State.Operation
	name := RealizationName(op.Incarnation, op.Generation)
	dir := filepath.Join(root, st.ID, name)
	tier, protection, ephemeral := "development", "none", true
	switch st.Kind {
	case environment.KindMain:
		tier, protection, ephemeral = "production", "permanent", false
	case environment.KindStaging:
		tier = "staging"
	}
	var rec bytes.Buffer
	var err error
	if in.Record != nil {
		var b []byte
		b, err = in.Record(RecordFields{ID: st.ID, Kind: st.Kind, Realization: name, RepositoryKey: st.RepositoryKey,
			Repository: in.Repository, Ref: st.Ref, Revision: op.Revision, Release: op.Release, ContractVersion: in.ContractVersion,
			SchemaVersion: in.SchemaVersion, CreatedByEvent: in.CreatedByEvent, TTL: st.TTL, Grace: st.Grace, Ephemeral: ephemeral})
		rec.Write(b)
	} else {
		err = recordTemplate.Execute(&rec, map[string]any{
			"ID": st.ID, "Kind": st.Kind, "Realization": name, "RepositoryKey": st.RepositoryKey, "Repository": in.Repository,
			"Ref": st.Ref, "Revision": op.Revision, "Release": op.Release, "ContractVersion": in.ContractVersion,
			"SchemaVersion": in.SchemaVersion, "ComposeProject": st.ComposeProject, "Ephemeral": ephemeral,
			"Protection": protection, "CreatedByEvent": in.CreatedByEvent, "TTL": st.TTL, "Grace": st.Grace,
			"RetainFor": RetainEvidenceFor.String(), "Tier": tier,
		})
	}
	if err != nil {
		return nil, err
	}
	if _, err := environment.Parse(rec.Bytes()); err != nil {
		return nil, fmt.Errorf("rendered record is invalid: %w", err)
	}
	files := map[string][]byte{"environment.yaml": rec.Bytes(), "binding.env": []byte(in.Build.Env())}
	h := sha256.New()
	for _, f := range []string{"binding.env", "environment.yaml"} {
		_, _ = fmt.Fprintf(h, "%s %x\n", f, sha256.Sum256(files[f]))
	}
	r := &Realization{
		Schema: "wslab.realization/v1", Name: name, EnvironmentID: st.ID, Kind: string(st.Kind), Incarnation: op.Incarnation,
		Generation: op.Generation, ComposeProject: st.ComposeProject, Workspace: st.Workspace, OwnerToken: st.OwnerToken,
		Release: op.Release, Revision: op.Revision, Ref: st.Ref, PrivateDir: "artifacts/private/environments/" + st.ID,
		Files: []string{"binding.env", "environment.yaml"}, Digest: "sha256:" + hex.EncodeToString(h.Sum(nil)), CreatedAt: op.AcceptedAt,
	}
	if existing, err := ReadRealization(dir); err == nil {
		if existing.Digest != r.Digest {
			return nil, fmt.Errorf("realization %s exists with different content: refusing to rewrite history", dir)
		}
		return existing, nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".tmp-"+name+"-")
	if err != nil {
		return nil, err
	}
	defer func() {
		// A failed rename leaves tmp read-only; its owner must be able to remove it without root.
		_ = os.Chmod(tmp, 0o700) //nolint:gosec // owner-only directory
		_ = os.RemoveAll(tmp)
	}()
	manifest, _ := json.MarshalIndent(r, "", "  ")
	files["realization.json"] = append(manifest, '\n')
	for f, b := range files {
		if err := writeAtomic(filepath.Join(tmp, f), b, 0o444); err != nil {
			return nil, err
		}
	}
	if err := os.Chmod(tmp, 0o500); err != nil { //nolint:gosec // read-only directory for its owner
		return nil, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return nil, err
	}
	return r, nil
}

// ReadRealization reads and verifies a realization manifest against its
// files (a changed binding or record is detected).
func ReadRealization(dir string) (*Realization, error) {
	b, err := os.ReadFile(filepath.Join(dir, "realization.json")) //nolint:gosec // ledger-owned path
	if err != nil {
		return nil, err
	}
	var r Realization
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, f := range []string{"binding.env", "environment.yaml"} {
		data, err := os.ReadFile(filepath.Join(dir, f)) //nolint:gosec // ledger-owned path
		if err != nil {
			return nil, err
		}
		_, _ = fmt.Fprintf(h, "%s %x\n", f, sha256.Sum256(data))
	}
	if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); got != r.Digest {
		return nil, fmt.Errorf("realization %s was modified (digest %s, recorded %s)", dir, got, r.Digest)
	}
	return &r, nil
}
