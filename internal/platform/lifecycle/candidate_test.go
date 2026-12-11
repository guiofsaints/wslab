package lifecycle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// writeBlob stores data under its digest in an OCI layout.
func writeBlob(t *testing.T, layout string, data []byte) ociDescriptor {
	t.Helper()
	sum := sha256.Sum256(data)
	d := "sha256:" + hex.EncodeToString(sum[:])
	dir := filepath.Join(layout, "blobs", "sha256")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, strings.TrimPrefix(d, "sha256:")), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return ociDescriptor{Digest: d, Size: int64(len(data))}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fixtureCandidate builds a candidate whose four images are tiny synthetic
// OCI layouts (containerd store: the image ID is the index digest).
func fixtureCandidate(t *testing.T) (string, *Build) {
	t.Helper()
	dir := t.TempDir()
	b := &Build{ReleaseID: "local-0123456789ab", SourceRevision: strings.Repeat("a", 40), SourceRef: MainRef, SourceState: "clean",
		ContentDigest: "sha256:" + strings.Repeat("b", 64)}
	c := CandidateInventory{Schema: CandidateSchema, ReleaseID: b.ReleaseID, Note: "test",
		Source:   CandidateSource{RepositoryKey: "github:0", Ref: MainRef, Revision: b.SourceRevision, State: "clean", ContentDigest: b.ContentDigest},
		Versions: CandidateVersions{Contract: "0.4.0", Schema: "8"}, Build: map[string]string{}, CreatedAt: time.Now().UTC()}
	for _, name := range []string{"api", "web", "entry", "worker"} {
		layout := filepath.Join(dir, "oci", name)
		cfg := writeBlob(t, layout, []byte(`{"component":"`+name+`"}`))
		layer := writeBlob(t, layout, []byte("layer of "+name))
		man := writeBlob(t, layout, mustJSON(t, map[string]any{"schemaVersion": 2, "config": cfg, "layers": []ociDescriptor{layer}}))
		man.Platform = map[string]string{"os": runtime.GOOS, "architecture": runtime.GOARCH}
		idx := writeBlob(t, layout, mustJSON(t, map[string]any{"schemaVersion": 2, "manifests": []ociDescriptor{man}}))
		if err := os.WriteFile(filepath.Join(layout, "index.json"), mustJSON(t, map[string]any{"schemaVersion": 2, "manifests": []ociDescriptor{idx}}), 0o600); err != nil {
			t.Fatal(err)
		}
		comp := CandidateComponent{Name: name, Tag: "wslab-" + name + ":" + b.ReleaseID, DockerImageID: idx.Digest, OCIIndexDigest: idx.Digest,
			ManifestDigest: man.Digest, ConfigDigest: cfg.Digest, Layout: "oci/" + name}
		c.Components = append(c.Components, comp)
		switch name {
		case "api":
			b.APIImage = idx.Digest
		case "web":
			b.WebImage = idx.Digest
		case "entry":
			b.EntryImage = idx.Digest
		case "worker":
			b.WorkerImage = idx.Digest
			d := comp
			d.Name, d.Entrypoint = "dispatcher", "dispatcher"
			c.Components = append(c.Components, d)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "candidate.json"), mustJSON(t, c), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, b
}

func TestCandidateVerifiesAndDetectsTampering(t *testing.T) {
	dir, b := fixtureCandidate(t)
	c, err := VerifyCandidate(dir, b)
	if err != nil {
		t.Fatalf("valid candidate: %v", err)
	}
	layer := filepath.Join(dir, "oci", "api", "blobs", "sha256", strings.TrimPrefix(digestOf([]byte("layer of api")), "sha256:"))
	orig, _ := os.ReadFile(layer)

	if err := os.WriteFile(layer, []byte("layer of apX"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyCandidate(dir, b); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("tampered layer accepted: %v", err)
	}
	if err := os.Remove(layer); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyCandidate(dir, b); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing layer accepted: %v", err)
	}
	if err := os.WriteFile(layer, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	other := *b
	other.WebImage = "sha256:" + strings.Repeat("c", 64)
	if _, err := VerifyCandidate(dir, &other); err == nil {
		t.Fatal("candidate accepted for a binding with other images")
	}
	other = *b
	other.SourceRevision = strings.Repeat("d", 40)
	if _, err := VerifyCandidate(dir, &other); err == nil {
		t.Fatal("candidate accepted for another source revision")
	}

	// Eligibility: acceptance, result, revocation, compatibility.
	if err := Eligible(dir, c, ""); err == nil {
		t.Fatal("eligible without a staging acceptance")
	}
	accept := func(result string, v CandidateVersions) {
		a := Acceptance{Schema: "wslab.candidate-acceptance/v1", ReleaseID: c.ReleaseID, Staging: "stg-aaaaaaaaaaaa", Incarnation: 1,
			Result: result, Versions: v, Evidence: "e", Checks: 12, At: time.Now()}
		if err := os.WriteFile(filepath.Join(dir, "acceptance.json"), mustJSON(t, a), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	accept("failed", c.Versions)
	if err := Eligible(dir, c, ""); err == nil {
		t.Fatal("eligible after a failed staging acceptance")
	}
	accept("passed", CandidateVersions{Contract: "0.4.0", Schema: "7"})
	if err := Eligible(dir, c, ""); err == nil {
		t.Fatal("eligible although staging accepted other compatibility metadata")
	}
	accept("passed", c.Versions)
	if err := Eligible(dir, c, "8"); err != nil {
		t.Fatalf("accepted candidate not eligible: %v", err)
	}
	if err := Eligible(dir, c, "9"); err == nil {
		t.Fatal("a schema downgrade of main was eligible")
	}
	if err := os.WriteFile(filepath.Join(dir, "REVOKED"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Eligible(dir, c, "8"); err == nil {
		t.Fatal("a revoked candidate was eligible")
	}
}

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}
