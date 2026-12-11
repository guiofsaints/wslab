package migrations

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"testing"
)

// TestAppliedMigrationsAreImmutable pins the content of every migration
// that a retained database may already have applied. Goose records only
// the version, so an edit would silently diverge fresh and retained
// schemas; changes go into a new migration instead (WSLAB-P05 keeps
// 00003 and 00004 byte-identical to their integrated form).
func TestAppliedMigrationsAreImmutable(t *testing.T) {
	pinned := map[string]string{
		"00001_foundation_ownership.sql":    "798157a274f121dfb6d9e133cc35a34a5463a1defda82b57e92de7eb4e1a78b6",
		"00002_tenancy_and_contacts.sql":    "f462c328730236c0b3b348d7df409b05dd65c11ba5e946bf035af7784c533b2a",
		"00003_durable_followups.sql":       "0300b8ce4439f2348fff8ef0341b27e2751871c01692d2dfe2b846a9a8696c90",
		"00004_decision_binding_repair.sql": "cdca2c62fec8f737817d5b970c902370eec3d186a5f9da9867c94a0f684e9903",
		// Integrated with WSLAB-P05 (main 2428e3a); WSLAB-P05-CORRECTIONS adds 00006.
		"00005_bounded_maestro_accounting.sql": "7bdbfa373c5b7f0a9202c259ba815ad2c12e1e124f171d15a196f9bc2aa58e7d",
		// Applied to a task-owned environment during WSLAB-P05-CORRECTIONS; review fixes went into 00007.
		"00006_dispatch_identity_and_permit_evidence.sql": "743d24e2fb958aeb61f4ec0fec60476d5d1b064fb096d5327791a165c631fdfd",
		// Applied to task-owned environments; the owner review of PR #10 adds 00008.
		"00007_dispatch_identity_guards.sql": "bf622b3093432c502899423b04a22cbad22378aeaeeda5e65e9b6aff8181f3a5",
	}
	for name, want := range pinned {
		b, err := fs.ReadFile(FS, name)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s changed after integration: sha256 %s, pinned %s", name, got, want)
		}
	}
}
