// Package release validates the versioned release-descriptor contract
// (rdv2.release/v1alpha1): the shape of every descriptor, and for a
// published candidate its binding to one repository, one registry and the
// main revision it was built from. Reading digests back from the registry
// is the publication step's job; promotion is P08.
package release

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// SchemaVersion is the accepted descriptor format.
const SchemaVersion = "rdv2.release/v1alpha1"

// Descriptor statuses. A template may carry pending references; a candidate
// must reference a clean main revision and published immutable digests.
const (
	StatusTemplate  = "template"
	StatusCandidate = "candidate"
	pending         = "pending"
)

// Descriptor links source, immutable component digests and versions.
type Descriptor struct {
	SchemaVersion string      `yaml:"schemaVersion"`
	Status        string      `yaml:"status"`
	ReleaseID     string      `yaml:"releaseId"`
	Source        Source      `yaml:"source"`
	Components    []Component `yaml:"components"`
	Versions      Versions    `yaml:"versions"`
	Promotion     Promotion   `yaml:"promotion"`
}

// Source identifies the build input.
type Source struct {
	RepositoryKey string `yaml:"repositoryKey"`
	Ref           string `yaml:"ref"`
	Revision      string `yaml:"revision"`
	State         string `yaml:"state"`
	ContentDigest string `yaml:"contentDigest"`
}

// Component is one deployable image.
type Component struct {
	Name           string `yaml:"name"`
	Implementation string `yaml:"implementation"`
	Image          string `yaml:"image"`
	Digest         string `yaml:"digest"`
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

var (
	sha        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	digest     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repoKey    = regexp.MustCompile(`^github:[0-9]+$`)
	wantPath   = []string{"main-revision", "immutable-candidate", "ephemeral-staging", "main-production"}
	components = []string{"api", "web", "entry", "worker", "dispatcher"}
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
	if d.Status != StatusTemplate && d.Status != StatusCandidate {
		add("status must be template or candidate")
	}
	if d.ReleaseID == "" || (!tmpl && d.ReleaseID == pending) {
		add("releaseId is required")
	}
	if !repoKey.MatchString(d.Source.RepositoryKey) || d.Source.Ref != "refs/heads/main" {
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
	}
	for _, n := range components {
		if !seen[n] {
			add("component %s is missing", n)
		}
	}
	if d.Versions.Contract == "" || d.Versions.Schema == "" || d.Versions.Workflow == "" || d.Versions.Agent == "" {
		add("versions.contract/schema/workflow/agent are required (use not_applicable where unimplemented)")
	}
	if len(d.Promotion.Path) != len(wantPath) {
		add("promotion.path must be %v", wantPath)
	} else {
		for i := range wantPath {
			if d.Promotion.Path[i] != wantPath[i] {
				add("promotion.path must be %v", wantPath)
				break
			}
		}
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
		repo := "rdv2-" + c.Name
		if c.Name == "dispatcher" {
			repo = "rdv2-worker"
		}
		if c.Image != registry+repo {
			add("component %s: image %s is not %s%s", c.Name, c.Image, registry, repo)
		}
	}
	if byName["dispatcher"].Digest != byName["worker"].Digest {
		add("the dispatcher must be the worker image at the same digest")
	}
	return errors.Join(errs...)
}

// matchOrPending accepts a well-formed value, or the pending placeholder in a
// template.
func matchOrPending(re *regexp.Regexp, v string, template bool) bool {
	return re.MatchString(v) || (template && v == pending)
}
