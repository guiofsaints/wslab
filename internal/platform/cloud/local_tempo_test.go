package cloud

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The local stack runs the LGTM bundle as the host user, who cannot create
// Tempo's /var/tempo defaults: Tempo then exits and the bundle never becomes
// ready, so `make up` fails on a clean clone. The local Tempo configuration
// is mounted over the bundle's and keeps every working path under /data.
func TestLocalTempoWritesUnderData(t *testing.T) {
	root := repoRoot(t)
	compose, err := os.ReadFile(filepath.Join(root, "platform", "local", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compose), "./platform/local/observability/tempo-config.yaml:/otel-lgtm/tempo-config.yaml:ro") {
		t.Error("compose.yaml does not mount platform/local/observability/tempo-config.yaml over the bundle's Tempo configuration")
	}
	raw, err := os.ReadFile(filepath.Join(root, "platform", "local", "observability", "tempo-config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg obj
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, path := range [][]string{
		{"storage", "trace", "wal", "path"},
		{"storage", "trace", "local", "path"},
		{"metrics_generator", "storage", "path"},
		{"live_store", "shutdown_marker_dir"},
		{"live_store", "wal", "path"},
		{"backend_scheduler", "local_work_path"},
	} {
		v, _ := get(cfg, path...).(string)
		if !strings.HasPrefix(v, "/data/tempo/") {
			t.Errorf("tempo-config.yaml %s = %q, want a path under /data/tempo/", strings.Join(path, "."), v)
		}
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "/var/tempo") {
			t.Errorf("tempo-config.yaml sets %q, which the host user cannot create", strings.TrimSpace(line))
		}
	}
}
