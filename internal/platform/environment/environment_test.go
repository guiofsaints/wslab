package environment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidRecords(t *testing.T) {
	files, _ := filepath.Glob("../../../config/environments/*.yaml")
	examples, _ := filepath.Glob("../../../config/environments/examples/*.yaml")
	cloud, _ := filepath.Glob("../../../config/environments/cloud/*.yaml")
	if len(cloud) != 3 {
		t.Fatalf("expected the main, staging and preview cloud records, found %v", cloud)
	}
	files = append(append(files, examples...), cloud...)
	if len(files) < 5 {
		t.Fatalf("expected local and example records, found %v", files)
	}
	for _, f := range files {
		r, err := Load(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		isExample := strings.Contains(f, "examples")
		if runErr := r.Runnable(); isExample == (runErr == nil) {
			t.Errorf("%s: runnable=%v, example=%v", f, runErr == nil, isExample)
		}
	}
}

func TestInvalidRecordsFail(t *testing.T) {
	files, _ := filepath.Glob("testdata/invalid/*.yaml")
	if len(files) == 0 {
		t.Fatal("no invalid fixtures")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected validation failure", f)
		} else {
			t.Logf("%s rejected: %v", filepath.Base(f), firstLine(err.Error()))
		}
	}
}

func TestPreviewIDStableAndCollisionResistant(t *testing.T) {
	const repo = "github:1485075807"
	a, err := PreviewID(repo, "refs/heads/feature/contact-search")
	if err != nil {
		t.Fatal(err)
	}
	// Same ref yields the same ID regardless of commit (no SHA input exists).
	again, _ := PreviewID(repo, "refs/heads/feature/contact-search")
	if a != again {
		t.Fatalf("unstable id: %s vs %s", a, again)
	}
	// Refs normalizing to the same slug remain distinct.
	b, _ := PreviewID(repo, "refs/heads/Feature/Contact_Search")
	if a == b || !strings.HasPrefix(b, "pv-feature-contact-search-") {
		t.Fatalf("collision not distinguished: %s vs %s", a, b)
	}
	// Another repository with the same ref is a different environment.
	c, _ := PreviewID("github:1", "refs/heads/feature/contact-search")
	if c == a {
		t.Fatal("repository key not part of identity")
	}
	pr, _ := PreviewID(repo, "refs/pull/42/head")
	if !strings.HasPrefix(pr, "pv-pr-42-") {
		t.Fatalf("unexpected PR id %s", pr)
	}
	long, err := PreviewID(repo, "refs/heads/"+strings.Repeat("very-long-branch-name-", 8))
	if err != nil || len(long) > 63 {
		t.Fatalf("long ref not bounded: %q %v", long, err)
	}
	for _, bad := range []string{"refs/heads/main", "refs/tags/v1", "refs/heads/a..b", "refs/heads/$(id)", "main"} {
		if id, err := PreviewID(repo, bad); err == nil {
			t.Errorf("ref %q accepted as %s", bad, id)
		}
	}
}

func firstLine(s string) string { l, _, _ := strings.Cut(s, "\n"); return l }

// WSLAB-P05: mode vertex is a main-only, explicit profile; local,
// preview and staging records can never select it.
func TestVertexModelOnlyOnMain(t *testing.T) {
	vertexModel := "model:\n  mode: vertex\n  status: configured\n  provider: vertex-followup@1\n  vertex:\n" +
		"    project: wslab-study-fixture\n    location: us-central1\n    model: fixture-model-001\n"
	implemented := func(id string) string {
		return "  workflow:\n    status: implemented\n    value: temporal namespace wslab-" + id + "\n    namespace: wslab-" + id +
			"\n    taskQueue: wslab-" + id + "-followups-v1\n    frontend: temporal:7233\n    retentionHours: 72\n" +
			"  outbox:\n    status: implemented\n    value: postgres integration.outbox of " + id + "\n"
	}
	swap := func(t *testing.T, path, id string, withWorkflow bool) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if withWorkflow {
			i, j := strings.Index(s, "  workflow:\n"), strings.Index(s, "lifecycle:\n")
			s = s[:i] + implemented(id) + s[j:]
		}
		return []byte(s[:strings.Index(s, "model:\n")] + vertexModel)
	}
	if _, err := Parse(swap(t, "../../../config/environments/examples/main.yaml", "main", false)); err != nil {
		t.Fatalf("main with an explicit vertex profile: %v", err)
	}
	if _, err := Parse(swap(t, "../../../config/environments/local-dev.yaml", "local-dev", false)); err == nil ||
		!strings.Contains(err.Error(), "only on the main environment") {
		t.Fatalf("local vertex accepted: %v", err)
	}
	pv := swap(t, "../../../config/environments/examples/preview.yaml", "pv-feature-contact-search-7259707287", true)
	if _, err := Parse(pv); err == nil || !strings.Contains(err.Error(), "only on the main environment") {
		t.Fatalf("preview vertex accepted: %v", err)
	}
	noProject := swap(t, "../../../config/environments/examples/main.yaml", "main", false)
	noProject = []byte(strings.Replace(string(noProject), "    project: wslab-study-fixture\n", "", 1))
	if _, err := Parse(noProject); err == nil {
		t.Fatal("vertex without an explicit project accepted")
	}
	// A multi-region keeps ML processing inside one jurisdiction; the global
	// endpoint has no such bound and is refused.
	at := func(loc string) []byte {
		b := swap(t, "../../../config/environments/examples/main.yaml", "main", false)
		return []byte(strings.Replace(string(b), "    location: us-central1\n", "    location: "+loc+"\n", 1))
	}
	for _, loc := range []string{"us", "eu"} {
		if _, err := Parse(at(loc)); err != nil {
			t.Fatalf("vertex at multi-region %s: %v", loc, err)
		}
	}
	for _, loc := range []string{"global", "asia", "US", "us-"} {
		if _, err := Parse(at(loc)); err == nil || !strings.Contains(err.Error(), "never global") {
			t.Fatalf("vertex at %q accepted: %v", loc, err)
		}
	}
}
