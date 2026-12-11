package cloud

// GitHubState publishes the desired state through the GitHub Git Data API
// (blob, tree, commit, then a fast-forward-only ref update), so the operator
// device needs no local clone or stored Git credentials: the engine uses the
// operator's short-lived GitHub token from the environment. A concurrent
// writer makes the ref update fail (no force); the step is retried.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// stateReadme is the state branch's fixed root file.
const stateReadme = "# wslab-env-state\n\nDesired state of disposable WSLAB environments, written only by `wslabinfra lifecycle` " +
	"(ADR-0015 A5): one `environments/<id>/manifest.yaml` per admitted environment, removed after its verified teardown. " +
	"Do not edit by hand.\n"

// GitHubState is a StateRepo on one branch of one repository.
type GitHubState struct {
	Repository string // owner/name
	Branch     string
	Token      func() (string, error)
	Client     *http.Client
	BaseURL    string // tests override https://api.github.com
	Author     struct{ Name, Email string }
}

var ghHTTP = &http.Client{Timeout: 30 * time.Second}

func (g GitHubState) do(method, path string, in, out any) (int, error) {
	tok, err := g.Token()
	if err != nil {
		return 0, fmt.Errorf("github token: %w", err)
	}
	var body io.Reader
	if in != nil {
		raw, _ := json.Marshal(in)
		body = bytes.NewReader(raw)
	}
	base := g.BaseURL
	if base == "" {
		base = "https://api.github.com"
	}
	req, err := http.NewRequest(method, base+"/repos/"+g.Repository+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	c := g.Client
	if c == nil {
		c = ghHTTP
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("github %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return resp.StatusCode, json.Unmarshal(raw, out)
	}
	return resp.StatusCode, nil
}

type ghRef struct {
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

type ghCommit struct {
	SHA  string `json:"sha"`
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
}

// head returns the branch's commit and tree ("" when the branch is absent).
func (g GitHubState) head() (commit, tree string, err error) {
	var r ghRef
	code, err := g.do(http.MethodGet, "/git/ref/heads/"+g.Branch, nil, &r)
	if code == http.StatusNotFound {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var c ghCommit
	if _, err := g.do(http.MethodGet, "/git/commits/"+r.Object.SHA, nil, &c); err != nil {
		return "", "", err
	}
	return c.SHA, c.Tree.SHA, nil
}

// current returns the blob sha of path at tree ("" when absent).
func (g GitHubState) current(tree, path string) (string, error) {
	if tree == "" {
		return "", nil
	}
	var t struct {
		Tree []struct {
			Path, Type, SHA string
		} `json:"tree"`
		Truncated bool `json:"truncated"`
	}
	if _, err := g.do(http.MethodGet, "/git/trees/"+tree+"?recursive=1", nil, &t); err != nil {
		return "", err
	}
	if t.Truncated {
		return "", errors.New("state tree listing truncated")
	}
	for _, e := range t.Tree {
		if e.Path == path {
			return e.SHA, nil
		}
	}
	return "", nil
}

// write commits the tree change (data nil removes path and everything below
// it) and moves the branch forward; unchanged content keeps the commit.
func (g GitHubState) write(path string, data []byte, message string) (string, error) {
	parent, tree, err := g.head()
	if err != nil {
		return "", err
	}
	var entries []map[string]any
	if data != nil {
		var blob struct {
			SHA string `json:"sha"`
		}
		if _, err := g.do(http.MethodPost, "/git/blobs", map[string]string{"content": string(data), "encoding": "utf-8"}, &blob); err != nil {
			return "", err
		}
		if cur, err := g.current(tree, path); err != nil {
			return "", err
		} else if cur == blob.SHA {
			return parent, nil
		}
		entries = append(entries, map[string]any{"path": path, "mode": "100644", "type": "blob", "sha": blob.SHA})
	} else {
		if tree == "" {
			return parent, nil
		}
		var t struct {
			Tree []struct{ Path, Type string } `json:"tree"`
		}
		if _, err := g.do(http.MethodGet, "/git/trees/"+tree+"?recursive=1", nil, &t); err != nil {
			return "", err
		}
		for _, e := range t.Tree {
			if e.Type == "blob" && (e.Path == path || strings.HasPrefix(e.Path, path+"/")) {
				entries = append(entries, map[string]any{"path": e.Path, "mode": "100644", "type": "blob", "sha": nil})
			}
		}
		if len(entries) == 0 {
			return parent, nil
		}
	}
	// The branch keeps a fixed root file, so removing the last environment
	// still leaves a tree: GitHub refuses to build an empty one (404 with a
	// base tree, 422 without), which blocked the teardown of the only
	// staging after its namespace was gone.
	var keep struct {
		SHA string `json:"sha"`
	}
	if _, err := g.do(http.MethodPost, "/git/blobs", map[string]string{"content": stateReadme, "encoding": "utf-8"}, &keep); err != nil {
		return "", err
	}
	entries = append(entries, map[string]any{"path": "README.md", "mode": "100644", "type": "blob", "sha": keep.SHA})
	treeReq := map[string]any{"tree": entries}
	if tree != "" {
		treeReq["base_tree"] = tree
	}
	var nt struct {
		SHA string `json:"sha"`
	}
	if _, err := g.do(http.MethodPost, "/git/trees", treeReq, &nt); err != nil {
		return "", err
	}
	commitReq := map[string]any{"message": message, "tree": nt.SHA, "parents": []string{},
		"author": map[string]string{"name": g.Author.Name, "email": g.Author.Email}}
	if parent != "" {
		commitReq["parents"] = []string{parent}
	}
	var nc ghCommit
	if _, err := g.do(http.MethodPost, "/git/commits", commitReq, &nc); err != nil {
		return "", err
	}
	if parent == "" {
		_, err = g.do(http.MethodPost, "/git/refs", map[string]string{"ref": "refs/heads/" + g.Branch, "sha": nc.SHA}, nil)
	} else {
		_, err = g.do(http.MethodPatch, "/git/refs/heads/"+url.PathEscape(g.Branch), map[string]any{"sha": nc.SHA, "force": false}, nil)
	}
	if err != nil {
		return "", fmt.Errorf("move %s forward (no force): %w", g.Branch, err)
	}
	return nc.SHA, nil
}

// Publish implements StateRepo.
func (g GitHubState) Publish(path string, data []byte, message string) (string, error) {
	if !statePath.MatchString(path) || data == nil {
		return "", fmt.Errorf("desired-state path %q is not an environment manifest", path)
	}
	return g.write(path, data, message)
}

// Remove implements StateRepo.
func (g GitHubState) Remove(path, message string) (string, error) {
	if !statePath.MatchString(path) {
		return "", fmt.Errorf("desired-state path %q is not an environment directory", path)
	}
	return g.write(path, nil, message)
}
