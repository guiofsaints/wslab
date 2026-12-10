package cloud

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestVerifyRunEvidence: a passed remote check counts only when the run that
// observed it is real, frozen, correctly labelled, free of credentials and
// shows exactly the bound release, descriptor, environment and model mode,
// observed after the release existed (P08 prompt section 8).
func TestVerifyRunEvidence(t *testing.T) {
	const (
		srcA  = "315a7efd0bb10df3788efc99004c58cf5428d48a"
		relA  = "main-315a7efd0bb1"
		descA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		descB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	published := time.Date(2026, 12, 10, 18, 27, 59, 0, time.UTC)
	promoted := time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)
	manifest := "C-1 cloud A03 release=A env=stg\nC-2 public A09 release=A env=main model=mock\nC-3 offline A04\nC-9 github A30\n"
	row := func(f ...string) string { return strings.Join(f, "\t") + "\n" }

	type run struct {
		facts             map[string]string
		checks, verdict   string
		commands          string
		files             map[string]string
		noRunTxt, noFacts bool
	}
	good := func(env string, started time.Time) run {
		return run{
			facts: map[string]string{
				"run": "r1", "mode": "real", "source": srcA, "tree": "clean", "harness": "h",
				"release": relA, "descriptor": descA, "env": env, "model": "mock",
				"started": started.Format(time.RFC3339), "finished": started.Add(time.Hour).Format(time.RFC3339),
				"planned": "C-1 C-2",
			},
			checks:   row("check", "scope", "status", "artifact", "note") + row("C-1", "cloud", "pass", "obs.txt", "") + row("C-2", "public", "pass", "obs.txt", ""),
			verdict:  "PASS\n",
			commands: row("s", "probe", "curl https://x", "0", "1") + row("s", "denied", "curl https://y", "22", "1"),
			files:    map[string]string{"obs.txt": "observed\n", "step.log": "### $ probe\nok\n### exit=0\n"},
		}
	}
	build := func(t *testing.T, stg, main run) string {
		t.Helper()
		root := t.TempDir()
		for dir, r := range map[string]run{"stg-315a7efd0bb1/r1": stg, "main/r2": main} {
			d := filepath.Join(root, dir)
			if err := os.MkdirAll(d, 0o750); err != nil {
				t.Fatal(err)
			}
			write := func(name, body string) {
				if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if !r.noRunTxt {
				var b strings.Builder
				for k, v := range r.facts {
					b.WriteString(k + "=" + v + "\n")
				}
				write("run.txt", b.String())
			}
			write("checks.tsv", r.checks)
			if r.verdict != "" {
				write("verdict.txt", r.verdict)
			}
			if r.commands != "" {
				write("commands.tsv", r.commands)
			}
			for n, body := range r.files {
				write(n, body)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "local.txt"), []byte("hosted check\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return root
	}
	results := row("C-1", "cloud", "pass", "stg-315a7efd0bb1/r1/obs.txt", "") +
		row("C-2", "public", "pass", "main/r2/obs.txt", "") +
		row("C-3", "offline", "pass", "local.txt", "")
	pol := func() RunPolicy {
		return RunPolicy{
			Releases:     map[string]ReleaseFact{"A": {ID: relA, Descriptor: descA, Published: published, Promoted: promoted}},
			Remote:       map[string]bool{"cloud": true, "public": true, "github": true},
			ExcludeGates: map[string]bool{"A30": true},
		}
	}
	verify := func(t *testing.T, root, res string, p RunPolicy) EvidenceVerdict {
		t.Helper()
		v, err := VerifyRunEvidence(strings.NewReader(manifest), strings.NewReader(res), root, p)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	stgAt, mainAt := published.Add(time.Hour), promoted.Add(time.Hour)

	if v := verify(t, build(t, good("stg-315a7efd0bb1", stgAt), good("main", mainAt)), results, pol()); !v.Complete() || v.Pass != 3 {
		t.Fatalf("complete run refused: %s %v", v, v.Problems)
	}

	mutate := func(env string, at time.Time, f func(*run)) run { r := good(env, at); f(&r); return r }
	stg := func(f func(*run)) run { return mutate("stg-315a7efd0bb1", stgAt, f) }
	mainRun := func(f func(*run)) run { return mutate("main", mainAt, f) }
	ok := func(*run) {}
	for name, c := range map[string]struct {
		stg, main run
		res       string
		pol       func(*RunPolicy)
		want      string
	}{
		"fixture run":         {stg: stg(func(r *run) { r.facts["mode"] = "fixture" }), main: mainRun(ok), want: "fixture run cannot satisfy"},
		"dry run":             {stg: stg(func(r *run) { r.facts["mode"] = "dry-run" }), main: mainRun(ok), want: "dry-run run cannot satisfy"},
		"dirty tree":          {stg: stg(func(r *run) { r.facts["tree"] = "dirty" }), main: mainRun(ok), want: "not clean"},
		"short source":        {stg: stg(func(r *run) { r.facts["source"] = "315a7ef" }), main: mainRun(ok), want: "not a full commit id"},
		"wrong release":       {stg: stg(func(r *run) { r.facts["release"] = "main-0992d6f00000" }), main: mainRun(ok), want: "wrong release"},
		"wrong digest":        {stg: stg(func(r *run) { r.facts["descriptor"] = descB }), main: mainRun(ok), want: "wrong descriptor digest"},
		"wrong environment":   {stg: stg(func(r *run) { r.facts["env"] = "stg-3f83da52d17c" }), main: mainRun(ok), want: "wrong environment"},
		"main is not staging": {stg: stg(ok), main: mainRun(func(r *run) { r.facts["env"] = "stg-315a7efd0bb1" }), want: "want main"},
		"wrong model mode":    {stg: stg(ok), main: mainRun(func(r *run) { r.facts["model"] = "live" }), want: "wrong model mode"},
		"stale observation":   {stg: mutate("stg-315a7efd0bb1", published.Add(-time.Minute), ok), main: mainRun(ok), want: "stale"},
		"before promotion":    {stg: stg(ok), main: mutate("main", promoted.Add(-time.Minute), ok), want: "before main-315a7efd0bb1 reached main"},
		"not promoted":        {stg: stg(ok), main: mainRun(ok), pol: func(p *RunPolicy) { f := p.Releases["A"]; f.Promoted = time.Time{}; p.Releases["A"] = f }, want: "no recorded promotion"},
		"undeclared release":  {stg: stg(ok), main: mainRun(ok), pol: func(p *RunPolicy) { p.Releases = nil }, want: "not declared"},
		"no run.txt":          {stg: stg(func(r *run) { r.noRunTxt = true }), main: mainRun(ok), want: "not inside a run directory"},
		"missing fact":        {stg: stg(func(r *run) { delete(r.facts, "harness") }), main: mainRun(ok), want: "no harness"},
		"unfinished run":      {stg: stg(func(r *run) { r.facts["finished"] = "" }), main: mainRun(ok), want: "no finished"},
		"ends before start":   {stg: stg(func(r *run) { r.facts["finished"] = published.Format(time.RFC3339) }), main: mainRun(ok), want: "finished before it started"},
		"run failed it": {stg: stg(func(r *run) {
			r.checks = strings.Replace(r.checks, "C-1\tcloud\tpass", "C-1\tcloud\tfail", 1)
			r.verdict = "FAIL\n"
		}), main: mainRun(ok), want: "did not pass C-1 itself"},
		"mislabelled pass":  {stg: stg(func(r *run) { r.checks += row("C-7", "cloud", "fail", "", "denied") }), main: mainRun(ok), want: "labelled PASS, its checks say FAIL"},
		"partial as pass":   {stg: stg(func(r *run) { r.facts["planned"] = "C-1 C-2 C-5" }), main: mainRun(ok), want: "labelled PASS, its checks say PARTIAL"},
		"blocked as pass":   {stg: stg(func(r *run) { r.checks += row("C-8", "cloud", "blocked", "", "no access") }), main: mainRun(ok), want: "its checks say BLOCKED"},
		"no verdict":        {stg: stg(func(r *run) { r.verdict = "" }), main: mainRun(ok), want: "no verdict.txt"},
		"no plan":           {stg: stg(func(r *run) { delete(r.facts, "planned") }), main: mainRun(ok), want: "no planned checks"},
		"no commands":       {stg: stg(func(r *run) { r.commands = "" }), main: mainRun(ok), want: "no commands.tsv"},
		"exit not recorded": {stg: stg(func(r *run) { r.commands = row("s", "probe", "curl https://x", "", "1") }), main: mainRun(ok), want: "commands.tsv line"},
		"token in run": {stg: stg(func(r *run) {
			r.files["curl.txt"] = "authorization: Bearer eyJhbGciOiJSUzI1.eyJzdWIiOiIxMjM0NTY3.c2lnbmF0dXJlLXZhbHVl\n"
		}), main: mainRun(ok), want: "redaction"},
		"password in run":     {stg: stg(func(r *run) { r.files["seed.log"] = "password=Sup3rSecretValue\n### exit=0\n" }), main: mainRun(ok), want: "redaction"},
		"private key in run":  {stg: stg(func(r *run) { r.files["ca.txt"] = "-----BEGIN EC PRIVATE KEY-----\n" }), main: mainRun(ok), want: "redaction"},
		"access token in run": {stg: stg(func(r *run) { r.files["gcloud.txt"] = "ya29.a0AfB_byC0123456789abcdefghij\n" }), main: mainRun(ok), want: "redaction"},
		"truncated log": {stg: stg(func(r *run) { r.files["step.log"] = "### $ probe\nhalf a li" }), main: mainRun(ok), want: "truncated log",
			res: row("C-1", "cloud", "pass", "stg-315a7efd0bb1/r1/step.log", "") + row("C-2", "public", "pass", "main/r2/obs.txt", "") + row("C-3", "offline", "pass", "local.txt", "")},
		"unknown listing": {stg: stg(func(r *run) { r.files["disks.listing.tsv"] = "resource\tstate\npvc-1\tabsent\npvc-2\tunknown\n" }), main: mainRun(ok), want: "unknown listing result",
			res: row("C-1", "cloud", "pass", "stg-315a7efd0bb1/r1/disks.listing.tsv", "") + row("C-2", "public", "pass", "main/r2/obs.txt", "") + row("C-3", "offline", "pass", "local.txt", "")},
		"empty listing field": {stg: stg(func(r *run) { r.files["disks.listing.tsv"] = "resource\tstate\npvc-1\t\n" }), main: mainRun(ok), want: "unknown listing result",
			res: row("C-1", "cloud", "pass", "stg-315a7efd0bb1/r1/disks.listing.tsv", "") + row("C-2", "public", "pass", "main/r2/obs.txt", "") + row("C-3", "offline", "pass", "local.txt", "")},
		"excluded gate claimed": {stg: stg(ok), main: mainRun(ok), want: "",
			res: results + row("C-9", "github", "pass", "local.txt", "")},
	} {
		t.Run(name, func(t *testing.T) {
			p := pol()
			if c.pol != nil {
				c.pol(&p)
			}
			res := results
			if c.res != "" {
				res = c.res
			}
			v := verify(t, build(t, c.stg, c.main), res, p)
			if c.want == "" {
				if !v.Complete() {
					t.Fatalf("refused: %s %v", v, v.Problems)
				}
				return
			}
			if v.Complete() || !strings.HasPrefix(v.String(), "FAIL") {
				t.Fatalf("accepted: %s", v)
			}
			if !strings.Contains(strings.Join(v.Problems, "\n"), c.want) {
				t.Fatalf("want a problem containing %q, got %v", c.want, v.Problems)
			}
		})
	}

	// A record or offline check is not bound to a run, and may not be.
	if _, err := VerifyRunEvidence(strings.NewReader("C-1 cloud A03 env=prod\n"), strings.NewReader(""), t.TempDir(), pol()); err == nil {
		t.Error("unknown environment kind accepted in the manifest")
	}
	if _, err := VerifyRunEvidence(strings.NewReader("C-1 cloud A03 colour=red\n"), strings.NewReader(""), t.TempDir(), pol()); err == nil {
		t.Error("unknown binding accepted in the manifest")
	}
	root := build(t, good("stg-315a7efd0bb1", stgAt), good("main", mainAt))
	m := "C-3 offline A04 release=A\n"
	v, err := VerifyRunEvidence(strings.NewReader(m), strings.NewReader(row("C-3", "offline", "pass", "local.txt", "")), root, pol())
	if err != nil || v.Complete() {
		t.Errorf("an offline check with a run binding: %v %s", err, v)
	}
}

// TestParseReleaseFacts: the release declarations are strict.
func TestParseReleaseFacts(t *testing.T) {
	d := strings.Repeat("a", 64)
	good := "class\trelease\tdescriptor\tpublished\tpromoted\nA\tmain-315a7efd0bb1\t" + d + "\t2026-12-10T18:27:59Z\t-\n"
	f, err := ParseReleaseFacts(strings.NewReader(good))
	if err != nil || f["A"].ID != "main-315a7efd0bb1" || !f["A"].Promoted.IsZero() {
		t.Fatalf("good declaration: %v %+v", err, f)
	}
	for name, body := range map[string]string{
		"short release": "A\tmain-315a\t" + d + "\t2026-12-10T18:27:59Z\t-\n",
		"bad digest":    "A\tmain-315a7efd0bb1\tsha256:" + d + "\t2026-12-10T18:27:59Z\t-\n",
		"bad time":      "A\tmain-315a7efd0bb1\t" + d + "\tyesterday\t-\n",
		"twice":         good + "A\tmain-315a7efd0bb1\t" + d + "\t2026-12-10T18:27:59Z\t-\n",
		"short line":    "A\tmain-315a7efd0bb1\n",
	} {
		if _, err := ParseReleaseFacts(strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestP08RunnerLabelsAndPropagates: the shell runner (ops/evidence/p08/lib.sh)
// records every command's own exit status, labels a run as the accounting
// does, returns non-zero for anything but PASS, ends a run whose source
// changed and quarantines a run that holds a credential.
func TestP08RunnerLabelsAndPropagates(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	lib := filepath.Join(repoRoot(t), "ops", "evidence", "p08", "lib.sh")
	for name, c := range map[string]struct {
		script, verdict string
		exit            int
	}{
		"pass":    {`p08_begin t - C-1 C-2; check C-1 cloud a.log ok step a true; check C-2 public r.expect refused expect_rc 3 r bash -c 'exit 3'; p08_end`, "PASS", 0},
		"fail":    {`p08_begin t - C-1; check C-1 cloud a.log probe step a false; p08_end`, "FAIL", 1},
		"empty":   {`p08_begin t - C-1; check C-1 cloud none.txt probe step a true; p08_end`, "FAIL", 1},
		"partial": {`p08_begin t - C-1 C-2; check C-1 cloud a.log ok step a true; p08_end`, "PARTIAL", 1},
		"blocked": {`p08_begin t - C-1 C-2; check C-1 cloud a.log ok step a true; block C-2 cloud "no access"; p08_end`, "BLOCKED", 1},
		"refusal": {`p08_begin t - C-1; check C-1 public r.expect refused expect_rc 3 r bash -c 'exit 0'; p08_end`, "FAIL", 1},
		"frozen":  {`p08_begin t - C-1; P08_FREEZE=changed; check C-1 cloud a.log ok step a true; p08_end`, "PARTIAL", 98},
		"secret":  {`p08_begin t - C-1; check C-1 cloud a.log ok step a echo password=Sup3rSecretValue; p08_end`, "FAIL", 1},
	} {
		t.Run(name, func(t *testing.T) {
			out, q := t.TempDir(), t.TempDir()
			cmd := exec.Command("bash", "-c", "source \"$1\"; "+c.script, "runner", lib) //nolint:gosec // test script
			cmd.Env = append(os.Environ(), "RDV2_P08_EVIDENCE="+out, "RDV2_P08_QUARANTINE="+q, "RDV2_LIFECYCLE_DIR="+t.TempDir())
			b, err := cmd.CombinedOutput()
			code := 0
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != c.exit {
				t.Fatalf("exit %d, want %d\n%s", code, c.exit, b)
			}
			base := out
			if name == "secret" {
				base = q
			}
			runs, _ := filepath.Glob(filepath.Join(base, "t", "*"))
			if len(runs) != 1 {
				t.Fatalf("want one run under %s, got %v\n%s", base, runs, b)
			}
			label, _ := os.ReadFile(filepath.Join(runs[0], "verdict.txt"))
			if got := strings.TrimSpace(string(label)); got != c.verdict {
				t.Fatalf("labelled %q, want %s\n%s", got, c.verdict, b)
			}
			r := loadRun(runs[0])
			for _, p := range r.problems {
				if name == "secret" { // labelled FAIL for the credential, not for its rows
					break
				}
				if strings.Contains(p, "labelled") || strings.Contains(p, "commands.tsv") || strings.Contains(p, "run.txt has no") {
					t.Errorf("the accounting disagrees with the runner: %s", p)
				}
			}
			if name == "secret" && !strings.Contains(strings.Join(r.problems, "\n"), "redaction") {
				t.Errorf("the quarantined run passes the redaction scan: %v", r.problems)
			}
			if name == "secret" && strings.Contains(string(b), "Sup3rSecretValue") {
				t.Error("the runner printed the credential")
			}
		})
	}
}
