// Command wslabinfra applies the WSLAB cloud-study guards (ADR-0015). It never
// calls a cloud API: ops/gcp/infra.sh passes the identity observed by the
// operator's gcloud and the JSON of a saved OpenTofu plan.
//
//	wslabinfra env             -lock F        print the lock as shell-safe KEY=value lines
//	wslabinfra guard           -lock F -account A -project-id P -project-number N
//	wslabinfra tfvars          -lock F -iap-admin user:a@b[,user:c@d] -out FILE
//	wslabinfra check-plan      -lock F -plan PLAN.json [-inventory INV.json] [-allow-update]
//	wslabinfra check-destroy   -lock F -plan PLAN.json -inventory INV.json
//	wslabinfra check-unprotect -lock F -plan PLAN.json
//	wslabinfra ledger          -lock F -op show|init|reserve|releasing [-env ID -kind K -incarnation N]
//	wslabinfra realm           -lock F -realm-file FILE   print the realm login settings for identity-admin.sh
//	wslabinfra evidence        -lock F -manifest FILE -checks FILE   account an acceptance run's results against its manifest
//	                          [-releases FILE [-exclude-gate G]]    hold every remote check to the run that observed it
//
// Exit status: 0 done, 75 an admission request is queued (no free slot,
// retry later), 1 anything else.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/cloud"
	"github.com/guiofsaints/wslab/internal/platform/deployment"
	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wslabinfra:", err)
		if errors.Is(err, cloud.ErrQueued) {
			os.Exit(75)
		}
		os.Exit(1)
	}
}

const usage = "usage: wslabinfra env|guard|tfvars|check-plan|check-destroy|check-unprotect|ledger|lifecycle|realm|evidence|preview-id -lock <file> [flags]"

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	lockPath := fs.String("lock", "", "target lock")
	account := fs.String("account", "", "active gcloud account")
	projectID := fs.String("project-id", "", "observed project ID")
	projectNumber := fs.String("project-number", "", "observed project number")
	iap := fs.String("iap-admin", "", "comma-separated user: principals")
	out := fs.String("out", "", "output file")
	planPath := fs.String("plan", "", "tofu show -json output")
	invPath := fs.String("inventory", "", "before-inventory JSON")
	allowUpdate := fs.Bool("allow-update", false, "permit reviewed in-place updates")
	op := fs.String("op", "show", "ledger: show|init|reserve|releasing|release (restore slots)")
	envID := fs.String("env", "", "ledger: environment id")
	kind := fs.String("kind", "", "ledger: main|preview|staging|restore")
	incarnation := fs.Int("incarnation", 0, "ledger: environment incarnation")
	profile := fs.String("profile", "config/cloud/gcp-study-capacity.yaml", "ledger: capacity profile (slots)")
	realmFile := fs.String("realm-file", "platform/gcp-study/components/identity/realm.yaml", "realm: operator realm ConfigMap")
	manifestPath := fs.String("manifest", "", "evidence: required checks (e.g. ops/evidence/p08/manifest.txt)")
	ref := fs.String("ref", "", "preview-id, lifecycle: git ref, e.g. refs/heads/feature/x")
	revision := fs.String("revision", "", "lifecycle: 40-hex source revision")
	release := fs.String("release", "", "lifecycle adopt: page-<12 hex>; event: the bound release (main-|preview-<12 hex>)")
	descriptor := fs.String("descriptor", "", "lifecycle bind: published release descriptor")
	generation := fs.Int("generation", 0, "lifecycle event push: the generation the update is based on")
	ttl := fs.Duration("ttl", 0, "lifecycle event creating an incarnation: a shorter test TTL, recorded in its state (with -grace)")
	grace := fs.Duration("grace", 0, "lifecycle event creating an incarnation: a shorter test grace, recorded in its state (with -ttl)")
	eventType := fs.String("type", "", "lifecycle event: open|push|close|merge|branch_delete|reopen|candidate|dispose")
	eventID := fs.String("event", "", "lifecycle close|dispose: event id")
	result := fs.String("result", "", "lifecycle accept: passed|failed")
	evidenceRef := fs.String("evidence", "", "lifecycle accept: where the staging judgement's evidence lives")
	kubeServer := fs.String("kube-server", "", "lifecycle: https URL of the cluster's control plane")
	kubeCA := fs.String("kube-ca", "", "lifecycle: PEM file of the control plane's CA when it is not publicly trusted")
	ledgerDir := fs.String("ledger-dir", "artifacts/private/gcp/lifecycle", "lifecycle: operator ledger directory")
	checksPath := fs.String("checks", "", "evidence: results (checks.tsv), artifacts relative to its directory")
	releasesPath := fs.String("releases", "", "evidence (P08): releases under acceptance; enables the run-bound accounting")
	excludeGate := fs.String("exclude-gate", "", "evidence (P08): a gate left out, e.g. P08-A30 before the owner's approval")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *lockPath == "" || fs.NArg() > 0 {
		return errors.New(usage)
	}
	lock, err := cloud.LoadTargetLock(*lockPath)
	if err != nil {
		return err
	}
	switch args[0] {
	case "env":
		for _, kv := range [][2]string{
			{"WSLAB_PROJECT_ID", lock.ProjectID}, {"WSLAB_PROJECT_NUMBER", lock.ProjectNumber},
			{"WSLAB_OPERATOR", lock.OperatorAccount}, {"WSLAB_REGION", lock.Region}, {"WSLAB_ZONE", lock.Zone},
			{"WSLAB_OWNER_TOKEN", lock.StudyOwnerToken}, {"WSLAB_STATE_BUCKET", lock.StateBucket},
			{"WSLAB_STATE_PREFIX", lock.StatePrefix}, {"WSLAB_DNS_ZONE", lock.DNSZone}, {"WSLAB_REPOSITORY", lock.Repository},
			{"WSLAB_REPOSITORY_ID", strings.TrimPrefix(lock.RepositoryKey, "github:")}, {"WSLAB_REPOSITORY_OWNER_ID", lock.RepositoryOwnerID},
		} {
			fmt.Printf("%s=%s\n", kv[0], kv[1])
		}
		return nil
	case "guard":
		if err := lock.Guard(cloud.Observed{Account: *account, ProjectID: *projectID, ProjectNumber: *projectNumber}); err != nil {
			return fmt.Errorf("target refused before any mutation: %w", err)
		}
		fmt.Printf("target ok: %s (%s) as %s\n", lock.ProjectID, lock.ProjectNumber, lock.OperatorAccount)
		return nil
	case "tfvars":
		if *out == "" || *iap == "" {
			return errors.New("tfvars needs -out and -iap-admin")
		}
		vars := map[string]any{
			"project_id":          lock.ProjectID,
			"project_number":      lock.ProjectNumber,
			"region":              lock.Region,
			"zone":                lock.Zone,
			"study_owner_token":   lock.StudyOwnerToken,
			"repository_id":       strings.TrimPrefix(lock.RepositoryKey, "github:"),
			"repository_owner_id": lock.RepositoryOwnerID,
			"repository":          lock.Repository,
			"dns_zone":            lock.DNSZone,
			"iap_admin_members":   strings.Split(*iap, ","),
		}
		raw, _ := json.MarshalIndent(vars, "", "  ")
		return os.WriteFile(*out, append(raw, '\n'), 0o600)
	case "realm":
		login, err := cloud.LoadRealmLogin(*realmFile)
		if err != nil {
			return err
		}
		fmt.Println(strings.Join(login.Lines(), "\n"))
		return nil
	case "evidence":
		return evidence(*manifestPath, *checksPath, *releasesPath, *excludeGate)
	case "preview-id":
		id, err := environment.PreviewID(lock.RepositoryKey, *ref)
		if err != nil {
			return err
		}
		fmt.Println(id)
		return nil
	case "ledger":
		return ledger(lock, *op, *profile, cloud.Reservation{EnvID: *envID, Kind: *kind, Incarnation: *incarnation, State: "active"})
	case "lifecycle":
		return lifecycleCmd(lock, lifecycleArgs{op: *op, id: *envID, kind: *kind, ref: *ref, revision: *revision, release: *release,
			descriptor: *descriptor, typ: *eventType, generation: *generation, ttl: *ttl, grace: *grace, result: *result, evidence: *evidenceRef,
			event: *eventID, server: *kubeServer, ca: *kubeCA, dir: *ledgerDir, profile: *profile})
	case "check-plan", "check-destroy", "check-unprotect":
		raw, err := os.ReadFile(*planPath)
		if err != nil {
			return err
		}
		plan, err := cloud.ParsePlan(raw)
		if err != nil {
			return fmt.Errorf("plan JSON: %w", err)
		}
		inv := cloud.Inventory{}
		if *invPath != "" {
			b, err := os.ReadFile(*invPath)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(b, &inv); err != nil {
				return fmt.Errorf("inventory JSON: %w", err)
			}
		}
		counts := map[string]int{}
		for _, rc := range plan.ResourceChanges {
			if rc.Mode != "data" {
				counts[strings.Join(rc.Change.Actions, ",")]++
			}
		}
		fmt.Printf("plan actions: %v\n", counts)
		var v []string
		switch args[0] {
		case "check-plan":
			v = cloud.CheckPlan(lock, plan, inv, *allowUpdate)
		case "check-destroy":
			v = cloud.CheckDestroyPlan(lock, plan, inv)
		default:
			v = cloud.CheckUnprotectPlan(lock, plan)
		}
		if len(v) > 0 {
			for _, line := range v {
				fmt.Fprintln(os.Stderr, "violation:", line)
			}
			return fmt.Errorf("%d plan policy violation(s); do not apply", len(v))
		}
		fmt.Println(args[0] + " policy: ok")
		return nil
	}
	return errors.New(usage)
}

// evidence accounts a result file against the required-check manifest. Only
// a run in which every required check passed, or is justified as not
// applicable, succeeds; a partial run prints its verdict and fails. With a
// releases file (P08) every passed remote check is also held to its run.
func evidence(manifestPath, checksPath, releasesPath, excludeGate string) error {
	if manifestPath == "" || checksPath == "" {
		return errors.New("evidence: -manifest and -checks are required")
	}
	m, err := os.Open(manifestPath) //nolint:gosec // operator-selected path
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	c, err := os.Open(checksPath) //nolint:gosec // operator-selected path
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var v cloud.EvidenceVerdict
	if releasesPath == "" {
		v, err = cloud.VerifyEvidence(m, c, filepath.Dir(checksPath))
	} else {
		v, err = runEvidence(m, c, filepath.Dir(checksPath), releasesPath, excludeGate)
	}
	if err != nil {
		return err
	}
	for _, p := range v.Problems {
		fmt.Println("problem:", p)
	}
	fmt.Println(v)
	if !v.Complete() {
		return errors.New("the evidence does not close the gate")
	}
	return nil
}

func runEvidence(m, c io.Reader, root, releasesPath, excludeGate string) (cloud.EvidenceVerdict, error) {
	r, err := os.Open(releasesPath) //nolint:gosec // operator-selected path
	if err != nil {
		return cloud.EvidenceVerdict{}, err
	}
	defer func() { _ = r.Close() }()
	rel, err := cloud.ParseReleaseFacts(r)
	if err != nil {
		return cloud.EvidenceVerdict{}, err
	}
	pol := cloud.RunPolicy{Releases: rel, Remote: map[string]bool{"cloud": true, "public": true, "github": true}}
	if excludeGate != "" {
		pol.ExcludeGates = map[string]bool{excludeGate: true}
	}
	return cloud.VerifyRunEvidence(m, c, root, pol)
}

// ledger operates the durable admission ledger object
// gs://wslab-<projectNumber>-backups/control/admission-ledger.json with the
// caller's short-lived token (GOOGLE_OAUTH_ACCESS_TOKEN). Release needs
// verified cleanup and belongs to the lifecycle teardown path (P08), not
// to this operator command.
func ledger(lock cloud.TargetLock, op, profilePath string, r cloud.Reservation) error {
	store := cloud.GCSLedgerStore{
		Bucket: "wslab-" + lock.ProjectNumber + "-backups", Object: "control/admission-ledger.json",
		Token: func() (string, error) {
			t := os.Getenv("GOOGLE_OAUTH_ACCESS_TOKEN")
			if t == "" {
				return "", errors.New("GOOGLE_OAUTH_ACCESS_TOKEN is not set")
			}
			return t, nil
		},
	}
	switch op {
	case "show":
		l, gen, err := store.Read()
		if err != nil {
			return err
		}
		raw, _ := json.MarshalIndent(l, "", "  ")
		fmt.Printf("generation %d\n%s\n", gen, raw)
		return nil
	case "init", "reserve":
		// Slots come from a profile whose worst case is sized for exactly
		// those slots and fits the node (LoadCapacityProfile, Fits).
		p, err := cloud.LoadCapacityProfile(profilePath)
		if err != nil {
			return err
		}
		if err := p.Fits(); err != nil {
			return err
		}
		if op == "init" {
			return cloud.Init(store, p.Policy.Slots, time.Now().UTC())
		}
		r.Since = time.Now().UTC()
		return cloud.Update(store, func(l cloud.ReservationLedger) (cloud.ReservationLedger, bool, error) {
			return cloud.Reserve(l, p.Policy.Slots, r)
		})
	case "releasing":
		return cloud.Update(store, func(l cloud.ReservationLedger) (cloud.ReservationLedger, bool, error) {
			next, err := cloud.MarkReleasing(l, r.EnvID, r.Incarnation)
			return next, err == nil, err
		})
	case "release":
		return cloud.Update(store, func(l cloud.ReservationLedger) (cloud.ReservationLedger, bool, error) {
			next, err := releaseRestore(l, r.EnvID, r.Incarnation)
			return next, err == nil, err
		})
	}
	return fmt.Errorf("unknown ledger op %q", op)
}

// releaseRestore frees a restore slot that its restore check marked
// releasing after its listings showed the target namespace, claims and
// volumes gone (ops/gcp/cloud-recovery.sh). The engine releases preview and
// staging slots itself after its own verified teardown, so this op refuses
// every other kind.
func releaseRestore(l cloud.ReservationLedger, id string, incarnation int) (cloud.ReservationLedger, error) {
	for _, x := range l.Reservations {
		if x.EnvID == id && x.Incarnation == incarnation {
			if x.Kind != "restore" {
				return l, fmt.Errorf("%s is a %s reservation: only the lifecycle engine releases it", id, x.Kind)
			}
			return cloud.Release(l, id, incarnation, true)
		}
	}
	return l, fmt.Errorf("no reservation of %s incarnation %d", id, incarnation)
}

type lifecycleArgs struct {
	op, id, kind, ref, revision, release, event, server, ca, dir, profile string
	descriptor, typ, result, evidence                                     string
	generation                                                            int
	ttl, grace                                                            time.Duration
}

// testPolicy validates an explicit test TTL and grace for an event that
// creates an incarnation (WSLAB-P08 T08.3): both are set together, only on
// open, reopen or candidate, at least ten and one minutes, and never longer
// than the kind's policy; the engine records them in the incarnation's
// state, and the actual expiry runner applies them. Zero keeps the policy.
func testPolicy(typ lifecycle.EventType, ttl, grace time.Duration) error {
	if ttl == 0 && grace == 0 {
		return nil
	}
	var kind environment.Kind
	switch typ {
	case lifecycle.Open, lifecycle.Reopen:
		kind = environment.KindPreview
	case lifecycle.Candidate:
		kind = environment.KindStaging
	default:
		return fmt.Errorf("-ttl/-grace apply only to an event that creates an incarnation (open, reopen, candidate), not %q", typ)
	}
	def := lifecycle.Defaults[kind]
	switch {
	case ttl < 10*time.Minute || grace < time.Minute:
		return fmt.Errorf("test TTL %s / grace %s: at least 10m and 1m", ttl, grace)
	case ttl > def.TTL || grace > def.Grace:
		return fmt.Errorf("test TTL %s / grace %s exceed the %s policy (%s / %s)", ttl, grace, kind, def.TTL, def.Grace)
	}
	return nil
}

// lifecycleCmd runs the lifecycle engine for cloud page environments with
// the operator's short-lived token (GOOGLE_OAUTH_ACCESS_TOKEN): the file
// ledger in -ledger-dir is the single writer's state, the admission ledger
// and the retained evidence live in the study's backups bucket.
//
//	admit    -env <id> -kind preview|staging   (reserve the next incarnation's slot before creating)
//	adopt    -env <id> -kind preview|staging -ref <ref> -revision <sha> -release page-<12 hex>
//	close    -ref <preview ref> -event <id>      (preview teardown)
//	dispose  -revision <main sha> -event <id>    (staging teardown)
//	teardown -env <id>                          (operator teardown)
//	abandon  -env <id> -evidence <reason>       (end a pending create that cannot complete; tears down what it made)
//	show     -env <id>
//	bind     -descriptor <file>                 (verify and bind a published release)
//	accept   -release <main-…> -result passed|failed -evidence <ref>
//	         (write-once staging result of a candidate, judged in this
//	         ledger's staging incarnation; failed lets the poller dispose it)
//	event    -type <type> -ref <ref> [-revision <sha> -release <id>] -event <id>
//	         (an application environment event: open/push/reopen of a preview
//	         with its bound preview release, candidate of a staging candidate)
//	promote-check -release <main-…>
//	         (main's gate for a reviewed promotion change: a bound candidate
//	         with a passed, unrevoked staging acceptance of exactly its
//	         descriptor and no schema downgrade from the release main runs)
//	seed     -env main
//	         (main's identity fixtures; main is promoted by a reviewed change,
//	         never created by the engine, so its seed runs on its own)
func lifecycleCmd(lock cloud.TargetLock, a lifecycleArgs) error {
	token := func() (string, error) {
		t := os.Getenv("GOOGLE_OAUTH_ACCESS_TOKEN")
		if t == "" {
			return "", errors.New("GOOGLE_OAUTH_ACCESS_TOKEN is not set")
		}
		return t, nil
	}
	// Every path derived from the ledger directory is absolute, so that the
	// render inputs can relate it to the absolute repository root.
	abs, err := filepath.Abs(a.dir)
	if err != nil {
		return err
	}
	a.dir = abs
	l, err := lifecycle.OpenLedger(a.dir)
	if err != nil {
		return err
	}
	if a.op == "show" {
		st, err := l.Load(a.id)
		if err != nil || st == nil {
			return fmt.Errorf("no state for %q: %v", a.id, err)
		}
		raw, _ := json.MarshalIndent(st, "", "  ")
		fmt.Println(string(raw))
		return nil
	}
	if !strings.HasPrefix(a.server, "https://") {
		return errors.New("lifecycle needs -kube-server https://<control plane>")
	}
	p, err := cloud.LoadCapacityProfile(a.profile)
	if err != nil {
		return err
	}
	if err := p.Fits(); err != nil {
		return err
	}
	bucket := "wslab-" + lock.ProjectNumber + "-backups"
	kube := cloud.Kube{Server: a.server, Token: token}
	if a.ca != "" {
		pem, err := os.ReadFile(a.ca) //nolint:gosec // operator-supplied CA file
		if err != nil {
			return err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return errors.New("-kube-ca holds no PEM certificate")
		}
		kube.Client = &http.Client{Timeout: 30 * time.Second,
			Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	}
	fx := &cloud.EnvEffects{
		Kube:     kube,
		Ledger:   cloud.GCSLedgerStore{Bucket: bucket, Object: "control/admission-ledger.json", Token: token},
		Slots:    p.Policy.Slots,
		Evidence: cloud.GCSObjects{Bucket: bucket, Token: token},
		Bucket:   bucket, Now: time.Now, Poll: 5 * time.Second, Timeout: 10 * time.Minute,
	}
	rel := &cloud.Releases{Dir: filepath.Join(a.dir, "releases"), BuildDir: filepath.Join(a.dir, "builds"),
		RepositoryKey: lock.RepositoryKey, Registry: lock.Region + "-docker.pkg.dev/" + lock.ProjectID + "/wslab/",
		PreviewRegistry: lock.Region + "-docker.pkg.dev/" + lock.ProjectID + "/wslab-preview/", Acceptance: fx.Evidence}
	if a.op == "accept" {
		d, err := rel.Descriptor(a.release)
		if err != nil {
			return err
		}
		st, err := l.Load("stg-" + d.Source.Revision[:12])
		if err != nil || st == nil || st.Release != a.release && (st.Operation == nil || st.Operation.Release != a.release) {
			return fmt.Errorf("accept: %s was not staged by this ledger (%v)", a.release, err)
		}
		acc, err := rel.Accept(a.release, a.result, a.evidence, st.Incarnation, time.Now())
		if err != nil {
			return err
		}
		fmt.Printf("accepted %s: %s in %s incarnation %d\n", acc.ReleaseID, acc.Result, acc.Staging, acc.Incarnation)
		return nil
	}
	if a.op == "promote-check" {
		return promoteCheck(rel, a.release, filepath.Join("config", "environments", "cloud", "main.yaml"))
	}
	if a.op == "bind" {
		d, err := rel.Bind(a.descriptor)
		if err != nil {
			return err
		}
		fmt.Printf("bound %s (%s of %s at %s)\n", d.ReleaseID, d.Status, d.Source.Ref, d.Source.Revision)
		return nil
	}
	en := &lifecycle.Engine{Ledger: l, Effects: fx, Now: time.Now, Out: os.Stderr, RepositoryKey: lock.RepositoryKey,
		Repository: "github.com/" + lock.Repository, Wait: 2 * time.Minute, BuildDir: rel.BuildDir,
		Record: cloud.Records{Bucket: bucket, Descriptors: rel.Descriptor}.Record, Candidates: rel}
	if fx.App, err = materializer(lock, a, en, rel, token); err != nil {
		return err
	}
	event := func(t lifecycle.EventType, ref string) error {
		e := &lifecycle.Event{Schema: lifecycle.EventSchema, ID: a.event, Type: t, RepositoryKey: lock.RepositoryKey,
			Ref: ref, Revision: a.revision, OccurredAt: time.Now().UTC()}
		d, err := en.Apply(e)
		fmt.Printf("event %s (%s): %s: %s\n", e.ID, t, d.Action, d.Reason)
		return err
	}
	switch a.op {
	case "seed":
		if a.id != "main" {
			return errors.New("seed: only main is seeded on its own; an ephemeral environment is seeded by its create")
		}
		record, err := filepath.Abs(filepath.Join("config", "environments", "cloud", "main.yaml"))
		if err != nil {
			return err
		}
		return fx.App.Seed(&lifecycle.State{ID: "main", Kind: environment.KindMain}, record)
	case "admit":
		return admit(l, fx, a)
	case "adopt":
		return en.Adopt(a.id, environment.Kind(a.kind), a.ref, a.revision, a.release)
	case "close":
		return event(lifecycle.Close, a.ref)
	case "dispose":
		return event(lifecycle.Dispose, lifecycle.MainRef)
	case "teardown":
		return en.Teardown(a.id, "operator teardown")
	case "abandon":
		if strings.TrimSpace(a.evidence) == "" {
			return errors.New("abandon needs -evidence <why the create cannot complete>")
		}
		return en.Abandon(a.id, a.evidence)
	case "event":
		if err := testPolicy(lifecycle.EventType(a.typ), a.ttl, a.grace); err != nil {
			return err
		}
		en.TTL, en.Grace = a.ttl, a.grace
		e := &lifecycle.Event{Schema: lifecycle.EventSchema, ID: a.event, Type: lifecycle.EventType(a.typ), RepositoryKey: lock.RepositoryKey,
			Ref: a.ref, Revision: a.revision, Release: a.release, ExpectedGeneration: a.generation, OccurredAt: time.Now().UTC()}
		d, err := en.Apply(e)
		fmt.Printf("event %s (%s): %s: %s\n", e.ID, e.Type, d.Action, d.Reason)
		return err
	case "resume":
		return en.Resume(a.id)
	case "expire":
		return en.ExpireOnce()
	case "owned":
		// One line per owned environment: id kind phase generation ref revision release.
		states, err := l.List()
		if err != nil {
			return err
		}
		for _, st := range states {
			fmt.Printf("%s %s %s %d %s %s %s\n", st.ID, st.Kind, st.Phase, st.Generation, st.Ref, orDash(st.Revision), orDash(st.Release))
		}
		return nil
	}
	return fmt.Errorf("unknown lifecycle op %q", a.op)
}

// admit reserves the admission slot of the next incarnation of an ephemeral
// environment before anything is created for it, and prints the
// incarnation. A full kind is refused (queue and retry); nothing is created.
func admit(l *lifecycle.Ledger, fx *cloud.EnvEffects, a lifecycleArgs) error {
	kind := environment.Kind(a.kind)
	if kind != environment.KindPreview && kind != environment.KindStaging {
		return fmt.Errorf("admit: %s %s is not an ephemeral environment", a.kind, a.id)
	}
	unlock, err := l.Lock("ledger.lock", 2*time.Minute)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := l.Load(a.id)
	if err != nil {
		return err
	}
	next := &lifecycle.State{ID: a.id, Kind: kind, Incarnation: 1}
	if st != nil {
		if st.Phase != lifecycle.PhaseDeleted {
			return fmt.Errorf("admit: %s is already owned (incarnation %d, phase %s)", a.id, st.Incarnation, st.Phase)
		}
		next.Incarnation = st.Incarnation + 1
	}
	if err := fx.Admit(next); err != nil {
		return fmt.Errorf("admit %s incarnation %d: %w", a.id, next.Incarnation, err)
	}
	fmt.Println(next.Incarnation)
	return nil
}

// materializer configures application materialization from the committed
// cluster facts of the main render inputs and the operator device's
// private files (the internal CA stays there).
func materializer(lock cloud.TargetLock, a lifecycleArgs, en *lifecycle.Engine, rel *cloud.Releases, token func() (string, error)) (*cloud.Materializer, error) {
	root, err := filepath.Abs(".")
	if err != nil {
		return nil, err
	}
	facts, err := deployment.LoadInputs(filepath.Join(root, "config", "deployment", "render-inputs", "cloud", "main.yaml"))
	if err != nil {
		return nil, fmt.Errorf("cluster facts: %w", err)
	}
	pub, err := os.ReadFile(filepath.Join(root, "config", "cloud", "internal-ca.pem"))
	if err != nil {
		return nil, err
	}
	private := filepath.Join(root, "artifacts", "private", "gcp")
	ca := filepath.Join(private, "internal-ca")
	c := facts.Inputs.Cloud
	sm := &cloud.SecretManager{Project: lock.ProjectID, ProjectNumber: lock.ProjectNumber, Region: lock.Region, Token: token}
	op := operator{server: a.server, caFile: a.ca, private: private, token: token, secrets: sm}
	return &cloud.Materializer{
		RepoRoot: root, WorkDir: filepath.Join(a.dir, "render"), RealizationDir: en.RealizationDir, Releases: rel,
		Secrets: sm,
		CA:      &cloud.InternalCA{CertFile: filepath.Join(ca, "ca.pem"), KeyFile: filepath.Join(ca, "ca-key.pem"), Public: pub},
		State: cloud.GitHubState{Repository: lock.Repository, Branch: cloud.StateBranch, Token: func() (string, error) {
			t := os.Getenv("GH_TOKEN")
			if t == "" {
				return "", errors.New("GH_TOKEN is not set (the operator's GitHub token, for the state branch)")
			}
			return t, nil
		}, Author: struct{ Name, Email string }{"wslab lifecycle engine", "wslab-lifecycle@users.noreply.github.com"}},
		RepoURL: "git@github.com:" + lock.Repository + ".git", Region: lock.Region, Zone: c.Zone, Cluster: c.Cluster,
		ClusterDNS: c.ClusterDNS, Timeout: 20 * time.Minute,
		Seed: op.seed, Query: op.query,
	}, nil
}

// promoteCheck applies main's gate to a bound candidate: the staging
// acceptance retained in the evidence bucket must pass exactly this
// descriptor in its own staging, without revocation, and the schema must
// not go back from the release that main's record names. It changes
// nothing; the promotion itself is a reviewed change of main's render.
func promoteCheck(rel *cloud.Releases, release, mainRecord string) error {
	d, err := rel.Descriptor(release)
	if err != nil {
		return err
	}
	rec, err := environment.Load(mainRecord)
	if err != nil {
		return err
	}
	var current *lifecycle.State
	if rec.Release.ReleaseID != "" {
		current = &lifecycle.State{ID: "main", Kind: environment.KindMain, Release: rec.Release.ReleaseID}
	}
	e := &lifecycle.Event{Release: release, Revision: d.Source.Revision}
	if err := rel.Check(e, environment.KindMain, current); err != nil {
		return fmt.Errorf("promotion of %s to main refused: %w", release, err)
	}
	fmt.Printf("promotable %s: staging accepted this exact descriptor; schema %s (main's record names %s)\n",
		release, d.Versions.Schema, orDash(rec.Release.ReleaseID))
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
