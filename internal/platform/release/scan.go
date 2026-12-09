package release

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Finding is one scanner match: a vulnerability in one package of an image.
type Finding struct {
	ID             string
	Severity       string // Critical, High, Medium, Low, Negligible or Unknown
	Package        string
	Version        string
	Type           string
	FixState       string // fixed, not-fixed, wont-fix or unknown
	FixedIn        []string
	KnownExploited bool // listed in the CISA KEV catalog
	Blocking       bool
}

// ScanResult is what SummarizeScan reads from one scanner report.
type ScanResult struct {
	Scan           Scan
	Findings       []Finding
	DatabaseSchema string
	DatabaseBuilt  string // RFC 3339 UTC, seconds
}

// grypeReport is the part of a Grype JSON report the policy reads
// (github.com/anchore/grype/grype/presenter/models).
type grypeReport struct {
	Matches *[]struct {
		Vulnerability struct {
			ID             string            `json:"id"`
			Severity       string            `json:"severity"`
			KnownExploited []json.RawMessage `json:"knownExploited"`
			Fix            struct {
				State    string   `json:"state"`
				Versions []string `json:"versions"`
			} `json:"fix"`
		} `json:"vulnerability"`
		Artifact struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Type    string `json:"type"`
		} `json:"artifact"`
	} `json:"matches"`
	Source *struct {
		Type string `json:"type"`
	} `json:"source"`
	Descriptor struct {
		Name string `json:"name"`
		DB   struct {
			Status struct {
				SchemaVersion string `json:"schemaVersion"`
				Built         string `json:"built"`
			} `json:"status"`
		} `json:"db"`
	} `json:"descriptor"`
}

// ScanBlocks is the publication policy ScanPolicy: a finding blocks when a
// fixed version exists and the vulnerability is Critical or High, or is
// known to be exploited (CISA KEV) at any severity. Findings without a fix
// are recorded as residuals; they do not block the publication and are
// reviewed before promotion.
func ScanBlocks(f Finding) bool {
	return f.FixState == "fixed" && (f.Severity == "Critical" || f.Severity == "High" || f.KnownExploited)
}

// SummarizeScan reads a Grype JSON report of one image, counts the findings
// by severity and marks the blocking ones. It refuses a report that is not
// a Grype image scan or does not name its vulnerability database.
func SummarizeScan(report []byte) (ScanResult, error) {
	var r grypeReport
	dec := json.NewDecoder(bytes.NewReader(report))
	if err := dec.Decode(&r); err != nil {
		return ScanResult{}, fmt.Errorf("decode scanner report: %w", err)
	}
	var errs []error
	if r.Descriptor.Name != "grype" {
		errs = append(errs, fmt.Errorf("report descriptor %q is not grype", r.Descriptor.Name))
	}
	if r.Source == nil || r.Source.Type != "image" {
		errs = append(errs, errors.New("report is not an image scan"))
	}
	if r.Matches == nil {
		errs = append(errs, errors.New("report has no matches list"))
	}
	st := r.Descriptor.DB.Status
	built, err := time.Parse(time.RFC3339Nano, st.Built)
	if !dbSchema.MatchString(st.SchemaVersion) || err != nil {
		errs = append(errs, fmt.Errorf("report does not name its database (schema %q, built %q)", st.SchemaVersion, st.Built))
	}
	if len(errs) > 0 {
		return ScanResult{}, errors.Join(errs...)
	}
	sum := sha256.Sum256(report)
	res := ScanResult{
		Scan:           Scan{Report: "sha256:" + hex.EncodeToString(sum[:])},
		DatabaseSchema: st.SchemaVersion,
		DatabaseBuilt:  built.UTC().Truncate(time.Second).Format(time.RFC3339),
	}
	for _, m := range *r.Matches {
		f := Finding{
			ID: m.Vulnerability.ID, Severity: m.Vulnerability.Severity,
			Package: m.Artifact.Name, Version: m.Artifact.Version, Type: m.Artifact.Type,
			FixState: m.Vulnerability.Fix.State, FixedIn: m.Vulnerability.Fix.Versions,
			KnownExploited: len(m.Vulnerability.KnownExploited) > 0,
		}
		switch strings.ToLower(f.Severity) {
		case "critical":
			f.Severity = "Critical"
			res.Scan.Critical++
		case "high":
			f.Severity = "High"
			res.Scan.High++
		case "medium":
			f.Severity = "Medium"
			res.Scan.Medium++
		case "low":
			f.Severity = "Low"
			res.Scan.Low++
		case "negligible":
			f.Severity = "Negligible"
			res.Scan.Negligible++
		default:
			f.Severity = "Unknown"
			res.Scan.Unknown++
		}
		if f.Blocking = ScanBlocks(f); f.Blocking {
			res.Scan.Blocking++
		}
		res.Findings = append(res.Findings, f)
	}
	return res, nil
}
