package cloud

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The settings become script arguments, so a realm file that would yield a
// token with shell meaning or an incomplete lockout must be refused.
func TestLoadRealmLoginRefusesUnsafeFiles(t *testing.T) {
	const lockout = `"bruteForceProtected": true, "permanentLockout": false, "failureFactor": 10,
      "waitIncrementSeconds": 60, "maxFailureWaitSeconds": 300, "maxDeltaTimeSeconds": 43200`
	cases := map[string]struct{ realm, want string }{
		"group with shell text":  {`{"realm": "r", ` + lockout + `, "groups": [{"name": "a; id"}]}`, "not a plain name"},
		"role with a space":      {`{"realm": "r", ` + lockout + `, "groups": [{"name": "g", "clientRoles": {"c": ["a b"]}}]}`, "not a plain name"},
		"action without default": {`{"realm": "r", ` + lockout + `, "groups": [{"name": "g"}], "requiredActions": [{"alias": "X"}]}`, "no defaultAction"},
		"lockout value as text":  {strings.Replace(`{"realm": "r", `+lockout+`, "groups": [{"name": "g"}]}`, "10", `"10; id"`, 1), "failureFactor must be"},
		"lockout value missing":  {`{"realm": "r", "groups": [{"name": "g"}]}`, "bruteForceProtected must be"},
		"no group":               {`{"realm": "r", ` + lockout + `}`, "no group"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "realm.yaml")
			doc := "kind: ConfigMap\ndata:\n  realm.json: |\n    " + strings.ReplaceAll(c.realm, "\n", "\n    ") + "\n"
			if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadRealmLogin(path)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
		})
	}
}
