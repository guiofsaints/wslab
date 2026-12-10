package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeKubectl puts a kubectl on PATH that behaves like the real one for a
// port-forward: it listens (and says so) only for a loopback --address and a
// local:remote port pair, and otherwise reads the port spec as a named port
// and fails on stderr, as kubectl 1.36 does for 127.0.0.1:18080:8080.
func fakeKubectl(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fake of kubectl")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  *"port-forward --address 127.0.0.1 svc/rdv2-keycloak 18080:8080")
    echo "Forwarding from 127.0.0.1:18080 -> 8080"
    exec sleep 30 ;;
esac
echo "error: Service 'rdv2-keycloak' does not have a named port '127.0.0.1'" >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil { //nolint:gosec // test executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestForwardBindsLoopbackWithTheAddressFlag(t *testing.T) {
	got := forwardArgs("cfg", "rdv2-stg-315a7efd0bb1", "rdv2-keycloak", 18080, 8080)
	want := []string{"--kubeconfig", "cfg", "-n", "rdv2-stg-315a7efd0bb1", "port-forward", "--address", "127.0.0.1",
		"svc/rdv2-keycloak", "18080:8080"}
	if !slices.Equal(got, want) {
		t.Fatalf("port-forward arguments\n got %q\nwant %q", got, want)
	}

	fakeKubectl(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := forward(ctx, "cfg", "rdv2-stg-315a7efd0bb1", "rdv2-keycloak", 18080, 8080); err != nil {
		t.Fatalf("forward: %v", err)
	}
}

func TestForwardReportsWhyKubectlEnded(t *testing.T) {
	fakeKubectl(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Another service: the fake refuses it the way kubectl refuses a bad
	// port spec, and that message must reach the operator.
	err := forward(ctx, "cfg", "rdv2-stg-315a7efd0bb1", "rdv2-postgres", 15432, 5432)
	if err == nil || !strings.Contains(err.Error(), "port-forward to rdv2-postgres ended") ||
		!strings.Contains(err.Error(), "does not have a named port") {
		t.Fatalf("forward error = %v, want kubectl's own message", err)
	}
}
