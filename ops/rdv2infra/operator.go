package main

// Operator-device side of application materialization (RDV2-WS-P08): the
// seed of an environment's identity fixtures and the read-only database
// queries of drain and export. Both reach the cluster only through kubectl
// with a temporary kubeconfig holding the operator's short-lived token
// (0600, removed after each call), never through a public route; secret
// values are read from Secret Manager into a private temporary directory
// and never printed.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/guiofsaints/rdv2-lab/internal/platform/cloud"
	"github.com/guiofsaints/rdv2-lab/internal/platform/lifecycle"
)

type operator struct {
	server, caFile, private string
	token                   func() (string, error)
	secrets                 *cloud.SecretManager
}

// kubeconfig writes a temporary kubeconfig for one call.
func (o operator) kubeconfig() (string, func(), error) {
	tok, err := o.token()
	if err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(o.private, "kube-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	ca := ""
	if o.caFile != "" {
		ca = "    certificate-authority: " + o.caFile + "\n"
	}
	cfg := fmt.Sprintf("apiVersion: v1\nkind: Config\nclusters:\n- name: study\n  cluster:\n    server: %s\n%scontexts:\n- name: study\n  context: {cluster: study, user: operator}\ncurrent-context: study\nusers:\n- name: operator\n  user:\n    token: %s\n", o.server, ca, tok)
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// query runs one SQL statement as the superuser in the environment's
// PostgreSQL pod (local socket) and returns its unaligned output.
func (o operator) query(st *lifecycle.State, sql string) (string, error) {
	cfg, cleanup, err := o.kubeconfig()
	if err != nil {
		return "", err
	}
	defer cleanup()
	cmd := exec.Command("kubectl", "--kubeconfig", cfg, "-n", "rdv2-"+st.ID, "exec", "statefulset/rdv2-postgres", "-c", "postgres", "--", //nolint:gosec // fixed SQL from the engine
		"psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1", "-X", "-At", "-d", "rdv2_app", "-c", sql)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("query in rdv2-%s: %w: %s", st.ID, err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// forwardArgs is the kubectl command line of a port-forward bound to the
// loopback address only. kubectl takes the address as --address; a port
// spec of the form address:local:remote is read as a named port.
func forwardArgs(cfg, ns, svc string, local, remote int) []string {
	return []string{"--kubeconfig", cfg, "-n", ns, "port-forward", "--address", "127.0.0.1", "svc/" + svc,
		fmt.Sprintf("%d:%d", local, remote)}
}

// forward starts a loopback port-forward and waits until it listens. When
// kubectl ends before that, its own error is part of the returned one.
func forward(ctx context.Context, cfg, ns, svc string, local, remote int) error {
	cmd := exec.CommandContext(ctx, "kubectl", forwardArgs(cfg, ns, svc, local, remote)...) //nolint:gosec // fixed service names
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	ready := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "Forwarding from") {
				ready <- true
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			// Stdout reached EOF: kubectl is exiting, and Wait collects
			// the rest of its stderr.
			_ = cmd.Wait()
			return fmt.Errorf("port-forward to %s ended: %s", svc, strings.TrimSpace(errb.String()))
		}
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("port-forward to %s did not start", svc)
	}
}

// fixtureUsers are the synthetic users of the seed (ops/rdv2seed).
var fixtureUsers = []string{"tenant-a-operator", "tenant-a-viewer", "tenant-b-operator", "multi-tenant-operator", "foreign-operator"}

// seed provisions the environment's identity fixtures with the same
// idempotent seed as the local stack (RDV2_SEED_BIN, built for this
// platform by ops/gcp/lib.sh).
func (o operator) seed(st *lifecycle.State, record string) error {
	bin := os.Getenv("RDV2_SEED_BIN")
	if bin == "" {
		return errors.New("RDV2_SEED_BIN is not set (ops/gcp/lib.sh builds the seed tool)")
	}
	fixtures := filepath.Join(o.private, "environments", st.ID, "identity-fixtures")
	if err := os.MkdirAll(fixtures, 0o700); err != nil {
		return err
	}
	for _, u := range fixtureUsers {
		p := filepath.Join(fixtures, u)
		if fi, err := os.Stat(p); err == nil && fi.Size() > 0 {
			continue
		}
		v, err := randomHex(16)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(v+"\n"), 0o600); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp(o.private, "seed-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	for _, s := range []string{"keycloak-bootstrap-secret", "migrator-password"} {
		v, err := o.secrets.AccessLatest("rdv2-" + st.ID + "-" + s)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, s), v, 0o600); err != nil {
			return err
		}
	}
	cfg, cleanup, err := o.kubeconfig()
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ns := "rdv2-" + st.ID
	if err := forward(ctx, cfg, ns, "rdv2-keycloak", 18080, 8080); err != nil {
		return err
	}
	if err := forward(ctx, cfg, ns, "rdv2-postgres", 15432, 5432); err != nil {
		return err
	}
	cmd := exec.Command(bin) //nolint:gosec // operator-built seed tool
	cmd.Env = append(os.Environ(),
		"RDV2_ENVIRONMENT_FILE="+record,
		"RDV2_KEYCLOAK_ADMIN_URL=http://127.0.0.1:18080/auth",
		"RDV2_KEYCLOAK_BOOTSTRAP_CLIENT_ID=rdv2-bootstrap",
		"RDV2_KEYCLOAK_BOOTSTRAP_SECRET_FILE="+filepath.Join(tmp, "keycloak-bootstrap-secret"),
		"RDV2_FIXTURE_PASSWORD_DIR="+fixtures,
		"RDV2_TEST_DB_HOST=127.0.0.1", "RDV2_TEST_DB_PORT=15432",
		"RDV2_TEST_MIGRATOR_USER=rdv2_migrator", "RDV2_TEST_MIGRATOR_PASSWORD_FILE="+filepath.Join(tmp, "migrator-password"))
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("seed %s: %w", st.ID, err)
	}
	return nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
