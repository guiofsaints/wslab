//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"cloud.google.com/go/auth"
	"github.com/jackc/pgx/v5/pgxpool"

	followupassistant "github.com/guiofsaints/rdv2-lab/agents/followup-assistant"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro/vertex"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
	"github.com/guiofsaints/rdv2-lab/internal/platform/testsupport/pgtest"
)

// RDV2-WS-P05-CORRECTIONS F01/F02: claimants are separate OS processes (this
// test binary re-executed as TestClaimantProcess) with their own database
// pools and their own Vertex adapter (the real SDK with static fake
// credentials). Its HTTP transport can hold a request at a barrier
// immediately before it is forwarded to the parent's counting server, that
// is after the durable reservation and the final local authorization
// (ConfirmDispatch). Sends are counted at that server, never at Generate.
// Ordering comes from the barrier and the event protocol, not from sleeps.
//
// The forwarded request is detached from the caller's deadline: once past
// the final local check, the bytes of a resumed process are assumed to leave
// whatever its local clock says (the adversarial case of a paused process).

const claimantPrefix = "CLAIMANT "

// time2m bounds one claimant step (a safety net, not an ordering proof).
const time2m = 2 * time.Minute

// claimOp is one command from the parent on the child's stdin.
type claimOp struct {
	Op   string             `json:"op"`
	ID   string             `json:"id,omitempty"`
	Ref  ports.ExecutionRef `json:"ref"`
	Hold bool               `json:"hold,omitempty"`
	// HoldConfirm stops before ConfirmDispatch: reserved, not authorized.
	HoldConfirm bool `json:"holdConfirm,omitempty"`
}

// claimEvent is one event of the child on its stdout.
type claimEvent struct {
	Event    string `json:"event"`
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	PID      int    `json:"pid,omitempty"`
	Process  string `json:"process,omitempty"`
	Backend  int    `json:"backend,omitempty"`
	State    string `json:"state,omitempty"`
	Code     string `json:"code,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	Followup string `json:"followup,omitempty"`
	Err      string `json:"err,omitempty"`
}

// countingServer is the controlled local Vertex endpoint: it counts every
// request that actually arrived, per claimant, and answers with a valid
// generateContent response carrying provider-reported usage.
type countingServer struct {
	*httptest.Server
	mu sync.Mutex
	by map[string]int
}

func newCountingServer(t *testing.T) *countingServer {
	t.Helper()
	s := &countingServer{by: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		s.mu.Lock()
		s.by[r.Header.Get("X-Rdv2-Claimant")]++
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{map[string]any{"content": map[string]any{"role": "model",
				"parts": []any{map[string]any{"text": "Synthetic live follow-up from the counting server."}}}, "finishReason": "STOP"}},
			"responseId": "resp-claimant", "modelVersion": "fixture",
			"usageMetadata": map[string]any{"promptTokenCount": 120, "candidatesTokenCount": 40, "thoughtsTokenCount": 0, "totalTokenCount": 160},
		})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *countingServer) sends(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.by[name]
}

func (s *countingServer) total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, v := range s.by {
		n += v
	}
	return n
}

// barrierTransport forwards to the counting server; while hold is set it
// reports the barrier and waits for the parent's release first.
type barrierTransport struct {
	name, target string
	hold         atomic.Bool
	op           atomic.Value
	release      chan struct{}
	emit         func(claimEvent)
}

func (b *barrierTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if b.hold.Load() {
		id, _ := b.op.Load().(string)
		b.emit(claimEvent{Event: "barrier", ID: id})
		<-b.release
	}
	u, err := url.Parse(b.target)
	if err != nil {
		return nil, err
	}
	out := r.Clone(context.WithoutCancel(r.Context()))
	out.URL.Scheme, out.URL.Host, out.Host = u.Scheme, u.Host, u.Host
	out.Header.Set("X-Rdv2-Claimant", b.name)
	return http.DefaultTransport.RoundTrip(out)
}

// confirmGate holds ConfirmDispatch, before its transaction, while hold is
// set: the attempt is durably reserved but not yet authorized to send.
type confirmGate struct {
	ports.Followups
	hold    atomic.Bool
	op      atomic.Value
	release chan struct{}
	emit    func(claimEvent)
}

func (g *confirmGate) ConfirmDispatch(ctx context.Context, ref ports.ExecutionRef, a ports.Attempt, process string) error {
	if g.hold.Load() {
		id, _ := g.op.Load().(string)
		g.emit(claimEvent{Event: "confirm-barrier", ID: id})
		<-g.release
	}
	return g.Followups.ConfirmDispatch(ctx, ref, a, process)
}

type staticToken struct{}

func (staticToken) Token(context.Context) (*auth.Token, error) {
	return &auth.Token{Value: "fake-claimant-token", Type: "Bearer", Expiry: time.Now().Add(time.Hour)}, nil
}

// liveJourney is the main-environment live journey of newJourneyAs with
// liveTune, on another pool and model provider.
func liveJourney(pool *pgxpool.Pool, release string, model maestro.ModelProvider) (customerservice.Journey, error) {
	def, err := followupassistant.Load()
	if err != nil {
		return customerservice.Journey{}, err
	}
	return customerservice.Journey{
		Store: postgres.Followups{Pool: pool, ReleaseID: release}, EnvironmentID: envMain.EnvironmentID, ApproverClientID: itWeb,
		AgentDefinition: def.Ref(), PromptVersion: def.PromptVersion, Provider: liveProvider, WorkflowVersion: def.Workflow,
		Model: model, Prompt: followupassistant.Prompt(), ModelMode: domain.ModeVertex, ModelID: "gemini-synthetic",
	}, nil
}

// TestClaimantProcess is the body of a claimant child process; it is
// skipped unless started by startClaimant.
func TestClaimantProcess(t *testing.T) {
	name := os.Getenv("RDV2_CLAIMANT")
	if name == "" {
		t.Skip("claimant child process body (RDV2-WS-P05-CORRECTIONS); started by the cross-process tests")
	}
	pg := pgtest.Load(t)
	ctx := context.Background()
	pool, err := database.NewPool(ctx, pg.RuntimeConn(os.Getenv("RDV2_CLAIMANT_DB")))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var mu sync.Mutex
	emit := func(e claimEvent) {
		e.Name = name
		b, _ := json.Marshal(e)
		mu.Lock()
		defer mu.Unlock()
		_, _ = os.Stdout.Write(append([]byte(claimantPrefix), append(b, '\n')...))
	}
	bt := &barrierTransport{name: name, target: os.Getenv("RDV2_CLAIMANT_SERVER"), release: make(chan struct{}, 1), emit: emit}
	model, err := vertex.New(ctx, vertex.Config{Project: "rdv2-study-fixture", Location: "us-central1", Model: "fixture-model-001",
		ProviderID: liveProvider}, vertex.Deps{Credentials: auth.NewCredentials(&auth.CredentialsOptions{TokenProvider: staticToken{}}),
		Transport: bt})
	if err != nil {
		t.Fatal(err)
	}
	j, err := liveJourney(pool, "it-release-"+strings.ToLower(name), model)
	if err != nil {
		t.Fatal(err)
	}
	gate := &confirmGate{Followups: j.Store, release: make(chan struct{}, 1), emit: emit}
	j.Store = gate
	id, err := procid.Current()
	if err != nil {
		t.Fatal(err)
	}
	j.DispatchProcess = id.String()
	svc := customerservice.NewWithJourney(authz.Authority{Source: database.Memberships{Pool: pool}}, postgres.Contacts{Pool: pool}, j)
	backend := func() int {
		var pid int
		if err := pool.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
			return 0
		}
		return pid
	}
	emit(claimEvent{Event: "ready", PID: os.Getpid(), Process: j.DispatchProcess, Backend: backend()})
	var wg sync.WaitGroup
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var op claimOp
		if err := json.Unmarshal(sc.Bytes(), &op); err != nil {
			emit(claimEvent{Event: "result", Err: "bad command"})
			continue
		}
		switch op.Op {
		case "release":
			bt.release <- struct{}{}
			continue
		case "release-confirm":
			gate.release <- struct{}{}
			continue
		case "reset":
			// The database dropped every session: reconnect.
			pool.Reset()
			emit(claimEvent{Event: "result", ID: op.ID, Backend: backend()})
			continue
		case "exit":
			wg.Wait()
			return
		}
		wg.Add(1)
		go func(op claimOp) {
			defer wg.Done()
			var r customerservice.StepResult
			var err error
			switch op.Op {
			case "prepare":
				bt.op.Store(op.ID)
				bt.hold.Store(op.Hold)
				gate.op.Store(op.ID)
				gate.hold.Store(op.HoldConfirm)
				r, err = svc.PrepareProposal(ctx, op.Ref)
			case "resolve":
				r, err = svc.ResolveDecisionOrExpire(ctx, op.Ref)
			case "complete":
				r, err = svc.CompleteFollowup(ctx, op.Ref)
			default:
				emit(claimEvent{Event: "result", ID: op.ID, Err: "unknown op"})
				return
			}
			e := claimEvent{Event: "result", ID: op.ID, State: r.State, Code: r.ErrorCode, Outcome: r.Outcome, Followup: r.FollowupID}
			if err != nil {
				e.Err = err.Error()
			}
			emit(e)
		}(op)
	}
	wg.Wait()
}

// claimant is the parent's handle on one child process.
type claimant struct {
	name    string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	mu      sync.Mutex
	pending []claimEvent
	notify  chan struct{}
	exited  chan struct{}
	ready   claimEvent
	log     bytes.Buffer
}

func startClaimant(t *testing.T, f journeyFx, name string, srv *countingServer) *claimant {
	t.Helper()
	c := &claimant{name: name, notify: make(chan struct{}, 1), exited: make(chan struct{})}
	c.cmd = exec.Command(os.Args[0], "-test.run", "^TestClaimantProcess$", "-test.count", "1", "-test.timeout", "15m")
	c.cmd.Env = append(os.Environ(), "RDV2_CLAIMANT="+name, "RDV2_CLAIMANT_DB="+f.db, "RDV2_CLAIMANT_SERVER="+srv.URL)
	c.cmd.Stderr = &c.log
	out, err := c.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if c.stdin, err = c.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, claimantPrefix) {
				continue
			}
			var e claimEvent
			if json.Unmarshal([]byte(line[len(claimantPrefix):]), &e) != nil {
				continue
			}
			c.mu.Lock()
			c.pending = append(c.pending, e)
			c.mu.Unlock()
			select {
			case c.notify <- struct{}{}:
			default:
			}
		}
		_ = c.cmd.Wait()
		close(c.exited)
	}()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
	c.ready = c.await(t, "ready", "", time.Minute)
	if c.ready.PID != c.cmd.Process.Pid || c.ready.PID == os.Getpid() {
		t.Fatalf("claimant %s: pid %d, started %d", name, c.ready.PID, c.cmd.Process.Pid)
	}
	return c
}

func (c *claimant) send(t *testing.T, op claimOp) {
	t.Helper()
	b, _ := json.Marshal(op)
	if _, err := c.stdin.Write(append(b, '\n')); err != nil {
		t.Fatalf("claimant %s: %v", c.name, err)
	}
}

// await returns the first pending event of the kind (and ID when given).
// The timeout is a safety net, never an ordering proof.
func (c *claimant) await(t *testing.T, event, id string, d time.Duration) claimEvent {
	t.Helper()
	deadline := time.After(d)
	for {
		c.mu.Lock()
		for i, e := range c.pending {
			if e.Event == event && (id == "" || e.ID == id) {
				c.pending = append(c.pending[:i:i], c.pending[i+1:]...)
				c.mu.Unlock()
				return e
			}
		}
		c.mu.Unlock()
		select {
		case <-c.notify:
		case <-c.exited:
			t.Fatalf("claimant %s exited before %s %s; stderr: %s", c.name, event, id, c.log.String())
		case <-deadline:
			t.Fatalf("claimant %s: no %s %s within %s; stderr: %s", c.name, event, id, d, c.log.String())
		}
	}
}

// do sends op and waits for its result.
func (c *claimant) do(t *testing.T, op claimOp) claimEvent {
	t.Helper()
	c.send(t, op)
	return c.await(t, "result", op.ID, 2*time.Minute)
}

// signal delivers sig to the child (SIGSTOP pauses it, SIGCONT resumes).
func (c *claimant) signal(t *testing.T, sig syscall.Signal) {
	t.Helper()
	if err := c.cmd.Process.Signal(sig); err != nil {
		t.Fatalf("claimant %s: signal %v: %v", c.name, sig, err)
	}
}

// kill ends the child and waits until the OS has reaped it.
func (c *claimant) kill(t *testing.T) {
	t.Helper()
	_ = c.cmd.Process.Kill()
	<-c.exited
}

// restartDatabase drops every session of the test database (the effect of a
// server restart on clients) and makes every pool reconnect.
func (f journeyFx) restartDatabase(t *testing.T, cs ...*claimant) {
	t.Helper()
	ctx := context.Background()
	c := f.pg.Superuser(ctx, t, "postgres")
	defer func() { _ = c.Close(ctx) }()
	var n int
	if err := c.QueryRow(ctx, `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE datname = $1`, f.db).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no database session was dropped")
	}
	f.pool.Reset()
	f.admin.Reset()
	for _, cl := range cs {
		if r := cl.do(t, claimOp{Op: "reset", ID: "reset-" + cl.name}); r.Err != "" {
			t.Fatalf("claimant %s reconnect: %s", cl.name, r.Err)
		}
	}
}

// waitDeadline waits until the database clock passes the deadline of the
// execution's model attempt (waiting for time, not an ordering proof).
func (f journeyFx) waitDeadline(t *testing.T, execID string, ordinal int) {
	t.Helper()
	limit := time.Now().Add(2 * domain.ModelCallTimeout)
	for {
		var past bool
		if err := f.admin.QueryRow(context.Background(), `SELECT clock_timestamp() > deadline FROM rdv2_customer_service.attempts
			WHERE execution_id = $1 AND kind = 'model' AND ordinal = $2`, execID, ordinal).Scan(&past); err != nil {
			t.Fatal(err)
		}
		if past {
			return
		}
		if time.Now().After(limit) {
			t.Fatal("attempt deadline never passed")
		}
		time.Sleep(250 * time.Millisecond)
	}
}
