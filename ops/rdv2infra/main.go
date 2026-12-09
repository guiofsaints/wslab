// Command rdv2infra applies the RDV2 cloud-study guards (ADR-0015). It never
// calls a cloud API: ops/gcp/infra.sh passes the identity observed by the
// operator's gcloud and the JSON of a saved OpenTofu plan.
//
//	rdv2infra env        -lock F        print the lock as shell-safe KEY=value lines
//	rdv2infra guard      -lock F -account A -project-id P -project-number N
//	rdv2infra tfvars     -lock F -iap-admin user:a@b[,user:c@d] -out FILE
//	rdv2infra check-plan -lock F -plan PLAN.json [-inventory INV.json] [-allow-update]
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/guiofsaints/rdv2-lab/internal/platform/cloud"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rdv2infra:", err)
		os.Exit(1)
	}
}

const usage = "usage: rdv2infra env|guard|tfvars|check-plan|check-destroy|check-unprotect -lock F ..."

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
