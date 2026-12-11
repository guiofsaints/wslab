package cloud

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Evidence accounting for the cloud study (RDV2-WS-P07, prompt section 9):
// a manifest names every required check and the gate it serves, and a result
// file accounts for each of them exactly once. A passed check points at an
// artifact that exists and is not empty; a check that did not pass says why.

// Evidence statuses.
const (
	EvidencePass          = "pass"
	EvidenceFail          = "fail"
	EvidenceBlocked       = "blocked"
	EvidenceNotApplicable = "n/a"
	// EvidenceDeferred is a check the owner removed from the gate's scope
	// (for example the remote MCP journey of the v0.1.0 cloud acceptance). It closes
	// nothing by itself: the reason must name the decision, and the verdict
	// reports the count so the claim can say what was left out.
	EvidenceDeferred = "deferred"
)

// EvidenceVerdict is the accounting of one result file against its manifest.
type EvidenceVerdict struct {
	Pass, NotApplicable, Deferred, Blocked, Fail int
	// Problems are accounting errors: a required check without a result, a
	// result nobody required, a missing or empty artifact, a missing reason.
	Problems []string
}

// Complete reports whether every required check passed or is justified as
// not applicable. Anything else is a partial or failed run and closes no gate.
func (v EvidenceVerdict) Complete() bool {
	return len(v.Problems) == 0 && v.Blocked == 0 && v.Fail == 0
}

func (v EvidenceVerdict) String() string {
	state := "PASS"
	switch {
	case len(v.Problems) > 0 || v.Fail > 0:
		state = "FAIL"
	case v.Blocked > 0:
		state = "PARTIAL"
	}
	return fmt.Sprintf("%s: %d pass, %d not applicable, %d owner-deferred, %d blocked, %d fail, %d accounting problem(s)",
		state, v.Pass, v.NotApplicable, v.Deferred, v.Blocked, v.Fail, len(v.Problems))
}

// VerifyEvidence reads a manifest (`<check> <scope> <gate>` per line, `#`
// comments) and a tab-separated result file (`check, scope, status,
// artifact, note`, with an optional header line starting with `check`).
// Artifact paths are relative to root and may not leave it.
func VerifyEvidence(manifest, results io.Reader, root string) (EvidenceVerdict, error) {
	return verifyEvidence(manifest, results, root, nil)
}

// verifyEvidence is VerifyEvidence; with a run policy (RDV2-WS-P08) manifest
// lines may carry bindings and every passed check is also held to the run
// that observed it (see VerifyRunEvidence).
func verifyEvidence(manifest, results io.Reader, root string, pol *RunPolicy) (EvidenceVerdict, error) {
	var v EvidenceVerdict
	bad := func(f string, a ...any) { v.Problems = append(v.Problems, fmt.Sprintf(f, a...)) }
	scope := map[string]string{}
	binds := map[string]binding{}
	excluded := map[string]bool{}
	var order []string
	sc := bufio.NewScanner(manifest)
	for sc.Scan() {
		f := strings.Fields(strings.SplitN(sc.Text(), "#", 2)[0])
		if len(f) == 0 {
			continue
		}
		if len(f) < 3 || (pol == nil && len(f) != 3) {
			return v, fmt.Errorf("manifest line %q: want <check> <scope> <gate>", sc.Text())
		}
		if _, dup := scope[f[0]]; dup {
			return v, fmt.Errorf("manifest names %s twice", f[0])
		}
		if excluded[f[0]] {
			return v, fmt.Errorf("manifest names %s twice", f[0])
		}
		if pol != nil {
			b, err := parseBinding(f[3:])
			if err != nil {
				return v, fmt.Errorf("manifest line %q: %w", sc.Text(), err)
			}
			if pol.ExcludeGates[f[2]] {
				excluded[f[0]] = true
				continue
			}
			binds[f[0]] = b
		}
		scope[f[0]] = f[1]
		order = append(order, f[0])
	}
	if err := sc.Err(); err != nil {
		return v, err
	}
	if len(order) == 0 {
		return v, fmt.Errorf("the manifest requires no check")
	}
	seen := map[string]bool{}
	sc = bufio.NewScanner(results)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "check\t") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			bad("result line %q: want 5 tab-separated fields", line)
			continue
		}
		id, status, artifact, note := f[0], f[2], f[3], strings.TrimSpace(f[4])
		want, required := scope[id]
		switch {
		case excluded[id]:
			continue
		case !required:
			bad("%s: not in the manifest", id)
			continue
		case seen[id]:
			bad("%s: accounted twice", id)
			continue
		case f[1] != want:
			bad("%s: scope %s, the manifest says %s", id, f[1], want)
		}
		seen[id] = true
		switch status {
		case EvidencePass:
			v.Pass++
			if err := evidenceArtifact(root, artifact); err != nil {
				bad("%s: %v", id, err)
			} else if pol != nil {
				for _, p := range pol.check(root, id, want, artifact, binds[id]) {
					bad("%s: %s", id, p)
				}
			}
		case EvidenceNotApplicable, EvidenceDeferred, EvidenceBlocked, EvidenceFail:
			switch status {
			case EvidenceNotApplicable:
				v.NotApplicable++
			case EvidenceDeferred:
				v.Deferred++
				if !strings.Contains(strings.ToLower(note), "owner") {
					bad("%s: deferred needs the owner's decision in its reason", id)
				}
			case EvidenceBlocked:
				v.Blocked++
			default:
				v.Fail++
			}
			if note == "" {
				bad("%s: status %s needs a reason", id, status)
			}
		default:
			bad("%s: unknown status %q", id, status)
		}
	}
	if err := sc.Err(); err != nil {
		return v, err
	}
	for _, id := range order {
		if !seen[id] {
			bad("%s: required by the manifest, no result", id)
		}
	}
	return v, nil
}

// evidenceArtifact accepts a non-empty regular file inside root.
func evidenceArtifact(root, rel string) error {
	if rel == "" || filepath.IsAbs(rel) || !filepath.IsLocal(rel) {
		return fmt.Errorf("artifact %q is not a path inside the evidence folder", rel)
	}
	st, err := os.Stat(filepath.Join(root, rel))
	if err != nil {
		return fmt.Errorf("artifact %s is missing", rel)
	}
	if !st.Mode().IsRegular() || st.Size() == 0 {
		return fmt.Errorf("artifact %s is empty or not a file", rel)
	}
	return nil
}
