package cloud

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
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
	p := repoProfile(t)
	res, err := p.Evaluate()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range res {
		seen[r.Name] = r.Pods > 0
	}
	for _, n := range []string{"steady-foundation", "steady-full", WorstScenario} {
		if !seen[n] {
			t.Errorf("scenario %s is missing or empty", n)
		}
	}
	if err := p.Fits(); err != nil {
		t.Error(err)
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

// The ledger admits by slot count, so the profile must refuse slots that
// its worst case does not size.
func TestSlotsMatchTheSizedWorstCase(t *testing.T) {
	p := repoProfile(t)
	for name, change := range map[string]func(*CapacityProfile){
		"second preview":     func(p *CapacityProfile) { p.Policy.Slots["preview"] = 2 },
		"second restore":     func(p *CapacityProfile) { p.Policy.Slots["restore"] = 2 },
		"no main":            func(p *CapacityProfile) { p.Policy.Slots["main"] = 0 },
		"unknown slot":       func(p *CapacityProfile) { p.Policy.Slots["extra"] = 1 },
		"missing slot":       func(p *CapacityProfile) { delete(p.Policy.Slots, "staging") },
		"worst case missing": func(p *CapacityProfile) { delete(p.Scenarios, WorstScenario) },
		"worst case smaller": func(p *CapacityProfile) {
			p.Scenarios[WorstScenario] = []string{"gke-system", "platform", "main", "ephemeral"}
		},
	} {
		q := repoProfile(t)
		change(&q)
		if err := q.checkSlots(); err == nil {
			t.Errorf("%s: profile accepted", name)
		}
	}
	if err := p.checkSlots(); err != nil {
		t.Fatal(err)
	}
	p.Node.Allocatable.CPU = 4000
	if err := p.Fits(); err == nil {
		t.Error("a node too small for the worst case fits")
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
	// A replayed or late request for a released incarnation is refused; the
	// next incarnation of the same environment is admitted.
	for _, inc := range []int{1, 0, -1} {
		if _, _, err := Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: inc}); err == nil {
			t.Fatalf("released or invalid incarnation %d admitted again", inc)
		}
	}
	if _, ch, err := Reserve(l, slots, Reservation{EnvID: "pr-a", Kind: "preview", Incarnation: 2}); err != nil || !ch {
		t.Fatal("next incarnation refused", err)
	}
	for _, r := range []Reservation{{Kind: "preview", Incarnation: 1}, {EnvID: "Bad Id", Kind: "preview", Incarnation: 1}, {EnvID: "pr-c", Kind: "preview"}} {
		if _, _, err := Reserve(l, slots, r); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("reservation %+v: %v", r, err)
		}
	}
}

type memStore struct {
	l        ReservationLedger
	gen      int64
	conflict int
}

func (m *memStore) Read() (ReservationLedger, int64, error) {
	if m.gen == 0 {
		return ReservationLedger{}, 0, ErrLedgerAbsent
	}
	return m.l, m.gen, nil
}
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
	s := &memStore{}
	if err := Init(s, slots, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	s.conflict = 2
	err := Update(s, func(l ReservationLedger) (ReservationLedger, bool, error) {
		return Reserve(l, slots, Reservation{EnvID: "pr-0", Kind: "staging", Incarnation: 1})
	})
	if err != nil || len(s.l.Reservations) != 2 {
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

// The quota of a preview or staging namespace is the profile's envelope of
// one ephemeral environment with its rollout surge and migration job, so
// the namespace admits exactly what the admission ledger reserved.
func TestPreviewQuotaIsTheEphemeralEnvelope(t *testing.T) {
	p, err := LoadCapacityProfile(filepath.Join(repoRoot(t), "config", "cloud", "gcp-study-capacity.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cpu, mem, memLimit, pvc := 0, 0, 0, 0
	for _, g := range []string{"ephemeral", "transient-rollout", "transient-migration"} {
		for _, c := range p.Groups[g] {
			cpu, mem, memLimit = cpu+c.CPU, mem+c.Memory, memLimit+c.MemoryLimit
			if c.PVCGiB > 0 {
				pvc++
			}
		}
	}
	docs := loadDocs(t, filepath.Join(repoRoot(t), "platform", "gcp-study", "environment-limits", "limits.yaml"))
	hard := get(docs[0], "spec", "hard")
	want := map[string]string{
		"requests.cpu": fmt.Sprintf("%dm", cpu), "requests.memory": fmt.Sprintf("%dMi", mem),
		"limits.memory": fmt.Sprintf("%dMi", memLimit), "services.loadbalancers": "0", "services.nodeports": "0",
	}
	for k, v := range want {
		if got := asString(get(hard, k)); got != v {
			t.Errorf("preview quota %s = %q, the ephemeral envelope is %q", k, got, v)
		}
	}
	if n, _ := strconv.Atoi(asString(get(hard, "persistentvolumeclaims"))); n < pvc {
		t.Errorf("preview quota allows %d claims, the envelope has %d", n, pvc)
	}
}

// The isolated restore target of ops/gcp/cloud-recovery.sh has its own
// quota: it must be the transient-restore group, and every pod the script
// creates must be a row of that group, or a pod is refused at admission
// (the Temporal CLI pod once was).
func TestRestoreQuotaIsTheRestoreEnvelope(t *testing.T) {
	p := repoProfile(t)
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "ops", "gcp", "cloud-recovery.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	type res struct{ cpu, mem, cpuLimit, memLimit int }
	rows := map[res]bool{}
	cpu, mem, memLimit := 0, 0, 0
	for _, c := range p.Groups["transient-restore"] {
		rows[res{c.CPU, c.Memory, c.CPULimit, c.MemoryLimit}] = true
		cpu, mem, memLimit = cpu+c.CPU, mem+c.Memory, memLimit+c.MemoryLimit
	}
	pods := regexp.MustCompile(`resources: \{requests: \{cpu: (\d+)m, memory: (\d+)Mi\}, limits: \{cpu: (\d+)m, memory: (\d+)Mi\}\}`).FindAllStringSubmatch(script, -1)
	if len(pods) < 3 {
		t.Fatalf("found %d pod resource lines in cloud-recovery.sh, want the servers', Temporal's and the CLI's", len(pods))
	}
	for _, m := range pods {
		var r res
		for i, f := range []*int{&r.cpu, &r.mem, &r.cpuLimit, &r.memLimit} {
			*f, _ = strconv.Atoi(m[i+1])
		}
		if !rows[r] {
			t.Errorf("restore pod resources %s are not a row of the transient-restore group", m[0])
		}
	}
	q := regexp.MustCompile(`hard: \{requests\.cpu: (\d+)m, requests\.memory: (\d+)(Mi|Gi), limits\.memory: (\d+)(Mi|Gi)`).FindStringSubmatch(script)
	if q == nil {
		t.Fatal("no restore quota in cloud-recovery.sh")
	}
	mib := func(n, unit string) int {
		v, _ := strconv.Atoi(n)
		if unit == "Gi" {
			return v * 1024
		}
		return v
	}
	if got, _ := strconv.Atoi(q[1]); got != cpu {
		t.Errorf("restore quota requests.cpu = %dm, the group sums to %dm", got, cpu)
	}
	if got := mib(q[2], q[3]); got != mem {
		t.Errorf("restore quota requests.memory = %dMi, the group sums to %dMi", got, mem)
	}
	if got := mib(q[4], q[5]); got < memLimit {
		t.Errorf("restore quota limits.memory = %dMi, below the group's %dMi", got, memLimit)
	}
}
