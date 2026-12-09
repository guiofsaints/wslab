package release

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTemplateValidates(t *testing.T) {
	if _, err := Load("../../../releases/examples/candidate-template.yaml"); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidDescriptorsFail(t *testing.T) {
	files, _ := filepath.Glob("testdata/invalid/*.yaml")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		if _, err := Parse(data); err == nil {
			t.Errorf("%s accepted", f)
		}
	}
}

const (
	testKey      = "github:1485075807"
	testRegistry = "southamerica-east1-docker.pkg.dev/tmp-site/rdv2/"
)

func published() *Descriptor {
	dig := func(c string) string {
		out := "sha256:"
		for len(out) < 71 {
			out += c
		}
		return out
	}
	rev := "0123456789abcdef0123456789abcdef01234567"
	return &Descriptor{
		SchemaVersion: SchemaVersion, Status: StatusCandidate, ReleaseID: "main-0123456789ab",
		Source: Source{RepositoryKey: testKey, Ref: "refs/heads/main", Revision: rev, State: "clean", ContentDigest: dig("f")},
		Components: []Component{
			{Name: "api", Implementation: "implemented", Image: testRegistry + "rdv2-api", Digest: dig("a")},
			{Name: "web", Implementation: "implemented", Image: testRegistry + "rdv2-web", Digest: dig("b")},
			{Name: "entry", Implementation: "implemented", Image: testRegistry + "rdv2-entry", Digest: dig("c")},
			{Name: "worker", Implementation: "implemented", Image: testRegistry + "rdv2-worker", Digest: dig("d")},
			{Name: "dispatcher", Implementation: "implemented", Image: testRegistry + "rdv2-worker", Digest: dig("d")},
		},
		Versions:  Versions{Contract: "0.4.0", Schema: "8", Workflow: "followup-v1", Agent: "followup-assistant@1"},
		Promotion: Promotion{Path: wantPath, Evidence: "artifacts/evidence/v0.1.0/"},
	}
}

// A descriptor is a published candidate only for the one repository and the
// one registry of the target, named after its own source revision.
func TestCheckPublication(t *testing.T) {
	if err := published().CheckPublication(testKey, testRegistry); err != nil {
		t.Fatalf("published candidate refused: %v", err)
	}
	tpl, err := Load("../../../releases/examples/candidate-template.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := tpl.CheckPublication(testKey, testRegistry); err == nil {
		t.Error("the pending template is publication-ready")
	}
	for name, change := range map[string]func(*Descriptor){
		"fixture repository":  func(d *Descriptor) { d.Source.RepositoryKey = "github:0" },
		"near repository key": func(d *Descriptor) { d.Source.RepositoryKey = testKey + "0" },
		"release of another":  func(d *Descriptor) { d.ReleaseID = "main-ffffffffffff" },
		"local release id":    func(d *Descriptor) { d.ReleaseID = "local-0123456789ab" },
		"local image":         func(d *Descriptor) { d.Components[0].Image = "rdv2-api" },
		"other registry":      func(d *Descriptor) { d.Components[1].Image = "registry.example.test/rdv2/rdv2-web" },
		"other project":       func(d *Descriptor) { d.Components[2].Image = "southamerica-east1-docker.pkg.dev/other/rdv2/rdv2-entry" },
		"swapped image":       func(d *Descriptor) { d.Components[0].Image = testRegistry + "rdv2-web" },
		"dispatcher image":    func(d *Descriptor) { d.Components[4].Image = testRegistry + "rdv2-dispatcher" },
		"dispatcher digest":   func(d *Descriptor) { d.Components[4].Digest = d.Components[0].Digest },
		"missing image": func(d *Descriptor) {
			d.Components[1].Implementation, d.Components[1].Digest = "not_implemented", "not_applicable"
		},
		"dirty source":         func(d *Descriptor) { d.Source.State = "dirty" },
		"not a main candidate": func(d *Descriptor) { d.Source.Ref = "refs/heads/feature" },
	} {
		d := published()
		change(d)
		if err := d.CheckPublication(testKey, testRegistry); err == nil {
			t.Errorf("%s: accepted as a published candidate", name)
		}
	}
	if err := published().CheckPublication(testKey, "southamerica-east1-docker.pkg.dev/tmp-site/rdv2"); err == nil {
		t.Error("a registry prefix without its trailing slash was accepted")
	}
}
