// Command rdv2infra applies the RDV2 cloud-study guards (ADR-0015). It never
// calls a cloud API: ops/gcp/infra.sh passes the identity observed by the
// operator's gcloud and the JSON of a saved OpenTofu plan.
//
//	rdv2infra env             -lock F        print the lock as shell-safe KEY=value lines
//	rdv2infra guard           -lock F -account A -project-id P -project-number N
//	rdv2infra tfvars          -lock F -iap-admin user:a@b[,user:c@d] -out FILE
//	rdv2infra check-plan      -lock F -plan PLAN.json [-inventory INV.json] [-allow-update]
//	rdv2infra check-destroy   -lock F -plan PLAN.json -inventory INV.json
//	rdv2infra check-unprotect -lock F -plan PLAN.json
//	rdv2infra ledger          -lock F -op show|init|reserve|releasing [-env ID -kind K -incarnation N]
//	rdv2infra realm           -lock F -realm-file FILE   print the realm login settings for identity-admin.sh
//	rdv2infra evidence        -lock F [-manifest FILE -checks FILE]   account the P07 evidence against its manifest
//
// Exit status: 0 done, 75 an admission request is queued (no free slot,
// retry later), 1 anything else.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/cloud"
	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rdv2infra:", err)
		if errors.Is(err, cloud.ErrQueued) {
			os.Exit(75)
		}
		os.Exit(1)
	}
}

const usage = "usage: rdv2infra env|guard|tfvars|check-plan|check-destroy|check-unprotect|ledger|realm|evidence|preview-id -lock <file> [flags]"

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
	op := fs.String("op", "show", "ledger: show|init|reserve|releasing")
	envID := fs.String("env", "", "ledger: environment id")
	kind := fs.String("kind", "", "ledger: main|preview|staging|restore")
	incarnation := fs.Int("incarnation", 0, "ledger: environment incarnation")
	profile := fs.String("profile", "config/cloud/gcp-study-capacity.yaml", "ledger: capacity profile (slots)")
	realmFile := fs.String("realm-file", "platform/gcp-study/components/identity/realm.yaml", "realm: operator realm ConfigMap")
	manifestPath := fs.String("manifest", "ops/evidence/p07/manifest.txt", "evidence: required checks")
	ref := fs.String("ref", "", "preview-id: git ref of the preview, e.g. refs/heads/feature/x")
	checksPath := fs.String("checks", "artifacts/evidence/v0.1.0/RDV2-WS-P07/checks.tsv", "evidence: results, artifacts relative to its directory")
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
			{"RDV2_PROJECT_ID", lock.ProjectID}, {"RDV2_PROJECT_NUMBER", lock.ProjectNumber},
			{"RDV2_OPERATOR", lock.OperatorAccount}, {"RDV2_REGION", lock.Region}, {"RDV2_ZONE", lock.Zone},
			{"RDV2_OWNER_TOKEN", lock.StudyOwnerToken}, {"RDV2_STATE_BUCKET", lock.StateBucket},
			{"RDV2_STATE_PREFIX", lock.StatePrefix}, {"RDV2_DNS_ZONE", lock.DNSZone}, {"RDV2_REPOSITORY", lock.Repository},
			{"RDV2_REPOSITORY_ID", strings.TrimPrefix(lock.RepositoryKey, "github:")}, {"RDV2_REPOSITORY_OWNER_ID", lock.RepositoryOwnerID},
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
		return evidence(*manifestPath, *checksPath)
	case "preview-id":
		id, err := environment.PreviewID(lock.RepositoryKey, *ref)
		if err != nil {
			return err
		}
		fmt.Println(id)
		return nil
	case "ledger":
		return ledger(lock, *op, *profile, cloud.Reservation{EnvID: *envID, Kind: *kind, Incarnation: *incarnation, State: "active"})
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
// applicable, succeeds; a partial run prints its verdict and fails.
func evidence(manifestPath, checksPath string) error {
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
	v, err := cloud.VerifyEvidence(m, c, filepath.Dir(checksPath))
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

// ledger operates the durable admission ledger object
// gs://rdv2-<projectNumber>-backups/control/admission-ledger.json with the
// caller's short-lived token (GOOGLE_OAUTH_ACCESS_TOKEN). Release needs
// verified cleanup and belongs to the lifecycle teardown path (P08), not
// to this operator command.
func ledger(lock cloud.TargetLock, op, profilePath string, r cloud.Reservation) error {
	store := cloud.GCSLedgerStore{
		Bucket: "rdv2-" + lock.ProjectNumber + "-backups", Object: "control/admission-ledger.json",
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
	}
	return fmt.Errorf("unknown ledger op %q", op)
}
