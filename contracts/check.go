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
	OpenAPIPaths = []string{"/api/v1/auth/config", "/api/v1/contacts/{contactId}", "/api/v1/executions/{executionId}",
		"/api/v1/executions/{executionId}/decision", "/api/v1/followups", "/api/v1/me", "/api/v1/usage", "/health/live", "/health/ready", "/version"}
	// CommandPaths are the only POST operations (RDV2-WS-P04): idempotent
	// commands answered with 202 and a Location header.
	CommandPaths = []string{"/api/v1/executions/{executionId}/decision", "/api/v1/followups"}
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
			switch {
			case slices.Contains(CommandPaths, path):
				if method != http.MethodPost {
					add("%s: command paths accept only POST", where)
				}
				if r := op.Responses.Value("202"); r == nil || r.Value.Headers["Location"] == nil {
					add("%s: commands answer 202 with a Location header", where)
				}
				if op.RequestBody == nil || !op.RequestBody.Value.Required {
					add("%s: commands require a JSON body", where)
				}
				for _, code := range []string{"400", "403", "409"} {
					if op.Responses.Value(code) == nil {
						add("%s: command must document %s", where, code)
					}
				}
			case method != http.MethodGet:
				add("%s: only GET reads and the listed POST commands are in scope", where)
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

// The selected MCP profile (ADR-0005 A3, extended by RDV2-WS-P04).
const (
	ProtocolVersion       = "2026-07-28"
	JSONSchemaDialect     = "https://json-schema.org/draft/2020-12/schema"
	ToolContactsGet       = "contacts_get"
	ToolFollowupsRequest  = "followups_request"
	ToolExecutionsGet     = "executions_get"
	openAPISchemaRefPrefx = "contracts/http/openapi.yaml#/components/schemas/"
)

// ToolPolicy is the pinned action and annotation set of each MCP tool.
// followups_request changes state but is idempotent under its requestId and
// never touches anything outside the platform; it is never read-only.
var ToolPolicy = map[string]struct {
	Action      string
	Annotations map[string]bool
}{
	ToolContactsGet:      {"contacts:read", map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}},
	ToolFollowupsRequest: {"followups:request", map[string]bool{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}},
	ToolExecutionsGet:    {"executions:read", map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}},
}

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
	if p.Endpoint != OriginPlaceholder+"/mcp" || p.OAuth.Audience != p.Endpoint ||
		p.ProtectedResourceMetadata != OriginPlaceholder+"/.well-known/oauth-protected-resource/mcp" || p.Origin == "" {
		add("profile: endpoint, audience and protected-resource metadata must be %s/mcp, the same, and %s/.well-known/oauth-protected-resource/mcp, with origin described", OriginPlaceholder, OriginPlaceholder)
	}
	if !slices.Equal(p.OAuth.RequiredScopes, []string{"contacts:read"}) ||
		!slices.Equal(p.OAuth.OptionalScopes, []string{"contacts:read-sensitive", "followups:request", "executions:read"}) {
		add("profile: required scope is exactly contacts:read; optional exactly contacts:read-sensitive, followups:request, executions:read")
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
	var names, want []string
	for n := range p.Tools {
		names = append(names, n)
	}
	for n := range ToolPolicy {
		want = append(want, n)
	}
	slices.Sort(names)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		add("profile: tools must be exactly %v, got %v", want, names)
	}

	// Error contract: the profile's codes equal the shared schema enum.
	errSchema, errRaw := loadToolSchema(add, dir, "error", "tool-error.schema.json")
	codes := []string{}
	for c, msg := range p.Errors {
		codes = append(codes, c)
		if msg == "" || len(msg) > 64 {
			add("profile: error %s needs a fixed message of at most 64 bytes", c)
		}
	}
	slices.Sort(codes)
	var enum []string
	if props, ok := errRaw["properties"].(map[string]any); ok {
		if code, ok := props["code"].(map[string]any); ok {
			if vals, ok := code["enum"].([]any); ok {
				for _, v := range vals {
					s, _ := v.(string)
					enum = append(enum, s)
				}
			}
		}
	}
	slices.Sort(enum)
	if !slices.Equal(codes, enum) {
		add("profile errors %v differ from tool-error.schema.json enum %v", codes, enum)
	}

	for _, name := range names {
		pol, known := ToolPolicy[name]
		if !known {
			continue
		}
		tool := p.Tools[name]
		if tool.Action != pol.Action {
			add("profile: %s action must be %s", name, pol.Action)
		}
		if !reflect.DeepEqual(tool.Annotations, pol.Annotations) {
			add("profile: %s annotations must be %v", name, pol.Annotations)
		}
		if tool.Error != "tool-error.schema.json" {
			add("profile: %s must use the shared tool-error.schema.json", name)
		}
		checkTool(add, dir, doc, name, tool.Input, tool.Output, tool.Mapping, errSchema)
	}
	return errs
}

// checkTool checks one tool's schemas, mapping and fixtures. Mapping keys:
// "/" maps the output object, "/input" the whole input object and
// "/properties/<name>" one input property.
func checkTool(add func(string, ...any), dir fs.FS, doc *openapi3.T, name, inName, outName string, mapping map[string]string, errSchema *jsonschema.Resolved) {
	in, inRaw := loadToolSchema(add, dir, "input", inName)
	out, outRaw := loadToolSchema(add, dir, "output", outName)
	if in == nil || out == nil || errSchema == nil {
		return
	}
	lookup := func(key string) (*openapi3.Schema, string) {
		ref, ok := mapping[key]
		if !ok {
			return nil, ""
		}
		sn := strings.TrimPrefix(ref, openAPISchemaRefPrefx)
		s := doc.Components.Schemas[sn]
		if sn == ref || s == nil || s.Value == nil {
			add("profile: %s mapping %s names an unknown OpenAPI schema %s", name, key, ref)
			return nil, ""
		}
		return s.Value, sn
	}
	outOAS, outSN := lookup("/")
	if outOAS == nil {
		add("profile: %s mapping must map / (the output) to an OpenAPI schema", name)
		return
	}
	compareSchema(add, name+" output", outRaw, outOAS, outSN)

	inOAS, inSN := lookup("/input")
	propOAS := map[string]*openapi3.Schema{}
	if inOAS != nil {
		compareSchema(add, name+" input", inRaw, inOAS, inSN)
	} else {
		props, _ := inRaw["properties"].(map[string]any)
		var mapped []string
		for key := range mapping {
			if pn, ok := strings.CutPrefix(key, "/properties/"); ok {
				s, _ := lookup(key)
				if s == nil {
					continue
				}
				propOAS[pn] = s
				mapped = append(mapped, pn)
				checkProperty(add, name+" input "+pn, props[pn], s)
			}
		}
		slices.Sort(mapped)
		if len(props) != len(mapped) || len(mapped) == 0 || !sameStrings(inRaw["required"], mapped) {
			add("%s input schema: every property must be required and mapped (mapped %v)", name, mapped)
		}
	}
	for key := range mapping {
		if key != "/" && key != "/input" && !strings.HasPrefix(key, "/properties/") {
			add("profile: %s mapping key %s is not supported", name, key)
		}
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
	if err := readJSON(dir, name+".fixtures.json", &fx); err != nil {
		add("fixtures: %v", err)
		return
	}
	if len(fx.Inputs) == 0 || len(fx.Outputs) == 0 || len(fx.Errors) == 0 {
		add("%s fixtures: inputs, outputs and errors are required", name)
	}
	for _, c := range fx.Inputs {
		if got := in.Validate(c.Arguments) == nil; got != c.Valid {
			add("%s input fixture %q: JSON Schema valid=%v, want %v", name, c.Name, got, c.Valid)
		}
		var oas *bool
		switch {
		case inOAS != nil:
			v := inOAS.VisitJSON(asJSON(c.Arguments)) == nil
			oas = &v
		case len(c.Arguments) == 1:
			for pn, v := range c.Arguments {
				if s := propOAS[pn]; s != nil {
					ok := s.VisitJSON(v) == nil
					oas = &ok
				}
			}
		}
		if oas != nil && *oas != c.Valid {
			add("%s input fixture %q: OpenAPI valid=%v, want %v (dialects disagree)", name, c.Name, *oas, c.Valid)
		}
	}
	for _, c := range fx.Outputs {
		if got := out.Validate(c.Value) == nil; got != c.Valid {
			add("%s output fixture %q: JSON Schema valid=%v, want %v", name, c.Name, got, c.Valid)
		}
		if oas := outOAS.VisitJSON(asJSON(c.Value)) == nil; oas != c.Valid {
			add("%s output fixture %q: OpenAPI %s valid=%v, want %v (dialects disagree)", name, c.Name, outSN, oas, c.Valid)
		}
	}
	for _, c := range fx.Errors {
		if got := errSchema.Validate(c.Value) == nil; got != c.Valid {
			add("%s error fixture %q: JSON Schema valid=%v, want %v", name, c.Name, got, c.Valid)
		}
	}
}

// asJSON normalizes a decoded value for kin-openapi (map[string]any trees).
func asJSON(v any) any {
	if m, ok := v.(map[string]any); ok && m == nil {
		return map[string]any{}
	}
	return v
}

func loadToolSchema(add func(string, ...any), dir fs.FS, role, name string) (*jsonschema.Resolved, map[string]any) {
	b, err := Schema(dir, name)
	if err != nil {
		add("%s schema: %v", role, err)
		return nil, nil
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	ok := true
	if m["$schema"] != JSONSchemaDialect {
		add("%s schema %s: $schema must be %s", role, name, JSONSchemaDialect)
		ok = false
	}
	if m["type"] != "object" || m["additionalProperties"] != false {
		add("%s schema %s: must be a closed object (type object, additionalProperties false)", role, name)
		ok = false
	}
	if strings.Contains(string(b), "nullable") || strings.Contains(string(b), `"null"`) {
		add("%s schema %s: no nullable/null types (optional fields are omitted)", role, name)
		ok = false
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(b, &s); err != nil {
		add("%s schema %s: %v", role, name, err)
		return nil, m
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		add("%s schema %s: %v", role, name, err)
		return nil, m
	}
	if !ok {
		return nil, m
	}
	return rs, m
}

// compareSchema compares an object schema in both dialects, recursively.
func compareSchema(add func(string, ...any), where string, js map[string]any, oas *openapi3.Schema, oasName string) {
	if js["additionalProperties"] != false || oas.AdditionalProperties.Has == nil || *oas.AdditionalProperties.Has {
		add("%s: both dialects must be closed objects", where)
	}
	props, _ := js["properties"].(map[string]any)
	var jsNames, oasNames []string
	for n := range props {
		jsNames = append(jsNames, n)
	}
	for n := range oas.Properties {
		oasNames = append(oasNames, n)
	}
	slices.Sort(jsNames)
	slices.Sort(oasNames)
	if !slices.Equal(jsNames, oasNames) {
		add("%s properties %v differ from %s %v", where, jsNames, oasName, oasNames)
	}
	req := slices.Clone(oas.Required)
	slices.Sort(req)
	if !sameStrings(js["required"], req) {
		add("%s required set differs from %s %v", where, oasName, req)
	}
	for n, ref := range oas.Properties {
		if ref.Value.Nullable {
			add("%s.%s is nullable: optional fields are omitted, never null", oasName, n)
		}
		checkProperty(add, where+" "+n, props[n], ref.Value)
	}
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
		return
	}
	switch (*oas.Type)[0] {
	case "object":
		compareSchema(add, where, m, oas, where)
		return
	case "array":
		if !sameUint(m["maxItems"], oas.MaxItems) || !sameUint(m["minItems"], nonZero(oas.MinItems)) {
			add("%s: maxItems/minItems differ from OpenAPI", where)
		}
		items := oas.Items
		if items == nil || items.Value == nil {
			add("%s: OpenAPI array without items", where)
			return
		}
		checkProperty(add, where+"[]", m["items"], items.Value)
		return
	case "integer":
		if !sameFloat(m["minimum"], oas.Min) || !sameFloat(m["maximum"], oas.Max) {
			add("%s: minimum/maximum differ from OpenAPI", where)
		}
	}
	if p, _ := m["pattern"].(string); p != oas.Pattern {
		add("%s: pattern %q differs from OpenAPI %q", where, p, oas.Pattern)
	}
	if !sameUint(m["maxLength"], oas.MaxLength) {
		add("%s: maxLength differs from OpenAPI", where)
	}
	if !sameUint(m["minLength"], nonZero(oas.MinLength)) {
		add("%s: minLength differs from OpenAPI", where)
	}
	if f, _ := m["format"].(string); (*oas.Type)[0] == "string" && f != oas.Format {
		add("%s: format %q differs from OpenAPI %q", where, f, oas.Format)
	}
	var jsEnum, oasEnum []string
	if vals, ok := m["enum"].([]any); ok {
		for _, v := range vals {
			jsEnum = append(jsEnum, fmt.Sprint(v))
		}
	}
	for _, v := range oas.Enum {
		oasEnum = append(oasEnum, fmt.Sprint(v))
	}
	slices.Sort(jsEnum)
	slices.Sort(oasEnum)
	if !slices.Equal(jsEnum, oasEnum) {
		add("%s: enum %v differs from OpenAPI %v", where, jsEnum, oasEnum)
	}
}

func nonZero(v uint64) *uint64 {
	if v == 0 {
		return nil
	}
	return &v
}

func sameUint(js any, oas *uint64) bool {
	f, ok := js.(float64)
	if !ok {
		return oas == nil
	}
	return oas != nil && uint64(f) == *oas
}

func sameFloat(js any, oas *float64) bool {
	f, ok := js.(float64)
	if !ok {
		return oas == nil
	}
	return oas != nil && f == *oas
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
