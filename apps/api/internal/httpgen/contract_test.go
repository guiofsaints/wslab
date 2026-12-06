// Package httpgen_test validates the canonical HTTP contract and its agreement
// with the generated server and the readiness port.
package httpgen_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	"github.com/guiofsaints/rdv2-lab/contracts"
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

// The profile rules (version, operation set, per-operation security, media
// types, closed objects) live in the contracts package so `make
// check-contracts` can also prove they reject representative violations.
func TestContractProfile(t *testing.T) {
	for _, err := range contracts.CheckOpenAPI(load(t)) {
		t.Error(err)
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
