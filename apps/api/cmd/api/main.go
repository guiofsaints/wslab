// Command api is the composition root of the RDV2 Go API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/config"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpapi"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
	"github.com/guiofsaints/rdv2-lab/internal/platform/telemetry"
)

const component = "api"

func main() {
	// `api healthcheck` lets the distroless image run a container healthcheck
	// against its own readiness endpoint without a shell or curl.
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err.Error())
		os.Exit(1)
	}
}

func healthcheck() int {
	addr := os.Getenv("RDV2_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1"+addr[strings.LastIndex(addr, ":"):]+"/health/ready", nil)
	if err != nil {
		return 1
	}
	req.Header.Set(httpapi.ContainerProbeHeader, "1")
	resp, err := client.Do(req)
	if err != nil {
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	cfg, err := config.LoadCommon()
	if err != nil {
		return err
	}
	conn, err := cfg.Conn(cfg.Env.Isolation.Database.RuntimePrincipal, "RDV2_DB_RUNTIME_PASSWORD_FILE", 2*time.Second)
	if err != nil {
		return err
	}
	addr := os.Getenv("RDV2_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	revision := ""
	if cfg.Build.SourceRevision != nil {
		revision = *cfg.Build.SourceRevision
	}

	tel, err := telemetry.Start(ctx, telemetry.Identity{
		ServiceName:      "rdv2-" + component,
		ServiceNamespace: cfg.Env.Observability.ServiceNamespace,
		ServiceVersion:   cfg.Build.ReleaseID,
		DeploymentTier:   cfg.Env.Observability.DeploymentTier,
		EnvironmentID:    cfg.Env.ID,
		RuntimeTarget:    cfg.Env.Runtime.Target,
		SourceRevision:   revision,
		ReleaseID:        cfg.Build.ReleaseID,
	}, telemetry.Config{Endpoint: cfg.Env.Observability.OTLPEndpointRef, ExportTimeout: 3 * time.Second, MaxRetry: 10 * time.Second})
	if err != nil {
		return err
	}
	logger := telemetry.NewLogger(os.Stdout, slog.LevelInfo,
		"service.name", "rdv2-"+component, "service.instance.id", tel.InstanceID,
		"rdv2.environment.id", cfg.Env.ID, "rdv2.release.id", cfg.Build.ReleaseID)
	slog.SetDefault(logger)
	telemetry.ReportErrorsTo(logger)

	pool, err := database.NewPool(ctx, conn)
	if err != nil {
		return err
	}
	defer pool.Close()

	var imageID *string
	if v := os.Getenv("RDV2_IMAGE_ID"); v != "" {
		imageID = &v
	}
	spec, err := httpgen.GetSpec()
	if err != nil {
		return err
	}
	srv := &httpapi.Server{
		Version: httpgen.VersionInfo{
			Component:           component,
			EnvironmentId:       cfg.Env.ID,
			EnvironmentKind:     httpgen.VersionInfoEnvironmentKind(cfg.Env.Kind),
			RuntimeTarget:       httpgen.VersionInfoRuntimeTarget(cfg.Env.Runtime.Target),
			ReleaseId:           cfg.Build.ReleaseID,
			SourceRevision:      cfg.Build.SourceRevision,
			SourceState:         httpgen.VersionInfoSourceState(cfg.Build.SourceState),
			SourceContentDigest: cfg.Build.SourceContentDigest,
			ConfigVersion:       cfg.Env.ConfigVersion,
			ContractVersion:     spec.Info.Version,
			SchemaVersion:       cfg.ExpectedVersion,
			ImageId:             imageID,
		},
		Readiness: &database.ReadinessChecker{Pool: pool, Want: cfg.Identity(), ExpectedVersion: cfg.ExpectedVersion, Timeout: 2 * time.Second},
		OnNotReady: func(ctx context.Context, r readiness.Result) {
			// Internal diagnostics only; the client sees the stable reason.
			logger.WarnContext(ctx, "not ready", "reason", string(r.Reason), "observed", r.ObservedVersion, "expected", r.ExpectedVersion)
		},
	}
	handler, err := httpapi.NewRouter(srv, logger)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- httpSrv.ListenAndServe() }()
	logger.InfoContext(ctx, "api started", "addr", addr, "environment_kind", string(cfg.Env.Kind),
		"source_state", cfg.Build.SourceState, "schema_version_expected", cfg.ExpectedVersion)

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutCtx); err != nil {
		logger.Error("http shutdown", "error", err.Error())
	}
	telCtx, cancelTel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelTel()
	start := time.Now()
	if err := tel.Shutdown(telCtx); err != nil {
		logger.Warn("telemetry shutdown incomplete", "error", err.Error(), "duration_ms", time.Since(start).Milliseconds())
	} else {
		logger.Info("telemetry flushed", "duration_ms", time.Since(start).Milliseconds())
	}
	return nil
}
