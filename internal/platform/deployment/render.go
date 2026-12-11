package deployment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

// Object is one rendered Kubernetes object.
type Object = map[string]any

// Fixed names of the rendered objects and of the Secrets they reference.
// Secrets are never rendered: they are materialized in the namespace by the
// cloud secret path (ESO, P07) and referenced here by name and key only.
const (
	envConfigMap       = "wslab-environment"
	runtimeSecret      = "wslab-app-runtime-password"
	migratorSecret     = "wslab-migrator-password"
	entryTLSSecret     = "wslab-entry-tls"
	scalerSecret       = "wslab-keda-scaler-password"
	scalerAuth         = "wslab-dispatcher-scaler"
	migrationJob       = "wslab-migrate"
	envFile            = "/etc/wslab/environment.yaml"
	secretDir          = "/run/secrets/wslab"
	workerMaxActivity  = "dev.wslab.worker/max-concurrent-activities"
	recordDigest       = "dev.wslab.environment/record-sha256"
	migrationSerialize = "dev.wslab.migration/serialization"
	syncWave           = "argocd.argoproj.io/sync-wave"
	argoHook           = "argocd.argoproj.io/hook"
)

// Render turns a plan into the environment's Kubernetes objects in a fixed
// order. It never contacts a cluster or a registry.
func Render(p *Plan) []Object {
	id := p.Inputs.Environment.ID
	pol := p.Policy.Workloads
	pending := strings.Join(p.Pending, ",")
	cm := p.object("v1", "ConfigMap", envConfigMap, "environment", "-2")
	cm["data"] = map[string]any{
		"environment.yaml":   string(p.RecordRaw),
		"identity.realm":     "wslab-" + id,
		"workflow.namespace": "wslab-" + id,
		"workflow.taskQueue": "wslab-" + id + environment.FollowupsQueueSuffix,
		"database.name":      p.Record.Isolation.Database.Name,
		"render.deployable":  strconv.FormatBool(p.Deployable()),
		"render.pending":     pending,
	}
	ns := p.object("v1", "Namespace", p.Namespace(), "environment", "-10")
	delete(ns["metadata"].(map[string]any), "namespace")
	if p.Stacked() {
		// Ownership, telemetry opt-in and edge attachment (ADR-0015 A5).
		l := ns["metadata"].(map[string]any)["labels"].(map[string]any)
		l["study"], l["wslab.dev/environment"], l["wslab.dev/telemetry"], l["wslab.dev/edge-routes"] = "wslab", p.Inputs.Environment.ID, "true", "true"
	}

	auth := p.object("keda.sh/v1alpha1", "TriggerAuthentication", scalerAuth, "dispatcher", "-2")
	auth["spec"] = map[string]any{"secretTargetRef": []any{
		map[string]any{"parameter": "password", "name": scalerSecret, "key": "password"}}}

	job := p.object("batch/v1", "Job", migrationJob, "migration", "-1")
	meta := job["metadata"].(map[string]any)["annotations"].(map[string]any)
	meta[argoHook] = "Sync"
	meta["argocd.argoproj.io/hook-delete-policy"] = "BeforeHookCreation"
	meta[migrationSerialize] = pol["migrations"].Serialization
	migrate := container("migrate", p.Images["api"], "50m", "64Mi", "250m", "128Mi",
		append(p.dbEnv("WSLAB_DB_MIGRATOR_PASSWORD_FILE"),
			env("WSLAB_CREATED_BY_EVENT", p.Record.Lifecycle.CreatedByEvent), env("WSLAB_MIGRATION_LOCK_WAIT", "60s")))
	migrate["command"] = []any{"/usr/local/bin/migrate"}
	migrate["volumeMounts"] = []any{envMount(), secretMount()}
	job["spec"] = map[string]any{"backoffLimit": 0, "template": map[string]any{
		"metadata": map[string]any{"labels": p.labels("migration")},
		"spec": map[string]any{"restartPolicy": "Never", "containers": []any{migrate},
			"volumes": []any{envVolume(), secretVolume(migratorSecret, "password", "password")}},
	}}

	apiEnv := append(p.dbEnv("WSLAB_DB_RUNTIME_PASSWORD_FILE"), env("WSLAB_HTTP_ADDR", ":8080"))
	if p.Stacked() {
		apiEnv = append(apiEnv, env("WSLAB_IDENTITY_CA_FILE", caFile))
	}
	api := container("api", p.Images["api"], "100m", "128Mi", "500m", "256Mi", apiEnv)
	api["ports"] = []any{port("http", 8080)}
	api["readinessProbe"] = probe(map[string]any{"httpGet": map[string]any{"path": pol["api"].ReadinessPath, "port": "http"}})
	api["livenessProbe"] = probe(map[string]any{"httpGet": map[string]any{"path": "/health/live", "port": "http"}})
	api["volumeMounts"] = []any{envMount(), secretMount()}
	if p.Stacked() {
		api["volumeMounts"] = append(api["volumeMounts"].([]any), stackMount("ca.pem", caFile))
	}

	web := container("web", p.Images["web"], "100m", "192Mi", "500m", "384Mi", []any{
		env("WSLAB_ENV_ID", id), env("WSLAB_RUNTIME_TARGET", p.Record.Runtime.Target),
		env("WSLAB_SERVICE_NAMESPACE", p.Record.Observability.ServiceNamespace),
		env("WSLAB_DEPLOYMENT_TIER", p.Record.Observability.DeploymentTier),
		env("WSLAB_OTLP_ENDPOINT", p.Record.Observability.OTLPEndpointRef), env("WSLAB_RELEASE_ID", p.Inputs.ReleaseID)})
	web["ports"] = []any{port("http", 3000)}
	web["readinessProbe"] = probe(map[string]any{"httpGet": map[string]any{"path": pol["web"].ReadinessPath, "port": "http"}})
	web["livenessProbe"] = probe(map[string]any{"tcpSocket": map[string]any{"port": "http"}})
	entry := container("entry", p.Images["entry"], "50m", "32Mi", "200m", "64Mi", nil)
	entry["ports"] = []any{port("https", 8443)}
	entryCheck := map[string]any{"exec": map[string]any{"command": []any{"wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8081/entry-health"}}}
	entry["readinessProbe"] = probe(entryCheck)
	entry["livenessProbe"] = probe(entryCheck)
	entry["volumeMounts"] = []any{map[string]any{"name": "entry-tls", "mountPath": "/etc/nginx/tls", "readOnly": true}}
	if p.Stacked() {
		entry["volumeMounts"] = append(entry["volumeMounts"].([]any), stackMount("wslab-upstreams.conf", "/etc/nginx/wslab-upstreams.conf"))
	}
	entryTLS := map[string]any{"name": "entry-tls", "secret": map[string]any{"secretName": entryTLSSecret, "items": []any{
		map[string]any{"key": "tls.crt", "path": "entry.pem"}, map[string]any{"key": "tls.key", "path": "entry-key.pem"}}}}

	worker := container("worker", p.Images["worker"], "100m", "128Mi", "500m", "256Mi", p.dbEnv("WSLAB_DB_RUNTIME_PASSWORD_FILE"))
	worker["readinessProbe"] = probe(execProbe("/usr/local/bin/worker"))
	worker["livenessProbe"] = probe(execProbe("/usr/local/bin/worker"))
	worker["volumeMounts"] = []any{envMount(), secretMount()}

	disp := container("dispatcher", p.Images["worker"], "50m", "64Mi", "250m", "128Mi", p.dbEnv("WSLAB_DB_RUNTIME_PASSWORD_FILE"))
	disp["command"] = []any{"/usr/local/bin/dispatcher"}
	disp["readinessProbe"] = probe(execProbe("/usr/local/bin/dispatcher"))
	disp["livenessProbe"] = probe(execProbe("/usr/local/bin/dispatcher"))
	disp["volumeMounts"] = []any{envMount(), secretMount()}

	runtimeVolumes := []any{envVolume(), secretVolume(runtimeSecret, "password", "password")}
	apiVolumes, webVolumes := runtimeVolumes, []any{entryTLS}
	if p.Stacked() {
		apiVolumes = append(append([]any{}, runtimeVolumes...), stackVolume())
		webVolumes = append(webVolumes, stackVolume())
	}
	apiDep := p.deployment("api", pol["api"], []any{api}, apiVolumes)
	webDep := p.deployment("web", pol["web"], []any{web, entry}, webVolumes)
	workerDep := p.deployment("worker", pol["worker"], []any{worker}, runtimeVolumes)
	workerDep["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)["annotations"] =
		map[string]any{workerMaxActivity: strconv.Itoa(pol["worker"].MaxConcurrentActivities)}
	dispDep := p.deployment("dispatcher", pol["dispatcher"], []any{disp}, runtimeVolumes)
	// The runtimes read the record once at start: a changed record (for
	// example main's model mode) changes their pod templates, so the change
	// rolls out from Git like any other instead of waiting for a restart.
	sum := sha256.Sum256(p.RecordRaw)
	for _, d := range []Object{apiDep, workerDep, dispDep} {
		meta := d["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)
		a, _ := meta["annotations"].(map[string]any)
		if a == nil {
			a = map[string]any{}
		}
		a[recordDigest] = hex.EncodeToString(sum[:])
		meta["annotations"] = a
	}
	if p.Stacked() {
		// Own identities, no API token in any pod (ADR-0015 A5).
		for _, d := range []struct {
			o  Object
			sa string
		}{{apiDep, "wslab-app"}, {webDep, "wslab-app"}, {workerDep, "wslab-worker"}, {dispDep, "wslab-app"}, {job, "wslab-app"}} {
			ps := d.o["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)
			ps["serviceAccountName"], ps["automountServiceAccountToken"] = d.sa, false
		}
	}

	// Wave 1: KEDA logs in as the scaler principal, which the stack
	// provisions in wave 0, after the migrations.
	so := p.object("keda.sh/v1alpha1", "ScaledObject", "wslab-dispatcher", "dispatcher", "1")
	sc := pol["dispatcher"].Scaling
	so["spec"] = map[string]any{
		"scaleTargetRef":  map[string]any{"name": "wslab-dispatcher"},
		"minReplicaCount": sc.MinReplicas,
		"maxReplicaCount": sc.MaxReplicas,
		"triggers": []any{map[string]any{
			"type":              "postgresql",
			"authenticationRef": map[string]any{"name": scalerAuth},
			"metadata": map[string]any{
				"host": p.Inputs.Cloud.PostgresHost, "port": "5432", "userName": p.Inputs.Cloud.ScalerPrincipal,
				"dbName": p.Record.Isolation.Database.Name, "sslmode": "disable",
				// Outstanding work includes leased (inflight) rows (ADR-0007).
				"query":                      outboxQuery(id),
				"targetQueryValue":           "1",
				"activationTargetQueryValue": "0",
			},
		}},
	}

	entrySvc := p.service("web", "wslab-entry", "https", 8443)
	if p.Stacked() {
		// The load balancer speaks TLS to the entry (GKE Gateway backend).
		entrySvc["spec"].(map[string]any)["ports"].([]any)[0].(map[string]any)["appProtocol"] = "HTTPS"
	}
	objs := []Object{ns, cm, auth, job, apiDep, webDep, workerDep, dispDep,
		p.service("api", "wslab-api", "http", 8080), entrySvc, so}
	// Main's namespace belongs to its data tier (components/temporal-main):
	// the application never owns it, so no second Application can prune it.
	if p.Stacked() && p.Record.Kind == environment.KindMain {
		objs = objs[1:]
	}
	return objs
}

// caFile is where workloads find the internal CA's public certificate.
const caFile = "/etc/wslab-ca/ca.pem"

func stackVolume() map[string]any {
	return map[string]any{"name": "stack", "configMap": map[string]any{"name": "wslab-stack"}}
}

func stackMount(key, path string) map[string]any {
	return map[string]any{"name": "stack", "mountPath": path, "subPath": key, "readOnly": true}
}

func outboxQuery(id string) string {
	return "SELECT count(*) FROM integration.outbox WHERE environment_id = '" + id + "' AND status IN ('pending', 'inflight')"
}

// Marshal writes the objects as one deterministic multi-document YAML stream.
func Marshal(p *Plan, objs []Object) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Rendered by ops/wslabdeploy for environment %s (%s), release %s.\n# deployable: %t",
		p.Inputs.Environment.ID, p.Inputs.Environment.Kind, p.Inputs.ReleaseID, p.Deployable())
	if !p.Deployable() {
		fmt.Fprintf(&b, " (pending: %s)", strings.Join(p.Pending, ", "))
	}
	b.WriteString("\n# Offline render only: not applied, admitted or rolled out.\n")
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	for _, o := range objs {
		if err := enc.Encode(o); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), enc.Close()
}

// ParseManifests decodes a multi-document YAML stream into objects.
func ParseManifests(data []byte) ([]Object, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var objs []Object
	for {
		var o Object
		err := dec.Decode(&o)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return objs, nil
			}
			return nil, fmt.Errorf("decode manifests: %w", err)
		}
		if o != nil {
			objs = append(objs, o)
		}
	}
}

func (p *Plan) labels(component string) map[string]any {
	return map[string]any{
		"app.kubernetes.io/name":       "wslab-" + component,
		"app.kubernetes.io/instance":   p.Inputs.Environment.ID,
		"app.kubernetes.io/component":  component,
		"app.kubernetes.io/part-of":    "wslab",
		"app.kubernetes.io/managed-by": "wslabdeploy",
		"app.kubernetes.io/version":    p.Inputs.ReleaseID,
		"dev.wslab.environment.id":     p.Inputs.Environment.ID,
		"dev.wslab.environment.kind":   p.Inputs.Environment.Kind,
		"dev.wslab.release.id":         p.Inputs.ReleaseID,
	}
}

// selector is the immutable subset of the pod labels (no release id).
func (p *Plan) selector(component string) map[string]any {
	return map[string]any{"app.kubernetes.io/name": "wslab-" + component, "app.kubernetes.io/instance": p.Inputs.Environment.ID}
}

func (p *Plan) object(apiVersion, kind, name, component, wave string) Object {
	return Object{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{
		"name": name, "namespace": p.Namespace(), "labels": p.labels(component),
		"annotations": map[string]any{syncWave: wave},
	}}
}

func (p *Plan) deployment(component string, w Workload, containers, volumes []any) Object {
	d := p.object("apps/v1", "Deployment", "wslab-"+component, component, "0")
	spec := map[string]any{
		"selector": map[string]any{"matchLabels": p.selector(component)},
		"template": map[string]any{
			"metadata": map[string]any{"labels": p.labels(component)},
			"spec": map[string]any{"containers": containers, "volumes": volumes,
				"terminationGracePeriodSeconds": w.TerminationGracePeriodSeconds},
		},
	}
	if w.TerminationGracePeriodSeconds == 0 {
		delete(spec["template"].(map[string]any)["spec"].(map[string]any), "terminationGracePeriodSeconds")
	}
	// The dispatcher has neither replicas nor strategy: KEDA owns its scale.
	if w.Kind != KindDispatcher {
		spec["replicas"] = w.Replicas
		strategy := map[string]any{"type": w.Strategy}
		if w.RollingUpdate != nil {
			strategy["rollingUpdate"] = map[string]any{
				"maxSurge": intOrStr(w.RollingUpdate.MaxSurge), "maxUnavailable": intOrStr(w.RollingUpdate.MaxUnavailable)}
		}
		spec["strategy"] = strategy
	}
	if w.ProgressDeadlineSeconds > 0 {
		spec["progressDeadlineSeconds"] = w.ProgressDeadlineSeconds
	}
	d["spec"] = spec
	return d
}

func (p *Plan) service(component, name, portName string, number int) Object {
	s := p.object("v1", "Service", name, component, "0")
	s["spec"] = map[string]any{"type": "ClusterIP", "selector": p.selector(component), "ports": []any{
		map[string]any{"name": portName, "port": number, "targetPort": portName, "protocol": "TCP"}}}
	return s
}

func container(name, image, cpuReq, memReq, cpuLim, memLim string, envs []any) map[string]any {
	c := map[string]any{"name": name, "image": image, "resources": map[string]any{
		"requests": map[string]any{"cpu": cpuReq, "memory": memReq},
		"limits":   map[string]any{"cpu": cpuLim, "memory": memLim},
	}}
	if len(envs) > 0 {
		c["env"] = envs
	}
	return c
}

// dbEnv points a Go binary at its environment record and its password file.
func (p *Plan) dbEnv(passwordFileVar string) []any {
	return []any{env("WSLAB_ENVIRONMENT_FILE", envFile), env("WSLAB_DB_HOST", p.Inputs.Cloud.PostgresHost),
		env("WSLAB_DB_PORT", "5432"), env(passwordFileVar, secretDir+"/password")}
}

func env(name, value string) map[string]any { return map[string]any{"name": name, "value": value} }

func port(name string, n int) map[string]any {
	return map[string]any{"name": name, "containerPort": n, "protocol": "TCP"}
}

func probe(handler map[string]any) map[string]any {
	handler["periodSeconds"] = 5
	handler["failureThreshold"] = 3
	return handler
}

func execProbe(binary string) map[string]any {
	return map[string]any{"exec": map[string]any{"command": []any{binary, "healthcheck"}}}
}

func envVolume() map[string]any {
	return map[string]any{"name": "environment", "configMap": map[string]any{"name": envConfigMap,
		"items": []any{map[string]any{"key": "environment.yaml", "path": "environment.yaml"}}}}
}

func envMount() map[string]any {
	return map[string]any{"name": "environment", "mountPath": "/etc/wslab", "readOnly": true}
}

func secretVolume(secret, key, path string) map[string]any {
	return map[string]any{"name": "db-password", "secret": map[string]any{"secretName": secret,
		"items": []any{map[string]any{"key": key, "path": path}}}}
}

func secretMount() map[string]any {
	return map[string]any{"name": "db-password", "mountPath": secretDir, "readOnly": true}
}

func intOrStr(v string) any {
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	return v
}
