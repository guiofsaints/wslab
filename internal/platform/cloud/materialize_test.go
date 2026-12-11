package cloud

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
)

// fakeSM is a minimal Secret Manager v1.
type fakeSM struct {
	mu       sync.Mutex
	secrets  map[string]*Secret
	versions map[string][][]byte
	members  map[string][]string
}

func newFakeSM() *fakeSM {
	return &fakeSM{secrets: map[string]*Secret{}, versions: map[string][][]byte{}, members: map[string][]string{}}
}

func (f *fakeSM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/projects/tmp-site/secrets")
	rest = strings.TrimPrefix(rest, "/")
	id, verb, _ := strings.Cut(rest, ":")
	id, sub, _ := strings.Cut(id, "/")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	// Custom methods answer only their HTTP method, as Secret Manager v1
	// does (a POST to :getIamPolicy is a 404 there).
	if want, ok := map[string]string{"addVersion": http.MethodPost, "getIamPolicy": http.MethodGet,
		"setIamPolicy": http.MethodPost, "access": http.MethodGet}[verb]; ok && r.Method != want {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch {
	case r.Method == http.MethodPost && id == "":
		sid := r.URL.Query().Get("secretId")
		if f.secrets[sid] != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		labels := map[string]string{}
		for k, v := range body["labels"].(map[string]any) {
			labels[k] = v.(string)
		}
		f.secrets[sid] = &Secret{Name: sid, CreateTime: "2026-12-10T02:00:00Z", Labels: labels, Etag: `"e1"`}
	case f.secrets[id] == nil:
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodGet && sub == "versions":
		var vs []map[string]string
		for range f.versions[id] {
			vs = append(vs, map[string]string{"state": "ENABLED"})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"versions": vs})
	case r.Method == http.MethodGet && verb == "":
		_ = json.NewEncoder(w).Encode(f.secrets[id])
	case verb == "addVersion":
		raw, _ := base64.StdEncoding.DecodeString(body["payload"].(map[string]any)["data"].(string))
		f.versions[id] = append(f.versions[id], raw)
	case verb == "getIamPolicy":
		var b []any
		if m := f.members[id]; len(m) > 0 {
			b = append(b, map[string]any{"role": "roles/secretmanager.secretAccessor", "members": m})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"bindings": b, "etag": "p1"})
	case verb == "setIamPolicy":
		for _, b := range body["policy"].(map[string]any)["bindings"].([]any) {
			for _, m := range b.(map[string]any)["members"].([]any) {
				f.members[id] = append(f.members[id], m.(string))
			}
		}
	case r.Method == http.MethodDelete:
		delete(f.secrets, id)
	}
}

// fakeArgo serves one Application and the namespace's ExternalSecrets,
// Deployments and events. health is the Application's health ("" is
// Healthy).
type fakeArgo struct {
	mu          sync.Mutex
	app         map[string]any
	posted      int
	health      string
	sync        string // "" is Synced
	opPhase     string // the operation's phase; Running until terminated
	terminated  int
	deployments []any
	events      []any
}

func (f *fakeArgo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	switch {
	case strings.HasSuffix(r.URL.Path, "/externalsecrets"):
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"metadata": map[string]any{"name": "wslab-postgres"},
			"status": map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}}}})
	case strings.HasSuffix(r.URL.Path, "/deployments"):
		_ = json.NewEncoder(w).Encode(map[string]any{"items": f.deployments})
	case strings.HasSuffix(r.URL.Path, "/events"):
		if r.URL.Query().Get("fieldSelector") != "reason=Unhealthy" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": f.events})
	case r.Method == http.MethodPost:
		_ = json.Unmarshal(raw, &f.app)
		f.posted++
	case f.app == nil:
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodPatch && r.Header.Get("Content-Type") == "application/json-patch+json":
		f.terminated++
		f.opPhase = "Failed"
	case r.Method == http.MethodPatch:
		var p map[string]any
		_ = json.Unmarshal(raw, &p)
		f.app["spec"] = p["spec"]
	default:
		rev := f.app["spec"].(map[string]any)["sources"].([]any)[0].(map[string]any)["targetRevision"]
		health := f.health
		if health == "" {
			health = "Healthy"
		}
		sync := f.sync
		if sync == "" {
			sync = "Synced"
		}
		status := map[string]any{"sync": map[string]any{"status": sync, "revisions": []any{rev, "f00"}}, "health": map[string]any{"status": health}}
		out := map[string]any{"metadata": f.app["metadata"], "status": status}
		if f.opPhase != "" {
			status["operationState"] = map[string]any{"phase": f.opPhase}
			if f.opPhase == "Running" {
				out["operation"] = map[string]any{"sync": map[string]any{}}
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}
}

type fakeState struct{ files map[string][]byte }

func (f *fakeState) Publish(path string, data []byte, _ string) (string, error) {
	f.files[path] = data
	return strings.Repeat("c", 40), nil
}
func (f *fakeState) Remove(path, _ string) (string, error) {
	delete(f.files, path)
	return strings.Repeat("d", 40), nil
}

func testCA(t *testing.T, dir string) *InternalCA {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour * 24 * 365), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	kder, _ := x509.MarshalECPrivateKey(key)
	crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	_ = os.WriteFile(filepath.Join(dir, "ca.pem"), crt, 0o600)
	_ = os.WriteFile(filepath.Join(dir, "ca-key.pem"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), 0o600)
	return &InternalCA{CertFile: filepath.Join(dir, "ca.pem"), KeyFile: filepath.Join(dir, "ca-key.pem"), Public: crt}
}

const testPreviewRef = "refs/heads/feat/wslab-p08-remote-acceptance"

// materializeFixture binds the test preview release and writes the
// realization of its first generation.
func materializeFixture(t *testing.T) (*EnvEffects, *lifecycle.State, *lifecycle.Realization, *fakeSM, *fakeArgo, *fakeState) {
	t.Helper()
	dir := t.TempDir()
	tok := func() (string, error) { return "tok", nil }
	sm, argo, state := newFakeSM(), &fakeArgo{}, &fakeState{files: map[string][]byte{}}
	smSrv, argoSrv := httptest.NewServer(sm), httptest.NewServer(argo)
	t.Cleanup(smSrv.Close)
	t.Cleanup(argoSrv.Close)
	rel := &Releases{Dir: filepath.Join(dir, "releases"), BuildDir: filepath.Join(dir, "builds"), RepositoryKey: "github:1485075807",
		Registry: "southamerica-east1-docker.pkg.dev/tmp-site/wslab/", PreviewRegistry: "southamerica-east1-docker.pkg.dev/tmp-site/wslab-preview/"}
	if _, err := rel.Bind("testdata/releases/preview-0123456789ab.yaml"); err != nil {
		t.Fatal(err)
	}
	id, err := environment.PreviewID("github:1485075807", testPreviewRef)
	if err != nil {
		t.Fatal(err)
	}
	st := &lifecycle.State{ID: id, Kind: environment.KindPreview, Incarnation: 1, OwnerToken: "0a1b2c3d4e5f6a7b", RepositoryKey: "github:1485075807",
		Ref: testPreviewRef, TTL: "168h0m0s", Grace: "24h0m0s"}
	real := &lifecycle.Realization{Name: "i1-g1", Release: "preview-0123456789ab", Revision: "0123456789abcdef0123456789abcdef01234567"}
	rec, err := Records{Bucket: "wslab-791811745515-backups", Descriptors: rel.Descriptor}.Record(lifecycle.RecordFields{
		ID: id, Kind: st.Kind, Realization: real.Name, RepositoryKey: st.RepositoryKey, Repository: "github.com/guiofsaints/wslab",
		Ref: st.Ref, Revision: real.Revision, Release: real.Release, CreatedByEvent: "lifecycle-test", TTL: st.TTL, Grace: st.Grace, Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.Parse(rec); err != nil {
		t.Fatalf("cloud record is invalid: %v", err)
	}
	realDir := filepath.Join(dir, "realizations", id, real.Name)
	_ = os.MkdirAll(realDir, 0o700)
	_ = os.WriteFile(filepath.Join(realDir, "environment.yaml"), rec, 0o600)
	root, _ := filepath.Abs("../../..")
	x := &EnvEffects{Kube: Kube{Server: argoSrv.URL, Token: tok}, Now: time.Now, Poll: time.Millisecond, Timeout: time.Second,
		App: &Materializer{RepoRoot: root, WorkDir: filepath.Join(dir, "render"), Releases: rel,
			RealizationDir: func(id, name string) string { return filepath.Join(dir, "realizations", id, name) },
			Secrets:        &SecretManager{Project: "tmp-site", ProjectNumber: "791811745515", Region: "southamerica-east1", Token: tok, BaseURL: smSrv.URL},
			CA:             testCA(t, dir), State: state, RepoURL: "git@github.com:guiofsaints/wslab.git",
			Region: "southamerica-east1", Zone: "southamerica-east1-a", Cluster: "wslab-study", ClusterDNS: "10.88.0.10", Timeout: time.Second}}
	return x, st, real, sm, argo, state
}

func TestMaterializePreview(t *testing.T) {
	x, st, real, sm, argo, state := materializeFixture(t)
	if err := x.Materialize(st, real, lifecycle.OpCreate); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for id := range sm.secrets {
		ids = append(ids, id)
	}
	if len(sm.secrets) != 11 {
		t.Fatalf("want the 11 secrets of an ephemeral environment, got %v", ids)
	}
	member := "principal://iam.googleapis.com/projects/791811745515/locations/global/workloadIdentityPools/tmp-site.svc.id.goog/subject/ns/wslab-" + st.ID + "/sa/wslab-secrets"
	for id, s := range sm.secrets {
		if !strings.HasPrefix(id, "wslab-"+st.ID+"-") || s.Labels[secretEnvLabel] != st.ID || s.Labels[secretOwnerLabel] != st.OwnerToken {
			t.Errorf("secret %s: wrong name or labels %v", id, s.Labels)
		}
		if len(sm.versions[id]) != 1 {
			t.Errorf("secret %s: %d versions, want 1", id, len(sm.versions[id]))
		}
		if m := sm.members[id]; len(m) != 1 || m[0] != member {
			t.Errorf("secret %s: accessors %v", id, m)
		}
	}
	crt := sm.versions["wslab-"+st.ID+"-entry-tls-crt"][0]
	b, _ := pem.Decode(crt)
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil || len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != EntryHost(st.ID) {
		t.Errorf("entry leaf: %v %v", err, leaf)
	}
	manifest := string(state.files["environments/"+st.ID+"/manifest.yaml"])
	for _, want := range []string{"southamerica-east1-docker.pkg.dev/tmp-site/wslab-preview/wslab-api@sha256:", "kind: StatefulSet", "kind: HTTPRoute",
		"namespace: wslab-" + st.ID, "wslab-" + st.ID + "-entry-tls-key"} {
		if !strings.Contains(manifest, want) {
			t.Errorf("desired state lacks %q", want)
		}
	}
	if strings.Contains(manifest, "kind: Secret\n") {
		t.Error("desired state renders a Secret")
	}
	spec := argo.app["spec"].(map[string]any)
	if spec["project"] != "wslab-environments" || spec["sources"].([]any)[0].(map[string]any)["targetRevision"] != strings.Repeat("c", 40) {
		t.Errorf("application spec %v", spec)
	}

	// A retried create and an update add no credentials.
	if err := x.Materialize(st, real, lifecycle.OpUpdate); err != nil {
		t.Fatal(err)
	}
	for id := range sm.secrets {
		if len(sm.versions[id]) != 1 {
			t.Errorf("update added a version to %s", id)
		}
	}
	if argo.posted != 1 {
		t.Errorf("application created %d times", argo.posted)
	}
	res, err := x.Inventory(st)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range res {
		if r.Type == "secret" {
			n++
		}
	}
	if n != 11 {
		t.Errorf("inventory lists %d secrets", n)
	}
}

// TestMaterializeWithRelativeLedgerDir: the operator's ledger directory is
// relative by default (wslabinfra -ledger-dir) while the repository root is
// absolute; the render inputs must still name the record and the policy.
func TestMaterializeWithRelativeLedgerDir(t *testing.T) {
	x, st, real, _, _, _ := materializeFixture(t)
	abs := x.App.RealizationDir(st.ID, real.Name)
	// The fixture's ledger directory, named relative to the repository
	// root that wslabinfra runs from.
	base := filepath.Dir(filepath.Dir(filepath.Dir(abs)))
	t.Chdir(x.App.RepoRoot)
	dir, err := filepath.Rel(x.App.RepoRoot, base)
	if err != nil || filepath.IsAbs(dir) {
		t.Fatalf("relative ledger dir: %q %v", dir, err)
	}
	x.App.WorkDir = filepath.Join(dir, "render")
	x.App.RealizationDir = func(id, name string) string { return filepath.Join(dir, "realizations", id, name) }
	if err := x.Materialize(st, real, lifecycle.OpCreate); err != nil {
		t.Fatal(err)
	}
}

func TestMaterializeRefusesForeignOwnership(t *testing.T) {
	t.Run("secret of another incarnation", func(t *testing.T) {
		x, st, real, sm, _, _ := materializeFixture(t)
		sm.secrets["wslab-"+st.ID+"-migrator-password"] = &Secret{Labels: map[string]string{secretEnvLabel: st.ID, secretOwnerLabel: "ffff"}}
		if err := x.Materialize(st, real, lifecycle.OpCreate); err == nil || !strings.Contains(err.Error(), "foreign secret") {
			t.Fatalf("want a foreign secret refusal, got %v", err)
		}
	})
	t.Run("widened accessor", func(t *testing.T) {
		x, st, real, sm, _, _ := materializeFixture(t)
		id := "wslab-" + st.ID + "-migrator-password"
		sm.secrets[id] = &Secret{Labels: secretLabels(st)}
		sm.members[id] = []string{"user:someone@example.com"}
		if err := x.Materialize(st, real, lifecycle.OpCreate); err == nil || !strings.Contains(err.Error(), "refusing to widen") {
			t.Fatalf("want a refusal, got %v", err)
		}
	})
	t.Run("application of another owner", func(t *testing.T) {
		x, st, real, _, argo, _ := materializeFixture(t)
		argo.app = map[string]any{"metadata": map[string]any{"labels": map[string]any{envLabel: st.ID, ownerLabel: "ffff"}},
			"spec": map[string]any{"sources": []any{map[string]any{"targetRevision": "x"}}}}
		if err := x.Materialize(st, real, lifecycle.OpCreate); err == nil || !strings.Contains(err.Error(), "another owner") {
			t.Fatalf("want a refusal, got %v", err)
		}
	})
	t.Run("update without credentials", func(t *testing.T) {
		x, st, real, _, _, _ := materializeFixture(t)
		if err := x.Materialize(st, real, lifecycle.OpUpdate); err == nil || !strings.Contains(err.Error(), "only create") {
			t.Fatalf("want a refusal, got %v", err)
		}
	})
	t.Run("main", func(t *testing.T) {
		x, st, real, _, _, _ := materializeFixture(t)
		st.Kind = environment.KindMain
		if err := x.Materialize(st, real, lifecycle.OpCreate); err == nil || !strings.Contains(err.Error(), "reviewed change on main") {
			t.Fatalf("want a refusal, got %v", err)
		}
	})
}

// deploymentStatus is a Deployment status as the API server reports it.
func deploymentStatus(name string, ready int, cond map[string]any) map[string]any {
	return map[string]any{"metadata": map[string]any{"name": name}, "status": map[string]any{"replicas": 1, "updatedReplicas": 1,
		"readyReplicas": ready, "availableReplicas": ready, "unavailableReplicas": 1 - ready, "conditions": []any{cond}}}
}

// TestMaterializeReportsStalledRollout: a synced generation whose
// Deployment exceeded its progress deadline is a failed rollout with the
// controller's diagnostics (the engine reverts it); a Degraded application
// without a stalled Deployment is only waited on, and a Progressing one is
// not a failure.
func TestMaterializeReportsStalledRollout(t *testing.T) {
	x, st, real, _, argo, _ := materializeFixture(t)
	if err := x.Materialize(st, real, lifecycle.OpCreate); err != nil {
		t.Fatal(err)
	}
	// The earlier generation's sync still runs (it waits on a rollout):
	// the update ends it before it points the Application at the new
	// revision. That revision's sync stalls on the unhealthy wave and is
	// never Synced.
	argo.opPhase = "Running"
	argo.sync = "OutOfSync"
	argo.health = "Degraded"
	argo.deployments = []any{
		deploymentStatus("wslab-web", 1, map[string]any{"type": "Progressing", "status": "True", "reason": "NewReplicaSetAvailable"}),
		deploymentStatus("wslab-api", 0, map[string]any{"type": "Progressing", "status": "False", "reason": "ProgressDeadlineExceeded",
			"message": `ReplicaSet "wslab-api-7d9" has timed out progressing.`}),
	}
	argo.events = []any{
		map[string]any{"involvedObject": map[string]any{"name": "wslab-api-7d9-a"}, "message": "Readiness probe failed: HTTP probe failed with statuscode: 503",
			"lastTimestamp": "2026-12-10T21:00:05Z"},
		map[string]any{"involvedObject": map[string]any{"name": "wslab-api-7d9-a"}, "message": "older", "lastTimestamp": "2026-12-10T20:59:00Z"},
	}
	err := x.Materialize(st, real, lifecycle.OpUpdate)
	if !errors.Is(err, lifecycle.ErrRolloutFailed) {
		t.Fatalf("a stalled rollout is not reported as failed: %v", err)
	}
	for _, want := range []string{"deployment wslab-api: ProgressDeadlineExceeded", `ReplicaSet "wslab-api-7d9" has timed out progressing.`,
		"ready 0, available 0, unavailable 1", "last probe warning wslab-api-7d9-a: Readiness probe failed: HTTP probe failed with statuscode: 503"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("diagnostics lack %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "wslab-web") {
		t.Errorf("a progressing deployment was reported: %v", err)
	}
	if argo.terminated != 1 {
		t.Errorf("the running operation was terminated %d times before the update, want 1", argo.terminated)
	}
	// Degraded for another reason: waited on until the timeout, not a
	// rollout failure.
	argo.deployments = argo.deployments[:1]
	if err := x.Materialize(st, real, lifecycle.OpUpdate); err == nil || errors.Is(err, lifecycle.ErrRolloutFailed) {
		t.Fatalf("degraded without a stalled deployment: %v", err)
	}
	argo.health = "Progressing"
	argo.deployments = []any{deploymentStatus("wslab-api", 0, map[string]any{"type": "Progressing", "status": "False", "reason": "ProgressDeadlineExceeded"})}
	if err := x.Materialize(st, real, lifecycle.OpUpdate); err == nil || errors.Is(err, lifecycle.ErrRolloutFailed) {
		t.Fatalf("an application that is not Degraded was judged failed: %v", err)
	}
}
