package lifecycle

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// StateSchema is the persisted per-environment record format.
const StateSchema = "rdv2.lifecycle-state/v1"

// OpKind is a persisted operation.
type OpKind string

// Operations.
const (
	OpCreate   OpKind = "create"
	OpUpdate   OpKind = "update"
	OpTeardown OpKind = "teardown"
)

// Operation is accepted intent persisted before any effect. Steps lists the
// completed steps so a restarted engine resumes from observed progress.
type Operation struct {
	Kind        OpKind    `json:"kind"`
	EventID     string    `json:"eventId"`
	Reason      string    `json:"reason"`
	Incarnation int       `json:"incarnation"`
	Generation  int       `json:"generation"`
	Realization string    `json:"realization,omitempty"`
	Revision    string    `json:"revision,omitempty"`
	Release     string    `json:"release,omitempty"`
	AcceptedAt  time.Time `json:"acceptedAt"`
	Steps       []string  `json:"steps"`
	LastError   string    `json:"lastError,omitempty"`
}

// Done reports whether a step was completed.
func (o *Operation) Done(step string) bool {
	for _, s := range o.Steps {
		if s == step {
			return true
		}
	}
	return false
}

// Resource is one owned Docker resource. Created is the engine's own
// creation timestamp (volumes) or ID (networks/containers), recorded at
// inventory and compared again at the destructive boundary.
type Resource struct {
	Type    string `json:"type"` // container | network | volume | path
	Name    string `json:"name"`
	ID      string `json:"id,omitempty"`
	Created string `json:"created,omitempty"`
}

// Retained is the evidence kept outside every deletion root.
type Retained struct {
	Dir      string            `json:"dir"`
	Files    map[string]string `json:"files"` // name -> sha256
	Records  map[string]int    `json:"records"`
	Verified time.Time         `json:"verified"`
}

// Record is one accepted or rejected event in the environment's history.
type Record struct {
	EventID     string    `json:"eventId"`
	Type        EventType `json:"type"`
	Action      Action    `json:"action"`
	Reason      string    `json:"reason"`
	Incarnation int       `json:"incarnation"`
	Generation  int       `json:"generation"`
	At          time.Time `json:"at"`
}

// Tombstone closes one incarnation.
type Tombstone struct {
	Incarnation int       `json:"incarnation"`
	Generation  int       `json:"generation"`
	Reason      string    `json:"reason"`
	DeletedAt   time.Time `json:"deletedAt"`
	Retained    *Retained `json:"retained"`
	Removed     int       `json:"removedResources"`
}

// FailedRollout is one update whose workloads never became ready
// (RDV2-WS-P08 T08.6): the generation, its release and the controller's
// diagnostics, and the generation whose desired state reverted it. A
// release that failed its rollout is never applied to the environment
// again; a new commit is a new release.
type FailedRollout struct {
	Incarnation int       `json:"incarnation"`
	Generation  int       `json:"generation"`
	EventID     string    `json:"eventId"`
	Revision    string    `json:"revision"`
	Release     string    `json:"release"`
	Realization string    `json:"realization,omitempty"`
	Diagnostics string    `json:"diagnostics"`
	At          time.Time `json:"at"`
	RevertedBy  int       `json:"revertedByGeneration,omitempty"`
}

// State is the durable ledger record of one environment. It is the only
// authority for ownership: names, prefixes and labels are checks, never
// grants.
type State struct {
	Schema         string           `json:"schema"`
	ID             string           `json:"id"`
	Kind           environment.Kind `json:"kind"`
	RepositoryKey  string           `json:"repositoryKey"`
	Ref            string           `json:"ref"`
	Workspace      string           `json:"workspace"`
	ComposeProject string           `json:"composeProject"`
	Incarnation    int              `json:"incarnation"`
	OwnerToken     string           `json:"ownerToken"` // random per incarnation; container label
	Generation     int              `json:"generation"`
	Phase          Phase            `json:"phase"`
	Revision       string           `json:"revision,omitempty"`
	Release        string           `json:"release,omitempty"`
	Realization    string           `json:"realization,omitempty"`
	TTL            string           `json:"ttl,omitempty"`
	Grace          string           `json:"grace,omitempty"`
	LastUpdate     *time.Time       `json:"lastUpdate,omitempty"`
	ExpiresAt      *time.Time       `json:"expiresAt,omitempty"`
	GraceUntil     *time.Time       `json:"graceUntil,omitempty"`
	Operation      *Operation       `json:"operation,omitempty"`
	Resources      []Resource       `json:"resources,omitempty"`
	Residual       []Resource       `json:"residual,omitempty"`
	Retained       *Retained        `json:"retained,omitempty"`
	History        []Record         `json:"history"`
	Tombstones     []Tombstone      `json:"tombstones,omitempty"`
	FailedRollouts []FailedRollout  `json:"failedRollouts,omitempty"`
}

// FailedRelease returns the recorded failed rollout of release, if any.
func (s *State) FailedRelease(release string) *FailedRollout {
	for i := range s.FailedRollouts {
		if s.FailedRollouts[i].Release == release {
			return &s.FailedRollouts[i]
		}
	}
	return nil
}

// Accepted reports whether an event ID was ever accepted (any incarnation).
func (s *State) Accepted(id string) bool {
	for _, r := range s.History {
		if r.EventID == id && r.Action != ActReject {
			return true
		}
	}
	return false
}

// Ledger is the process-safe file ledger. Dir must lie outside every
// environment deletion root. All mutations of one ledger run under
// Dir/ledger.lock; port and access allocation use Dir/alloc.lock so a
// lifecycle operation can call the command layer, which allocates.
type Ledger struct {
	Dir       string
	Workspace string
}

// OpenLedger creates (0700) or opens a ledger and its stable workspace identity.
func OpenLedger(dir string) (*Ledger, error) {
	if err := os.MkdirAll(filepath.Join(dir, "envs"), 0o700); err != nil {
		return nil, err
	}
	idFile := filepath.Join(dir, "workspace-id")
	b, err := os.ReadFile(idFile) //nolint:gosec // ledger-owned path
	if errors.Is(err, os.ErrNotExist) {
		if err := writeAtomic(idFile, []byte(randomHex(16)+"\n"), 0o600); err != nil {
			return nil, err
		}
		b, err = os.ReadFile(idFile) //nolint:gosec // ledger-owned path
	}
	if err != nil {
		return nil, err
	}
	ws := strings.TrimSpace(string(b))
	if len(ws) != 32 {
		return nil, fmt.Errorf("ledger %s: invalid workspace id", dir)
	}
	return &Ledger{Dir: dir, Workspace: ws}, nil
}

// ErrBusy reports that another writer holds the lock beyond the wait.
var ErrBusy = errors.New("lifecycle ledger is locked by another operation")

// Lock takes an exclusive advisory lock (released by the kernel if the
// process dies, so a crash never leaves a stale lock).
func (l *Ledger) Lock(name string, wait time.Duration) (func(), error) {
	f, err := os.OpenFile(filepath.Join(l.Dir, name), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // ledger-owned path
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) //nolint:gosec // fd fits int
		if err == nil {
			return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil //nolint:gosec // fd fits int
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, ErrBusy
			}
			return nil, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (l *Ledger) statePath(id string) string { return filepath.Join(l.Dir, "envs", id+".json") }

// Load returns the state of id, or nil when the ledger never saw it.
func (l *Ledger) Load(id string) (*State, error) {
	if !environmentID(id) {
		return nil, fmt.Errorf("invalid environment id %q", id)
	}
	b, err := os.ReadFile(l.statePath(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil //nolint:nilnil // absent is a valid answer
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("ledger state %s: %w", id, err)
	}
	if s.Schema != StateSchema || s.ID != id {
		return nil, fmt.Errorf("ledger state %s: unexpected schema or id", id)
	}
	return &s, nil
}

// Save writes the state atomically and durably (temp file, fsync, rename,
// directory fsync).
func (l *Ledger) Save(s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(l.statePath(s.ID), append(b, '\n'), 0o600)
}

// List returns every state, sorted by id.
func (l *Ledger) List() ([]*State, error) {
	names, err := filepath.Glob(filepath.Join(l.Dir, "envs", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []*State
	for _, n := range names {
		s, err := l.Load(strings.TrimSuffix(filepath.Base(n), ".json"))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// Journal appends one line to the append-only event journal.
func (l *Ledger) Journal(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(l.Dir, "journal.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // ledger-owned path
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tmp-"+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(dir) //nolint:gosec // ledger-owned directory
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func environmentID(id string) bool {
	if len(id) < 3 || len(id) > 63 || id[0] < 'a' || id[0] > 'z' || id[len(id)-1] == '-' {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
