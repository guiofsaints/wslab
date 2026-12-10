package cloud

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeGit is a minimal Git Data API holding one branch.
type fakeGit struct {
	mu      sync.Mutex
	head    string
	trees   map[string]map[string]string // tree sha -> path -> blob sha
	commits map[string]string            // commit sha -> tree sha
	blobs   map[string]string
	n       int
	forced  bool
}

func (f *fakeGit) id(prefix string) string { f.n++; return fmt.Sprintf("%s%038d", prefix, f.n) }

func (f *fakeGit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.TrimPrefix(r.URL.Path, "/repos/o/r/git/")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	out := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == http.MethodGet && p == "ref/heads/"+StateBranch:
		if f.head == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		out(map[string]any{"object": map[string]string{"sha": f.head}})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "commits/"):
		c := strings.TrimPrefix(p, "commits/")
		out(map[string]any{"sha": c, "tree": map[string]string{"sha": f.commits[c]}})
	case r.Method == http.MethodGet && strings.HasPrefix(p, "trees/"):
		var t []any
		for path, b := range f.trees[strings.TrimPrefix(p, "trees/")] {
			t = append(t, map[string]string{"path": path, "type": "blob", "sha": b})
		}
		out(map[string]any{"tree": t})
	case p == "blobs":
		sum := fmt.Sprintf("b%039x", len(body["content"].(string))*7919+int(body["content"].(string)[0]))
		f.blobs[sum] = body["content"].(string)
		out(map[string]string{"sha": sum})
	case p == "trees":
		nt := map[string]string{}
		if base, ok := body["base_tree"].(string); ok {
			for k, v := range f.trees[base] {
				nt[k] = v
			}
		}
		for _, e := range body["tree"].([]any) {
			e := e.(map[string]any)
			if e["sha"] == nil {
				delete(nt, e["path"].(string))
			} else {
				nt[e["path"].(string)] = e["sha"].(string)
			}
		}
		if len(nt) == 0 { // GitHub builds no empty tree
			if _, ok := body["base_tree"]; ok {
				w.WriteHeader(http.StatusNotFound)
			} else {
				w.WriteHeader(http.StatusUnprocessableEntity)
			}
			return
		}
		id := f.id("t")
		f.trees[id] = nt
		out(map[string]string{"sha": id})
	case p == "commits":
		id := f.id("c")
		f.commits[id] = body["tree"].(string)
		out(map[string]any{"sha": id})
	case p == "refs" || strings.HasPrefix(p, "refs/heads/"):
		if force, _ := body["force"].(bool); force {
			f.forced = true
		}
		f.head = body["sha"].(string)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestGitHubStatePublishesForwardOnly(t *testing.T) {
	f := &fakeGit{trees: map[string]map[string]string{}, commits: map[string]string{}, blobs: map[string]string{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	g := GitHubState{Repository: "o/r", Branch: StateBranch, BaseURL: srv.URL, Token: func() (string, error) { return "t", nil }}
	c1, err := g.Publish("environments/pv-a-0123456789/manifest.yaml", []byte("a: 1\n"), "m")
	if err != nil || c1 == "" || f.head != c1 {
		t.Fatalf("first publish: %v %s %s", err, c1, f.head)
	}
	if c, err := g.Publish("environments/pv-a-0123456789/manifest.yaml", []byte("a: 1\n"), "m"); err != nil || c != c1 {
		t.Fatalf("unchanged content made a commit: %v %s", err, c)
	}
	c2, err := g.Publish("environments/stg-0123456789ab/manifest.yaml", []byte("b: 2\n"), "m")
	if err != nil || c2 == c1 || len(f.trees[f.commits[c2]]) != 3 {
		t.Fatalf("second environment: %v %v", err, f.trees[f.commits[c2]])
	}
	c3, err := g.Remove("environments/pv-a-0123456789", "m")
	if err != nil || len(f.trees[f.commits[c3]]) != 2 {
		t.Fatalf("remove: %v %v", err, f.trees[f.commits[c3]])
	}
	// The last environment goes too (P08: GitHub refuses an empty tree and
	// the only staging's teardown stopped there); the fixed README stays.
	c4, err := g.Remove("environments/stg-0123456789ab", "m")
	if err != nil || f.head != c4 || len(f.trees[f.commits[c4]]) != 1 || f.blobs[f.trees[f.commits[c4]]["README.md"]] != stateReadme {
		t.Fatalf("remove the last environment: %v %v", err, f.trees[f.commits[c4]])
	}
	if c, err := g.Remove("environments/stg-0123456789ab", "m"); err != nil || c != c4 {
		t.Fatalf("a second removal made a commit: %v %s", err, c)
	}
	if f.forced {
		t.Error("a ref update was forced")
	}
	for _, bad := range []string{"platform/gcp-study/argocd/apps/apps.yaml", "environments/main/manifest.yaml", "environments/../x"} {
		if _, err := g.Publish(bad, []byte("x"), "m"); err == nil {
			t.Errorf("%s was published", bad)
		}
	}
}
