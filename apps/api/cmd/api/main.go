// Command api is the composition root of the RDV2 Go API.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	followupassistant "github.com/guiofsaints/rdv2-lab/agents/followup-assistant"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/config"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpapi"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/apps/api/internal/mcpapi"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/postgres"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/database"
	"github.com/guiofsaints/rdv2-lab/internal/platform/environment"
	"github.com/guiofsaints/rdv2-lab/internal/platform/identity"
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
	id := cfg.Env.Isolation.Identity
	if id.Status != "implemented" {
		return errors.New("environment identity is not implemented; P02 requires a realm")
	}
	caFile := os.Getenv("RDV2_IDENTITY_CA_FILE")
	if caFile == "" {
		return errors.New("RDV2_IDENTITY_CA_FILE is required")
	}
	// No network request here: keys are fetched lazily, so the API starts
	// (and reports readiness) independently of Keycloak.
	verifier, err := identity.NewVerifier(identity.VerifierConfig{
		Issuer:      id.Issuer,
		Audience:    id.APIAudience,
		ClientIDs:   []string{id.BrowserClientID},
		JWKSURL:     id.JWKSConnection,
		CAFile:      caFile,
		Leeway:      identity.DefaultLeeway,
		HTTPTimeout: 3 * time.Second,
	})
	if err != nil {
		return err
	}
	authority := authz.Authority{Source: database.Memberships{Pool: pool}}
	agent, err := followupassistant.Load()
	if err != nil {
		return err
	}
	// One capability instance serves every inbound adapter. The API never
	// invokes the model: preparation runs only in the trusted worker.
	mode, provider, modelID := cfg.Env.Model.ModelPins(agent.Provider)
	contacts := customerservice.NewWithJourney(authority, postgres.Contacts{Pool: pool}, customerservice.Journey{
		Store: postgres.Followups{Pool: pool, ReleaseID: cfg.Build.ReleaseID}, EnvironmentID: cfg.Env.ID, ApproverClientID: id.BrowserClientID,
		AgentDefinition: agent.Ref(), PromptVersion: agent.PromptVersion, Provider: provider, WorkflowVersion: agent.Workflow,
		ModelMode: mode, ModelID: modelID,
	})
	// RDV2-WS-P03: MCP tokens are a separate profile: the MCP resource as
	// audience and the environment's MCP client, from the same issuer/JWKS.
	mcpVerifier, err := identity.NewVerifier(identity.VerifierConfig{
		Issuer:      id.Issuer,
		Audience:    id.MCPResource,
		ClientIDs:   []string{id.MCPClientID},
		JWKSURL:     id.JWKSConnection,
		CAFile:      caFile,
		Leeway:      identity.DefaultLeeway,
		HTTPTimeout: 3 * time.Second,
	})
	if err != nil {
		return err
	}
	metadataClient, err := trustedClient(caFile, 3*time.Second)
	if err != nil {
		return err
	}
	mcpAdapter, err := mcpapi.New(mcpapi.Config{
		PublicOrigin: cfg.Env.Runtime.Entry,
		Resource:     id.MCPResource,
		Issuer:       id.Issuer,
		Realm:        id.Realm,
		ClientID:     id.MCPClientID,
		// The MCP client may exercise at most the contact read actions and
		// the P04 request/read actions (never followups:approve); the token's
		// scopes and current memberships narrow this on every call.
		ClientActions: []string{authz.ActionContactsRead, authz.ActionContactsReadSensitive,
			authz.ActionFollowupsRequest, authz.ActionExecutionsRead},
		IssuerMetadataURL: strings.TrimSuffix(id.JWKSConnection, "/protocol/openid-connect/certs") + "/.well-known/openid-configuration",
		MetadataClient:    metadataClient,
		ServerVersion:     cfg.Build.ReleaseID,
	}, mcpapi.Deps{Verifier: mcpVerifier, Authority: authority, Contacts: contacts, Logger: logger})
	if err != nil {
		return err
	}
	srv := &httpapi.Server{
		Verifier: verifier,
		Identity: httpapi.Identity{
			Config: httpgen.AuthConfig{
				EnvironmentId: cfg.Env.ID,
				ServerUrl:     cfg.Env.Runtime.Entry + environment.KeycloakPublicPath,
				Realm:         id.Realm,
				Issuer:        id.Issuer,
				ClientId:      id.BrowserClientID,
				ApiAudience:   id.APIAudience,
			},
			Memberships: authority,
			Contacts:    contacts,
			// The browser client's action ceiling; tenant grants are
			// intersected with this bound on every call.
			UpperBounds: map[string][]string{id.BrowserClientID: {authz.ActionContactsRead, authz.ActionContactsReadSensitive,
				authz.ActionFollowupsRequest, authz.ActionExecutionsRead, authz.ActionFollowupsApprove, authz.ActionUsageRead}},
			Logger: logger,
		},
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
		Mounts: mcpAdapter.Routes(),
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

// trustedClient is a private-network HTTPS client that trusts only the
// project CA, keeps hostname verification, uses no proxy and follows no
// redirects.
func trustedClient(caFile string, timeout time.Duration) (*http.Client, error) {
	pem, err := os.ReadFile(caFile) //nolint:gosec // operator-configured public CA path
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("RDV2_IDENTITY_CA_FILE holds no certificate")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	return &http.Client{Timeout: timeout, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
