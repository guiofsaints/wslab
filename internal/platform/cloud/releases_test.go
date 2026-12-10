package cloud

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
)

type accObjects map[string][]byte

func (m accObjects) Create(name string, data []byte) error {
	if _, ok := m[name]; ok {
		return ErrExists
	}
	m[name] = data
	return nil
}

func (m accObjects) Read(name string) ([]byte, error) {
	if b, ok := m[name]; ok {
		return b, nil
	}
	return nil, errors.New("HTTP 404")
}

func testReleases(t *testing.T) (*Releases, accObjects) {
	t.Helper()
	dir := t.TempDir()
	acc := accObjects{}
	return &Releases{Dir: filepath.Join(dir, "releases"), BuildDir: filepath.Join(dir, "builds"), RepositoryKey: "github:1485075807",
		Registry: "southamerica-east1-docker.pkg.dev/tmp-site/rdv2/", PreviewRegistry: "southamerica-east1-docker.pkg.dev/tmp-site/rdv2-preview/",
		Acceptance: acc}, acc
}

func TestBindReleases(t *testing.T) {
	r, _ := testReleases(t)
	for _, f := range []string{"preview-0123456789ab", "main-0123456789ab"} {
		if _, err := r.Bind("testdata/releases/" + f + ".yaml"); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if _, err := r.Bind("testdata/releases/" + f + ".yaml"); err != nil {
			t.Fatalf("%s: binding the same descriptor again: %v", f, err)
		}
		b, err := lifecycle.LoadBuild(filepath.Join(r.BuildDir, f+".env"))
		if err != nil || b.ReleaseID != f || !strings.HasPrefix(b.APIImage, "sha256:") {
			t.Fatalf("%s: build binding %v %v", f, b, err)
		}
	}
	// Another descriptor under a bound release id is refused.
	raw, _ := os.ReadFile("testdata/releases/main-0123456789ab.yaml")
	other := filepath.Join(t.TempDir(), "d.yaml")
	_ = os.WriteFile(other, []byte(strings.Replace(string(raw), "publishedAt: \"2026-12-10T12:00:00Z\"", "publishedAt: \"2026-12-10T12:00:01Z\"", 1)), 0o600)
	if _, err := r.Bind(other); err == nil || !strings.Contains(err.Error(), "refusing to rewrite") {
		t.Fatalf("rebinding with other content: %v", err)
	}
	// A preview descriptor whose images sit in the main registry is refused.
	raw, _ = os.ReadFile("testdata/releases/preview-0123456789ab.yaml")
	bad := filepath.Join(t.TempDir(), "p.yaml")
	_ = os.WriteFile(bad, []byte(strings.ReplaceAll(string(raw), "/rdv2-preview/", "/rdv2/")), 0o600)
	r2, _ := testReleases(t)
	if _, err := r2.Bind(bad); err == nil {
		t.Fatal("a preview in the main registry was bound")
	}
}

func TestCandidateGate(t *testing.T) {
	r, acc := testReleases(t)
	for _, f := range []string{"preview-0123456789ab", "main-0123456789ab"} {
		if _, err := r.Bind("testdata/releases/" + f + ".yaml"); err != nil {
			t.Fatal(err)
		}
	}
	rev := "0123456789abcdef0123456789abcdef01234567"
	ev := func(rel string) *lifecycle.Event {
		return &lifecycle.Event{Type: lifecycle.Candidate, Ref: lifecycle.MainRef, Revision: rev, Release: rel, OccurredAt: time.Now()}
	}
	if err := r.Check(ev("main-0123456789ab"), environment.KindStaging, nil); err != nil {
		t.Fatalf("staging of a bound candidate: %v", err)
	}
	if err := r.Check(ev("preview-0123456789ab"), environment.KindStaging, nil); err == nil {
		t.Fatal("a preview was admitted to staging")
	}
	if err := r.Check(ev("main-ffffffffffff"), environment.KindStaging, nil); err == nil {
		t.Fatal("an unbound release was admitted")
	}
	if err := r.Check(ev("main-0123456789ab"), environment.KindMain, nil); err == nil || !strings.Contains(err.Error(), "no retained staging acceptance") {
		t.Fatalf("main without acceptance: %v", err)
	}
	desc, _ := os.ReadFile(filepath.Join(r.Dir, "main-0123456789ab.yaml"))
	put := func(result, staging, digest string) {
		raw, _ := json.Marshal(StagingAcceptance{Schema: AcceptanceSchema, ReleaseID: "main-0123456789ab", Staging: staging,
			Incarnation: 1, Result: result, Descriptor: digest})
		acc[acceptanceObject("main-0123456789ab")] = raw
	}
	for name, c := range map[string][3]string{
		"failed":           {"failed", "stg-0123456789ab", sha256Hex(desc)},
		"other staging":    {"passed", "stg-ffffffffffff", sha256Hex(desc)},
		"other descriptor": {"passed", "stg-0123456789ab", sha256Hex([]byte("x"))},
	} {
		put(c[0], c[1], c[2])
		if err := r.Check(ev("main-0123456789ab"), environment.KindMain, nil); err == nil {
			t.Errorf("%s: main admitted", name)
		}
	}
	put("passed", "stg-0123456789ab", sha256Hex(desc))
	if err := r.Check(ev("main-0123456789ab"), environment.KindMain, nil); err != nil {
		t.Fatalf("main with a passed acceptance: %v", err)
	}
	acc[revocationObject("main-0123456789ab")] = []byte("revoked by the owner")
	if err := r.Check(ev("main-0123456789ab"), environment.KindMain, nil); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("revoked acceptance: %v", err)
	}
}

// TestAcceptRecordsOnce: an acceptance written by Accept is exactly what
// the main gate reads; it is write-once and refuses previews, unknown
// results and missing evidence.
func TestAcceptRecordsOnce(t *testing.T) {
	r, acc := testReleases(t)
	for _, f := range []string{"preview-0123456789ab", "main-0123456789ab"} {
		if _, err := r.Bind("testdata/releases/" + f + ".yaml"); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	for name, call := range map[string]func() error{
		"preview":     func() error { _, err := r.Accept("preview-0123456789ab", "passed", "gs://b/e", 1, now); return err },
		"result":      func() error { _, err := r.Accept("main-0123456789ab", "ok", "gs://b/e", 1, now); return err },
		"no evidence": func() error { _, err := r.Accept("main-0123456789ab", "passed", " ", 1, now); return err },
		"incarnation": func() error { _, err := r.Accept("main-0123456789ab", "passed", "gs://b/e", 0, now); return err },
	} {
		if call() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(acc) != 0 {
		t.Fatalf("refused acceptances were written: %v", acc)
	}
	a, err := r.Accept("main-0123456789ab", "passed", "gs://rdv2-791811745515-backups/evidence/stg-0123456789ab/", 1, now)
	if err != nil || a.Staging != "stg-0123456789ab" || a.At != "2026-12-10T14:00:00Z" {
		t.Fatalf("accept: %+v %v", a, err)
	}
	e := &lifecycle.Event{Schema: lifecycle.EventSchema, ID: "promote", Type: lifecycle.Candidate, RepositoryKey: "github:1485075807",
		Ref: lifecycle.MainRef, Revision: "0123456789abcdef0123456789abcdef01234567", Release: "main-0123456789ab"}
	if err := r.Check(e, environment.KindMain, nil); err != nil {
		t.Fatalf("the main gate does not read Accept's record: %v", err)
	}
	if _, err := r.Accept("main-0123456789ab", "failed", "gs://b/e", 1, now); err == nil || !strings.Contains(err.Error(), "never overwritten") {
		t.Fatalf("second acceptance: %v", err)
	}
}
