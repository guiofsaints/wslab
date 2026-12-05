package migrations

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

// TestGrantsTargetSupportedPrincipals keeps the environment record contract
// and the versioned migrations in agreement: every role named in a GRANT or
// REVOKE must be a principal that schema v1 accepts.
func TestGrantsTargetSupportedPrincipals(t *testing.T) {
	grantee := regexp.MustCompile(`(?i)\b(?:TO|FROM)\s+([a-z_][a-z0-9_]*)\s*;`)
	allowed := map[string]bool{environment.SupportedRuntimePrincipal: true, environment.SupportedMigrationPrincipal: true, "public": true}
	seenRuntime := false
	err := fs.WalkDir(FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".sql") {
			return err
		}
		data, err := fs.ReadFile(FS, path)
		if err != nil {
			return err
		}
		for _, m := range grantee.FindAllStringSubmatch(string(data), -1) {
			role := strings.ToLower(m[1])
			if !allowed[role] {
				t.Errorf("%s grants to %q, which environment records cannot select", path, role)
			}
			seenRuntime = seenRuntime || role == environment.SupportedRuntimePrincipal
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !seenRuntime {
		t.Fatalf("no migration grants to %s", environment.SupportedRuntimePrincipal)
	}
}
