package cloud

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guiofsaints/wslab/internal/platform/deployment"
	"github.com/guiofsaints/wslab/internal/platform/environment"
)

const keepOption = "Prune=false,Delete=false"

// studyRepo is the Argo CD source of every platform Application: the
// repository the target lock names, so a rename changes one file.
func studyRepo(t *testing.T) string {
	t.Helper()
	return "git@github.com:" + repoLock(t).Repository + ".git"
}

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
	repo := studyRepo(t)
	for _, want := range []string{"default", "wslab-platform", "wslab-keda", "wslab-environments", "wslab-main"} {
		if projects[want] == nil {
			t.Fatalf("project %s is missing", want)
		}
		if want != "default" && !slices.Contains(stringsOf(get(projects[want], "spec", "sourceRepos")), repo) {
			t.Errorf("project %s does not allow %s", want, repo)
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
			if strings.Contains(ns, "*") && name != "wslab-environments" {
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
		"wslab-" + preview: true, "wslab-stg-0123456789ab": true,
		"wslab-main": false, "wslab-platform": false, "argocd": false, "kube-system": false,
	} {
		if got := accepts("wslab-environments", ns); got != want {
			t.Errorf("wslab-environments accepts %s = %v, want %v", ns, got, want)
		}
	}
	for _, k := range []string{"Secret", "Role", "RoleBinding", "ClusterRole", "ClusterRoleBinding", "Namespace"} {
		for _, project := range []string{"wslab-environments", "wslab-main"} {
			kinds, _ := get(projects[project], "spec", "namespaceResourceWhitelist").([]any)
			for _, e := range kinds {
				if get(e, "kind") == k {
					t.Errorf("project %s allows namespaced kind %s", project, k)
				}
			}
		}
	}

	// Main runs the promoted application: no window holds it back, and the
	// project deploys only the data tier, the application and the retired
	// page, which may only prune.
	windows, _ := get(projects["wslab-main"], "spec", "syncWindows").([]any)
	for _, w := range windows {
		if get(w, "kind") == "deny" {
			t.Errorf("project wslab-main keeps a deny window %v", w)
		}
	}
	mainApps := map[string]obj{}
	for _, a := range apps {
		if get(a, "spec", "project") == "wslab-main" {
			mainApps[asString(get(a, "metadata", "name"))] = a
		}
	}
	if app := mainApps["wslab-main-app"]; app == nil {
		t.Error("wslab-main-app is missing")
	} else {
		opts := stringsOf(get(app, "spec", "syncPolicy", "syncOptions"))
		if get(app, "spec", "source", "path") != "platform/gcp-study/main-app" ||
			get(app, "spec", "syncPolicy", "automated", "prune") != true || get(app, "spec", "syncPolicy", "automated", "selfHeal") != true ||
			len(opts) != 1 || opts[0] != "ServerSideApply=true" {
			t.Errorf("wslab-main-app must sync the committed main render like a staging Application: %v", get(app, "spec"))
		}
	}
	if page := mainApps["wslab-main-page"]; page != nil &&
		(get(page, "spec", "source", "path") != "platform/gcp-study/components/retired" ||
			get(page, "spec", "syncPolicy", "automated", "allowEmpty") != true) {
		t.Error("wslab-main-page may only prune the P07 page (components/retired, allowEmpty)")
	}
	for name := range mainApps {
		if name != "wslab-main-data" && name != "wslab-main-app" && name != "wslab-main-page" {
			t.Errorf("%s is in project wslab-main, which holds only the data tier and the application", name)
		}
	}

	revisions := map[string]bool{}
	for _, a := range apps {
		name := asString(get(a, "metadata", "name"))
		project := asString(get(a, "spec", "project"))
		if projects[project] == nil || project == "default" {
			t.Errorf("%s uses project %q", name, project)
		}
		if f := stringsOf(get(a, "metadata", "finalizers")); len(f) > 0 {
			t.Errorf("%s carries a finalizer %v: deleting an application must not cascade", name, f)
		}
		sources, _ := get(a, "spec", "sources").([]any)
		if s := get(a, "spec", "source"); s != nil {
			sources = append(sources, s)
		}
		for _, s := range sources {
			if get(s, "repoURL") == repo {
				revisions[asString(get(s, "targetRevision"))] = true
			} else if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(asString(get(s, "targetRevision"))) {
				t.Errorf("%s: chart %v is not pinned to an exact version", name, get(s, "chart"))
			}
		}
		// Argo CD itself and its projects are never pruned automatically.
		if name == "wslab-argocd" || name == "wslab-projects" {
			if get(a, "spec", "syncPolicy", "automated", "prune") != false {
				t.Errorf("%s must not prune automatically", name)
			}
		}
	}
	// Every application follows main, the owner-integrated ref.
	if len(revisions) != 1 || !revisions["main"] {
		t.Errorf("applications follow %v; want every one on main", revisions)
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
			if strings.HasPrefix(asString(get(o, "metadata", "name")), "wslab-probe-") {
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

// Main runs exactly the committed render of its committed inputs and
// record: a promotion is one reviewed change of the three, so none of them
// can move alone.
func TestMainAppIsTheRenderOfItsInputs(t *testing.T) {
	root := repoRoot(t)
	plan, err := deployment.LoadInputs(filepath.Join(root, "config", "deployment", "render-inputs", "cloud", "main.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Deployable() || !plan.Stacked() {
		t.Fatalf("main's render inputs are not deployable (pending %v)", plan.Pending)
	}
	stack, err := deployment.RenderStack(plan)
	if err != nil {
		t.Fatal(err)
	}
	objs := append(deployment.Render(plan), stack...)
	if err := deployment.Check(plan, objs); err != nil {
		t.Fatal(err)
	}
	want, err := deployment.Marshal(plan, objs)
	if err != nil {
		t.Fatal(err)
	}
	// A CRLF checkout holds the same render.
	if got := strings.ReplaceAll(readFile(t, "platform/gcp-study/main-app/main.yaml"), "\r\n", "\n"); got != string(want) {
		t.Error("platform/gcp-study/main-app/main.yaml is not the render of main's inputs; run " +
			"go run ./ops/wslabdeploy render -inputs config/deployment/render-inputs/cloud/main.yaml -out platform/gcp-study/main-app")
	}
	if plan.Inputs.ReleaseID != plan.Record.Release.ReleaseID || plan.Inputs.ReleaseID != "main-"+plan.Record.Source.Revision[:12] {
		t.Errorf("main's inputs bind %s, its record names %s from %s", plan.Inputs.ReleaseID, plan.Record.Release.ReleaseID, plan.Record.Source.Revision)
	}
}
