package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Host port allocation (RDV2-WS-P06): every local runtime gets its own
// loopback Grafana and Fluent Forward ports, so two full stacks never
// collide and each Docker fluentd log driver reaches only its own
// environment's collector. The canonical entry 127.0.0.1:8443 is published
// only by the access selector.
const (
	FluentBase  = 24224
	GrafanaBase = 3300
	PortSlots   = 32
)

// Ports is one environment's allocation.
type Ports struct {
	Fluent  int       `json:"fluent"`
	Grafana int       `json:"grafana"`
	Since   time.Time `json:"since"`
}

// Access is the selected public entry target.
type Access struct {
	Target   string    `json:"target"`
	Selected time.Time `json:"selected"`
}

// Alloc is the persisted allocation table (alloc.json, under alloc.lock).
type Alloc struct {
	Ports  map[string]Ports `json:"ports"`
	Access *Access          `json:"access,omitempty"`
}

func (l *Ledger) allocPath() string { return filepath.Join(l.Dir, "alloc.json") }

// LoadAlloc reads the allocation table (empty when absent).
func (l *Ledger) LoadAlloc() (*Alloc, error) {
	a := &Alloc{Ports: map[string]Ports{}}
	b, err := os.ReadFile(l.allocPath())
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, a); err != nil {
		return nil, fmt.Errorf("alloc.json: %w", err)
	}
	if a.Ports == nil {
		a.Ports = map[string]Ports{}
	}
	return a, nil
}

// SaveAlloc writes the table atomically.
func (l *Ledger) SaveAlloc(a *Alloc) error {
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(l.allocPath(), append(b, '\n'), 0o600)
}

// Allocate returns the existing allocation of id or the lowest free slot.
// free reports whether a host port is unused by anything this table does
// not know (another checkout or process); the caller holds alloc.lock.
func (a *Alloc) Allocate(id string, now time.Time, free func(int) bool) (Ports, error) {
	if p, ok := a.Ports[id]; ok {
		return p, nil
	}
	used := map[int]bool{}
	for _, p := range a.Ports {
		used[p.Fluent], used[p.Grafana] = true, true
	}
	for i := 0; i < PortSlots; i++ {
		p := Ports{Fluent: FluentBase + i, Grafana: GrafanaBase + i, Since: now}
		if used[p.Fluent] || used[p.Grafana] || !free(p.Fluent) || !free(p.Grafana) {
			continue
		}
		a.Ports[id] = p
		return p, nil
	}
	return Ports{}, errors.New("no free local port slot")
}

// Owners lists ids with an allocation (sorted), for status output.
func (a *Alloc) Owners() []string {
	var ids []string
	for id := range a.Ports {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
