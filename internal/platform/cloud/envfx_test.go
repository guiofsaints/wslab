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

	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
)

// fakeAPI is a minimal Kubernetes API server holding objects by path.
type fakeAPI struct {
	mu      sync.Mutex
	objects map[string]map[string]any // path -> object
	calls   []string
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
		if strings.Contains(r.URL.Path, "/namespaces/rdv2-") && strings.Count(r.URL.Path, "/") >= 5 {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case http.MethodPatch:
		if _, ok := f.objects[r.URL.Path]; !ok {
			w.WriteHeader(http.StatusNotFound)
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
		if uid := o["metadata"].(map[string]any)["uid"]; opts.Preconditions.UID != "" && opts.Preconditions.UID != uid {
			w.WriteHeader(http.StatusConflict)
			return
		}
		delete(f.objects, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/api/v1/namespaces/") && strings.Count(r.URL.Path, "/") == 4 {
			for p := range f.objects { // namespace deletion removes its objects
				if strings.Contains(p, "/namespaces/"+strings.TrimPrefix(r.URL.Path, "/api/v1/namespaces/")+"/") {
					delete(f.objects, p)
				}
			}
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
	ns := "/api/v1/namespaces/rdv2-" + id
	app := "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/rdv2-" + id
	api.put(ns, "rdv2-"+id, "ns-uid", map[string]string{"rdv2.dev/environment": "someone-else"})
	api.put(app, "rdv2-"+id, "app-uid", map[string]string{"rdv2.dev/environment": id})
	api.put("/apis/apps/v1/namespaces/rdv2-"+id+"/deployments/rdv2-page", "rdv2-page", "d1", nil)
	api.put("/apis/gateway.networking.k8s.io/v1/namespaces/rdv2-"+id+"/httproutes/rdv2-page", "rdv2-page", "r1", nil)

	store := &memStore{}
	now := time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)
	slots := map[string]int{"main": 1, "preview": 1, "staging": 1, "restore": 1}
	if err := Init(store, slots, now); err != nil {
		t.Fatal(err)
	}
	objs := &memObjects{m: map[string][]byte{}}
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }},
		Ledger: store, Slots: slots, Evidence: objs, Bucket: "rdv2-791811745515-backups",
		Now: func() time.Time { return now }, Poll: time.Millisecond, Timeout: time.Second}
	l, err := lifecycle.OpenLedger(filepath.Join(t.TempDir(), "lifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	en := &lifecycle.Engine{Ledger: l, Effects: fx, Now: func() time.Time { return now }, RepositoryKey: "github:1485075807",
		Repository: "github.com/guiofsaints/rdv2-lab", Wait: time.Second}

	if err := en.Adopt(id, environment.KindStaging, lifecycle.MainRef, rev, "page-"+rev[:12]); err == nil || !strings.Contains(err.Error(), "foreign") {
		t.Fatalf("a namespace labelled for another environment was adopted: %v", err)
	}
	api.put(ns, "rdv2-"+id, "ns-uid", map[string]string{"rdv2.dev/environment": id})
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
	if st.Phase != lifecycle.PhaseDeleted || len(st.Tombstones) != 1 || !strings.HasPrefix(st.Tombstones[0].Retained.Dir, "gs://rdv2-791811745515-backups/evidence/"+id+"/i1/") {
		t.Fatalf("tombstone: %+v", st)
	}
	for _, n := range []string{"application.json", "environment.json", "pods.json", "httproutes.json", "events.json"} {
		if _, ok := objs.m["evidence/"+id+"/i1/"+n]; !ok {
			t.Errorf("evidence %s not retained", n)
		}
	}
	order := strings.Join(api.calls, "|")
	for _, pair := range [][2]string{
		{"PATCH " + app, "DELETE /apis/gateway.networking.k8s.io/v1/namespaces/rdv2-" + id + "/httproutes/rdv2-page"},
		{"PATCH /apis/apps/v1/namespaces/rdv2-" + id + "/deployments/rdv2-page", "DELETE " + app},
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
	api.put("/apis/apps/v1/namespaces/rdv2-stg-0123456789ab/deployments/rdv2-dispatcher", "rdv2-dispatcher", "d", nil)
	fx := &EnvEffects{Kube: Kube{Server: srv.URL, Token: func() (string, error) { return "tok", nil }}}
	if _, err := fx.Drain(&lifecycle.State{ID: "stg-0123456789ab"}, time.Now()); err == nil {
		t.Fatal("an application environment was drained as a page")
	}
}
