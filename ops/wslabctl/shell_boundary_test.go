package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// dockerStub stands in for docker so that nothing is built or started. It
// records every argument, lets `docker build` and the build's
// `docker image inspect -f` succeed, and makes the image check of a later
// command fail after recording what that command loaded from build.env.
const dockerStub = `#!/bin/sh
log="${WSLAB_DOCKER_STUB_LOG:-/dev/null}"
for a in "$@"; do printf 'arg %s\n' "$a"; done >>"$log"
case "$1" in
build) exit 0 ;;
image)
  if [ "$3" = "-f" ]; then echo "sha256:stub"; exit 0; fi
  if [ "$3" = "--format" ]; then [ -n "$WSLAB_DOCKER_STUB_LABELS" ] || exit 1; echo "$WSLAB_DOCKER_STUB_LABELS"; exit 0; fi
  printf 'loaded WSLAB_SOURCE_REF=%s\nloaded WSLAB_SOURCE_REVISION=%s\nloaded WSLAB_SOURCE_STATE=%s\n' \
    "$WSLAB_SOURCE_REF" "$WSLAB_SOURCE_REVISION" "$WSLAB_SOURCE_STATE" >>"$log"
  exit 97 ;;
esac
exit 97
`

// The Git ref and the generated build.env are data at both shell boundaries
// of `ops/wslab.sh`: the build reads `wslabctl source-id` output, and later
// commands load build.env. The test runs the real script and the real
// wslabctl in a temporary copy of the tracked tree. Supported refs (a policy
// branch, detached, unborn) must round-trip into the labels, build.env and
// the loaded environment. Branch names that Git accepts but WSLAB forbids must
// be refused, and hostile build.env content must stay data: a marker file
// appears only if a value was executed.
func TestBuildSourceRefIsDataAtBothShellBoundaries(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	repo := copyTrackedTree(t)
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, "docker"), []byte(dockerStub), 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "fix/wslab-p02-fixture")
	git("add", "-A")
	git("commit", "-q", "-m", "fixture")
	stubLog := filepath.Join(stub, "calls.log")
	script := func(env []string, args ...string) (string, error) {
		if err := os.WriteFile(stubLog, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", append([]string{"ops/wslab.sh"}, args...)...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"), "WSLAB_DOCKER_STUB_LOG="+stubLog)
		cmd.Env = append(cmd.Env, env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	calls := func() string {
		data, err := os.ReadFile(stubLog)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	executed := func(marker string) bool {
		_, err := os.Stat(filepath.Join(repo, marker))
		return err == nil
	}
	// `status` needs a CA to reach load_build; empty files are enough
	// because the docker stub stops it at the image check.
	if err := os.MkdirAll(filepath.Join(repo, "artifacts/private/ca"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"rootCA.pem", "rootCA-key.pem"} {
		if err := os.WriteFile(filepath.Join(repo, "artifacts/private/ca", f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	buildEnv := filepath.Join(repo, "artifacts/private/build/build.env")
	// `up` is the command that loads build.env (WSLAB-P06: it copies the
	// build verbatim into the environment's release binding, then loads the
	// binding); the stub stops it at the image check, before any secret,
	// instance or TLS state is created.
	status := func(t *testing.T) string {
		t.Helper()
		out, err := script([]string{"ENV=local-dev"}, "up")
		if err == nil {
			t.Fatalf("up succeeded against a docker stub:\n%s", out)
		}
		return out
	}

	// Supported refs round-trip from source-id through the labels and
	// build.env into the environment of a later command.
	for _, tc := range []struct{ name, setup, ref, revision, state string }{
		{"branch", "", "refs/heads/fix/wslab-p02-fixture", "HEAD", "clean"},
		{"detached", "detach", "detached", "HEAD", "clean"},
		{"unborn", "orphan", "refs/heads/fix/wslab-p02-unborn", "", "unborn"},
	} {
		t.Run("round-trip/"+tc.name, func(t *testing.T) {
			switch tc.setup {
			case "detach":
				git("switch", "-q", "--detach", "fix/wslab-p02-fixture")
			case "orphan":
				git("checkout", "-q", "--orphan", "fix/wslab-p02-unborn")
			}
			revision, label := tc.revision, "unborn"
			if revision == "HEAD" {
				revision = git("rev-parse", "HEAD")
				label = revision
			}
			// The cases share content, so one release id; retention refuses
			// a second source for it (WSLAB-P06), which is not this
			// test's subject: each case starts without retained releases.
			if err := os.RemoveAll(filepath.Join(repo, "artifacts/private/build/releases")); err != nil {
				t.Fatal(err)
			}
			out, err := script(nil, "build")
			if err != nil {
				t.Fatalf("build on a supported ref failed: %v\n%s", err, out)
			}
			for _, want := range []string{"arg dev.wslab.source.ref=" + tc.ref, "arg dev.wslab.source.revision=" + label, "arg dev.wslab.source.state=" + tc.state} {
				if !strings.Contains(calls(), want+"\n") {
					t.Errorf("image label %q missing; docker calls:\n%s", want, calls())
				}
			}
			env, err := os.ReadFile(buildEnv)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"WSLAB_SOURCE_REF=" + tc.ref, "WSLAB_SOURCE_REVISION=" + revision, "WSLAB_SOURCE_STATE=" + tc.state, "WSLAB_SOURCE_CONTENT_DIGEST=sha256:"} {
				if !strings.Contains(string(env), "\n"+want) {
					t.Errorf("build.env lacks %q:\n%s", want, env)
				}
			}
			status(t)
			for _, want := range []string{"loaded WSLAB_SOURCE_REF=" + tc.ref, "loaded WSLAB_SOURCE_REVISION=" + revision, "loaded WSLAB_SOURCE_STATE=" + tc.state} {
				if !strings.Contains(calls(), want+"\n") {
					t.Errorf("a later command did not load %q; docker calls:\n%s", want, calls())
				}
			}
		})
	}
	git("switch", "-q", "fix/wslab-p02-fixture")

	// The Docker daemon is shared by every checkout (WSLAB-P06): a clean
	// image of the same release from another source is refused before any
	// tag moves; the same source, or a dirty image, is not.
	head := git("rev-parse", "HEAD")
	for _, tc := range []struct {
		name, labels string
		refused      bool
	}{
		{"other-clean-source", "refs/heads/main " + head + " clean", true},
		{"same-source", "refs/heads/fix/wslab-p02-fixture " + head + " clean", false},
		{"dirty-image", "refs/heads/main " + head + " dirty", false},
	} {
		t.Run("daemon/"+tc.name, func(t *testing.T) {
			if err := os.RemoveAll(filepath.Join(repo, "artifacts/private/build/releases")); err != nil {
				t.Fatal(err)
			}
			out, err := script([]string{"WSLAB_DOCKER_STUB_LABELS=" + tc.labels}, "build")
			switch {
			case tc.refused && (err == nil || !strings.Contains(out, "from another source")):
				t.Fatalf("build was not refused for daemon labels %q: %v\n%s", tc.labels, err, out)
			case tc.refused && strings.Contains(calls(), "arg build\n"):
				t.Errorf("refused build reached docker build")
			case !tc.refused && err != nil:
				t.Fatalf("build refused for daemon labels %q: %v\n%s", tc.labels, err, out)
			}
		})
	}

	// A retained clean release whose tags still resolve to its retained
	// images is reused without a docker build (BuildKit image IDs are not
	// reproducible); when a tag resolves elsewhere the release is rebuilt
	// and the changed binding is refused.
	t.Run("retained/reused", func(t *testing.T) {
		if err := os.RemoveAll(filepath.Join(repo, "artifacts/private/build/releases")); err != nil {
			t.Fatal(err)
		}
		if out, err := script(nil, "build"); err != nil {
			t.Fatalf("first build failed: %v\n%s", err, out)
		}
		out, err := script(nil, "build")
		if err != nil || !strings.Contains(out, "reusing them, nothing rebuilt") {
			t.Fatalf("retained release was not reused: %v\n%s", err, out)
		}
		if strings.Contains(calls(), "arg build\n") {
			t.Errorf("reused release reached docker build:\n%s", calls())
		}
		env, err := os.ReadFile(buildEnv)
		if err != nil || !strings.Contains(string(env), "\nWSLAB_API_IMAGE_ID=sha256:stub\n") {
			t.Errorf("build.env was not written from the retained release (%v):\n%s", err, env)
		}
	})
	t.Run("retained/moved", func(t *testing.T) {
		releases := filepath.Join(repo, "artifacts/private/build/releases")
		t.Cleanup(func() { _ = os.RemoveAll(releases) })
		kept, err := filepath.Glob(filepath.Join(releases, "*.env"))
		if err != nil || len(kept) != 1 {
			t.Fatalf("want one retained release, got %v (%v)", kept, err)
		}
		data, err := os.ReadFile(kept[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(kept[0], 0o600); err != nil {
			t.Fatal(err)
		}
		moved := strings.Replace(string(data), "WSLAB_WEB_IMAGE_ID=sha256:stub", "WSLAB_WEB_IMAGE_ID=sha256:retained", 1)
		if err := os.WriteFile(kept[0], []byte(moved), 0o444); err != nil {
			t.Fatal(err)
		}
		out, err := script(nil, "build")
		if err == nil || !strings.Contains(out, "retained with different images") {
			t.Fatalf("changed binding was not refused: %v\n%s", err, out)
		}
		if !strings.Contains(calls(), "arg build\n") {
			t.Errorf("a release whose tag moved was reused instead of rebuilt")
		}
	})

	// First boundary: unsupported branch names are refused before any
	// output reaches the shell.
	for i, branch := range []string{"x$(touch${IFS}m1)", "x`touch${IFS}m2`", "x'$(touch${IFS}m3)'", "x;touch${IFS}m4"} {
		marker := []string{"m1", "m2", "m3", "m4"}[i]
		t.Run("source-id/"+marker, func(t *testing.T) {
			git("switch", "-q", "-c", branch, "fix/wslab-p02-fixture")
			out, err := script(nil, "build")
			if executed(marker) {
				t.Errorf("branch %q executed shell code at the source-id boundary (%s created)", branch, marker)
			}
			if err == nil {
				t.Fatalf("build accepted the unsupported branch %q:\n%s", branch, out)
			}
			if !strings.Contains(out, "not supported for builds") {
				t.Errorf("build of %q failed without the source-ref diagnostic:\n%s", branch, out)
			}
			if strings.Contains(calls(), "arg build\n") {
				t.Errorf("build of %q reached docker build", branch)
			}
		})
	}

	// Second boundary: hostile build.env content is read literally, and only
	// the build keys enter the environment.
	load := func(t *testing.T, content string) string {
		t.Helper()
		if err := os.WriteFile(buildEnv, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return status(t)
	}
	for i, value := range []string{"refs/heads/x$(touch${IFS}m5)", "refs/heads/x`touch${IFS}m6`", "refs/heads/x;touch${IFS}m7"} {
		marker := []string{"m5", "m6", "m7"}[i]
		t.Run("build.env/"+marker, func(t *testing.T) {
			out := load(t, "WSLAB_RELEASE_ID=local-fixture\nWSLAB_SOURCE_REF="+value+"\n")
			if executed(marker) {
				t.Errorf("build.env value %q executed shell code when loaded (%s created)", value, marker)
			}
			if !strings.Contains(out, "image wslab-api:local-fixture missing") {
				t.Errorf("value %q was not read up to the image check:\n%s", value, out)
			}
			if !strings.Contains(calls(), "loaded WSLAB_SOURCE_REF="+value+"\n") {
				t.Errorf("value %q was not loaded literally; docker calls:\n%s", value, calls())
			}
		})
	}
	// Only commands that create no container skip the bound-image check
	// (WSLAB-P06); the switch is never inherited from the caller.
	t.Run("build.env/no-create-not-inherited", func(t *testing.T) {
		if err := os.WriteFile(buildEnv, []byte("WSLAB_RELEASE_ID=local-fixture\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := script([]string{"ENV=local-dev", "NO_CREATE=1"}, "up")
		if err == nil || !strings.Contains(out, "image wslab-api:local-fixture missing") {
			t.Fatalf("up with an inherited NO_CREATE skipped the image check: %v\n%s", err, out)
		}
	})
	for _, key := range []string{"BASH_ENV", "PATH", "WSLAB_RELEASE_ID WSLAB_SOURCE_REVISION"} {
		t.Run("build.env/unknown-key/"+strings.ReplaceAll(key, " ", "_"), func(t *testing.T) {
			out := load(t, "WSLAB_RELEASE_ID=local-fixture\n"+key+"=/nonexistent\n")
			if !strings.Contains(out, "unexpected key") {
				t.Errorf("build.env key %q was not rejected:\n%s", key, out)
			}
			if strings.Contains(calls(), "arg image\n") {
				t.Errorf("build.env key %q was accepted up to the image check", key)
			}
		})
	}
}

// copyTrackedTree copies the working-tree content of the tracked files
// (without the evidence archive) into a temporary directory.
func copyTrackedTree(t *testing.T) string {
	t.Helper()
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("not inside a Git checkout")
	}
	root := strings.TrimSpace(string(top))
	list, err := exec.Command("git", "-C", root, "ls-files", "-z", "--", ".", ":(exclude)artifacts").Output()
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	for _, f := range strings.Split(string(list), "\x00") {
		if f == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, f))
		if os.IsNotExist(err) {
			continue // deleted in the working tree
		}
		if err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dst, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, f), data, st.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}
