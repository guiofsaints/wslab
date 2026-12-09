package cloud

import (
	"encoding/json"
	"fmt"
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
		Actions []string       `json:"actions"`
		Before  map[string]any `json:"before"`
		After   map[string]any `json:"after"`
	} `json:"change"`
}

// Inventory lists names that existed before RDV2 touched the project,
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

// nameKeys are the attributes that carry a resource's own name, the
// type-specific short ids first. In state (the `before` of an update or a
// delete) `name` is the full resource path for several types, for example
// projects/<number>/secrets/<id>, while a create plan does not know it yet.
var nameKeys = []string{"account_id", "repository_id", "secret_id", "workload_identity_pool_id", "workload_identity_pool_provider_id", "name"}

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
		if proj, ok := after["project"].(string); ok && proj != l.ProjectID {
			bad(rc, "project %q is not the locked project", proj)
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
			if !allowedProjectRoles[str(after, "role")] {
				bad(rc, "project role %q is not in the allowlist", str(after, "role"))
			}
		case "google_storage_bucket":
			if n := str(after, "name"); !strings.HasPrefix(n, "rdv2-"+l.ProjectNumber+"-") {
				bad(rc, "bucket %q must be named rdv2-<projectNumber>-*", n)
			}
			if str(after, "public_access_prevention") != "enforced" {
				bad(rc, "bucket must enforce public access prevention")
			}
			if b, _ := after["force_destroy"].(bool); b {
				bad(rc, "bucket force_destroy must be false")
			}
		case "google_container_node_pool":
			if n, _ := after["node_count"].(float64); n != 1 {
				bad(rc, "node_count must be exactly 1")
			}
			if a, ok := after["autoscaling"].([]any); ok && len(a) > 0 {
				bad(rc, "node autoscaling is not allowed")
			}
			if mt := nested(after, "node_config", "machine_type"); mt != "e2-standard-8" {
				bad(rc, "machine type %q is not the fixed e2-standard-8", mt)
			}
		case "google_container_cluster":
			if b, _ := after["remove_default_node_pool"].(bool); !b {
				bad(rc, "remove_default_node_pool must be true")
			}
			if b, _ := after["deletion_protection"].(bool); !b {
				bad(rc, "deletion_protection must be true outside destroy-study")
			}
		}
		if rc.Type == "google_project_service" || strings.HasSuffix(rc.Type, "_iam_member") || rc.Type == "google_dns_record_set" || rc.Type == "google_certificate_manager_certificate_map_entry" {
			continue
		}
		if k, n, ok := ownName(after); ok {
			if !strings.HasPrefix(n, "rdv2") {
				bad(rc, "%s %q lacks the rdv2 prefix", k, n)
			}
			if acts == "create" && slices.Contains(inv[rc.Type], n) {
				bad(rc, "%s %q collides with a pre-existing resource", k, n)
			}
		}
	}
	sort.Strings(v)
	return v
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
	if l, ok := m[block].([]any); ok && len(l) > 0 {
		if b, ok := l[0].(map[string]any); ok {
			return str(b, key)
		}
	}
	return ""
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
// carries the rdv2 prefix and none of them is in the before-inventory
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
		if proj, ok := before["project"].(string); ok && proj != l.ProjectID {
			bad(rc, "project %q is not the locked project", proj)
		}
		labels, _ := before["terraform_labels"].(map[string]any)
		if len(labels) == 0 {
			labels, _ = before["labels"].(map[string]any)
		}
		if len(labels) > 0 && labels["owner-token"] != l.StudyOwnerToken {
			bad(rc, "owner-token label %v is not this study's", labels["owner-token"])
		}
		if rc.Type == "google_project_service" || strings.HasSuffix(rc.Type, "_iam_member") || rc.Type == "google_dns_record_set" || rc.Type == "google_certificate_manager_certificate_map_entry" {
			continue
		}
		if k, n, ok := ownName(before); ok {
			if !strings.HasPrefix(n, "rdv2") {
				bad(rc, "%s %q lacks the rdv2 prefix", k, n)
			}
			if slices.Contains(inv[rc.Type], n) {
				bad(rc, "%s %q is a pre-existing resource", k, n)
			}
		}
	}
	if deletes == 0 {
		v = append(v, "destroy plan deletes nothing")
	}
	sort.Strings(v)
	return v
}
