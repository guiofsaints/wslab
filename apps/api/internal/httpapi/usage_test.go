package httpapi

import (
	"context"
	"net/http"
	"testing"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// GetUsage of the stub: the execution ID's last two digits choose the
// error, as for the commands.
func (s *journeyStub) GetUsage(_ context.Context, _ customerservice.AuthContext, f customerservice.UsageFilter) (customerservice.UsageSummary, error) {
	s.calls.Add(1)
	if f.ExecutionID != "" {
		if err := stubErrors[f.ExecutionID[len(f.ExecutionID)-2:]]; err != nil {
			return customerservice.UsageSummary{}, err
		}
	}
	out := 7
	return customerservice.UsageSummary{EnvironmentID: "local-test", TenantID: tenantB, Executions: []customerservice.UsageExecution{{
		UsageExecution: ports.UsageExecution{ExecutionID: execID, State: "awaiting_approval", ModelMode: "mock", Provider: "mock-followup@1",
			Attempts: []ports.UsageAttempt{{Kind: "model", Ordinal: 1, Outcome: "succeeded", QuantitySource: "synthetic", ReservedOut: 512,
				Output: &out, CostStatus: "not_applicable"}, {Kind: "model", Ordinal: 2, Outcome: "unknown", QuantitySource: "not_reported",
				ReservedOut: 512, CostStatus: "unknown"}}},
		Cost: customerservice.UsageCost{Status: "not_applicable"}}},
		Totals: []customerservice.UsageTotal{{ModelMode: "mock", Executions: 1, ModelAttempts: 2, UnreportedAttempts: 1,
			Cost: customerservice.UsageCost{Status: "not_applicable"}}}}, nil
}

// P05-A18 (HTTP boundary): mapping keeps unknown quantities absent, errors
// follow the shared problem codes, and malformed filters never reach the
// capability.
func TestUsageHTTP(t *testing.T) {
	h, stub := journeyRouter(t)
	auth := bearer("tok-op-a")
	rec, body := send(h, http.MethodGet, "/api/v1/usage?executionId="+execID, "", auth)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("usage: %d %v", rec.Code, body)
	}
	ex := body["executions"].([]any)[0].(map[string]any)
	atts := ex["attempts"].([]any)
	first, second := atts[0].(map[string]any), atts[1].(map[string]any)
	if first["outputUnits"] != float64(7) || second["outputUnits"] != nil || second["inputUnits"] != nil || second["amountMicros"] != nil ||
		second["costStatus"] != "unknown" || ex["modelId"] != nil {
		t.Fatalf("unknown values must stay absent: %v", ex)
	}
	for suffix, want := range map[string]struct {
		status int
		code   string
	}{
		"f0": {403, "action_forbidden"}, "e1": {404, "execution_not_found"}, "b0": {400, "invalid_request"}, "ff": {503, "service_unavailable"},
	} {
		rec, body := send(h, http.MethodGet, "/api/v1/usage?executionId=e0000000-0000-4000-8000-0000000000"+suffix, "", auth)
		if rec.Code != want.status || body["code"] != want.code {
			t.Errorf("usage %s: %d %v", suffix, rec.Code, body)
		}
	}
	before := stub.calls.Load()
	for name, q := range map[string]string{
		"bad uuid":  "?executionId=nope",
		"bad time":  "?from=yesterday&to=today",
		"limit 0":   "?executionId=" + execID + "&limit=0",
		"limit 201": "?executionId=" + execID + "&limit=201",
	} {
		if rec, _ := send(h, http.MethodGet, "/api/v1/usage"+q, "", auth); rec.Code != 400 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if rec, _ := send(h, http.MethodGet, "/api/v1/usage?executionId="+execID, "", nil); rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
	if stub.calls.Load() != before {
		t.Fatalf("boundary failures reached the capability %d times", stub.calls.Load()-before)
	}
	if rec, _ := send(h, http.MethodPost, "/api/v1/usage", "", nil); rec.Code != 405 || rec.Header().Get("Allow") != "GET" {
		t.Fatalf("POST usage: %d %q", rec.Code, rec.Header().Get("Allow"))
	}
}
