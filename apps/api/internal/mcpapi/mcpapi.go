// Package mcpapi is the inbound MCP adapter (RDV2-WS-P03): the read tool
// contacts_get and, since RDV2-WS-P04, followups_request and executions_get, served by the official Go SDK over stateless Streamable HTTP
// at /mcp, plus the OAuth discovery documents that let a real client find
// the environment's authorization server.
//
// It calls the customer-service capability through its public facade, the
// same instance the HTTP adapter uses; policy lives in the capability, not
// here. Every request is authenticated before the SDK parses it, and the
// trusted invocation context is built from the verified token and the
// optional X-Rdv2-Tenant selector, never from tool arguments or _meta.
package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/contracts"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/identity"
)

// Paths served by this adapter.
const (
	Path                = "/mcp"
	ResourceMetadataPth = "/.well-known/oauth-protected-resource/mcp"
	asAliasPrefix       = "/.well-known/oauth-authorization-server/auth/realms/"
	oidcInsertionPrefix = "/.well-known/openid-configuration/auth/realms/"
)

// TokenVerifier validates an MCP access token (identity.Verifier configured
// for the MCP audience and client).
type TokenVerifier interface {
	Verify(ctx context.Context, raw string) (identity.Principal, error)
}

// Resolver resolves the caller's selected membership (authz.Authority).
type Resolver interface {
	Resolve(ctx context.Context, ac authz.AuthContext) (authz.Membership, error)
}

// Config is the environment-bound MCP configuration. Every URL comes from
// the validated environment record, never from request headers.
type Config struct {
	// PublicOrigin is the environment's public entry origin (runtime.entry:
	// https://localhost:8443 locally, https://<id>.rdv2.tmp.site in the cloud).
	PublicOrigin string
	// Resource is the MCP endpoint and required token audience.
	Resource string
	// Issuer is the environment realm's canonical issuer.
	Issuer string
	// Realm is the environment realm name (rdv2-<env>).
	Realm string
	// ClientID is the registered MCP client; ClientActions is the most it
	// may ever exercise (intersected with token scopes and memberships).
	ClientID      string
	ClientActions []string
	// IssuerMetadataURL is the trusted internal address of the realm's
	// native OIDC metadata, served through the RFC 8414 alias.
	IssuerMetadataURL string
	// MetadataClient fetches IssuerMetadataURL (trusted CA, bounded timeout).
	MetadataClient *http.Client
	// ServerVersion identifies this build in serverInfo.
	ServerVersion string
}

// Deps are the shared runtime dependencies.
type Deps struct {
	Verifier  TokenVerifier
	Authority Resolver
	Contacts  customerservice.Service
	Logger    *slog.Logger
}

// Adapter holds the MCP server and its HTTP handlers.
type Adapter struct {
	cfg     Config
	deps    Deps
	profile contracts.Profile
	server  *mcp.Server
	stream  http.Handler
}

// New builds the adapter from the embedded canonical contract.
func New(cfg Config, deps Deps) (*Adapter, error) {
	if cfg.PublicOrigin == "" || cfg.Resource != cfg.PublicOrigin+Path || cfg.Issuer == "" || cfg.Realm == "" ||
		cfg.ClientID == "" || cfg.IssuerMetadataURL == "" || cfg.MetadataClient == nil {
		return nil, errors.New("mcpapi: incomplete environment configuration")
	}
	if deps.Verifier == nil || deps.Authority == nil || deps.Contacts == nil || deps.Logger == nil {
		return nil, errors.New("mcpapi: verifier, authority, contacts and logger are required")
	}
	p, err := contracts.LoadProfile(contracts.MCP())
	if err != nil {
		return nil, err
	}
	// The profile's URLs are relative to the serving environment's origin
	// (ADR-0005 A6): resolved here, they must name this adapter's resource,
	// audience and metadata path exactly.
	if contracts.For(p.Endpoint, cfg.PublicOrigin) != cfg.Resource || contracts.For(p.OAuth.Audience, cfg.PublicOrigin) != cfg.Resource ||
		contracts.For(p.ProtectedResourceMetadata, cfg.PublicOrigin) != cfg.PublicOrigin+ResourceMetadataPth ||
		p.ProtocolVersion != contracts.ProtocolVersion {
		return nil, fmt.Errorf("mcpapi: profile endpoint/version %s %s do not match the environment origin %s", p.Endpoint, p.ProtocolVersion, cfg.PublicOrigin)
	}
	a := &Adapter{cfg: cfg, deps: deps, profile: p}
	a.server = mcp.NewServer(&mcp.Implementation{Name: "rdv2-api", Version: cfg.ServerVersion}, &mcp.ServerOptions{
		// Only the selected modern profile: no initialize handshake.
		SupportedProtocolVersions: []string{contracts.ProtocolVersion},
		// Advertise tools only (no logging, prompts or resources).
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		// Results depend on the caller's authority: never cacheable across
		// principals. Pure: no I/O under the SDK's locks.
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.TTLMs = p.Cache.TTLMs
			c.CacheScope = p.Cache.CacheScope
		},
		Logger: deps.Logger,
	})
	if err := a.addContactsGet(); err != nil {
		return nil, err
	}
	if err := a.addJourneyTools(); err != nil {
		return nil, err
	}
	a.server.AddReceivingMiddleware(a.middleware)
	a.stream = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return a.server }, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		MaxRequestBodyBytes:          p.Limits.MaxRequestBytes,
		PropagateRequestCancellation: true,
	})
	return a, nil
}

// Routes returns the exact paths and handlers to mount before any other
// routing. The MCP endpoint is protected; the metadata documents are public.
func (a *Adapter) Routes() map[string]http.Handler {
	return map[string]http.Handler{
		Path:                http.HandlerFunc(a.serveMCP),
		ResourceMetadataPth: http.HandlerFunc(a.serveResourceMetadata),
		asAliasPrefix + "*": http.HandlerFunc(a.serveAuthServerAlias),
		oidcInsertionPrefix + "*": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			// Not served: the RFC 8414 alias is the supported discovery path
			// and the native OIDC document stays under /auth/realms/.
			writeProblem(w, http.StatusNotFound, "not_found", "Not found", nil)
		}),
	}
}

func (a *Adapter) addContactsGet() error {
	tool := a.profile.Tools[contracts.ToolContactsGet]
	in, err := loadSchema(tool.Input)
	if err != nil {
		return err
	}
	out, err := loadSchema(tool.Output)
	if err != nil {
		return err
	}
	ann := tool.Annotations
	destructive, openWorld := ann["destructiveHint"], ann["openWorldHint"]
	mcp.AddTool(a.server, &mcp.Tool{
		Name:  contracts.ToolContactsGet,
		Title: "Get contact",
		Description: "Read one contact visible to the caller in the selected tenant. Returns contactId and displayName; " +
			"email only when the caller may receive sensitive fields. Read-only.",
		InputSchema:  in,
		OutputSchema: out,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint: ann["readOnlyHint"], DestructiveHint: &destructive,
			IdempotentHint: ann["idempotentHint"], OpenWorldHint: &openWorld,
		},
	}, a.contactsGet)
	return nil
}

func loadSchema(name string) (*jsonschema.Schema, error) {
	raw, err := contracts.Schema(contracts.MCP(), name)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("mcpapi: schema %s: %w", name, err)
	}
	return &s, nil
}

// effectiveBound is the MCP upper bound: the registered client allowlist
// intersected with the validated token scopes. Unknown scopes are ignored.
func effectiveBound(clientActions, scopes []string) []string {
	var out []string
	for _, a := range clientActions {
		if slices.Contains(scopes, a) {
			out = append(out, a)
		}
	}
	return out
}
