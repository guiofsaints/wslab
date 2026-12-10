package cloud

// Bound releases of the cloud lifecycle (RDV2-WS-P08, ADR-0015 A5). A
// published release enters the engine only through Bind: its descriptor is
// checked against the publication rules of its kind (a main candidate in
// the study registry, or a branch preview in the preview registry), stored
// once under <Dir>/<release>.yaml and turned into the engine's build binding
// <BuildDir>/<release>.env (registry index digests, clean source). Staging
// and main are then gated on those descriptors and, for main, on a retained
// passed staging acceptance in the evidence bucket.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
	"github.com/guiofsaints/rdv2-lab/internal/platform/release"
)

// Releases is the operator's store of bound published releases.
type Releases struct {
	Dir             string // <ledger>/releases
	BuildDir        string // the engine's build bindings
	RepositoryKey   string
	Registry        string // study registry prefix, ending in /
	PreviewRegistry string // preview registry prefix, ending in /
	Acceptance      ObjectStore
}

var boundRelease = regexp.MustCompile(`^(main|preview)-[0-9a-f]{12}$`)

// check verifies a descriptor against the publication rules its release id
// names.
func (r Releases) check(d *release.Descriptor) error {
	switch {
	case !boundRelease.MatchString(d.ReleaseID):
		return fmt.Errorf("release %q is neither a main candidate nor a branch preview", d.ReleaseID)
	case d.ReleaseID[:5] == "main-":
		return d.CheckPublication(r.RepositoryKey, r.Registry)
	default:
		return d.CheckPreview(r.RepositoryKey, r.PreviewRegistry)
	}
}

// Bind verifies a published descriptor and records it and its build binding
// once. Binding the same descriptor again is a no-op; a different
// descriptor for a bound release is refused.
func (r Releases) Bind(path string) (*release.Descriptor, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // operator-selected descriptor
	if err != nil {
		return nil, err
	}
	d, err := release.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err := r.check(d); err != nil {
		return nil, fmt.Errorf("descriptor %s is not bindable: %w", path, err)
	}
	images := map[string]string{}
	for _, c := range d.Components {
		images[c.Name] = c.Digest
	}
	b := &lifecycle.Build{ReleaseID: d.ReleaseID, SourceRevision: d.Source.Revision, SourceRef: d.Source.Ref,
		SourceState: d.Source.State, ContentDigest: d.Source.ContentDigest, APIImage: images["api"], WebImage: images["web"],
		EntryImage: images["entry"], WorkerImage: images["worker"]}
	if d.Build != nil {
		b.BuiltAt = d.Build.PublishedAt
	}
	for _, w := range []struct {
		dir, name string
		data      []byte
	}{{r.Dir, d.ReleaseID + ".yaml", raw}, {r.BuildDir, d.ReleaseID + ".env", []byte(b.Env())}} {
		if err := writeOnce(filepath.Join(w.dir, w.name), w.data); err != nil {
			return nil, err
		}
	}
	return d, nil
}

func writeOnce(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil { //nolint:gosec // ledger-owned path
		if !bytes.Equal(old, data) {
			return fmt.Errorf("%s is bound with other content: refusing to rewrite it", path)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400) //nolint:gosec // ledger-owned path
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Descriptor reads a bound release and verifies it again.
func (r Releases) Descriptor(id string) (*release.Descriptor, error) {
	if !boundRelease.MatchString(id) {
		return nil, fmt.Errorf("release %q is not a bindable release id", id)
	}
	d, err := release.Load(filepath.Join(r.Dir, id+".yaml"))
	if err != nil {
		return nil, fmt.Errorf("release %s is not bound: %w", id, err)
	}
	if err := r.check(d); err != nil {
		return nil, err
	}
	return d, nil
}

// StagingAcceptance is the retained, write-once acceptance of a candidate
// in staging (acceptance/<release>.json in the evidence bucket).
type StagingAcceptance struct {
	Schema      string `json:"schema"`
	ReleaseID   string `json:"releaseId"`
	Staging     string `json:"staging"`
	Incarnation int    `json:"incarnation"`
	Result      string `json:"result"`        // passed | failed
	Versions    string `json:"schemaVersion"` // the candidate's database schema version
	Descriptor  string `json:"descriptorSha256"`
	Evidence    string `json:"evidence"`
	At          string `json:"at"`
}

// AcceptanceSchema names the acceptance record format.
const AcceptanceSchema = "rdv2.staging-acceptance/v1"

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func acceptanceObject(id string) string { return "acceptance/" + id + ".json" }

// Accept records, write-once, the staging result of a bound candidate:
// passed (main may then promote exactly this descriptor) or failed (the
// poller disposes its staging). incarnation is the staging incarnation
// that was judged; evidence names where the judgement's evidence lives.
// A recorded result is never overwritten; a wrong one is revoked with
// acceptance/<release>.revoked by the owner.
func (r Releases) Accept(releaseID, result, evidence string, incarnation int, now time.Time) (*StagingAcceptance, error) {
	if result != "passed" && result != "failed" {
		return nil, fmt.Errorf("acceptance result %q is neither passed nor failed", result)
	}
	if strings.TrimSpace(evidence) == "" || incarnation < 1 {
		return nil, errors.New("an acceptance needs its evidence reference and the judged staging incarnation")
	}
	if r.Acceptance == nil {
		return nil, errors.New("no acceptance store configured")
	}
	d, err := r.Descriptor(releaseID)
	if err != nil {
		return nil, err
	}
	if d.Status != release.StatusCandidate {
		return nil, fmt.Errorf("release %s is a %s, not a candidate", releaseID, d.Status)
	}
	desc, err := os.ReadFile(filepath.Join(r.Dir, releaseID+".yaml"))
	if err != nil {
		return nil, err
	}
	a := &StagingAcceptance{Schema: AcceptanceSchema, ReleaseID: releaseID, Staging: "stg-" + d.Source.Revision[:12],
		Incarnation: incarnation, Result: result, Versions: d.Versions.Schema, Descriptor: sha256Hex(desc),
		Evidence: evidence, At: now.UTC().Format(time.RFC3339)}
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := r.Acceptance.Create(acceptanceObject(releaseID), append(raw, '\n')); err != nil {
		if errors.Is(err, ErrExists) {
			return nil, fmt.Errorf("the acceptance of %s is already recorded; it is never overwritten", releaseID)
		}
		return nil, err
	}
	return a, nil
}

func revocationObject(id string) string { return "acceptance/" + id + ".revoked" }

var _ lifecycle.CandidateGate = Releases{}

// Check gates staging on a bound candidate of the event's revision, and
// main additionally on a passed, unrevoked staging acceptance of exactly
// that descriptor and on no schema downgrade.
func (r Releases) Check(e *lifecycle.Event, kind environment.Kind, current *lifecycle.State) error {
	d, err := r.Descriptor(e.Release)
	if err != nil {
		return err
	}
	if d.Status != release.StatusCandidate {
		return fmt.Errorf("release %s is a %s, not a candidate", e.Release, d.Status)
	}
	if d.Source.Revision != e.Revision || d.Source.RepositoryKey != r.RepositoryKey {
		return fmt.Errorf("candidate %s was built from %s %s, not the event's %s", e.Release, d.Source.RepositoryKey, d.Source.Revision, e.Revision)
	}
	if kind == environment.KindStaging {
		return nil
	}
	if r.Acceptance == nil {
		return errors.New("no acceptance store configured")
	}
	if _, err := r.Acceptance.Read(revocationObject(e.Release)); err == nil {
		return fmt.Errorf("the acceptance of %s is revoked", e.Release)
	}
	raw, err := r.Acceptance.Read(acceptanceObject(e.Release))
	if err != nil {
		return fmt.Errorf("candidate %s has no retained staging acceptance: %w", e.Release, err)
	}
	var a StagingAcceptance
	if err := json.Unmarshal(raw, &a); err != nil {
		return fmt.Errorf("acceptance of %s: %w", e.Release, err)
	}
	desc, err := os.ReadFile(filepath.Join(r.Dir, e.Release+".yaml"))
	if err != nil {
		return err
	}
	if a.Schema != AcceptanceSchema || a.ReleaseID != e.Release || a.Result != "passed" || a.Descriptor != sha256Hex(desc) ||
		a.Staging != "stg-"+e.Revision[:12] {
		return fmt.Errorf("acceptance of %s does not pass this exact descriptor in its staging environment", e.Release)
	}
	if current != nil && current.Release != "" {
		if cur, err := r.Descriptor(current.Release); err == nil {
			have, _ := strconv.Atoi(cur.Versions.Schema)
			want, _ := strconv.Atoi(d.Versions.Schema)
			if want < have {
				return fmt.Errorf("candidate %s has schema %d, below main's %d: no downgrade", e.Release, want, have)
			}
		}
	}
	return nil
}
