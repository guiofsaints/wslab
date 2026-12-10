package cloud

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Run-bound evidence accounting (RDV2-WS-P08, prompt section 8). On top of
// the P07 rules a passed check of a remote scope must point into a run
// directory whose run.txt names a real (not fixture or dry) run of a clean,
// frozen source, whose own checks.tsv passed that check and whose verdict.txt
// labels the run as its rows say. A manifest line may bind its check to a
// release class (A, B), an environment kind and a model mode; the run must
// show exactly that release, descriptor digest, environment and mode, and
// must not predate the release's publication (or, on main, its promotion).
// Every passed artifact and every file of a remote run is scanned for
// credentials, listings may not hold unknown results and a step log must end
// with its recorded exit status.

// RunPolicy holds what the accounting of a P08 result file checks runs
// against.
type RunPolicy struct {
	// Releases maps a release class of the manifest (A, B) to the release
	// the evidence must show.
	Releases map[string]ReleaseFact
	// Remote names the scopes whose passed checks must come from a run.
	Remote map[string]bool
	// ExcludeGates are gates left out of this accounting (the publication
	// gate is accounted after the owner's approval, not before).
	ExcludeGates map[string]bool

	runs map[string]*evidenceRun
}

// ReleaseFact is the identity of one release under acceptance.
type ReleaseFact struct {
	ID         string // main-<12 hex>
	Descriptor string // sha256 of the published descriptor
	Published  time.Time
	Promoted   time.Time // zero while the release has not reached main
}

// binding is the identity a manifest line requires of its run.
type binding struct {
	release, env, model string
}

func parseBinding(fields []string) (binding, error) {
	var b binding
	for _, kv := range fields {
		k, val, ok := strings.Cut(kv, "=")
		if !ok || val == "" {
			return b, fmt.Errorf("binding %q: want key=value", kv)
		}
		switch k {
		case "release":
			b.release = val
		case "env":
			if val != "main" && val != "stg" && val != "pv" && val != "rst" {
				return b, fmt.Errorf("binding env=%s: want main, stg, pv or rst", val)
			}
			b.env = val
		case "model":
			if val != "mock" && val != "live" {
				return b, fmt.Errorf("binding model=%s: want mock or live", val)
			}
			b.model = val
		default:
			return b, fmt.Errorf("unknown binding %q", k)
		}
	}
	return b, nil
}

// ParseReleaseFacts reads releases.tsv: class, release, descriptor sha256,
// published and promoted (RFC 3339 UTC, "-" while unknown), with an optional
// header line starting with "class".
func ParseReleaseFacts(r io.Reader) (map[string]ReleaseFact, error) {
	out := map[string]ReleaseFact{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "class\t") || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			return nil, fmt.Errorf("releases line %q: want class, release, descriptor, published, promoted", line)
		}
		if !releaseIDPattern.MatchString(f[1]) || !sha256Pattern.MatchString(f[2]) {
			return nil, fmt.Errorf("releases line %q: release must be main-<12 hex>, descriptor a sha256", line)
		}
		pub, err := time.Parse(time.RFC3339, f[3])
		if err != nil {
			return nil, fmt.Errorf("releases line %q: published: %w", line, err)
		}
		fact := ReleaseFact{ID: f[1], Descriptor: f[2], Published: pub}
		if f[4] != "-" {
			if fact.Promoted, err = time.Parse(time.RFC3339, f[4]); err != nil {
				return nil, fmt.Errorf("releases line %q: promoted: %w", line, err)
			}
		}
		if _, dup := out[f[0]]; dup {
			return nil, fmt.Errorf("release class %s declared twice", f[0])
		}
		out[f[0]] = fact
	}
	return out, sc.Err()
}

// VerifyRunEvidence accounts a P08 result file against its manifest under
// the run policy. See VerifyEvidence for the result format.
func VerifyRunEvidence(manifest, results io.Reader, root string, pol RunPolicy) (EvidenceVerdict, error) {
	pol.runs = map[string]*evidenceRun{}
	return verifyEvidence(manifest, results, root, &pol)
}

var (
	releaseIDPattern = regexp.MustCompile(`^main-[0-9a-f]{12}$`)
	sha256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sourcePattern    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	exitLinePattern  = regexp.MustCompile(`^### exit=-?[0-9]+$`)
	exitCodePattern  = regexp.MustCompile(`^-?[0-9]+$`)

	// credentialPatterns find material that must never reach evidence:
	// private keys, Google access tokens and API keys, GitHub tokens, JWTs
	// and assigned password or client-secret values.
	credentialPatterns = []*regexp.Regexp{
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\bya29\.[0-9A-Za-z_-]{20,}`),
		regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`),
		regexp.MustCompile(`\b(gh[pousr]_[0-9A-Za-z]{30,}|github_pat_[0-9A-Za-z_]{30,})`),
		regexp.MustCompile(`\beyJ[0-9A-Za-z_-]{8,}\.eyJ[0-9A-Za-z_-]{8,}\.[0-9A-Za-z_-]{8,}`),
		regexp.MustCompile(`(?i)\b(password|passwd|client_secret|secret_key)["']?\s*[:=]\s*["']?[^\s"'*<>$\[{]{6,}`),
	}
	// listingUnknown are listing values that mean the listing did not
	// observe the resource.
	listingUnknown = map[string]bool{"unknown": true, "error": true, "?": true, "": true}
)

// runVerdicts are the labels a run may give itself.
var runVerdicts = map[string]bool{"PASS": true, "FAIL": true, "PARTIAL": true, "BLOCKED": true}

// evidenceRun is one run directory as read from its records.
type evidenceRun struct {
	dir      string
	facts    map[string]string
	started  time.Time
	passed   map[string]bool
	problems []string
	reported bool
}

func (p *RunPolicy) check(root, id, scope, artifact string, b binding) []string {
	var out []string
	path := filepath.Join(root, artifact)
	out = append(out, artifactContent(path)...)
	if !p.Remote[scope] {
		if b != (binding{}) {
			out = append(out, fmt.Sprintf("scope %s cannot carry a run binding", scope))
		}
		return out
	}
	run := p.runOf(root, filepath.Dir(path))
	if run == nil {
		return append(out, fmt.Sprintf("artifact %s is not inside a run directory (no run.txt)", artifact))
	}
	rel, _ := filepath.Rel(root, run.dir)
	if !run.reported {
		run.reported = true
		for _, pr := range run.problems {
			out = append(out, fmt.Sprintf("run %s: %s", filepath.ToSlash(rel), pr))
		}
	} else if len(run.problems) > 0 {
		out = append(out, fmt.Sprintf("run %s is not valid evidence", filepath.ToSlash(rel)))
	}
	if !run.passed[id] {
		out = append(out, fmt.Sprintf("run %s did not pass %s itself", filepath.ToSlash(rel), id))
	}
	f := run.facts
	if b.release != "" {
		fact, ok := p.Releases[b.release]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("release %s is not declared", b.release))
		default:
			if f["release"] != fact.ID {
				out = append(out, fmt.Sprintf("wrong release: run shows %q, %s is %s", f["release"], b.release, fact.ID))
			}
			if f["descriptor"] != fact.Descriptor {
				out = append(out, fmt.Sprintf("wrong descriptor digest for %s: run shows %q", fact.ID, f["descriptor"]))
			}
			if !run.started.IsZero() && run.started.Before(fact.Published) {
				out = append(out, fmt.Sprintf("stale: run started %s, before %s was published", run.started.Format(time.RFC3339), fact.ID))
			}
			if b.env == "main" && !run.started.IsZero() {
				if fact.Promoted.IsZero() {
					out = append(out, fmt.Sprintf("%s has no recorded promotion to main", fact.ID))
				} else if run.started.Before(fact.Promoted) {
					out = append(out, fmt.Sprintf("stale: run started %s, before %s reached main", run.started.Format(time.RFC3339), fact.ID))
				}
			}
			if b.env == "stg" && f["env"] != "stg-"+strings.TrimPrefix(fact.ID, "main-") {
				out = append(out, fmt.Sprintf("wrong environment: run shows %q, the staging of %s is stg-%s", f["env"], fact.ID, strings.TrimPrefix(fact.ID, "main-")))
			}
		}
	}
	switch b.env {
	case "":
	case "main":
		if f["env"] != "main" {
			out = append(out, fmt.Sprintf("wrong environment: run shows %q, want main", f["env"]))
		}
	default:
		if !strings.HasPrefix(f["env"], b.env+"-") {
			out = append(out, fmt.Sprintf("wrong environment: run shows %q, want a %s- environment", f["env"], b.env))
		}
	}
	if b.model != "" && f["model"] != b.model {
		out = append(out, fmt.Sprintf("wrong model mode: run shows %q, want %s", f["model"], b.model))
	}
	return out
}

// runOf finds the run directory of an artifact: the nearest directory at or
// above dir, inside root, that holds run.txt.
func (p *RunPolicy) runOf(root, dir string) *evidenceRun {
	for {
		rel, err := filepath.Rel(root, dir)
		if err != nil || !filepath.IsLocal(rel) {
			return nil
		}
		if r, ok := p.runs[dir]; ok {
			return r
		}
		if st, err := os.Stat(filepath.Join(dir, "run.txt")); err == nil && st.Mode().IsRegular() {
			r := loadRun(dir)
			p.runs[dir] = r
			return r
		}
		if rel == "." {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}

// runRequired are the run.txt keys every run records.
var runRequired = []string{"run", "mode", "source", "tree", "harness", "started", "finished"}

func loadRun(dir string) *evidenceRun {
	r := &evidenceRun{dir: dir, facts: map[string]string{}, passed: map[string]bool{}}
	bad := func(f string, a ...any) { r.problems = append(r.problems, fmt.Sprintf(f, a...)) }
	body, err := os.ReadFile(filepath.Join(dir, "run.txt")) //nolint:gosec // inside the evidence root
	if err != nil {
		bad("run.txt unreadable: %v", err)
		return r
	}
	for _, line := range strings.Split(string(body), "\n") {
		if k, val, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k != "" {
			r.facts[k] = val
		}
	}
	for _, k := range runRequired {
		if r.facts[k] == "" {
			bad("run.txt has no %s", k)
		}
	}
	if m := r.facts["mode"]; m != "" && m != "real" {
		bad("a %s run cannot satisfy a remote check", m)
	}
	if s := r.facts["source"]; s != "" && !sourcePattern.MatchString(s) {
		bad("source %q is not a full commit id", s)
	}
	if t := r.facts["tree"]; t != "" && t != "clean" {
		bad("source tree was %s, not clean", t)
	}
	var finished time.Time
	if s := r.facts["started"]; s != "" {
		if r.started, err = time.Parse(time.RFC3339, s); err != nil {
			bad("started %q is not an RFC 3339 time", s)
		}
	}
	if s := r.facts["finished"]; s != "" {
		if finished, err = time.Parse(time.RFC3339, s); err != nil {
			bad("finished %q is not an RFC 3339 time", s)
		} else if !r.started.IsZero() && finished.Before(r.started) {
			bad("finished before it started")
		}
	}
	// The run's own accounting: its rows, its label and its commands.
	rows, err := os.ReadFile(filepath.Join(dir, "checks.tsv")) //nolint:gosec // inside the evidence root
	if err != nil {
		bad("no checks.tsv")
	}
	var fail, blocked int
	ran := map[string]bool{}
	for _, line := range strings.Split(string(rows), "\n") {
		f := strings.Split(line, "\t")
		if strings.TrimSpace(line) == "" || f[0] == "check" {
			continue
		}
		if len(f) != 5 {
			bad("checks.tsv line %q: want 5 tab-separated fields", line)
			continue
		}
		ran[f[0]] = true
		switch f[2] {
		case EvidencePass:
			r.passed[f[0]] = true
		case EvidenceBlocked:
			blocked++
		case EvidenceFail:
			fail++
		case EvidenceNotApplicable, EvidenceDeferred:
		default:
			bad("checks.tsv %s: unknown status %q", f[0], f[2])
		}
	}
	want := "PASS"
	switch {
	case fail > 0:
		want = "FAIL"
	case blocked > 0:
		want = "BLOCKED"
	default:
		for _, id := range strings.Fields(strings.ReplaceAll(r.facts["planned"], ",", " ")) {
			if !ran[id] {
				want = "PARTIAL"
			}
		}
	}
	if r.facts["planned"] == "" {
		bad("run.txt has no planned checks")
	}
	label, err := os.ReadFile(filepath.Join(dir, "verdict.txt")) //nolint:gosec // inside the evidence root
	got := strings.TrimSpace(strings.SplitN(string(label), "\n", 2)[0])
	switch {
	case err != nil:
		bad("no verdict.txt")
	case !runVerdicts[got]:
		bad("verdict %q is not PASS, FAIL, PARTIAL or BLOCKED", got)
	case got != want:
		bad("labelled %s, its checks say %s", got, want)
	}
	if err := commandLog(filepath.Join(dir, "commands.tsv")); err != nil {
		bad("%v", err)
	}
	// Nothing in the run may carry a credential.
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			bad("unreadable %s: %v", path, err)
			return nil
		}
		if d.Type().IsRegular() {
			if hit := credentialIn(path); hit != "" {
				rel, _ := filepath.Rel(dir, path)
				bad("redaction: %s %s", filepath.ToSlash(rel), hit)
			}
		}
		return nil
	})
	return r
}

// commandLog accepts a commands.tsv whose rows each record a command and its
// integer exit status (scenario, name, command, exit, seconds).
func commandLog(path string) error {
	body, err := os.ReadFile(path) //nolint:gosec // inside the evidence root
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		return errors.New("no commands.tsv: the run recorded no command")
	}
	for _, line := range strings.Split(strings.TrimRight(string(body), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 || !exitCodePattern.MatchString(f[3]) {
			return fmt.Errorf("commands.tsv line %q: want scenario, name, command, exit, seconds", line)
		}
	}
	return nil
}

// artifactContent applies the content rules to one passed artifact.
func artifactContent(path string) []string {
	var out []string
	if hit := credentialIn(path); hit != "" {
		out = append(out, fmt.Sprintf("redaction: artifact %s", hit))
	}
	body, err := os.ReadFile(path) //nolint:gosec // inside the evidence root
	if err != nil {
		return append(out, fmt.Sprintf("artifact unreadable: %v", err))
	}
	switch {
	case strings.HasSuffix(path, ".log"):
		lines := strings.Split(strings.TrimRight(string(body), "\n"), "\n")
		if !exitLinePattern.MatchString(lines[len(lines)-1]) {
			out = append(out, "truncated log: it does not end with its recorded exit status")
		}
	case strings.HasSuffix(path, ".listing.tsv"):
		for i, line := range strings.Split(strings.TrimRight(string(body), "\n"), "\n") {
			if i == 0 || strings.TrimSpace(line) == "" {
				continue // header
			}
			for _, field := range strings.Split(line, "\t")[1:] {
				if listingUnknown[strings.ToLower(strings.TrimSpace(field))] {
					out = append(out, fmt.Sprintf("unknown listing result at line %d", i+1))
					break
				}
			}
		}
	}
	return out
}

// credentialIn names the first credential pattern found in a file (line
// number and pattern index only, never the match), or "".
func credentialIn(path string) string {
	f, err := os.Open(path) //nolint:gosec // inside the evidence root
	if err != nil {
		return "unreadable"
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for n := 1; sc.Scan(); n++ {
		for i, re := range credentialPatterns {
			if re.Match(sc.Bytes()) {
				return fmt.Sprintf("line %d matches credential pattern %d", n, i+1)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "unscannable: " + err.Error()
	}
	return ""
}
