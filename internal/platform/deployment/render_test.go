package deployment

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var renderInputs = []string{"preview", "staging", "main"}

func inputsPath(kind string) string {
	return "../../../config/deployment/render-inputs/" + kind + ".yaml"
}

// rendered returns a plan and a fresh decoded copy of its rendered objects.
func rendered(t *testing.T, kind string) (*Plan, []Object, []byte) {
	t.Helper()
	p, err := LoadInputs(inputsPath(kind))
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	stack, err := RenderStack(p)
	if err != nil {
		t.Fatalf("%s: %v", kind, err)
	}
	data, err := Marshal(p, append(Render(p), stack...))
	if err != nil {
		t.Fatal(err)
	}
	objs, err := ParseManifests(data)
	if err != nil {
		t.Fatal(err)
	}
	return p, objs, data
}

func TestCommittedInputsRenderValidAndDeterministic(t *testing.T) {
	for _, kind := range renderInputs {
		p, objs, first := rendered(t, kind)
		if err := Check(p, objs); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
		_, _, second := rendered(t, kind)
		if !bytes.Equal(first, second) {
			t.Errorf("%s: render is not byte-identical across runs", kind)
		}
		if p.Deployable() || !slices.Contains(p.Pending, "cloud.gcpProject") || !slices.Contains(p.Pending, "images.status") {
			t.Errorf("%s: committed template must be non-deployable with pending cloud/image values, pending=%v", kind, p.Pending)
		}
		if !bytes.Contains(first, []byte("render.deployable: \"false\"")) {
			t.Errorf("%s: output must carry render.deployable false", kind)
		}
	}
}

// The vendored schemas must be exactly the bytes recorded in schemas/README.md.
func TestPinnedSchemas(t *testing.T) {
	want := map[string]string{
		"configmap-v1.json":                        "e0eaddebd677c08aa092b2da2264d86ac4fc34eed112b9fac2945b3f00c1e9b1",
		"deployment-apps-v1.json":                  "46dc7cc4bec2c9a62400491e2b8057635afbfa6838999c518f7bea5c621a989b",
		"job-batch-v1.json":                        "514d04ed5540a4d6354bff1ace0bd5155c98c58bcd33a030d1500427387fa97f",
		"namespace-v1.json":                        "324fae677b98d1a6d54340db0c334d053e8ffbafceb3f73326e41de2610d5843",
		"service-v1.json":                          "8bf019854daed511e7c174896a898173fa65d88ec5937c687a37303d4cc9351b",
		"scaledobject-keda-v1alpha1.json":          "87b41524f960902bc03b2966c7d2be0043b9e27c39efa5913bab9de192efd33f",
		"triggerauthentication-keda-v1alpha1.json": "dc233f5b5e96a3ac8634ef62ea9be1851837af40ebe39619d4a6f25192815d83",
	}
	readme, err := os.ReadFile("schemas/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for file, sum := range want {
		data, err := schemaFS.ReadFile("schemas/" + file)
		if err != nil {
			t.Fatal(err)
		}
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("%s: sha256 %x, pinned %s", file, got, sum)
		}
		if !bytes.Contains(readme, []byte(sum)) {
			t.Errorf("%s: sha256 not recorded in schemas/README.md", file)
		}
	}
}

func find(objs []Object, kind, name string) Object {
	for _, o := range objs {
		if str(o, "kind") == kind && str(o, "metadata", "name") == name {
			return o
		}
	}
	return nil
}

func podSpec(objs []Object, name string) map[string]any {
	return mp(find(objs, "Deployment", name), "spec", "template", "spec")
}

func firstContainer(objs []Object, name string) map[string]any {
	return list(podSpec(objs, name), "containers")[0].(map[string]any)
}

func clone(o Object) Object {
	data, _ := Marshal(&Plan{}, []Object{o})
	out, _ := ParseManifests(data)
	return out[0]
}

func TestMutationsFail(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]Object) []Object
		want   string
	}{
		{"worker maxSurge 1", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-worker"), "spec", "strategy", "rollingUpdate")["maxSurge"] = 1
			return o
		}, "worker requires RollingUpdate maxSurge 0 / maxUnavailable 1"},
		{"Recreate with rollingUpdate", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-api"), "spec", "strategy")["type"] = RecreateStrategy
			mp(find(o, "Deployment", "wslab-api"), "spec", "strategy")["rollingUpdate"] = map[string]any{"maxSurge": 1, "maxUnavailable": 0}
			return o
		}, "Recreate cannot set rollingUpdate"},
		{"maxSurge and maxUnavailable both zero", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-web"), "spec", "strategy", "rollingUpdate")["maxSurge"] = 0
			return o
		}, "cannot both be zero"},
		{"mutable tag image", func(o []Object) []Object {
			firstContainer(o, "wslab-api")["image"] = "pending.invalid/wslab/wslab-api:latest"
			return o
		}, "is not an immutable"},
		{"digest not matching input", func(o []Object) []Object {
			firstContainer(o, "wslab-api")["image"] = "pending.invalid/wslab/wslab-api@sha256:" + strings.Repeat("e5", 32)
			return o
		}, "does not match the render input"},
		{"namespace scope mismatch", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-api"), "metadata")["namespace"] = "wslab-other"
			return o
		}, "must live in namespace"},
		{"realm scope mismatch", func(o []Object) []Object {
			mp(find(o, "ConfigMap", envConfigMap), "data")["identity.realm"] = "wslab"
			return o
		}, "identity.realm must be"},
		{"task queue scope mismatch", func(o []Object) []Object {
			mp(find(o, "ConfigMap", envConfigMap), "data")["workflow.taskQueue"] = "wslab-followups-v1"
			return o
		}, "workflow.taskQueue must be"},
		{"dispatcher with replicas", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-dispatcher"), "spec")["replicas"] = 1
			return o
		}, "replicas must be omitted"},
		{"dispatcher competing owner", func(o []Object) []Object {
			so := clone(find(o, "ScaledObject", "wslab-dispatcher"))
			mp(so, "metadata")["name"] = "wslab-dispatcher-2"
			return append(o, so)
		}, "exactly one scaling owner"},
		{"dispatcher max 2", func(o []Object) []Object {
			mp(find(o, "ScaledObject", "wslab-dispatcher"), "spec")["maxReplicaCount"] = 2
			return o
		}, "maxReplicaCount must be 1"},
		{"other environment label", func(o []Object) []Object {
			mp(find(o, "Service", "wslab-api"), "metadata", "labels")["dev.wslab.environment.id"] = "other"
			return o
		}, "label dev.wslab.environment.id must be"},
		{"literal secret in env", func(o []Object) []Object {
			c := firstContainer(o, "wslab-api")
			c["env"] = append(list(c, "env"), map[string]any{"name": "WSLAB_DB_PASSWORD", "value": "hunter2"})
			return o
		}, "literal secret value"},
		{"LoadBalancer service", func(o []Object) []Object {
			mp(find(o, "Service", "wslab-entry"), "spec")["type"] = "LoadBalancer"
			return o
		}, "exposure is private"},
		{"NodePort service", func(o []Object) []Object {
			mp(find(o, "Service", "wslab-api"), "spec")["type"] = "NodePort"
			return o
		}, "exposure is private"},
		{"missing resources", func(o []Object) []Object {
			delete(list(podSpec(o, "wslab-web"), "containers")[1].(map[string]any), "resources")
			return o
		}, "resources.limits.memory is required"},
		{"missing probe", func(o []Object) []Object {
			delete(firstContainer(o, "wslab-worker"), "readinessProbe")
			return o
		}, "readinessProbe is required"},
		{"migration Job missing", func(o []Object) []Object {
			return slices.DeleteFunc(o, func(x Object) bool { return str(x, "kind") == "Job" })
		}, "exactly one migration Job is required, found 0"},
		{"migration Job duplicated", func(o []Object) []Object {
			j := clone(find(o, "Job", migrationJob))
			mp(j, "metadata")["name"] = "wslab-migrate-2"
			return append(o, j)
		}, "exactly one migration Job is required, found 2"},
		{"migration after rollout", func(o []Object) []Object {
			mp(find(o, "Job", migrationJob), "metadata", "annotations")[syncWave] = "1"
			return o
		}, "sync-wave -1"},
		{"selector does not match template", func(o []Object) []Object {
			mp(find(o, "Deployment", "wslab-api"), "spec", "selector", "matchLabels")["app.kubernetes.io/name"] = "wslab-web"
			return o
		}, "does not match the pod template labels"},
		{"disallowed kind", func(o []Object) []Object {
			return append(o, Object{"apiVersion": "networking.k8s.io/v1", "kind": "Ingress", "metadata": map[string]any{"name": "x"}})
		}, "apiVersion/kind is not allowed"},
		{"duplicate object", func(o []Object) []Object {
			return append(o, clone(find(o, "Service", "wslab-api")))
		}, "duplicate object"},
		{"schema: unknown field", func(o []Object) []Object {
			firstContainer(o, "wslab-api")["imagePullPolicyy"] = "Always"
			return o
		}, "schema:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, objs, _ := rendered(t, "main")
			err := Check(p, tc.mutate(objs))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
			t.Logf("rejected: %v", err)
		})
	}
}

func writeInputs(t *testing.T, mutate func(string) string) string {
	t.Helper()
	data, err := os.ReadFile(inputsPath("main"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	abs, _ := filepath.Abs("../../../config")
	rel, _ := filepath.Rel(dir, abs)
	s := strings.NewReplacer("../../environments/", rel+"/environments/", "../proposed/", rel+"/deployment/proposed/").Replace(string(data))
	path := filepath.Join(dir, "inputs.yaml")
	if err := os.WriteFile(path, []byte(mutate(s)), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInputs(t *testing.T) {
	resolved := func(s string) string {
		return strings.NewReplacer("releaseId: pending", "releaseId: rel-0001", "status: fixture", "status: published",
			"gcpProject: pending", "gcpProject: wslab-study1", "region: pending", "region: southamerica-east1",
			"registry: pending", "registry: southamerica-east1-docker.pkg.dev/wslab-study1/wslab",
			"postgresHost: pending", "postgresHost: postgres.wslab-main.svc", "scalerPrincipal: pending", "scalerPrincipal: wslab_outbox_scaler").Replace(s)
	}
	p, err := LoadInputs(writeInputs(t, resolved))
	if err != nil {
		t.Fatal(err)
	}
	// The example record is a template, so even fully resolved inputs stay non-deployable.
	if !slices.Equal(p.Pending, []string{"environmentRecord.status"}) {
		t.Errorf("pending = %v", p.Pending)
	}
	if p.Images["api"] != "southamerica-east1-docker.pkg.dev/wslab-study1/wslab/wslab-api@sha256:"+strings.Repeat("a1", 32) {
		t.Errorf("api image = %s", p.Images["api"])
	}
	for name, mutate := range map[string]func(string) string{
		"unknown field":     func(s string) string { return s + "extra: true\n" },
		"kind mismatch":     func(s string) string { return strings.Replace(s, "kind: main", "kind: staging", 1) },
		"id mismatch":       func(s string) string { return strings.Replace(s, "id: main", "id: other", 1) },
		"bad digest":        func(s string) string { return strings.Replace(s, "api: sha256:a1", "api: sha256:zz", 1) },
		"tag instead":       func(s string) string { return strings.Replace(s, "api: sha256:", "api: latest-", 1) },
		"registry mismatch": func(s string) string { return strings.Replace(resolved(s), "/wslab-study1/", "/someone-else/", 1) },
	} {
		if _, err := LoadInputs(writeInputs(t, mutate)); err == nil {
			t.Errorf("%s: expected rejection", name)
		} else {
			t.Logf("%s rejected: %v", name, err)
		}
	}
}

// The KEDA scaler principal reads two columns of the outbox and nothing
// else, and the rendered backlog query needs no more than those two columns
// (WSLAB-P07-A22): pending plus inflight rows of the environment.
func TestScalerPrincipalIsReadOnlyBacklogScope(t *testing.T) {
	raw, err := os.ReadFile("../../../database/provisioning/keda-scaler.sql")
	if err != nil {
		t.Fatal(err)
	}
	var grants []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "GRANT") || strings.HasPrefix(line, "ALTER DEFAULT") {
			grants = append(grants, line)
		}
	}
	want := []string{
		"GRANT CONNECT ON DATABASE wslab_app TO wslab_keda_scaler;",
		"GRANT USAGE ON SCHEMA integration TO wslab_keda_scaler;",
		"GRANT SELECT (environment_id, status) ON integration.outbox TO wslab_keda_scaler;",
	}
	if !slices.Equal(grants, want) {
		t.Errorf("scaler grants are %q, want exactly %q", grants, want)
	}
	for _, attr := range []string{"NOSUPERUSER", "NOCREATEDB", "NOCREATEROLE", "NOINHERIT", "NOREPLICATION", "NOBYPASSRLS", "default_transaction_read_only = on"} {
		if !strings.Contains(string(raw), attr) {
			t.Errorf("scaler role lacks %s", attr)
		}
	}
	q := outboxQuery("main")
	if q != "SELECT count(*) FROM integration.outbox WHERE environment_id = 'main' AND status IN ('pending', 'inflight')" {
		t.Errorf("backlog query changed: %s; re-check the scaler's column grant", q)
	}
	for _, p := range []string{"cloud/main", "cloud/staging", "cloud/preview"} {
		in, err := LoadInputs(inputsPath(p))
		if err != nil {
			t.Fatal(err)
		}
		if in.Inputs.Cloud.ScalerPrincipal != "wslab_keda_scaler" {
			t.Errorf("%s: scaler principal %q is not the provisioned read-only role", p, in.Inputs.Cloud.ScalerPrincipal)
		}
	}
}

// The cloud inputs are deployable: published candidate digests, every
// cloud value resolved, a materialized gke record and nothing pending.
func TestCloudInputsAreDeployable(t *testing.T) {
	for _, kind := range renderInputs {
		p, objs, first := rendered(t, "cloud/"+kind)
		if err := Check(p, objs); err != nil {
			t.Errorf("cloud %s: %v", kind, err)
		}
		if !p.Deployable() || len(p.Pending) != 0 || p.Inputs.Images.Status != ImagesPublished {
			t.Errorf("cloud %s: not deployable, pending=%v", kind, p.Pending)
		}
		for comp, ref := range p.Images {
			if !strings.HasPrefix(ref, "southamerica-east1-docker.pkg.dev/tmp-site/wslab/wslab-"+comp+"@sha256:") {
				t.Errorf("cloud %s: image %s is %s", kind, comp, ref)
			}
		}
		if !bytes.Contains(first, []byte("render.deployable: \"true\"")) {
			t.Errorf("cloud %s: output must carry render.deployable true", kind)
		}
		_, _, second := rendered(t, "cloud/"+kind)
		if !bytes.Equal(first, second) {
			t.Errorf("cloud %s: render is not byte-identical across runs", kind)
		}
	}
}

// TestRenderIgnoresCheckoutLineEndings pins the bytes of a render against the
// line endings of the checkout: on 2026-12-09 a Git for Windows checkout
// (CRLF) rendered other digests than Linux for the same commit, because the
// record is embedded verbatim.
func TestRenderIgnoresCheckoutLineEndings(t *testing.T) {
	_, _, want := rendered(t, "cloud/main")
	src, err := os.ReadFile(inputsPath("cloud/main"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	inputs := string(src)
	for _, f := range []struct{ field, from, to string }{
		{"environmentRecord", "../../../environments/cloud/main.yaml", "record.yaml"},
		{"policy", "../../proposed/main.yaml", "policy.yaml"},
	} {
		inputs = strings.Replace(inputs, f.field+": "+f.from, f.field+": "+f.to, 1)
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(inputsPath("cloud/main")), f.from))
		if err != nil {
			t.Fatal(err)
		}
		crlf := bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))
		if err := os.WriteFile(filepath.Join(dir, f.to), crlf, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "inputs.yaml"), []byte(strings.ReplaceAll(inputs, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadInputs(filepath.Join(dir, "inputs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	stack, err := RenderStack(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Marshal(p, append(Render(p), stack...))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("a CRLF checkout renders different bytes than an LF checkout")
	}
}

// The runtimes read the environment record once at start, so their pod
// templates carry its digest: a record change (main's model mode, for one)
// rolls them out from Git instead of waiting for a restart.
func TestRecordChangeRollsTheRuntimes(t *testing.T) {
	p, err := LoadInputs(inputsPath("cloud/main"))
	if err != nil {
		t.Fatal(err)
	}
	digests := func(p *Plan) map[string]string {
		out := map[string]string{}
		for _, o := range Render(p) {
			if o["kind"] != "Deployment" {
				continue
			}
			meta := o["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)
			a, _ := meta["annotations"].(map[string]any)
			v, _ := a[recordDigest].(string)
			out[o["metadata"].(map[string]any)["name"].(string)] = v
		}
		return out
	}
	sum := sha256.Sum256(p.RecordRaw)
	before := digests(p)
	for _, d := range []string{"wslab-api", "wslab-worker", "wslab-dispatcher"} {
		if before[d] != hex.EncodeToString(sum[:]) {
			t.Errorf("%s pod template digest = %q, want the record's sha256", d, before[d])
		}
	}
	if before["wslab-web"] != "" {
		t.Errorf("wslab-web does not mount the record but carries its digest %q", before["wslab-web"])
	}
	changed := *p
	changed.RecordRaw = bytes.Replace(p.RecordRaw, []byte("  mode: mock"), []byte("  mode: vertex"), 1)
	if bytes.Equal(changed.RecordRaw, p.RecordRaw) {
		t.Fatal("main's record has no model mode line to change")
	}
	after := digests(&changed)
	for _, d := range []string{"wslab-api", "wslab-worker", "wslab-dispatcher"} {
		if after[d] == before[d] {
			t.Errorf("%s pod template unchanged after a record change", d)
		}
	}
}
