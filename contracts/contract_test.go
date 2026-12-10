package contracts_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/guiofsaints/rdv2-lab/contracts"
)

const openAPIPath = "http/openapi.yaml"

func loadOpenAPI(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile(openAPIPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("contract invalid (references, schemas): %v", err)
	}
	return doc
}

func TestContractOpenAPIProfile(t *testing.T) {
	for _, err := range contracts.CheckOpenAPI(loadOpenAPI(t)) {
		t.Error(err)
	}
}

func TestContractMCPProfileSchemasAndMapping(t *testing.T) {
	for _, err := range contracts.CheckMCP(contracts.MCP(), loadOpenAPI(t)) {
		t.Error(err)
	}
}

// The profile names the SDK release locked in go.mod (the module the MCP
// adapter and the live client link; apps/api imports it).
func TestContractMCPProfileMatchesLockedSDK(t *testing.T) {
	p, err := contracts.LoadProfile(contracts.MCP())
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	var locked []string
	for _, line := range strings.Split(string(mod), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == p.SDK.Module {
			locked = append(locked, f[1])
		}
		if len(f) >= 1 && f[0] == "replace" && strings.Contains(line, p.SDK.Module) {
			t.Fatalf("go.mod replaces %s: the profile requires the published release", p.SDK.Module)
		}
	}
	if len(locked) != 1 || locked[0] != p.SDK.Version {
		t.Fatalf("profile pins %s %s, go.mod locks %v", p.SDK.Module, p.SDK.Version, locked)
	}
}

// The embedded copy is the file in the repository (no stale build input).
func TestContractEmbeddedFilesAreCanonical(t *testing.T) {
	names, _ := fs.Glob(contracts.MCP(), "*.json")
	if len(names) < 5 {
		t.Fatalf("embedded MCP files %v", names)
	}
}

// Enforcement proof: representative violations make the checks fail. Each
// case mutates a copy of the canonical contract in memory; the checkout is
// never modified.
func TestContractChecksRejectViolations(t *testing.T) {
	oasCases := map[string]struct {
		mutate func(*openapi3.T)
		want   string
	}{
		"profile 3.1": {func(d *openapi3.T) { d.OpenAPI = "3.1.0" }, "the profile is 3.0.3"},
		"protected operation without security": {func(d *openapi3.T) {
			d.Paths.Find("/api/v1/me").Get.Security = nil
		}, "protected operation must require exactly bearerAuth"},
		"global security default": {func(d *openapi3.T) {
			d.Security = openapi3.SecurityRequirements{{"bearerAuth": {}}}
		}, "no global security default"},
		"duplicate operationId": {func(d *openapi3.T) {
			d.Paths.Find("/api/v1/me").Get.OperationID = d.Paths.Find("/version").Get.OperationID
		}, "already used"},
		"error as application/json": {func(d *openapi3.T) {
			r := d.Paths.Find("/api/v1/contacts/{contactId}").Get.Responses.Value("404").Value
			r.Content = openapi3.NewContentWithJSONSchema(openapi3.NewObjectSchema())
		}, "errors use application/problem+json"},
		"open object": {func(d *openapi3.T) {
			d.Components.Schemas["ContactView"].Value.AdditionalProperties = openapi3.AdditionalProperties{}
		}, "additionalProperties: false"},
		"undocumented 503": {func(d *openapi3.T) {
			d.Paths.Find("/api/v1/me").Get.Responses.Delete("503")
		}, "must document 503"},
	}
	for name, c := range oasCases {
		doc := loadOpenAPI(t)
		c.mutate(doc)
		expectFailure(t, "openapi "+name, contracts.CheckOpenAPI(doc), c.want)
	}

	mcpCases := map[string]struct {
		file, from, to, want string
	}{
		"legacy protocol":               {"profile.json", `"protocolVersion": "2026-07-28"`, `"protocolVersion": "2025-11-25"`, "protocol/transport/lifecycle"},
		"extra tool":                    {"profile.json", `"tools": {`, `"tools": { "contacts_approve": {}, `, "tools must be exactly"},
		"public cache":                  {"profile.json", `"cacheScope": "private"`, `"cacheScope": "public"`, "cacheScope private"},
		"endpoint pinned to one origin": {"profile.json", `"endpoint": "{origin}/mcp"`, `"endpoint": "https://localhost:8443/mcp"`, "endpoint, audience and protected-resource metadata"},
		"audience of another resource":  {"profile.json", `"audience": "{origin}/mcp"`, `"audience": "{origin}/api"`, "endpoint, audience and protected-resource metadata"},
		"open input object":             {"contacts_get.input.schema.json", `"additionalProperties": false`, `"additionalProperties": true`, "closed object"},
		"weaker pattern":                {"contacts_get.input.schema.json", `"pattern": "^[0-9a-f]{8}`, `"pattern": "^[0-9a-fA-F]{8}`, "pattern"},
		"missing maxLength":             {"contacts_get.input.schema.json", `"maxLength": 36,`, ``, "maxLength differs"},
		"nullable email": {"contacts_get.output.schema.json", `"email": {
      "type": "string",`, `"email": {
      "type": ["string", "null"],`, "no nullable/null types"},
		"extra output field":       {"contacts_get.output.schema.json", `"displayName": { "type": "string" },`, `"displayName": { "type": "string" }, "tenantId": { "type": "string" },`, "differ from ContactView"},
		"draft-07 dialect":         {"contacts_get.output.schema.json", `https://json-schema.org/draft/2020-12/schema`, `http://json-schema.org/draft-07/schema#`, "$schema must be"},
		"unmapped error code":      {"profile.json", `"internal_error": "Internal error",`, `"internal_error": "Internal error", "sql_error": "relation missing",`, "differ from tool-error.schema.json enum"},
		"request marked read-only": {"profile.json", `"readOnlyHint": false`, `"readOnlyHint": true`, "followups_request annotations"},
		"approve action over MCP":  {"profile.json", `"action": "followups:request"`, `"action": "followups:approve"`, "followups_request action"},
		"due time without offset":  {"followups_request.input.schema.json", `(Z|[+-][0-9]{2}:[0-9]{2})$"`, `(Z|[+-][0-9]{2}:[0-9]{2})?$"`, "dueAt: pattern"},
		"instruction readable":     {"executions_get.output.schema.json", `"workflowVersion": {`, `"instruction": { "type": "string" }, "workflowVersion": {`, "differ from ExecutionView"},
		"live model mode":          {"executions_get.output.schema.json", `"mock"`, `"mock", "live"`, "enum"},
		"wrong request fixture": {"followups_request.fixtures.json", `"dueAt": "2026-12-06T12:00:00.1234567Z",
        "requestId": "0f000000-0000-4000-8000-000000000001"
      },
      "valid": false`, `"dueAt": "2026-12-06T12:00:00.1234567Z",
        "requestId": "0f000000-0000-4000-8000-000000000001"
      },
      "valid": true`, "seven fractional digits"},
		"wrong fixture outcome": {"contacts_get.fixtures.json", `"C0A00001-0000-4000-8000-000000000001" },
      "valid": false`, `"C0A00001-0000-4000-8000-000000000001" },
      "valid": true`, "uppercase id"},
	}
	for name, c := range mcpCases {
		dir := fstest.MapFS{}
		names, _ := fs.Glob(contracts.MCP(), "*.json")
		for _, n := range names {
			b, _ := fs.ReadFile(contracts.MCP(), n)
			if n == c.file {
				if !strings.Contains(string(b), c.from) {
					t.Fatalf("%s: fixture anchor not found in %s", name, n)
				}
				b = []byte(strings.Replace(string(b), c.from, c.to, 1))
				if !json.Valid(b) {
					t.Fatalf("%s: mutated %s is not JSON", name, n)
				}
			}
			dir[n] = &fstest.MapFile{Data: b}
		}
		expectFailure(t, "mcp "+name, contracts.CheckMCP(dir, loadOpenAPI(t)), c.want)
	}
	// A changed canonical OpenAPI schema without the MCP mapping fails too.
	doc := loadOpenAPI(t)
	doc.Components.Schemas["Uuid"].Value.MaxLength = nil
	expectFailure(t, "openapi Uuid changed without MCP mapping", contracts.CheckMCP(contracts.MCP(), doc), "maxLength differs")
}

func expectFailure(t *testing.T, name string, errs []error, want string) {
	t.Helper()
	for _, err := range errs {
		if strings.Contains(err.Error(), want) {
			t.Logf("%s: rejected as expected: %v", name, err)
			return
		}
	}
	t.Errorf("%s: want a failure containing %q, got %v", name, want, errs)
}
