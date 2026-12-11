package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/cloud"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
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
  *"port-forward --address 127.0.0.1 svc/wslab-keycloak 18080:8080")
    echo "Forwarding from 127.0.0.1:18080 -> 8080"
    exec sleep 30 ;;
esac
echo "error: Service 'wslab-keycloak' does not have a named port '127.0.0.1'" >&2
exit 1
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0o755); err != nil { //nolint:gosec // test executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestForwardBindsLoopbackWithTheAddressFlag(t *testing.T) {
	got := forwardArgs("cfg", "wslab-stg-315a7efd0bb1", "wslab-keycloak", 18080, 8080)
	want := []string{"--kubeconfig", "cfg", "-n", "wslab-stg-315a7efd0bb1", "port-forward", "--address", "127.0.0.1",
		"svc/wslab-keycloak", "18080:8080"}
	if !slices.Equal(got, want) {
		t.Fatalf("port-forward arguments\n got %q\nwant %q", got, want)
	}

	fakeKubectl(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := forward(ctx, "cfg", "wslab-stg-315a7efd0bb1", "wslab-keycloak", 18080, 8080); err != nil {
		t.Fatalf("forward: %v", err)
	}
}

func TestForwardReportsWhyKubectlEnded(t *testing.T) {
	fakeKubectl(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Another service: the fake refuses it the way kubectl refuses a bad
	// port spec, and that message must reach the operator.
	err := forward(ctx, "cfg", "wslab-stg-315a7efd0bb1", "wslab-postgres", 15432, 5432)
	if err == nil || !strings.Contains(err.Error(), "port-forward to wslab-postgres ended") ||
		!strings.Contains(err.Error(), "does not have a named port") {
		t.Fatalf("forward error = %v, want kubectl's own message", err)
	}
}

// memObjects is a write-once in-memory evidence store.
type memObjects map[string][]byte

func (m memObjects) Create(name string, data []byte) error {
	if _, ok := m[name]; ok {
		return cloud.ErrExists
	}
	m[name] = data
	return nil
}

func (m memObjects) Read(name string) ([]byte, error) {
	if b, ok := m[name]; ok {
		return b, nil
	}
	return nil, errors.New("HTTP 404")
}

// TestPromoteCheckNeedsThePassedStagingAcceptance: main's gate refuses a
// bound candidate until its staging acceptance passed this descriptor, and
// refuses it again once the owner revokes that acceptance.
func TestPromoteCheckNeedsThePassedStagingAcceptance(t *testing.T) {
	dir := t.TempDir()
	acc := memObjects{}
	rel := &cloud.Releases{Dir: filepath.Join(dir, "releases"), BuildDir: filepath.Join(dir, "builds"), RepositoryKey: "github:1485075807",
		Registry: "southamerica-east1-docker.pkg.dev/tmp-site/wslab/", PreviewRegistry: "southamerica-east1-docker.pkg.dev/tmp-site/wslab-preview/",
		Acceptance: acc}
	if _, err := rel.Bind("../../internal/platform/cloud/testdata/releases/main-0123456789ab.yaml"); err != nil {
		t.Fatal(err)
	}
	record := "../../config/environments/cloud/main.yaml"
	if err := promoteCheck(rel, "main-0123456789ab", record); err == nil || !strings.Contains(err.Error(), "no retained staging acceptance") {
		t.Fatalf("without an acceptance: %v", err)
	}
	if err := promoteCheck(rel, "main-ffffffffffff", record); err == nil {
		t.Fatal("an unbound release was promotable")
	}
	if _, err := rel.Accept("main-0123456789ab", "passed", "gs://evidence/stg-0123456789ab/journeys", 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := promoteCheck(rel, "main-0123456789ab", record); err != nil {
		t.Fatalf("with a passed acceptance: %v", err)
	}
	acc["acceptance/main-0123456789ab.revoked"] = []byte("revoked by the owner")
	if err := promoteCheck(rel, "main-0123456789ab", record); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("after revocation: %v", err)
	}
}

func TestReleaseRestoreFreesOnlyAReleasingRestoreSlot(t *testing.T) {
	now := time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)
	l := cloud.ReservationLedger{Schema: cloud.LedgerSchema, Reservations: []cloud.Reservation{
		{EnvID: "main", Kind: "main", Incarnation: 1, State: "active", Since: now},
		{EnvID: "stg-0123456789ab", Kind: "staging", Incarnation: 1, State: "releasing", Since: now},
		{EnvID: "rst-20261210-200000-abcdef", Kind: "restore", Incarnation: 1, State: "active", Since: now},
	}}
	if _, err := releaseRestore(l, "stg-0123456789ab", 1); err == nil {
		t.Error("a staging slot was released outside the engine")
	}
	if _, err := releaseRestore(l, "rst-20261210-200000-abcdef", 1); err == nil {
		t.Error("an active restore slot was released before it was marked releasing")
	}
	l.Reservations[2].State = "releasing"
	next, err := releaseRestore(l, "rst-20261210-200000-abcdef", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Reservations) != 2 || next.Released["rst-20261210-200000-abcdef"] != 1 {
		t.Errorf("restore slot not released: %+v", next)
	}
	if _, err := releaseRestore(next, "rst-20261210-200000-abcdef", 1); err == nil {
		t.Error("a released restore slot was released twice")
	}
}

func TestTestPolicy(t *testing.T) {
	for _, c := range []struct {
		typ        lifecycle.EventType
		ttl, grace time.Duration
		ok         bool
	}{
		{lifecycle.Open, 0, 0, true},
		{lifecycle.Push, 0, 0, true},
		{lifecycle.Open, 30 * time.Minute, 5 * time.Minute, true},
		{lifecycle.Reopen, 10 * time.Minute, time.Minute, true},
		{lifecycle.Candidate, 72 * time.Hour, 12 * time.Hour, true},
		{lifecycle.Push, 30 * time.Minute, 5 * time.Minute, false},  // only an event that creates
		{lifecycle.Close, 30 * time.Minute, 5 * time.Minute, false}, // never on teardown
		{lifecycle.Open, 30 * time.Minute, 0, false},                // both together
		{lifecycle.Open, 0, 5 * time.Minute, false},
		{lifecycle.Open, 9 * time.Minute, 5 * time.Minute, false},      // too short
		{lifecycle.Open, 169 * time.Hour, 5 * time.Minute, false},      // beyond the preview policy
		{lifecycle.Candidate, 30 * time.Minute, 13 * time.Hour, false}, // beyond the staging grace
		{lifecycle.Open, 30 * time.Minute, 30 * time.Second, false},    // grace too short
	} {
		err := testPolicy(c.typ, c.ttl, c.grace)
		if (err == nil) != c.ok {
			t.Errorf("%s ttl %s grace %s: %v (want ok %v)", c.typ, c.ttl, c.grace, err, c.ok)
		}
	}
}
