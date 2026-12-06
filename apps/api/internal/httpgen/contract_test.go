// Package httpgen_test validates the canonical HTTP contract and its agreement
// with the generated server and the readiness port.
package httpgen_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

const specPath = "../../../../contracts/http/openapi.yaml"

func load(t *testing.T) *openapi3.T {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("contract invalid: %v", err)
	}
	return doc
}

func TestContractProfile(t *testing.T) {
	doc := load(t)
	if doc.OpenAPI != "3.0.3" {
		t.Fatalf("openapi %q: the P01 profile is 3.0.3 (owner decision 2026-12-05)", doc.OpenAPI)
	}
	if doc.Info.Version == "" {
		t.Fatal("info.version is the contract version and must be set")
	}
	// P01 operational endpoints plus the P02 identity and first capability
	// operations. Anything else is out of scope until a later prompt.
	want := []string{"/api/v1/auth/config", "/api/v1/contacts/{contactId}", "/api/v1/me", "/health/live", "/health/ready", "/version"}
	// Only these operations are public; every other operation must require
	// the bearer scheme (no global default that could silently cover them).
	public := map[string]bool{"/api/v1/auth/config": true, "/health/live": true, "/health/ready": true, "/version": true}
	if len(doc.Security) != 0 {
		t.Error("no global security default: each operation declares its own requirement")
	}
	if ss := doc.Components.SecuritySchemes["bearerAuth"]; ss == nil || ss.Value.Type != "http" || ss.Value.Scheme != "bearer" {
		t.Error("components.securitySchemes.bearerAuth must be an http bearer scheme")
	}
	var got []string
	for path, item := range doc.Paths.Map() {
		got = append(got, path)
		for method, op := range item.Operations() {
			if method != http.MethodGet {
				t.Errorf("%s %s: P01/P02 expose read-only endpoints only", method, path)
			}
			bearer := op.Security != nil && len(*op.Security) == 1 && len((*op.Security)[0]["bearerAuth"]) == 0 && (*op.Security)[0]["bearerAuth"] != nil
			if public[path] {
				if path == "/api/v1/auth/config" && (op.Security == nil || len(*op.Security) != 0) {
					t.Errorf("%s %s: must declare security: [] explicitly", method, path)
				}
				if op.Security != nil && len(*op.Security) != 0 {
					t.Errorf("%s %s: public operation must not require credentials", method, path)
				}
			} else {
				if !bearer {
					t.Errorf("%s %s: protected operation must require exactly bearerAuth", method, path)
				}
				for _, code := range []string{"401", "503"} {
					if op.Responses.Value(code) == nil {
						t.Errorf("%s %s: protected operation must document %s", method, path, code)
					}
				}
			}
			if op.OperationID == "" {
				t.Errorf("%s %s: missing operationId", method, path)
			}
			for code, ref := range op.Responses.Map() {
				for ct := range ref.Value.Content {
					isError := code == "default" || strings.HasPrefix(code, "4") || strings.HasPrefix(code, "5")
					if isError && ct != "application/problem+json" {
						t.Errorf("%s %s %s: errors use application/problem+json, got %s", method, path, code, ct)
					}
					if !isError && ct != "application/json" {
						t.Errorf("%s %s %s: unexpected media type %s", method, path, code, ct)
					}
				}
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("paths %v, want %v (other business endpoints are out of P02 scope)", got, want)
	}
	for name, s := range doc.Components.Schemas {
		// Problem stays open: RFC 9457 allows extension members, and
		// NotReadyProblem extends it through allOf.
		if name == "Problem" {
			continue
		}
		if s.Value.Type.Is("object") && (s.Value.AdditionalProperties.Has == nil || *s.Value.AdditionalProperties.Has) {
			t.Errorf("schema %s: objects must set additionalProperties: false", name)
		}
	}
}

func TestEmbeddedSpecMatchesCanonicalFile(t *testing.T) {
	doc := load(t)
	embedded, err := httpgen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	// oapi-codegen capitalizes operationIds in the embedded copy (they become
	// Go identifiers); undo only that before comparing.
	for _, item := range embedded.Paths.Map() {
		for _, op := range item.Operations() {
			op.OperationID = strings.ToLower(op.OperationID[:1]) + op.OperationID[1:]
		}
	}
	a, _ := doc.MarshalJSON()
	b, _ := embedded.MarshalJSON()
	if string(a) != string(b) {
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		t.Logf("first difference at byte %d: file %q embedded %q", i, a[max(0, i-80):min(len(a), i+80)], b[max(0, i-80):min(len(b), i+80)])
		t.Fatal("generated server embeds a stale contract; run `make generate`")
	}
}

func TestReadinessReasonsMatchPort(t *testing.T) {
	doc := load(t)
	var enum []any
	for _, part := range doc.Components.Schemas["NotReadyProblem"].Value.AllOf {
		if r, ok := part.Value.Properties["reason"]; ok {
			enum = r.Value.Enum
		}
	}
	var wire []string
	for _, v := range enum {
		wire = append(wire, v.(string))
	}
	port := []string{
		string(readiness.ReasonDatabaseUnavailable), string(readiness.ReasonSchemaAbsent),
		string(readiness.ReasonSchemaIncompatible), string(readiness.ReasonOwnershipMissing),
		string(readiness.ReasonOwnershipMismatch),
	}
	slices.Sort(wire)
	slices.Sort(port)
	if !slices.Equal(wire, port) {
		t.Fatalf("contract reasons %v != port reasons %v", wire, port)
	}
}
