package cloud

import (
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func repoProfile(t *testing.T) CapacityProfile {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	p, err := LoadCapacityProfile(filepath.Join(filepath.Dir(file), "..", "..", "..", "config", "cloud", "gcp-study-capacity.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCommittedProfileFitsEveryScenario(t *testing.T) {
	res, err := repoProfile(t).Evaluate()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		t.Logf("%-20s cpu %5dm (%.1f%%) mem %5dMi (%.1f%%) memLimit %.1f%% pvc %dGiB containers %d",
			r.Name, r.CPU, r.CPUPct, r.Memory, r.MemPct, r.MemLimitPct, r.PVC, r.Pods)
		if len(r.Violations) > 0 {
			t.Errorf("%s: %v", r.Name, r.Violations)
		}
	}
}

func TestOvercapacityIsRefused(t *testing.T) {
	p := repoProfile(t)
	p.Scenarios["overflow"] = []string{"gke-system", "platform", "main", "ephemeral", "ephemeral", "ephemeral", "ephemeral", "ephemeral", "ephemeral", "ephemeral", "ephemeral"}
	res, err := p.Evaluate()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Name == "overflow" && len(r.Violations) == 0 {
			t.Fatal("eight ephemeral environments fit: headroom policy not enforced")
		}
	}
	p.Node.Allocatable.Memory = 0
	p.Scenarios = map[string][]string{"x": {"main"}}
	if r, _ := p.Evaluate(); len(r) == 1 && len(r[0].Violations) == 0 {
		t.Fatal("zero allocatable memory admitted")
	}
}

var slots = map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}

func TestReserveAndRelease(t *testing.T) {
	now := time.Unix(0, 0)
	var l ReservationLedger
	l, ch, err := Reserve(l, slots, Reservation{EnvID: "main", Kind: "main", Incarnation: 1, Since: now})
	if err != nil || !ch {
		t.Fatal("main reservation", err)
	}
	l, _, err = Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, ch, err := Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: 1}); err != nil || ch {
		t.Fatal("duplicate reservation must be an idempotent no-op", err, ch)
	}
	if _, _, err := Reserve(l, slots, Reservation{EnvID: "pr-b", Kind: "preview", Incarnation: 1}); !errors.Is(err, ErrQueued) {
		t.Fatal("second preview must queue", err)
	}
	if _, _, err := Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: 2}); !errors.Is(err, ErrStale) {
		t.Fatal("reopen before cleanup must be refused", err)
	}
	if _, _, err := Reserve(l, slots, Reservation{EnvID: "main", Kind: "preview", Incarnation: 1}); err == nil {
		t.Fatal("main id as preview accepted")
	}
	if _, err := MarkReleasing(l, "main", 1); !errors.Is(err, ErrMainProtected) {
		t.Fatal("main must not be releasable", err)
	}
	if _, err := Release(l, "pr-a", 1, true); !errors.Is(err, ErrNotReleasable) {
		t.Fatal("release without fencing accepted", err)
	}
	l, err = MarkReleasing(l, "pr-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Release(l, "pr-a", 1, false); !errors.Is(err, ErrNotReleasable) {
		t.Fatal("release before verified cleanup accepted", err)
	}
	if _, _, err := Reserve(l, slots, Reservation{EnvID: "pr-b", Kind: "preview", Incarnation: 1}); !errors.Is(err, ErrQueued) {
		t.Fatal("a releasing slot must still be held", err)
	}
	l, err = Release(l, "pr-a", 1, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Reserve(l, slots, Reservation{EnvID: "pr-b", Kind: "preview", Incarnation: 1}); err != nil {
		t.Fatal("slot not freed after verified cleanup", err)
	}
	if len(l.Reservations) != 1 || l.Reservations[0].EnvID != "main" {
		t.Fatalf("main displaced: %+v", l.Reservations)
	}
}

type memStore struct {
	l        ReservationLedger
	gen      int64
	conflict int
}

func (m *memStore) Read() (ReservationLedger, int64, error) { return m.l, m.gen, nil }
func (m *memStore) Write(l ReservationLedger, g int64) error {
	if m.conflict > 0 {
		m.conflict--
		m.gen++ // a concurrent writer won
		return ErrConflict
	}
	if g != m.gen {
		return ErrConflict
	}
	m.l, m.gen = l, m.gen+1
	return nil
}

func TestUpdateRetriesConflictsBounded(t *testing.T) {
	s := &memStore{conflict: 2}
	err := Update(s, func(l ReservationLedger) (ReservationLedger, bool, error) {
		return Reserve(l, slots, Reservation{EnvID: "main", Kind: "main", Incarnation: 1})
	})
	if err != nil || len(s.l.Reservations) != 1 {
		t.Fatal("update after conflicts", err)
	}
	s.conflict = 10
	err = Update(s, func(l ReservationLedger) (ReservationLedger, bool, error) {
		return Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: 1})
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatal("unbounded retry or lost conflict", err)
	}
}
