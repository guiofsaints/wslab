package deployment

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/guiofsaints/wslab/internal/platform/environment"
)

// Pinned schemas (see schemas/README.md): Kubernetes v1.35.0 and KEDA v2.21.1.
//
//go:embed schemas/*.json
var schemaFS embed.FS

// allowedKinds maps every apiVersion/kind the renderer may emit to its schema.
var allowedKinds = map[string]string{
	"v1/Namespace":                           "namespace-v1.json",
	"v1/ConfigMap":                           "configmap-v1.json",
	"v1/Service":                             "service-v1.json",
	"apps/v1/Deployment":                     "deployment-apps-v1.json",
	"batch/v1/Job":                           "job-batch-v1.json",
	"keda.sh/v1alpha1/ScaledObject":          "scaledobject-keda-v1alpha1.json",
	"keda.sh/v1alpha1/TriggerAuthentication": "triggerauthentication-keda-v1alpha1.json",
}

var compiledSchemas = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	out := map[string]*jsonschema.Schema{}
	for key, file := range allowedKinds {
		data, err := schemaFS.ReadFile("schemas/" + file)
		if err != nil {
			return nil, err
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("schema %s: %w", file, err)
		}
		if err := c.AddResource(file, doc); err != nil {
			return nil, err
		}
		if out[key], err = c.Compile(file); err != nil {
			return nil, fmt.Errorf("schema %s: %w", file, err)
		}
	}
	return out, nil
})

var (
	immutableImage = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]+)?/[a-z0-9._/-]+@sha256:[0-9a-f]{64}$`)
	secretName     = regexp.MustCompile(`(?i)(PASSWORD|SECRET|TOKEN|CREDENTIAL|PRIVATE|API_?KEY)`)
)

// Check validates rendered objects offline against the pinned schemas and the
// wslab policy rules for the plan's environment. It proves structure and
// policy only: not server admission, controller behavior or a rollout.
func Check(p *Plan, all []Object) error {
	schemas, err := compiledSchemas()
	if err != nil {
		return err
	}
	var objs, stack []Object
	for _, o := range all {
		if str(o, "metadata", "labels", "app.kubernetes.io/managed-by") == stackManager {
			stack = append(stack, o)
		} else {
			objs = append(objs, o)
		}
	}
	var errs []error
	switch {
	case p.Stacked() && len(stack) == 0:
		errs = append(errs, errors.New("the environment stack is missing"))
	case !p.Stacked() && len(stack) > 0:
		errs = append(errs, errors.New("an environment stack needs clusterDNS in the render inputs"))
	case len(stack) > 0:
		if err := CheckStack(p, stack); err != nil {
			errs = append(errs, err)
		}
	}
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	id, ns := p.Inputs.Environment.ID, p.Namespace()
	wantLabels := p.labels("")
	seen := map[string]bool{}
	byKey := map[string]Object{}
	count := map[string]int{}
	for _, o := range objs {
		apiVersion, kind, name := str(o, "apiVersion"), str(o, "kind"), str(o, "metadata", "name")
		ref := fmt.Sprintf("%s %s/%s", apiVersion, kind, name)
		key := apiVersion + "/" + kind
		sch, ok := schemas[key]
		if !ok {
			add("%s: apiVersion/kind is not allowed", ref)
			continue
		}
		if err := validateSchema(sch, o); err != nil {
			add("%s: schema: %v", ref, err)
		}
		uid := key + "|" + str(o, "metadata", "namespace") + "|" + name
		if seen[uid] {
			add("%s: duplicate object", ref)
		}
		seen[uid] = true
		byKey[kind+"/"+name] = o
		count[kind]++
		switch {
		case kind == "Namespace" && name != ns:
			add("%s: namespace must be %s", ref, ns)
		case kind != "Namespace" && str(o, "metadata", "namespace") != ns:
			add("%s: must live in namespace %s, not %q", ref, ns, str(o, "metadata", "namespace"))
		}
		checkLabels(ref, mp(o, "metadata", "labels"), wantLabels, add)
		if kind == "Secret" {
			add("%s: secrets are referenced, never rendered", ref)
		}
	}
	namespaces := 1
	if p.Stacked() && p.Record.Kind == environment.KindMain {
		namespaces = 0 // main's namespace is owned by the platform (components/temporal-main)
	}
	for kind, n := range map[string]int{"Namespace": namespaces, "ConfigMap": 1, "Deployment": 4, "Service": 2, "Job": 1, "ScaledObject": 1, "TriggerAuthentication": 1} {
		if count[kind] != n {
			add("expected %d %s object(s), found %d", n, kind, count[kind])
		}
	}
	checkScope(p, byKey["ConfigMap/"+envConfigMap], add)
	pol := p.Policy.Workloads
	for comp, imgs := range map[string]map[string]string{
		"api":        {"api": p.Images["api"]},
		"web":        {"web": p.Images["web"], "entry": p.Images["entry"]},
		"worker":     {"worker": p.Images["worker"]},
		"dispatcher": {"dispatcher": p.Images["worker"]},
	} {
		d := byKey["Deployment/wslab-"+comp]
		if d == nil {
			add("Deployment wslab-%s is missing", comp)
			continue
		}
		checkDeployment(comp, d, pol[comp], wantLabels, add)
		checkPod("Deployment wslab-"+comp, mp(d, "spec", "template", "spec"), imgs, true, add)
	}
	checkMigration(p, objs, add)
	for _, o := range objs {
		if str(o, "kind") == "Service" {
			checkService(o, byKey, add)
		}
	}
	checkScaler(p, objs, byKey, id, add)
	return errors.Join(errs...)
}

func validateSchema(sch *jsonschema.Schema, o Object) error {
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return err
	}
	return sch.Validate(inst)
}

// checkLabels requires the environment, kind and release labels of this plan
// on every object: an object labelled for another environment is shared
// ownership and fails.
func checkLabels(ref string, got, want map[string]any, add func(string, ...any)) {
	for _, k := range []string{"app.kubernetes.io/name", "app.kubernetes.io/instance", "app.kubernetes.io/component",
		"app.kubernetes.io/part-of", "app.kubernetes.io/managed-by", "app.kubernetes.io/version"} {
		if _, ok := got[k].(string); !ok {
			add("%s: label %s is required", ref, k)
		}
	}
	for _, k := range []string{"app.kubernetes.io/instance", "app.kubernetes.io/version",
		"dev.wslab.environment.id", "dev.wslab.environment.kind", "dev.wslab.release.id"} {
		if got[k] != want[k] {
			add("%s: label %s must be %q, got %v", ref, k, want[k], got[k])
		}
	}
}

func checkScope(p *Plan, cm Object, add func(string, ...any)) {
	if cm == nil {
		add("ConfigMap %s is missing", envConfigMap)
		return
	}
	id := p.Inputs.Environment.ID
	want := map[string]string{
		"identity.realm":     "wslab-" + id,
		"workflow.namespace": "wslab-" + id,
		"workflow.taskQueue": "wslab-" + id + environment.FollowupsQueueSuffix,
		"database.name":      p.Record.Isolation.Database.Name,
		"render.deployable":  strconv.FormatBool(p.Deployable()),
		"render.pending":     strings.Join(p.Pending, ","),
	}
	data := mp(cm, "data")
	for k, v := range want {
		if data[k] != v {
			add("ConfigMap %s: %s must be %q, got %v", envConfigMap, k, v, data[k])
		}
	}
	rec, err := environment.Parse([]byte(str(cm, "data", "environment.yaml")))
	if err != nil || rec.ID != id || string(rec.Kind) != p.Inputs.Environment.Kind {
		add("ConfigMap %s: environment.yaml must be the valid record of %s", envConfigMap, id)
	}
}

func checkDeployment(comp string, d Object, w Workload, labels map[string]any, add func(string, ...any)) {
	ref := "Deployment wslab-" + comp
	spec := mp(d, "spec")
	tmplLabels := mp(spec, "template", "metadata", "labels")
	sel := mp(spec, "selector", "matchLabels")
	if len(sel) == 0 {
		add("%s: selector.matchLabels is required", ref)
	}
	for k, v := range sel {
		if tmplLabels[k] != v {
			add("%s: selector %s=%v does not match the pod template labels", ref, k, v)
		}
	}
	checkLabels(ref+" pod template", tmplLabels, labels, add)
	if wave := str(d, "metadata", "annotations", syncWave); wave != "0" {
		add("%s: sync-wave must be 0 (after the migration Job), got %q", ref, wave)
	}
	if got, _ := mp(spec, "template", "spec")["terminationGracePeriodSeconds"].(int); w.TerminationGracePeriodSeconds > 0 && got != w.TerminationGracePeriodSeconds {
		add("%s: terminationGracePeriodSeconds must be %d", ref, w.TerminationGracePeriodSeconds)
	}
	strategy := mp(spec, "strategy")
	ru := mp(strategy, "rollingUpdate")
	if w.Kind == KindDispatcher {
		if _, ok := spec["replicas"]; ok {
			add("%s: replicas must be omitted; KEDA owns dispatcher scaling", ref)
		}
		return
	}
	if replicas, _ := spec["replicas"].(int); replicas != w.Replicas {
		add("%s: replicas must be %d", ref, w.Replicas)
	}
	switch str(strategy, "type") {
	case RecreateStrategy:
		if _, ok := strategy["rollingUpdate"]; ok {
			add("%s: Recreate cannot set rollingUpdate", ref)
		}
	case RollingUpdateStrategy:
		surge, unavail := fmt.Sprint(ru["maxSurge"]), fmt.Sprint(ru["maxUnavailable"])
		s, err1 := parseIntOrPercent(surge)
		u, err2 := parseIntOrPercent(unavail)
		if err1 != nil || err2 != nil {
			add("%s: rollingUpdate maxSurge and maxUnavailable must be integers or percentages", ref)
		} else if s == 0 && u == 0 {
			add("%s: rollingUpdate maxSurge and maxUnavailable cannot both be zero", ref)
		}
		if w.RollingUpdate != nil && (surge != w.RollingUpdate.MaxSurge || unavail != w.RollingUpdate.MaxUnavailable) {
			add("%s: rollingUpdate must be maxSurge %s / maxUnavailable %s per policy", ref, w.RollingUpdate.MaxSurge, w.RollingUpdate.MaxUnavailable)
		}
	default:
		add("%s: strategy.type must be RollingUpdate or Recreate", ref)
	}
	if str(strategy, "type") != w.Strategy {
		add("%s: strategy must be %s per policy", ref, w.Strategy)
	}
	if w.Kind == KindWorker {
		if str(strategy, "type") != RollingUpdateStrategy || fmt.Sprint(ru["maxSurge"]) != "0" || fmt.Sprint(ru["maxUnavailable"]) != "1" {
			add("%s: worker requires RollingUpdate maxSurge 0 / maxUnavailable 1", ref)
		}
		if str(spec, "template", "metadata", "annotations", workerMaxActivity) != strconv.Itoa(w.MaxConcurrentActivities) {
			add("%s: pod annotation %s must be %d", ref, workerMaxActivity, w.MaxConcurrentActivities)
		}
	}
}

// checkPod checks images, resources, probes, ports, env and volumes.
func checkPod(ref string, spec map[string]any, images map[string]string, probes bool, add func(string, ...any)) {
	containers := list(spec, "containers")
	if len(containers) != len(images) {
		add("%s: expected containers %v", ref, keys(images))
	}
	for _, raw := range containers {
		c, _ := raw.(map[string]any)
		name := str(c, "name")
		cref := ref + " container " + name
		img := str(c, "image")
		switch want, ok := images[name]; {
		case !ok:
			add("%s: unexpected container", cref)
		case !immutableImage.MatchString(img):
			add("%s: image %q is not an immutable <repository>@sha256:<digest> reference", cref, img)
		case img != want:
			add("%s: image %q does not match the render input %q", cref, img, want)
		}
		for _, r := range []string{"requests", "limits"} {
			for _, q := range []string{"cpu", "memory"} {
				if str(c, "resources", r, q) == "" {
					add("%s: resources.%s.%s is required", cref, r, q)
				}
			}
		}
		if probes {
			for _, pr := range []string{"readinessProbe", "livenessProbe"} {
				if len(mp(c, pr)) == 0 {
					add("%s: %s is required", cref, pr)
				}
			}
		}
		for _, pt := range list(c, "ports") {
			if _, ok := pt.(map[string]any)["hostPort"]; ok {
				add("%s: hostPort is not allowed (private exposure)", cref)
			}
		}
		for _, raw := range list(c, "env") {
			e, _ := raw.(map[string]any)
			n := str(e, "name")
			if from := mp(e, "valueFrom"); len(from) > 0 {
				if len(mp(from, "secretKeyRef")) == 0 && len(mp(from, "configMapKeyRef")) == 0 && len(mp(from, "fieldRef")) == 0 {
					add("%s: env %s may only use secretKeyRef, configMapKeyRef or fieldRef", cref, n)
				}
				continue
			}
			v := str(e, "value")
			if secretName.MatchString(n) && (!strings.HasSuffix(n, "_FILE") || !strings.HasPrefix(v, "/run/secrets/")) {
				add("%s: env %s carries a literal secret value; use a secret reference", cref, n)
			}
		}
	}
	for _, raw := range list(spec, "volumes") {
		v, _ := raw.(map[string]any)
		switch {
		case len(mp(v, "configMap")) > 0, len(mp(v, "emptyDir")) > 0:
		case str(v, "secret", "secretName") != "":
		default:
			add("%s: volume %s must be a configMap, emptyDir or named secret reference", ref, str(v, "name"))
		}
	}
	if _, ok := spec["hostNetwork"]; ok {
		add("%s: hostNetwork is not allowed", ref)
	}
}

func checkMigration(p *Plan, objs []Object, add func(string, ...any)) {
	var jobs []Object
	for _, o := range objs {
		if str(o, "kind") == "Job" {
			jobs = append(jobs, o)
		}
	}
	if len(jobs) != 1 {
		add("exactly one migration Job is required, found %d", len(jobs))
		return
	}
	j := jobs[0]
	ref := "Job " + str(j, "metadata", "name")
	ann := mp(j, "metadata", "annotations")
	if ann[argoHook] != "Sync" || ann[syncWave] != "-1" {
		add("%s: must be an Argo CD Sync hook in sync-wave -1 (before the wave-0 rollout)", ref)
	}
	if ann[migrationSerialize] != p.Policy.Workloads["migrations"].Serialization {
		add("%s: annotation %s must be %s", ref, migrationSerialize, p.Policy.Workloads["migrations"].Serialization)
	}
	if bl, ok := mp(j, "spec")["backoffLimit"].(int); !ok || bl != 0 {
		add("%s: backoffLimit must be 0", ref)
	}
	pod := mp(j, "spec", "template", "spec")
	if str(pod, "restartPolicy") != "Never" {
		add("%s: restartPolicy must be Never", ref)
	}
	checkPod(ref, pod, map[string]string{"migrate": p.Images["api"]}, false, add)
	if c := list(pod, "containers"); len(c) == 1 && fmt.Sprint(c[0].(map[string]any)["command"]) != "[/usr/local/bin/migrate]" {
		add("%s: command must be /usr/local/bin/migrate", ref)
	}
}

func checkService(s Object, byKey map[string]Object, add func(string, ...any)) {
	ref := "Service " + str(s, "metadata", "name")
	spec := mp(s, "spec")
	if t := str(spec, "type"); t != "" && t != "ClusterIP" {
		add("%s: type %s is not allowed; exposure is private (ClusterIP only)", ref, t)
	}
	for _, f := range []string{"externalIPs", "loadBalancerIP", "externalName"} {
		if _, ok := spec[f]; ok {
			add("%s: %s is not allowed (private exposure)", ref, f)
		}
	}
	sel := mp(spec, "selector")
	for _, o := range byKey {
		if str(o, "kind") != "Deployment" {
			continue
		}
		tmpl := mp(o, "spec", "template")
		if !matches(sel, mp(tmpl, "metadata", "labels")) {
			continue
		}
		var names []string
		for _, c := range list(tmpl, "spec", "containers") {
			for _, pt := range list(c, "ports") {
				names = append(names, str(pt, "name"))
			}
		}
		for _, pt := range list(spec, "ports") {
			if !slices.Contains(names, fmt.Sprint(pt.(map[string]any)["targetPort"])) {
				add("%s: targetPort %v is not a named container port of %s", ref, pt.(map[string]any)["targetPort"], str(o, "metadata", "name"))
			}
		}
		return
	}
	add("%s: selector matches no rendered Deployment", ref)
}

func checkScaler(p *Plan, objs []Object, byKey map[string]Object, id string, add func(string, ...any)) {
	var owners []string
	for _, o := range objs {
		if str(o, "kind") == "ScaledObject" && str(o, "spec", "scaleTargetRef", "name") == "wslab-dispatcher" {
			owners = append(owners, str(o, "metadata", "name"))
		}
	}
	if len(owners) != 1 {
		add("the dispatcher needs exactly one scaling owner (ScaledObject), found %v", owners)
		return
	}
	so := byKey["ScaledObject/"+owners[0]]
	ref := "ScaledObject " + owners[0]
	if wave := str(so, "metadata", "annotations", syncWave); wave != "1" {
		add("%s: sync-wave must be 1 (after the scaler principal is provisioned in wave 0), got %q", ref, wave)
	}
	sc := p.Policy.Workloads["dispatcher"].Scaling
	spec := mp(so, "spec")
	if mn, ok := spec["minReplicaCount"].(int); !ok || mn != sc.MinReplicas {
		add("%s: minReplicaCount must be %d", ref, sc.MinReplicas)
	}
	if mx, ok := spec["maxReplicaCount"].(int); !ok || mx != sc.MaxReplicas {
		add("%s: maxReplicaCount must be %d", ref, sc.MaxReplicas)
	}
	trig := list(spec, "triggers")
	if len(trig) != 1 || str(trig[0], "type") != "postgresql" {
		add("%s: requires exactly one postgresql trigger", ref)
		return
	}
	md := mp(trig[0], "metadata")
	if md["query"] != outboxQuery(id) || md["dbName"] != p.Record.Isolation.Database.Name {
		add("%s: trigger must count this environment's pending and inflight outbox rows in %s", ref, p.Record.Isolation.Database.Name)
	}
	if _, ok := md["password"]; ok {
		add("%s: trigger metadata carries a literal password; use the TriggerAuthentication", ref)
	}
	auth := byKey["TriggerAuthentication/"+str(trig[0], "authenticationRef", "name")]
	if auth == nil {
		add("%s: authenticationRef must name a rendered TriggerAuthentication", ref)
	} else if len(list(auth, "spec", "secretTargetRef")) == 0 || len(mp(auth, "spec")) != 1 {
		add("TriggerAuthentication %s: only secretTargetRef references are allowed", str(auth, "metadata", "name"))
	}
}

func matches(sel, labels map[string]any) bool {
	if len(sel) == 0 {
		return false
	}
	for k, v := range sel {
		if labels[k] != v {
			return false
		}
	}
	return true
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// mp, str and list walk decoded YAML; a missing or mistyped step yields the zero value.
func mp(v any, path ...string) map[string]any {
	for _, k := range path {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	m, _ := v.(map[string]any)
	return m
}

func str(v any, path ...string) string {
	parent := mp(v, path[:len(path)-1]...)
	s, _ := parent[path[len(path)-1]].(string)
	return s
}

func list(v any, path ...string) []any {
	parent := mp(v, path[:len(path)-1]...)
	l, _ := parent[path[len(path)-1]].([]any)
	return l
}
