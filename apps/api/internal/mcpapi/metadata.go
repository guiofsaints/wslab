package mcpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// resourceMetadata is the RFC 9728 protected-resource metadata document.
type resourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	ScopesSupported        []string `json:"scopes_supported"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
}

// maxIssuerMetadataBytes bounds the upstream OIDC metadata document.
const maxIssuerMetadataBytes = 256 << 10

func getOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	writeProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed", map[string]string{"Allow": "GET"})
	return false
}

// serveResourceMetadata publishes the environment's protected-resource
// metadata without authentication. Values come from validated configuration.
func (a *Adapter) serveResourceMetadata(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resourceMetadata{
		Resource:               a.cfg.Resource,
		AuthorizationServers:   []string{a.cfg.Issuer},
		ScopesSupported:        a.profile.OAuth.RequiredScopes,
		BearerMethodsSupported: []string{"header"},
	})
}

// serveAuthServerAlias answers the RFC 8414 path-inserted metadata URL of
// this environment's issuer with Keycloak's native OIDC metadata, fetched
// from a fixed trusted upstream and returned unmodified after checking that
// it names exactly the expected issuer. Any other realm is a JSON 404: the
// alias never proxies an arbitrary realm, URL or administrative path.
func (a *Adapter) serveAuthServerAlias(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	if strings.TrimPrefix(r.URL.Path, asAliasPrefix) != a.cfg.Realm {
		writeProblem(w, http.StatusNotFound, "not_found", "Not found", nil)
		return
	}
	body, ok := a.fetchIssuerMetadata(r)
	if !ok {
		writeProblem(w, http.StatusServiceUnavailable, "identity_unavailable", "Identity provider unavailable", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (a *Adapter) fetchIssuerMetadata(r *http.Request) ([]byte, bool) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, a.cfg.IssuerMetadataURL, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.cfg.MetadataClient.Do(req)
	if err != nil {
		a.deps.Logger.WarnContext(r.Context(), "issuer metadata unavailable", "error_kind", "transport")
		return nil, false
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIssuerMetadataBytes+1))
	var doc struct {
		Issuer string `json:"issuer"`
	}
	if err != nil || resp.StatusCode != http.StatusOK || len(body) > maxIssuerMetadataBytes ||
		json.Unmarshal(body, &doc) != nil || doc.Issuer != a.cfg.Issuer {
		a.deps.Logger.WarnContext(r.Context(), "issuer metadata rejected", "status", resp.StatusCode)
		return nil, false
	}
	return body, true
}
