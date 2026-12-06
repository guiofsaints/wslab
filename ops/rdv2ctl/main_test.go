package main

import (
	"os/exec"
	"testing"
)

// The recorded build ref is the checked-out branch, or "detached" for an
// exact-commit checkout; it is never inferred from the commit.
func TestSourceRefRecordsTheBuiltBranchOrDetached(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "-c", "commit.gpgsign=false"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "fix/rdv2-ws-p02-a-closeout-corrections")
	if got := sourceRef(); got != "refs/heads/fix/rdv2-ws-p02-a-closeout-corrections" {
		t.Fatalf("unborn work branch: got %q", got)
	}
	run("commit", "-q", "--allow-empty", "-m", "fixture")
	run("branch", "main")
	if got := sourceRef(); got != "refs/heads/fix/rdv2-ws-p02-a-closeout-corrections" {
		t.Fatalf("work branch that main also contains: got %q", got)
	}
	run("switch", "-q", "--detach", "HEAD")
	if got := sourceRef(); got != "detached" {
		t.Fatalf("detached checkout: got %q", got)
	}
}
