package lifecycle

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

// A cloud page environment created by the operator is adopted once, then
// disposed through the guarded teardown: fence, drain, stop, validated
// export before any removal, owned-only removal, admission release and a
// tombstone. Duplicate, stale and late events change nothing; main, local,
// mismatched ids and an empty inventory are refused before any change.
func TestAdoptedCloudEnvironmentLifecycle(t *testing.T) {
	const rev = "0c3d0d95ccb033d6496fe547943bcf4d7b9e6cf9"
	id := "stg-" + rev[:12]
	f := &fake{}
	c := &clock{t: time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)}
	en := newEngine(t, f, c)

	refused := []struct {
		name                   string
		id                     string
		kind                   environment.Kind
		ref, revision, release string
	}{
		{"main", "main", environment.KindMain, MainRef, rev, "page-" + rev[:12]},
		{"local", "local-dev", environment.KindLocal, MainRef, rev, "page-" + rev[:12]},
		{"wrong staging id", "stg-000000000000", environment.KindStaging, MainRef, rev, "page-" + rev[:12]},
		{"staging from a branch", id, environment.KindStaging, refA, rev, "page-" + rev[:12]},
		{"foreign preview id", "pv-other-0123456789", environment.KindPreview, refA, rev, "page-" + rev[:12]},
		{"release of another revision", id, environment.KindStaging, MainRef, rev, "page-000000000000"},
		{"local release", id, environment.KindStaging, MainRef, rev, "local-" + rev[:12]},
	}
	for _, r := range refused {
		if err := en.Adopt(r.id, r.kind, r.ref, r.revision, r.release); !errors.Is(err, ErrRejected) {
			t.Errorf("%s: adopt returned %v, want a rejection", r.name, err)
		}
	}
	if err := en.Adopt(id, environment.KindStaging, MainRef, rev, "page-"+rev[:12]); err == nil || !strings.Contains(err.Error(), "no resources") {
		t.Fatalf("adopt with nothing observed: %v", err)
	}
	f.admitErr = errors.New("no staging slot")
	f.present = []Resource{{Type: "argocd-application", Name: "argocd/wslab-" + id, ID: "u1"}, {Type: "namespace", Name: "wslab-" + id, ID: "u2"}}
	if err := en.Adopt(id, environment.KindStaging, MainRef, rev, "page-"+rev[:12]); !errors.Is(err, ErrAdmission) {
		t.Fatalf("adopt without a slot: %v", err)
	}
	f.admitErr = nil
	if err := en.Adopt(id, environment.KindStaging, MainRef, rev, "page-"+rev[:12]); err != nil {
		t.Fatal(err)
	}
	if err := en.Adopt(id, environment.KindStaging, MainRef, rev, "page-"+rev[:12]); !errors.Is(err, ErrRejected) {
		t.Fatalf("second adopt: %v", err)
	}
	st, _ := en.Ledger.Load(id)
	if st.Incarnation != 1 || st.Phase != PhaseActive || len(st.Resources) != 2 || st.ExpiresAt == nil {
		t.Fatalf("adopted state: %+v", st)
	}

	dispose := &Event{Schema: EventSchema, ID: "ev-dispose-1", Type: Dispose, RepositoryKey: repoKey, Ref: MainRef, Revision: rev, OccurredAt: c.t}
	stale := *dispose
	stale.ID, stale.Incarnation = "ev-dispose-stale", 7
	if d, _ := en.Apply(&stale); d.Action != ActReject {
		t.Fatalf("stale incarnation: %+v", d)
	}
	f.failExport = true
	if _, err := en.Apply(dispose); err == nil {
		t.Fatal("teardown removed resources although the export failed")
	}
	if len(f.present) != 2 {
		t.Fatalf("resources removed before a validated export: %v", f.present)
	}
	f.failExport = false
	if err := en.Resume(id); err != nil {
		t.Fatal(err)
	}
	st, _ = en.Ledger.Load(id)
	if st.Phase != PhaseDeleted || len(st.Tombstones) != 1 || len(f.present) != 0 {
		t.Fatalf("after teardown: phase %s, tombstones %d, present %v", st.Phase, len(st.Tombstones), f.present)
	}
	want := []string{"fence " + id, "drain " + id, "stop " + id, "export " + id, "export " + id,
		"remove argocd/wslab-" + id, "remove wslab-" + id, "release " + id}
	if got := strings.Join(f.calls, "|"); got != strings.Join(want, "|") {
		t.Errorf("teardown calls\n got %s\nwant %s", got, strings.Join(want, "|"))
	}
	if d, _ := en.Apply(dispose); d.Action != ActNone {
		t.Errorf("duplicate dispose: %+v", d)
	}
	late := *dispose
	late.ID = "ev-dispose-late"
	if d, _ := en.Apply(&late); d.Action != ActNone {
		t.Errorf("late dispose after the tombstone: %+v", d)
	}
	if err := en.Teardown("main", "probe"); !errors.Is(err, ErrRejected) {
		t.Errorf("operator teardown of main: %v", err)
	}
}
