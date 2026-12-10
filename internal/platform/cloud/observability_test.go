package cloud

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The study's LGTM bundle runs the local stack's processing, retention and
// dashboards (RDV2-WS-P08 T08.5): copies of the local files, the local
// collector's redaction and metric identity processors on every pipeline
// that carries them, no local-only route, and a pod template that restarts
// when the configuration changes (the files are mounted with subPath).
func TestCloudObservabilityIsTheLocalStack(t *testing.T) {
	root := repoRoot(t)
	local := filepath.Join(root, "platform", "local", "observability")
	docs := loadDocs(t, filepath.Join(root, "platform", "gcp-study", "components", "observability", "config.yaml"))
	maps := map[string]map[string]string{}
	for _, o := range docs {
		data := map[string]string{}
		for k, v := range o["data"].(obj) {
			data[k] = v.(string)
		}
		maps[get(o, "metadata", "name").(string)] = data
	}
	cfg, dash := maps["lgtm-config"], maps["lgtm-dashboards"]
	if cfg == nil || dash == nil {
		t.Fatalf("config.yaml must hold ConfigMaps lgtm-config and lgtm-dashboards, has %v", reflect.ValueOf(maps).MapKeys())
	}
	same := func(got, path string) {
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s drifted from %s", filepath.Base(path), path)
		}
	}
	for _, f := range []string{"prometheus.yaml", "loki-config.yaml", "dashboards.yaml"} {
		same(cfg[f], filepath.Join(local, f))
	}
	files, _ := filepath.Glob(filepath.Join(local, "dashboards", "*.json"))
	if len(files) == 0 || len(files) != len(dash) {
		t.Fatalf("lgtm-dashboards holds %d dashboards, the local stack %d", len(dash), len(files))
	}
	for _, f := range files {
		same(dash[filepath.Base(f)], f)
	}

	// The collector: the local processors, unchanged, on the same pipelines.
	type pipeline struct {
		Receivers  []string `yaml:"receivers"`
		Processors []string `yaml:"processors"`
		Exporters  []string `yaml:"exporters"`
	}
	type collector struct {
		Receivers  map[string]any `yaml:"receivers"`
		Processors map[string]any `yaml:"processors"`
		Exporters  map[string]any `yaml:"exporters"`
		Service    struct {
			Pipelines map[string]pipeline `yaml:"pipelines"`
		} `yaml:"service"`
	}
	var cloudCol, localCol collector
	if err := yaml.Unmarshal([]byte(cfg["otelcol-config.yaml"]), &cloudCol); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(readFile(t, "platform/local/observability/otelcol-config.yaml")), &localCol); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"memory_limiter", "attributes/redact", "resource/metrics", "batch"} {
		if !reflect.DeepEqual(cloudCol.Processors[p], localCol.Processors[p]) || cloudCol.Processors[p] == nil {
			t.Errorf("collector processor %s differs from the local collector's", p)
		}
	}
	if len(cloudCol.Service.Pipelines) != 3 {
		t.Errorf("collector pipelines = %v, want traces, metrics and logs", cloudCol.Service.Pipelines)
	}
	for name, p := range cloudCol.Service.Pipelines {
		want := []string{"memory_limiter", "attributes/redact", "batch"}
		if name == "metrics" {
			want = []string{"memory_limiter", "resource/metrics", "batch"}
		}
		if !reflect.DeepEqual(p.Processors, want) {
			t.Errorf("pipeline %s processors = %v, want %v", name, p.Processors, want)
		}
		for _, e := range p.Exporters {
			if localCol.Exporters[e] == nil || !reflect.DeepEqual(cloudCol.Exporters[e], localCol.Exporters[e]) {
				t.Errorf("pipeline %s exports to %s, not one of the local backends", name, e)
			}
		}
	}
	for _, r := range []string{"fluentforward"} {
		if cloudCol.Receivers[r] != nil {
			t.Errorf("collector receiver %s is local-only", r)
		}
	}

	// The Deployment mounts every file and carries the configuration digest.
	var dep obj
	for _, o := range loadDocs(t, filepath.Join(root, "platform", "gcp-study", "components", "observability", "lgtm.yaml")) {
		if o["kind"] == "Deployment" && get(o, "metadata", "name") == "lgtm" {
			dep = o
		}
	}
	if dep == nil {
		t.Fatal("no lgtm Deployment")
	}
	h := sha256.New()
	for _, m := range []map[string]string{cfg, dash} {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			h.Write([]byte(k + "\x00" + m[k] + "\x00"))
		}
	}
	if got, want := get(dep, "spec", "template", "metadata", "annotations", "dev.rdv2.observability/config-sha256"), hex.EncodeToString(h.Sum(nil)); got != want {
		t.Errorf("lgtm pod template config-sha256 = %v, want %s", got, want)
	}
	mounts := map[string]string{}
	c := get(dep, "spec", "template", "spec", "containers").([]any)[0]
	for _, m := range get(c, "volumeMounts").([]any) {
		sub, _ := get(m, "subPath").(string)
		mounts[get(m, "mountPath").(string)] = get(m, "name").(string) + "/" + sub
	}
	for path, src := range map[string]string{
		"/otel-lgtm/otelcol-config.yaml": "config/otelcol-config.yaml", "/otel-lgtm/prometheus.yaml": "config/prometheus.yaml",
		"/otel-lgtm/loki-config.yaml": "config/loki-config.yaml",
		"/otel-lgtm/grafana/conf/provisioning/dashboards/grafana-dashboards.yaml": "config/dashboards.yaml",
		"/otel-lgtm/rdv2-dashboards": "dashboards/",
	} {
		if mounts[path] != src {
			t.Errorf("lgtm mounts %q from %q, want %q", path, mounts[path], src)
		}
	}
}
