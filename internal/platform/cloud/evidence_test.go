package cloud

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestVerifyEvidence: the accounting accepts a complete run and refuses every
// way a required check can go missing or be claimed without an artifact.
func TestVerifyEvidence(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "observed\n")
	write("empty.txt", "")
	write("outside.txt", "x")
	manifest := "# check scope gate\nC-1 cloud P07-A06\nC-2 offline P07-A07\nC-3 github P07-A24\n"
	run := func(results string) EvidenceVerdict {
		t.Helper()
		v, err := VerifyEvidence(strings.NewReader(manifest), strings.NewReader(results), root)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	row := func(f ...string) string { return strings.Join(f, "\t") + "\n" }
	head := row("check", "scope", "status", "artifact", "note")
	c1 := row("C-1", "cloud", "pass", "a.txt", "observed")
	c2 := row("C-2", "offline", "pass", "a.txt", "")
	c3 := row("C-3", "github", "pass", "a.txt", "")

	if v := run(head + c1 + c2 + c3); !v.Complete() || v.Pass != 3 {
		t.Fatalf("complete run refused: %s %v", v, v.Problems)
	}
	if v := run(c1 + c2 + row("C-3", "github", "n/a", "", "no such resource in this study")); !v.Complete() {
		t.Fatalf("justified n/a refused: %s %v", v, v.Problems)
	}
	// An owner-deferred check is accounted and reported, never silently.
	if v := run(c1 + c2 + row("C-3", "github", "deferred", "", "owner decision 2026-12-10")); !v.Complete() || v.Deferred != 1 || !strings.Contains(v.String(), "1 owner-deferred") {
		t.Fatalf("owner-deferred check: %s %v", v, v.Problems)
	}
	// A blocked check is accounted, but the run is partial and closes nothing.
	if v := run(c1 + c2 + row("C-3", "github", "blocked", "", "waits for the integration")); v.Complete() || len(v.Problems) != 0 || !strings.HasPrefix(v.String(), "PARTIAL") {
		t.Fatalf("blocked run: %s %v", v, v.Problems)
	}
	if v := run(c1 + c2 + row("C-3", "github", "fail", "a.txt", "digest mismatch")); v.Complete() || !strings.HasPrefix(v.String(), "FAIL") {
		t.Fatalf("failed run: %s", v)
	}
	for name, results := range map[string]string{
		"omitted check":         c1 + c2,
		"no results":            head,
		"accounted twice":       c1 + c1 + c2 + c3,
		"unknown check":         c1 + c2 + c3 + row("C-9", "cloud", "pass", "a.txt", ""),
		"other scope":           row("C-1", "offline", "pass", "a.txt", "") + c2 + c3,
		"empty artifact":        row("C-1", "cloud", "pass", "empty.txt", "") + c2 + c3,
		"missing artifact":      row("C-1", "cloud", "pass", "nope.txt", "") + c2 + c3,
		"no artifact":           row("C-1", "cloud", "pass", "", "trust me") + c2 + c3,
		"directory as artifact": row("C-1", "cloud", "pass", ".", "") + c2 + c3,
		"artifact outside":      row("C-1", "cloud", "pass", "../"+filepath.Base(root)+"/a.txt", "") + c2 + c3,
		"absolute artifact":     row("C-1", "cloud", "pass", filepath.Join(root, "a.txt"), "") + c2 + c3,
		"n/a without a reason":  c1 + c2 + row("C-3", "github", "n/a", "", " "),
		"deferred, no owner":    c1 + c2 + row("C-3", "github", "deferred", "", "later"),
		"blocked, no reason":    c1 + c2 + row("C-3", "github", "blocked", "", ""),
		"unknown status":        c1 + c2 + row("C-3", "github", "skipped", "", "later"),
		"short line":            c1 + c2 + "C-3\tgithub\tpass\n",
	} {
		if v := run(results); len(v.Problems) == 0 {
			t.Errorf("%s: accepted (%s)", name, v)
		} else if v.Complete() || !strings.HasPrefix(v.String(), "FAIL") {
			t.Errorf("%s: verdict %s", name, v)
		}
	}
	for name, m := range map[string]string{"empty manifest": "# nothing\n", "duplicate": "C-1 a g\nC-1 a g\n", "short": "C-1 cloud\n"} {
		if _, err := VerifyEvidence(strings.NewReader(m), strings.NewReader(c1), root); err == nil {
			t.Errorf("%s: manifest accepted", name)
		}
	}
}

// TestCommittedP07EvidenceIsAccounted: the committed P07 result file accounts
// for every check of its manifest, and every passed check has its artifact in
// the repository. Blocked checks are allowed here; they keep the gate open.
func TestCommittedP07EvidenceIsAccounted(t *testing.T) {
	root := filepath.Join(repoRoot(t), "artifacts/evidence/v0.1.0/RDV2-WS-P07")
	m, err := os.Open(filepath.Join(repoRoot(t), "ops/evidence/p07/manifest.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	r, err := os.Open(filepath.Join(root, "checks.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	v, err := VerifyEvidence(m, r, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Problems {
		t.Error(p)
	}
	if v.Fail > 0 {
		t.Errorf("the committed evidence records %d failed check(s)", v.Fail)
	}
	t.Log(v)
}
