// Package environment parses and validates the versioned, non-secret WSLAB
// environment record (schema wslab.environment/v1). The same record is consumed
// by runtime startup, /version metadata and the local command layer.
package environment

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// SchemaVersion is the only record format accepted by this build.
const SchemaVersion = "wslab.environment/v1"

// Kind is the lifecycle kind of an environment.
type Kind string

// Supported environment kinds.
const (
	KindMain    Kind = "main"
	KindPreview Kind = "preview"
	KindStaging Kind = "staging"
	KindLocal   Kind = "local"
)

// Record status values. A template is a validation fixture or proposal and can
// never be started; a materialized record describes a runnable environment.
const (
	StatusTemplate     = "template"
	StatusMaterialized = "materialized"
)

// Implementation status values for planned capabilities.
const (
	Implemented    = "implemented"
	NotImplemented = "not_implemented"
	NotApplicable  = "not_applicable"
)

// Pending marks a reference that is intentionally unresolved in a template.
const Pending = "pending"

// LocalEntry is the canonical origin of every local runtime.
const LocalEntry = "https://localhost:8443"

// CloudZone is the delegated DNS zone of the GCP study (ADR-0015 A4): a gke
// environment is published at https://<id>.<CloudZone>, and its in-cluster
// TLS entry is the Service wslab-entry of namespace wslab-<id>.
const CloudZone = "wslab.tmp.site"

// CloudEntry is the public origin of a gke environment.
func CloudEntry(id string) string { return "https://" + id + "." + CloudZone }

// ClusterEntry is the private TLS origin of a gke environment's entry inside
// the cluster: the JWKS and other backchannels use it with verified TLS.
func ClusterEntry(id string) string {
	return "https://wslab-entry.wslab-" + id + ".svc.cluster.local:8443"
}

// FromBuild marks a local source ref or revision taken from the build
// identity (build.env and the image labels), not from the record.
const FromBuild = "from-build"

// Record is the environment record. Field names are the YAML wire names.
type Record struct {
	SchemaVersion string        `yaml:"schemaVersion"`
	Status        string        `yaml:"status"`
	ID            string        `yaml:"id"`
	Kind          Kind          `yaml:"kind"`
	ConfigVersion string        `yaml:"configVersion"`
	Owner         Owner         `yaml:"owner"`
	Source        Source        `yaml:"source"`
	Release       Release       `yaml:"release"`
	Runtime       Runtime       `yaml:"runtime"`
	Isolation     Isolation     `yaml:"isolation"`
	Lifecycle     Lifecycle     `yaml:"lifecycle"`
	Observability Observability `yaml:"observability"`
	Model         Model         `yaml:"model"`
}

// Owner holds the immutable ownership key. RepositoryKey uses the provider's
// immutable numeric ID so renames do not change ownership.
type Owner struct {
	RepositoryKey string `yaml:"repositoryKey"`
	Repository    string `yaml:"repository"`
}

// Source identifies what the environment runs. Ref is stable; Revision changes.
// A local record is a profile selected with ENV=<id> and can run a build of
// any branch, so it uses from-build for both: the ref actually built
// (refs/heads/<name>, or detached) and its commit are recorded by the build.
type Source struct {
	Ref      string `yaml:"ref"`
	Revision string `yaml:"revision"`
}

// Release references the release and its compatibility expectations.
type Release struct {
	ReleaseID       string `yaml:"releaseId"`
	ContractVersion string `yaml:"contractVersion"`
	SchemaVersion   string `yaml:"schemaVersion"`
}

// Runtime describes where and how the environment runs.
type Runtime struct {
	Target            string   `yaml:"target"`
	ComposeProject    string   `yaml:"composeProject,omitempty"`
	Namespace         Planned  `yaml:"namespace"`
	Entry             string   `yaml:"entry"`
	Routes            []string `yaml:"routes"`
	ResourceProfile   string   `yaml:"resourceProfile"`
	DeploymentProfile string   `yaml:"deploymentProfile"`
}

// Planned is a value with an explicit implementation status.
type Planned struct {
	Status string `yaml:"status"`
	Value  string `yaml:"value,omitempty"`
}

// Isolation lists per-environment scopes and secret references.
type Isolation struct {
	Database Database `yaml:"database"`
	Identity Identity `yaml:"identity"`
	Workflow Workflow `yaml:"workflow"`
	Outbox   Planned  `yaml:"outbox"`
}

// Workflow is the environment's Temporal scope (WSLAB-P04, ADR-0006 A2):
// one namespace and one versioned task queue per environment on a private
// frontend; names follow fixed rules checked by Validate.
type Workflow struct {
	Status string `yaml:"status"`
	Value  string `yaml:"value,omitempty"`
	// Namespace is wslab-<id>; TaskQueue wslab-<id>-followups-v1.
	Namespace string `yaml:"namespace,omitempty"`
	TaskQueue string `yaml:"taskQueue,omitempty"`
	// Frontend is the private host:port of the Temporal frontend service.
	Frontend string `yaml:"frontend,omitempty"`
	// RetentionHours is the namespace's closed-workflow retention.
	RetentionHours int `yaml:"retentionHours,omitempty"`
}

// Workflow naming and retention rules (WSLAB-P04).
const (
	WorkflowRetentionHours = 72
	FollowupsQueueSuffix   = "-followups-v1"
)

// Identity is the environment's Keycloak scope (ADR-0004 A1/A2). One realm
// per environment holds every product tenant of that environment; realms are
// never per tenant. The names follow fixed rules checked by Validate.
type Identity struct {
	Status string `yaml:"status"`
	Value  string `yaml:"value,omitempty"`
	// Realm is wslab-<id>; BrowserClientID wslab-web-<id>; APIAudience wslab-api-<id>.
	Realm           string `yaml:"realm,omitempty"`
	BrowserClientID string `yaml:"browserClientId,omitempty"`
	APIAudience     string `yaml:"apiAudience,omitempty"`
	// Issuer is the canonical external issuer <entry>/auth/realms/<realm>.
	Issuer string `yaml:"issuer,omitempty"`
	// JWKSConnection is the trusted internal TLS address of the realm's keys;
	// it never replaces the expected issuer.
	JWKSConnection string `yaml:"jwksConnection,omitempty"`
	// Database and DatabasePrincipal are Keycloak's own database and role on
	// the environment's PostgreSQL server, separate from application data.
	Database          string `yaml:"database,omitempty"`
	DatabasePrincipal string `yaml:"databasePrincipal,omitempty"`
	// MCPClientID is the environment's pre-registered public MCP client
	// wslab-mcp-cli-<id> (WSLAB-P03).
	MCPClientID string `yaml:"mcpClientId,omitempty"`
	// MCPResource is the canonical MCP endpoint <entry>/mcp: the OAuth
	// resource identifier and the audience MCP tokens must carry.
	MCPResource string `yaml:"mcpResource,omitempty"`
	// MCPRedirectURI is the exact loopback callback registered for the MCP
	// client: http://127.0.0.1:<port>/oauth/callback (RFC 8252).
	MCPRedirectURI string `yaml:"mcpRedirectUri,omitempty"`
}

// Fixed identity storage names (schema wslab.environment/v1, one PostgreSQL
// server per environment).
const (
	IdentityDatabase  = "wslab_identity"
	IdentityPrincipal = "wslab_keycloak"
)

// Identity URL paths derived from runtime.entry (P02 defaults).
const (
	LoginCallbackPath  = "/login/callback"
	PostLogoutPath     = "/"
	KeycloakPublicPath = "/auth"
	// MCPPath is the MCP endpoint path (WSLAB-P03); MCPCallbackPath the
	// path of the MCP client's loopback redirect.
	MCPPath         = "/mcp"
	MCPCallbackPath = "/oauth/callback"
)

// Database names the application database, principals and secret references.
type Database struct {
	Name               string            `yaml:"name"`
	RuntimePrincipal   string            `yaml:"runtimePrincipal"`
	MigrationPrincipal string            `yaml:"migrationPrincipal"`
	SecretRefs         map[string]string `yaml:"secretRefs"`
}

// Lifecycle declares state, events, expiry and retention.
type Lifecycle struct {
	State             string    `yaml:"state"`
	Ephemeral         bool      `yaml:"ephemeral"`
	Protection        string    `yaml:"protection"`
	CreatedByEvent    string    `yaml:"createdByEvent"`
	Expiry            *Expiry   `yaml:"expiry,omitempty"`
	EvidenceRetention Retention `yaml:"evidenceRetention"`
}

// Expiry is a proposed finite TTL/grace policy for ephemeral environments.
type Expiry struct {
	TTL   string `yaml:"ttl"`
	Grace string `yaml:"grace"`
}

// Retention says where evidence survives disposal and for how long.
type Retention struct {
	Location  string `yaml:"location"`
	RetainFor string `yaml:"retainFor"`
}

// Observability carries OTel resource identity inputs.
type Observability struct {
	ServiceNamespace string `yaml:"serviceNamespace"`
	DeploymentTier   string `yaml:"deploymentTier"`
	OTLPEndpointRef  string `yaml:"otlpEndpointRef"`
}

// Model records the model mode. Local, preview and staging records run only
// the deterministic mock provider. Mode vertex (WSLAB-P05) is accepted
// only on the main record, with an explicit project/location/model and
// status `configured`: it names a profile, it does not prove access or
// authorize inference (live execution is a later, owner-gated gate).
type Model struct {
	Mode     string       `yaml:"mode"`
	Status   string       `yaml:"status"`
	Provider string       `yaml:"provider,omitempty"`
	Vertex   *VertexModel `yaml:"vertex,omitempty"`
}

// VertexModel is the explicit live-model profile of the main environment.
type VertexModel struct {
	Project  string `yaml:"project"`
	Location string `yaml:"location"`
	Model    string `yaml:"model"`
}

// Load reads and validates a record file.
func Load(path string) (*Record, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-selected configuration
	if err != nil {
		return nil, fmt.Errorf("read environment record: %w", err)
	}
	return Parse(data)
}

// Parse strictly decodes a record (unknown fields are errors) and validates it.
func Parse(data []byte) (*Record, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var r Record
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("decode environment record: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

var (
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]{1,61}[a-z0-9]$`)
	localIDPattern = regexp.MustCompile(`^local-[a-z0-9]([a-z0-9-]{0,40}[a-z0-9])?$`)
	// wslab-<id> or wslab-<scope>--<id>; group 2 is the environment id.
	composeProjectPattern = regexp.MustCompile(`^wslab-(?:([a-z0-9]{2,16})--)?([a-z][a-z0-9-]{1,61}[a-z0-9])$`)
	stagingPattern        = regexp.MustCompile(`^stg-[0-9a-f]{12}$`)
	vertexProject         = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)
	vertexLocation        = regexp.MustCompile(`^(?:[a-z]+-[a-z]+[0-9]|us|eu)$`)
	vertexModel           = regexp.MustCompile(`^[a-z0-9][a-z0-9.@_-]{0,63}$`)
	shaPattern            = regexp.MustCompile(`^[0-9a-f]{40}$`)
	repoKeyPattern        = regexp.MustCompile(`^github:[0-9]{1,20}$`)
	refPattern            = regexp.MustCompile(`^refs/(heads|pull)/[A-Za-z0-9._/-]{1,200}$`)
	principalRegexp       = regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`)
	versionPattern        = regexp.MustCompile(`^[0-9]+$`)
	secretRefRegexp       = regexp.MustCompile(`^(file|secretmanager):[A-Za-z0-9._/-]+$`)
)

var allowedTiers = map[Kind]string{
	KindMain:    "production",
	KindStaging: "staging",
	KindPreview: "development",
	KindLocal:   "development",
}

// maxEphemeralTTL bounds proposed TTL values so an ephemeral environment
// cannot be configured to live effectively forever.
const maxEphemeralTTL = 30 * 24 * time.Hour

// Validate checks structural and semantic invariants. It never mutates state.
func (r *Record) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if r.SchemaVersion != SchemaVersion {
		add("schemaVersion must be %q", SchemaVersion)
	}
	if r.Status != StatusTemplate && r.Status != StatusMaterialized {
		add("status must be %q or %q", StatusTemplate, StatusMaterialized)
	}
	if !idPattern.MatchString(r.ID) {
		add("id %q is not a safe identifier", r.ID)
	}
	if r.ConfigVersion == "" {
		add("configVersion is required")
	}
	if !repoKeyPattern.MatchString(r.Owner.RepositoryKey) {
		add("owner.repositoryKey must be an immutable key such as github:<numeric-id>")
	}
	if r.Owner.Repository == "" {
		add("owner.repository is required")
	}
	switch {
	case r.Source.Ref == FromBuild && r.Kind == KindLocal:
	case r.Source.Ref == FromBuild:
		add("source.ref from-build is accepted only for local records")
	case !refPattern.MatchString(r.Source.Ref) || strings.Contains(r.Source.Ref, ".."):
		add("source.ref %q is not an accepted ref", r.Source.Ref)
	}
	r.validateRevision(add)
	r.validateKind(add)
	r.validateRelease(add)
	r.validateRuntime(add)
	r.validateIsolation(add)
	r.validateLifecycle(add)
	r.validateObservability(add)
	switch {
	case r.Model.Mode == "vertex":
		v := r.Model.Vertex
		switch {
		case r.Kind != KindMain:
			add("model mode vertex is allowed only on the main environment (preview, staging and local run mock)")
		case r.Model.Status != "configured" || r.Model.Provider != "vertex-followup@1":
			add("model mode vertex needs status configured and provider vertex-followup@1")
		case v == nil || !vertexProject.MatchString(v.Project) || !vertexLocation.MatchString(v.Location) || !vertexModel.MatchString(v.Model):
			add("model mode vertex needs an explicit project, regional or multi-region location (never global) and model")
		}
	case r.Isolation.Workflow.Status == Implemented:
		if r.Model.Mode != "mock" || r.Model.Status != "deterministic" || r.Model.Provider != "mock-followup@1" || r.Model.Vertex != nil {
			add("model must be mode mock / status deterministic / provider mock-followup@1 with the workflow (no live inference)")
		}
	case r.Model.Mode != "none" || r.Model.Status != "not_executed" || r.Model.Provider != "":
		add("model must be mode none / status not_executed without an implemented workflow")
	}
	return errors.Join(errs...)
}

func (r *Record) validateRevision(add func(string, ...any)) {
	switch {
	case shaPattern.MatchString(r.Source.Revision):
	case r.Source.Revision == FromBuild && r.Kind == KindLocal:
	case r.Source.Revision == Pending && r.Status == StatusTemplate:
	default:
		add("source.revision must be a 40-hex commit SHA (pending only in templates, from-build only for local)")
	}
}

func (r *Record) validateKind(add func(string, ...any)) {
	switch r.Kind {
	case KindMain:
		if r.ID != "main" || r.Source.Ref != "refs/heads/main" {
			add("main environment must have id main and ref refs/heads/main")
		}
	case KindPreview:
		if r.Source.Ref == "refs/heads/main" {
			add("a preview cannot be created from refs/heads/main")
		}
		want, err := PreviewID(r.Owner.RepositoryKey, r.Source.Ref)
		if err != nil {
			add("preview id: %v", err)
		} else if r.ID != want {
			add("preview id %q does not match derived id %q", r.ID, want)
		}
	case KindStaging:
		if r.Source.Ref != "refs/heads/main" {
			add("staging candidates are built from refs/heads/main")
		}
		switch {
		case r.Status == StatusTemplate && r.ID == "stg-pending" && r.Source.Revision == Pending:
		case shaPattern.MatchString(r.Source.Revision) && r.ID == "stg-"+r.Source.Revision[:12] && stagingPattern.MatchString(r.ID):
		default:
			add("staging id must be stg-<first 12 hex of candidate revision> (stg-pending only in templates)")
		}
	case KindLocal:
		if !localIDPattern.MatchString(r.ID) {
			add("local environment id must match local-<name>")
		}
	default:
		add("kind %q is not supported", r.Kind)
	}
}

func (r *Record) validateRelease(add func(string, ...any)) {
	rel := r.Release
	for name, v := range map[string]string{"releaseId": rel.ReleaseID, "contractVersion": rel.ContractVersion, "schemaVersion": rel.SchemaVersion} {
		if v == "" {
			add("release.%s is required (use %q or %q)", name, Pending, FromBuild)
			continue
		}
		if v == Pending && r.Status != StatusTemplate {
			add("release.%s is pending in a materialized record", name)
		}
	}
	if rel.SchemaVersion != Pending && rel.SchemaVersion != FromBuild && !versionPattern.MatchString(rel.SchemaVersion) {
		add("release.schemaVersion must be a migration version number")
	}
}

func (r *Record) validateRuntime(add func(string, ...any)) {
	rt := r.Runtime
	switch rt.Target {
	case "local":
		// WSLAB-P06 (ADR-0013 A3): lifecycle kind and runtime target are
		// independent; preview, staging and main can be realized by local
		// Compose. An isolated test scope (fixture or onboarding) prefixes
		// the project as wslab-<scope>--<id> so its daemon-wide resource
		// names never coincide with a real environment's.
		if m := composeProjectPattern.FindStringSubmatch(rt.ComposeProject); m == nil || m[2] != r.ID {
			add("runtime.composeProject must be wslab-<id> or wslab-<scope>--<id>")
		}
		if rt.Namespace.Status != NotApplicable {
			add("runtime.namespace must be not_applicable for local")
		}
		if rt.Entry != LocalEntry {
			add("runtime.entry must be the canonical %s for local", LocalEntry)
		}
	case "gke":
		// WSLAB-P07 (ADR-0015 A4): a materialized gke record owns its
		// namespace; a template keeps it planned.
		if rt.ComposeProject != "" {
			add("runtime.composeProject is only valid for local")
		}
		want := NotImplemented
		if r.Status == StatusMaterialized {
			want = Implemented
		}
		if rt.Namespace.Status != want || rt.Namespace.Value != "wslab-"+r.ID {
			add("runtime.namespace must be %s as wslab-<id> for a gke %s", want, r.Status)
		}
		if rt.Entry != CloudEntry(r.ID) {
			add("runtime.entry must be %s for gke", CloudEntry(r.ID))
		}
	default:
		add("runtime.target must be local or gke")
	}
	for _, want := range []string{"/", "/api/", "/health/", "/version"} {
		if !slices.Contains(rt.Routes, want) {
			add("runtime.routes must include %q", want)
		}
	}
	if rt.ResourceProfile == "" || rt.DeploymentProfile == "" {
		add("runtime.resourceProfile and runtime.deploymentProfile are required")
	}
}

// Principals supported by schema wslab.environment/v1 and the foundation
// migrations. They are database-scoped roles in one environment's cluster.
const (
	SupportedRuntimePrincipal   = "wslab_app_runtime"
	SupportedMigrationPrincipal = "wslab_migrator"
)

func (r *Record) validateIsolation(add func(string, ...any)) {
	db := r.Isolation.Database
	if !principalRegexp.MatchString(db.Name) || !principalRegexp.MatchString(db.RuntimePrincipal) || !principalRegexp.MatchString(db.MigrationPrincipal) {
		add("isolation.database name/principals must be safe SQL identifiers")
	}
	if db.RuntimePrincipal == db.MigrationPrincipal {
		add("isolation.database runtime and migration principals must differ")
	}
	// Schema v1 supports exactly the principals that the versioned migrations
	// grant to (database/migrations/00001_foundation_ownership.sql). A record
	// naming another principal is rejected before any database mutation; per-
	// environment principals on a shared server need a new migration and ADR.
	if db.RuntimePrincipal != SupportedRuntimePrincipal || db.MigrationPrincipal != SupportedMigrationPrincipal {
		add("isolation.database principals must be %s (runtime) and %s (migration) in %s",
			SupportedRuntimePrincipal, SupportedMigrationPrincipal, SchemaVersion)
	}
	for _, k := range []string{"runtimePassword", "migrationPassword"} {
		v, ok := db.SecretRefs[k]
		if !ok || !secretRefRegexp.MatchString(v) {
			add("isolation.database.secretRefs.%s must be a file: or secretmanager: reference", k)
		}
	}
	r.validateIdentity(add)
	r.validateWorkflow(add)
}

// validateWorkflow: local materialized environments run the P04 workflow
// scope; planned (cloud/template) records keep it not_implemented until a
// cloud prompt provides it. The outbox status always follows the workflow.
func (r *Record) validateWorkflow(add func(string, ...any)) {
	w, o := r.Isolation.Workflow, r.Isolation.Outbox
	if !strings.Contains(w.Value, r.ID) || !strings.Contains(o.Value, r.ID) {
		add("isolation.workflow and isolation.outbox values must include the environment id")
	}
	if o.Status != w.Status {
		add("isolation.outbox.status must equal isolation.workflow.status")
	}
	local := r.Runtime.Target == "local" && r.Status == StatusMaterialized
	cloud := r.Runtime.Target == "gke" && r.Status == StatusMaterialized
	switch w.Status {
	case Implemented:
		if !local && !cloud {
			add("isolation.workflow is implemented only for materialized environments")
		}
		if w.Namespace != "wslab-"+r.ID || w.TaskQueue != "wslab-"+r.ID+FollowupsQueueSuffix {
			add("isolation.workflow namespace/taskQueue must be wslab-%[1]s / wslab-%[1]s%[2]s", r.ID, FollowupsQueueSuffix)
		}
		if !frontendRegexp.MatchString(w.Frontend) {
			add("isolation.workflow.frontend must be a private host:port")
		}
		if w.RetentionHours != WorkflowRetentionHours {
			add("isolation.workflow.retentionHours must be %d", WorkflowRetentionHours)
		}
	case NotImplemented:
		if local || cloud {
			add("isolation.workflow must be implemented for a materialized environment (WSLAB-P04, WSLAB-P07)")
		}
		if w.Namespace != "" || w.TaskQueue != "" || w.Frontend != "" || w.RetentionHours != 0 {
			add("isolation.workflow names are set only when implemented")
		}
	default:
		add("isolation.workflow.status must be implemented or not_implemented")
	}
}

var frontendRegexp = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}:[0-9]{2,5}$`)

func (r *Record) validateIdentity(add func(string, ...any)) {
	id := r.Isolation.Identity
	switch id.Status {
	case NotImplemented:
		if r.Runtime.Target == "gke" && r.Status == StatusMaterialized {
			add("isolation.identity must be implemented for a materialized gke environment (WSLAB-P07)")
		}
		if !strings.Contains(id.Value, r.ID) {
			add("isolation.identity planned scope must include the environment id")
		}
		if id.Realm != "" || id.BrowserClientID != "" || id.APIAudience != "" || id.Issuer != "" || id.JWKSConnection != "" || id.Database != "" || id.DatabasePrincipal != "" ||
			id.MCPClientID != "" || id.MCPResource != "" || id.MCPRedirectURI != "" {
			add("isolation.identity: concrete identity fields require status implemented")
		}
	case Implemented:
		if r.Runtime.Target != "local" && r.Status != StatusMaterialized {
			add("isolation.identity implemented needs a materialized record")
		}
		realm := "wslab-" + r.ID
		want := map[string][2]string{
			"realm":             {id.Realm, realm},
			"browserClientId":   {id.BrowserClientID, "wslab-web-" + r.ID},
			"apiAudience":       {id.APIAudience, "wslab-api-" + r.ID},
			"issuer":            {id.Issuer, r.Runtime.Entry + KeycloakPublicPath + "/realms/" + realm},
			"database":          {id.Database, IdentityDatabase},
			"databasePrincipal": {id.DatabasePrincipal, IdentityPrincipal},
			"mcpClientId":       {id.MCPClientID, "wslab-mcp-cli-" + r.ID},
			"mcpResource":       {id.MCPResource, r.Runtime.Entry + MCPPath},
		}
		for field, v := range want {
			if v[0] != v[1] {
				add("isolation.identity.%s must be %q", field, v[1])
			}
		}
		u, err := url.Parse(id.JWKSConnection)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" ||
			u.Path != KeycloakPublicPath+"/realms/"+realm+"/protocol/openid-connect/certs" {
			add("isolation.identity.jwksConnection must be an https URL ending in %s/realms/%s/protocol/openid-connect/certs", KeycloakPublicPath, realm)
		} else if r.Runtime.Target == "gke" && u.Scheme+"://"+u.Host != ClusterEntry(r.ID) {
			// The API fetches keys over the private, TLS-verified entry of its
			// own namespace, never through the public edge or another one.
			add("isolation.identity.jwksConnection must use the in-cluster entry %s", ClusterEntry(r.ID))
		}
		if !validLoopbackRedirect(id.MCPRedirectURI) {
			add("isolation.identity.mcpRedirectUri must be http://127.0.0.1:<port>%s (exact loopback callback)", MCPCallbackPath)
		}
		if id.DatabasePrincipal == r.Isolation.Database.RuntimePrincipal || id.DatabasePrincipal == r.Isolation.Database.MigrationPrincipal ||
			id.Database == r.Isolation.Database.Name {
			add("isolation.identity database/principal must be separate from the application database")
		}
	default:
		add("isolation.identity.status must be implemented or not_implemented")
	}
}

// validLoopbackRedirect accepts only the exact IPv4 loopback callback with an
// explicit unprivileged port: no other host, scheme, path, query or fragment.
func validLoopbackRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Path != MCPCallbackPath ||
		u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.String() != raw {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	return err == nil && port >= 1024 && port <= 65535
}

func (r *Record) validateLifecycle(add func(string, ...any)) {
	lc := r.Lifecycle
	if !slices.Contains([]string{"active", "proposed"}, lc.State) {
		add("lifecycle.state must be active or proposed")
	}
	if lc.State == "proposed" && r.Status != StatusTemplate {
		add("lifecycle.state proposed is only valid in templates")
	}
	if lc.CreatedByEvent == "" {
		add("lifecycle.createdByEvent is required (pending in templates)")
	}
	if lc.EvidenceRetention.Location == "" || lc.EvidenceRetention.RetainFor == "" {
		add("lifecycle.evidenceRetention location and retainFor are required")
	}
	switch r.Kind {
	case KindMain:
		if lc.Ephemeral || lc.Expiry != nil {
			add("main is permanent: it cannot be ephemeral or have an expiry")
		}
		if lc.Protection != "permanent" {
			add("main must declare protection permanent")
		}
	case KindPreview, KindStaging:
		if !lc.Ephemeral || lc.Protection != "none" {
			add("%s environments must be ephemeral with protection none", r.Kind)
		}
		if lc.Expiry == nil {
			add("%s environments require a finite expiry", r.Kind)
			return
		}
		ttl, err1 := time.ParseDuration(lc.Expiry.TTL)
		grace, err2 := time.ParseDuration(lc.Expiry.Grace)
		if err1 != nil || err2 != nil || ttl <= 0 || grace < 0 || ttl > maxEphemeralTTL || grace > ttl {
			add("lifecycle.expiry must have finite ttl (0 < ttl <= %s) and 0 <= grace <= ttl", maxEphemeralTTL)
		}
	case KindLocal:
		if lc.Ephemeral || lc.Expiry != nil || lc.Protection != "developer-controlled" {
			add("local environments are developer-controlled: not ephemeral, no expiry")
		}
	}
}

func (r *Record) validateObservability(add func(string, ...any)) {
	o := r.Observability
	if o.ServiceNamespace != "wslab."+r.ID {
		add("observability.serviceNamespace must be wslab.<id>")
	}
	if tier, ok := allowedTiers[r.Kind]; ok && o.DeploymentTier != tier {
		add("observability.deploymentTier for %s must be %s", r.Kind, tier)
	}
	if o.OTLPEndpointRef == "" {
		add("observability.otlpEndpointRef is required")
	}
}

// Runnable reports whether the record may be used to start a runtime.
func (r *Record) Runnable() error {
	if r.Status != StatusMaterialized {
		return fmt.Errorf("environment %s is a %s and cannot be started", r.ID, r.Status)
	}
	return nil
}

// ModelPins returns the model identity an execution pins at acceptance:
// the mode, the versioned provider and, in mode vertex, the model id. The
// API (which accepts) and the worker (which prepares) derive it from the
// same record, so a mismatch is a configuration error, never a fallback.
func (m Model) ModelPins(defaultProvider string) (mode, provider, modelID string) {
	if m.Mode == "vertex" && m.Vertex != nil {
		return m.Mode, m.Provider, m.Vertex.Model
	}
	return m.Mode, defaultProvider, ""
}
