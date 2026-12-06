package contracts

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/jsonschema-go/jsonschema"
)

// OpenAPI policy of contracts/http/openapi.yaml (ADR-0005 A1/A2).
var (
	// OpenAPIPaths is the complete operation set; other business endpoints
	// are out of scope until a later prompt changes this list.
	OpenAPIPaths = []string{"/api/v1/auth/config", "/api/v1/contacts/{contactId}", "/api/v1/me", "/health/live", "/health/ready", "/version"}
	// PublicPaths are the only operations without the bearer scheme.
	PublicPaths = []string{"/api/v1/auth/config", "/health/live", "/health/ready", "/version"}
)

// CheckOpenAPI enforces the HTTP contract profile on a loaded and validated
// document: OpenAPI 3.0.3, an exact operation set, unique operation IDs,
// explicit per-operation security (no global default), documented 401/503 on
// protected operations, RFC 9457 media types for errors and closed objects.
func CheckOpenAPI(doc *openapi3.T) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if doc.OpenAPI != "3.0.3" {
		add("openapi %q: the profile is 3.0.3 (owner decision 2026-12-05)", doc.OpenAPI)
	}
	if doc.Info == nil || doc.Info.Version == "" {
		add("info.version is the contract version and must be set")
	}
	if len(doc.Security) != 0 {
		add("no global security default: each operation declares its own requirement")
	}
	if doc.Components == nil {
		add("components are required")
		return errs
	}
	if ss := doc.Components.SecuritySchemes["bearerAuth"]; ss == nil || ss.Value.Type != "http" || ss.Value.Scheme != "bearer" {
		add("components.securitySchemes.bearerAuth must be an http bearer scheme")
	}
	var paths []string
	ids := map[string]string{}
	for path, item := range doc.Paths.Map() {
		paths = append(paths, path)
		for method, op := range item.Operations() {
			where := method + " " + path
			if method != http.MethodGet {
				add("%s: only read-only GET operations are in scope", where)
			}
			if op.OperationID == "" {
				add("%s: missing operationId", where)
			} else if prev, dup := ids[op.OperationID]; dup {
				add("%s: operationId %q already used by %s", where, op.OperationID, prev)
			} else {
				ids[op.OperationID] = where
			}
			bearer := op.Security != nil && len(*op.Security) == 1 && (*op.Security)[0]["bearerAuth"] != nil && len((*op.Security)[0]["bearerAuth"]) == 0
			if slices.Contains(PublicPaths, path) {
				if path == "/api/v1/auth/config" && (op.Security == nil || len(*op.Security) != 0) {
					add("%s: must declare security: [] explicitly", where)
				}
				if op.Security != nil && len(*op.Security) != 0 {
					add("%s: public operation must not require credentials", where)
				}
			} else {
				if !bearer {
					add("%s: protected operation must require exactly bearerAuth", where)
				}
				for _, code := range []string{"401", "503"} {
					if op.Responses.Value(code) == nil {
						add("%s: protected operation must document %s", where, code)
					}
				}
			}
			for code, ref := range op.Responses.Map() {
				for ct := range ref.Value.Content {
					isError := code == "default" || strings.HasPrefix(code, "4") || strings.HasPrefix(code, "5")
					if isError && ct != "application/problem+json" {
						add("%s %s: errors use application/problem+json, got %s", where, code, ct)
					}
					if !isError && ct != "application/json" {
						add("%s %s: unexpected media type %s", where, code, ct)
					}
				}
			}
		}
	}
	slices.Sort(paths)
	if !slices.Equal(paths, OpenAPIPaths) {
		add("paths %v, want %v", paths, OpenAPIPaths)
	}
	for name, s := range doc.Components.Schemas {
		// Problem stays open: RFC 9457 allows extension members, and
		// NotReadyProblem extends it through allOf.
		if name == "Problem" {
			continue
		}
		if s.Value.Type.Is("object") && (s.Value.AdditionalProperties.Has == nil || *s.Value.AdditionalProperties.Has) {
			add("schema %s: objects must set additionalProperties: false", name)
		}
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errs
}

// The selected MCP profile (ADR-0005 A3).
const (
	ProtocolVersion   = "2026-07-28"
	JSONSchemaDialect = "https://json-schema.org/draft/2020-12/schema"
	ToolContactsGet   = "contacts_get"
)

// CheckMCP enforces the MCP profile record, its JSON Schemas, their mapping
// to the canonical OpenAPI schemas and the shared semantic fixtures, which
// are validated against both dialects so a constraint cannot silently differ.
func CheckMCP(dir fs.FS, doc *openapi3.T) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	p, err := LoadProfile(dir)
	if err != nil {
		return []error{err}
	}
	if p.ProtocolVersion != ProtocolVersion || p.Transport != "streamable-http" || !p.Stateless ||
		p.ResponseMode != "application/json" || p.Lifecycle != "server/discover" {
		add("profile: protocol/transport/lifecycle must be %s, stateless streamable-http, application/json, server/discover", ProtocolVersion)
	}
	if p.Endpoint != "https://localhost:8443/mcp" || p.OAuth.Audience != p.Endpoint ||
		p.ProtectedResourceMetadata != "https://localhost:8443/.well-known/oauth-protected-resource/mcp" {
		add("profile: endpoint, audience and protected-resource metadata must be the canonical local URLs")
	}
	if !slices.Equal(p.OAuth.RequiredScopes, []string{"contacts:read"}) || !slices.Equal(p.OAuth.OptionalScopes, []string{"contacts:read-sensitive"}) {
		add("profile: required scope is exactly contacts:read; optional exactly contacts:read-sensitive")
	}
	if p.JSONSchemaDialect != JSONSchemaDialect {
		add("profile: jsonSchemaDialect must be %s", JSONSchemaDialect)
	}
	if p.Cache.TTLMs != 0 || p.Cache.CacheScope != "private" {
		add("profile: list/discover results must be ttlMs 0, cacheScope private")
	}
	if p.Limits.MaxRequestBytes <= 0 || p.Limits.MaxRequestBytes > 1<<20 || p.Limits.MaxResultBytes <= 0 {
		add("profile: request limit must be positive and within the 1 MiB edge ceiling; result limit positive")
	}
	if len(p.Tools) != 1 {
		add("profile: exactly one tool (%s) is in scope", ToolContactsGet)
	}
	tool, ok := p.Tools[ToolContactsGet]
	if !ok {
		add("profile: tool %s missing", ToolContactsGet)
		return errs
	}
	if want := map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}; !reflect.DeepEqual(tool.Annotations, want) {
		add("profile: %s annotations must be read-only, non-destructive, idempotent, closed-world", ToolContactsGet)
	}

	schemas := map[string]*jsonschema.Resolved{}
	raw := map[string]map[string]any{}
	for role, name := range map[string]string{"input": tool.Input, "output": tool.Output, "error": tool.Error} {
		b, err := Schema(dir, name)
		if err != nil {
			add("%s schema: %v", role, err)
			continue
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		raw[role] = m
		if m["$schema"] != JSONSchemaDialect {
			add("%s schema %s: $schema must be %s", role, name, JSONSchemaDialect)
		}
		if m["type"] != "object" || m["additionalProperties"] != false {
			add("%s schema %s: must be a closed object (type object, additionalProperties false)", role, name)
		}
		if strings.Contains(string(b), "nullable") || strings.Contains(string(b), `"null"`) {
			add("%s schema %s: no nullable/null types (optional fields are omitted)", role, name)
		}
		var s jsonschema.Schema
		if err := json.Unmarshal(b, &s); err != nil {
			add("%s schema %s: %v", role, name, err)
			continue
		}
		rs, err := s.Resolve(nil)
		if err != nil {
			add("%s schema %s: %v", role, name, err)
			continue
		}
		schemas[role] = rs
	}
	if len(errs) > 0 || len(schemas) != 3 {
		return errs
	}

	// Error contract: the profile's codes equal the schema enum.
	codes := []string{}
	for c, msg := range p.Errors {
		codes = append(codes, c)
		if msg == "" || len(msg) > 64 {
			add("profile: error %s needs a fixed message of at most 64 bytes", c)
		}
	}
	slices.Sort(codes)
	var enum []string
	if props, ok := raw["error"]["properties"].(map[string]any); ok {
		if code, ok := props["code"].(map[string]any); ok {
			for _, v := range code["enum"].([]any) {
				enum = append(enum, v.(string))
			}
		}
	}
	slices.Sort(enum)
	if !slices.Equal(codes, enum) {
		add("profile errors %v differ from tool-error.schema.json enum %v", codes, enum)
	}

	// Mapping to the canonical OpenAPI schemas.
	uuid := doc.Components.Schemas["Uuid"]
	view := doc.Components.Schemas["ContactView"]
	if uuid == nil || view == nil {
		add("openapi: Uuid and ContactView schemas are required by the MCP mapping")
		return errs
	}
	if tool.Mapping["/properties/contactId"] != "contracts/http/openapi.yaml#/components/schemas/Uuid" ||
		tool.Mapping["/"] != "contracts/http/openapi.yaml#/components/schemas/ContactView" {
		add("profile: %s mapping must name #/components/schemas/Uuid and #/components/schemas/ContactView", ToolContactsGet)
	}
	in, _ := raw["input"]["properties"].(map[string]any)
	if len(in) != 1 || !sameStrings(raw["input"]["required"], []string{"contactId"}) {
		add("input schema: exactly one required property contactId")
	}
	checkProperty(add, "input contactId", in["contactId"], uuid.Value)
	out, _ := raw["output"]["properties"].(map[string]any)
	var outNames, oasNames []string
	for n := range out {
		outNames = append(outNames, n)
	}
	for n := range view.Value.Properties {
		oasNames = append(oasNames, n)
	}
	slices.Sort(outNames)
	slices.Sort(oasNames)
	if !slices.Equal(outNames, oasNames) {
		add("output properties %v differ from ContactView %v", outNames, oasNames)
	}
	req := slices.Clone(view.Value.Required)
	slices.Sort(req)
	if !sameStrings(raw["output"]["required"], req) {
		add("output required set differs from ContactView %v", req)
	}
	for n, ref := range view.Value.Properties {
		if ref.Value.Nullable {
			add("ContactView.%s is nullable: optional fields are omitted, never null", n)
		}
		checkProperty(add, "output "+n, out[n], ref.Value)
	}

	// Shared fixtures, validated against both dialects.
	var fx struct {
		Inputs []struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
			Valid     bool           `json:"valid"`
		} `json:"inputs"`
		Outputs []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
			Valid bool   `json:"valid"`
		} `json:"outputs"`
		Errors []struct {
			Name  string `json:"name"`
			Value any    `json:"value"`
			Valid bool   `json:"valid"`
		} `json:"errors"`
	}
	if err := readJSON(dir, "contacts_get.fixtures.json", &fx); err != nil {
		add("fixtures: %v", err)
		return errs
	}
	if len(fx.Inputs) == 0 || len(fx.Outputs) == 0 || len(fx.Errors) == 0 {
		add("fixtures: inputs, outputs and errors are required")
	}
	for _, c := range fx.Inputs {
		got := schemas["input"].Validate(c.Arguments) == nil
		if got != c.Valid {
			add("input fixture %q: JSON Schema valid=%v, want %v", c.Name, got, c.Valid)
		}
		if id, ok := c.Arguments["contactId"].(string); ok && len(c.Arguments) == 1 {
			if oas := uuid.Value.VisitJSON(id) == nil; oas != c.Valid {
				add("input fixture %q: OpenAPI Uuid valid=%v, want %v (dialects disagree)", c.Name, oas, c.Valid)
			}
		}
	}
	for _, c := range fx.Outputs {
		if got := schemas["output"].Validate(c.Value) == nil; got != c.Valid {
			add("output fixture %q: JSON Schema valid=%v, want %v", c.Name, got, c.Valid)
		}
		if oas := view.Value.VisitJSON(c.Value) == nil; oas != c.Valid {
			add("output fixture %q: OpenAPI ContactView valid=%v, want %v (dialects disagree)", c.Name, oas, c.Valid)
		}
	}
	for _, c := range fx.Errors {
		if got := schemas["error"].Validate(c.Value) == nil; got != c.Valid {
			add("error fixture %q: JSON Schema valid=%v, want %v", c.Name, got, c.Valid)
		}
	}
	return errs
}

// checkProperty compares the constraints that both dialects express.
func checkProperty(add func(string, ...any), where string, js any, oas *openapi3.Schema) {
	m, ok := js.(map[string]any)
	if !ok {
		add("%s: property missing", where)
		return
	}
	if oas.Type == nil || len(*oas.Type) != 1 || m["type"] != (*oas.Type)[0] {
		add("%s: type %v differs from OpenAPI %v", where, m["type"], oas.Type)
	}
	if p, _ := m["pattern"].(string); p != oas.Pattern {
		add("%s: pattern %q differs from OpenAPI %q", where, p, oas.Pattern)
	}
	var ml *uint64
	if v, ok := m["maxLength"].(float64); ok {
		u := uint64(v)
		ml = &u
	}
	if (ml == nil) != (oas.MaxLength == nil) || (ml != nil && *ml != *oas.MaxLength) {
		add("%s: maxLength differs from OpenAPI", where)
	}
	if len(oas.Enum) > 0 || m["enum"] != nil {
		add("%s: enums are not mapped by this profile; extend checkProperty first", where)
	}
}

func sameStrings(v any, want []string) bool {
	arr, ok := v.([]any)
	if !ok {
		return len(want) == 0 && v == nil
	}
	var got []string
	for _, x := range arr {
		s, _ := x.(string)
		got = append(got, s)
	}
	slices.Sort(got)
	return slices.Equal(got, want)
}
