package cloud

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

type obj map[string]any

func loadDocs(t *testing.T, path string) []obj {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var out []obj
	for {
		var o obj
		err := dec.Decode(&o)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if o != nil {
			out = append(out, o)
		}
	}
}

func get(o any, path ...string) any {
	for _, p := range path {
		m, ok := o.(obj)
		if !ok {
			if mm, ok2 := o.(map[string]any); ok2 {
				m = mm
			} else {
				return nil
			}
		}
		o = m[p]
	}
	return o
}

func platformObjects(t *testing.T) map[string][]obj {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "platform", "gcp-study", "components", "*", "*.yaml"))
	if len(files) == 0 {
		t.Fatal("no platform manifests")
	}
	out := map[string][]obj{}
	for _, f := range files {
		if strings.HasSuffix(f, "values.yaml") {
			continue
		}
		out[f] = loadDocs(t, f)
	}
	return out
}

// The cloud main engine must run the exact local workflow procedures.
func TestWorkflowScriptsMatchLocal(t *testing.T) {
	root := repoRoot(t)
	docs := loadDocs(t, filepath.Join(root, "platform/gcp-study/components/temporal-main/scripts.yaml"))
	data := get(docs[0], "data").(obj)
	for key, local := range map[string]string{
		"provision.sh": "platform/local/temporal/provision.sh", "schema.sh": "platform/local/temporal/schema.sh",
		"namespace.sh": "platform/local/temporal/namespace.sh", "dynamicconfig.yaml": "platform/local/temporal/dynamicconfig.yaml",
	} {
		want, err := os.ReadFile(filepath.Join(root, local))
		if err != nil {
			t.Fatal(err)
		}
		if data[key] != string(want) {
			t.Errorf("%s drifted from %s", key, local)
		}
	}
}

var allowedHosts = map[string]bool{
	"argocd.rdv2.tmp.site": true, "grafana.rdv2.tmp.site": true, "temporal.rdv2.tmp.site": true,
	"sso.rdv2.tmp.site": true, "keycloak-admin.rdv2.tmp.site": true,
}

func TestPlatformManifestPolicy(t *testing.T) {
	for f, docs := range platformObjects(t) {
		name := filepath.Base(filepath.Dir(f)) + "/" + filepath.Base(f)
		for _, o := range docs {
			kind, _ := o["kind"].(string)
			meta := fmtName(o)
			switch kind {
			case "Service":
				if ty, _ := get(o, "spec", "type").(string); ty != "" && ty != "ClusterIP" {
					t.Errorf("%s %s: service type %s exposes a node or load balancer", name, meta, ty)
				}
			case "ServiceAccount":
				if b, ok := o["automountServiceAccountToken"].(bool); !ok || b {
					t.Errorf("%s %s: token automount must be explicitly false", name, meta)
				}
			case "HTTPRoute":
				if isRedirectOnly(o) {
					continue
				}
				for _, h := range get(o, "spec", "hostnames").([]any) {
					if !allowedHosts[h.(string)] {
						t.Errorf("%s %s: host %v is not in the published access matrix", name, meta, h)
					}
				}
				for _, p := range get(o, "spec", "parentRefs").([]any) {
					if get(p, "name") != "rdv2-edge" || get(p, "sectionName") != "https" {
						t.Errorf("%s %s: routes attach only to the rdv2-edge https listener", name, meta)
					}
				}
			case "Deployment", "StatefulSet", "Job":
				spec := get(o, "spec", "template", "spec")
				if b, ok := get(spec, "automountServiceAccountToken").(bool); !ok || b {
					t.Errorf("%s %s: pod token automount must be explicitly false", name, meta)
				}
				for _, c := range get(spec, "containers").([]any) {
					for _, k := range []string{"requests", "limits"} {
						r := get(c, "resources", k)
						if get(r, "cpu") == nil || get(r, "memory") == nil {
							t.Errorf("%s %s: container %v lacks cpu/memory %s", name, meta, get(c, "name"), k)
						}
					}
					img, _ := get(c, "image").(string)
					if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(img) {
						t.Errorf("%s %s: image %q is not digest-pinned", name, meta, img)
					}
					if get(c, "securityContext", "allowPrivilegeEscalation") != false {
						t.Errorf("%s %s: container %v may escalate privileges", name, meta, get(c, "name"))
					}
				}
			case "ClusterSecretStore", "ClusterExternalSecret":
				t.Errorf("%s %s: cluster-wide secret stores are not allowed", name, meta)
			}
		}
	}
}

// The Keycloak admin console and the master realm are privileged: they may
// be routed only on the admin host. By owner decision that host is public
// with Keycloak's own login and no Identity-Aware Proxy (ADR-0015 A1), so
// every backend of it must at least carry the edge policy that rate-limits
// login attempts (P07-A13).
func TestKeycloakAdminRoutesStayOnAdminHost(t *testing.T) {
	const adminHost = "keycloak-admin.rdv2.tmp.site"
	limited := map[string]bool{}
	var routes []obj
	for _, docs := range platformObjects(t) {
		for _, o := range docs {
			switch o["kind"] {
			case "GCPBackendPolicy":
				if get(o, "spec", "default", "securityPolicy") == "rdv2-edge" {
					limited[asString(get(o, "metadata", "namespace"))+"/"+asString(get(o, "spec", "targetRef", "name"))] = true
				}
			case "HTTPRoute":
				routes = append(routes, o)
			}
		}
	}
	seen := false
	for _, o := range routes {
		if isRedirectOnly(o) {
			continue
		}
		hosts, _ := get(o, "spec", "hostnames").([]any)
		onAdmin := len(hosts) == 1 && hosts[0] == adminHost
		for _, h := range hosts {
			if h == adminHost && !onAdmin {
				t.Errorf("%s: the admin host must not share a route with other hosts", fmtName(o))
			}
		}
		rules, _ := get(o, "spec", "rules").([]any)
		for _, r := range rules {
			refs, _ := get(r, "backendRefs").([]any)
			keycloak := false
			for _, b := range refs {
				keycloak = keycloak || strings.HasPrefix(asString(get(b, "name")), "platform-keycloak")
			}
			if keycloak && !onAdmin {
				// Product-facing Keycloak routes are an allowlist: the operator
				// realm and static resources only.
				matches, _ := get(r, "matches").([]any)
				if len(matches) == 0 {
					t.Errorf("%s: a Keycloak route outside the admin host needs explicit path matches", fmtName(o))
				}
				for _, m := range matches {
					v := asString(get(m, "path", "value"))
					if !strings.HasPrefix(v, "/auth/realms/rdv2-ops/") && !strings.HasPrefix(v, "/auth/resources/") {
						t.Errorf("%s: path %q reaches Keycloak beyond the operator realm outside the admin host", fmtName(o), v)
					}
				}
			}
			if !onAdmin {
				continue
			}
			seen = true
			for _, b := range refs {
				key := asString(get(o, "metadata", "namespace")) + "/" + asString(get(b, "name"))
				if !limited[key] {
					t.Errorf("%s: backend %s on the admin host has no GCPBackendPolicy with the rdv2-edge security policy", fmtName(o), key)
				}
			}
		}
	}
	if !seen {
		t.Error("no route on the admin host: the published access matrix lists it")
	}
}

// Operator login is user name and password only by owner decision (ADR-0015
// A1). What must then hold in the Git realm: temporary lockout is the guard
// against guessing, nobody can self-register or reset a password by mail, no
// required action is forced on a new user, no user or credential is in Git,
// and the only realm administration role goes to rdv2-operators.
func TestOperatorRealmLogin(t *testing.T) {
	login, err := LoadRealmLogin(filepath.Join(repoRoot(t), "platform/gcp-study/components/identity/realm.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lines := "\n" + strings.Join(login.Lines(), "\n") + "\n"
	for _, want := range []string{
		"\nrealm=rdv2-ops\n",
		"\nset:bruteForceProtected=true\n", "\nset:permanentLockout=false\n",
		"\naction:CONFIGURE_TOTP=false\n", "\naction:UPDATE_PASSWORD=false\n",
		"\ngroup:rdv2-operators\n", "\ngroup:rdv2-viewers\n",
		"\ngrant:rdv2-operators=realm-management/realm-admin\n",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("realm login settings lack %q", strings.TrimSpace(want))
		}
	}
	if n := strings.Count(lines, "\ngrant:"); n != 1 {
		t.Errorf("%d group role grants, want only realm-admin for rdv2-operators", n)
	}

	docs := loadDocs(t, filepath.Join(repoRoot(t), "platform/gcp-study/components/identity/realm.yaml"))
	var realm map[string]any
	if err := json.Unmarshal([]byte(asString(get(docs[0], "data", "rdv2-ops-realm.json"))), &realm); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"registrationAllowed", "resetPasswordAllowed"} {
		if realm[k] != false {
			t.Errorf("%s must be false", k)
		}
	}
	if !strings.Contains(asString(realm["passwordPolicy"]), "length(14)") {
		t.Error("the password policy must keep a minimum length of 14")
	}
	if users, _ := realm["users"].([]any); len(users) != 0 {
		t.Error("the realm file must not define users")
	}
}

// Argo CD resolves `$<secret>:<key>` in its configuration only from Secrets
// of its own namespace labelled app.kubernetes.io/part-of=argocd. A missing
// Secret is not an error at sync time: the literal reference is sent as the
// value, which for the OIDC client secret fails every login at the token
// exchange. Each reference must be produced by an ExternalSecret here.
func TestArgoCDSecretReferencesExist(t *testing.T) {
	values, err := os.ReadFile(filepath.Join(repoRoot(t), "platform/gcp-study/bootstrap/argocd-values.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`\$([a-z0-9][a-z0-9.-]*):([A-Za-z0-9._-]+)`).FindAllStringSubmatch(string(values), -1)
	if len(refs) == 0 {
		t.Fatal("no secret reference in the Argo CD values: the OIDC client secret is expected")
	}
	produced := map[string]bool{}
	for _, docs := range platformObjects(t) {
		for _, o := range docs {
			if o["kind"] != "ExternalSecret" || get(o, "metadata", "namespace") != "argocd" {
				continue
			}
			if get(o, "spec", "target", "template", "metadata", "labels", "app.kubernetes.io/part-of") != "argocd" {
				continue
			}
			data, _ := get(o, "spec", "data").([]any)
			for _, d := range data {
				produced[asString(get(o, "spec", "target", "name"))+":"+asString(get(d, "secretKey"))] = true
			}
		}
	}
	for _, r := range refs {
		if !produced[r[1]+":"+r[2]] {
			t.Errorf("argocd-values.yaml references $%s:%s, but no labelled ExternalSecret in argocd produces it", r[1], r[2])
		}
	}
}

// Every ExternalSecret may only name secrets that OpenTofu lets its
// namespace read (identity of the reader is <namespace>/rdv2-secrets).
func TestExternalSecretsMatchGrants(t *testing.T) {
	root := repoRoot(t)
	tf, err := os.ReadFile(filepath.Join(root, "infra/gcp/study/secrets.tf"))
	if err != nil {
		t.Fatal(err)
	}
	grants := map[string]map[string]bool{}
	for _, m := range regexp.MustCompile(`"(rdv2-[a-z0-9-]+)"\s*=\s*\[([^\]]*)\]`).FindAllStringSubmatch(string(tf), -1) {
		for _, ns := range regexp.MustCompile(`"([a-z0-9-]+)"`).FindAllStringSubmatch(m[2], -1) {
			if grants[ns[1]] == nil {
				grants[ns[1]] = map[string]bool{}
			}
			grants[ns[1]][m[1]] = true
		}
	}
	grants["rdv2-probe-a"] = map[string]bool{"rdv2-probe-a-synthetic": true}
	for f, docs := range platformObjects(t) {
		for _, o := range docs {
			if o["kind"] != "ExternalSecret" {
				continue
			}
			ns, _ := get(o, "metadata", "namespace").(string)
			for _, d := range get(o, "spec", "data").([]any) {
				key, _ := get(d, "remoteRef", "key").(string)
				if grants[ns][key] {
					continue
				}
				if get(o, "metadata", "name") == "foreign-synthetic" {
					continue // the deliberate negative probe
				}
				t.Errorf("%s: %s/%v reads %s without a grant", filepath.Base(f), ns, get(o, "metadata", "name"), key)
			}
		}
	}
}

// isRedirectOnly accepts the port-80 route: http listener, no backend, only
// an HTTPS redirect filter.
func isRedirectOnly(o obj) bool {
	parents, _ := get(o, "spec", "parentRefs").([]any)
	rules, _ := get(o, "spec", "rules").([]any)
	if len(parents) != 1 || get(parents[0], "sectionName") != "http" || len(rules) == 0 {
		return false
	}
	for _, r := range rules {
		if get(r, "backendRefs") != nil {
			return false
		}
		f, _ := get(r, "filters").([]any)
		if len(f) != 1 || get(f[0], "type") != "RequestRedirect" || get(f[0], "requestRedirect", "scheme") != "https" {
			return false
		}
	}
	return true
}

func fmtName(o obj) string {
	return strings.TrimSpace(strings.Join([]string{asString(get(o, "metadata", "namespace")), asString(get(o, "metadata", "name"))}, "/"))
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

// TestPublishWorkflowMatchesFederation: the workload identity condition
// names the publication workflow by path; that workflow must exist, run
// only on main, and be the only job holding id-token: write.
func TestPublishWorkflowMatchesFederation(t *testing.T) {
	root := repoRoot(t)
	tf, err := os.ReadFile(filepath.Join(root, "infra/gcp/study/identity.tf"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`/(\.github/workflows/[a-z-]+\.yml)@refs/heads/main`).FindSubmatch(tf)
	if m == nil {
		t.Fatal("identity.tf does not pin a workflow path")
	}
	b, err := os.ReadFile(filepath.Join(root, string(m[1])))
	if err != nil {
		t.Fatalf("pinned workflow %s: %v", m[1], err)
	}
	var wf struct {
		On          map[string]any `yaml:"on"`
		Permissions map[string]string
		Jobs        map[string]struct {
			Permissions map[string]string
			Steps       []struct{ Uses string }
		}
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	if _, ok := wf.On["workflow_dispatch"]; len(wf.On) != 2 || !ok {
		t.Errorf("triggers must be push to main and workflow_dispatch only: %v", wf.On)
	}
	if push, _ := wf.On["push"].(map[string]any); push == nil || len(push["branches"].([]any)) != 1 || push["branches"].([]any)[0] != "main" {
		t.Errorf("push trigger must be main only: %v", wf.On["push"])
	}
	if wf.Permissions["id-token"] != "" {
		t.Error("id-token must not be granted at workflow level")
	}
	pinned := regexp.MustCompile(`^[a-z0-9-]+/[a-z0-9-]+@[0-9a-f]{40}$`)
	for name, j := range wf.Jobs {
		if j.Permissions["id-token"] == "write" && name != "publish" {
			t.Errorf("job %s holds id-token: write", name)
		}
		for _, s := range j.Steps {
			if s.Uses != "" && !pinned.MatchString(s.Uses) {
				t.Errorf("job %s: action %s is not pinned to a commit", name, s.Uses)
			}
		}
	}
}
