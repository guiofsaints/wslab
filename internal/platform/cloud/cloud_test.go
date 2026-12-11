package cloud

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoLock(t *testing.T) TargetLock {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	l, err := loadPublicLock(filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "gcp", "study", "target.lock.json"))
	if err != nil {
		t.Fatalf("committed target lock: %v", err)
	}
	// The operator fields are private (PrivateTargetFile); tests use synthetic ones.
	l.OperatorAccount, l.StudyOwnerToken = "operator@example.test", "00000000-0000-4000-8000-000000000001"
	if err := l.Validate(); err != nil {
		t.Fatalf("committed target lock: %v", err)
	}
	return l
}

func TestLoadTargetLockNeedsThePrivateFile(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "gcp", "study", "target.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "target.lock.json")
	if err := os.WriteFile(lock, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTargetLock(lock); err == nil {
		t.Fatal("lock without the private file accepted")
	}
	private := filepath.Join(dir, PrivateTargetFile)
	for body, ok := range map[string]bool{
		`{"operatorAccount":"operator@example.test","studyOwnerToken":"00000000-0000-4000-8000-000000000001"}`:              true,
		`{"operatorAccount":"operator@example.test","studyOwnerToken":"x"}`:                                                 false,
		`{"operatorAccount":"operator@example.test","studyOwnerToken":"00000000-0000-4000-8000-000000000001","region":"x"}`: false,
	} {
		if err := os.WriteFile(private, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := LoadTargetLock(lock)
		if (err == nil) != ok || (ok && l.OperatorAccount != "operator@example.test") {
			t.Errorf("%s: err=%v", body, err)
		}
	}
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
		func(x *TargetLock) { x.DNSZone = "wslab.example.com" },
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

// pool is a node pool change at the one address the envelope allows; over
// replaces attributes of the fixed pool.
func pool(over map[string]any) ResourceChange {
	after := map[string]any{"project": "tmp-site", "name": "wslab-fixed", "location": "southamerica-east1-a", "node_count": 1.0,
		"node_config":      []any{map[string]any{"machine_type": "e2-standard-8", "disk_size_gb": 50.0}},
		"upgrade_settings": []any{map[string]any{"max_surge": 0.0, "max_unavailable": 1.0}}}
	for k, v := range over {
		after[k] = v
	}
	r := rc("google_container_node_pool", "create", after)
	r.Address = fixedPoolAddress
	return r
}

func gke(over map[string]any) ResourceChange {
	after := map[string]any{"project": "tmp-site", "name": "wslab-study", "location": "southamerica-east1-a",
		"remove_default_node_pool": true, "deletion_protection": true,
		"cluster_autoscaling": []any{map[string]any{"enabled": false}}}
	for k, v := range over {
		after[k] = v
	}
	return rc("google_container_cluster", "create", after)
}

func registry(over map[string]any) ResourceChange {
	after := map[string]any{"project": "tmp-site", "repository_id": "wslab", "location": "southamerica-east1",
		"docker_config": []any{map[string]any{"immutable_tags": true}}, "cleanup_policy_dry_run": true}
	for k, v := range over {
		after[k] = v
	}
	return rc("google_artifact_registry_repository", "create", after)
}

// edge is the edge policy with one rule of that expression.
func edge(expr string) ResourceChange {
	return rc("google_compute_security_policy", "create", map[string]any{"project": "tmp-site", "name": "wslab-edge",
		"rule": []any{map[string]any{"priority": float64(1000), "match": []any{map[string]any{"expr": []any{map[string]any{"expression": expr}}}}}}})
}

func TestCheckPlan(t *testing.T) {
	l := repoLock(t)
	provider := func(cond string) ResourceChange {
		return rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github", "workload_identity_pool_provider_id": "wslab", "attribute_condition": cond})
	}
	good := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{
		rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "container.googleapis.com", "disable_on_destroy": false}),
		pool(nil),
		gke(nil),
		gke(map[string]any{"node_locations": []any{"southamerica-east1-a"}, "node_pool": []any{map[string]any{"name": "wslab-fixed"}}}),
		rc("google_storage_bucket", "create", map[string]any{"project": "tmp-site", "name": "wslab-791811745515-backups", "public_access_prevention": "enforced", "force_destroy": false}),
		rc("google_storage_bucket_iam_member", "create", map[string]any{"bucket": "wslab-791811745515-backups", "role": "roles/storage.objectUser", "member": "principal://x"}),
		rc("google_secret_manager_secret_iam_member", "create", map[string]any{"project": "tmp-site", "secret_id": "projects/tmp-site/secrets/wslab-main-workflow-runtime", "role": "roles/secretmanager.secretAccessor", "member": "principal://x"}),
		rc("google_dns_record_set", "create", map[string]any{"project": "tmp-site", "managed_zone": "wslab-tmp-site", "name": "*.wslab.tmp.site.", "type": "A"}),
		rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github", "workload_identity_pool_provider_id": "wslab", "attribute_condition": FederationCondition(l)}),
		rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github-preview", "workload_identity_pool_provider_id": "wslab-preview", "attribute_condition": PreviewFederationCondition(l)}),
		rc("google_project_iam_member", "create", map[string]any{"project": "tmp-site", "role": VertexRole, "member": "principal://iam.googleapis.com/projects/791811745515/locations/global/workloadIdentityPools/tmp-site.svc.id.goog" + MainWorkerSubject}),
		registry(nil),
	}}
	if v := CheckPlan(l, good, nil, false); len(v) != 0 {
		t.Fatalf("good plan refused: %v", v)
	}
	// A grant on a secret created by the same plan does not know its id yet.
	fresh := rc("google_secret_manager_secret_iam_member", "create", map[string]any{"project": "tmp-site", "role": "roles/secretmanager.secretAccessor", "member": "principal://x"})
	fresh.Change.AfterUnknown = map[string]any{"secret_id": true}
	if v := CheckPlan(l, Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{fresh}}, nil, false); len(v) != 0 {
		t.Fatalf("grant on a secret of the same plan refused: %v", v)
	}
	// An import adopts an existing object even when nothing else changes.
	adopt := rc("google_compute_network", "no-op", map[string]any{"project": "tmp-site", "name": "wslab-vpc"})
	adopt.Change.Importing = []byte(`{"id":"projects/tmp-site/global/networks/wslab-vpc"}`)
	adoptUpd := rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "wslab-vpc"})
	adoptUpd.Change.Importing = adopt.Change.Importing
	unknownProject := rc("google_compute_network", "create", map[string]any{"name": "wslab-vpc"})
	unknownProject.Change.AfterUnknown = map[string]any{"project": true}
	secondPool := pool(nil)
	secondPool.Address = "google_container_node_pool.extra"
	for name, c := range map[string]ResourceChange{"import": adopt, "import with update": adoptUpd, "unknown project": unknownProject, "second pool": secondPool} {
		if v := CheckPlan(l, Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{c}}, nil, true); len(v) == 0 {
			t.Errorf("%s: plan accepted", name)
		}
	}
	cases := map[string]ResourceChange{
		"foreign project":   rc("google_compute_network", "create", map[string]any{"project": "other", "name": "wslab-vpc"}),
		"delete":            rc("google_compute_network", "delete", map[string]any{}),
		"replace":           rc("google_compute_network", "delete,create", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		"unprefixed name":   rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "default"}),
		"authoritative iam": rc("google_project_iam_binding", "create", map[string]any{"project": "tmp-site"}),
		"broad role":        rc("google_project_iam_member", "create", map[string]any{"project": "tmp-site", "role": "roles/editor", "member": "user:a@b"}),
		"public member":     rc("google_storage_bucket_iam_member", "create", map[string]any{"bucket": "wslab-791811745515-backups", "role": "roles/storage.objectUser", "member": "allUsers"}),
		"api disable":       rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "container.googleapis.com", "disable_on_destroy": true}),
		"unknown api":       rc("google_project_service", "create", map[string]any{"project": "tmp-site", "service": "bigquery.googleapis.com"}),
		"two nodes":         pool(map[string]any{"node_count": 2.0}),
		"bigger node":       pool(map[string]any{"node_config": []any{map[string]any{"machine_type": "e2-standard-16", "disk_size_gb": 50.0}}}),
		"bigger disk":       pool(map[string]any{"node_config": []any{map[string]any{"machine_type": "e2-standard-8", "disk_size_gb": 200.0}}}),
		"autoscaling":       pool(map[string]any{"autoscaling": []any{map[string]any{}}}),
		"surge node":        pool(map[string]any{"upgrade_settings": []any{map[string]any{"max_surge": 1.0}}}),
		"regional pool":     pool(map[string]any{"location": "southamerica-east1"}),
		"two zones":         pool(map[string]any{"node_locations": []any{"southamerica-east1-a", "southamerica-east1-b"}}),
		"other zone":        pool(map[string]any{"node_locations": []any{"southamerica-east1-b"}}),
		"regional cluster":  gke(map[string]any{"location": "southamerica-east1"}),
		"autopilot":         gke(map[string]any{"enable_autopilot": true}),
		"auto-provisioning": gke(map[string]any{"cluster_autoscaling": []any{map[string]any{"enabled": true}}}),
		"inline pools":      gke(map[string]any{"node_pool": []any{map[string]any{"name": "wslab-fixed"}, map[string]any{"name": "wslab-more"}}}),
		"foreign bucket":    rc("google_storage_bucket_iam_member", "create", map[string]any{"bucket": "company-data", "role": "roles/storage.objectUser", "member": "principal://x"}),
		"foreign secret":    rc("google_secret_manager_secret_iam_member", "create", map[string]any{"project": "tmp-site", "secret_id": "projects/tmp-site/secrets/billing-key", "role": "roles/secretmanager.secretAccessor", "member": "principal://x"}),
		"broad grant":       rc("google_storage_bucket_iam_member", "create", map[string]any{"bucket": "wslab-791811745515-backups", "role": "roles/storage.admin", "member": "principal://x"}),
		"foreign record":    rc("google_dns_record_set", "create", map[string]any{"project": "tmp-site", "managed_zone": "wslab-tmp-site", "name": "www.tmp.site.", "type": "A"}),
		"foreign zone":      rc("google_dns_record_set", "create", map[string]any{"project": "tmp-site", "managed_zone": "tmp-site", "name": "x.wslab.tmp.site.", "type": "A"}),
		"nameless":          rc("google_compute_network", "create", map[string]any{"project": "tmp-site"}),
		"mutable tags":      registry(map[string]any{"docker_config": []any{map[string]any{"immutable_tags": false}}}),
		"no tag setting":    registry(map[string]any{"docker_config": []any{}}),
		"cleanup deletes":   registry(map[string]any{"cleanup_policy_dry_run": false}),
		"no condition":      provider(""),
		"any branch":        provider(strings.Replace(FederationCondition(l), "assertion.ref == 'refs/heads/main' && ", "", 1)),
		"pull requests":     provider(strings.Replace(FederationCondition(l), "['push', 'workflow_dispatch']", "['push', 'workflow_dispatch', 'pull_request']", 1)),
		"any workflow":      provider(FederationCondition(l)[:strings.Index(FederationCondition(l), " && assertion.workflow_ref")]),
		"repository name":   provider(strings.Replace(FederationCondition(l), "assertion.repository_id == '1485075807'", "assertion.repository == 'guiofsaints/wslab'", 1)),
		"edge capture":      edge("request.path.matches('^/auth/realms/.*(login-actions|token)')"),
		"null project":      rc("google_compute_network", "create", map[string]any{"project": nil, "name": "wslab-vpc"}),
		"provider by pool":  rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github", "workload_identity_pool_provider_id": "other"}),
		"public bucket":     rc("google_storage_bucket", "create", map[string]any{"project": "tmp-site", "name": "wslab-791811745515-x", "public_access_prevention": "inherited"}),
		"update unreviewed": rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		"collision":         rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "wslab-existing"}),
		"unprotected gke":   gke(map[string]any{"deletion_protection": false}),
		"vertex to staging": rc("google_project_iam_member", "create", map[string]any{"project": "tmp-site", "role": VertexRole, "member": "principal://iam.googleapis.com/projects/791811745515/locations/global/workloadIdentityPools/tmp-site.svc.id.goog/subject/ns/wslab-stg-x/sa/wslab-worker"}),
		"vertex to user":    rc("google_project_iam_member", "create", map[string]any{"project": "tmp-site", "role": VertexRole, "member": "user:a@b"}),
		"preview on push":   rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github-preview", "workload_identity_pool_provider_id": "wslab-preview", "attribute_condition": strings.Replace(PreviewFederationCondition(l), "== 'workflow_dispatch'", "in ['push', 'workflow_dispatch']", 1)}),
		"preview as main":   rc("google_iam_workload_identity_pool_provider", "create", map[string]any{"project": "tmp-site", "workload_identity_pool_id": "wslab-github-preview", "workload_identity_pool_provider_id": "wslab-preview", "attribute_condition": FederationCondition(l)}),
		"main as preview":   provider(PreviewFederationCondition(l)),
	}
	inv := Inventory{"google_compute_network": {"wslab-existing"}}
	for name, c := range cases {
		p := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{c}}
		if v := CheckPlan(l, p, inv, false); len(v) == 0 {
			t.Errorf("%s: plan accepted", name)
		}
	}
	upd := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "wslab-vpc"})}}
	if v := CheckPlan(l, upd, nil, true); len(v) != 0 {
		t.Errorf("reviewed update refused: %v", v)
	}
	for _, expr := range []string{
		"request.path.lower().urlDecode().matches('^/auth/realms/.*login-actions') || request.path.lower().urlDecode().matches('^/auth/realms/.*token')",
		"request.path.matches('^/a(?:b|c)\\(d')",
		"int(request.headers['content-length']) > 1048576",
	} {
		if v := CheckPlan(l, Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{edge(expr)}}, nil, false); len(v) != 0 {
			t.Errorf("edge rule %q refused: %v", expr, v)
		}
	}
	// An update knows `name` as the full resource path.
	updPath := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{rc("google_secret_manager_secret", "update", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/wslab-platform-argocd-oidc", "secret_id": "wslab-platform-argocd-oidc", "terraform_labels": map[string]any{"owner-token": l.StudyOwnerToken}})}}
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
		del("google_compute_network", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		del("google_container_cluster", map[string]any{"project": "tmp-site", "name": "wslab-study", "deletion_protection": false, "terraform_labels": own}),
		del("google_project_service", map[string]any{"project": "tmp-site", "service": "container.googleapis.com"}),
	}}
	if v := CheckDestroyPlan(l, good, nil); len(v) != 0 {
		t.Fatalf("good destroy plan refused: %v", v)
	}
	// In state, some types carry their full resource path in `name` and the
	// short name in a type-specific id attribute (seen on the applied study).
	stateful := Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{
		del("google_secret_manager_secret", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/wslab-platform-argocd-oidc", "secret_id": "wslab-platform-argocd-oidc", "terraform_labels": own}),
		del("google_service_account", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/serviceAccounts/wslab-gke-node@tmp-site.iam.gserviceaccount.com", "account_id": "wslab-gke-node"}),
		del("google_iam_workload_identity_pool", map[string]any{"project": "tmp-site", "name": "projects/791811745515/locations/global/workloadIdentityPools/wslab-github", "workload_identity_pool_id": "wslab-github"}),
		del("google_iam_workload_identity_pool_provider", map[string]any{"project": "tmp-site", "name": "projects/791811745515/locations/global/workloadIdentityPools/wslab-github/providers/wslab", "workload_identity_pool_provider_id": "wslab"}),
		del("google_compute_security_policy", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/global/securityPolicies/wslab-edge"}),
	}}
	if v := CheckDestroyPlan(l, stateful, Inventory{"google_secret_manager_secret": {"other"}}); len(v) != 0 {
		t.Fatalf("destroy plan with full resource paths refused: %v", v)
	}
	cases := map[string]ResourceChange{
		"create":          rc("google_compute_network", "create", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		"update":          rc("google_compute_network", "update", map[string]any{"project": "tmp-site", "name": "wslab-vpc"}),
		"foreign project": del("google_compute_network", map[string]any{"project": "other", "name": "wslab-vpc"}),
		"foreign token":   del("google_storage_bucket", map[string]any{"project": "tmp-site", "name": "wslab-791811745515-backups", "terraform_labels": map[string]any{"owner-token": "x"}}),
		"no token":        del("google_storage_bucket", map[string]any{"project": "tmp-site", "name": "wslab-791811745515-backups", "terraform_labels": map[string]any{}}),
		"nameless":        del("google_compute_network", map[string]any{"project": "tmp-site"}),
		"unprefixed":      del("google_compute_network", map[string]any{"project": "tmp-site", "name": "default"}),
		"pre-existing":    del("google_compute_network", map[string]any{"project": "tmp-site", "name": "wslab-existing"}),
		"unknown type":    del("google_project", map[string]any{"project_id": "tmp-site"}),
		"unprefixed path": del("google_secret_manager_secret", map[string]any{"project": "tmp-site", "name": "projects/791811745515/secrets/billing-export", "secret_id": "billing-export"}),
		"pre-existing id": del("google_service_account", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/serviceAccounts/wslab-old@tmp-site.iam.gserviceaccount.com", "account_id": "wslab-old"}),
		"path, no id":     del("google_compute_security_policy", map[string]any{"project": "tmp-site", "name": "projects/tmp-site/global/securityPolicies/default-policy"}),
	}
	inv := Inventory{"google_compute_network": {"wslab-existing"}, "google_service_account": {"wslab-old"}}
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
	ok := mk("google_container_cluster", map[string]any{"project": "tmp-site", "name": "wslab-study", "deletion_protection": true},
		map[string]any{"project": "tmp-site", "name": "wslab-study", "deletion_protection": false})
	if v := CheckUnprotectPlan(l, ok); len(v) != 0 {
		t.Fatalf("unprotect refused: %v", v)
	}
	for name, p := range map[string]Plan{
		"other change": mk("google_container_cluster", map[string]any{"project": "tmp-site", "name": "wslab-study", "deletion_protection": true, "min_master_version": "a"},
			map[string]any{"project": "tmp-site", "name": "wslab-study", "deletion_protection": false, "min_master_version": "b"}),
		"other type": mk("google_compute_network", map[string]any{"project": "tmp-site", "deletion_protection": true}, map[string]any{"project": "tmp-site", "deletion_protection": false}),
		"nothing":    {FormatVersion: "1.2"},
	} {
		if v := CheckUnprotectPlan(l, p); len(v) == 0 {
			t.Errorf("%s: unprotect plan accepted", name)
		}
	}
}

// TestFirstApplyACMERecord covers a plan from scratch: the ACME record's name
// is unknown until the DNS authorization of the same plan exists.
func TestFirstApplyACMERecord(t *testing.T) {
	l := repoLock(t)
	acme := rc("google_dns_record_set", "create", map[string]any{"project": "tmp-site", "type": "CNAME"})
	acme.Change.AfterUnknown = map[string]any{"name": true, "managed_zone": true}
	auth := func(domain string) ResourceChange {
		return rc("google_certificate_manager_dns_authorization", "create", map[string]any{"project": "tmp-site", "name": "wslab-dns-auth", "location": "global", "domain": domain})
	}
	if v := CheckPlan(l, Plan{FormatVersion: "1.2", ResourceChanges: []ResourceChange{auth(l.DNSZone), acme}}, nil, false); len(v) != 0 {
		t.Fatalf("first-apply ACME record refused: %v", v)
	}
	for name, p := range map[string]Plan{
		"no authorization":      {FormatVersion: "1.2", ResourceChanges: []ResourceChange{acme}},
		"foreign authorization": {FormatVersion: "1.2", ResourceChanges: []ResourceChange{auth("tmp.site"), acme}},
	} {
		if v := CheckPlan(l, p, nil, false); !strings.Contains(strings.Join(v, "\n"), "record name is unknown") {
			t.Errorf("%s: unknown record name accepted: %v", name, v)
		}
	}
}
