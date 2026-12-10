package cloud

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Under `set -e`, bash's `read` returns 1 when its input ends without a
// newline, even after it assigned every field, so the script stops without a
// message. kubectl prints a jsonpath result without a trailing newline unless
// the template prints one. The first cloud backup of main (RDV2-WS-P08) stopped
// this way on its Argo CD preflight, before it fenced anything. Every `read`
// fed by a jsonpath process substitution in the operator scripts must end its
// template with {"\n"}.
func TestOperatorScriptsReadCompleteLines(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "ops", "gcp", "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no operator scripts under ops/gcp: %v", err)
	}
	re := regexp.MustCompile(`\bread\b[^<\n]*<\s*<\([^\n]*-o jsonpath='([^']*)'`)
	var checked int
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			m := re.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			checked++
			if !strings.HasSuffix(m[1], `{"\n"}`) {
				t.Errorf("%s:%d: read from a jsonpath result without a trailing newline: %s",
					filepath.Base(f), i+1, strings.TrimSpace(line))
			}
		}
	}
	if checked == 0 {
		t.Fatal("found no read from a jsonpath process substitution: the pattern no longer matches the scripts")
	}
}
