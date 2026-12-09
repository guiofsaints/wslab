package release

import (
	"os"
	"strings"
	"testing"
)

// TestSummarizeScan counts findings by severity and blocks exactly the
// fixable Critical/High and the fixable known-exploited ones (ScanPolicy).
func TestSummarizeScan(t *testing.T) {
	data, err := os.ReadFile("testdata/grype/findings.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := SummarizeScan(data)
	if err != nil {
		t.Fatal(err)
	}
	s := r.Scan
	if s.Critical != 1 || s.High != 2 || s.Medium != 1 || s.Low != 1 || s.Negligible != 1 || s.Unknown != 1 {
		t.Errorf("counts %+v", s)
	}
	if s.Blocking != 2 {
		t.Errorf("blocking %d, want 2 (fixed High, fixed known-exploited Medium)", s.Blocking)
	}
	var blocked []string
	for _, f := range r.Findings {
		if f.Blocking {
			blocked = append(blocked, f.ID)
		}
	}
	if strings.Join(blocked, ",") != "CVE-2026-0001,CVE-2026-0003" {
		t.Errorf("blocking findings %v", blocked)
	}
	if r.DatabaseSchema != "v6.1.3" || r.DatabaseBuilt != "2026-12-10T04:12:33Z" {
		t.Errorf("database %s built %s", r.DatabaseSchema, r.DatabaseBuilt)
	}
	if !digest.MatchString(s.Report) {
		t.Errorf("report digest %q", s.Report)
	}
	clean, err := os.ReadFile("testdata/grype/clean.json")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := SummarizeScan(clean); err != nil || c.Scan.Blocking != 0 || len(c.Findings) != 0 || c.Scan.Report == s.Report {
		t.Errorf("clean report: %+v, %v", c.Scan, err)
	}
}

// A report the policy cannot attribute is refused, never read as clean.
func TestSummarizeScanRefusesUnattributedReports(t *testing.T) {
	clean, err := os.ReadFile("testdata/grype/clean.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"other tool":       {`"name": "grype"`, `"name": "trivy"`},
		"directory scan":   {`"type": "image"`, `"type": "directory"`},
		"no matches list":  {`"matches": [],`, ``},
		"no database":      {`"schemaVersion": "v6.1.3"`, `"schemaVersion": ""`},
		"no database time": {`"built": "2026-12-10T04:12:33Z"`, `"built": ""`},
	} {
		bad := strings.Replace(string(clean), change[0], change[1], 1)
		if bad == string(clean) {
			t.Fatalf("%s: fixture unchanged", name)
		}
		if _, err := SummarizeScan([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := SummarizeScan([]byte("not json")); err == nil {
		t.Error("a non-JSON report was accepted")
	}
}
