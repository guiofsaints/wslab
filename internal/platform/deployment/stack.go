package deployment

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

// Environment stack (WSLAB-P08, ADR-0015 A5): the data, identity, workflow,
// secret, network and route objects a cloud application environment owns
// besides its workloads. It is rendered only when the inputs name the
// cluster's DNS resolver (cloud.clusterDNS), so earlier offline profiles keep
// rendering the application alone.

//go:embed stack.yaml.tmpl
var stackTemplate string

// Pinned images of the stack (the same pins as platform/local/compose.yaml
// and components/temporal-main; a test keeps them equal).
var stackImages = map[string]string{
	"Postgres18": "postgres:18.7-alpine3.23@sha256:339a86bf416979bb4d3d2e30a1f9e096e7302564faff4151b804cf53463059d5",
	"Postgres16": "postgres:16.16-alpine3.23@sha256:9cd3f3bf488bc5b8baa92709d87b7dfd903e6f479bddc87052ffc34adcedfa06",
	"Keycloak":   "keycloak/keycloak:26.8.2@sha256:7e66a96e4739239070aeaf72e4c5decf0f7f682cfc725b9f7ea2b336eaba38b3",
	"Temporal":   "temporalio/server:1.32.2@sha256:7bf69188a6232fea14869b9cef3d94aa82a1601d99517f7e86c71f22da4e0670",
	"AdminTools": "temporalio/admin-tools:1.32.2@sha256:4a95866efba29d7e17ab012df5232795e8b0ad0f7d5f9d1ec4df321f7792a754",
}

// Repository files the stack carries in its ConfigMap, by key.
var stackScripts = map[string]string{
	"init-environment.sh":   "platform/local/postgres/init-environment.sh",
	"provision-identity.sh": "platform/local/postgres/provision-identity.sh",
	"keda-scaler.sql":       "database/provisioning/keda-scaler.sql",
	"provision.sh":          "platform/local/temporal/provision.sh",
	"schema.sh":             "platform/local/temporal/schema.sh",
	"namespace.sh":          "platform/local/temporal/namespace.sh",
	"dynamicconfig.yaml":    "platform/local/temporal/dynamicconfig.yaml",
	"ca.pem":                "config/cloud/internal-ca.pem",
	// The wslab Keycloak theme (presentation only), mounted as a directory.
	"theme-login.properties":   "platform/identity/themes/wslab/login/theme.properties",
	"theme-login-wslab.css":    "platform/identity/themes/wslab/login/resources/css/wslab.css",
	"theme-login-mark.svg":     "platform/identity/themes/wslab/login/resources/img/mark.svg",
	"theme-account.properties": "platform/identity/themes/wslab/account/theme.properties",
	"theme-admin.properties":   "platform/identity/themes/wslab/admin/theme.properties",
	"theme-email.properties":   "platform/identity/themes/wslab/email/theme.properties",
	"theme-welcome.properties": "platform/identity/themes/wslab/welcome/theme.properties",
}

type stackKey struct{ Key, Remote string }
type stackSecret struct {
	Name string
	Keys []stackKey
}

type stackData struct {
	ID, NS, Host, Project, Zone, Cluster, ClusterDNS string
	Main                                             bool
	DB, Migrator, Runtime, IdentityDB, IdentityUser  string
	WorkflowApp, WorkflowRetention                   string
	PGSize, PGCPU, PGMem, PGCPULimit, PGMemLimit     string
	KCCPU, KCMem, KCMemLimit                         string
	CAPem                                            string
	Images                                           map[string]string
	Scripts                                          map[string]string
	Secrets                                          []stackSecret
}

// Stacked reports whether the plan renders the environment stack.
func (p *Plan) Stacked() bool { return p.Inputs.Cloud.ClusterDNS != "" }

// repoRoot is the directory holding go.mod above the inputs file.
func repoRoot(from string) (string, error) {
	dir, err := filepath.Abs(from)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("render inputs: no go.mod above the inputs file")
		}
		dir = parent
	}
}

func (p *Plan) loadStack(inputsDir string) error {
	// The stack files are repository files: found above the inputs file, or
	// else above the working directory (inputs written outside a checkout).
	root, err := repoRoot(inputsDir)
	if err != nil {
		if root, err = repoRoot("."); err != nil {
			return err
		}
	}
	p.stackFiles = map[string]string{}
	for key, rel := range stackScripts {
		b, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // fixed repository paths
		if err != nil {
			return fmt.Errorf("render inputs: stack file %s: %w", rel, err)
		}
		p.stackFiles[key] = strings.TrimRight(string(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))), "\n")
	}
	if !strings.HasPrefix(p.stackFiles["ca.pem"], "-----BEGIN CERTIFICATE-----") {
		return errors.New("render inputs: config/cloud/internal-ca.pem is not a PEM certificate")
	}
	return nil
}

// RenderStack renders the environment stack objects (nil when not stacked).
func RenderStack(p *Plan) ([]Object, error) {
	if !p.Stacked() {
		return nil, nil
	}
	r := p.Record
	host := strings.TrimPrefix(r.Runtime.Entry, "https://")
	main := r.Kind == environment.KindMain
	d := stackData{
		ID: r.ID, NS: p.Namespace(), Host: host, Project: p.Inputs.Cloud.GCPProject,
		Zone: p.Inputs.Cloud.Zone, Cluster: p.Inputs.Cloud.Cluster, ClusterDNS: p.Inputs.Cloud.ClusterDNS, Main: main,
		DB: r.Isolation.Database.Name, Migrator: r.Isolation.Database.MigrationPrincipal, Runtime: r.Isolation.Database.RuntimePrincipal,
		IdentityDB: r.Isolation.Identity.Database, IdentityUser: r.Isolation.Identity.DatabasePrincipal,
		WorkflowApp: "{app.kubernetes.io/name: wslab-workflow}", WorkflowRetention: strconv.Itoa(max(r.Isolation.Workflow.RetentionHours, environment.WorkflowRetentionHours)) + "h",
		PGSize: "2Gi", PGCPU: "100m", PGMem: "256Mi", PGCPULimit: "500m", PGMemLimit: "512Mi",
		KCCPU: "200m", KCMem: "640Mi", KCMemLimit: "896Mi",
		CAPem: p.stackFiles["ca.pem"], Images: stackImages, Scripts: p.stackFiles,
	}
	if main { // the capacity profile's main group; the platform's Temporal tier (components/temporal-main)
		d.WorkflowApp = "{app: main-workflow}"
		d.PGSize, d.PGCPU, d.PGMem, d.PGCPULimit, d.PGMemLimit = "5Gi", "250m", "512Mi", "1", "1Gi"
		d.KCCPU, d.KCMem, d.KCMemLimit = "250m", "768Mi", "1Gi"
	}
	d.Secrets = []stackSecret{
		{"wslab-postgres", []stackKey{{"superuser", "postgres-superuser-password"}, {"migrator", "migrator-password"}, {"runtime", "app-runtime-password"}}},
		{runtimeSecret, []stackKey{{"password", "app-runtime-password"}}},
		{migratorSecret, []stackKey{{"password", "migrator-password"}}},
		{scalerSecret, []stackKey{{"password", "keda-scaler-password"}}},
		{"wslab-keycloak", []stackKey{{"db-password", "identity-db-password"}, {"bootstrap-secret", "keycloak-bootstrap-secret"}}},
		{entryTLSSecret, []stackKey{{"tls.crt", "entry-tls-crt"}, {"tls.key", "entry-tls-key"}}},
	}
	if !main {
		d.Secrets = append(d.Secrets, stackSecret{"workflow-db", []stackKey{
			{"temporal_superuser_password", "workflow-superuser"}, {"temporal_schema_password", "workflow-schema"},
			{"temporal_runtime_password", "workflow-runtime"}}})
	}
	tmpl, err := template.New("stack").Option("missingkey=error").Funcs(template.FuncMap{
		"indent": func(n int, s string) string {
			pad := strings.Repeat(" ", n)
			return pad + strings.ReplaceAll(s, "\n", "\n"+pad)
		},
	}).Parse(stackTemplate)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := tmpl.Execute(&b, d); err != nil {
		return nil, fmt.Errorf("render the environment stack: %w", err)
	}
	objs, err := ParseManifests(b.Bytes())
	if err != nil {
		return nil, err
	}
	for _, o := range objs {
		md := mp(o, "metadata")
		labels := mp(md, "labels")
		if labels == nil {
			labels = map[string]any{}
			md["labels"] = labels
		}
		for k, v := range p.stackLabels() {
			labels[k] = v
		}
	}
	return objs, nil
}

// stackManager marks stack objects, so Check can tell them from the
// application render it validates with its strict per-kind rules.
const stackManager = "wslabdeploy-stack"

func (p *Plan) stackLabels() map[string]any {
	return map[string]any{
		"app.kubernetes.io/instance":   p.Inputs.Environment.ID,
		"app.kubernetes.io/part-of":    "wslab",
		"app.kubernetes.io/managed-by": stackManager,
		"dev.wslab.environment.id":     p.Inputs.Environment.ID,
		"dev.wslab.environment.kind":   p.Inputs.Environment.Kind,
	}
}

// pinnedThirdParty accepts a third-party image the way the platform
// components pin them: an optional tag for humans, always a digest.
var pinnedThirdParty = regexp.MustCompile(`^[a-z0-9][a-z0-9./_-]*(:[A-Za-z0-9._-]+)?@sha256:[0-9a-f]{64}$`)

// stackKinds are the apiVersion/kinds the stack template may emit.
var stackKinds = map[string]bool{
	"v1/ServiceAccount": true, "v1/ConfigMap": true, "v1/Service": true, "v1/PersistentVolumeClaim": true,
	"apps/v1/Deployment": true, "apps/v1/StatefulSet": true, "batch/v1/Job": true,
	"external-secrets.io/v1/SecretStore": true, "external-secrets.io/v1/ExternalSecret": true,
	"networking.k8s.io/v1/NetworkPolicy": true, "gateway.networking.k8s.io/v1/HTTPRoute": true,
	"networking.gke.io/v1/HealthCheckPolicy": true, "networking.gke.io/v1/GCPBackendPolicy": true,
}

// CheckStack validates the environment stack offline: allowed kinds, pinned
// schemas where the repository has them, ownership labels, namespace, no
// rendered Secret, digest-pinned images, secrets read only from this
// environment's Secret Manager names, Service selectors that select a stack
// workload, and a public route only for the environment's own host.
func CheckStack(p *Plan, objs []Object) error {
	schemas, err := compiledSchemas()
	if err != nil {
		return err
	}
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	id, ns := p.Inputs.Environment.ID, p.Namespace()
	host := strings.TrimPrefix(p.Record.Runtime.Entry, "https://")
	want := p.stackLabels()
	seen := map[string]bool{}
	var workloads []Object
	for _, o := range objs {
		apiVersion, kind, name := str(o, "apiVersion"), str(o, "kind"), str(o, "metadata", "name")
		ref := fmt.Sprintf("%s %s/%s", apiVersion, kind, name)
		key := apiVersion + "/" + kind
		if !stackKinds[key] {
			add("%s: apiVersion/kind is not allowed in the environment stack", ref)
			continue
		}
		if sch, ok := schemas[key]; ok {
			if err := validateSchema(sch, o); err != nil {
				add("%s: schema: %v", ref, err)
			}
		}
		if seen[key+"|"+name] {
			add("%s: duplicate object", ref)
		}
		seen[key+"|"+name] = true
		if got := str(o, "metadata", "namespace"); got != ns {
			add("%s: must live in namespace %s, not %q", ref, ns, got)
		}
		labels := mp(o, "metadata", "labels")
		for k, v := range want {
			if labels[k] != v {
				add("%s: label %s must be %q, got %v", ref, k, v, labels[k])
			}
		}
		switch kind {
		case "Deployment", "StatefulSet", "Job":
			if kind != "Job" {
				workloads = append(workloads, o)
			} else if h := str(o, "metadata", "annotations", argoHook); h != "Sync" {
				// A PostSync hook runs only once every Sync-phase object is
				// healthy, so nothing of the sync may wait for what it makes.
				add("%s: a stack Job must be an Argo CD Sync hook, got %q", ref, h)
			}
			pod := mp(o, "spec", "template", "spec")
			for _, field := range []string{"initContainers", "containers"} {
				for _, c := range list(pod, field) {
					if img := str(c, "image"); !pinnedThirdParty.MatchString(img) {
						add("%s: container %s image %q must be pinned by digest", ref, str(c, "name"), img)
					}
				}
			}
		case "ExternalSecret":
			for _, d := range list(o, "spec", "data") {
				if k := str(d, "remoteRef", "key"); !strings.HasPrefix(k, "wslab-"+id+"-") {
					add("%s: remote secret %q is not this environment's", ref, k)
				}
			}
		case "HTTPRoute":
			for _, h := range list(o, "spec", "hostnames") {
				if h != host {
					add("%s: hostname %v must be %s", ref, h, host)
				}
			}
		}
	}
	for _, o := range objs {
		if str(o, "kind") != "Service" {
			continue
		}
		sel := mp(o, "spec", "selector")
		ok := false
		for _, w := range workloads {
			ok = ok || matches(sel, mp(w, "spec", "template", "metadata", "labels"))
		}
		if !ok {
			add("Service %s: selector matches no stack workload", str(o, "metadata", "name"))
		}
	}
	return errors.Join(errs...)
}

// StackSecretIDs lists the Secret Manager secrets the stack reads, in the
// order the lifecycle engine creates them for an ephemeral environment.
func StackSecretIDs(id string, main bool) []string {
	names := []string{"postgres-superuser-password", "app-runtime-password", "migrator-password",
		"keda-scaler-password", "identity-db-password", "keycloak-bootstrap-secret", "entry-tls-crt", "entry-tls-key"}
	if !main {
		names = append(names, "workflow-superuser", "workflow-schema", "workflow-runtime")
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "wslab-" + id + "-" + n
	}
	return out
}
