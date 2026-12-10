package release

import (
	"os"
	"path/filepath"
	"strings"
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
	scan := func(c string) *Scan { return &Scan{Medium: 2, Low: 1, Report: dig(c)} }
	comp := func(name, repo, d, att, rep string) Component {
		return Component{Name: name, Implementation: "implemented", Image: testRegistry + repo, Digest: dig(d),
			Platform: NodePlatform, Command: Commands[name], Provenance: dig(att), Scan: scan(rep)}
	}
	return &Descriptor{
		SchemaVersion: SchemaVersion, Status: StatusCandidate, ReleaseID: "main-0123456789ab",
		Source: Source{RepositoryKey: testKey, Ref: "refs/heads/main", Revision: rev, State: "clean", ContentDigest: dig("f")},
		Build: &Build{Workflow: PublishWorkflow, PublishedAt: "2026-12-10T12:00:00Z",
			Run: "https://github.com/guiofsaints/rdv2-lab/actions/runs/48340472439/attempts/1"},
		Scanner: &Scanner{Tool: "github.com/anchore/grype@v0.122.1", DatabaseSchema: "v6.1.3",
			DatabaseBuilt: "2026-12-10T04:00:00Z", Policy: ScanPolicy},
		Components: []Component{
			comp("api", "rdv2-api", "a", "1", "5"),
			comp("web", "rdv2-web", "b", "2", "6"),
			comp("entry", "rdv2-entry", "c", "3", "7"),
			comp("worker", "rdv2-worker", "d", "4", "8"),
			comp("dispatcher", "rdv2-worker", "d", "4", "8"),
		},
		Migration: &Migration{Image: testRegistry + "rdv2-api", Digest: dig("a"), Command: Commands["migration"]},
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
		// Facts observed by the publication step (P07-A25).
		"no build run":         func(d *Descriptor) { d.Build = nil },
		"other workflow":       func(d *Descriptor) { d.Build.Workflow = ".github/workflows/check.yml" },
		"run without attempt":  func(d *Descriptor) { d.Build.Run = "https://github.com/guiofsaints/rdv2-lab/actions/runs/1" },
		"local publish time":   func(d *Descriptor) { d.Build.PublishedAt = "2026-12-10T09:00:00-03:00" },
		"no scanner":           func(d *Descriptor) { d.Scanner = nil },
		"unpinned scanner":     func(d *Descriptor) { d.Scanner.Tool = "github.com/anchore/grype@latest" },
		"other scanner":        func(d *Descriptor) { d.Scanner.Tool = "github.com/aquasecurity/trivy@v0.69.4" },
		"other policy":         func(d *Descriptor) { d.Scanner.Policy = "report-only" },
		"stale database":       func(d *Descriptor) { d.Scanner.DatabaseBuilt = "2026-12-01T00:00:00Z" },
		"database from future": func(d *Descriptor) { d.Scanner.DatabaseBuilt = "2026-12-11T00:00:00Z" },
		"no database schema":   func(d *Descriptor) { d.Scanner.DatabaseSchema = "" },
		"wrong platform":       func(d *Descriptor) { d.Components[0].Platform = "linux/arm64" },
		"no platform":          func(d *Descriptor) { d.Components[2].Platform = "" },
		"wrong entrypoint":     func(d *Descriptor) { d.Components[0].Command = []string{"/usr/local/bin/worker"} },
		"default web command":  func(d *Descriptor) { d.Components[1].Command = []string{"docker-entrypoint.sh", "node"} },
		"dispatcher as worker": func(d *Descriptor) { d.Components[4].Command = Commands["worker"] },
		"missing provenance":   func(d *Descriptor) { d.Components[1].Provenance = "" },
		"dispatcher provenance": func(d *Descriptor) {
			d.Components[4].Provenance = d.Components[0].Provenance
		},
		"unscanned image":  func(d *Descriptor) { d.Components[2].Scan = nil },
		"blocking finding": func(d *Descriptor) { d.Components[1].Scan.Blocking, d.Components[1].Scan.High = 1, 1 },
		"dispatcher scan":  func(d *Descriptor) { d.Components[4].Scan = &Scan{Report: d.Components[0].Scan.Report} },
		"no migration":     func(d *Descriptor) { d.Migration = nil },
		"migration on web": func(d *Descriptor) {
			d.Migration.Image, d.Migration.Digest = d.Components[1].Image, d.Components[1].Digest
		},
		"migration command": func(d *Descriptor) { d.Migration.Command = Commands["api"] },
		"migration old api": func(d *Descriptor) { d.Migration.Digest = d.Components[3].Digest },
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

// The first main-derived candidate (main-5caf451449a4, 2026-12-09) predates
// the observed publication facts: its descriptor stays a valid record, but
// it is not publication-ready under the current policy.
func TestFirstCandidateLacksObservedFacts(t *testing.T) {
	d, err := Load("../../../artifacts/evidence/v0.1.0/RDV2-WS-P07/cloud/candidate/main-5caf451449a4.yaml")
	if err != nil {
		t.Fatal(err)
	}
	err = d.CheckPublication(testKey, testRegistry)
	if err == nil {
		t.Fatal("a candidate without scan and provenance records is publication-ready")
	}
	for _, want := range []string{"build is missing", "scanner is missing", "no vulnerability scan", "no attestation manifest", "migration is missing"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal does not say %q: %v", want, err)
		}
	}
}

// A branch preview lives in its own registry, is named after its own source
// revision, carries the same observed facts and is never promotable
// (RDV2-WS-P08, ADR-0015 A5).
func TestCheckPreview(t *testing.T) {
	const previewRegistry = "southamerica-east1-docker.pkg.dev/tmp-site/rdv2-preview/"
	preview := func() *Descriptor {
		d := published()
		d.Status, d.ReleaseID = StatusPreview, "preview-0123456789ab"
		d.Source.Ref = "refs/heads/feat/rdv2-ws-p08-remote-acceptance"
		d.Build.Workflow = PreviewWorkflow
		d.Promotion.Path = previewPath
		for i := range d.Components {
			d.Components[i].Image = strings.Replace(d.Components[i].Image, testRegistry, previewRegistry, 1)
		}
		d.Migration.Image = previewRegistry + "rdv2-api"
		return d
	}
	if err := preview().CheckPreview(testKey, previewRegistry); err != nil {
		t.Fatalf("published preview refused: %v", err)
	}
	if err := preview().CheckPublication(testKey, previewRegistry); err == nil {
		t.Error("a preview passes the candidate publication check")
	}
	if err := published().CheckPreview(testKey, testRegistry); err == nil {
		t.Error("a main candidate passes as a preview")
	}
	for name, change := range map[string]func(*Descriptor){
		"from main":           func(d *Descriptor) { d.Source.Ref = "refs/heads/main" },
		"tag ref":             func(d *Descriptor) { d.Source.Ref = "refs/tags/v0.1.0" },
		"candidate path":      func(d *Descriptor) { d.Promotion.Path = wantPath },
		"main release id":     func(d *Descriptor) { d.ReleaseID = "main-0123456789ab" },
		"other revision":      func(d *Descriptor) { d.ReleaseID = "preview-ffffffffffff" },
		"main registry image": func(d *Descriptor) { d.Components[0].Image = testRegistry + "rdv2-api" },
		"candidate workflow":  func(d *Descriptor) { d.Build.Workflow = PublishWorkflow },
		"blocking finding":    func(d *Descriptor) { d.Components[1].Scan.Blocking, d.Components[1].Scan.High = 1, 1 },
		"dirty source":        func(d *Descriptor) { d.Source.State = "dirty" },
	} {
		d := preview()
		change(d)
		if err := d.CheckPreview(testKey, previewRegistry); err == nil {
			t.Errorf("%s: preview accepted", name)
		}
	}
}
