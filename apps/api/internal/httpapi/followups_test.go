package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/internal/platform/readiness"
)

const execID = "e0000000-0000-4000-8000-000000000001"

// journeyStub replaces the journey operations; errors are chosen by the
// last hex digits of the request identifier. Policy itself is covered by
// the capability and the PostgreSQL integration suite.
type journeyStub struct {
	customerservice.Service
	calls atomic.Int64
}

var stubErrors = map[string]error{
	"01": nil,
	"c0": customerservice.ErrIdempotencyConflict,
	"c1": customerservice.ErrDecisionConflict,
	"c2": customerservice.ErrRevisionConflict,
	"c3": customerservice.ErrApprovalExpired,
	"c4": customerservice.ErrNotAwaitingDecision,
	"d0": customerservice.ErrDueAtOutOfRange,
	"f0": customerservice.ErrActionForbidden,
	"f1": customerservice.ErrApprovalClient,
	"e0": customerservice.ErrContactNotFound,
	"e1": customerservice.ErrExecutionNotFound,
	"b0": customerservice.ErrInvalidInput,
	"ff": errors.New("pq: secret sql detail"),
}

func (s *journeyStub) result(requestID string) (customerservice.ExecutionAccepted, error) {
	s.calls.Add(1)
	if err := stubErrors[requestID[len(requestID)-2:]]; err != nil {
		return customerservice.ExecutionAccepted{}, err
	}
	return customerservice.ExecutionAccepted{ExecutionID: execID, State: "requested", StatusURL: "/api/v1/executions/" + execID}, nil
}

func (s *journeyStub) RequestFollowup(_ context.Context, _ customerservice.AuthContext, r customerservice.FollowupRequest) (customerservice.ExecutionAccepted, error) {
	return s.result(r.RequestID)
}

func (s *journeyStub) DecideFollowup(_ context.Context, _ customerservice.AuthContext, d customerservice.FollowupDecision) (customerservice.ExecutionAccepted, error) {
	return s.result(d.RequestID)
}

func (s *journeyStub) GetExecution(_ context.Context, _ customerservice.AuthContext, id string) (customerservice.ExecutionView, error) {
	s.calls.Add(1)
	if id != execID {
		return customerservice.ExecutionView{}, customerservice.ErrExecutionNotFound
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	return customerservice.ExecutionView{ExecutionID: id, EnvironmentID: "local-test", ContactID: contactAOther, State: "awaiting_approval",
		DueAt: now, CreatedAt: now, AllowedActions: []string{"approve", "reject"}, AgentDefinition: "followup-assistant@1", ModelMode: "mock",
		Provider: "mock-followup@1", WorkflowVersion: "FollowupWorkflow@1"}, nil
}

func journeyRouter(t *testing.T) (http.Handler, *journeyStub) {
	t.Helper()
	id := testIdentity()
	stub := &journeyStub{Service: id.Contacts}
	id.Contacts = stub
	h, err := NewRouter(&Server{Readiness: fakeReadiness{readiness.Result{Ready: true}}, Verifier: fakeVerifier{}, Identity: id},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return h, stub
}

func send(h http.Handler, method, path, body string, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func followupBody(requestID, instruction string) string {
	b, _ := json.Marshal(httpgen.FollowupRequest{ContactId: contactAOther, Instruction: instruction, DueAt: "2026-12-06T12:00:00Z", RequestId: requestID})
	return string(b)
}

func key(suffix string) string { return "0f000000-0000-4000-8000-0000000000" + suffix }

func TestFollowupCommandsHTTP(t *testing.T) {
	h, stub := journeyRouter(t)
	auth := bearer("tok-op-a")

	rec, body := send(h, http.MethodPost, "/api/v1/followups", followupBody(key("01"), "Olá ✓"), auth)
	if rec.Code != 202 || rec.Header().Get("Location") != "/api/v1/executions/"+execID || body["executionId"] != execID ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("accepted: %d %v %v", rec.Code, rec.Header(), body)
	}
	for suffix, want := range map[string]struct {
		status int
		code   string
	}{
		"c0": {409, "idempotency_conflict"}, "d0": {422, "due_at_out_of_range"}, "f0": {403, "action_forbidden"},
		"e0": {404, "contact_not_found"}, "b0": {400, "invalid_request"}, "ff": {503, "service_unavailable"},
	} {
		rec, body := send(h, http.MethodPost, "/api/v1/followups", followupBody(key(suffix), "x"), auth)
		if rec.Code != want.status || body["code"] != want.code || strings.Contains(rec.Body.String(), "sql") {
			t.Errorf("request %s: %d %v", suffix, rec.Code, body)
		}
	}
	decide := func(suffix string) (*httptest.ResponseRecorder, map[string]any) {
		return send(h, http.MethodPost, "/api/v1/executions/"+execID+"/decision",
			`{"proposalRevision":1,"decision":"approve","requestId":"`+key(suffix)+`"}`, auth)
	}
	if rec, _ := decide("01"); rec.Code != 202 || rec.Header().Get("Location") == "" {
		t.Fatalf("decision accepted: %d", rec.Code)
	}
	for suffix, want := range map[string]struct {
		status int
		code   string
	}{
		"c1": {409, "decision_conflict"}, "c2": {409, "revision_conflict"}, "c3": {409, "approval_expired"},
		"c4": {409, "execution_not_awaiting_decision"}, "f1": {403, "approval_client_required"}, "e1": {404, "execution_not_found"},
	} {
		if rec, body := decide(suffix); rec.Code != want.status || body["code"] != want.code {
			t.Errorf("decision %s: %d %v", suffix, rec.Code, body)
		}
	}
	rec, body = send(h, http.MethodGet, "/api/v1/executions/"+execID, "", auth)
	if rec.Code != 200 || body["state"] != "awaiting_approval" || body["instruction"] != nil {
		t.Fatalf("view: %d %v", rec.Code, body)
	}
	if rec, body := send(h, http.MethodGet, "/api/v1/executions/e0000000-0000-4000-8000-000000000009", "", auth); rec.Code != 404 || body["code"] != "execution_not_found" {
		t.Fatalf("absent: %d %v", rec.Code, body)
	}

	// Boundary failures never reach the capability.
	before := stub.calls.Load()
	for name, c := range map[string]struct {
		method, path, body string
		hdr                map[string]string
		status             int
	}{
		"no token":          {http.MethodPost, "/api/v1/followups", followupBody(key("01"), "x"), nil, 401},
		"extra field":       {http.MethodPost, "/api/v1/followups", `{"contactId":"` + contactAOther + `","instruction":"x","dueAt":"2026-12-06T12:00:00Z","requestId":"` + key("01") + `","tenantId":"` + tenantB + `"}`, auth, 400},
		"seven digits":      {http.MethodPost, "/api/v1/followups", strings.Replace(followupBody(key("01"), "x"), "00Z", "00.1234567Z", 1), auth, 400},
		"invalid UTF-8":     {http.MethodPost, "/api/v1/followups", `{"contactId":"` + contactAOther + `","instruction":"bad ` + "\xff" + `","dueAt":"2026-12-06T12:00:00Z","requestId":"` + key("01") + `"}`, auth, 400},
		"oversized body":    {http.MethodPost, "/api/v1/followups", followupBody(key("01"), strings.Repeat("a", MaxBodyBytes)), auth, 400},
		"empty instruction": {http.MethodPost, "/api/v1/followups", followupBody(key("01"), ""), auth, 400},
		"bad decision":      {http.MethodPost, "/api/v1/executions/" + execID + "/decision", `{"proposalRevision":1,"decision":"maybe","requestId":"` + key("01") + `"}`, auth, 400},
		"revision zero":     {http.MethodPost, "/api/v1/executions/" + execID + "/decision", `{"proposalRevision":0,"decision":"approve","requestId":"` + key("01") + `"}`, auth, 400},
	} {
		if rec, _ := send(h, c.method, c.path, c.body, c.hdr); rec.Code != c.status {
			t.Errorf("%s: %d, want %d", name, rec.Code, c.status)
		}
	}
	if stub.calls.Load() != before {
		t.Fatalf("boundary failures reached the capability %d times", stub.calls.Load()-before)
	}
}

func TestMethodNotAllowedNamesThePathMethod(t *testing.T) {
	h, _ := journeyRouter(t)
	for path, allow := range map[string]string{
		"/api/v1/followups":                          "POST",
		"/api/v1/executions/" + execID + "/decision": "POST",
		"/api/v1/executions/" + execID:               "GET",
		"/version":                                   "GET",
	} {
		method := http.MethodGet
		if allow == "GET" {
			method = http.MethodPost
		}
		rec, body := send(h, method, path, "", nil)
		if rec.Code != 405 || rec.Header().Get("Allow") != allow || body["code"] != "method_not_allowed" {
			t.Errorf("%s %s: %d Allow=%q", method, path, rec.Code, rec.Header().Get("Allow"))
		}
	}
}
