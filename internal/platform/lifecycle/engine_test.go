package lifecycle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

const (
	repoKey = "github:1485075807"
	refA    = "refs/heads/feat/rdv2-ws-p06-a"
	revA1   = "1111111111111111111111111111111111111111"
	revA2   = "2222222222222222222222222222222222222222"
	revA3   = "3333333333333333333333333333333333333333"
	relA1   = "local-aaaaaaaaaaa1"
	relA2   = "local-aaaaaaaaaaa2"
	relA3   = "local-aaaaaaaaaaa3"
)

// fake records effect calls; a fake resource set models the runtime.
type fake struct {
	calls      []string
	present    []Resource
	failExport bool
	stuck      map[string]bool // resources Remove cannot delete
	admitErr   error
	admitted   []int // incarnations reserved by Admit
	// materializeErr fails Materialize after its resources exist (a
	// release that never becomes healthy).
	materializeErr error
	// stalled is a release whose rollout fails terminally (a Deployment
	// past its progress deadline); stalledAlways fails every release.
	stalled       string
	stalledAlways bool
}

// Admit models the cloud reservation rule (internal/platform/cloud
// admission.go): only an incarnation of 1 or more can be reserved.
func (f *fake) Admit(st *State) error {
	if f.admitErr != nil {
		return f.admitErr
	}
	if st.Incarnation < 1 {
		return fmt.Errorf("a reservation needs an incarnation of 1 or more, got %d", st.Incarnation)
	}
	f.admitted = append(f.admitted, st.Incarnation)
	return nil
}
func (f *fake) Materialize(st *State, r *Realization, k OpKind) error {
	f.calls = append(f.calls, fmt.Sprintf("materialize %s %s %s %s", st.ID, r.Name, k, r.Release))
	if f.stalledAlways || r.Release == f.stalled && f.stalled != "" {
		return fmt.Errorf("%w: deployment rdv2-api: ProgressDeadlineExceeded", ErrRolloutFailed)
	}
	if len(f.present) == 0 {
		f.present = []Resource{{Type: "volume", Name: st.ComposeProject + "_pgdata", Created: "t1"},
			{Type: "network", Name: st.ComposeProject + "_default", ID: "n1"}, {Type: "container", Name: st.ComposeProject + "-api-1", ID: "c1"}}
	}
	return f.materializeErr
}
func (f *fake) Inventory(*State) ([]Resource, error) {
	return append([]Resource(nil), f.present...), nil
}
func (f *fake) Fence(st *State) error { f.calls = append(f.calls, "fence "+st.ID); return nil }
func (f *fake) DetachAccess(st *State) error {
	f.calls = append(f.calls, "detach "+st.ID)
	return nil
}
func (f *fake) Drain(st *State, _ time.Time) (string, error) {
	f.calls = append(f.calls, "drain "+st.ID)
	return "0 waiting", nil
}
func (f *fake) StopWriters(st *State) error { f.calls = append(f.calls, "stop "+st.ID); return nil }
func (f *fake) Export(st *State, dest string) (*Retained, error) {
	f.calls = append(f.calls, "export "+st.ID)
	if f.failExport {
		return nil, errors.New("export acquisition failed")
	}
	return &Retained{Dir: dest, Files: map[string]string{"executions.json": "x"}, Records: map[string]int{"executions": 1}}, nil
}
func (f *fake) Remove(st *State, owned []Resource) ([]Resource, error) {
	var left []Resource
	for _, r := range owned {
		if f.stuck[r.Name] {
			left = append(left, r)
			continue
		}
		f.calls = append(f.calls, "remove "+r.Name)
		for i, p := range f.present {
			if p == r {
				f.present = append(f.present[:i], f.present[i+1:]...)
				break
			}
		}
	}
	return left, nil
}
func (f *fake) Release(st *State) error { f.calls = append(f.calls, "release "+st.ID); return nil }

type clock struct{ t time.Time }

// ownerWritable restores owner write permission on dir's directories before
// t.TempDir removes it: realization directories are read-only (0500), and a
// test that does not run as root could not remove them otherwise. Cleanups run
// last-in first-out, so this runs before the TempDir removal registered earlier.
func ownerWritable(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(p, 0o700) //nolint:gosec // owner-only test directory
			}
			return nil
		})
	})
}

func (c *clock) now() time.Time { return c.t }

func newEngine(t *testing.T, f *fake, c *clock) *Engine {
	t.Helper()
	dir := t.TempDir()
	ownerWritable(t, dir)
	l, err := OpenLedger(filepath.Join(dir, "lifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	builds := filepath.Join(dir, "builds")
	if err := os.MkdirAll(builds, 0o700); err != nil {
		t.Fatal(err)
	}
	for rel, rev := range map[string]string{relA1: revA1, relA2: revA2, relA3: revA3} {
		img := "sha256:" + strings.Repeat("e", 64)
		b := &Build{ReleaseID: rel, SourceRevision: rev, SourceRef: refA, SourceState: "clean", ContentDigest: "sha256:x", FileCount: "1",
			APIImage: img, WebImage: img, EntryImage: img, WorkerImage: img, BuiltAt: "2026-12-08T00:00:00Z"}
		if err := os.WriteFile(filepath.Join(builds, rel+".env"), []byte(b.Env()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &Engine{Ledger: l, Effects: f, Now: c.now, RepositoryKey: repoKey, Repository: "github.com/guiofsaints/rdv2-lab",
		BuildDir: builds, ContractVersion: "0.4.0", SchemaVersion: "8", Wait: time.Second, TTL: time.Hour, Grace: time.Minute}
}

func ev(id string, typ EventType, rev, rel string, gen int) *Event {
	return &Event{Schema: EventSchema, ID: "ev-" + id, Type: typ, RepositoryKey: repoKey, Ref: refA, Revision: rev, Release: rel,
		ExpectedGeneration: gen, OccurredAt: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
}

func previewID(t *testing.T) string {
	id, err := environment.PreviewID(repoKey, refA)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func TestCreateDuplicateStaleUpdate(t *testing.T) {
	f, c := &fake{}, &clock{time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)
	id := previewID(t)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err != nil {
		t.Fatal(err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseActive || st.Generation != 1 || st.Incarnation != 1 || st.Realization != "i1-g1" {
		t.Fatalf("after create: %+v", st)
	}
	exp := *st.ExpiresAt
	// Duplicate: no effect and no deadline change, even later.
	c.t = c.t.Add(10 * time.Minute)
	d, err := en.Apply(ev("e1", Open, revA1, relA1, 0))
	if err != nil || d.Action != ActNone {
		t.Fatalf("duplicate: %v %v", d, err)
	}
	if count(f.calls, "materialize") != 1 {
		t.Fatalf("duplicate produced effects: %v", f.calls)
	}
	st, _ = en.Ledger.Load(id)
	if !st.ExpiresAt.Equal(exp) {
		t.Fatal("duplicate renewed the deadline")
	}
	// Same revision under a new event id: still no effect.
	if d, _ := en.Apply(ev("e1b", Push, revA1, relA1, 1)); d.Action != ActNone {
		t.Fatalf("same revision: %v", d)
	}
	// Stale update (based on generation 0) is rejected with a reason.
	if d, err := en.Apply(ev("e2", Push, revA2, relA2, 0)); d.Action != ActReject || !errors.Is(err, ErrRejected) {
		t.Fatalf("stale: %v %v", d, err)
	}
	// Valid update: new generation and realization, deadline moves.
	if _, err := en.Apply(ev("e3", Push, revA2, relA2, 1)); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Generation != 2 || st.Realization != "i1-g2" || st.Release != relA2 || !st.ExpiresAt.After(exp) {
		t.Fatalf("after update: %+v", st)
	}
	// The first realization is still intact and verifiable.
	if _, err := ReadRealization(en.RealizationDir(id, "i1-g1")); err != nil {
		t.Fatal(err)
	}
	if st.Accepted("ev-e2") {
		t.Fatal("rejected event recorded as accepted")
	}
}

func TestUpdateRequiresMatchingBuild(t *testing.T) {
	f, c := &fake{}, &clock{time.Now()}
	en := newEngine(t, f, c)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err != nil {
		t.Fatal(err)
	}
	// Release relA1 was built from revA1, not revA2.
	if d, _ := en.Apply(ev("e2", Push, revA2, relA1, 1)); d.Action != ActReject {
		t.Fatalf("mismatched build accepted: %v", d)
	}
	if d, _ := en.Apply(ev("e3", Push, revA2, "local-ffffffffffff", 1)); d.Action != ActReject {
		t.Fatalf("missing build accepted: %v", d)
	}
}

func TestCloseTombstoneLatePushReopen(t *testing.T) {
	f, c := &fake{}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	if d, err := en.Apply(ev("close1", Close, "", "", 0)); err != nil || d.Action != ActTeardown {
		t.Fatalf("close: %v %v", d, err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseDeleted || len(st.Tombstones) != 1 || st.Tombstones[0].Removed != 3 || len(f.present) != 0 {
		t.Fatalf("after close: %+v present=%v", st, f.present)
	}
	// Duplicate close, merge equivalent and late push: no effect.
	for _, e := range []*Event{ev("close1", Close, "", "", 0), ev("merge1", Merge, "", "", 0)} {
		if d, _ := en.Apply(e); d.Action != ActNone {
			t.Fatalf("%s after delete: %v", e.ID, d)
		}
	}
	if d, _ := en.Apply(ev("late", Push, revA2, relA2, 1)); d.Action != ActReject || !strings.Contains(d.Reason, "tombstoned") {
		t.Fatalf("late push: %v", d)
	}
	if count(f.calls, "materialize") != 1 {
		t.Fatalf("late push resurrected: %v", f.calls)
	}
	// Reopen: fresh incarnation, same stable id, new owner token.
	tok := st.OwnerToken
	if d, err := en.Apply(ev("reopen1", Reopen, revA2, relA2, 0)); err != nil || d.Action != ActCreate {
		t.Fatalf("reopen: %v %v", d, err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Incarnation != 2 || st.Generation != 1 || st.OwnerToken == tok || st.Realization != "i2-g1" || st.Phase != PhaseActive {
		t.Fatalf("after reopen: %+v", st)
	}
	// Admission reserved the incarnation being created each time.
	if fmt.Sprint(f.admitted) != "[1 2]" {
		t.Fatalf("admitted incarnations %v, want [1 2]", f.admitted)
	}
	// An old close bound to incarnation 1 cannot affect incarnation 2; the
	// original close id stays a duplicate.
	old := ev("close-old-i1", Close, "", "", 0)
	old.Incarnation = 1
	if d, _ := en.Apply(old); d.Action != ActReject {
		t.Fatalf("old incarnation close: %v", d)
	}
	if d, _ := en.Apply(ev("close1", Close, "", "", 0)); d.Action != ActNone {
		t.Fatalf("retried close: %v", d)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseActive {
		t.Fatalf("incarnation 2 affected: %s", st.Phase)
	}
}

func TestReopenWaitsForVerifiedTeardown(t *testing.T) {
	f, c := &fake{stuck: map[string]bool{}}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	f.stuck["rdv2-"+id+"_default"] = true // a network still has an endpoint
	if _, err := en.Apply(ev("bd", BranchDelete, "", "", 0)); err == nil {
		t.Fatal("partial teardown reported success")
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseBlocked || len(st.Residual) != 1 {
		t.Fatalf("partial: %+v", st)
	}
	if d, _ := en.Apply(ev("re", Reopen, revA2, relA2, 0)); d.Action != ActReject {
		t.Fatalf("reopen during partial teardown: %v", d)
	}
	removed := count(f.calls, "remove ")
	// The obstacle goes away; the retry removes only the remaining network.
	delete(f.stuck, "rdv2-"+id+"_default")
	if err := en.Resume(id); err != nil {
		t.Fatal(err)
	}
	if count(f.calls, "remove ")-removed != 1 || count(f.calls, "export") != 1 {
		t.Fatalf("retry was not limited to residuals or repeated the export: %v", f.calls)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseDeleted {
		t.Fatalf("after retry: %s", st.Phase)
	}
	if d, err := en.Apply(ev("re2", Reopen, revA2, relA2, 0)); err != nil || d.Action != ActCreate {
		t.Fatalf("reopen after verified teardown: %v %v", d, err)
	}
}

func TestFailedExportBlocksDeletion(t *testing.T) {
	f, c := &fake{failExport: true}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	if _, err := en.Apply(ev("c", Close, "", "", 0)); err == nil {
		t.Fatal("teardown with failed export succeeded")
	}
	if count(f.calls, "remove") != 0 || len(f.present) != 3 {
		t.Fatalf("data deleted after a failed export: %v", f.calls)
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseBlocked || !strings.Contains(st.Operation.LastError, "export") {
		t.Fatalf("state: %+v", st)
	}
	f.failExport = false
	if err := en.Resume(id); err != nil {
		t.Fatal(err)
	}
	if count(f.calls, "fence") != 1 || count(f.calls, "drain") != 1 {
		t.Fatalf("completed steps were repeated: %v", f.calls)
	}
}

func TestExpiryPersistsAndRespectsGeneration(t *testing.T) {
	f, c := &fake{}, &clock{time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	// Just before the deadline: nothing. A new engine (runner restart) on the
	// same ledger sees the persisted deadline.
	c.t = c.t.Add(59 * time.Minute)
	if err := en.ExpireOnce(); err != nil {
		t.Fatal(err)
	}
	// An update at 59m moves the deadline: the generation-1 deadline is gone.
	if _, err := en.Apply(ev("e2", Push, revA2, relA2, 1)); err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(2 * time.Minute) // past the old deadline, before the new one
	restarted := &Engine{Ledger: en.Ledger, Effects: f, Now: c.now, RepositoryKey: repoKey, BuildDir: en.BuildDir, Wait: time.Second}
	if err := restarted.ExpireOnce(); err != nil {
		t.Fatal(err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseActive {
		t.Fatal("old expiry deleted an updated generation")
	}
	c.t = c.t.Add(time.Hour)
	if err := restarted.ExpireOnce(); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseDeleted || !strings.HasPrefix(st.Tombstones[0].Reason, "expired") {
		t.Fatalf("expiry did not complete: %+v", st)
	}
	if err := restarted.ExpireOnce(); err != nil || count(f.calls, "fence") != 1 {
		t.Fatalf("repeated expiry: %v %v", err, f.calls)
	}
}

func TestProtectionAndOwnership(t *testing.T) {
	f, c := &fake{}, &clock{time.Now()}
	en := newEngine(t, f, c)
	for _, id := range []string{"main", "local-dev", "pv-unknown-0000000000"} {
		if err := en.Teardown(id, "test"); !errors.Is(err, ErrRejected) {
			t.Fatalf("teardown %s: %v", id, err)
		}
	}
	// Main close events are rejected before any state exists.
	m := &Event{Schema: EventSchema, ID: "m1", Type: Close, RepositoryKey: repoKey, Ref: MainRef, OccurredAt: time.Now()}
	if err := m.Validate(); err == nil {
		t.Fatal("close of main validated")
	}
	// A fixture ledger refuses the real repository key and vice versa.
	en.RepositoryKey = "github:0"
	if _, err := en.Apply(ev("x", Open, revA1, relA1, 0)); !errors.Is(err, ErrRejected) {
		t.Fatalf("foreign repository key: %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("effects before refusal: %v", f.calls)
	}
}

func TestOwnedNeedsExactIdentity(t *testing.T) {
	rec := []Resource{{Type: "volume", Name: "rdv2-x_pgdata", Created: "t1"}}
	owned, unknown := Owned(rec, []Resource{{Type: "volume", Name: "rdv2-x_pgdata", Created: "t2"}, {Type: "volume", Name: "rdv2-x_pgdata2", Created: "t1"}})
	if len(owned) != 0 || len(unknown) != 2 {
		t.Fatalf("name match treated as ownership: %v %v", owned, unknown)
	}
}

func TestAdmissionRefusesBeforeAcceptance(t *testing.T) {
	f, c := &fake{admitErr: errors.New("3/3 runtimes running")}, &clock{time.Now()}
	en := newEngine(t, f, c)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); !errors.Is(err, ErrAdmission) {
		t.Fatalf("admission: %v", err)
	}
	if st, _ := en.Ledger.Load(previewID(t)); st != nil {
		t.Fatal("refused event was accepted")
	}
}

func TestStagingBindsOneCandidate(t *testing.T) {
	rev := strings.Repeat("3", 40)
	e := &Event{Schema: EventSchema, ID: "c1", Type: Candidate, RepositoryKey: repoKey, Ref: MainRef, Revision: rev, Release: relA1, OccurredAt: time.Now()}
	st := &State{ID: "stg-" + rev[:12], Kind: environment.KindStaging, RepositoryKey: repoKey, Phase: PhaseActive, Release: relA1, Generation: 1, History: []Record{}}
	e2 := *e
	e2.ID, e2.Release = "c2", relA2
	if d := Decide(st, &e2); d.Action != ActReject {
		t.Fatalf("different artifacts replaced the candidate: %v", d)
	}
	e3 := *e
	e3.ID = "c3"
	if d := Decide(st, &e3); d.Action != ActNone {
		t.Fatalf("same candidate: %v", d)
	}
}

func TestLockExcludesSecondWriter(t *testing.T) {
	l, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := l.Lock("ledger.lock", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Lock("ledger.lock", 300*time.Millisecond); !errors.Is(err, ErrBusy) {
		t.Fatalf("second writer admitted: %v", err)
	}
	unlock()
	u2, err := l.Lock("ledger.lock", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	u2()
}

func TestRealizationIsImmutable(t *testing.T) {
	f, c := &fake{}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	dir := en.RealizationDir(id, "i1-g1")
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // test
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "binding.env"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "binding.env"), []byte("RDV2_RELEASE_ID=local-bbbbbbbbbbbb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRealization(dir); err == nil {
		t.Fatal("modified realization verified")
	}
}

func TestDisposeFixtureOnlyInFixtureScope(t *testing.T) {
	f, c := &fake{}, &clock{time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)
	id := previewID(t)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err != nil {
		t.Fatal(err)
	}
	// The real repository key: refused, nothing removed.
	if err := en.DisposeFixture(id); !errors.Is(err, ErrRejected) || count(f.calls, "remove ") != 0 || count(f.calls, "detach ") != 0 {
		t.Fatalf("real key: %v %v", err, f.calls)
	}
	// A fixture environment (any kind): exact owned removal, tombstone, no export.
	st, _ := en.Ledger.Load(id)
	st.RepositoryKey, st.Kind = FixtureRepositoryKey, environment.KindMain
	if err := en.Ledger.Save(st); err != nil {
		t.Fatal(err)
	}
	en.RepositoryKey = FixtureRepositoryKey
	f.present = append(f.present, Resource{Type: "container", Name: "foreign", ID: "x"})
	if err := en.DisposeFixture(id); err == nil || count(f.calls, "remove ") != 3 {
		t.Fatalf("unknown resource must block: %v %v", err, f.calls)
	}
	f.present = f.present[:len(f.present)-1]
	if err := en.DisposeFixture(id); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	// Each attempt detaches the access selector before its inventory; no fence (nothing is started or rendered).
	if st.Phase != PhaseDeleted || len(st.Tombstones) != 1 || count(f.calls, "export ") != 0 || count(f.calls, "release ") != 1 ||
		count(f.calls, "detach ") != 2 || count(f.calls, "fence ") != 0 {
		t.Fatalf("after disposal: %+v %v", st, f.calls)
	}
}

// TestAbandonFailedCreate: a create whose release never becomes healthy
// stays pending (each resume retries it) and an operator teardown refuses
// it; Abandon tears down exactly what the create made and frees the id.
func TestAbandonFailedCreate(t *testing.T) {
	f, c := &fake{materializeErr: errors.New("application not healthy within 20m")}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err == nil {
		t.Fatal("a failed materialization was reported as success")
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseCreating || st.Operation == nil || len(f.present) != 3 {
		t.Fatalf("after the failed create: %+v present=%v", st, f.present)
	}
	if err := en.Teardown(id, "operator"); err == nil || !strings.Contains(err.Error(), "reconcile it first") {
		t.Fatalf("operator teardown of a pending create: %v", err)
	}
	if err := en.Abandon(id, "release main-x crash-loops"); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseDeleted || st.Operation != nil || len(f.present) != 0 || len(st.Tombstones) != 1 || st.Tombstones[0].Removed != 3 {
		t.Fatalf("after abandon: %+v present=%v", st, f.present)
	}
	if err := en.Abandon(id, "again"); err == nil {
		t.Fatal("abandon without a pending create was accepted")
	}
}

// TestExpiryAbandonsAnUnfinishedCreate: past its deadline, a create that
// still has not completed is abandoned by expiry instead of retried.
func TestExpiryAbandonsAnUnfinishedCreate(t *testing.T) {
	f, c := &fake{materializeErr: errors.New("not healthy")}, &clock{time.Now()}
	en := newEngine(t, f, c)
	id := previewID(t)
	_, _ = en.Apply(ev("e1", Open, revA1, relA1, 0))
	if err := en.ExpireOnce(); err == nil {
		t.Fatal("before the deadline the create is retried and still fails")
	}
	if st, _ := en.Ledger.Load(id); st.Phase != PhaseCreating {
		t.Fatalf("retried create: %+v", st)
	}
	st, _ := en.Ledger.Load(id)
	c.t = st.ExpiresAt.Add(time.Minute)
	if err := en.ExpireOnce(); err != nil {
		t.Fatal(err)
	}
	if st, _ = en.Ledger.Load(id); st.Phase != PhaseDeleted || len(f.present) != 0 {
		t.Fatalf("after expiry: %+v present=%v", st, f.present)
	}
}

// TestFailedRolloutIsRevertedAndNeverReapplied (RDV2-WS-P08 T08.6): an
// update whose rollout fails terminally is recorded as a failed generation,
// the desired state reverts to the last good release in a new generation,
// the failed release is refused afterwards (also under a new event id or
// after a reopen), and a new release updates normally.
func TestFailedRolloutIsRevertedAndNeverReapplied(t *testing.T) {
	f, c := &fake{stalled: relA2}, &clock{time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)
	id := previewID(t)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err != nil {
		t.Fatal(err)
	}
	d, err := en.Apply(ev("e2", Push, revA2, relA2, 1))
	if d.Action != ActUpdate || !errors.Is(err, ErrRolloutFailed) || !strings.Contains(err.Error(), "reverted to "+relA1+" in generation 3") {
		t.Fatalf("failed rollout: %v %v", d, err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Phase != PhaseActive || st.Operation != nil || st.Release != relA1 || st.Revision != revA1 || st.Generation != 3 || st.Realization != "i1-g3" {
		t.Fatalf("after the revert: %+v", st)
	}
	if len(st.FailedRollouts) != 1 {
		t.Fatalf("failed rollouts: %+v", st.FailedRollouts)
	}
	fr := st.FailedRollouts[0]
	if fr.Release != relA2 || fr.Generation != 2 || fr.RevertedBy != 3 || fr.EventID != "ev-e2" || fr.Realization != "i1-g2" ||
		!strings.Contains(fr.Diagnostics, "ProgressDeadlineExceeded") {
		t.Fatalf("failed rollout record: %+v", fr)
	}
	if got := f.calls[len(f.calls)-2:]; got[0] != "materialize "+id+" i1-g2 update "+relA2 || got[1] != "materialize "+id+" i1-g3 update "+relA1 {
		t.Fatalf("revert did not re-materialize the good release: %v", f.calls)
	}
	last := st.History[len(st.History)-1]
	if last.Type != "rollout_revert" || last.Action != ActUpdate || last.Generation != 3 {
		t.Fatalf("revert not in the history: %+v", last)
	}
	// The failed release is never applied again, whatever the event id.
	for _, e := range []*Event{ev("e3", Push, revA2, relA2, 3), ev("e2b", Push, revA2, relA2, 3)} {
		if d, err := en.Apply(e); d.Action != ActReject || !errors.Is(err, ErrRejected) || !strings.Contains(d.Reason, "failed its rollout") {
			t.Fatalf("failed release re-applied: %v %v", d, err)
		}
	}
	n := count(f.calls, "materialize")
	// A new release (the fix) updates normally.
	if _, err := en.Apply(ev("e4", Push, revA3, relA3, 3)); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Release != relA3 || st.Generation != 4 || count(f.calls, "materialize") != n+1 {
		t.Fatalf("fix after the failed rollout: %+v %v", st, f.calls)
	}
	// After close and reopen the failed release is still refused.
	if _, err := en.Apply(ev("close", Close, "", "", 0)); err != nil {
		t.Fatal(err)
	}
	if d, _ := en.Apply(ev("reopen", Reopen, revA2, relA2, 0)); d.Action != ActReject || !strings.Contains(d.Reason, "failed its rollout") {
		t.Fatalf("reopen with the failed release: %v", d)
	}
}

// TestFailedRevertStaysPendingAndTeardownSupersedesIt: when the last good
// release does not become ready either, the revert stays a pending update
// (never a second revert); a later update is deferred, but a close tears the
// environment down instead of waiting for the stuck rollout.
func TestFailedRevertStaysPendingAndTeardownSupersedesIt(t *testing.T) {
	f, c := &fake{}, &clock{time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)
	id := previewID(t)
	if _, err := en.Apply(ev("e1", Open, revA1, relA1, 0)); err != nil {
		t.Fatal(err)
	}
	f.stalledAlways = true
	if _, err := en.Apply(ev("e2", Push, revA2, relA2, 1)); err == nil || !strings.Contains(err.Error(), "revert after the failed rollout") {
		t.Fatalf("failed revert: %v", err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Operation == nil || st.Operation.Kind != OpUpdate || st.Operation.Release != relA1 || len(st.FailedRollouts) != 1 {
		t.Fatalf("pending revert: %+v", st)
	}
	if d, err := en.Apply(ev("e3", Push, revA3, relA3, 3)); d.Action != ActReject || !strings.Contains(d.Reason, "deferred") || err == nil {
		t.Fatalf("update during a stuck revert: %v %v", d, err)
	}
	if st, _ := en.Ledger.Load(id); len(st.FailedRollouts) != 1 {
		t.Fatalf("a resumed revert was reverted again: %+v", st.FailedRollouts)
	}
	d, err := en.Apply(ev("close", Close, "", "", 0))
	if err != nil || d.Action != ActTeardown {
		t.Fatalf("close of a stuck environment: %v %v", d, err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseDeleted || len(f.present) != 0 {
		t.Fatalf("after close: %+v present=%v", st, f.present)
	}
	superseded := false
	for _, r := range st.History {
		superseded = superseded || r.Type == "update_superseded" && strings.Contains(r.Reason, "superseded by close ev-close")
	}
	if !superseded {
		t.Fatalf("superseded update not recorded: %+v", st.History)
	}
}
