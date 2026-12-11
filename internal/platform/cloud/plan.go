package cloud

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Plan is the subset of `tofu show -json <plan>` the review policy reads.
type Plan struct {
	FormatVersion   string           `json:"format_version"`
	ResourceChanges []ResourceChange `json:"resource_changes"`
}

// ResourceChange is one planned resource action.
type ResourceChange struct {
	Address string `json:"address"`
	Mode    string `json:"mode"`
	Type    string `json:"type"`
	Change  struct {
		Actions      []string       `json:"actions"`
		Before       map[string]any `json:"before"`
		After        map[string]any `json:"after"`
		AfterUnknown map[string]any `json:"after_unknown"`
		// Importing is set when the plan adopts an existing object into
		// state (an `import` block), whatever the action is.
		Importing json.RawMessage `json:"importing"`
	} `json:"change"`
}

// Inventory lists names that existed before WSLAB touched the project,
// keyed by OpenTofu resource type (from the preflight before-inventory).
type Inventory map[string][]string

// allowedTypes is the closed set of resource types the study module may
// manage. Authoritative IAM types (policy/binding) are deliberately absent.
var allowedTypes = map[string]bool{
	"google_artifact_registry_repository":              true,
	"google_artifact_registry_repository_iam_member":   true,
	"google_certificate_manager_certificate":           true,
	"google_certificate_manager_certificate_map":       true,
	"google_certificate_manager_certificate_map_entry": true,
	"google_certificate_manager_dns_authorization":     true,
	"google_compute_address":                           true,
	"google_compute_global_address":                    true,
	"google_compute_network":                           true,
	"google_compute_router":                            true,
	"google_compute_router_nat":                        true,
	"google_compute_security_policy":                   true,
	"google_compute_ssl_policy":                        true,
	"google_compute_subnetwork":                        true,
	"google_container_cluster":                         true,
	"google_container_node_pool":                       true,
	"google_dns_managed_zone":                          true,
	"google_dns_record_set":                            true,
	"google_iam_workload_identity_pool":                true,
	"google_iam_workload_identity_pool_provider":       true,
	"google_project_iam_member":                        true,
	"google_project_service":                           true,
	"google_secret_manager_secret":                     true,
	"google_secret_manager_secret_iam_member":          true,
	"google_service_account":                           true,
	"google_storage_bucket":                            true,
	"google_storage_bucket_iam_member":                 true,
}

var allowedServices = map[string]bool{
	"aiplatform.googleapis.com":       true, // Vertex AI model metadata (owner card 2026-12-09); inference stays off in P07
	"artifactregistry.googleapis.com": true, "certificatemanager.googleapis.com": true,
	"cloudresourcemanager.googleapis.com": true, "compute.googleapis.com": true,
	"container.googleapis.com": true, "dns.googleapis.com": true, "iam.googleapis.com": true,
	"iamcredentials.googleapis.com": true, "iap.googleapis.com": true, "logging.googleapis.com": true,
	"monitoring.googleapis.com": true, "networkservices.googleapis.com": true,
	"secretmanager.googleapis.com": true, "serviceusage.googleapis.com": true,
	"storage.googleapis.com": true, "sts.googleapis.com": true,
}

var allowedProjectRoles = map[string]bool{
	"roles/logging.logWriter": true, "roles/monitoring.metricWriter": true,
	"roles/monitoring.viewer": true, "roles/stackdriver.resourceMetadata.writer": true,
	"roles/iap.httpsResourceAccessor": true,
}

// allowedResourceRoles are the only roles the module may grant on its own
// buckets, secrets and registry (additive members only).
var allowedResourceRoles = map[string]bool{
	"roles/secretmanager.secretAccessor": true, "roles/storage.objectUser": true,
	"roles/artifactregistry.reader": true, "roles/artifactregistry.writer": true,
}

// PublishWorkflow is the workflow whose GitHub identity publishes main
// candidates (ADR-0015); PreviewWorkflow publishes branch previews into the
// separate preview repository through its own pool (ADR-0015 A5).
const (
	PublishWorkflow = ".github/workflows/publish-candidate.yml"
	PreviewWorkflow = ".github/workflows/publish-preview.yml"
	// previewProviderID is the only provider that may carry the preview condition.
	previewProviderID = "wslab-preview"
)

// VertexRole is the one model-invocation role; MainWorkerSubject is the only
// principal the plan may grant it to (live inference runs in main only).
const (
	VertexRole        = "roles/aiplatform.user"
	MainWorkerSubject = "/subject/ns/wslab-main/sa/wslab-worker"
)

// FederationCondition is the attribute condition of the GitHub workload
// identity provider: the locked repository and owner by numeric id, main
// only, the two publication events and the publication workflow at main.
func FederationCondition(l TargetLock) string {
	return strings.Join([]string{
		"assertion.repository_id == '" + strings.TrimPrefix(l.RepositoryKey, "github:") + "'",
		"assertion.repository_owner_id == '" + l.RepositoryOwnerID + "'",
		"assertion.ref == 'refs/heads/main'",
		"assertion.event_name in ['push', 'workflow_dispatch']",
		"assertion.workflow_ref == '" + l.Repository + "/" + PublishWorkflow + "@refs/heads/main'",
	}, " && ")
}

// PreviewFederationCondition is the condition of the preview provider: the
// same repository and owner, the preview workflow as defined on main, and
// only an explicit workflow_dispatch (never a push of a branch).
func PreviewFederationCondition(l TargetLock) string {
	return strings.Join([]string{
		"assertion.repository_id == '" + strings.TrimPrefix(l.RepositoryKey, "github:") + "'",
		"assertion.repository_owner_id == '" + l.RepositoryOwnerID + "'",
		"assertion.ref == 'refs/heads/main'",
		"assertion.event_name == 'workflow_dispatch'",
		"assertion.workflow_ref == '" + l.Repository + "/" + PreviewWorkflow + "@refs/heads/main'",
	}, " && ")
}

// fixedPoolAddress is the only node pool the envelope allows (ADR-0015).
const fixedPoolAddress = "google_container_node_pool.fixed"

// maxNodeDiskGiB is the boot disk of the fixed node.
const maxNodeDiskGiB = 50

// nameKeys are the attributes that carry a resource's own name, the
// type-specific short ids first. In state (the `before` of an update or a
// delete) `name` is the full resource path for several types, for example
// projects/<number>/secrets/<id>, while a create plan does not know it yet.
//
// A workload identity provider carries its pool's id as well as its own, so
// the provider id comes first.
var nameKeys = []string{"account_id", "repository_id", "secret_id", "workload_identity_pool_provider_id", "workload_identity_pool_id", "name"}

// ownName returns the attribute and the short name a resource is known by:
// the first set name key, reduced to its last path segment, which is the
// form the before-inventory records.
func ownName(attrs map[string]any) (key, name string, ok bool) {
	for _, k := range nameKeys {
		if n, _ := attrs[k].(string); n != "" {
			return k, n[strings.LastIndex(n, "/")+1:], true
		}
	}
	return "", "", false
}

// CheckPlan applies the review policy to a parsed plan. allowUpdate permits
// in-place updates of owned resources (second and later applies); deletes
// and replacements are always refused here: disposal has its own guarded
// path (destroy-study).
func CheckPlan(l TargetLock, p Plan, inv Inventory, allowUpdate bool) []string {
	var v []string
	bad := func(rc ResourceChange, format string, a ...any) {
		v = append(v, rc.Address+": "+fmt.Sprintf(format, a...))
	}
	if !strings.HasPrefix(p.FormatVersion, "1.") {
		v = append(v, fmt.Sprintf("unsupported plan format_version %q", p.FormatVersion))
	}
	for _, rc := range p.ResourceChanges {
		if rc.Mode == "data" {
			continue
		}
		if !allowedTypes[rc.Type] {
			bad(rc, "resource type %s is not allowed in the study module", rc.Type)
			continue
		}
		if imported(rc) {
			bad(rc, "import refused: the study never adopts an existing resource")
			continue
		}
		acts := strings.Join(rc.Change.Actions, ",")
		switch acts {
		case "no-op", "read":
			continue
		case "create":
		case "update":
			if !allowUpdate {
				bad(rc, "in-place update requires an explicit update review")
			}
		default:
			bad(rc, "action %q refused (no delete or replacement outside destroy-study)", acts)
			continue
		}
		after := rc.Change.After
		if proj, present := after["project"]; present && proj != l.ProjectID {
			bad(rc, "project %v is not the locked project", proj)
		}
		if _, unknown := rc.Change.AfterUnknown["project"]; unknown {
			bad(rc, "project is not known at plan time")
		}
		if s := fmt.Sprint(after); strings.Contains(s, "allUsers") || strings.Contains(s, "allAuthenticatedUsers") {
			bad(rc, "public principal (allUsers/allAuthenticatedUsers) refused")
		}
		switch rc.Type {
		case "google_project_service":
			if !allowedServices[str(after, "service")] {
				bad(rc, "service %q is not in the API allowlist", str(after, "service"))
			}
			if b, _ := after["disable_on_destroy"].(bool); b {
				bad(rc, "disable_on_destroy must be false on a pre-existing project")
			}
		case "google_project_iam_member":
			if r := str(after, "role"); r == VertexRole {
				m := str(after, "member")
				if !strings.HasPrefix(m, "principal://iam.googleapis.com/projects/"+l.ProjectNumber+"/") || !strings.HasSuffix(m, MainWorkerSubject) {
					bad(rc, "%s may be granted only to main's worker identity, not %q", VertexRole, m)
				}
			} else if !allowedProjectRoles[r] {
				bad(rc, "project role %q is not in the allowlist", str(after, "role"))
			}
		case "google_storage_bucket":
			if n := str(after, "name"); !strings.HasPrefix(n, "wslab-"+l.ProjectNumber+"-") {
				bad(rc, "bucket %q must be named wslab-<projectNumber>-*", n)
			}
			if str(after, "public_access_prevention") != "enforced" {
				bad(rc, "bucket must enforce public access prevention")
			}
			if b, _ := after["force_destroy"].(bool); b {
				bad(rc, "bucket force_destroy must be false")
			}
		case "google_container_node_pool":
			if rc.Address != fixedPoolAddress {
				bad(rc, "the only node pool of the envelope is %s", fixedPoolAddress)
			}
			if n, _ := after["node_count"].(float64); n != 1 {
				bad(rc, "node_count must be exactly 1")
			}
			if a, ok := after["autoscaling"].([]any); ok && len(a) > 0 {
				bad(rc, "node autoscaling is not allowed")
			}
			if mt := nested(after, "node_config", "machine_type"); mt != "e2-standard-8" {
				bad(rc, "machine type %q is not the fixed e2-standard-8", mt)
			}
			if d, _ := nestedAny(after, "node_config", "disk_size_gb").(float64); d > maxNodeDiskGiB {
				bad(rc, "node disk of %v GiB exceeds the fixed %d GiB", d, maxNodeDiskGiB)
			}
			if s, _ := nestedAny(after, "upgrade_settings", "max_surge").(float64); s != 0 {
				bad(rc, "max_surge must be 0: an upgrade may not add a second node")
			}
			oneZone(rc, after, l.Zone, bad)
		case "google_container_cluster":
			if b, _ := after["remove_default_node_pool"].(bool); !b {
				bad(rc, "remove_default_node_pool must be true")
			}
			if b, _ := after["deletion_protection"].(bool); !b {
				bad(rc, "deletion_protection must be true outside destroy-study")
			}
			if b, _ := after["enable_autopilot"].(bool); b {
				bad(rc, "Autopilot is not allowed: the envelope is one fixed node")
			}
			if b, _ := nestedAny(after, "cluster_autoscaling", "enabled").(bool); b {
				bad(rc, "cluster autoscaling (node auto-provisioning) is not allowed")
			}
			if pools, _ := after["node_pool"].([]any); len(pools) > 1 {
				bad(rc, "the cluster may hold one node pool, the plan shows %d", len(pools))
			}
			oneZone(rc, after, l.Zone, bad)
		case "google_artifact_registry_repository":
			if b, _ := nestedAny(after, "docker_config", "immutable_tags").(bool); !b {
				bad(rc, "docker_config.immutable_tags must be true: a published tag is never moved")
			}
			// Deleting image versions starts only as a reviewed change of
			// this rule, with the dry-run result of a published candidate.
			if b, _ := after["cleanup_policy_dry_run"].(bool); !b {
				bad(rc, "cleanup_policy_dry_run must be true")
			}
		case "google_compute_security_policy":
			rules, _ := after["rule"].([]any)
			for _, r := range rules {
				rule, _ := r.(map[string]any)
				m, _ := nestedAny(rule, "match", "expr").([]any)
				if len(m) == 0 {
					continue
				}
				e, _ := m[0].(map[string]any)
				if pat := captureGroup(str(e, "expression")); pat != "" {
					bad(rc, "rule %v matches %q, and the edge refuses a pattern with a capture group", rule["priority"], pat)
				}
			}
		case "google_iam_workload_identity_pool_provider":
			want := FederationCondition(l)
			if str(after, "workload_identity_pool_provider_id") == previewProviderID {
				want = PreviewFederationCondition(l)
			}
			if got := str(after, "attribute_condition"); got != want {
				bad(rc, "attribute_condition %q is not the publication condition of the lock", got)
			}
		case "google_storage_bucket_iam_member":
			if b := str(after, "bucket"); !strings.HasPrefix(b[strings.LastIndex(b, "/")+1:], "wslab-"+l.ProjectNumber+"-") {
				bad(rc, "grant on bucket %q, which is not a study bucket", b)
			}
		case "google_secret_manager_secret_iam_member", "google_artifact_registry_repository_iam_member":
			key := map[string]string{"google_secret_manager_secret_iam_member": "secret_id", "google_artifact_registry_repository_iam_member": "repository"}[rc.Type]
			// A grant on a resource created by the same plan does not know
			// its id yet; that resource is name-checked on its own.
			if _, unknown := rc.Change.AfterUnknown[key]; !unknown {
				if n := str(after, key); !strings.HasPrefix(n[strings.LastIndex(n, "/")+1:], "wslab") {
					bad(rc, "grant on %s %q, which lacks the wslab prefix", key, n)
				}
			}
		case "google_dns_record_set":
			// On a first apply the ACME record's name comes from a DNS
			// authorization the same plan creates; Google names it inside
			// that authorization's domain, so it is accepted only when the
			// plan authorizes exactly the delegated zone.
			if _, unknown := rc.Change.AfterUnknown["name"]; unknown {
				if !authorizesZone(p, l.DNSZone) {
					bad(rc, "record name is unknown and no DNS authorization of this plan covers %s", l.DNSZone)
				}
			} else if n := strings.TrimSuffix(str(after, "name"), "."); n != l.DNSZone && !strings.HasSuffix(n, "."+l.DNSZone) {
				bad(rc, "record %q is outside the delegated zone %s", n, l.DNSZone)
			}
			if _, unknown := rc.Change.AfterUnknown["managed_zone"]; !unknown && !strings.HasPrefix(str(after, "managed_zone"), "wslab") {
				bad(rc, "managed zone %q lacks the wslab prefix", str(after, "managed_zone"))
			}
		}
		if strings.HasSuffix(rc.Type, "_iam_member") && rc.Type != "google_project_iam_member" && !allowedResourceRoles[str(after, "role")] {
			bad(rc, "role %q is not in the resource role allowlist", str(after, "role"))
		}
		if rc.Type == "google_project_service" || strings.HasSuffix(rc.Type, "_iam_member") || rc.Type == "google_dns_record_set" || rc.Type == "google_certificate_manager_certificate_map_entry" {
			continue
		}
		k, n, ok := ownName(after)
		if !ok {
			bad(rc, "the resource has no name the ownership rules can check")
			continue
		}
		if !strings.HasPrefix(n, "wslab") {
			bad(rc, "%s %q lacks the wslab prefix", k, n)
		}
		if acts == "create" && slices.Contains(inv[rc.Type], n) {
			bad(rc, "%s %q collides with a pre-existing resource", k, n)
		}
	}
	sort.Strings(v)
	return v
}

// edgePattern finds the pattern literals of matches() calls in an edge rule.
var edgePattern = regexp.MustCompile(`matches\(r?'([^']*)'\)`)

// captureGroup returns the first matches() pattern of an edge rule expression
// that holds a capture group, or "". The edge accepts such an expression in a
// plan and refuses it at apply, after the other rules of the same policy have
// already changed; `(?:` and the other `(?` forms do not capture.
func captureGroup(expr string) string {
	for _, m := range edgePattern.FindAllStringSubmatch(expr, -1) {
		pat := m[1]
		for i := 0; i < len(pat); i++ {
			switch {
			case pat[i] == '\\':
				i++
			case pat[i] == '(' && !strings.HasPrefix(pat[i+1:], "?"):
				return pat
			}
		}
	}
	return ""
}

// imported reports whether the plan adopts an existing object into state.
func imported(rc ResourceChange) bool {
	raw := strings.TrimSpace(string(rc.Change.Importing))
	return raw != "" && raw != "null"
}

// oneZone refuses a cluster or node pool that is regional or spans zones:
// node_count is per zone, so either would multiply the fixed node.
func oneZone(rc ResourceChange, after map[string]any, zone string, bad func(ResourceChange, string, ...any)) {
	if loc := str(after, "location"); loc != zone {
		bad(rc, "location %q is not the locked zone %s", loc, zone)
	}
	locs, _ := after["node_locations"].([]any)
	for _, z := range locs {
		if z != zone {
			bad(rc, "node location %v is outside the locked zone %s", z, zone)
		}
	}
	if len(locs) > 1 {
		bad(rc, "more than one node location")
	}
}

// ParsePlan decodes `tofu show -json` output.
func ParsePlan(raw []byte) (Plan, error) {
	var p Plan
	if err := json.Unmarshal(raw, &p); err != nil {
		return Plan{}, err
	}
	return p, nil
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func nested(m map[string]any, block, key string) string {
	s, _ := nestedAny(m, block, key).(string)
	return s
}

// nestedAny reads one attribute of the first block of that name.
func nestedAny(m map[string]any, block, key string) any {
	if l, ok := m[block].([]any); ok && len(l) > 0 {
		if b, ok := l[0].(map[string]any); ok {
			return b[key]
		}
	}
	return nil
}

// CheckUnprotectPlan accepts exactly one change: the study cluster's
// deletion_protection going from true to false (first step of
// destroy-study). Anything else in the plan is refused.
func CheckUnprotectPlan(l TargetLock, p Plan) []string {
	var v []string
	changed := 0
	for _, rc := range p.ResourceChanges {
		acts := strings.Join(rc.Change.Actions, ",")
		if rc.Mode == "data" || acts == "no-op" || acts == "read" {
			continue
		}
		changed++
		b, a := rc.Change.Before, rc.Change.After
		if rc.Type != "google_container_cluster" || acts != "update" || str(a, "project") != l.ProjectID ||
			b["deletion_protection"] != true || a["deletion_protection"] != false {
			v = append(v, rc.Address+": only the study cluster's deletion_protection true->false may change")
			continue
		}
		for k, bv := range b {
			if k != "deletion_protection" && fmt.Sprint(bv) != fmt.Sprint(a[k]) && a[k] != nil {
				v = append(v, rc.Address+": attribute "+k+" would also change")
			}
		}
	}
	if changed != 1 {
		v = append(v, fmt.Sprintf("expected exactly one change, plan has %d", changed))
	}
	sort.Strings(v)
	return v
}

// CheckDestroyPlan applies the destroy-study policy: every managed resource
// change is a delete of an allowed type in the locked project, every
// labelled resource carries this study's owner token, every named resource
// carries the wslab prefix and none of them is in the before-inventory
// (pre-existing resources are never adopted, so never deleted). The
// cluster's deletion_protection is left to the provider, which refuses to
// delete a protected cluster; destroy.sh clears it in a separately reviewed
// unprotect step.
func CheckDestroyPlan(l TargetLock, p Plan, inv Inventory) []string {
	var v []string
	bad := func(rc ResourceChange, format string, a ...any) {
		v = append(v, rc.Address+": "+fmt.Sprintf(format, a...))
	}
	if !strings.HasPrefix(p.FormatVersion, "1.") {
		v = append(v, fmt.Sprintf("unsupported plan format_version %q", p.FormatVersion))
	}
	deletes := 0
	for _, rc := range p.ResourceChanges {
		if rc.Mode == "data" {
			continue
		}
		if !allowedTypes[rc.Type] {
			bad(rc, "resource type %s is not allowed in the study module", rc.Type)
			continue
		}
		if acts := strings.Join(rc.Change.Actions, ","); acts != "delete" {
			bad(rc, "action %q refused in a destroy plan", acts)
			continue
		}
		deletes++
		before := rc.Change.Before
		if proj, present := before["project"]; present && proj != l.ProjectID {
			bad(rc, "project %v is not the locked project", proj)
		}
		// Every type that can carry labels records terraform_labels in
		// state, and the provider's default labels put the owner token
		// there. Such a resource without the token was not made by this
		// study, whatever its name is.
		labels, labelled := before["terraform_labels"].(map[string]any)
		if !labelled {
			labels, _ = before["labels"].(map[string]any)
			labelled = len(labels) > 0
		}
		if labelled && labels["owner-token"] != l.StudyOwnerToken {
			bad(rc, "owner-token label %v is not this study's", labels["owner-token"])
		}
		if rc.Type == "google_project_service" || strings.HasSuffix(rc.Type, "_iam_member") || rc.Type == "google_dns_record_set" || rc.Type == "google_certificate_manager_certificate_map_entry" {
			continue
		}
		k, n, ok := ownName(before)
		if !ok {
			bad(rc, "the resource has no name the ownership rules can check")
			continue
		}
		if !strings.HasPrefix(n, "wslab") {
			bad(rc, "%s %q lacks the wslab prefix", k, n)
		}
		if slices.Contains(inv[rc.Type], n) {
			bad(rc, "%s %q is a pre-existing resource", k, n)
		}
	}
	if deletes == 0 {
		v = append(v, "destroy plan deletes nothing")
	}
	sort.Strings(v)
	return v
}

// authorizesZone reports whether the plan creates a Certificate Manager DNS
// authorization for exactly zone.
func authorizesZone(p Plan, zone string) bool {
	for _, rc := range p.ResourceChanges {
		if rc.Type == "google_certificate_manager_dns_authorization" && slices.Contains(rc.Change.Actions, "create") &&
			strings.TrimSuffix(str(rc.Change.After, "domain"), ".") == zone {
			return true
		}
	}
	return false
}
