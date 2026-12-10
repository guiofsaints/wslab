// Package contracts embeds the canonical MCP contract files (contracts/mcp)
// and holds the policy checks behind `make check-contracts`: the OpenAPI
// profile of contracts/http/openapi.yaml, the MCP profile and JSON Schemas,
// their mapping to the OpenAPI schemas and the shared semantic fixtures.
//
// The MCP adapter registers exactly these embedded schemas, so the files a
// reader sees are the schemas the server publishes (RDV2-WS-P03).
package contracts

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed mcp/*.json
var mcpFiles embed.FS

// MCP returns the canonical MCP contract directory (profile.json, schemas
// and fixtures).
func MCP() fs.FS {
	sub, err := fs.Sub(mcpFiles, "mcp")
	if err != nil {
		panic(err) // embedded at build time; cannot fail
	}
	return sub
}

// Profile is the machine-readable MCP profile record (mcp/profile.json).
type Profile struct {
	Profile         string `json:"profile"`
	ProtocolVersion string `json:"protocolVersion"`
	Transport       string `json:"transport"`
	Stateless       bool   `json:"stateless"`
	ResponseMode    string `json:"responseMode"`
	Lifecycle       string `json:"lifecycle"`
	SDK             struct {
		Module  string `json:"module"`
		Version string `json:"version"`
	} `json:"sdk"`
	Origin                    string `json:"origin"`
	Endpoint                  string `json:"endpoint"`
	ProtectedResourceMetadata string `json:"protectedResourceMetadata"`
	OAuth                     struct {
		RequiredScopes []string `json:"requiredScopes"`
		OptionalScopes []string `json:"optionalScopes"`
		Audience       string   `json:"audience"`
	} `json:"oauth"`
	JSONSchemaDialect string `json:"jsonSchemaDialect"`
	Limits            struct {
		MaxRequestBytes int64 `json:"maxRequestBytes"`
		MaxResultBytes  int   `json:"maxResultBytes"`
	} `json:"limits"`
	Cache struct {
		TTLMs      int    `json:"ttlMs"`
		CacheScope string `json:"cacheScope"`
	} `json:"cache"`
	Tools map[string]struct {
		Action      string            `json:"action"`
		Input       string            `json:"input"`
		Output      string            `json:"output"`
		Error       string            `json:"error"`
		Mapping     map[string]string `json:"mapping"`
		Annotations map[string]bool   `json:"annotations"`
	} `json:"tools"`
	// Errors maps each public tool error code to its fixed message.
	Errors map[string]string `json:"errors"`
}

// OriginPlaceholder stands for the serving environment's public entry
// origin in the profile's endpoint, protected-resource metadata and
// audience: one profile serves every environment (ADR-0005 A6).
const OriginPlaceholder = "{origin}"

// For resolves an origin-relative profile URL for the environment whose
// public entry origin is origin (for example https://localhost:8443).
func For(template, origin string) string {
	return strings.Replace(template, OriginPlaceholder, origin, 1)
}

// LoadProfile decodes profile.json from dir.
func LoadProfile(dir fs.FS) (Profile, error) {
	var p Profile
	err := readJSON(dir, "profile.json", &p)
	return p, err
}

// Schema returns the raw bytes of a schema file named by the profile.
func Schema(dir fs.FS, name string) (json.RawMessage, error) {
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("%s: invalid JSON", name)
	}
	return b, nil
}

func readJSON(dir fs.FS, name string, v any) error {
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
