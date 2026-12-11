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
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

func readFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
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

// The platform Keycloak must serve the exact repository theme.
func TestKeycloakThemeMatchesSource(t *testing.T) {
	root := repoRoot(t)
	docs := loadDocs(t, filepath.Join(root, "platform/gcp-study/components/identity/theme.yaml"))
	data := get(docs[0], "data").(obj)
	for key, src := range map[string]string{
		"login.properties": "login/theme.properties", "login-wslab.css": "login/resources/css/wslab.css",
		"login-mark.svg": "login/resources/img/mark.svg", "account.properties": "account/theme.properties",
		"admin.properties": "admin/theme.properties", "email.properties": "email/theme.properties",
		"welcome.properties": "welcome/theme.properties",
	} {
		want, err := os.ReadFile(filepath.Join(root, "platform/identity/themes/wslab", src))
		if err != nil {
			t.Fatal(err)
		}
		if data[key] != string(want) {
			t.Errorf("%s drifted from platform/identity/themes/wslab/%s", key, src)
		}
	}
}

var allowedHosts = map[string]bool{
	"argocd.wslab.tmp.site": true, "grafana.wslab.tmp.site": true, "temporal.wslab.tmp.site": true,
	"sso.wslab.tmp.site": true, "keycloak-admin.wslab.tmp.site": true, "main.wslab.tmp.site": true,
}

// publicBackends is the whole published surface: each host reaches one
// Service port, the HTTP port of a human-facing tool. A route to anything
// else (a database, Temporal gRPC, OTLP, a management port) fails here.
var publicBackends = map[string]string{
	"argocd.wslab.tmp.site":         "argocd/argocd-server:80",
	"grafana.wslab.tmp.site":        "wslab-observability/grafana:3000",
	"temporal.wslab.tmp.site":       "wslab-platform/temporal-ui:8080",
	"sso.wslab.tmp.site":            "wslab-platform/platform-keycloak:8080",
	"keycloak-admin.wslab.tmp.site": "wslab-platform/platform-keycloak-admin:8080",
	"main.wslab.tmp.site":           "wslab-main/wslab-page:8080",
}

// Every public backend carries the edge policy (rate limit, body size, the
// closed webhook) and has every request logged: with a shared operator
// account the load balancer log is the record of who did what from where.
func TestPublicBackendsAreTheAccessMatrix(t *testing.T) {
	guarded := map[string]bool{}
	routed := map[string]bool{}
	for _, docs := range platformObjects(t) {
		for _, o := range docs {
			switch o["kind"] {
			case "GCPBackendPolicy":
				d := get(o, "spec", "default")
				if get(d, "securityPolicy") == "wslab-edge" && get(d, "logging", "enabled") == true && get(d, "logging", "sampleRate") == 1000000 {
					guarded[asString(get(o, "metadata", "namespace"))+"/"+asString(get(o, "spec", "targetRef", "name"))] = true
				}
				if get(d, "iap") != nil && get(d, "iap", "enabled") != false {
					t.Errorf("%s: IAP is configured; ADR-0015 A1 turned it off and re-enabling it is an owner decision", fmtName(o))
				}
			case "HTTPRoute":
				if isRedirectOnly(o) {
					continue
				}
				hosts := stringsOf(get(o, "spec", "hostnames"))
				if len(hosts) != 1 {
					t.Errorf("%s: a route serves exactly one published host, not %v", fmtName(o), hosts)
					continue
				}
				rules, _ := get(o, "spec", "rules").([]any)
				for _, r := range rules {
					refs, _ := get(r, "backendRefs").([]any)
					if len(refs) != 1 {
						t.Errorf("%s: a rule has %d backends", fmtName(o), len(refs))
					}
					for _, b := range refs {
						if get(b, "namespace") != nil || get(b, "kind") != nil && get(b, "kind") != "Service" {
							t.Errorf("%s: a backend must be a Service of the route's own namespace", fmtName(o))
						}
						port, _ := get(b, "port").(int)
						key := asString(get(o, "metadata", "namespace")) + "/" + asString(get(b, "name"))
						if got := key + ":" + strconv.Itoa(port); got != publicBackends[hosts[0]] {
							t.Errorf("%s: host %s reaches %s, the access matrix says %s", fmtName(o), hosts[0], got, publicBackends[hosts[0]])
						}
						routed[key] = true
					}
				}
			}
		}
	}
	if len(routed) != len(publicBackends) {
		t.Errorf("%d public backends are routed, the access matrix lists %d", len(routed), len(publicBackends))
	}
	for key := range routed {
		if !guarded[key] {
			t.Errorf("backend %s lacks a GCPBackendPolicy with the wslab-edge policy and full request logging", key)
		}
	}
}

// What each tool refuses before login is configuration, not a default to
// rely on: the settings the access matrix and ADR-0015 A1 name are pinned.
func TestToolsRefuseAnonymousAccess(t *testing.T) {
	var argo map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, "platform/gcp-study/bootstrap/argocd-values.yaml")), &argo); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"admin.enabled": "false", "users.anonymous.enabled": "false", "exec.enabled": "false"} {
		if got := get(argo, "configs", "cm", k); got != want {
			t.Errorf("argocd-cm %s = %v, want %q", k, got, want)
		}
	}
	if got := get(argo, "configs", "rbac", "policy.default"); got != "" {
		t.Errorf("Argo CD policy.default = %v: a signed-in user without a group must get nothing", got)
	}
	policy := asString(get(argo, "configs", "rbac", "policy.csv"))
	if strings.TrimSpace(policy) != "g, wslab-operators, role:admin\ng, wslab-viewers, role:readonly" {
		t.Errorf("Argo CD policy.csv is not the two group mappings:\n%s", policy)
	}
	if get(argo, "dex", "enabled") != false {
		t.Error("the bundled Dex must stay disabled")
	}

	want := map[string]string{
		"GF_AUTH_ANONYMOUS_ENABLED": "false", "GF_AUTH_DISABLE_LOGIN_FORM": "true", "GF_AUTH_BASIC_ENABLED": "false",
		"GF_USERS_ALLOW_SIGN_UP": "false", "GF_SECURITY_COOKIE_SECURE": "true",
		"GF_AUTH_GENERIC_OAUTH_ROLE_ATTRIBUTE_STRICT": "true", "GF_AUTH_GENERIC_OAUTH_ALLOW_ASSIGN_GRAFANA_ADMIN": "false",
		"GF_AUTH_GENERIC_OAUTH_USE_PKCE": "true",
		// Served before login unless switched off.
		"GF_METRICS_ENABLED": "false", "GF_PUBLIC_DASHBOARDS_ENABLED": "false", "GF_SNAPSHOTS_ENABLED": "false",
		"TEMPORAL_AUTH_ENABLED": "true", "TEMPORAL_DISABLE_WRITE_ACTIONS": "true",
		"KC_METRICS_ENABLED": "false",
	}
	got := map[string]string{}
	for _, docs := range platformObjects(t) {
		for _, o := range docs {
			if o["kind"] != "Deployment" && o["kind"] != "StatefulSet" {
				continue
			}
			containers, _ := get(o, "spec", "template", "spec", "containers").([]any)
			for _, c := range containers {
				env, _ := get(c, "env").([]any)
				for _, e := range env {
					if v, ok := get(e, "value").(string); ok {
						got[asString(get(e, "name"))] = v
					}
				}
			}
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if m := got["GF_AUTH_GENERIC_OAUTH_ROLE_ATTRIBUTE_PATH"]; !strings.Contains(m, "'wslab-operators') && 'Admin'") || !strings.Contains(m, "'wslab-viewers') && 'Viewer'") || strings.Contains(m, "GrafanaAdmin") {
		t.Errorf("Grafana role mapping is not operators to Admin and viewers to Viewer: %s", m)
	}
}

// Kustomize rewrites a reference to a generated ConfigMap (whose name gets a
// content hash) only when the referring object and the generator share a
// namespace. A component with a generator therefore sets the namespace in
// its kustomization, and every object it lists agrees with it; otherwise a
// pod mounts the unhashed name and never starts (P07 main page, 2026-12-09).
// The page on an application host serves only "/" and the health check:
// while no release is promoted, the application routes fail closed instead
// of answering with the page (WSLAB-P07-A14).
func TestPageServesOnlyItself(t *testing.T) {
	conf := readFile(t, "platform/gcp-study/components/page/site/page.conf.template")
	locations := regexp.MustCompile(`(?m)^\s*location\s+([^{]+?)\s*\{`).FindAllStringSubmatch(conf, -1)
	got := []string{}
	for _, m := range locations {
		got = append(got, m[1])
	}
	if strings.Join(got, "|") != "= /healthz|/|= /" {
		t.Errorf("page locations are %q; want exactly = /healthz, / (404) and = /", got)
	}
	if !regexp.MustCompile(`location / \{\s*return 404;\s*\}`).MatchString(conf) {
		t.Error("the page's catch-all location must return 404")
	}
}

func TestKustomizeGeneratorsShareTheNamespace(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(t), "platform", "gcp-study", "components", "*", "kustomization.yaml"))
	for _, f := range files {
		k := loadDocs(t, f)[0]
		if k["configMapGenerator"] == nil && k["secretGenerator"] == nil {
			continue
		}
		ns := asString(k["namespace"])
		if ns == "" {
			t.Errorf("%s: a component with a generator must set its namespace", f)
			continue
		}
		for _, r := range stringsOf(k["resources"]) {
			for _, o := range loadDocs(t, filepath.Join(filepath.Dir(f), r)) {
				if got := get(o, "metadata", "namespace"); got != nil && got != ns {
					t.Errorf("%s: %s is in namespace %v, the kustomization in %s", f, fmtName(o), got, ns)
				}
			}
		}
	}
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
					if get(p, "name") != "wslab-edge" || get(p, "sectionName") != "https" {
						t.Errorf("%s %s: routes attach only to the wslab-edge https listener", name, meta)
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
	const adminHost = "keycloak-admin.wslab.tmp.site"
	limited := map[string]bool{}
	var routes []obj
	for _, docs := range platformObjects(t) {
		for _, o := range docs {
			switch o["kind"] {
			case "GCPBackendPolicy":
				if get(o, "spec", "default", "securityPolicy") == "wslab-edge" {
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
					if !strings.HasPrefix(v, "/auth/realms/wslab-ops/") && !strings.HasPrefix(v, "/auth/resources/") {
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
					t.Errorf("%s: backend %s on the admin host has no GCPBackendPolicy with the wslab-edge security policy", fmtName(o), key)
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
// and the only realm administration role goes to wslab-operators.
func TestOperatorRealmLogin(t *testing.T) {
	login, err := LoadRealmLogin(filepath.Join(repoRoot(t), "platform/gcp-study/components/identity/realm.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lines := "\n" + strings.Join(login.Lines(), "\n") + "\n"
	for _, want := range []string{
		"\nrealm=wslab-ops\n",
		"\nset:bruteForceProtected=true\n", "\nset:permanentLockout=false\n",
		"\naction:CONFIGURE_TOTP=false\n", "\naction:UPDATE_PASSWORD=false\n",
		"\ngroup:wslab-operators\n", "\ngroup:wslab-viewers\n",
		"\ngrant:wslab-operators=realm-management/realm-admin\n",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("realm login settings lack %q", strings.TrimSpace(want))
		}
	}
	if n := strings.Count(lines, "\ngrant:"); n != 1 {
		t.Errorf("%d group role grants, want only realm-admin for wslab-operators", n)
	}

	docs := loadDocs(t, filepath.Join(repoRoot(t), "platform/gcp-study/components/identity/realm.yaml"))
	var realm map[string]any
	if err := json.Unmarshal([]byte(asString(get(docs[0], "data", "wslab-ops-realm.json"))), &realm); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"registrationAllowed", "resetPasswordAllowed"} {
		if realm[k] != false {
			t.Errorf("%s must be false", k)
		}
		if !strings.Contains(lines, "\nset:"+k+"=false\n") {
			t.Errorf("identity-admin.sh would not read %s back", k)
		}
	}
	if !strings.Contains(lines, "\npolicy=length(14),notUsername,notEmail\n") {
		t.Error("the password policy must keep a minimum length of 14 and be read back by identity-admin.sh")
	}
	if users, _ := realm["users"].([]any); len(users) != 0 {
		t.Error("the realm file must not define users")
	}
	// The lockout is the one guard against guessing a password: a value
	// that would make it meaningless must not pass as "lockout is on".
	num := func(k string) float64 { f, _ := realm[k].(float64); return f }
	if f := num("failureFactor"); f < 3 || f > 10 {
		t.Errorf("failureFactor %v: want 3 to 10 failed attempts before a lockout", f)
	}
	if num("waitIncrementSeconds") < 60 || num("maxFailureWaitSeconds") < 300 || num("maxDeltaTimeSeconds") < 3600 {
		t.Error("lockout waits are below one minute per step, five minutes at most, or the failure count resets within the hour")
	}
	// No way to a role or a group other than the two groups as written.
	for _, k := range []string{"defaultGroups", "defaultRoles", "defaultRole", "roles", "scopeMappings", "clientScopeMappings", "identityProviders", "federatedUsers"} {
		if realm[k] != nil {
			t.Errorf("the realm file must not define %s", k)
		}
	}
	groups, _ := realm["groups"].([]any)
	for _, g := range groups {
		for _, k := range []string{"realmRoles", "subGroups", "attributes"} {
			if get(g, k) != nil {
				t.Errorf("group %v must not define %s", get(g, "name"), k)
			}
		}
	}
	// Three confidential clients, one per tool: the secret comes from the
	// pod environment, one exact redirect, no password or implicit grant.
	clients, _ := realm["clients"].([]any)
	seen := map[string]bool{}
	for _, c := range clients {
		id := asString(get(c, "clientId"))
		seen[id] = true
		if !regexp.MustCompile(`^\$\{[A-Z0-9_]+\}$`).MatchString(asString(get(c, "secret"))) {
			t.Errorf("client %s: the secret must be an environment placeholder, never a value", id)
		}
		for k, want := range map[string]any{"publicClient": false, "directAccessGrantsEnabled": false, "implicitFlowEnabled": false, "serviceAccountsEnabled": false, "standardFlowEnabled": true} {
			if get(c, k) != want {
				t.Errorf("client %s: %s must be %v", id, k, want)
			}
		}
		uris := stringsOf(get(c, "redirectUris"))
		if len(uris) != 1 || strings.Contains(uris[0], "*") || !strings.HasPrefix(uris[0], "https://"+id2host(id)+"/") {
			t.Errorf("client %s: want one exact https redirect on its own host, got %v", id, uris)
		}
	}
	if len(seen) != 3 || !seen["argocd"] || !seen["grafana"] || !seen["temporal-ui"] {
		t.Errorf("clients %v: want argocd, grafana and temporal-ui", seen)
	}
}

func id2host(client string) string {
	return map[string]string{"argocd": "argocd.wslab.tmp.site", "grafana": "grafana.wslab.tmp.site", "temporal-ui": "temporal.wslab.tmp.site"}[client]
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
// namespace read (identity of the reader is <namespace>/wslab-secrets).
func TestExternalSecretsMatchGrants(t *testing.T) {
	root := repoRoot(t)
	tf, err := os.ReadFile(filepath.Join(root, "infra/gcp/study/secrets.tf"))
	if err != nil {
		t.Fatal(err)
	}
	grants := map[string]map[string]bool{}
	for _, m := range regexp.MustCompile(`"(wslab-[a-z0-9-]+)"\s*=\s*\[([^\]]*)\]`).FindAllStringSubmatch(string(tf), -1) {
		for _, ns := range regexp.MustCompile(`"([a-z0-9-]+)"`).FindAllStringSubmatch(m[2], -1) {
			if grants[ns[1]] == nil {
				grants[ns[1]] = map[string]bool{}
			}
			grants[ns[1]][m[1]] = true
		}
	}
	grants["wslab-probe-a"] = map[string]bool{"wslab-probe-a-synthetic": true}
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

// TestPublishWorkflowMatchesFederation: the provider condition in
// identity.tf is the five-clause condition the plan policy demands, it names
// the publication workflow by path, and that workflow runs only on main,
// publishes only after its own check job passed and is the only job holding
// id-token: write.
func TestPublishWorkflowMatchesFederation(t *testing.T) {
	root := repoRoot(t)
	l := repoLock(t)
	tf := readFile(t, "infra/gcp/study/identity.tf")
	block := regexp.MustCompile(`(?s)attribute_condition = join\(" && ", \[(.*?)\]\)`).FindStringSubmatch(tf)
	if block == nil {
		t.Fatal("identity.tf has no joined attribute_condition")
	}
	var clauses []string
	for _, c := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(block[1], -1) {
		clauses = append(clauses, strings.NewReplacer(
			"${var.repository_id}", strings.TrimPrefix(l.RepositoryKey, "github:"),
			"${var.repository_owner_id}", l.RepositoryOwnerID,
			"${var.repository}", l.Repository).Replace(c[1]))
	}
	if got := strings.Join(clauses, " && "); got != FederationCondition(l) {
		t.Errorf("identity.tf condition\n %s\nis not the plan policy's\n %s", got, FederationCondition(l))
	}
	b, err := os.ReadFile(filepath.Join(root, PublishWorkflow))
	if err != nil {
		t.Fatalf("pinned workflow: %v", err)
	}
	var wf struct {
		On          map[string]any `yaml:"on"`
		Permissions map[string]string
		Jobs        map[string]struct {
			If          string
			Needs       any
			Permissions map[string]string
			Steps       []struct {
				Uses, Run, If   string
				ContinueOnError any `yaml:"continue-on-error"`
				With            map[string]any
			}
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
	// A status function in a condition would let a job or step run after a
	// failed check.
	loose := regexp.MustCompile(`always\(|failure\(|cancelled\(|success\(`)
	for name, j := range wf.Jobs {
		if j.Permissions["id-token"] == "write" && name != "publish" {
			t.Errorf("job %s holds id-token: write", name)
		}
		if loose.MatchString(j.If) {
			t.Errorf("job %s: condition %q overrides the result of an earlier job", name, j.If)
		}
		for _, s := range j.Steps {
			if s.Uses != "" && !pinned.MatchString(s.Uses) {
				t.Errorf("job %s: action %s is not pinned to a commit", name, s.Uses)
			}
			if loose.MatchString(s.If) || s.ContinueOnError != nil {
				t.Errorf("job %s: a step may not continue after a failure (%q)", name, s.If)
			}
		}
	}
	if len(wf.Jobs) != 2 {
		t.Errorf("the workflow has jobs check and publish only, got %d", len(wf.Jobs))
	}
	check, publish := wf.Jobs["check"], wf.Jobs["publish"]
	if want := "github.repository_id == " + strings.TrimPrefix(l.RepositoryKey, "github:") + " && github.ref == 'refs/heads/main'"; check.If != want {
		t.Errorf("check job condition is %q, want %q", check.If, want)
	}
	runs := map[string]bool{}
	for _, s := range check.Steps {
		runs[s.Run] = true
	}
	if !runs["make check"] || !runs["make check-conventions"] {
		t.Error("the check job must run make check and make check-conventions")
	}
	if publish.Needs != "check" || publish.If != "" {
		t.Errorf("publish must need check and carry no condition of its own: needs %v, if %q", publish.Needs, publish.If)
	}
	var federated bool
	for _, s := range publish.Steps {
		if !strings.HasPrefix(s.Uses, "google-github-actions/auth@") {
			continue
		}
		federated = true
		if want := "projects/" + l.ProjectNumber + "/locations/global/workloadIdentityPools/wslab-github/providers/wslab"; s.With["workload_identity_provider"] != want || s.With["project_id"] != l.ProjectID {
			t.Errorf("the federation step names %v in %v, want %s in %s", s.With["workload_identity_provider"], s.With["project_id"], want, l.ProjectID)
		}
		if _, ok := s.With["credentials_json"]; ok || s.With["service_account"] != nil {
			t.Error("the federation step may use neither a key nor an impersonated service account")
		}
	}
	if !federated {
		t.Error("the publish job has no federation step")
	}
}

// A rule pattern with a capture group passes `tofu plan` and is refused by
// the edge at apply, after the policy's other rules have changed. The source
// is read here so the mistake fails offline, before any plan exists.
func TestEdgeRulesHoldNoCaptureGroup(t *testing.T) {
	tf := readFile(t, "infra/gcp/study/edge.tf")
	exprs := regexp.MustCompile(`(?m)^\s*expression\s*=\s*"(.*)"$`).FindAllStringSubmatch(tf, -1)
	if len(exprs) < 4 {
		t.Fatalf("edge.tf holds %d rule expressions, want the four custom rules", len(exprs))
	}
	for _, m := range exprs {
		if pat := captureGroup(m[1]); pat != "" {
			t.Errorf("edge rule pattern %q holds a capture group", pat)
		}
	}
}
