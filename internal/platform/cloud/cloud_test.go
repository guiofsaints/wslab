package cloud

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoLock(t *testing.T) TargetLock {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	l, err := LoadTargetLock(filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "gcp", "study", "target.lock.json"))
	if err != nil {
		t.Fatalf("committed target lock: %v", err)
	}
	return l
}

func TestCommittedLockIsTheOwnerTarget(t *testing.T) {
	l := repoLock(t)
	if l.ProjectID != "tmp-site" || l.ProjectNumber != "791811745515" || l.RepositoryKey != "github:1485075807" {
		t.Fatalf("unexpected lock identity %+v", l)
	}
}

func TestGuardRefusesEveryMismatch(t *testing.T) {
	l := repoLock(t)
	ok := Observed{Account: l.OperatorAccount, ProjectID: l.ProjectID, ProjectNumber: l.ProjectNumber}
	if err := l.Guard(ok); err != nil {
		t.Fatalf("exact identity refused: %v", err)
	}
	cases := map[string]Observed{
		"wrong number":  {Account: ok.Account, ProjectID: ok.ProjectID, ProjectNumber: "123456789012"},
		"wrong id":      {Account: ok.Account, ProjectID: "other-project", ProjectNumber: ok.ProjectNumber},
		"wrong account": {Account: "someone@example.com", ProjectID: ok.ProjectID, ProjectNumber: ok.ProjectNumber},
		"empty":         {},
	}
	for name, o := range cases {
		if err := l.Guard(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLockValidation(t *testing.T) {
	l := repoLock(t)
	bad := []func(*TargetLock){
		func(x *TargetLock) { x.ProjectNumber = "abc" },
		func(x *TargetLock) { x.Zone = "us-central1-a" },
		func(x *TargetLock) { x.StateBucket = "tfstate" },
		func(x *TargetLock) { x.DNSZone = "rdv2.example.com" },
		func(x *TargetLock) { x.StudyOwnerToken = "x" },
		func(x *TargetLock) { x.RepositoryKey = "github:abc" },
	}
	for i, mut := range bad {
		c := l
		mut(&c)
		if c.Validate() == nil {
			t.Errorf("case %d: invalid lock accepted", i)
		}
	}
}

func rc(typ, actions string, after map[string]any) ResourceChange {
	r := ResourceChange{Address: typ + ".x", Mode: "managed", Type: typ}
	r.Change.Actions = strings.Split(actions, ",")
	r.Change.After = after
	return r
}

func TestCheckPlan(t *testing.T) {
	l := repoLock(t)
	good := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{
		rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "container.googleapis.com", "disable_on_destroy": false}),
		rc("google_container_node_pool", "create", map[string]any{"project": "tmp-site", "name": "rdv2-fixed", "node_count": 1.0,
			"node_config": []any{map[string]any{"machine_type": "e2-standard-8"}}}),
		rc("google_storage_bucket", "create", map[string]any{"project": "tmp-site", "name": "rdv2-791811745515-backups", "public_access_prevention": "enforced", "force_destroy": false}),
	}}
	if v := CheckPlan(l, good, nil, false); len(v) != 0 {
		t.Fatalf("good plan refused: %v", v)
	}
	cases := map[string]ResourceChange{
		"foreign project":   rc("google_compute_network", "create", map[string]any{"project": "other", "name": "rdv2-vpc"}),
		"delete":            rc("google_compute_network", "delete", map[string]any{}),
		"replace":           rc("google_compute_network", "delete,create", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		"unprefixed name":   rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "default"}),
		"authoritative iam": rc("google_project_iam_binding", "create", map[string]any{"project": "tmp-site"}),
		"broad role":        rc("google_project_iam_member", "create", map[string]any{"project": "tmp-site", "role": "roles/editor", "member": "user:a@b"}),
		"public member":     rc("google_storage_bucket_iam_member", "create", map[string]any{"bucket": "rdv2-791811745515-backups", "member": "allUsers"}),
		"api disable":       rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "container.googleapis.com", "disable_on_destroy": true}),
		"unknown api":       rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "aiplatform.googleapis.com"}),
		"two nodes":         rc("google_container_node_pool", "create", map[string]any{"project": "tmp-site", "name": "rdv2-fixed", "node_count": 2.0, "node_config": []any{map[string]any{"machine_type": "e2-standard-8"}}}),
		"bigger node":       rc("google_container_node_pool", "create", map[string]any{"project": "tmp-site", "name": "rdv2-fixed", "node_count": 1.0, "node_config": []any{map[string]any{"machine_type": "e2-standard-16"}}}),
		"autoscaling":       rc("google_container_node_pool", "create", map[string]any{"project": "tmp-site", "name": "rdv2-fixed", "node_count": 1.0, "autoscaling": []any{map[string]any{}}, "node_config": []any{map[string]any{"machine_type": "e2-standard-8"}}}),
		"public bucket":     rc("google_storage_bucket", "create", map[string]any{"project": "tmp-site", "name": "rdv2-791811745515-x", "public_access_prevention": "inherited"}),
		"update unreviewed": rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		"collision":         rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "rdv2-existing"}),
		"unprotected gke":   rc("google_container_cluster", "create", map[string]any{"project": "tmp-site", "name": "rdv2-study", "remove_default_node_pool": true, "deletion_protection": false}),
	}
	inv := Inventory{"google_compute_network": {"rdv2-existing"}}
	for name, c := range cases {
		p := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{c}}
		if v := CheckPlan(l, p, inv, false); len(v) == 0 {
			t.Errorf("%s: plan accepted", name)
		}
	}
	upd := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"})}}
	if v := CheckPlan(l, upd, nil, true); len(v) != 0 {
		t.Errorf("reviewed update refused: %v", v)
	}
	// An update knows `name` as the full resource path.
	updPath := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{rc("google_secret_manager_secret", "update", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/rdv2-platform-argocd-oidc", "secret_id": "rdv2-platform-argocd-oidc", "terraform_labels": map[string]any{"owner-token": l.StudyOwnerToken}})}}
	if v := CheckPlan(l, updPath, nil, true); len(v) != 0 {
		t.Errorf("update with a full resource path refused: %v", v)
	}
}

func del(typ string, before map[string]any) ResourceChange {
	r := rc(typ, "delete", nil)
	r.Change.Before = before
	return r
}

func TestCheckDestroyPlan(t *testing.T) {
	l := repoLock(t)
	own := map[string]any{"owner-token": l.StudyOwnerToken}
	good := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{
		del("google_compute_network", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		del("google_container_cluster", map[string]any{"project": "tmp-site", "name": "rdv2-study", "deletion_protection": false, "terraform_labels": own}),
		del("google_project_service", map[string]any{"project": "tmp-site", "service": "container.googleapis.com"}),
	}}
	if v := CheckDestroyPlan(l, good, nil); len(v) != 0 {
		t.Fatalf("good destroy plan refused: %v", v)
	}
	// In state, some types carry their full resource path in `name` and the
	// short name in a type-specific id attribute (seen on the applied study).
	stateful := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{
		del("google_secret_manager_secret", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/rdv2-platform-argocd-oidc", "secret_id": "rdv2-platform-argocd-oidc", "terraform_labels": own}),
		del("google_service_account", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/serviceAccounts/rdv2-gke-node@tmp-site.iam.gserviceaccount.com", "account_id": "rdv2-gke-node"}),
		del("google_iam_workload_identity_pool", map[string]any{"project": "tmp-site", "name": "projects/791811745515/locations/global/workloadIdentityPools/rdv2-github", "workload_identity_pool_id": "rdv2-github"}),
		del("google_iam_workload_identity_pool_provider", map[string]any{"project": "tmp-site", "name": "projects/791811745515/locations/global/workloadIdentityPools/rdv2-github/providers/rdv2-lab", "workload_identity_pool_provider_id": "rdv2-lab"}),
		del("google_compute_security_policy", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/global/securityPolicies/rdv2-edge"}),
	}}
	if v := CheckDestroyPlan(l, stateful, Inventory{"google_secret_manager_secret": {"other"}}); len(v) != 0 {
		t.Fatalf("destroy plan with full resource paths refused: %v", v)
	}
	cases := map[string]ResourceChange{
		"create":          rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		"update":          rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "rdv2-vpc"}),
		"foreign project": del("google_compute_network", map[string]any{"project": "other", "name": "rdv2-vpc"}),
		"foreign token":   del("google_storage_bucket", map[string]any{"project": "tmp-site", "name": "rdv2-791811745515-backups", "terraform_labels": map[string]any{"owner-token": "x"}}),
		"unprefixed":      del("google_compute_network", map[string]any{"project": "tmp-site", "name": "default"}),
		"pre-existing":    del("google_compute_network", map[string]any{"project": "tmp-site", "name": "rdv2-existing"}),
		"unknown type":    del("google_project", map[string]any{"project_id": "tmp-site"}),
		"unprefixed path": del("google_secret_manager_secret", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/billing-export", "secret_id": "billing-export"}),
		"pre-existing id": del("google_service_account", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/serviceAccounts/rdv2-old@tmp-site.iam.gserviceaccount.com", "account_id": "rdv2-old"}),
		"path, no id":     del("google_compute_security_policy", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/global/securityPolicies/default-policy"}),
	}
	inv := Inventory{"google_compute_network": {"rdv2-existing"}, "google_service_account": {"rdv2-old"}}
	for name, c := range cases {
		p := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{c}}
		if v := CheckDestroyPlan(l, p, inv); len(v) == 0 {
			t.Errorf("%s: destroy plan accepted", name)
		}
	}
	if v := CheckDestroyPlan(l, Plan{FormatVersion: "1.2"}, nil); len(v) == 0 {
		t.Error("empty destroy plan accepted")
	}
}

func TestCheckUnprotectPlan(t *testing.T) {
	l := repoLock(t)
	mk := func(typ string, before, after map[string]any) Plan {
		r := rc(typ, "update", after)
		r.Change.Before = before
		return Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{r}}
	}
	ok := mk("google_container_cluster", map[string]any{"project": "tmp-site", "name": "rdv2-study", "deletion_protection": true},
		map[string]any{"project": "tmp-site", "name": "rdv2-study", "deletion_protection": false})
	if v := CheckUnprotectPlan(l, ok); len(v) != 0 {
		t.Fatalf("unprotect refused: %v", v)
	}
	for name, p := range map[string]Plan{
		"other change": mk("google_container_cluster", map[string]any{"project": "tmp-site", "name": "rdv2-study", "deletion_protection": true, "min_master_version": "a"},
			map[string]any{"project": "tmp-site", "name": "rdv2-study", "deletion_protection": false, "min_master_version": "b"}),
		"other type": mk("google_compute_network", map[string]any{"project": "tmp-site", "deletion_protection": true}, map[string]any{"project": "tmp-site", "deletion_protection": false}),
		"nothing":    {FormatVersion: "1.2"},
	} {
		if v := CheckUnprotectPlan(l, p); len(v) == 0 {
			t.Errorf("%s: unprotect plan accepted", name)
		}
	}
}
