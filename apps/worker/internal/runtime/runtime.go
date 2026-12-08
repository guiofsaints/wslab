// Package runtime is the shared composition of the trusted workflow
// processes (worker and dispatcher, RDV2-WS-P04): validated environment
// record, build identity, telemetry, the owned application database and the
// environment's Temporal namespace. Every value comes from the environment
// record or the process environment; nothing comes from a payload.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/client"
	tlog "go.temporal.io/sdk/log"

	followupassistant "github.com/guiofsaints/rdv2-lab/agents/followup-assistant"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/rdv2-lab/database/migrations"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/buildinfo"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro/vertex"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
	"github.com/guiofsaints/rdv2-lab/internal/platform/telemetry"
)

// HealthAddr is the loopback-only readiness listener used by `healthcheck`.
const HealthAddr = "127.0.0.1:8081"

// Runtime holds the composed dependencies of one process.
type Runtime struct {
	Env        *environment.Record
	Build      buildinfo.Info
	Logger     *slog.Logger
	Pool       *pgxpool.Pool
	Capability customerservice.Capability
	Temporal   client.Client
	ready      atomic.Bool
	closers    []func()
}

// Start composes the process. Order matters: the database must be owned by
// this environment at the expected schema version and the namespace must
// exist before anything polls or claims work.
func Start(ctx context.Context, component string) (*Runtime, error) {
	return start(ctx, component, os.Stdout)
}

// StartCommand composes a one-shot command whose standard output is a
// machine-readable report: its logs go to standard error.
func StartCommand(ctx context.Context, component string) (*Runtime, error) {
	return start(ctx, component, os.Stderr)
}

func start(ctx context.Context, component string, logs io.Writer) (*Runtime, error) {
	path := os.Getenv("RDV2_ENVIRONMENT_FILE")
	if path == "" {
		return nil, errors.New("RDV2_ENVIRONMENT_FILE is required")
	}
	env, err := environment.Load(path)
	if err != nil {
		return nil, fmt.Errorf("environment record: %w", err)
	}
	if err := env.Runnable(); err != nil {
		return nil, err
	}
	w := env.Isolation.Workflow
	if w.Status != environment.Implemented || (env.Model.Mode != "mock" && env.Model.Mode != "vertex") {
		return nil, errors.New("environment has no implemented workflow scope")
	}
	build, err := buildinfo.Load()
	if err != nil {
		return nil, err
	}
	r := &Runtime{Env: env, Build: build}
	revision := ""
	if build.SourceRevision != nil {
		revision = *build.SourceRevision
	}
	tel, err := telemetry.Start(ctx, telemetry.Identity{
		ServiceName: "rdv2-" + component, ServiceNamespace: env.Observability.ServiceNamespace, ServiceVersion: build.ReleaseID,
		DeploymentTier: env.Observability.DeploymentTier, EnvironmentID: env.ID, RuntimeTarget: env.Runtime.Target,
		SourceRevision: revision, ReleaseID: build.ReleaseID,
	}, telemetry.Config{Endpoint: env.Observability.OTLPEndpointRef, ExportTimeout: 3 * time.Second, MaxRetry: 10 * time.Second})
	if err != nil {
		return nil, err
	}
	r.closers = append(r.closers, func() {
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = tel.Shutdown(sctx)
	})
	r.Logger = tel.Logger(logs, slog.LevelInfo, "service.name", "rdv2-"+component, "service.instance.id", tel.InstanceID,
		"rdv2.environment.id", env.ID, "rdv2.release.id", build.ReleaseID)
	slog.SetDefault(r.Logger)
	telemetry.ReportErrorsTo(r.Logger)

	if err := r.openDatabase(ctx); err != nil {
		r.Close()
		return nil, err
	}
	if err := r.dialTemporal(ctx); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

func (r *Runtime) openDatabase(ctx context.Context) error {
	host := os.Getenv("RDV2_DB_HOST")
	pf := os.Getenv("RDV2_DB_RUNTIME_PASSWORD_FILE")
	if host == "" || pf == "" {
		return errors.New("RDV2_DB_HOST and RDV2_DB_RUNTIME_PASSWORD_FILE are required")
	}
	port := 5432
	if v := os.Getenv("RDV2_DB_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return errors.New("RDV2_DB_PORT must be a TCP port")
		}
		port = p
	}
	pool, err := database.NewPool(ctx, database.ConnConfig{Host: host, Port: port, Database: r.Env.Isolation.Database.Name,
		User: r.Env.Isolation.Database.RuntimePrincipal, PasswordFile: pf, StatementTimeout: 5 * time.Second,
		ConnectTimeout: 2 * time.Second, MaxConns: 6})
	if err != nil {
		return err
	}
	r.Pool = pool
	r.closers = append(r.closers, pool.Close)
	want, err := migrations.ExpectedVersion()
	if err != nil {
		return err
	}
	rc := &database.ReadinessChecker{Pool: pool, Want: database.Identity{EnvironmentID: r.Env.ID, EnvironmentKind: string(r.Env.Kind),
		RepositoryKey: r.Env.Owner.RepositoryKey}, ExpectedVersion: want, Timeout: 3 * time.Second}
	// Wait (bounded) for the migration job; never claim work in a database
	// owned by another environment or at another schema version.
	deadline := time.Now().Add(2 * time.Minute)
	for {
		res := rc.Check(ctx)
		if res.Ready {
			break
		}
		if res.Reason == readiness.ReasonOwnershipMismatch || time.Now().After(deadline) {
			return fmt.Errorf("application database not ready: %s", res.Reason)
		}
		r.Logger.WarnContext(ctx, "waiting for the application database", "reason", string(res.Reason))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	agent, err := followupassistant.Load()
	if err != nil {
		return err
	}
	model, err := NewModelProvider(ctx, r.Env.Model, vertex.Deps{})
	if err != nil {
		return err
	}
	mode, provider, modelID := r.Env.Model.ModelPins(agent.Provider)
	// Every live dispatch records this process (RDV2-WS-P05-CORRECTIONS F01);
	// a live worker that cannot name itself does not start.
	var dispatchProcess string
	if id, err := procid.Current(); err == nil {
		dispatchProcess = id.String()
	} else if mode == "vertex" {
		return fmt.Errorf("dispatch process identity: %w", err)
	}
	authority := authz.Authority{Source: database.Memberships{Pool: pool}}
	r.Capability = customerservice.NewWithJourney(authority, postgres.Contacts{Pool: pool}, customerservice.Journey{
		Store: postgres.Followups{Pool: pool, ReleaseID: r.Build.ReleaseID}, EnvironmentID: r.Env.ID,
		ApproverClientID: r.Env.Isolation.Identity.BrowserClientID, AgentDefinition: agent.Ref(), PromptVersion: agent.PromptVersion,
		Provider: provider, WorkflowVersion: agent.Workflow, Model: model, ModelMode: mode, ModelID: modelID,
		Prompt: followupassistant.Prompt(),
		// No rate card is registered: live cost stays unknown, never zero.
		Rates:           nil,
		BeforeDispatch:  r.TestBarrier("before-dispatch"),
		DispatchProcess: dispatchProcess,
	})
	return nil
}

// NewModelProvider is the worker's model factory: the deterministic
// provider in mode mock, the Vertex adapter in mode vertex (main-only,
// enforced by the environment record parser). There is no fallback: a
// vertex profile that cannot be built stops the process instead of
// silently serving mock. deps are injection points for tests only.
func NewModelProvider(ctx context.Context, m environment.Model, deps vertex.Deps) (maestro.ModelProvider, error) {
	switch m.Mode {
	case "mock":
		return maestro.Deterministic{}, nil
	case "vertex":
		if m.Vertex == nil {
			return nil, errors.New("model mode vertex without a profile")
		}
		return vertex.New(ctx, vertex.Config{Project: m.Vertex.Project, Location: m.Vertex.Location, Model: m.Vertex.Model,
			ProviderID: m.Provider}, deps)
	}
	return nil, fmt.Errorf("unsupported model mode %q", m.Mode)
}

func (r *Runtime) dialTemporal(ctx context.Context) error {
	w := r.Env.Isolation.Workflow
	opts := client.Options{HostPort: w.Frontend, Namespace: w.Namespace, Logger: tlog.NewStructuredLogger(r.Logger.With("component", "temporal-sdk")),
		Identity: "rdv2-" + r.Env.ID + "@" + r.Build.ReleaseID}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		c, err := client.DialContext(dctx, opts)
		cancel()
		if err == nil {
			nc, nerr := client.NewNamespaceClient(opts)
			if nerr == nil {
				dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				_, err = nc.Describe(dctx, w.Namespace)
				cancel()
				nc.Close()
			} else {
				err = nerr
			}
			if err == nil {
				r.Temporal = c
				r.closers = append(r.closers, c.Close)
				return nil
			}
			c.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("workflow namespace %s not reachable", w.Namespace)
		}
		r.Logger.WarnContext(ctx, "waiting for the workflow namespace", "namespace", w.Namespace)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// SetReady marks the process ready for its container healthcheck.
func (r *Runtime) SetReady(v bool) { r.ready.Store(v) }

// ServeHealth answers GET /ready on the loopback health address.
func (r *Runtime) ServeHealth(ctx context.Context) {
	srv := &http.Server{Addr: HealthAddr, ReadHeaderTimeout: 2 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !r.ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		r.Logger.ErrorContext(ctx, "health listener failed", "error_kind", "listen")
	}
}

// Healthcheck is the `healthcheck` subcommand: exit code 0 when ready.
func Healthcheck() int {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + HealthAddr + "/ready")
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return 1
	}
	return 0
}

// Close releases resources in reverse order.
func (r *Runtime) Close() {
	for i := len(r.closers) - 1; i >= 0; i-- {
		r.closers[i]()
	}
	r.closers = nil
}

// TestBarrier returns the hook of a test-only crash boundary
// (RDV2-WS-P04-CORRECTIONS T05), or nil. It is active only when the process
// was started with RDV2_TEST_BARRIER="<point>:<execution-id>" for this
// point and the environment record is local; then, when the boundary is
// reached for that execution, it logs the confirmation and blocks the
// process until a test interrupts it. Nothing public can set it.
func (r *Runtime) TestBarrier(point string) func(ctx context.Context, executionID string) {
	v := os.Getenv("RDV2_TEST_BARRIER")
	if v == "" || len(v) <= len(point)+1 || v[:len(point)+1] != point+":" {
		return nil
	}
	if r.Env.Runtime.Target != "local" || r.Env.Kind == environment.KindMain {
		r.Logger.Warn("test barrier ignored outside local non-main runtimes", "point", point)
		return nil
	}
	target := v[len(point)+1:]
	return func(ctx context.Context, executionID string) {
		if executionID != target {
			return
		}
		r.Logger.WarnContext(ctx, "test barrier reached", "point", point, "execution_id", executionID)
		select {} // held until the test kills the process
	}
}
