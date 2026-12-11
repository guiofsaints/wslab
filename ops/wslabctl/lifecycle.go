package main

// Lifecycle commands (WSLAB-P06): the trusted local event adapter over the
// file ledger of internal/platform/lifecycle, with Docker/Compose effects.
// Every effect goes through the command layer (ops/wslab.sh) or the docker
// CLI; nothing here prunes, deletes images or touches resources the ledger
// does not record with the same identity.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guiofsaints/wslab/internal/platform/environment"
	"github.com/guiofsaints/wslab/internal/platform/lifecycle"
)

// RepositoryKey is the immutable identity of the real repository. The
// reserved key github:0 is accepted only inside an isolated fixture scope
// (WSLAB_SCOPE set and WSLAB_FIXTURE=1), and the real key never there.
const (
	realRepositoryKey    = "github:1485075807"
	realRepository       = "github.com/guiofsaints/wslab"
	fixtureRepositoryKey = lifecycle.FixtureRepositoryKey
)

var scopePattern = regexp.MustCompile(`^[a-z0-9]{2,16}$`)

func ledgerDir() string {
	if d := os.Getenv("WSLAB_LIFECYCLE_DIR"); d != "" {
		return d
	}
	return filepath.Join("artifacts", "private", "lifecycle")
}

// repositoryIdentity is the repository key this checkout serves: the real
// key, or github:0 only inside an isolated fixture scope.
func repositoryIdentity() (key, repo, scope string, err error) {
	scope = os.Getenv("WSLAB_SCOPE")
	key, repo = realRepositoryKey, realRepository
	switch {
	case scope == "":
	case !scopePattern.MatchString(scope):
		return "", "", "", errors.New("WSLAB_SCOPE must be 2-16 lowercase letters/digits")
	case os.Getenv("WSLAB_FIXTURE") == "1":
		key, repo = fixtureRepositoryKey, "fixture.invalid/wslab-lifecycle-fixture"
	}
	return key, repo, scope, nil
}

func newEngine() (*lifecycle.Engine, error) {
	key, repo, scope, err := repositoryIdentity()
	if err != nil {
		return nil, err
	}
	l, err := lifecycle.OpenLedger(ledgerDir())
	if err != nil {
		return nil, err
	}
	cv, sv, err := compatibility()
	if err != nil {
		return nil, err
	}
	return &lifecycle.Engine{
		Ledger: l, Effects: &dockerEffects{scope: scope, ledger: l}, Now: time.Now, Out: os.Stderr,
		RepositoryKey: key, Repository: repo, Scope: scope,
		BuildDir: filepath.Join("artifacts", "private", "build", "releases"), ContractVersion: cv, SchemaVersion: sv,
		CandidateDir: candidateRoot(),
		Wait:         10 * time.Minute,
	}, nil
}

// compatibility reads the HTTP contract version and the newest migration.
func compatibility() (contract, schema string, err error) {
	b, err := os.ReadFile("contracts/http/openapi.yaml")
	if err != nil {
		return "", "", err
	}
	m := regexp.MustCompile(`(?m)^  version: ([0-9]+\.[0-9]+\.[0-9]+)$`).FindSubmatch(b)
	if m == nil {
		return "", "", errors.New("contract version not found")
	}
	names, err := filepath.Glob("database/migrations/[0-9][0-9][0-9][0-9][0-9]_*.sql")
	if err != nil || len(names) == 0 {
		return "", "", errors.New("no migrations found")
	}
	sort.Strings(names)
	n, err := strconv.Atoi(filepath.Base(names[len(names)-1])[:5])
	if err != nil {
		return "", "", err
	}
	return string(m[1]), strconv.Itoa(n), nil
}

func lifecycleCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("lifecycle needs a subcommand: apply|resume|expire|teardown|teardown-plan|status|resolve|ports|admit|dispose-fixture")
	}
	sub, args := args[0], args[1:]
	fs := flag.NewFlagSet("lifecycle "+sub, flag.ExitOnError)
	eventFile := fs.String("event", "", "trusted lifecycle event (JSON)")
	id := fs.String("id", "", "environment id")
	ttl := fs.Duration("ttl", 0, "explicit TTL override (tests); recorded in the state")
	grace := fs.Duration("grace", 0, "explicit grace override (tests); recorded in the state")
	loop := fs.Bool("loop", false, "keep running the expiry check")
	interval := fs.Duration("interval", 10*time.Second, "expiry check interval")
	reason := fs.String("reason", "operator teardown", "teardown reason")
	lookup := fs.Bool("lookup", false, "ports: only read an existing allocation")
	release := fs.Bool("release", false, "ports: release the allocation")
	project := fs.String("project", "", "admit: compose project asking for admission")
	_ = fs.Parse(args)

	if sub == "ports" {
		return portsCmd(*id, *lookup, *release)
	}
	if sub == "maintenance" {
		return maintenanceCmd(fs.Args(), *id)
	}
	if sub == "admit" {
		return admit(*project)
	}
	en, err := newEngine()
	if err != nil {
		return err
	}
	en.TTL, en.Grace = *ttl, *grace
	switch sub {
	case "apply":
		data, err := os.ReadFile(*eventFile) //nolint:gosec // operator-selected event
		if err != nil {
			return err
		}
		e, err := lifecycle.ParseEvent(data)
		if err != nil {
			return fmt.Errorf("%w: %v", lifecycle.ErrRejected, err)
		}
		d, err := en.Apply(e)
		fmt.Printf("decision: %s (%s)\n", d.Action, d.Reason)
		return err
	case "resume":
		return en.Resume(*id)
	case "expire":
		for {
			if err := en.ExpireOnce(); err != nil && !*loop {
				return err
			} else if err != nil {
				fmt.Fprintln(os.Stderr, "expiry:", err)
			}
			if !*loop {
				return nil
			}
			time.Sleep(*interval)
		}
	case "teardown":
		return en.Teardown(*id, *reason)
	case "teardown-plan":
		return teardownPlan(en, *id)
	case "dispose-fixture":
		return en.DisposeFixture(*id)
	case "status":
		return statusCmd(en, *id)
	case "resolve":
		return resolve(en, *id)
	}
	return fmt.Errorf("unknown lifecycle subcommand %q", sub)
}

// resolve prints the realization the command layer must use for id: the
// one named by WSLAB_REALIZATION (only while its operation runs) or the
// active one. It never creates anything.
func resolve(en *lifecycle.Engine, id string) error {
	st, err := en.Ledger.Load(id)
	if err != nil {
		return err
	}
	if st == nil {
		return fmt.Errorf("%s is neither a config/environments record nor owned by this ledger", id)
	}
	name := st.Realization
	if r := os.Getenv("WSLAB_REALIZATION"); r != "" {
		if st.Operation == nil || st.Operation.Realization != r {
			return fmt.Errorf("WSLAB_REALIZATION %s is not the realization of a running operation", r)
		}
		name = r
	}
	if name == "" {
		return fmt.Errorf("%s has no active realization (phase %s)", id, st.Phase)
	}
	dir := en.RealizationDir(id, name)
	r, err := lifecycle.ReadRealization(dir)
	if err != nil {
		return err
	}
	fmt.Printf("LC_RECORD=%s\nLC_BINDING=%s\nLC_PROJECT=%s\nLC_TOKEN=%s\nLC_WORKSPACE=%s\nLC_INCARNATION=%d\nLC_PHASE=%s\nLC_REALIZATION=%s\nLC_KIND=%s\n",
		filepath.Join(dir, "environment.yaml"), filepath.Join(dir, "binding.env"), r.ComposeProject, r.OwnerToken, r.Workspace,
		r.Incarnation, st.Phase, name, r.Kind)
	return nil
}

func statusCmd(en *lifecycle.Engine, id string) error {
	states, err := en.Ledger.List()
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, st := range states {
		if id != "" && st.ID != id {
			continue
		}
		m := map[string]any{"id": st.ID, "kind": st.Kind, "phase": st.Phase, "incarnation": st.Incarnation, "generation": st.Generation,
			"realization": st.Realization, "release": st.Release, "revision": st.Revision, "ref": st.Ref, "expiresAt": st.ExpiresAt,
			"resources": len(st.Resources), "residual": st.Residual, "tombstones": len(st.Tombstones), "workspace": st.Workspace}
		if st.Operation != nil {
			m["operation"] = st.Operation
		}
		out = append(out, m)
	}
	b, _ := json.MarshalIndent(map[string]any{"workspace": en.Ledger.Workspace, "scope": en.Scope, "environments": out}, "", "  ")
	fmt.Println(string(b))
	return nil
}

// teardownPlan is read-only: exact incarnation, resources with ownership
// verdicts, and the retention destination.
func teardownPlan(en *lifecycle.Engine, id string) error {
	st, err := en.Ledger.Load(id)
	if err != nil {
		return err
	}
	if st == nil {
		return fmt.Errorf("%w: %s is not owned by this ledger; a plan is never made for unowned resources", lifecycle.ErrRejected, id)
	}
	if st.Kind != environment.KindPreview && st.Kind != environment.KindStaging {
		return fmt.Errorf("%w: %s is %s and protected", lifecycle.ErrRejected, id, st.Kind)
	}
	present, err := en.Effects.Inventory(st)
	if err != nil {
		return err
	}
	owned, unknown := lifecycle.Owned(st.Resources, present)
	plan := map[string]any{
		"environment": st.ID, "kind": st.Kind, "incarnation": st.Incarnation, "generation": st.Generation, "phase": st.Phase,
		"workspace": st.Workspace, "composeProject": st.ComposeProject, "realization": st.Realization,
		"delete": owned, "leaveInPlace": unknown, "retainTo": filepath.Join(en.Ledger.Dir, "retained", st.ID, fmt.Sprintf("i%d", st.Incarnation)),
		"preserved": []string{"shared CA material (artifacts/private/ca, tls)", "source checkout", "lifecycle ledger and realizations",
			"retained evidence", "images and build bindings (artifacts/private/build)", "candidate and rollback artifacts"},
	}
	b, _ := json.MarshalIndent(plan, "", "  ")
	fmt.Println(string(b))
	return nil
}

// ---------------------------------------------------------------- ports

func portsCmd(id string, lookup, release bool) error {
	if !regexp.MustCompile(`^[a-z][a-z0-9-]{1,61}[a-z0-9]$`).MatchString(id) {
		return errors.New("ports needs a valid -id")
	}
	l, err := lifecycle.OpenLedger(ledgerDir())
	if err != nil {
		return err
	}
	unlock, err := l.Lock("alloc.lock", time.Minute)
	if err != nil {
		return err
	}
	defer unlock()
	a, err := l.LoadAlloc()
	if err != nil {
		return err
	}
	if release {
		delete(a.Ports, id)
		return l.SaveAlloc(a)
	}
	p, ok := a.Ports[id]
	if !ok {
		if lookup {
			return fmt.Errorf("%s has no port allocation (start it with make up or env-reconcile)", id)
		}
		if p, err = a.Allocate(id, time.Now().UTC(), portFree); err != nil {
			return err
		}
		if err := l.SaveAlloc(a); err != nil {
			return err
		}
	}
	fmt.Printf("WSLAB_FLUENT_PORT=%d\nWSLAB_GRAFANA_PORT=%d\n", p.Fluent, p.Grafana)
	return nil
}

// portFree reports a host port as free when nothing listens on it and no
// container on this daemon, running or stopped, binds it: a stopped
// environment of another checkout (its own allocation table) keeps its
// ports, so a listener probe alone would hand them out twice.
func portFree(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	bound, err := boundHostPorts()
	return err == nil && !bound[port]
}

var boundPorts map[int]bool

// boundHostPorts lists the host ports bound by every container (once per
// process); an error makes every port unavailable (fail closed).
func boundHostPorts() (map[int]bool, error) {
	if boundPorts != nil {
		return boundPorts, nil
	}
	ids, err := exec.Command("docker", "ps", "-aq").Output()
	if err != nil {
		return nil, err
	}
	m := map[int]bool{}
	if f := strings.Fields(string(ids)); len(f) > 0 {
		out, err := exec.Command("docker", append([]string{"inspect", "-f",
			`{{range $p, $b := .HostConfig.PortBindings}}{{range $b}}{{.HostPort}} {{end}}{{end}}`}, f...)...).Output()
		if err != nil {
			return nil, err
		}
		for _, w := range strings.Fields(string(out)) {
			if n, err := strconv.Atoi(w); err == nil {
				m[n] = true
			}
		}
	}
	boundPorts = m
	return m, nil
}

// ---------------------------------------------------------------- admission

// maxRuntimes is the finite local admission: full task-owned runtimes that
// may run at once on this Docker daemon (WSLAB_MAX_RUNTIMES, default 3).
func maxRuntimes() int {
	if n, err := strconv.Atoi(os.Getenv("WSLAB_MAX_RUNTIMES")); err == nil && n > 0 {
		return n
	}
	return 3
}

const minAvailableMemory = 2 << 30 // 2 GiB of MemAvailable before a new runtime

func admit(project string) error {
	out, err := run("docker", "ps", "--filter", "label=dev.wslab.environment.id", "--format", `{{.Label "com.docker.compose.project"}}`)
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, p := range strings.Fields(out) {
		running[p] = true
	}
	if running[project] {
		fmt.Printf("admission: %s already running\n", project)
		return nil
	}
	if len(running) >= maxRuntimes() {
		names := make([]string, 0, len(running))
		for p := range running {
			names = append(names, p)
		}
		sort.Strings(names)
		return fmt.Errorf("%w: %d/%d runtimes running (%s); stop one with make down or dispose one first", lifecycle.ErrAdmission, len(running), maxRuntimes(), strings.Join(names, ", "))
	}
	if avail := memAvailable(); avail > 0 && avail < minAvailableMemory {
		return fmt.Errorf("%w: %d MiB available, %d MiB required", lifecycle.ErrAdmission, avail>>20, minAvailableMemory>>20)
	}
	fmt.Printf("admission: %s admitted (%d/%d running, %d MiB available)\n", project, len(running)+1, maxRuntimes(), memAvailable()>>20)
	return nil
}

func memAvailable() int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "MemAvailable:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb << 10
		}
	}
	return 0
}

// ---------------------------------------------------------------- effects

type dockerEffects struct {
	scope  string
	ledger *lifecycle.Ledger
}

func run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // fixed tools, validated arguments
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// shell runs a command-layer subcommand for the environment, streaming its
// output to stderr.
func (d *dockerEffects) shell(st *lifecycle.State, extra []string, args ...string) error {
	cmd := exec.Command("./ops/wslab.sh", args...) //nolint:gosec // fixed command layer
	cmd.Env = append(os.Environ(), "ENV="+st.ID)
	cmd.Env = append(cmd.Env, extra...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func (d *dockerEffects) opEnv(st *lifecycle.State) []string {
	if st.Operation != nil && st.Operation.Realization != "" && st.Operation.Kind != lifecycle.OpTeardown {
		return []string{"WSLAB_REALIZATION=" + st.Operation.Realization, "WSLAB_LIFECYCLE_OP=" + string(st.Operation.Kind)}
	}
	return nil
}

func (d *dockerEffects) Admit(st *lifecycle.State) error { return admit(st.ComposeProject) }

func (d *dockerEffects) Materialize(st *lifecycle.State, r *lifecycle.Realization, kind lifecycle.OpKind) error {
	return d.shell(st, d.opEnv(st), "lifecycle-up")
}

// Inventory: containers and networks by compose project plus the
// incarnation's owner token label; volumes by compose project with their
// creation time; the private environment directory with its owner marker.
func (d *dockerEffects) Inventory(st *lifecycle.State) ([]lifecycle.Resource, error) {
	var res []lifecycle.Resource
	filter := "label=com.docker.compose.project=" + st.ComposeProject
	out, err := run("docker", "ps", "-a", "--filter", filter, "--format", `{{.Names}} {{.Label "dev.wslab.owner.token"}}`)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(line); len(f) >= 1 {
			tok := ""
			if len(f) == 2 {
				tok = f[1]
			}
			res = append(res, lifecycle.Resource{Type: "container", Name: f[0], Created: tok})
		}
	}
	out, err = run("docker", "network", "ls", "--filter", filter, "--format", `{{.Name}} {{.Label "dev.wslab.owner.token"}}`)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(line); len(f) >= 1 {
			tok := ""
			if len(f) == 2 {
				tok = f[1]
			}
			res = append(res, lifecycle.Resource{Type: "network", Name: f[0], Created: tok})
		}
	}
	out, err = run("docker", "volume", "ls", "-q", "--filter", filter)
	if err != nil {
		return nil, err
	}
	for _, v := range strings.Fields(out) {
		created, err := run("docker", "volume", "inspect", "-f", "{{.CreatedAt}}", v)
		if err != nil {
			return nil, err
		}
		res = append(res, lifecycle.Resource{Type: "volume", Name: v, Created: strings.TrimSpace(created)})
	}
	dir := privateEnvDir(st.ID)
	if fi, err := os.Lstat(dir); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			res = append(res, lifecycle.Resource{Type: "path", Name: dir, Created: "not-a-directory"})
		} else {
			marker, _ := os.ReadFile(filepath.Join(dir, ".owner")) //nolint:gosec // owned path
			res = append(res, lifecycle.Resource{Type: "path", Name: dir, Created: strings.TrimSpace(string(marker))})
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Type+res[i].Name < res[j].Type+res[j].Name })
	return res, nil
}

func privateEnvDir(id string) string {
	return filepath.Join("artifacts", "private", "environments", id)
}

func (d *dockerEffects) Fence(st *lifecycle.State) error {
	// The public entry first: if the access selector points here, remove it
	// (it is also attached to this environment's network).
	if err := d.DetachAccess(st); err != nil {
		return err
	}
	return d.shell(st, nil, "compose", "stop", "entry", "web", "api")
}

func (d *dockerEffects) DetachAccess(st *lifecycle.State) error {
	out, err := run("docker", "ps", "-a", "--filter", "label=dev.wslab.access=1", "--format", `{{.Names}} {{.Label "dev.wslab.access.project"}}`)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == st.ComposeProject {
			if _, err := run("docker", "rm", "-f", f[0]); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "fence: access selector %s removed (it targeted %s)\n", f[0], st.ID)
		}
	}
	return nil
}

// Drain waits for queued dispatch work (outbox rows pending/inflight) to
// settle, bounded by until, then reports executions that remain waiting.
// They are recorded, never marked successful or refunded.
func (d *dockerEffects) Drain(st *lifecycle.State, until time.Time) (string, error) {
	q := func(sql string) (string, error) {
		cmd := exec.Command("./ops/wslab.sh", "compose", "exec", "-T", "postgres", "psql", "-U", "postgres", "-v", "ON_ERROR_STOP=1", "-X", "-At", "-d", "wslab_app", "-c", sql) //nolint:gosec // fixed SQL
		cmd.Env = append(os.Environ(), "ENV="+st.ID)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("drain query: %w: %s", err, strings.TrimSpace(errb.String()))
		}
		return strings.TrimSpace(out.String()), nil
	}
	if bound := time.Now().Add(2 * time.Minute); until.After(bound) {
		until = bound // operator bound on top of the grace: queued work settles in seconds
	}
	for {
		n, err := q("select count(*) from integration.outbox where status in ('pending','inflight')")
		if err != nil {
			return "", err
		}
		if n == "0" || time.Now().After(until) {
			waiting, err := q("select coalesce(string_agg(state || '=' || n, ','), 'none') from (select state, count(*) n from wslab_customer_service.executions where state not in ('succeeded','rejected','expired','failed') group by state order by state) s")
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("outbox open=%s; non-terminal executions left waiting at teardown: %s", n, waiting), nil
		}
		time.Sleep(2 * time.Second)
	}
}

func (d *dockerEffects) StopWriters(st *lifecycle.State) error {
	return d.shell(st, nil, "compose", "stop", "dispatcher", "worker", "temporal", "keycloak")
}

// Export writes the retained evidence through the command layer, then
// validates it here by reading every file back.
func (d *dockerEffects) Export(st *lifecycle.State, dest string) (*lifecycle.Retained, error) {
	if os.Getenv("WSLAB_LIFECYCLE_TEST") == "1" && os.Getenv("WSLAB_LIFECYCLE_FAIL_EXPORT") == st.ID {
		return nil, errors.New("injected export acquisition failure (test)")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return nil, err
	}
	tmp := dest + ".partial"
	_ = os.RemoveAll(tmp)
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return nil, err
	}
	if err := d.shell(st, []string{"WSLAB_EXPORT_DIR=" + tmp}, "lifecycle-export"); err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	st2 := *st
	st2.Operation = nil
	ledgerCopy, _ := json.MarshalIndent(&st2, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "lifecycle-state.json"), ledgerCopy, 0o600); err != nil {
		return nil, err
	}
	r, err := validateExport(tmp, st.ID)
	if err != nil {
		return nil, err
	}
	_ = os.RemoveAll(dest) // an earlier unrecorded attempt is replaced by this validated one
	if err := os.Rename(tmp, dest); err != nil {
		return nil, err
	}
	r.Dir = dest
	return r, nil
}

// required export files and the minimum record count each must hold.
var exportRequired = map[string]int{
	"ownership.json": 1, "executions.json": 0, "execution-events.json": 0, "usage-events.json": 0,
	"outbox.json": 0, "inventory.json": 1, "lifecycle-state.json": 1,
}

func validateExport(dir, id string) (*lifecycle.Retained, error) {
	r := &lifecycle.Retained{Files: map[string]string{}, Records: map[string]int{}, Verified: time.Now().UTC()}
	for name, min := range exportRequired {
		b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // export directory
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", name, err)
		}
		if len(bytes.TrimSpace(b)) == 0 {
			return nil, fmt.Errorf("export %s is empty", name)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("export %s is not valid JSON: %w", name, err)
		}
		n := 1
		if arr, ok := v.([]any); ok {
			n = len(arr)
		}
		if n < min {
			return nil, fmt.Errorf("export %s holds %d records, expected at least %d", name, n, min)
		}
		sum := sha256.Sum256(b)
		r.Files[name] = hex.EncodeToString(sum[:])
		r.Records[strings.TrimSuffix(name, ".json")] = n
	}
	var own []map[string]any
	b, _ := os.ReadFile(filepath.Join(dir, "ownership.json")) //nolint:gosec // export directory
	if err := json.Unmarshal(b, &own); err != nil || len(own) != 1 || own[0]["environment_id"] != id {
		return nil, fmt.Errorf("export ownership.json does not name %s", id)
	}
	manifest, _ := json.MarshalIndent(r, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "MANIFEST.json"), manifest, 0o600); err != nil {
		return nil, err
	}
	return r, nil
}

// Remove deletes exactly the owned resources: containers and networks after
// re-reading their owner token, volumes after re-reading their creation
// time, and the private directory after checking it is a real directory
// under artifacts/private/environments with this incarnation's marker.
func (d *dockerEffects) Remove(st *lifecycle.State, owned []lifecycle.Resource) ([]lifecycle.Resource, error) {
	var left []lifecycle.Resource
	var errs []error
	order := map[string]int{"container": 0, "network": 1, "volume": 2, "path": 3}
	sort.SliceStable(owned, func(i, j int) bool { return order[owned[i].Type] < order[owned[j].Type] })
	for _, r := range owned {
		if err := d.removeOne(st, r); err != nil {
			left = append(left, r)
			errs = append(errs, err)
		}
	}
	return left, errors.Join(errs...)
}

func (d *dockerEffects) removeOne(st *lifecycle.State, r lifecycle.Resource) error {
	switch r.Type {
	case "container", "network":
		kind := r.Type
		lbl, err := run("docker", kind, "inspect", "-f", `{{index .Config.Labels "dev.wslab.owner.token"}} {{index .Config.Labels "com.docker.compose.project"}}`, r.Name)
		if kind == "network" {
			lbl, err = run("docker", "network", "inspect", "-f", `{{index .Labels "dev.wslab.owner.token"}} {{index .Labels "com.docker.compose.project"}}`, r.Name)
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(lbl) != st.OwnerToken+" "+st.ComposeProject {
			return fmt.Errorf("%s %s: owner changed, left in place", kind, r.Name)
		}
		if kind == "container" {
			_, err = run("docker", "rm", "-f", r.Name)
		} else {
			_, err = run("docker", "network", "rm", r.Name)
		}
		return err
	case "volume":
		created, err := run("docker", "volume", "inspect", "-f", "{{.CreatedAt}}", r.Name)
		if err != nil {
			return err
		}
		if strings.TrimSpace(created) != r.Created {
			return fmt.Errorf("volume %s: creation time changed, left in place", r.Name)
		}
		_, err = run("docker", "volume", "rm", r.Name)
		return err
	case "path":
		return removeOwnedDir(r.Name, st.ID, st.OwnerToken)
	}
	return fmt.Errorf("unknown resource type %s", r.Type)
}

// removeOwnedDir refuses traversal and symlink escape: the path must be the
// exact private directory of id, a real directory whose resolved location
// stays under artifacts/private/environments, carrying the owner marker.
// Files below are removed without following symlinks (os.RemoveAll removes
// a link, never its target).
func removeOwnedDir(path, id, token string) error {
	want := privateEnvDir(id)
	if filepath.Clean(path) != want {
		return fmt.Errorf("path %s is not the private directory of %s", path, id)
	}
	root, err := filepath.EvalSymlinks(filepath.Join("artifacts", "private", "environments"))
	if err != nil {
		return err
	}
	fi, err := os.Lstat(want)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return fmt.Errorf("%s is not a real directory", want)
	}
	real, err := filepath.EvalSymlinks(want)
	if err != nil || filepath.Dir(real) != root {
		return fmt.Errorf("%s resolves outside %s", want, root)
	}
	marker, err := os.ReadFile(filepath.Join(want, ".owner")) //nolint:gosec // owned path
	if err != nil || strings.TrimSpace(string(marker)) != token {
		return fmt.Errorf("%s: owner marker does not match this incarnation", want)
	}
	return os.RemoveAll(want)
}

func (d *dockerEffects) Release(st *lifecycle.State) error {
	return portsCmdQuiet(st.ID)
}

func portsCmdQuiet(id string) error {
	old := os.Stdout
	devnull, _ := os.Open(os.DevNull)
	os.Stdout = devnull
	defer func() { os.Stdout = old; _ = devnull.Close() }()
	return portsCmd(id, false, true)
}

// maintenanceCmd: begin <backup-id> <prior-states.json> | phase <phase> |
// note <text> | get | end. begin takes the ledger lock, so it is serialized
// with lifecycle operations, and refuses while an operation is pending or a
// previous record still needs recovery.
func maintenanceCmd(args []string, id string) error {
	if len(args) == 0 {
		return errors.New("maintenance begin|phase|note|get|end -id ID")
	}
	l, err := lifecycle.OpenLedger(ledgerDir())
	if err != nil {
		return err
	}
	unlock, err := l.Lock("ledger.lock", 10*time.Minute)
	if err != nil {
		return err
	}
	defer unlock()
	m, err := l.LoadMaintenance(id)
	if err != nil {
		return err
	}
	switch args[0] {
	case "begin":
		if len(args) != 3 {
			return errors.New("maintenance begin <backup-id> <prior-states.json>")
		}
		if m != nil {
			return fmt.Errorf("%s still holds maintenance record %s (phase %s): recovery required first", id, m.BackupID, m.Phase)
		}
		if st, err := l.Load(id); err != nil {
			return err
		} else if st != nil && (st.Operation != nil || st.Phase != lifecycle.PhaseActive) {
			return fmt.Errorf("%s has lifecycle phase %s with a pending operation: no backup now", id, st.Phase)
		}
		var prior map[string]string
		b, err := os.ReadFile(args[2]) //nolint:gosec // operator-produced file
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &prior); err != nil || len(prior) == 0 {
			return errors.New("prior service states must be a non-empty JSON object")
		}
		return l.SaveMaintenance(&lifecycle.Maintenance{ID: id, BackupID: args[1], Phase: "begun", Prior: prior, StartedAt: time.Now().UTC(), Notes: []string{}})
	case "get":
		if m == nil {
			fmt.Println("{}")
			return nil
		}
		b, _ := json.Marshal(m)
		fmt.Println(string(b))
		return nil
	}
	if m == nil {
		return fmt.Errorf("%s has no maintenance record", id)
	}
	switch args[0] {
	case "phase":
		m.Phase = args[1]
	case "note":
		m.Notes = append(m.Notes, time.Now().UTC().Format(time.RFC3339)+" "+strings.Join(args[1:], " "))
	case "end":
		return l.EndMaintenance(m)
	default:
		return fmt.Errorf("unknown maintenance action %s", args[0])
	}
	return l.SaveMaintenance(m)
}
