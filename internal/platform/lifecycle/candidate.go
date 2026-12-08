package lifecycle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Local candidate inventory (RDV2-WS-P06 §7.1/7.4): one build of a clean
// main-source revision, exported as local OCI image layouts so that its
// manifest/index digests are verifiable without a registry. It is a local
// rehearsal record (rdv2.local-candidate/v1), never a publishable release
// descriptor: Docker image IDs, OCI digests, the local release id and the
// product version stay distinct fields.
//
// Layout: <CandidateDir>/<release>/
//
//	candidate.json   the inventory (written once, 0444)
//	oci/<component>/ OCI image layout exported with `docker save`
//	acceptance.json  staging acceptance (written once, after the staging run)
//	REVOKED          eligibility revoked (reason inside)
const CandidateSchema = "rdv2.local-candidate/v1"

// CandidateInventory is the inventory of one candidate build.
type CandidateInventory struct {
	Schema      string               `json:"schema"`
	ReleaseID   string               `json:"releaseId"`
	Publishable bool                 `json:"publishable"`
	Note        string               `json:"note"`
	Source      CandidateSource      `json:"source"`
	Versions    CandidateVersions    `json:"versions"`
	Build       map[string]string    `json:"build"`
	Components  []CandidateComponent `json:"components"`
	CreatedAt   time.Time            `json:"createdAt"`
}

// CandidateSource is the frozen build input.
type CandidateSource struct {
	RepositoryKey string `json:"repositoryKey"`
	Ref           string `json:"ref"`
	Revision      string `json:"revision"`
	State         string `json:"state"`
	ContentDigest string `json:"contentDigest"`
}

// CandidateVersions are the compatibility-relevant versions.
type CandidateVersions struct {
	Contract string `json:"contract"`
	Schema   string `json:"schema"`
}

// CandidateComponent maps one runnable image to its verified identities.
type CandidateComponent struct {
	Name           string `json:"name"`
	Tag            string `json:"tag"`
	DockerImageID  string `json:"dockerImageId"`  // what `docker image inspect` reports (containerd store: the index digest)
	OCIIndexDigest string `json:"ociIndexDigest"` // image index in the local layout
	ManifestDigest string `json:"ociManifestDigest"`
	ConfigDigest   string `json:"configDigest"`
	Layout         string `json:"layout"` // relative to the candidate directory
	Entrypoint     string `json:"entrypoint,omitempty"`
}

// Acceptance is the retained staging acceptance of a candidate.
type Acceptance struct {
	Schema      string            `json:"schema"`
	ReleaseID   string            `json:"releaseId"`
	Staging     string            `json:"staging"`
	Incarnation int               `json:"incarnation"`
	Result      string            `json:"result"` // passed | failed
	Versions    CandidateVersions `json:"versions"`
	Evidence    string            `json:"evidence"`
	Checks      int               `json:"checks"`
	At          time.Time         `json:"at"`
}

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// CandidatePath is the directory of a release's candidate.
func CandidatePath(root, release string) (string, error) {
	if !releasePattern.MatchString(release) {
		return "", fmt.Errorf("invalid release id %q", release)
	}
	return filepath.Join(root, release), nil
}

// LoadCandidate reads and structurally validates an inventory.
func LoadCandidate(dir string) (*CandidateInventory, error) {
	b, err := os.ReadFile(filepath.Join(dir, "candidate.json")) //nolint:gosec // ledger-owned path
	if err != nil {
		return nil, fmt.Errorf("candidate inventory: %w", err)
	}
	var c CandidateInventory
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("candidate inventory: %w", err)
	}
	if c.Schema != CandidateSchema || c.Publishable || c.Source.State != "clean" || len(c.Components) != 5 {
		return nil, errors.New("candidate inventory: wrong schema, publishable flag, unclean source or component set")
	}
	return &c, nil
}

// VerifyCandidate re-reads every OCI blob the layouts reference and checks
// their digests and sizes, the index -> manifest -> config chain and the
// mapping of each component to the build binding's image IDs (the images
// that actually run). It returns the inventory on success.
func VerifyCandidate(dir string, b *Build) (*CandidateInventory, error) {
	c, err := LoadCandidate(dir)
	if err != nil {
		return nil, err
	}
	if c.ReleaseID != b.ReleaseID || c.Source.Revision != b.SourceRevision || c.Source.ContentDigest != b.ContentDigest {
		return nil, errors.New("candidate inventory does not describe this release's build")
	}
	want := map[string]string{"api": b.APIImage, "web": b.WebImage, "entry": b.EntryImage, "worker": b.WorkerImage, "dispatcher": b.WorkerImage}
	for _, comp := range c.Components {
		id, ok := want[comp.Name]
		if !ok {
			return nil, fmt.Errorf("candidate component %q is unknown", comp.Name)
		}
		if comp.DockerImageID != id {
			return nil, fmt.Errorf("component %s: image %s is not the bound %s", comp.Name, comp.DockerImageID, id)
		}
		if err := verifyLayout(filepath.Join(dir, filepath.Clean("/"+comp.Layout)), comp); err != nil {
			return nil, fmt.Errorf("component %s: %w", comp.Name, err)
		}
		delete(want, comp.Name)
	}
	if len(want) != 0 {
		return nil, errors.New("candidate inventory lacks components")
	}
	return c, nil
}

type ociDescriptor struct {
	MediaType string            `json:"mediaType"`
	Digest    string            `json:"digest"`
	Size      int64             `json:"size"`
	Platform  map[string]string `json:"platform,omitempty"`
}

type ociDoc struct {
	MediaType string          `json:"mediaType"`
	Manifests []ociDescriptor `json:"manifests"`
	Config    *ociDescriptor  `json:"config"`
	Layers    []ociDescriptor `json:"layers"`
}

// verifyLayout checks one exported layout against its component record.
func verifyLayout(layout string, comp CandidateComponent) error {
	var top ociDoc
	if err := readJSON(filepath.Join(layout, "index.json"), &top); err != nil {
		return err
	}
	if len(top.Manifests) != 1 || top.Manifests[0].Digest != comp.OCIIndexDigest {
		return fmt.Errorf("layout index does not reference %s", comp.OCIIndexDigest)
	}
	idx, err := blob(layout, top.Manifests[0])
	if err != nil {
		return err
	}
	var index ociDoc
	if err := json.Unmarshal(idx, &index); err != nil {
		return err
	}
	found := false
	for _, m := range index.Manifests {
		raw, err := blob(layout, m)
		if err != nil {
			return err
		}
		var man ociDoc
		if err := json.Unmarshal(raw, &man); err != nil || man.Config == nil {
			return fmt.Errorf("manifest %s unreadable", m.Digest)
		}
		if _, err := blob(layout, *man.Config); err != nil {
			return err
		}
		for _, l := range man.Layers {
			if _, err := blobHash(layout, l); err != nil {
				return err
			}
		}
		if m.Digest == comp.ManifestDigest && man.Config.Digest == comp.ConfigDigest {
			found = true
		}
	}
	// The bound image ID is what runs: with the containerd image store it
	// is the image index digest, with the classic store the config digest.
	if comp.DockerImageID != comp.OCIIndexDigest && comp.DockerImageID != comp.ConfigDigest {
		return fmt.Errorf("image %s is neither the layout's index %s nor its config %s", comp.DockerImageID, comp.OCIIndexDigest, comp.ConfigDigest)
	}
	if !found {
		return fmt.Errorf("index %s does not hold manifest %s with config %s", comp.OCIIndexDigest, comp.ManifestDigest, comp.ConfigDigest)
	}
	return nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path) //nolint:gosec // ledger-owned path
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func blobFile(layout string, d ociDescriptor) (string, error) {
	if !digestPattern.MatchString(d.Digest) {
		return "", fmt.Errorf("invalid digest %q", d.Digest)
	}
	return filepath.Join(layout, "blobs", "sha256", strings.TrimPrefix(d.Digest, "sha256:")), nil
}

// blob reads a (small, JSON) blob and verifies digest and size.
func blob(layout string, d ociDescriptor) ([]byte, error) {
	p, err := blobFile(layout, d)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p) //nolint:gosec // digest-named path
	if err != nil {
		return nil, fmt.Errorf("blob %s missing: %w", d.Digest, err)
	}
	sum := sha256.Sum256(b)
	if "sha256:"+hex.EncodeToString(sum[:]) != d.Digest || int64(len(b)) != d.Size {
		return nil, fmt.Errorf("blob %s does not match its digest or size", d.Digest)
	}
	return b, nil
}

// blobHash streams a (large) blob and verifies digest and size.
func blobHash(layout string, d ociDescriptor) (int64, error) {
	p, err := blobFile(layout, d)
	if err != nil {
		return 0, err
	}
	f, err := os.Open(p) //nolint:gosec // digest-named path
	if err != nil {
		return 0, fmt.Errorf("blob %s missing: %w", d.Digest, err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, err
	}
	if "sha256:"+hex.EncodeToString(h.Sum(nil)) != d.Digest || n != d.Size {
		return 0, fmt.Errorf("blob %s does not match its digest or size", d.Digest)
	}
	return n, nil
}

// Eligible reports whether a verified candidate may be promoted to main:
// accepted in staging with the same compatibility metadata, not revoked,
// and not older in schema than main's current realization.
func Eligible(dir string, c *CandidateInventory, mainSchema string) error {
	if b, err := os.ReadFile(filepath.Join(dir, "REVOKED")); err == nil { //nolint:gosec // ledger-owned path
		return fmt.Errorf("candidate eligibility revoked: %s", strings.TrimSpace(string(b)))
	}
	var a Acceptance
	if err := readJSON(filepath.Join(dir, "acceptance.json"), &a); err != nil {
		return fmt.Errorf("no retained staging acceptance: %w", err)
	}
	if a.ReleaseID != c.ReleaseID || a.Result != "passed" || a.Checks < 1 {
		return fmt.Errorf("staging acceptance of %s is %q (%d checks)", a.ReleaseID, a.Result, a.Checks)
	}
	if a.Versions != c.Versions {
		return fmt.Errorf("staging accepted other compatibility metadata (%+v, candidate %+v)", a.Versions, c.Versions)
	}
	if mainSchema != "" {
		cur, err1 := strconv.Atoi(mainSchema)
		next, err2 := strconv.Atoi(c.Versions.Schema)
		if err1 != nil || err2 != nil || next < cur {
			return fmt.Errorf("candidate schema %s cannot replace main schema %s (no downgrade)", c.Versions.Schema, mainSchema)
		}
	}
	return nil
}
