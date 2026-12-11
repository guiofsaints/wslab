package cloud

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
)

// fakeAPI is a minimal Kubernetes API server holding objects by path.
type fakeAPI struct {
	mu      sync.Mutex
	objects map[string]map[string]any // path -> object
	calls   []string
	// hold keeps a deleted namespace Terminating (as the GKE NEG finalizer
	// does) until the test removes it; a second delete answers 409.
	hold map[string]bool
	// controller, when set, runs before every request (a cluster
	// controller acting between the client's calls).
	controller func(f *fakeAPI)
}

func (f *fakeAPI) put(path, name, uid string, labels map[string]string) {
	f.objects[path] = map[string]any{"metadata": map[string]any{"name": name, "uid": uid, "labels": labels, "creationTimestamp": "2026-12-09T21:00:00Z"}}
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if f.controller != nil {
		f.controller(f)
	}
	f.finishNamespaces()
	switch r.Method {
	case http.MethodGet:
		if o, ok := f.objects[r.URL.Path]; ok {
			_ = json.NewEncoder(w).Encode(o)
			return
		}
		var items []any
		for p, o := range f.objects {
			if strings.HasPrefix(p, r.URL.Path+"/") && !strings.Contains(strings.TrimPrefix(p, r.URL.Path+"/"), "/") {
				items = append(items, o)
			}
		}
		if strings.Contains(r.URL.Path, "/namespaces/wslab-") && strings.Count(r.URL.Path, "/") >= 5 {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case http.MethodPatch:
		o, ok := f.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.calls[len(f.calls)-1] += " " + r.Header.Get("Content-Type")
		if r.Header.Get("Content-Type") == "application/json-patch+json" {
			var ops []struct {
				Op, Path string
				Value    any
			}
			body, _ := io.ReadAll(r.Body)
			if json.Unmarshal(body, &ops) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			for _, op := range ops {
				keys := strings.Split(strings.TrimPrefix(op.Path, "/"), "/")
				parent := o
				for _, k := range keys[:len(keys)-1] {
					parent, _ = parent[k].(map[string]any)
					if parent == nil {
						w.WriteHeader(http.StatusUnprocessableEntity)
						return
					}
				}
				last := keys[len(keys)-1]
				switch op.Op {
				case "test":
					if parent[last] != op.Value {
						w.WriteHeader(http.StatusUnprocessableEntity)
						return
					}
				case "replace":
					parent[last] = op.Value
				}
			}
		}
	case http.MethodDelete:
		o, ok := f.objects[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var opts struct {
			Preconditions struct{ UID string } `json:"preconditions"`
		}
		_ = json.Unmarshal(body, &opts)
		md := o["metadata"].(map[string]any)
		if uid := md["uid"]; opts.Preconditions.UID != "" && opts.Preconditions.UID != uid {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if f.hold[r.URL.Path] {
			if _, terminating := md["deletionTimestamp"]; terminating {
				w.WriteHeader(http.StatusConflict) // "the system is ensuring all content is removed"
				return
			}
			md["deletionTimestamp"] = "2026-12-09T21:24:09Z"
			o["status"] = map[string]any{"phase": "Terminating", "conditions": []any{
				map[string]any{"type": "NamespaceContentRemaining", "status": "True", "message": "Some resources are remaining: servicenetworkendpointgroups.networking.gke.io has 1 resource instances"},
				map[string]any{"type": "NamespaceDeletionDiscoveryFailure", "status": "False", "message": "All resources successfully discovered"}}}
			for p := range f.objects {
				if strings.Contains(p, "/namespaces/"+strings.TrimPrefix(r.URL.Path, "/api/v1/namespaces/")+"/") {
					delete(f.objects, p)
				}
			}
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/namespaces/") && strings.Count(r.URL.Path, "/") == 4 {
			if _, terminating := md["deletionTimestamp"]; terminating {
				w.WriteHeader(http.StatusConflict)
				return
			}
			// Namespace deletion removes its objects; one with a finalizer
			// stays, and the namespace with it, Terminating.
			md["deletionTimestamp"] = "2026-12-10T14:51:04Z"
			for p, c := range f.objects {
				if strings.Contains(p, "/namespaces/"+strings.TrimPrefix(r.URL.Path, "/api/v1/namespaces/")+"/") {
					if fin, _ := c["metadata"].(map[string]any)["finalizers"].([]any); len(fin) > 0 {
						o["status"] = map[string]any{"phase": "Terminating", "conditions": []any{
							map[string]any{"type": "NamespaceFinalizersRemaining", "status": "True", "message": "Some content in the namespace has finalizers remaining: " + fin[0].(string) + " in 1 resource instances"}}}
						continue
					}
					delete(f.objects, p)
				}
			}
			f.finishNamespaces()
			return
		}
		delete(f.objects, r.URL.Path)
	}
}

// finishNamespaces removes a Terminating namespace that no longer holds
// any object (unless the test holds it).
func (f *fakeAPI) finishNamespaces() {
	for p, o := range f.objects {
		md := o["metadata"].(map[string]any)
		if _, terminating := md["deletionTimestamp"]; !terminating || f.hold[p] || !strings.HasPrefix(p, "/api/v1/namespaces/") || strings.Count(p, "/") != 4 {
			continue
		}
		empty := true
		for q := range f.objects {
			empty = empty && !strings.Contains(q, "/namespaces/"+strings.TrimPrefix(p, "/api/v1/namespaces/")+"/")
		}
		if empty {
			delete(f.objects, p)
		}
	}
}

type memObjects struct{ m map[string][]byte }

func (o *memObjects) Create(name string, data []byte) error {
	if _, ok := o.m[name]; ok {
		return ErrExists
	}
	o.m[name] = append([]byte(nil), data...)
	return nil
}
func (o *memObjects) Read(name string) ([]byte, error) {
	b, ok := o.m[name]
	if !ok {
		return nil, errors.New("absent")
	}
	return b, nil
}

// The real lifecycle engine with the cloud effects against a fake API
// server: adoption reserves the staging slot and records the exact objects;
// a foreign namespace of the same name is refused; dispose fences (slot
// releasing, sync off, routes gone), stops the page, writes evidence once
// and reads it back before deleting exactly the recorded Application and
// namespace, then frees the slot and leaves a tombstone.
func TestCloudEffectsDisposeAnAdoptedPageEnvironment(t *testing.T) {
	const rev = "0c3d0d95ccb033d6496fe547943bcf4d7b9e6cf9"
	id := "stg-" + rev[:12]
	api := &fakeAPI{objects: map[string]map[string]any{}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	ns := "/api/v1/namespaces/wslab-" + id
	app := "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/wslab-" + id
	api.put(ns, "wslab-"+id, "ns-uid", map[string]string{"wslab.dev/environment": "someone-else"})
	api.put(app, "wslab-"+id, "app-uid", map[string]string{"wslab.dev/environment": id})
	api.put("/apis/apps/v1/namespaces/wslab-"+id+"/deployments/wslab-page", "wslab-page", "d1", nil)
	api.put("/apis/gateway.networking.k8s.io/v1/namespaces/wslab-"+id+"/httproutes/wslab-page", "wslab-page", "r1", nil)

	store := &memStore{}
	now := time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	if err := Init(store, slots, now); err != nil {
		t.Fatal(err)
	}
	objs := &memObjects{m: map[string][]byte{}}
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }},
		Ledger: store, Slots: slots, Evidence: objs, Bucket: "wslab-791811745515-backups",
		Now: func() time.Time { return now }, Poll: time.Millisecond, Timeout: time.Second}
	l, err := lifecycle.OpenLedger(filepath.Join(t.TempDir(), "lifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	en := &lifecycle.Engine{Ledger: l, Effects: fx, Now: func() time.Time { return now }, RepositoryKey: "github:1485075807",
		Repository: "github.com/guiofsaints/wslab", Wait: time.Second}

	if err := en.Adopt(id, environment.KindStaging, lifecycle.MainRef, rev, "page-"+rev[:12]); err == nil || !strings.Contains(err.Error(), "foreign") {
		t.Fatalf("a namespace labelled for another environment was adopted: %v", err)
	}
	api.put(ns, "wslab-"+id, "ns-uid", map[string]string{"wslab.dev/environment": id})
	if err := en.Adopt(id, environment.KindStaging, lifecycle.MainRef, rev, "page-"+rev[:12]); err != nil {
		t.Fatal(err)
	}
	led, _, _ := store.Read()
	if len(led.Reservations) != 2 || led.Reservations[1].EnvID != id || led.Reservations[1].State != "active" {
		t.Fatalf("staging slot not reserved: %+v", led.Reservations)
	}

	d, err := en.Apply(&lifecycle.Event{Schema: lifecycle.EventSchema, ID: "probe-dispose-1", Type: lifecycle.Dispose,
		RepositoryKey: "github:1485075807", Ref: lifecycle.MainRef, Revision: rev, OccurredAt: now})
	if err != nil || d.Action != lifecycle.ActTeardown {
		t.Fatalf("dispose: %+v %v", d, err)
	}
	if len(api.objects) != 0 {
		t.Errorf("objects left after teardown: %v", api.objects)
	}
	led, _, _ = store.Read()
	if len(led.Reservations) != 1 || led.Released[id] != 1 {
		t.Errorf("slot not released: %+v", led)
	}
	st, _ := l.Load(id)
	if st.Phase != lifecycle.PhaseDeleted || len(st.Tombstones) != 1 || !strings.HasPrefix(st.Tombstones[0].Retained.Dir, "gs://wslab-791811745515-backups/evidence/"+id+"/i1/") {
		t.Fatalf("tombstone: %+v", st)
	}
	for _, n := range []string{"application.json", "environment.json", "pods.json", "httproutes.json", "events.json"} {
		if _, ok := objs.m["evidence/"+id+"/i1/"+n]; !ok {
			t.Errorf("evidence %s not retained", n)
		}
	}
	if r := string(objs.m["evidence/"+id+"/i1/httproutes.json"]); !strings.Contains(r, `"r1"`) {
		t.Errorf("the route fence deleted is not in the evidence: %s", r)
	}
	order := strings.Join(api.calls, "|")
	for _, pair := range [][2]string{
		{"PATCH " + app, "DELETE /apis/gateway.networking.k8s.io/v1/namespaces/wslab-" + id + "/httproutes/wslab-page"},
		{"PATCH /apis/apps/v1/namespaces/wslab-" + id + "/deployments/wslab-page", "DELETE " + app},
		{"DELETE " + app, "DELETE " + ns},
	} {
		if i, j := strings.Index(order, pair[0]), strings.Index(order, pair[1]); i < 0 || j < 0 || i > j {
			t.Errorf("%s must precede %s", pair[0], pair[1])
		}
	}
	if strings.Contains(order, "secrets") {
		t.Error("the teardown read Secrets")
	}
}

// An environment that runs application workloads is not drained by the
// page effects: its teardown stops before anything is deleted.
func TestCloudEffectsRefuseApplicationDrain(t *testing.T) {
	api := &fakeAPI{objects: map[string]map[string]any{}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	api.put("/apis/apps/v1/namespaces/wslab-stg-0123456789ab/deployments/wslab-dispatcher", "wslab-dispatcher", "d", nil)
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }}}
	if _, err := fx.Drain(&lifecycle.State{ID: "stg-0123456789ab"}, time.Now()); err == nil {
		t.Fatal("an application environment was drained as a page")
	}
}

// A namespace held by a finalizer after the deadline (on GKE the NEG
// finalizer of the page's Service) leaves the teardown blocked with the
// namespace's own conditions and the slot still held; the same event then
// waits for the Terminating namespace (409 on a second delete) instead of
// failing at once, and completes the release when it is gone. The routes
// and the first export stay the retained evidence.
func TestCloudTeardownResumesAHeldNamespace(t *testing.T) {
	const rev = "0c3d0d95ccb033d6496fe547943bcf4d7b9e6cf9"
	id := "stg-" + rev[:12]
	ns := "/api/v1/namespaces/wslab-" + id
	app := "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/wslab-" + id
	api := &fakeAPI{objects: map[string]map[string]any{}, hold: map[string]bool{ns: true}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	api.put(ns, "wslab-"+id, "ns-uid", map[string]string{"wslab.dev/environment": id})
	api.put(app, "wslab-"+id, "app-uid", map[string]string{"wslab.dev/environment": id})
	api.put("/apis/apps/v1/namespaces/wslab-"+id+"/deployments/wslab-page", "wslab-page", "d1", nil)
	api.put("/apis/gateway.networking.k8s.io/v1/namespaces/wslab-"+id+"/httproutes/wslab-page", "wslab-page", "r1", nil)

	store := &memStore{}
	now := time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	if err := Init(store, slots, now); err != nil {
		t.Fatal(err)
	}
	objs := &memObjects{m: map[string][]byte{}}
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }},
		Ledger: store, Slots: slots, Evidence: objs, Bucket: "wslab-791811745515-backups",
		Now: time.Now, Poll: 2 * time.Millisecond, Timeout: 40 * time.Millisecond}
	l, err := lifecycle.OpenLedger(filepath.Join(t.TempDir(), "lifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	en := &lifecycle.Engine{Ledger: l, Effects: fx, Now: func() time.Time { return now }, RepositoryKey: "github:1485075807",
		Repository: "github.com/guiofsaints/wslab", Wait: time.Second}
	if err := en.Adopt(id, environment.KindStaging, lifecycle.MainRef, rev, "page-"+rev[:12]); err != nil {
		t.Fatal(err)
	}
	dispose := func() (lifecycle.Decision, error) {
		return en.Apply(&lifecycle.Event{Schema: lifecycle.EventSchema, ID: "probe-dispose-1", Type: lifecycle.Dispose,
			RepositoryKey: "github:1485075807", Ref: lifecycle.MainRef, Revision: rev, OccurredAt: now})
	}
	held := func(round string) {
		t.Helper()
		st, _ := l.Load(id)
		if st.Phase != lifecycle.PhaseBlocked || len(st.Residual) != 1 || !strings.Contains(st.Operation.LastError, "NamespaceContentRemaining: Some resources are remaining: servicenetworkendpointgroups") {
			t.Fatalf("%s: teardown not blocked with the namespace conditions: %+v", round, st)
		}
		led, _, _ := store.Read()
		if led.Released[id] != 0 || len(led.Reservations) != 2 || led.Reservations[1].State != "releasing" {
			t.Fatalf("%s: the slot was released before verified cleanup: %+v", round, led)
		}
	}

	if _, err := dispose(); err == nil || !strings.Contains(err.Error(), "teardown incomplete") {
		t.Fatalf("first dispose: %v", err)
	}
	held("first dispose")
	if _, ok := api.objects[app]; ok {
		t.Fatal("the Application was not removed")
	}
	first := map[string]string{}
	st, _ := l.Load(id)
	for n, sum := range st.Retained.Files {
		first[n] = sum
	}
	if !strings.Contains(string(objs.m["evidence/"+id+"/i1/httproutes.json"]), `"r1"`) {
		t.Fatalf("routes not retained: %s", objs.m["evidence/"+id+"/i1/httproutes.json"])
	}

	api.calls = nil
	if _, err := dispose(); err == nil {
		t.Fatal("a still Terminating namespace was reported removed")
	}
	held("resumed while held")
	if !strings.Contains(strings.Join(api.calls, "|"), "GET "+ns+"|GET "+ns) {
		t.Errorf("the resumed teardown did not wait for the Terminating namespace: %v", api.calls)
	}

	api.mu.Lock()
	delete(api.objects, ns) // the finalizer is released by its controller
	api.mu.Unlock()
	if d, err := dispose(); err != nil || d.Action != lifecycle.ActNone {
		t.Fatalf("resumed dispose after release: %+v %v", d, err)
	}
	st, _ = l.Load(id)
	if st.Phase != lifecycle.PhaseDeleted || len(st.Tombstones) != 1 {
		t.Fatalf("not deleted after the namespace went away: %+v", st)
	}
	for n, sum := range first {
		if st.Tombstones[0].Retained.Files[n] != sum {
			t.Errorf("retained %s changed on resume", n)
		}
	}
	led, _, _ := store.Read()
	if led.Released[id] != 1 || len(led.Reservations) != 1 {
		t.Errorf("slot not released: %+v", led)
	}
}

// hookEnv is an adopted staging environment whose Application ran a sync
// with a hook Job that carries Argo CD's hook finalizer.
type hookEnv struct {
	id, ns, app, job, route string
	api                     *fakeAPI
	en                      *lifecycle.Engine
	l                       *lifecycle.Ledger
	store                   *memStore
}

func newHookEnv(t *testing.T, opPhase string, controller func(f *fakeAPI)) *hookEnv {
	t.Helper()
	const rev = "1dae51e8ba8c2a4a3b0e7e7c5d1f0a9b8c7d6e5f"
	h := &hookEnv{id: "stg-" + rev[:12]}
	h.ns = "/api/v1/namespaces/wslab-" + h.id
	h.app = "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/wslab-" + h.id
	h.job = "/apis/batch/v1/namespaces/wslab-" + h.id + "/jobs/wslab-migrate"
	h.route = "/apis/gateway.networking.k8s.io/v1/namespaces/wslab-" + h.id + "/httproutes/wslab-page"
	h.api = &fakeAPI{objects: map[string]map[string]any{}, controller: controller}
	srv := httptest.NewServer(h.api)
	t.Cleanup(srv.Close)
	h.api.put(h.ns, "wslab-"+h.id, "ns-uid", map[string]string{"wslab.dev/environment": h.id})
	h.api.put(h.app, "wslab-"+h.id, "app-uid", map[string]string{"wslab.dev/environment": h.id})
	h.api.objects[h.app]["status"] = map[string]any{"operationState": map[string]any{"phase": opPhase}}
	if opPhase == "Running" {
		h.api.objects[h.app]["operation"] = map[string]any{"sync": map[string]any{"revision": rev}, "retry": map[string]any{"limit": 5}}
	}
	h.api.put("/apis/apps/v1/namespaces/wslab-"+h.id+"/deployments/wslab-page", "wslab-page", "d1", nil)
	h.api.put(h.route, "wslab-page", "r1", nil)
	h.api.put(h.job, "wslab-migrate", "j1", nil)
	h.api.objects[h.job]["metadata"].(map[string]any)["finalizers"] = []any{hookFinalizer}
	h.api.objects[h.job]["status"] = map[string]any{"succeeded": 1}

	h.store = &memStore{}
	now := time.Date(2026, 12, 10, 14, 50, 0, 0, time.UTC)
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	if err := Init(h.store, slots, now); err != nil {
		t.Fatal(err)
	}
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }},
		Ledger: h.store, Slots: slots, Evidence: &memObjects{m: map[string][]byte{}}, Bucket: "wslab-791811745515-backups",
		Now: time.Now, Poll: 2 * time.Millisecond, Timeout: 40 * time.Millisecond}
	var err error
	if h.l, err = lifecycle.OpenLedger(filepath.Join(t.TempDir(), "lifecycle")); err != nil {
		t.Fatal(err)
	}
	h.en = &lifecycle.Engine{Ledger: h.l, Effects: fx, Now: func() time.Time { return now }, RepositoryKey: "github:1485075807",
		Repository: "github.com/guiofsaints/wslab", Wait: time.Second}
	if err := h.en.Adopt(h.id, environment.KindStaging, lifecycle.MainRef, rev, "page-"+rev[:12]); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *hookEnv) dispose() (lifecycle.Decision, error) {
	return h.en.Apply(&lifecycle.Event{Schema: lifecycle.EventSchema, ID: "probe-dispose-1", Type: lifecycle.Dispose,
		RepositoryKey: "github:1485075807", Ref: lifecycle.MainRef, Revision: "1dae51e8ba8c2a4a3b0e7e7c5d1f0a9b8c7d6e5f", OccurredAt: h.en.Now()})
}

// blocked asserts a teardown that deleted nothing and kept the slot.
func (h *hookEnv) blocked(t *testing.T, want string) {
	t.Helper()
	st, _ := h.l.Load(h.id)
	if st.Phase != lifecycle.PhaseBlocked || !strings.Contains(st.Operation.LastError, want) {
		t.Fatalf("teardown not blocked with %q: %+v", want, st.Operation)
	}
	for _, p := range []string{h.app, h.ns, h.job} {
		if _, ok := h.api.objects[p]; !ok {
			t.Errorf("%s was deleted", p)
		}
	}
	if fin := h.api.objects[h.job]["metadata"].(map[string]any)["finalizers"]; len(fin.([]any)) != 1 {
		t.Errorf("the hook finalizer was changed: %v", fin)
	}
	if strings.Contains(strings.Join(h.api.calls, "|"), "DELETE "+h.ns) {
		t.Error("the namespace delete was requested")
	}
	led, _, _ := h.store.Read()
	if led.Released[h.id] != 0 || led.Reservations[1].State != "releasing" {
		t.Errorf("the slot was released: %+v", led)
	}
}

// argoTerminates acts as the Argo CD controller: a running operation
// keeps applying the environment (it restores the route), and a
// Terminating one clears the hook finalizer of its completed hook and is
// recorded as finished, which clears the operation.
func argoTerminates(job, route string) func(f *fakeAPI) {
	return func(f *fakeAPI) {
		for p, o := range f.objects {
			if !strings.Contains(p, "/applications/") {
				continue
			}
			op := o["status"].(map[string]any)["operationState"].(map[string]any)
			switch op["phase"] {
			case "Running":
				if _, ok := f.objects[route]; !ok {
					f.put(route, "wslab-page", "r2", nil)
				}
			case "Terminating":
				if j, ok := f.objects[job]; ok {
					j["metadata"].(map[string]any)["finalizers"] = []any{}
				}
				op["phase"], op["message"] = "Failed", "Operation terminated"
				delete(o, "operation")
			}
		}
	}
}

// Regression (P08, stg-1dae51e8ba8c): an automated retry re-created the
// Sync hook Job (Argo CD puts its hook finalizer on every hook) and the
// teardown deleted the Application while that operation still ran: nothing
// was left to clear the finalizer and the namespace stayed Terminating.
// Fence now terminates the operation the way Argo CD's own terminate does
// and waits until it is finished before removing the routes, which a
// running operation would apply again; the Application is deleted once no
// hook carries the finalizer. The finalizer is cleared by the controller,
// never by the teardown.
func TestCloudTeardownEndsTheSyncOperationFirst(t *testing.T) {
	h := newHookEnv(t, "Running", nil)
	h.api.controller = argoTerminates(h.job, h.route)
	if d, err := h.dispose(); err != nil || d.Action != lifecycle.ActTeardown {
		t.Fatalf("dispose: %+v %v", d, err)
	}
	if len(h.api.objects) != 0 {
		t.Errorf("objects left after teardown: %v", h.api.objects)
	}
	st, _ := h.l.Load(h.id)
	led, _, _ := h.store.Read()
	if st.Phase != lifecycle.PhaseDeleted || led.Released[h.id] != 1 {
		t.Fatalf("not deleted and released: %+v %+v", st, led)
	}
	order := strings.Join(h.api.calls, "|")
	for _, pair := range [][2]string{
		{"PATCH " + h.app + " application/merge-patch+json", "PATCH " + h.app + " application/json-patch+json"},
		{"PATCH " + h.app + " application/json-patch+json", "DELETE " + h.route},
		{"DELETE " + h.route, "DELETE " + h.app},
		{"DELETE " + h.app, "DELETE " + h.ns},
	} {
		if i, j := strings.Index(order, pair[0]), strings.Index(order, pair[1]); i < 0 || j < 0 || i > j {
			t.Errorf("%s must precede %s", pair[0], pair[1])
		}
	}
	if strings.Contains(order, "PATCH "+h.job) || strings.Contains(order, "DELETE "+h.job) {
		t.Error("the teardown changed the hook Job itself")
	}
}

// A hook that still carries the finalizer with no operation in progress
// keeps the Application (Argo CD can still clear it) and the namespace:
// nothing is deleted, the slot stays held, and the same event completes
// the teardown once the finalizer is gone. An operation the controller
// never finishes blocks the fence before the routes are removed.
func TestCloudTeardownKeepsTheApplicationWhileAHookHoldsIt(t *testing.T) {
	h := newHookEnv(t, "Succeeded", nil)
	if _, err := h.dispose(); err == nil || !strings.Contains(err.Error(), "teardown incomplete") {
		t.Fatalf("dispose: %v", err)
	}
	h.blocked(t, "jobs/wslab-migrate still carry "+hookFinalizer)
	if strings.Contains(strings.Join(h.api.calls, "|"), "DELETE "+h.app) {
		t.Error("the Application delete was requested")
	}
	h.api.mu.Lock()
	h.api.objects[h.job]["metadata"].(map[string]any)["finalizers"] = []any{} // cleared by Argo CD
	h.api.mu.Unlock()
	if d, err := h.dispose(); err != nil || d.Action != lifecycle.ActNone {
		t.Fatalf("resumed dispose: %+v %v", d, err)
	}
	if st, _ := h.l.Load(h.id); st.Phase != lifecycle.PhaseDeleted || len(h.api.objects) != 0 {
		t.Fatalf("not deleted after the finalizer was cleared: %+v %v", st, h.api.objects)
	}

	stuck := newHookEnv(t, "Running", nil) // the controller never acts
	if _, err := stuck.dispose(); err == nil {
		t.Fatal("a running operation was left running")
	}
	stuck.blocked(t, `operation of wslab-`+stuck.id+` is still "Terminating"`)
	if _, ok := stuck.api.objects[stuck.route]; !ok {
		t.Error("the routes were removed while the operation could apply them again")
	}
}
