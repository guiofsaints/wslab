package cloud

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

const (
	studyRepo  = "git@github.com:guiofsaints/rdv2-lab.git"
	workBranch = "feat/rdv2-ws-p07-gcp-foundation-release"
	keepOption = "Prune=false,Delete=false"
)

func argoObjects(t *testing.T) (projects map[string]obj, apps []obj) {
	t.Helper()
	root := filepath.Join(repoRoot(t), "platform", "gcp-study", "argocd")
	projects = map[string]obj{}
	for _, o := range loadDocs(t, filepath.Join(root, "projects.yaml")) {
		if o["kind"] != "AppProject" {
			t.Errorf("projects.yaml holds a %v", o["kind"])
		}
		projects[asString(get(o, "metadata", "name"))] = o
	}
	apps = append(loadDocs(t, filepath.Join(root, "root.yaml")), loadDocs(t, filepath.Join(root, "apps", "apps.yaml"))...)
	for _, a := range apps {
		if a["kind"] != "Application" || get(a, "metadata", "namespace") != "argocd" {
			t.Errorf("%s is not an Application in argocd", fmtName(a))
		}
	}
	return projects, apps
}

func stringsOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, asString(x))
	}
	return out
}

// Argo CD is the only reconciler and the only thing that can delete what it
// manages. Its projects bound where an application may deploy and which
// namespaces it may own; its applications must never take the permanent
// environment or a data volume away because a manifest moved.
func TestArgoProjectsAndApplications(t *testing.T) {
	projects, apps := argoObjects(t)
	for _, want := range []string{"default", "rdv2-platform", "rdv2-keda", "rdv2-environments", "rdv2-main"} {
		if projects[want] == nil {
			t.Fatalf("project %s is missing", want)
		}
	}
	// The built-in project allows nothing.
	for _, k := range []string{"sourceRepos", "destinations", "clusterResourceWhitelist", "namespaceResourceWhitelist"} {
		if list, ok := get(projects["default"], "spec", k).([]any); !ok || len(list) != 0 {
			t.Errorf("project default: %s must be an empty list", k)
		}
	}
	for name, p := range projects {
		for _, r := range stringsOf(get(p, "spec", "sourceRepos")) {
			if strings.Contains(r, "*") {
				t.Errorf("project %s: wildcard source %q", name, r)
			}
		}
		dests, _ := get(p, "spec", "destinations").([]any)
		for _, d := range dests {
			ns := asString(get(d, "namespace"))
			if get(d, "server") != "https://kubernetes.default.svc" || ns == "" || ns == "*" {
				t.Errorf("project %s: destination %v is not one namespace of this cluster", name, d)
			}
			if strings.Contains(ns, "*") && name != "rdv2-environments" {
				t.Errorf("project %s: namespace pattern %q outside the environments project", name, ns)
			}
		}
		// Destinations bind namespaced objects only: a Namespace entry
		// without a name would let the project adopt any namespace.
		allow, _ := get(p, "spec", "clusterResourceWhitelist").([]any)
		for _, e := range allow {
			if get(e, "kind") != "Namespace" {
				continue
			}
			n := asString(get(e, "name"))
			if n == "" || n == "*" {
				t.Errorf("project %s: the Namespace entry of the cluster allow list has no name", name)
				continue
			}
			owned := false
			for _, d := range dests {
				owned = owned || asString(get(d, "namespace")) == n
			}
			if !owned {
				t.Errorf("project %s may own namespace %q but cannot deploy into it", name, n)
			}
		}
	}

	// The environments project accepts exactly the namespaces the
	// repository derives for a preview and for staging, and never main's.
	preview, err := environment.PreviewID("github:1485075807", "refs/heads/feature/contact-search")
	if err != nil {
		t.Fatal(err)
	}
	accepts := func(project, ns string) bool {
		dests, _ := get(projects[project], "spec", "destinations").([]any)
		for _, d := range dests {
			if ok, _ := path.Match(asString(get(d, "namespace")), ns); ok {
				return true
			}
		}
		return false
	}
	for ns, want := range map[string]bool{
		"rdv2-" + preview: true, "rdv2-stg-0123456789ab": true,
		"rdv2-main": false, "rdv2-platform": false, "argocd": false, "kube-system": false,
	} {
		if got := accepts("rdv2-environments", ns); got != want {
			t.Errorf("rdv2-environments accepts %s = %v, want %v", ns, got, want)
		}
	}
	for _, k := range []string{"Secret", "Role", "RoleBinding", "ClusterRole", "ClusterRoleBinding", "Namespace"} {
		for _, project := range []string{"rdv2-environments", "rdv2-main"} {
			kinds, _ := get(projects[project], "spec", "namespaceResourceWhitelist").([]any)
			for _, e := range kinds {
				if get(e, "kind") == k {
					t.Errorf("project %s allows namespaced kind %s", project, k)
				}
			}
		}
	}

	// The main application stays locked: an always-on deny window without
	// manual sync, and the project holds only the data tier besides it.
	windows, _ := get(projects["rdv2-main"], "spec", "syncWindows").([]any)
	locked := false
	for _, w := range windows {
		names := stringsOf(get(w, "applications"))
		locked = locked || (get(w, "kind") == "deny" && get(w, "schedule") == "* * * * *" && get(w, "manualSync") == false &&
			len(names) == 1 && names[0] == "rdv2-main-app")
	}
	if !locked {
		t.Error("project rdv2-main lacks the always-on deny window for rdv2-main-app")
	}

	revisions := map[string]bool{}
	for _, a := range apps {
		name := asString(get(a, "metadata", "name"))
		project := asString(get(a, "spec", "project"))
		if projects[project] == nil || project == "default" {
			t.Errorf("%s uses project %q", name, project)
		}
		if project == "rdv2-main" && name != "rdv2-main-data" {
			t.Errorf("%s is in project rdv2-main, whose deny window names only rdv2-main-app", name)
		}
		if f := stringsOf(get(a, "metadata", "finalizers")); len(f) > 0 {
			t.Errorf("%s carries a finalizer %v: deleting an application must not cascade", name, f)
		}
		sources, _ := get(a, "spec", "sources").([]any)
		if s := get(a, "spec", "source"); s != nil {
			sources = append(sources, s)
		}
		for _, s := range sources {
			if get(s, "repoURL") == studyRepo {
				revisions[asString(get(s, "targetRevision"))] = true
			} else if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(asString(get(s, "targetRevision"))) {
				t.Errorf("%s: chart %v is not pinned to an exact version", name, get(s, "chart"))
			}
		}
		// Argo CD itself and its projects are never pruned automatically.
		if name == "rdv2-argocd" || name == "rdv2-projects" {
			if get(a, "spec", "syncPolicy", "automated", "prune") != false {
				t.Errorf("%s must not prune automatically", name)
			}
		}
	}
	// One reviewed ref for every application: the P07 work branch until the
	// owner integrates it, then main, in one change.
	if len(revisions) != 1 || (!revisions["main"] && !revisions[workBranch]) {
		t.Errorf("applications follow %v; want every one on main, or every one on the work branch before integration", revisions)
	}
	bootstrap := readFile(t, "ops/gcp/cluster-bootstrap.sh")
	for r := range revisions {
		if !strings.Contains(bootstrap, "revision="+r+"\n") {
			t.Errorf("cluster-bootstrap.sh does not default to the applications' ref %s", r)
		}
	}
}

// A namespace or a volume claim that leaves Git must stay in the cluster
// until an operator removes it: automatic pruning of the permanent
// environment or of a database is never the right reading of a moved file.
func TestStatefulObjectsAreNeverPruned(t *testing.T) {
	seen := 0
	for f, docs := range platformObjects(t) {
		for _, o := range docs {
			if o["kind"] != "Namespace" && o["kind"] != "PersistentVolumeClaim" {
				continue
			}
			if strings.HasPrefix(asString(get(o, "metadata", "name")), "rdv2-probe-") {
				continue // the disposable isolation probe
			}
			seen++
			if get(o, "metadata", "annotations", "argocd.argoproj.io/sync-options") != keepOption {
				t.Errorf("%s: %v %s lacks the sync option %s", filepath.Base(f), o["kind"], fmtName(o), keepOption)
			}
		}
	}
	if seen < 7 {
		t.Errorf("only %d namespaces and claims found: the platform has four lasting namespaces and three claims", seen)
	}
}
