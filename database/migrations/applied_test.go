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
// schemas; changes go into a new migration instead (RDV2-WS-P05 keeps
// 00003 and 00004 byte-identical to their integrated form).
func TestAppliedMigrationsAreImmutable(t *testing.T) {
	pinned := map[string]string{
		"00001_foundation_ownership.sql":    "30a83078f3a592822502fa67e3ce0e11ce94963d17a1538c96b1a4eca1bb67f5",
		"00002_tenancy_and_contacts.sql":    "bcdb3d62f3bfb647ce3e136967ed4d73c61106906876c80923e435a49f482097",
		"00003_durable_followups.sql":       "965724751d3b6f14c0ba9a113fcf8a87f439271e05056dc67b1ad2a7ecca7fd6",
		"00004_decision_binding_repair.sql": "ae6f11b70dbe81e692c8cde774e34decba9d0f1209eaac5d8ccf5dd59b3d2a42",
		// Integrated with RDV2-WS-P05 (main 2428e3a); RDV2-WS-P05-CORRECTIONS adds 00006.
		"00005_bounded_maestro_accounting.sql": "abe479f72670a50a3f10c00deee3957165e910a34b9914b75f3b9e05f53e005c",
		// Applied to a task-owned environment during RDV2-WS-P05-CORRECTIONS; review fixes went into 00007.
		"00006_dispatch_identity_and_permit_evidence.sql": "02a37be4a5c4847fa07c0245e6db3de4b59d14d57f289ca7f6a127f7145d3d5f",
		// Applied to task-owned environments; the owner review of PR #10 adds 00008.
		"00007_dispatch_identity_guards.sql": "755871a8d4380810d15b23dbde1c03992205bda33bba157561a456295c470ba5",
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
