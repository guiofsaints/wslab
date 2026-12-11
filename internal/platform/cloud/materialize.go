package cloud

// Materialization of ephemeral application environments (WSLAB-P08,
// ADR-0015 A5). For one accepted generation the engine, in order and
// resumably (every step is idempotent and checked against ownership):
//
//  1. renders the generation's immutable record with its bound release
//     through the trusted renderer (workloads and environment stack) and
//     validates it offline;
//  2. creates the environment's Secret Manager secrets with its owner
//     labels, a first value only on create (random, or the entry TLS leaf
//     from the operator-held CA), and one accessor grant per secret for the
//     namespace's wslab-secrets identity;
//  3. commits the render to the state branch;
//  4. creates or updates the environment's Argo CD Application (project
//     wslab-environments; the render at that commit, plus the namespace
//     limits at main, applied first);
//  5. waits until Argo CD reports that exact commit Synced and Healthy and
//     every ExternalSecret Ready;
//  6. seeds the environment's identity fixtures (idempotent).
//
// Main is not materialized here: it is promoted by a reviewed change on
// main and only observed.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guiofsaints/wslab/internal/platform/deployment"
	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
)

// Materializer holds what an application environment's materialization
// needs beyond the effects' Kubernetes and ledger access.
type Materializer struct {
	RepoRoot       string // checkout of main the trusted renderer reads (policies, stack files)
	WorkDir        string // operator scratch inside RepoRoot for render inputs
	RealizationDir func(id, name string) string
	Releases       *Releases
	Secrets        *SecretManager
	CA             *InternalCA
	State          StateRepo
	RepoURL        string // Argo CD source, e.g. git@github.com:<owner>/<repo>.git
	Region, Zone   string
	Cluster        string
	ClusterDNS     string
	Timeout        time.Duration // sync and health wait
	// Seed provisions the identity fixtures of a synced, healthy
	// environment from its realized record (ops/gcp/env-seed.sh); it must
	// be idempotent.
	Seed func(st *lifecycle.State, record string) error
	// Query runs one read-only SQL statement as the database superuser
	// inside the environment's PostgreSQL pod and returns its unaligned
	// output (drain and evidence export).
	Query func(st *lifecycle.State, sql string) (string, error)
}

func secretLabels(st *lifecycle.State) map[string]string {
	return map[string]string{secretEnvLabel: st.ID, secretOwnerLabel: strings.ToLower(st.OwnerToken)}
}

// desired renders and checks the generation.
func (m *Materializer) desired(st *lifecycle.State, real *lifecycle.Realization) ([]byte, error) {
	d, err := m.Releases.Descriptor(real.Release)
	if err != nil {
		return nil, err
	}
	if d.Source.Revision != real.Revision {
		return nil, fmt.Errorf("release %s was built from %s, not %s", real.Release, d.Source.Revision, real.Revision)
	}
	registry := m.Releases.Registry
	if d.Status == "preview" {
		registry = m.Releases.PreviewRegistry
	}
	images := map[string]string{}
	for _, c := range d.Components {
		images[c.Name] = c.Digest
	}
	// The render inputs name the record and the policy relative to their
	// own directory; both sides are made absolute first, because the
	// operator's ledger directory may be relative while RepoRoot is not.
	work, err := filepath.Abs(filepath.Join(m.WorkDir, st.ID, real.Name))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(work, 0o700); err != nil {
		return nil, err
	}
	rel := func(p string) (string, error) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", err
		}
		return filepath.Rel(work, abs)
	}
	record, err := rel(filepath.Join(m.RealizationDir(st.ID, real.Name), "environment.yaml"))
	if err != nil {
		return nil, err
	}
	policy, err := rel(filepath.Join(m.RepoRoot, "config", "deployment", "proposed", string(st.Kind)+".yaml"))
	if err != nil {
		return nil, err
	}
	in := deployment.Inputs{
		SchemaVersion:     deployment.InputsSchemaVersion,
		Environment:       deployment.InputEnvironment{ID: st.ID, Kind: string(st.Kind)},
		EnvironmentRecord: filepath.ToSlash(record), Policy: filepath.ToSlash(policy), ReleaseID: real.Release,
		Images: deployment.InputImages{Status: deployment.ImagesPublished, API: images["api"], Web: images["web"],
			Entry: images["entry"], Worker: images["worker"]},
		Cloud: deployment.Cloud{GCPProject: m.Secrets.Project, Region: m.Region, Registry: strings.TrimSuffix(registry, "/"),
			PostgresHost: "wslab-postgres.wslab-" + st.ID + ".svc.cluster.local", ScalerPrincipal: "wslab_keda_scaler",
			ClusterDNS: m.ClusterDNS, Zone: m.Zone, Cluster: m.Cluster},
	}
	raw, err := yaml.Marshal(in)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(work, "inputs.yaml")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return nil, err
	}
	plan, err := deployment.LoadInputs(path)
	if err != nil {
		return nil, err
	}
	if !plan.Deployable() || !plan.Stacked() {
		return nil, fmt.Errorf("render of %s is not deployable (pending %v)", st.ID, plan.Pending)
	}
	stack, err := deployment.RenderStack(plan)
	if err != nil {
		return nil, err
	}
	objs := append(deployment.Render(plan), stack...)
	if err := deployment.Check(plan, objs); err != nil {
		return nil, fmt.Errorf("render of %s fails the offline checks: %w", st.ID, err)
	}
	return deployment.Marshal(plan, objs)
}

// secrets ensures the environment's Secret Manager resources.
func (m *Materializer) secrets(st *lifecycle.State, kind lifecycle.OpKind, now time.Time) error {
	ids := deployment.StackSecretIDs(st.ID, false)
	labels := secretLabels(st)
	counts := map[string]int{}
	for _, id := range ids {
		if _, err := m.Secrets.Ensure(id, labels); err != nil {
			return err
		}
		n, err := m.Secrets.EnabledVersions(id)
		if err != nil {
			return fmt.Errorf("versions of %s: %w", id, err)
		}
		counts[id] = n
	}
	crt, key := "wslab-"+st.ID+"-entry-tls-crt", "wslab-"+st.ID+"-entry-tls-key"
	for _, id := range ids {
		if counts[id] > 0 || id == crt || id == key {
			continue
		}
		if kind != lifecycle.OpCreate {
			return fmt.Errorf("secret %s has no value; only create generates credentials", id)
		}
		v, err := randomSecret()
		if err != nil {
			return err
		}
		if err := m.Secrets.AddVersion(id, v); err != nil {
			return fmt.Errorf("first value of %s: %w", id, err)
		}
	}
	if counts[crt] == 0 || counts[key] == 0 {
		if kind != lifecycle.OpCreate {
			return errors.New("the entry TLS leaf is missing; only create issues it")
		}
		c, k, err := m.CA.Issue(st.ID, now)
		if err != nil {
			return err
		}
		// Key first: an interruption leaves at most a key without its
		// certificate, and the next attempt adds a fresh matching pair.
		if err := m.Secrets.AddVersion(key, k); err != nil {
			return fmt.Errorf("entry TLS key: %w", err)
		}
		if err := m.Secrets.AddVersion(crt, c); err != nil {
			return fmt.Errorf("entry TLS certificate: %w", err)
		}
	}
	member := m.Secrets.KSAPrincipal("wslab-"+st.ID, "wslab-secrets")
	for _, id := range ids {
		if err := m.Secrets.GrantAccessor(id, member); err != nil {
			return err
		}
	}
	return nil
}

// application is the environment's Argo CD Application at a state commit.
func (m *Materializer) application(st *lifecycle.State, revision string) map[string]any {
	ns := "wslab-" + st.ID
	return map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": "Application",
		"metadata": map[string]any{"name": ns, "namespace": "argocd",
			"labels": map[string]any{envLabel: st.ID, "wslab.dev/kind": string(st.Kind), ownerLabel: strings.ToLower(st.OwnerToken)}},
		"spec": map[string]any{
			"project": "wslab-environments",
			"sources": []any{
				map[string]any{"repoURL": m.RepoURL, "targetRevision": revision, "path": "environments/" + st.ID},
				// The namespace limits follow main and are applied before
				// anything else of the environment.
				map[string]any{"repoURL": m.RepoURL, "targetRevision": "main", "path": "platform/gcp-study/environment-limits",
					"kustomize": map[string]any{"namespace": ns, "commonAnnotations": map[string]any{"argocd.argoproj.io/sync-wave": "-10"}}},
			},
			"destination": map[string]any{"server": "https://kubernetes.default.svc", "namespace": ns},
			"syncPolicy": map[string]any{
				"automated":   map[string]any{"prune": true, "selfHeal": true},
				"syncOptions": []any{"ServerSideApply=true"},
				"retry":       map[string]any{"limit": 5, "backoff": map[string]any{"duration": "10s", "factor": 2, "maxDuration": "3m"}},
			},
		},
	}
}

// ownerLabel binds an Application to the incarnation that created it.
const ownerLabel = "wslab.dev/owner"

func (x *EnvEffects) applyApplication(m *Materializer, st *lifecycle.State, revision string) error {
	app := m.application(st, revision)
	body, _ := json.Marshal(app)
	var cur kobj
	err := x.Kube.do(http.MethodGet, appPath(st.ID), "", nil, &cur)
	switch {
	case errors.Is(err, ErrNotFound):
		return x.Kube.do(http.MethodPost, "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications", "application/json", body, nil)
	case err != nil:
		return err
	case cur.Metadata.Labels[envLabel] != st.ID || cur.Metadata.Labels[ownerLabel] != strings.ToLower(st.OwnerToken):
		return fmt.Errorf("application wslab-%s belongs to another owner: refused", st.ID)
	}
	patch, _ := json.Marshal(map[string]any{"spec": app["spec"]})
	return x.Kube.do(http.MethodPatch, appPath(st.ID), "application/merge-patch+json", patch, nil)
}

// appStatus is what the engine reads of an Application's status.
type appStatus struct {
	Status struct {
		Sync struct {
			Status    string   `json:"status"`
			Revisions []string `json:"revisions"`
		} `json:"sync"`
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
		OperationState *struct {
			Phase   string `json:"phase"`
			Message string `json:"message"`
		} `json:"operationState"`
	} `json:"status"`
}

func (x *EnvEffects) waitReady(st *lifecycle.State, revision string, timeout time.Duration) error {
	deadline := x.Now().Add(timeout)
	last := ""
	for {
		var a appStatus
		err := x.Kube.do(http.MethodGet, appPath(st.ID), "", nil, &a)
		if err == nil {
			s := a.Status
			last = fmt.Sprintf("sync %s %v, health %s", s.Sync.Status, s.Sync.Revisions, s.Health.Status)
			if s.OperationState != nil {
				last += ", operation " + s.OperationState.Phase + ": " + s.OperationState.Message
			}
			if s.Sync.Status == "Synced" && len(s.Sync.Revisions) > 0 && s.Sync.Revisions[0] == revision && s.Health.Status == "Healthy" {
				return x.externalSecretsReady(st)
			}
			// A sync that stalls on an unhealthy wave may never report
			// Synced: the revision compared and the health decide.
			if len(s.Sync.Revisions) > 0 && s.Sync.Revisions[0] == revision && s.Health.Status == "Degraded" {
				failed, err := x.stalledRollouts(st)
				if err != nil {
					return err
				}
				if failed != "" {
					return fmt.Errorf("%w: application wslab-%s at %s: %s", lifecycle.ErrRolloutFailed, st.ID, revision[:12], failed)
				}
			}
		}
		if x.Now().After(deadline) {
			return fmt.Errorf("application wslab-%s not synced and healthy at %s within %s (%s)", st.ID, revision[:12], timeout, last)
		}
		time.Sleep(x.Poll)
	}
}

// stalledRollouts returns the diagnostics of every Deployment of the
// environment whose rollout failed terminally (condition Progressing=False,
// reason ProgressDeadlineExceeded), with its replica counts and the latest
// readiness probe warning of its namespace, or "" when none has. Kubernetes
// reports a stalled Deployment and does not roll it back.
func (x *EnvEffects) stalledRollouts(st *lifecycle.State) (string, error) {
	var l klist
	if err := x.Kube.do(http.MethodGet, nsList(st.ID, appsAPI, "deployments"), "", nil, &l); err != nil {
		return "", err
	}
	var out []string
	for _, raw := range l.Items {
		var d struct {
			Metadata struct{ Name string } `json:"metadata"`
			Status   struct {
				Replicas            int                                              `json:"replicas"`
				UpdatedReplicas     int                                              `json:"updatedReplicas"`
				ReadyReplicas       int                                              `json:"readyReplicas"`
				AvailableReplicas   int                                              `json:"availableReplicas"`
				UnavailableReplicas int                                              `json:"unavailableReplicas"`
				Conditions          []struct{ Type, Status, Reason, Message string } `json:"conditions"`
			} `json:"status"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			return "", err
		}
		for _, c := range d.Status.Conditions {
			if c.Type == "Progressing" && c.Status == "False" && c.Reason == "ProgressDeadlineExceeded" {
				out = append(out, fmt.Sprintf("deployment %s: %s (%s); replicas %d, updated %d, ready %d, available %d, unavailable %d",
					d.Metadata.Name, c.Reason, bounded(c.Message, 160), d.Status.Replicas, d.Status.UpdatedReplicas,
					d.Status.ReadyReplicas, d.Status.AvailableReplicas, d.Status.UnavailableReplicas))
			}
		}
	}
	if len(out) == 0 {
		return "", nil
	}
	var ev klist
	if err := x.Kube.do(http.MethodGet, nsList(st.ID, coreAPI, "events")+"?fieldSelector=reason%3DUnhealthy", "", nil, &ev); err == nil {
		last, at := "", ""
		for _, raw := range ev.Items {
			var e struct {
				InvolvedObject struct{ Name string } `json:"involvedObject"`
				Message        string                `json:"message"`
				LastTimestamp  string                `json:"lastTimestamp"`
			}
			if json.Unmarshal(raw, &e) == nil && e.LastTimestamp >= at {
				last, at = e.InvolvedObject.Name+": "+bounded(e.Message, 160), e.LastTimestamp
			}
		}
		if last != "" {
			out = append(out, "last probe warning "+last)
		}
	}
	return strings.Join(out, "; "), nil
}

// bounded keeps the first n bytes of a controller message on one line.
func bounded(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n] + "..."
	}
	return s
}

func (x *EnvEffects) externalSecretsReady(st *lifecycle.State) error {
	var l klist
	if err := x.Kube.do(http.MethodGet, nsList(st.ID, "/apis/external-secrets.io/v1", "externalsecrets"), "", nil, &l); err != nil {
		return err
	}
	if len(l.Items) == 0 {
		return errors.New("no ExternalSecret observed")
	}
	for _, raw := range l.Items {
		var o struct {
			Metadata struct{ Name string } `json:"metadata"`
			Status   struct {
				Conditions []struct{ Type, Status string } `json:"conditions"`
			} `json:"status"`
		}
		if err := json.Unmarshal(raw, &o); err != nil {
			return err
		}
		ready := false
		for _, c := range o.Status.Conditions {
			ready = ready || c.Type == "Ready" && c.Status == "True"
		}
		if !ready {
			return fmt.Errorf("ExternalSecret %s is not Ready", o.Metadata.Name)
		}
	}
	return nil
}

// materialize runs the steps above for preview and staging.
func (x *EnvEffects) materialize(st *lifecycle.State, real *lifecycle.Realization, kind lifecycle.OpKind) error {
	m := x.App
	if m == nil {
		return fmt.Errorf("application materialization of %s is not configured", st.ID)
	}
	if st.Kind != environment.KindPreview && st.Kind != environment.KindStaging {
		return fmt.Errorf("%s %s is promoted by a reviewed change on main, not materialized by the engine", st.Kind, st.ID)
	}
	manifest, err := m.desired(st, real)
	if err != nil {
		return err
	}
	if err := m.secrets(st, kind, x.Now()); err != nil {
		return err
	}
	rev, err := m.State.Publish("environments/"+st.ID+"/manifest.yaml", manifest,
		fmt.Sprintf("chore(env): render %s %s (%s)\n\nRealization %s of release %s at %s.", st.Kind, st.ID, real.Name, real.Name, real.Release, real.Revision))
	if err != nil {
		return err
	}
	if kind == lifecycle.OpUpdate {
		// A sync still running for an earlier generation (for example one
		// waiting on a rollout that will never be ready) would hold the new
		// revision back: end it first.
		if err := x.settleSync(st); err != nil {
			return err
		}
	}
	if err := x.applyApplication(m, st, rev); err != nil {
		return fmt.Errorf("application wslab-%s: %w", st.ID, err)
	}
	if err := x.waitReady(st, rev, m.Timeout); err != nil {
		return err
	}
	if m.Seed == nil {
		return nil
	}
	return m.Seed(st, filepath.Join(m.RealizationDir(st.ID, real.Name), "environment.yaml"))
}
