// Package release validates the versioned release-descriptor contract
// (wslab.release/v1alpha1): the shape of every descriptor, and for a
// published candidate its binding to one repository, one registry and the
// main revision it was built from, together with the build run, the
// observed platform, command and provenance of every image and the result
// of the vulnerability scan under the publication policy. Reading those
// facts back from the registry is the publication step's job; promotion is
// P08.
package release

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"
)

// SchemaVersion is the accepted descriptor format.
const SchemaVersion = "wslab.release/v1alpha1"

// Descriptor statuses. A template may carry pending references; a candidate
// must reference a clean main revision and published immutable digests.
const (
	StatusTemplate  = "template"
	StatusCandidate = "candidate"
	// StatusPreview is a branch build in the separate preview repository
	// (WSLAB-P08, ADR-0015 A5). It is never promotable: CheckPublication
	// refuses it, and its promotion path ends at the preview environment.
	StatusPreview = "preview"
	pending       = "pending"
)

// Descriptor links source, immutable component digests and versions. The
// build, scanner and migration sections and the observed fields of each
// component are optional in the format (templates and local descriptors do
// not have them) and required for a published candidate.
type Descriptor struct {
	SchemaVersion string      `yaml:"schemaVersion"`
	Status        string      `yaml:"status"`
	ReleaseID     string      `yaml:"releaseId"`
	Source        Source      `yaml:"source"`
	Build         *Build      `yaml:"build,omitempty"`
	Scanner       *Scanner    `yaml:"scanner,omitempty"`
	Components    []Component `yaml:"components"`
	Migration     *Migration  `yaml:"migration,omitempty"`
	Versions      Versions    `yaml:"versions"`
	Promotion     Promotion   `yaml:"promotion"`
}

// Build identifies the run that published the candidate.
type Build struct {
	Workflow    string `yaml:"workflow"`    // repository path of the publishing workflow
	Run         string `yaml:"run"`         // https://github.com/<owner>/<repo>/actions/runs/<id>/attempts/<n>
	PublishedAt string `yaml:"publishedAt"` // RFC 3339 UTC, after the registry read-back
}

// Scanner identifies the vulnerability scanner, its database and the
// publication policy the results were judged by.
type Scanner struct {
	Tool           string `yaml:"tool"`           // Go module path@version of the scanner
	DatabaseSchema string `yaml:"databaseSchema"` // scanner database schema version
	DatabaseBuilt  string `yaml:"databaseBuilt"`  // RFC 3339 build time of the database
	Policy         string `yaml:"policy"`         // ScanPolicy
}

// Migration maps the schema migration job to the api image and its command.
type Migration struct {
	Image   string   `yaml:"image"`
	Digest  string   `yaml:"digest"`
	Command []string `yaml:"command"`
}

// Source identifies the build input.
type Source struct {
	RepositoryKey string `yaml:"repositoryKey"`
	Ref           string `yaml:"ref"`
	Revision      string `yaml:"revision"`
	State         string `yaml:"state"`
	ContentDigest string `yaml:"contentDigest"`
}

// Component is one deployable image. Platform, Command, Provenance and
// Scan are observed on the published image index by the publication step.
type Component struct {
	Name           string   `yaml:"name"`
	Implementation string   `yaml:"implementation"`
	Image          string   `yaml:"image"`
	Digest         string   `yaml:"digest"`
	Platform       string   `yaml:"platform,omitempty"`
	Command        []string `yaml:"command,omitempty"`
	Provenance     string   `yaml:"provenance,omitempty"` // attestation manifest digest (SBOM and provenance)
	Scan           *Scan    `yaml:"scan,omitempty"`
}

// Scan is the per-image result of the vulnerability scan: findings by
// severity, the findings the policy blocks on, and the digest of the full
// scanner report.
type Scan struct {
	Critical   int    `yaml:"critical"`
	High       int    `yaml:"high"`
	Medium     int    `yaml:"medium"`
	Low        int    `yaml:"low"`
	Negligible int    `yaml:"negligible"`
	Unknown    int    `yaml:"unknown"`
	Blocking   int    `yaml:"blocking"`
	Report     string `yaml:"report"`
}

// Versions lists compatibility-relevant versions.
type Versions struct {
	Contract string `yaml:"contract"`
	Schema   string `yaml:"schema"`
	Workflow string `yaml:"workflow"`
	Agent    string `yaml:"agent"`
}

// Promotion records the fixed promotion path and evidence location.
type Promotion struct {
	Path     []string `yaml:"path"`
	Evidence string   `yaml:"evidence"`
}

// Publication facts every published candidate must show.
const (
	// PublishWorkflow is the only workflow that publishes candidates.
	PublishWorkflow = ".github/workflows/publish-candidate.yml"
	// PreviewWorkflow is the only workflow that publishes branch previews.
	PreviewWorkflow = ".github/workflows/publish-preview.yml"
	// NodePlatform is the platform of the study node (one e2-standard-8).
	NodePlatform = "linux/amd64"
	// ScanPolicy names the publication policy of ScanBlocks.
	ScanPolicy = "block-fixable-critical-high-or-known-exploited"
	// MaxDatabaseAge bounds how old the scanner database may be at
	// publication (the scanner's own default refusal age).
	MaxDatabaseAge = 120 * time.Hour
)

// Commands are the processes each component runs: the image entrypoint and
// command as built (apps/*/Dockerfile, platform/entry/Dockerfile), and for
// the dispatcher and the migration the override the deployment renderer
// sets on the worker and api images (internal/platform/deployment).
var Commands = map[string][]string{
	"api":        {"/usr/local/bin/api"},
	"web":        {"docker-entrypoint.sh", "node", "apps/web/server.js"},
	"entry":      {"/docker-entrypoint.sh", "nginx", "-g", "daemon off;"},
	"worker":     {"/usr/local/bin/worker"},
	"dispatcher": {"/usr/local/bin/dispatcher"},
	"migration":  {"/usr/local/bin/migrate"},
}

var (
	sha         = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digest      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repoKey     = regexp.MustCompile(`^github:[0-9]+$`)
	runURL      = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/actions/runs/[0-9]+/attempts/[0-9]+$`)
	scannerTool = regexp.MustCompile(`^github\.com/anchore/grype@v[0-9]+\.[0-9]+\.[0-9]+$`)
	dbSchema    = regexp.MustCompile(`^v[0-9]+(\.[0-9]+)*$`)
	wantPath    = []string{"main-revision", "immutable-candidate", "ephemeral-staging", "main-production"}
	previewPath = []string{"branch-revision", "preview"}
	branchRef   = regexp.MustCompile(`^refs/heads/[A-Za-z0-9._/-]+$`)
	components  = []string{"api", "web", "entry", "worker", "dispatcher"}
)

// Parse strictly decodes and validates a descriptor.
func Parse(data []byte) (*Descriptor, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var d Descriptor
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("decode release descriptor: %w", err)
	}
	return &d, d.Validate()
}

// Load reads and validates a descriptor file.
func Load(path string) (*Descriptor, error) {
	data, err := os.ReadFile(path) //nolint:gosec // operator-selected path
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Validate enforces the descriptor contract without fabricating identities.
func (d *Descriptor) Validate() error {
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	tmpl := d.Status == StatusTemplate
	if d.SchemaVersion != SchemaVersion {
		add("schemaVersion must be %q", SchemaVersion)
	}
	preview := d.Status == StatusPreview
	if d.Status != StatusTemplate && d.Status != StatusCandidate && !preview {
		add("status must be template, candidate or preview")
	}
	if d.ReleaseID == "" || (!tmpl && d.ReleaseID == pending) {
		add("releaseId is required")
	}
	switch {
	case preview:
		if !repoKey.MatchString(d.Source.RepositoryKey) || !branchRef.MatchString(d.Source.Ref) || d.Source.Ref == "refs/heads/main" {
			add("previews are built from a branch other than main of an immutable repository key")
		}
	case !repoKey.MatchString(d.Source.RepositoryKey) || d.Source.Ref != "refs/heads/main":
		add("candidates are built from refs/heads/main of an immutable repository key")
	}
	if !matchOrPending(sha, d.Source.Revision, tmpl) {
		add("source.revision must be a commit SHA (pending only in templates)")
	}
	if !tmpl && d.Source.State != "clean" {
		add("a candidate must be built from a clean source tree")
	}
	if !matchOrPending(digest, d.Source.ContentDigest, tmpl) {
		add("source.contentDigest must be sha256:<hex>")
	}
	seen := map[string]bool{}
	for _, c := range d.Components {
		seen[c.Name] = true
		switch c.Implementation {
		case "implemented":
			if !matchOrPending(digest, c.Digest, tmpl) {
				add("component %s: digest must be a registry manifest digest (pending only in templates)", c.Name)
			}
		case "not_implemented":
			if c.Digest != "not_applicable" {
				add("component %s: unimplemented components carry digest not_applicable", c.Name)
			}
		default:
			add("component %s: implementation must be implemented or not_implemented", c.Name)
		}
		if c.Provenance != "" && !digest.MatchString(c.Provenance) {
			add("component %s: provenance must be the attestation manifest digest", c.Name)
		}
		if s := c.Scan; s != nil && (min(s.Critical, s.High, s.Medium, s.Low, s.Negligible, s.Unknown, s.Blocking) < 0 || !digest.MatchString(s.Report)) {
			add("component %s: scan counts must not be negative and the report must be a sha256 digest", c.Name)
		}
	}
	for _, n := range components {
		if !seen[n] {
			add("component %s is missing", n)
		}
	}
	if d.Versions.Contract == "" || d.Versions.Schema == "" || d.Versions.Workflow == "" || d.Versions.Agent == "" {
		add("versions.contract/schema/workflow/agent are required (use not_applicable where unimplemented)")
	}
	path := wantPath
	if preview {
		path = previewPath
	}
	if !slices.Equal(d.Promotion.Path, path) {
		add("promotion.path must be %v", path)
	}
	if d.Promotion.Evidence == "" {
		add("promotion.evidence location is required")
	}
	return errors.Join(errs...)
}

// CheckPublication tells whether a valid descriptor names a published
// candidate of this repository in this registry. repositoryKey is the
// immutable key of the only repository that may publish; registry is the
// image path prefix every component must live under, ending in "/". It does
// not contact the registry.
func (d *Descriptor) CheckPublication(repositoryKey, registry string) error {
	if err := d.Validate(); err != nil {
		return err
	}
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if d.Status != StatusCandidate {
		add("status is %s, not candidate", d.Status)
	}
	if !repoKey.MatchString(repositoryKey) || d.Source.RepositoryKey != repositoryKey {
		add("source.repositoryKey %s is not the publishing repository %s", d.Source.RepositoryKey, repositoryKey)
	}
	// A candidate is named after the revision it was built from, so one
	// revision cannot carry two releases and a release names its source.
	if !sha.MatchString(d.Source.Revision) || d.ReleaseID != "main-"+d.Source.Revision[:12] {
		add("releaseId %s is not main-<first 12 characters of source.revision>", d.ReleaseID)
	}
	if registry == "" || registry[len(registry)-1] != '/' {
		add("the registry prefix must end in /")
	}
	byName := map[string]Component{}
	for _, c := range d.Components {
		byName[c.Name] = c
		if c.Implementation != "implemented" {
			add("component %s is not implemented: a published candidate carries every image", c.Name)
			continue
		}
		// The dispatcher runs the worker image with another entrypoint.
		repo := "wslab-" + c.Name
		if c.Name == "dispatcher" {
			repo = "wslab-worker"
		}
		if c.Image != registry+repo {
			add("component %s: image %s is not %s%s", c.Name, c.Image, registry, repo)
		}
	}
	if byName["dispatcher"].Digest != byName["worker"].Digest {
		add("the dispatcher must be the worker image at the same digest")
	}
	errs = append(errs, d.checkObserved(byName, PublishWorkflow)...)
	return errors.Join(errs...)
}

// CheckPreview tells whether a valid descriptor names a published branch
// preview of this repository in the preview registry: status preview,
// releaseId preview-<sha12>, every image under the registry prefix, and the
// same observed facts and scan policy as a candidate, published by the
// preview workflow. A preview never satisfies CheckPublication.
func (d *Descriptor) CheckPreview(repositoryKey, registry string) error {
	if err := d.Validate(); err != nil {
		return err
	}
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	if d.Status != StatusPreview {
		add("status is %s, not preview", d.Status)
	}
	if !repoKey.MatchString(repositoryKey) || d.Source.RepositoryKey != repositoryKey {
		add("source.repositoryKey %s is not the publishing repository %s", d.Source.RepositoryKey, repositoryKey)
	}
	if !sha.MatchString(d.Source.Revision) || d.ReleaseID != "preview-"+d.Source.Revision[:12] {
		add("releaseId %s is not preview-<first 12 characters of source.revision>", d.ReleaseID)
	}
	if registry == "" || registry[len(registry)-1] != '/' {
		add("the registry prefix must end in /")
	}
	byName := map[string]Component{}
	for _, c := range d.Components {
		byName[c.Name] = c
		repo := "wslab-" + c.Name
		if c.Name == "dispatcher" {
			repo = "wslab-worker"
		}
		if c.Implementation != "implemented" || c.Image != registry+repo {
			add("component %s: image %s is not %s%s", c.Name, c.Image, registry, repo)
		}
	}
	if byName["dispatcher"].Digest != byName["worker"].Digest {
		add("the dispatcher must be the worker image at the same digest")
	}
	errs = append(errs, d.checkObserved(byName, PreviewWorkflow)...)
	return errors.Join(errs...)
}

// checkObserved requires the facts the publication step read back from the
// registry and the scan result: one build run, the node platform and the
// expected command of every image, an attestation manifest, a scan with no
// blocking finding under ScanPolicy, and the migration on the api image.
func (d *Descriptor) checkObserved(byName map[string]Component, workflow string) []error {
	var errs []error
	add := func(f string, a ...any) { errs = append(errs, fmt.Errorf(f, a...)) }
	var published time.Time
	if b := d.Build; b == nil {
		add("build is missing: a published candidate names its publishing run")
	} else {
		if b.Workflow != workflow {
			add("build.workflow %q is not %s", b.Workflow, workflow)
		}
		if !runURL.MatchString(b.Run) {
			add("build.run %q is not a GitHub Actions run attempt URL", b.Run)
		}
		var err error
		if published, err = time.Parse(time.RFC3339, b.PublishedAt); err != nil || published.Location() != time.UTC {
			add("build.publishedAt %q is not an RFC 3339 UTC time", b.PublishedAt)
		}
	}
	if s := d.Scanner; s == nil {
		add("scanner is missing: a published candidate carries its vulnerability scan")
	} else {
		if !scannerTool.MatchString(s.Tool) {
			add("scanner.tool %q is not a pinned github.com/anchore/grype version", s.Tool)
		}
		if !dbSchema.MatchString(s.DatabaseSchema) {
			add("scanner.databaseSchema %q is not a schema version", s.DatabaseSchema)
		}
		if s.Policy != ScanPolicy {
			add("scanner.policy %q is not %s", s.Policy, ScanPolicy)
		}
		built, err := time.Parse(time.RFC3339, s.DatabaseBuilt)
		switch {
		case err != nil:
			add("scanner.databaseBuilt %q is not an RFC 3339 time", s.DatabaseBuilt)
		case !published.IsZero() && (built.After(published) || published.Sub(built) > MaxDatabaseAge):
			add("scanner database built %s is not within %s before the publication %s", s.DatabaseBuilt, MaxDatabaseAge, d.Build.PublishedAt)
		}
	}
	for _, n := range components {
		c, ok := byName[n]
		if !ok || c.Implementation != "implemented" {
			continue // reported by CheckPublication
		}
		if c.Platform != NodePlatform {
			add("component %s: platform %q is not %s", n, c.Platform, NodePlatform)
		}
		if !slices.Equal(c.Command, Commands[n]) {
			add("component %s: command %q is not %q", n, c.Command, Commands[n])
		}
		if !digest.MatchString(c.Provenance) {
			add("component %s: no attestation manifest (SBOM and provenance) recorded", n)
		}
		switch {
		case c.Scan == nil:
			add("component %s: no vulnerability scan recorded", n)
		case c.Scan.Blocking != 0:
			add("component %s: %d blocking findings under %s", n, c.Scan.Blocking, ScanPolicy)
		}
	}
	if w, x := byName["worker"], byName["dispatcher"]; x.Provenance != w.Provenance || (x.Scan == nil) != (w.Scan == nil) || (x.Scan != nil && *x.Scan != *w.Scan) {
		add("the dispatcher must carry the worker image's provenance and scan")
	}
	api := byName["api"]
	switch m := d.Migration; {
	case m == nil:
		add("migration is missing: the migration job runs the api image")
	case m.Image != api.Image || m.Digest != api.Digest || !slices.Equal(m.Command, Commands["migration"]):
		add("migration must run the api image at its digest with %q", Commands["migration"])
	}
	return errs
}

// matchOrPending accepts a well-formed value, or the pending placeholder in a
// template.
func matchOrPending(re *regexp.Regexp, v string, template bool) bool {
	return re.MatchString(v) || (template && v == pending)
}
