package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Maintenance is the durable, environment-scoped record of a coordinated
// backup (RDV2-WS-P06 §7.2). While it exists, lifecycle updates, teardown
// and expiry of the environment are refused, and the next backup must first
// restore the recorded prior service state. A lock timeout never clears it.
type Maintenance struct {
	Schema    string            `json:"schema"`
	ID        string            `json:"environmentId"`
	BackupID  string            `json:"backupId"`
	Phase     string            `json:"phase"` // begun | quiesced | dumped | recovered
	Prior     map[string]string `json:"priorServiceStates"`
	StartedAt time.Time         `json:"startedAt"`
	Updated   time.Time         `json:"updatedAt"`
	Notes     []string          `json:"notes"`
}

func (l *Ledger) maintPath(id string) string { return filepath.Join(l.Dir, "maintenance", id+".json") }

// LoadMaintenance returns the active record of id, or nil.
func (l *Ledger) LoadMaintenance(id string) (*Maintenance, error) {
	if !environmentID(id) {
		return nil, fmt.Errorf("invalid environment id %q", id)
	}
	b, err := os.ReadFile(l.maintPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil //nolint:nilnil // absent is a valid answer
	}
	if err != nil {
		return nil, err
	}
	var m Maintenance
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// SaveMaintenance writes the record atomically.
func (l *Ledger) SaveMaintenance(m *Maintenance) error {
	if err := os.MkdirAll(filepath.Join(l.Dir, "maintenance", "history"), 0o700); err != nil {
		return err
	}
	m.Schema, m.Updated = "rdv2.maintenance/v1", time.Now().UTC()
	b, _ := json.MarshalIndent(m, "", "  ")
	return writeAtomic(l.maintPath(m.ID), append(b, '\n'), 0o600)
}

// EndMaintenance moves the record to history after recovery.
func (l *Ledger) EndMaintenance(m *Maintenance) error {
	m.Phase = "recovered"
	if err := l.SaveMaintenance(m); err != nil {
		return err
	}
	return os.Rename(l.maintPath(m.ID), filepath.Join(l.Dir, "maintenance", "history", m.ID+"-"+m.BackupID+".json"))
}

func (en *Engine) inMaintenance(id string) error {
	m, err := en.Ledger.LoadMaintenance(id)
	if err != nil {
		return err
	}
	if m != nil {
		return fmt.Errorf("%w: %s is under maintenance (backup %s, phase %s); run make backup ENV=%s to recover it first", ErrRejected, id, m.BackupID, m.Phase, id)
	}
	return nil
}
