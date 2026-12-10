package cloud

// Cloud realization of the lifecycle effects for page environments
// (RDV2-WS-P07-A20, ADR-0015 A4). The lifecycle engine and its file ledger
// run on the operator device under one lock (the single writer); capacity is
// the shared, generation-conditional admission ledger in Cloud Storage, and
// the evidence of every teardown is written once to the backups bucket and
// read back before anything is deleted. The Kubernetes API is reached over
// HTTPS with the operator's short-lived token and normal TLS verification.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/deployment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
)

// Kube is a minimal Kubernetes API client.
type Kube struct {
	Server string // https://<control plane DNS endpoint>
	Token  func() (string, error)
	Client *http.Client
}

var kubeHTTP = &http.Client{Timeout: 30 * time.Second}

// ErrNotFound reports an object the API server does not have.
var ErrNotFound = errors.New("not found")

// errKubeConflict is HTTP 409. A namespace that is already terminating
// answers a second delete with it.
var errKubeConflict = errors.New("conflict")

func (k Kube) do(method, path, ctype string, body []byte, out any) error {
	tok, err := k.Token()
	if err != nil {
		return fmt.Errorf("kube token: %w", err)
	}
	req, err := http.NewRequest(method, k.Server+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	c := k.Client
	if c == nil {
		c = kubeHTTP
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusConflict:
		return fmt.Errorf("%s %s: %w", method, path, errKubeConflict)
	case resp.StatusCode >= 300:
		return fmt.Errorf("%s %s: HTTP %d", method, path, resp.StatusCode)
	case out != nil:
		return json.Unmarshal(raw, out)
	}
	return nil
}

// kobj is the part of a Kubernetes object the effects read.
type kobj struct {
	Metadata struct {
		Name              string            `json:"name"`
		UID               string            `json:"uid"`
		CreationTimestamp string            `json:"creationTimestamp"`
		DeletionTimestamp string            `json:"deletionTimestamp,omitempty"`
		Labels            map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec   json.RawMessage `json:"spec,omitempty"`
	Status json.RawMessage `json:"status,omitempty"`
}

type klist struct {
	Items []json.RawMessage `json:"items"`
}

// ObjectStore writes evidence objects once and reads them back.
type ObjectStore interface {
	Create(name string, data []byte) error // ErrExists if present
	Read(name string) ([]byte, error)
}

// ErrExists reports a write-once object that is already present.
var ErrExists = errors.New("object exists")

// GCSObjects is a write-once object store in one bucket.
type GCSObjects struct {
	Bucket  string
	Token   func() (string, error)
	Client  *http.Client
	BaseURL string // tests override https://storage.googleapis.com
}

func (g GCSObjects) store() GCSLedgerStore {
	return GCSLedgerStore{Bucket: g.Bucket, Token: g.Token, Client: g.Client, BaseURL: g.BaseURL}
}

// Create uploads name only if no object of that name exists.
func (g GCSObjects) Create(name string, data []byte) error {
	s := g.store()
	u := fmt.Sprintf("%s/upload/storage/v1/b/%s/o?uploadType=media&ifGenerationMatch=0&name=%s", s.base(), url.PathEscape(g.Bucket), url.QueryEscape(name))
	resp, err := s.do(http.MethodPost, u, data)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusPreconditionFailed:
		return ErrExists
	case resp.StatusCode >= 300:
		return fmt.Errorf("evidence upload %s: HTTP %d", name, resp.StatusCode)
	}
	return nil
}

// Read downloads name.
func (g GCSObjects) Read(name string) ([]byte, error) {
	s := g.store()
	resp, err := s.do(http.MethodGet, fmt.Sprintf("%s/storage/v1/b/%s/o/%s?alt=media", s.base(), url.PathEscape(g.Bucket), url.PathEscape(name)), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("evidence read %s: HTTP %d", name, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

// EnvEffects realizes the lifecycle effects of page environments.
type EnvEffects struct {
	Kube     Kube
	Ledger   LedgerStore
	Slots    map[string]int
	Evidence ObjectStore
	Bucket   string // for the retained location gs://<Bucket>/...
	Now      func() time.Time
	Poll     time.Duration
	Timeout  time.Duration
	// App materializes application environments (RDV2-WS-P08); nil keeps
	// the P07 page-only behavior (adopt, never materialize).
	App *Materializer
}

var _ lifecycle.Effects = (*EnvEffects)(nil)

const envLabel = "rdv2.dev/environment"

func appPath(id string) string {
	return "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/rdv2-" + id
}
func nsPath(id string) string { return "/api/v1/namespaces/rdv2-" + id }
func nsList(id, api, plural string) string {
	return fmt.Sprintf("%s/namespaces/rdv2-%s/%s", api, id, plural)
}

const (
	appsAPI    = "/apis/apps/v1"
	coreAPI    = "/api/v1"
	gatewayAPI = "/apis/gateway.networking.k8s.io/v1"
)

// Admit reserves the environment's slot (idempotent for the same
// incarnation); a full kind is refused before anything is recorded.
func (x *EnvEffects) Admit(st *lifecycle.State) error {
	return Update(x.Ledger, func(l ReservationLedger) (ReservationLedger, bool, error) {
		return Reserve(l, x.Slots, Reservation{EnvID: st.ID, Kind: string(st.Kind), Incarnation: st.Incarnation, Since: x.Now().UTC()})
	})
}

// Materialize creates or updates an application environment
// (materialize.go). Page environments of P07 are adopted, never
// materialized.
func (x *EnvEffects) Materialize(st *lifecycle.State, real *lifecycle.Realization, kind lifecycle.OpKind) error {
	return x.materialize(st, real, kind)
}

// Inventory lists the environment's Application and namespace. An object
// with the environment's name but not its label is foreign: refused.
func (x *EnvEffects) Inventory(st *lifecycle.State) ([]lifecycle.Resource, error) {
	var out []lifecycle.Resource
	for _, r := range []struct{ typ, path, name string }{
		{"argocd-application", appPath(st.ID), "argocd/rdv2-" + st.ID},
		{"namespace", nsPath(st.ID), "rdv2-" + st.ID},
	} {
		var o kobj
		err := x.Kube.do(http.MethodGet, r.path, "", nil, &o)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if o.Metadata.Labels[envLabel] != st.ID {
			return nil, fmt.Errorf("%s %s is not labelled %s=%s: foreign object refused", r.typ, r.name, envLabel, st.ID)
		}
		out = append(out, lifecycle.Resource{Type: r.typ, Name: r.name, ID: o.Metadata.UID, Created: o.Metadata.CreationTimestamp})
	}
	if x.App == nil {
		return out, nil
	}
	for _, id := range deployment.StackSecretIDs(st.ID, false) {
		s, err := x.App.Secrets.Get(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if s.Labels[secretEnvLabel] != st.ID || s.Labels[secretOwnerLabel] != strings.ToLower(st.OwnerToken) {
			return nil, fmt.Errorf("secret %s is not labelled for %s incarnation %d: foreign secret refused", id, st.ID, st.Incarnation)
		}
		out = append(out, lifecycle.Resource{Type: "secret", Name: id, ID: s.CreateTime, Created: s.CreateTime})
	}
	return out, nil
}

// Fence marks the admission slot releasing, stops Argo CD from restoring
// the environment, then removes its public routes: the host answers 404
// from here on.
func (x *EnvEffects) Fence(st *lifecycle.State) error {
	// The slot is marked releasing first: held until verified cleanup, but
	// no longer an active environment.
	if err := Update(x.Ledger, func(l ReservationLedger) (ReservationLedger, bool, error) {
		next, err := MarkReleasing(l, st.ID, st.Incarnation)
		return next, err == nil, err
	}); err != nil {
		return fmt.Errorf("mark the admission slot releasing: %w", err)
	}
	if err := x.Kube.do(http.MethodPatch, appPath(st.ID), "application/merge-patch+json", []byte(`{"spec":{"syncPolicy":null}}`), nil); err != nil && !errors.Is(err, ErrNotFound) {
		return fmt.Errorf("disable sync: %w", err)
	}
	// The routes are evidence too: they are written once, before they are
	// deleted, where the export finds them (a resumed fence keeps the
	// first copy).
	items, routes, err := x.sanitized(st.ID, gatewayAPI, "httproutes")
	if err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(items, "", "  ")
	if err := x.Evidence.Create(evidencePrefix(st)+"httproutes.json", raw); err != nil && !errors.Is(err, ErrExists) {
		return fmt.Errorf("record the routes before fencing: %w", err)
	}
	for _, n := range routes {
		if err := x.Kube.do(http.MethodDelete, nsList(st.ID, gatewayAPI, "httproutes")+"/"+n, "", nil, nil); err != nil && !errors.Is(err, ErrNotFound) {
			return fmt.Errorf("delete route %s: %w", n, err)
		}
	}
	if left, err := x.names(st.ID, gatewayAPI, "httproutes"); err != nil || len(left) > 0 {
		return fmt.Errorf("routes still present after fencing: %v %v", left, err)
	}
	return nil
}

// DetachAccess has nothing to detach in the cloud (no local selector).
func (x *EnvEffects) DetachAccess(*lifecycle.State) error { return nil }

// Drain: a page environment has no dispatch work. An application
// environment waits for its queued dispatch work (outbox rows pending or
// inflight) to settle, bounded by until and by two minutes of operator
// time, then reports the executions left waiting; they are recorded, never
// marked successful or refunded (the same rule as the local engine).
func (x *EnvEffects) Drain(st *lifecycle.State, until time.Time) (string, error) {
	deps, err := x.names(st.ID, appsAPI, "deployments")
	if err != nil {
		return "", err
	}
	app := false
	for _, d := range deps {
		app = app || d != "rdv2-page"
	}
	if !app {
		return "page environment: no dispatch work in flight", nil
	}
	if x.App == nil || x.App.Query == nil {
		return "", fmt.Errorf("%s runs application workloads and no database access is configured to drain them", st.ID)
	}
	if bound := x.Now().Add(2 * time.Minute); until.After(bound) {
		until = bound
	}
	for {
		n, err := x.App.Query(st, "select count(*) from integration.outbox where status in ('pending','inflight')")
		if err != nil {
			return "", err
		}
		if n == "0" || x.Now().After(until) {
			waiting, err := x.App.Query(st, "select coalesce(string_agg(state || '=' || n, ','), 'none') from (select state, count(*) n from rdv2_customer_service.executions where state not in ('succeeded','rejected','expired','failed') group by state order by state) s")
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("outbox open=%s; non-terminal executions left waiting at teardown: %s", n, waiting), nil
		}
		time.Sleep(x.Poll)
	}
}

// appEvidence are the sanitized database exports of an application
// environment: identities, states and counts, never payloads or secrets.
var appEvidence = map[string]string{
	"ownership.json":        "select coalesce(json_agg(o), '[]') from (select environment_id, environment_kind, repository_key, created_by_event, initialized_by_release, created_at from rdv2_foundation.environment_ownership) o",
	"executions.json":       "select coalesce(json_agg(e order by e.created_at), '[]') from (select execution_id, tenant_id, state, error_code, workflow_id, workflow_run_id, created_at, updated_at, case when state in ('succeeded','rejected','expired','failed') then 'terminal' else 'left_waiting_at_teardown' end as disposition from rdv2_customer_service.executions) e",
	"execution-events.json": "select coalesce(json_agg(x), '[]') from (select execution_id, sequence, actor_kind, action, from_state, to_state, outcome_code, occurred_at from rdv2_customer_service.execution_events order by execution_id, sequence) x",
	"usage-events.json":     "select coalesce(json_agg(u), '[]') from (select execution_id, attempt_kind, attempt_ordinal, observation, origin, outcome, model_mode, provider from rdv2_customer_service.usage_events order by execution_id, attempt_kind, attempt_ordinal, observation) u",
	"outbox.json":           "select coalesce(json_agg(o), '[]') from (select kind, status, count(*) as n from integration.outbox group by kind, status order by kind, status) o",
}

// StopWriters scales every deployment of the namespace to zero.
func (x *EnvEffects) StopWriters(st *lifecycle.State) error {
	deps, err := x.names(st.ID, appsAPI, "deployments")
	if err != nil {
		return err
	}
	for _, d := range deps {
		if err := x.Kube.do(http.MethodPatch, nsList(st.ID, appsAPI, "deployments")+"/"+d, "application/merge-patch+json", []byte(`{"spec":{"replicas":0}}`), nil); err != nil {
			return fmt.Errorf("scale %s to zero: %w", d, err)
		}
	}
	return nil
}

// Export writes sanitized evidence of the environment (object identities,
// Application source and status, events; never Secret or ConfigMap data)
// to dest and, write-once, to gs://<bucket>/evidence/<id>/i<incarnation>/,
// then reads every object back and compares its digest.
func (x *EnvEffects) Export(st *lifecycle.State, dest string) (*lifecycle.Retained, error) {
	files := map[string][]byte{}
	records := map[string]int{}
	var app kobj
	if err := x.Kube.do(http.MethodGet, appPath(st.ID), "", nil, &app); err == nil {
		files["application.json"], _ = json.MarshalIndent(map[string]any{"metadata": app.Metadata, "spec": app.Spec, "status": app.Status}, "", "  ")
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	prefix := evidencePrefix(st)
	for _, k := range []struct{ api, plural string }{{coreAPI, "pods"}, {appsAPI, "deployments"}, {coreAPI, "services"}, {gatewayAPI, "httproutes"}, {coreAPI, "configmaps"}, {coreAPI, "events"}} {
		if k.plural == "httproutes" {
			// Fence deleted the routes after writing them here.
			if fenced, err := x.Evidence.Read(prefix + "httproutes.json"); err == nil {
				var items []map[string]any
				if err := json.Unmarshal(fenced, &items); err != nil {
					return nil, fmt.Errorf("fenced routes %shttproutes.json: %w", prefix, err)
				}
				records[k.plural] = len(items)
				files[k.plural+".json"] = fenced
				continue
			}
		}
		items, _, err := x.sanitized(st.ID, k.api, k.plural)
		if err != nil {
			return nil, err
		}
		records[k.plural] = len(items)
		files[k.plural+".json"], _ = json.MarshalIndent(items, "", "  ")
	}
	if x.App != nil && x.App.Query != nil {
		if _, err := x.names(st.ID, appsAPI, "statefulsets"); err == nil {
			for name, q := range appEvidence {
				out, err := x.App.Query(st, q)
				if err != nil {
					return nil, fmt.Errorf("export %s: %w", name, err)
				}
				if !json.Valid([]byte(out)) {
					return nil, fmt.Errorf("export %s: not JSON", name)
				}
				files[name] = []byte(out)
			}
		}
	}
	meta, _ := json.MarshalIndent(map[string]any{"environment": st.ID, "kind": st.Kind, "incarnation": st.Incarnation,
		"generation": st.Generation, "release": st.Release, "revision": st.Revision, "resources": st.Resources,
		"exportedAt": x.Now().UTC()}, "", "  ")
	files["environment.json"] = meta
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return nil, err
	}
	sums := map[string]string{}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		sum := sha256.Sum256(files[n])
		sums[n] = hex.EncodeToString(sum[:])
		if err := os.WriteFile(filepath.Join(dest, n), files[n], 0o600); err != nil {
			return nil, err
		}
		// Write once. A resumed teardown finds its first export: that object
		// is the retained evidence, and its own digest is recorded.
		created := true
		if err := x.Evidence.Create(prefix+n, files[n]); errors.Is(err, ErrExists) {
			created = false
		} else if err != nil {
			return nil, err
		}
		back, err := x.Evidence.Read(prefix + n)
		if err != nil {
			return nil, err
		}
		got := sha256.Sum256(back)
		if created && hex.EncodeToString(got[:]) != sums[n] {
			return nil, fmt.Errorf("evidence %s%s read back with another digest", prefix, n)
		}
		sums[n] = hex.EncodeToString(got[:])
	}
	return &lifecycle.Retained{Dir: "gs://" + x.Bucket + "/" + prefix, Files: sums, Records: records, Verified: x.Now().UTC()}, nil
}

func evidencePrefix(st *lifecycle.State) string {
	return fmt.Sprintf("evidence/%s/i%d/", st.ID, st.Incarnation)
}

// sanitized lists one kind in the environment's namespace as sanitized
// objects, with their names.
func (x *EnvEffects) sanitized(id, api, plural string) ([]map[string]any, []string, error) {
	var l klist
	if err := x.Kube.do(http.MethodGet, nsList(id, api, plural), "", nil, &l); err != nil && !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}
	items := make([]map[string]any, 0, len(l.Items))
	names := make([]string, 0, len(l.Items))
	for _, raw := range l.Items {
		var o map[string]any
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, nil, err
		}
		s := sanitize(plural, o)
		items = append(items, s)
		if n, ok := s["name"].(string); ok {
			names = append(names, n)
		}
	}
	return items, names, nil
}

// sanitize keeps identities and states, never data, of an exported object.
func sanitize(plural string, o map[string]any) map[string]any {
	md, _ := o["metadata"].(map[string]any)
	out := map[string]any{"name": md["name"], "uid": md["uid"], "creationTimestamp": md["creationTimestamp"], "labels": md["labels"]}
	switch plural {
	case "events":
		for _, k := range []string{"reason", "message", "type", "count", "lastTimestamp", "involvedObject"} {
			out[k] = o[k]
		}
	case "pods", "deployments", "httproutes":
		out["status"] = o["status"]
	case "services":
		out["spec"] = o["spec"]
	}
	return out
}

// Remove deletes the owned Application first (so nothing recreates the
// namespace), then the namespace, and waits until both are gone. An object
// already being deleted (a resumed teardown finds its namespace
// Terminating, and the API server answers a second delete with 409) is
// waited for, not reported at once. What is still there at the deadline is
// residual, with the namespace's own account of what holds it (on GKE the
// NEG finalizer of a Service the load balancer had used): the teardown
// stays blocked and the same event resumes it later; finalizers are never
// removed here.
func (x *EnvEffects) Remove(st *lifecycle.State, owned []lifecycle.Resource) ([]lifecycle.Resource, error) {
	order := map[string]int{"argocd-application": 0, "namespace": 1, "secret": 2}
	sort.SliceStable(owned, func(i, j int) bool { return order[owned[i].Type] < order[owned[j].Type] })
	var residual []lifecycle.Resource
	var held []string
	for _, r := range owned {
		if r.Type == "secret" {
			if !x.removeSecret(st, r) {
				residual = append(residual, r)
			}
			continue
		}
		path := ""
		switch {
		case r.Type == "argocd-application" && r.Name == "argocd/rdv2-"+st.ID:
			path = appPath(st.ID)
		case r.Type == "namespace" && r.Name == "rdv2-"+st.ID:
			path = nsPath(st.ID)
		default:
			residual = append(residual, r)
			continue
		}
		// Preconditions: only the exact object (uid) recorded at adoption.
		body, _ := json.Marshal(map[string]any{"kind": "DeleteOptions", "apiVersion": "v1", "preconditions": map[string]string{"uid": r.ID}})
		err := x.Kube.do(http.MethodDelete, path, "application/json", body, nil)
		alreadyDeleting := errors.Is(err, errKubeConflict) && x.deleting(path, r.ID)
		if err != nil && !errors.Is(err, ErrNotFound) && !alreadyDeleting {
			residual = append(residual, r)
			continue
		}
		deadline := x.Now().Add(x.Timeout)
		for {
			var o kobj
			err := x.Kube.do(http.MethodGet, path, "", nil, &o)
			if errors.Is(err, ErrNotFound) || err == nil && o.Metadata.UID != r.ID {
				break
			}
			if x.Now().After(deadline) {
				residual = append(residual, r)
				held = append(held, r.Name+holdingConditions(o.Status))
				break
			}
			time.Sleep(x.Poll)
		}
	}
	if len(held) > 0 {
		return residual, fmt.Errorf("still being deleted, resume with the same event later: %s", strings.Join(held, "; "))
	}
	if len(residual) == 0 && x.App != nil && x.App.State != nil {
		// The desired state is removed last: nothing follows it any more.
		if _, err := x.App.State.Remove("environments/"+st.ID, "chore(env): remove "+st.ID+" after verified teardown"); err != nil {
			return residual, fmt.Errorf("remove the desired state of %s: %w", st.ID, err)
		}
	}
	return residual, nil
}

// removeSecret deletes one owned secret (its versions and grants go with
// it) when it is still the recorded one; absence counts as removed.
func (x *EnvEffects) removeSecret(st *lifecycle.State, r lifecycle.Resource) bool {
	if x.App == nil || !strings.HasPrefix(r.Name, "rdv2-"+st.ID+"-") {
		return false
	}
	s, err := x.App.Secrets.Get(r.Name)
	if errors.Is(err, ErrNotFound) {
		return true
	}
	if err != nil || s.CreateTime != r.ID || s.Labels[secretOwnerLabel] != strings.ToLower(st.OwnerToken) {
		return false
	}
	if err := x.App.Secrets.Delete(r.Name, s.Etag); err != nil && !errors.Is(err, ErrNotFound) {
		return false
	}
	_, err = x.App.Secrets.Get(r.Name)
	return errors.Is(err, ErrNotFound)
}

// deleting reports whether the object at path is the recorded one and is
// already being deleted.
func (x *EnvEffects) deleting(path, uid string) bool {
	var o kobj
	return x.Kube.do(http.MethodGet, path, "", nil, &o) == nil && o.Metadata.UID == uid && o.Metadata.DeletionTimestamp != ""
}

// holdingConditions renders the true conditions of a terminating namespace
// (what content or finalizers remain).
func holdingConditions(status json.RawMessage) string {
	var s struct {
		Conditions []struct{ Type, Status, Message string } `json:"conditions"`
	}
	if json.Unmarshal(status, &s) != nil {
		return ""
	}
	var out []string
	for _, c := range s.Conditions {
		if c.Status == "True" {
			out = append(out, c.Type+": "+c.Message)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return " (" + strings.Join(out, "; ") + ")"
}

// Release frees the admission slot after verified cleanup.
func (x *EnvEffects) Release(st *lifecycle.State) error {
	return Update(x.Ledger, func(l ReservationLedger) (ReservationLedger, bool, error) {
		if l.Released[st.ID] >= st.Incarnation {
			return l, false, nil // released by an earlier, interrupted attempt
		}
		next, err := MarkReleasing(l, st.ID, st.Incarnation)
		if err != nil {
			return l, false, err
		}
		next, err = Release(next, st.ID, st.Incarnation, true)
		return next, err == nil, err
	})
}

func (x *EnvEffects) names(id, api, plural string) ([]string, error) {
	var l klist
	if err := x.Kube.do(http.MethodGet, nsList(id, api, plural), "", nil, &l); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]string, 0, len(l.Items))
	for _, raw := range l.Items {
		var o kobj
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		out = append(out, o.Metadata.Name)
	}
	return out, nil
}
