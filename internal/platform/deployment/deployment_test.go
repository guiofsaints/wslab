package deployment

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProposedPoliciesValidate(t *testing.T) {
	files, _ := filepath.Glob("../../../config/deployment/proposed/*.yaml")
	if len(files) != 3 {
		t.Fatalf("expected main/preview/staging proposals, got %v", files)
	}
	seen := map[string]bool{}
	for _, f := range files {
		p, err := Load(f)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		for _, w := range p.Workloads {
			if w.Kind == KindHTTP {
				seen[w.Strategy] = true
			}
		}
	}
	if !seen[RollingUpdateStrategy] || !seen[RecreateStrategy] {
		t.Errorf("both eligible strategies must be exercised by the proposals: %v", seen)
	}
}

func TestInvalidPoliciesFail(t *testing.T) {
	files, _ := filepath.Glob("testdata/invalid/*.yaml")
	if len(files) < 8 {
		t.Fatalf("too few invalid fixtures: %d", len(files))
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data); err == nil {
			t.Errorf("%s: expected rejection", f)
		} else {
			t.Logf("%s rejected: %v", filepath.Base(f), err)
		}
	}
}
