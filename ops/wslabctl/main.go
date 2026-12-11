// Command wslabctl is the small Go helper behind the Makefile: it validates
// environment/deployment/release records, derives environment IDs, computes
// source identity and renders non-secret runtime variables for Compose.
// It makes no network or cloud calls.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/guiofsaints/wslab/internal/platform/deployment"
	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
	"github.com/guiofsaints/wslab/internal/platform/release"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "validate-env":
		err = each(os.Args[2:], func(p string) error { _, e := environment.Load(p); return e })
	case "validate-deploy":
		err = each(os.Args[2:], func(p string) error { _, e := deployment.Load(p); return e })
	case "validate-release":
		err = each(os.Args[2:], func(p string) error { _, e := release.Load(p); return e })
	case "publication-ready":
		err = publicationReady(os.Args[2:])
	case "preview-ready":
		err = previewReady(os.Args[2:])
	case "scan-result":
		err = scanResult(os.Args[2:])
	case "env-id":
		err = envID(os.Args[2:])
	case "runtime-env":
		err = runtimeEnv(os.Args[2:])
	case "source-id":
		err = sourceID(os.Args[2:])
	case "lifecycle":
		err = lifecycleCmd(os.Args[2:])
	case "candidate":
		err = candidateCmd(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wslabctl:", err)
		switch {
		case errors.Is(err, lifecycle.ErrAdmission):
			os.Exit(75) // refused by the finite admission: retry later
		case errors.Is(err, lifecycle.ErrRejected):
			os.Exit(4) // recorded rejection
		}
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: wslabctl <command>
  validate-env FILE...       validate environment records
  validate-deploy FILE...    validate proposed deployment policies
  validate-release FILE...   validate release descriptors
  publication-ready -repository-key K -registry R FILE   a published candidate of that repository and registry
  preview-ready -repository-key K -registry R FILE      a published branch preview (never promotable)
  scan-result FILE           summarize a Grype JSON image report under the publication policy (exit 1 if it blocks)
  env-id -repository-key K -ref R   derive a preview environment ID
  runtime-env FILE           print non-secret Compose variables for a runnable record
  source-id [-manifest F]    print source revision/ref/state/content digest
  lifecycle apply -event F [-ttl D -grace D]   apply one trusted lifecycle event (exit 4 rejected, 75 admission)
  lifecycle resume [-id ID]                    complete pending operations
  lifecycle expire [-loop -interval D]         expiry runner (persisted deadlines)
  lifecycle teardown -id ID [-reason R]        guarded teardown of an owned preview/staging
  lifecycle teardown-plan -id ID               read-only deletion/retention plan
  lifecycle status [-id ID] | resolve -id ID | ports -id ID [-lookup|-release] | admit -project P`)
	os.Exit(2)
}

// publicationReady checks one descriptor against the repository and the
// registry a published candidate must name (the callers read both from the
// target lock).
func publicationReady(args []string) error {
	fs := flag.NewFlagSet("publication-ready", flag.ContinueOnError)
	key := fs.String("repository-key", "", "immutable key of the publishing repository (github:<id>)")
	registry := fs.String("registry", "", "image path prefix of the publication registry, ending in /")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *key == "" || *registry == "" || fs.NArg() != 1 {
		return errors.New("publication-ready needs -repository-key, -registry and one descriptor file")
	}
	d, err := release.Load(fs.Arg(0))
	if err != nil {
		return fmt.Errorf("%s: %w", fs.Arg(0), err)
	}
	if err := d.CheckPublication(*key, *registry); err != nil {
		return fmt.Errorf("%s is not a published candidate of %s in %s: %w", fs.Arg(0), *key, *registry, err)
	}
	fmt.Println("publication-ready:", fs.Arg(0))
	return nil
}

// previewReady checks one branch preview descriptor against the repository
// and the preview registry (WSLAB-P08, ADR-0015 A5).
func previewReady(args []string) error {
	fs := flag.NewFlagSet("preview-ready", flag.ContinueOnError)
	key := fs.String("repository-key", "", "immutable key of the publishing repository (github:<id>)")
	registry := fs.String("registry", "", "image path prefix of the preview registry, ending in /")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *key == "" || *registry == "" || fs.NArg() != 1 {
		return errors.New("preview-ready needs -repository-key, -registry and one descriptor file")
	}
	d, err := release.Load(fs.Arg(0))
	if err != nil {
		return fmt.Errorf("%s: %w", fs.Arg(0), err)
	}
	if err := d.CheckPreview(*key, *registry); err != nil {
		return fmt.Errorf("%s is not a published preview of %s in %s: %w", fs.Arg(0), *key, *registry, err)
	}
	fmt.Println("preview-ready:", fs.Arg(0))
	return nil
}

// scanResult prints the per-image scan record of one Grype JSON report as
// key=value lines (stdout) and every finding as a table (stderr), and fails
// when the publication policy blocks on a finding.
func scanResult(args []string) error {
	if len(args) != 1 {
		return errors.New("scan-result needs exactly one Grype JSON report")
	}
	data, err := os.ReadFile(args[0]) //nolint:gosec // operator-selected path
	if err != nil {
		return err
	}
	r, err := release.SummarizeScan(data)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	s := r.Scan
	fmt.Printf("critical=%d\nhigh=%d\nmedium=%d\nlow=%d\nnegligible=%d\nunknown=%d\nblocking=%d\nreport=%s\ndatabaseSchema=%s\ndatabaseBuilt=%s\n",
		s.Critical, s.High, s.Medium, s.Low, s.Negligible, s.Unknown, s.Blocking, s.Report, r.DatabaseSchema, r.DatabaseBuilt)
	for _, f := range r.Findings {
		mark := "residual"
		if f.Blocking {
			mark = "BLOCKING"
		}
		kev := ""
		if f.KnownExploited {
			kev = " known-exploited"
		}
		fmt.Fprintf(os.Stderr, "%-8s %-10s %-22s %s %s %s fix=%s %v%s\n", mark, f.Severity, f.ID, f.Type, f.Package, f.Version, f.FixState, f.FixedIn, kev)
	}
	if s.Blocking > 0 {
		return fmt.Errorf("%s: %d blocking findings under %s", args[0], s.Blocking, release.ScanPolicy)
	}
	return nil
}

func each(paths []string, fn func(string) error) error {
	if len(paths) == 0 {
		return errors.New("no files given")
	}
	var errs []error
	for _, p := range paths {
		if err := fn(p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
		} else {
			fmt.Println("valid:", p)
		}
	}
	return errors.Join(errs...)
}

func envID(args []string) error {
	fs := flag.NewFlagSet("env-id", flag.ExitOnError)
	key := fs.String("repository-key", "", "immutable repository key, e.g. github:1485075807")
	ref := fs.String("ref", "", "git ref, e.g. refs/heads/feature/x or refs/pull/42/head")
	_ = fs.Parse(args)
	id, err := environment.PreviewID(*key, *ref)
	if err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

// runtimeEnv prints variables consumed by platform/local/compose.yaml. Values
// come from the validated record so Compose and the API share one source.
func runtimeEnv(args []string) error {
	if len(args) != 1 {
		return errors.New("runtime-env needs exactly one record")
	}
	r, err := environment.Load(args[0])
	if err != nil {
		return err
	}
	if err := r.Runnable(); err != nil {
		return err
	}
	if r.Runtime.Target != "local" {
		return errors.New("only local records can be started by Compose")
	}
	ref := func(k string) string {
		v := r.Isolation.Database.SecretRefs[k]
		p, ok := strings.CutPrefix(v, "file:")
		if !ok {
			return ""
		}
		return p
	}
	vars := [][2]string{
		{"COMPOSE_PROJECT_NAME", r.Runtime.ComposeProject},
		{"WSLAB_ENV_ID", r.ID},
		{"WSLAB_ENV_KIND", string(r.Kind)},
		{"WSLAB_RUNTIME_TARGET", r.Runtime.Target},
		{"WSLAB_CONFIG_VERSION", r.ConfigVersion},
		{"WSLAB_DB_NAME", r.Isolation.Database.Name},
		{"WSLAB_DB_RUNTIME_USER", r.Isolation.Database.RuntimePrincipal},
		{"WSLAB_DB_MIGRATOR_USER", r.Isolation.Database.MigrationPrincipal},
		{"WSLAB_SECRET_RUNTIME_PASSWORD", ref("runtimePassword")},
		{"WSLAB_SECRET_MIGRATOR_PASSWORD", ref("migrationPassword")},
		{"WSLAB_SERVICE_NAMESPACE", r.Observability.ServiceNamespace},
		{"WSLAB_DEPLOYMENT_TIER", r.Observability.DeploymentTier},
		{"WSLAB_OTLP_ENDPOINT", r.Observability.OTLPEndpointRef},
		{"WSLAB_IDENTITY_REALM", r.Isolation.Identity.Realm},
		{"WSLAB_IDENTITY_CLIENT_ID", r.Isolation.Identity.BrowserClientID},
		{"WSLAB_IDENTITY_AUDIENCE", r.Isolation.Identity.APIAudience},
		{"WSLAB_IDENTITY_ISSUER", r.Isolation.Identity.Issuer},
		{"WSLAB_IDENTITY_DB_NAME", r.Isolation.Identity.Database},
		{"WSLAB_IDENTITY_DB_USER", r.Isolation.Identity.DatabasePrincipal},
		{"WSLAB_WORKFLOW_NAMESPACE", r.Isolation.Workflow.Namespace},
		{"WSLAB_WORKFLOW_TASK_QUEUE", r.Isolation.Workflow.TaskQueue},
		{"WSLAB_WORKFLOW_FRONTEND", r.Isolation.Workflow.Frontend},
		{"WSLAB_WORKFLOW_RETENTION", fmt.Sprintf("%dh", r.Isolation.Workflow.RetentionHours)},
		{"WSLAB_MODEL_PROVIDER", r.Model.Provider},
	}
	for _, kv := range vars {
		if kv[1] == "" {
			return fmt.Errorf("%s resolved empty", kv[0])
		}
		fmt.Printf("%s=%s\n", kv[0], kv[1])
	}
	return nil
}

// excluded paths never contribute to source identity: retained evidence,
// private material and generated/dependency outputs are not build inputs.
var excluded = []string{"artifacts/", ".git/"}

func sourceID(args []string) error {
	fs := flag.NewFlagSet("source-id", flag.ExitOnError)
	manifest := fs.String("manifest", "", "write the included-input manifest to this file")
	_ = fs.Parse(args)

	ref, err := sourceRef()
	if err != nil {
		return err
	}
	revision, state := "", "unborn"
	if out, err := git("rev-parse", "--verify", "-q", "HEAD"); err == nil {
		revision = strings.TrimSpace(out)
		status, err := git("status", "--porcelain", "--untracked-files=all", "--", ".", ":(exclude)artifacts")
		if err != nil {
			return err
		}
		state = "clean"
		if strings.TrimSpace(status) != "" {
			state = "dirty"
		}
	}
	list, err := git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	var files []string
	for _, f := range strings.Split(list, "\x00") {
		if f == "" || hasExcludedPrefix(f) {
			continue
		}
		if st, err := os.Lstat(f); err != nil || !st.Mode().IsRegular() {
			continue // deleted in the working tree, or not a regular file
		}
		files = append(files, f)
	}
	sort.Strings(files)
	files = dedupe(files)
	var buf bytes.Buffer
	for _, f := range files {
		h, err := hashFile(f)
		if err != nil {
			return err
		}
		fmt.Fprintf(&buf, "%s  %s\n", h, f)
	}
	sum := sha256.Sum256(buf.Bytes())
	digest := "sha256:" + hex.EncodeToString(sum[:])
	if *manifest != "" {
		if err := os.WriteFile(*manifest, buf.Bytes(), 0o644); err != nil { //nolint:gosec // non-secret manifest
			return err
		}
	}
	fmt.Printf("SOURCE_REVISION=%s\nSOURCE_REF=%s\nSOURCE_STATE=%s\nSOURCE_CONTENT_DIGEST=%s\nSOURCE_FILE_COUNT=%d\n", revision, ref, state, digest, len(files))
	return nil
}

// sourceRef reports the ref the build is made from: the checked-out branch
// as refs/heads/<name> (also before its first commit), or "detached" when
// HEAD names a commit but no branch, as in a CI checkout of an exact SHA.
// It never infers a branch from the commit, so a build is not attributed to
// main (or any other branch) merely because that branch contains the commit.
// A branch name outside safeRef is refused: Git accepts names with shell
// syntax ($, `, quotes, ;) that WSLAB branches never use, and the ref is
// written into labels, logs and build.env.
func sourceRef() (string, error) {
	out, err := git("symbolic-ref", "-q", "HEAD")
	if err != nil {
		return "detached", nil
	}
	ref := strings.TrimSpace(out)
	if !safeRef.MatchString(ref) {
		return "", fmt.Errorf("branch %q is not supported for builds: use only letters, digits and . _ / - (CONTRIBUTING.md)", strings.TrimPrefix(ref, "refs/heads/"))
	}
	return ref, nil
}

var safeRef = regexp.MustCompile(`^refs/heads/[A-Za-z0-9._/-]+$`)

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = io.Discard
	err := cmd.Run()
	return out.String(), err
}

func hasExcludedPrefix(f string) bool {
	for _, p := range excluded {
		if strings.HasPrefix(f, p) {
			return true
		}
	}
	return false
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // repository-relative path from git
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
