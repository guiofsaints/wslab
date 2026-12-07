//go:build integration

package integration

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	commonpb "go.temporal.io/api/common/v1"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	workflowpb "go.temporal.io/api/workflow/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	temporaladapter "github.com/guiofsaints/rdv2-lab/capabilities/customer-service/adapters/temporal"
	"github.com/guiofsaints/rdv2-lab/internal/platform/procid"
)

// RDV2-WS-P05-CORRECTIONS F04 fixtures for the permit-recovery procedure:
// a workflow engine that knows the runs the test binds, and the retirement
// of claimant processes read from /proc (the same PID namespace as the
// claimants). The production procedure reads Docker instead
// (apps/worker/internal/runtime DockerSnapshot); both feed the same
// temporaladapter.Recovery.ResolvePermit and store checks.

const fixtureQueue = "rdv2-main-followups-it"

type engineRun struct {
	runID, hash string
	status      enumspb.WorkflowExecutionStatus
}

// fixtureEngine describes the runs bound by bindRun; anything else is not
// found. Only the describe/list calls of the recovery are served.
type fixtureEngine struct {
	mu   sync.Mutex
	runs map[string]*engineRun
}

func (e *fixtureEngine) ExecuteWorkflow(context.Context, client.StartWorkflowOptions, any, ...any) (client.WorkflowRun, error) {
	return nil, errors.New("fixture engine: not used")
}

func (e *fixtureEngine) SignalWorkflow(context.Context, string, string, string, any) error {
	return errors.New("fixture engine: not used")
}

func (e *fixtureEngine) DescribeWorkflowExecution(_ context.Context, workflowID, runID string) (*workflowservice.DescribeWorkflowExecutionResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.runs[workflowID]
	if r == nil || (runID != "" && runID != r.runID) {
		return nil, serviceerror.NewNotFound("workflow not found")
	}
	p, err := converter.GetDefaultDataConverter().ToPayload(r.hash)
	if err != nil {
		return nil, err
	}
	return &workflowservice.DescribeWorkflowExecutionResponse{WorkflowExecutionInfo: &workflowpb.WorkflowExecutionInfo{
		Execution: &commonpb.WorkflowExecution{WorkflowId: workflowID, RunId: r.runID},
		Type:      &commonpb.WorkflowType{Name: temporaladapter.WorkflowType}, TaskQueue: fixtureQueue, Status: r.status,
		Memo: &commonpb.Memo{Fields: map[string]*commonpb.Payload{"requestHash": p}}}}, nil
}

func (e *fixtureEngine) ListWorkflow(context.Context, *workflowservice.ListWorkflowExecutionsRequest) (*workflowservice.ListWorkflowExecutionsResponse, error) {
	return &workflowservice.ListWorkflowExecutionsResponse{}, nil
}

func (e *fixtureEngine) set(workflowID string, status enumspb.WorkflowExecutionStatus) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runs[workflowID].status = status
}

// bindRun records an engine run for the execution through the dispatcher's
// own operation and registers it with the engine in the given status.
func (f journeyFx) bindRun(t *testing.T, e *fixtureEngine, execID string, status enumspb.WorkflowExecutionStatus) string {
	t.Helper()
	ref := f.ref(t, execID)
	wid := customerservice.WorkflowID(f.env, execID)
	runID := "run-" + execID[:8]
	if err := f.svc.RecordWorkflowRun(context.Background(), ref, wid, runID); err != nil {
		t.Fatal(err)
	}
	e.mu.Lock()
	if e.runs == nil {
		e.runs = map[string]*engineRun{}
	}
	e.runs[wid] = &engineRun{runID: runID, hash: ref.RequestHash, status: status}
	e.mu.Unlock()
	return wid
}

func (f journeyFx) recovery(e *fixtureEngine) temporaladapter.Recovery {
	return temporaladapter.Recovery{Engine: e, Worker: f.svc, TaskQueue: fixtureQueue}
}

// procRetirement is the fixture's machine check: the recorded (PID, start
// time) no longer runs on this host. A stopped (SIGSTOP) process is paused,
// not retired.
type procRetirement struct{}

func (procRetirement) Check(_ context.Context, d customerservice.Dispatch) (customerservice.RetirementFact, error) {
	now := time.Now()
	f := customerservice.RetirementFact{Process: d.Process, Source: "proc_fixture", ObservedAt: &now}
	id, err := procid.Parse(d.Process)
	if err != nil {
		return f, err
	}
	host, err := os.Hostname()
	if err != nil {
		return f, err
	}
	if id.Host != strings.ToLower(host) {
		f.Detail = "foreign_host"
		return f, nil
	}
	start, state, err := procid.State(id.PID)
	switch {
	case errors.Is(err, os.ErrNotExist):
		f.Retired, f.Detail = true, "exited"
	case err != nil:
		return f, err
	case start != id.Start:
		f.Retired, f.Detail = true, "pid_reused"
	case state == "Z" || state == "X":
		f.Retired, f.Detail = true, "exited"
	case state == "T" || state == "t":
		f.Detail = "paused"
	default:
		f.Detail = "running"
	}
	return f, nil
}

// resolve runs the operator procedure with the fixture checks.
func (f journeyFx) resolve(t *testing.T, e *fixtureEngine, execID, resolution, ref string) (temporaladapter.PermitOutcome, error) {
	t.Helper()
	p := f.permitGen(t, execID)
	return f.recovery(e).ResolvePermit(context.Background(), temporaladapter.PermitRequest{ExecutionID: execID, Generation: p,
		Resolution: resolution, EvidenceRef: ref, Note: "operator resolution in the integration fixture", Actor: "it-operator"},
		procRetirement{})
}

func (f journeyFx) permitGen(t *testing.T, execID string) int64 {
	t.Helper()
	var g int64
	if err := f.admin.QueryRow(context.Background(), `SELECT generation FROM rdv2_customer_service.live_permits WHERE execution_id = $1`,
		execID).Scan(&g); err != nil {
		t.Fatalf("permit generation: %v", err)
	}
	return g
}

// refused asserts a refusal with the finding that changed nothing.
func refused(t *testing.T, step string, o temporaladapter.PermitOutcome, err error, finding string) {
	t.Helper()
	if !errors.Is(err, temporaladapter.ErrRefused) || o.Outcome != "refused" || o.Finding != finding {
		t.Fatalf("%s: want refusal %s, got %+v %v", step, finding, o, err)
	}
}

// staleRetirement replays a retirement observation made before the permit
// became uncertain (for example a snapshot kept from an earlier case).
type staleRetirement struct{ at time.Time }

func (s staleRetirement) Check(ctx context.Context, d customerservice.Dispatch) (customerservice.RetirementFact, error) {
	f, err := procRetirement{}.Check(ctx, d)
	f.ObservedAt = &s.at
	return f, err
}
