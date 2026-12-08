package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
)

// candidateRoot holds local candidate inventories (outside every
// environment deletion root; protected from ephemeral teardown).
func candidateRoot() string { return filepath.Join("artifacts", "private", "candidates") }

// candidateCmd: create|verify|accept|revoke|eligible -release R.
func candidateCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("candidate needs a subcommand: create|verify|accept|revoke|eligible")
	}
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("candidate "+sub, flag.ExitOnError)
	rel := fs.String("release", "", "release id")
	dirFlag := fs.String("dir", "", "eligible: inventory directory to check (default: the release's)")
	staging := fs.String("staging", "", "accept: staging environment id")
	inc := fs.Int("incarnation", 0, "accept: staging incarnation")
	result := fs.String("result", "", "accept: passed|failed")
	checks := fs.Int("checks", 0, "accept: number of passed acceptance checks")
	evidence := fs.String("evidence", "", "accept: retained evidence location")
	reason := fs.String("reason", "", "revoke: reason")
	mainSchema := fs.String("main-schema", "", "eligible: schema version of main's current release")
	_ = fs.Parse(args)
	dir, err := lifecycle.CandidatePath(candidateRoot(), *rel)
	if err != nil {
		return err
	}
	build, err := lifecycle.LoadBuild(filepath.Join("artifacts", "private", "build", "releases", *rel+".env"))
	if err != nil && sub != "eligible" {
		return fmt.Errorf("release %s has no retained build binding: %w", *rel, err)
	}
	switch sub {
	case "create":
		return candidateCreate(dir, build)
	case "verify":
		c, err := lifecycle.VerifyCandidate(dir, build)
		if err != nil {
			return fmt.Errorf("%w: %v", lifecycle.ErrRejected, err)
		}
		b, _ := json.MarshalIndent(c, "", "  ")
		fmt.Println(string(b))
		return nil
	case "accept":
		c, err := lifecycle.VerifyCandidate(dir, build)
		if err != nil {
			return fmt.Errorf("%w: %v", lifecycle.ErrRejected, err)
		}
		if *staging == "" || *inc < 1 || (*result != "passed" && *result != "failed") || *evidence == "" {
			return errors.New("accept needs -staging, -incarnation, -result passed|failed, -checks and -evidence")
		}
		a := lifecycle.Acceptance{Schema: "rdv2.candidate-acceptance/v1", ReleaseID: c.ReleaseID, Staging: *staging, Incarnation: *inc,
			Result: *result, Versions: c.Versions, Evidence: *evidence, Checks: *checks, At: time.Now().UTC()}
		return writeOnce(filepath.Join(dir, "acceptance.json"), a)
	case "revoke":
		if *reason == "" {
			return errors.New("revoke needs -reason")
		}
		return os.WriteFile(filepath.Join(dir, "REVOKED"), []byte(time.Now().UTC().Format(time.RFC3339)+" "+*reason+"\n"), 0o400)
	case "eligible":
		d := dir
		if *dirFlag != "" {
			d = *dirFlag
		}
		c, err := lifecycle.LoadCandidate(d)
		if err != nil {
			return fmt.Errorf("%w: %v", lifecycle.ErrRejected, err)
		}
		if err := lifecycle.Eligible(d, c, *mainSchema); err != nil {
			return fmt.Errorf("%w: %v", lifecycle.ErrRejected, err)
		}
		fmt.Printf("candidate %s eligible for promotion\n", c.ReleaseID)
		return nil
	}
	return fmt.Errorf("unknown candidate subcommand %q", sub)
}

func writeOnce(path string, v any) error {
	b, _ := json.MarshalIndent(v, "", "  ")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400) //nolint:gosec // ledger-owned path
	if err != nil {
		return fmt.Errorf("%s is written once: %w", filepath.Base(path), err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// candidateCreate exports the release's four images as local OCI layouts
// (docker save; no registry) and writes the inventory once. Only a clean
// main-source build qualifies (ref refs/heads/main, or detached in CI).
func candidateCreate(dir string, b *lifecycle.Build) error {
	if b.SourceState != "clean" || (b.SourceRef != lifecycle.MainRef && b.SourceRef != "detached") {
		return fmt.Errorf("%w: a candidate needs a clean main-source build (got %s %s)", lifecycle.ErrRejected, b.SourceState, b.SourceRef)
	}
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%w: candidate %s already exists; it is never rebuilt or replaced", lifecycle.ErrRejected, b.ReleaseID)
	}
	tmp := dir + ".partial"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Join(tmp, "oci"), 0o700); err != nil {
		return err
	}
	cv, sv, err := compatibility()
	if err != nil {
		return err
	}
	key, _, _, err := repositoryIdentity()
	if err != nil {
		return err
	}
	c := lifecycle.CandidateInventory{
		Schema: lifecycle.CandidateSchema, ReleaseID: b.ReleaseID, Publishable: false,
		Note: "local rehearsal inventory: OCI digests from local layouts (docker save), not registry publication",
		Source: lifecycle.CandidateSource{RepositoryKey: key, Ref: b.SourceRef, Revision: b.SourceRevision, State: b.SourceState,
			ContentDigest: b.ContentDigest},
		Versions: lifecycle.CandidateVersions{Contract: cv, Schema: sv},
		Build: map[string]string{"builtAt": b.BuiltAt, "goVersion": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH,
			"docker": strings.TrimSpace(out("docker", "version", "-f", "{{.Server.Version}}")), "inputFiles": b.FileCount},
		CreatedAt: time.Now().UTC(),
	}
	for _, comp := range []struct{ name, id string }{{"api", b.APIImage}, {"web", b.WebImage}, {"entry", b.EntryImage}, {"worker", b.WorkerImage}} {
		tag := "rdv2-" + comp.name + ":" + b.ReleaseID
		if got := strings.TrimSpace(out("docker", "image", "inspect", "-f", "{{.Id}}", tag)); got != comp.id {
			return fmt.Errorf("%w: %s is %q, not the bound %s", lifecycle.ErrRejected, tag, got, comp.id)
		}
		layout := filepath.Join(tmp, "oci", comp.name)
		if err := os.MkdirAll(layout, 0o700); err != nil {
			return err
		}
		cmd := exec.Command("sh", "-c", `docker save "$1" | tar -x -C "$2"`, "_", tag, layout) //nolint:gosec // fixed command, validated tag
		if msg, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("export %s: %v %s", tag, err, msg)
		}
		cc, err := describeLayout(layout, comp.name, tag, comp.id)
		if err != nil {
			return err
		}
		c.Components = append(c.Components, cc)
		if comp.name == "worker" {
			d := cc
			d.Name, d.Entrypoint = "dispatcher", "/usr/local/bin/dispatcher (worker image, other entrypoint)"
			c.Components = append(c.Components, d)
		}
	}
	data, _ := json.MarshalIndent(&c, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "candidate.json"), append(data, '\n'), 0o400); err != nil {
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	if _, err := lifecycle.VerifyCandidate(dir, b); err != nil {
		return fmt.Errorf("fresh candidate does not verify: %w", err)
	}
	fmt.Println(string(data))
	return nil
}

// describeLayout reads the exported layout's index chain for the host
// platform's manifest.
func describeLayout(layout, name, tag, imageID string) (lifecycle.CandidateComponent, error) {
	var top struct {
		Manifests []struct{ Digest string } `json:"manifests"`
	}
	if err := readJSONFile(filepath.Join(layout, "index.json"), &top); err != nil || len(top.Manifests) != 1 {
		return lifecycle.CandidateComponent{}, fmt.Errorf("%s: unexpected layout index", tag)
	}
	idxDigest := top.Manifests[0].Digest
	var idx struct {
		Manifests []struct {
			Digest   string            `json:"digest"`
			Platform map[string]string `json:"platform"`
		} `json:"manifests"`
	}
	if err := readJSONFile(filepath.Join(layout, "blobs", "sha256", strings.TrimPrefix(idxDigest, "sha256:")), &idx); err != nil {
		return lifecycle.CandidateComponent{}, err
	}
	for _, m := range idx.Manifests {
		if m.Platform["os"] != runtime.GOOS || m.Platform["architecture"] != runtime.GOARCH {
			continue
		}
		var man struct {
			Config struct{ Digest string } `json:"config"`
		}
		if err := readJSONFile(filepath.Join(layout, "blobs", "sha256", strings.TrimPrefix(m.Digest, "sha256:")), &man); err != nil {
			return lifecycle.CandidateComponent{}, err
		}
		return lifecycle.CandidateComponent{Name: name, Tag: tag, DockerImageID: imageID, OCIIndexDigest: idxDigest,
			ManifestDigest: m.Digest, ConfigDigest: man.Config.Digest, Layout: "oci/" + name}, nil
	}
	return lifecycle.CandidateComponent{}, fmt.Errorf("%s: no %s/%s manifest in the layout", tag, runtime.GOOS, runtime.GOARCH)
}

func readJSONFile(path string, v any) error {
	b, err := os.ReadFile(path) //nolint:gosec // candidate-owned path
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func out(name string, args ...string) string {
	b, _ := exec.Command(name, args...).Output() //nolint:gosec // fixed tools
	return string(b)
}
