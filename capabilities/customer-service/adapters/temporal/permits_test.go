package temporal

import (
	"context"
	"errors"
	"testing"

	enumspb "go.temporal.io/api/enums/v1"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
)

// permitWorker serves one permit case and records the resolutions the
// store was asked to apply.
type permitWorker struct {
	fakeWorker
	c          customerservice.PermitCase
	caseErr    error
	got        []customerservice.PermitResolution
	resolveOut string
	resolveErr error
}

func (w *permitWorker) LivePermitCase(_ context.Context, id string) (customerservice.PermitCase, error) {
	if w.caseErr != nil || id != testExec {
		return customerservice.PermitCase{}, errors.Join(w.caseErr, customerservice.ErrExecutionNotFound)
	}
	return w.c, nil
}

func (w *permitWorker) ResolveLivePermit(_ context.Context, r customerservice.PermitResolution) (string, error) {
	w.got = append(w.got, r)
	return w.resolveOut, w.resolveErr
}

// fakeRetirement answers per process; checked counts the questions.
type fakeRetirement struct {
	facts   map[string]customerservice.RetirementFact
	err     error
	checked int
}

func (f *fakeRetirement) Check(_ context.Context, d customerservice.Dispatch) (customerservice.RetirementFact, error) {
	f.checked++
	if f.err != nil {
		return customerservice.RetirementFact{}, f.err
	}
	return f.facts[d.Process], nil
}

const permitProcess = "0123456789ab/41/9000"

// permitFixture is an uncertain permit of a failed execution whose closed
// run is bound and whose one confirmed dispatch has no completion: the
// required resolution is provider_evidence.
func permitFixture(t *testing.T) (*permitWorker, *fakeEngine, *fakeRetirement, Recovery) {
	t.Helper()
	in := input()
	w := &permitWorker{resolveOut: "released"}
	w.c = customerservice.PermitCase{Permit: &ports.LivePermit{Generation: 7, State: "uncertain", ExecutionID: testExec},
		TenantID: in.Ref.TenantID, ExecutionState: customerservice.StateFailed, SubjectID: in.Ref.SubjectID,
		RequestHash: "sha256:test", WorkflowID: in.WorkflowID, WorkflowRunID: "run-1", Bound: true,
		Dispatches: []customerservice.Dispatch{{Ordinal: 1, State: "unknown", Tracked: true, Process: permitProcess,
			Completion: ports.CompletionNone}}}
	e := &fakeEngine{desc: describe(t, WorkflowType, queue, "sha256:test", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED), runID: "run-1"}
	r := &fakeRetirement{facts: map[string]customerservice.RetirementFact{
		permitProcess: {Process: permitProcess, Retired: true, Source: "docker_inspect", Detail: "absent"}}}
	return w, e, r, Recovery{Engine: e, Worker: w, TaskQueue: queue}
}

func permitRequest() PermitRequest {
	return PermitRequest{ExecutionID: testExec, Generation: 7, Resolution: ports.ResolutionProviderEvidence,
		EvidenceRef: "ticket:provider/42", Note: "provider usage export reviewed", Actor: "operator"}
}

// RDV2-WS-P05-CORRECTIONS F04: every precondition is checked before the
// store is asked; each refusal is bounded, returns ErrRefused and changes
// nothing; a store refusal keeps its finding; only a fully verified case
// reaches the store, with the verified engine status and retirement facts.
func TestResolvePermitPreconditions(t *testing.T) {
	ctx := context.Background()
	refused := func(name string, w *permitWorker, rc Recovery, rq PermitRequest, r Retirement, finding string) PermitOutcome {
		t.Helper()
		o, err := rc.ResolvePermit(ctx, rq, r)
		if !errors.Is(err, ErrRefused) || o.Outcome != "refused" || o.Finding != finding || len(w.got) != 0 {
			t.Errorf("%s: outcome %+v err %v store calls %d, want refused %s", name, o, err, len(w.got), finding)
		}
		return o
	}

	w, _, r, rc := permitFixture(t)
	w.caseErr = customerservice.ErrExecutionNotFound
	refused("absent", w, rc, permitRequest(), r, "execution_absent")

	w, _, r, rc = permitFixture(t)
	w.c.Bound = false
	refused("binding", w, rc, permitRequest(), r, "binding_mismatch")

	w, _, r, rc = permitFixture(t)
	w.c.Permit = nil
	refused("no permit", w, rc, permitRequest(), r, "no_permit")

	w, _, r, rc = permitFixture(t)
	rq := permitRequest()
	rq.Generation = 8
	refused("later generation", w, rc, rq, r, "generation_mismatch")

	w, _, r, rc = permitFixture(t)
	w.c.ExecutionState = customerservice.StateAwaiting
	refused("open execution", w, rc, permitRequest(), r, "execution_open")

	w, _, r, rc = permitFixture(t)
	w.c.WorkflowRunID = ""
	refused("no run", w, rc, permitRequest(), r, "no_run")

	// The engine evidence must be this execution's own run: a foreign
	// memo, a different run or an unreachable engine is not evidence.
	w, e, r, rc := permitFixture(t)
	e.desc = describe(t, WorkflowType, queue, "sha256:other", enumspb.WORKFLOW_EXECUTION_STATUS_FAILED)
	refused("foreign run", w, rc, permitRequest(), r, "engine_unverified")
	w, e, r, rc = permitFixture(t)
	e.runID = "run-2"
	refused("other run", w, rc, permitRequest(), r, "engine_unverified")
	w, e, r, rc = permitFixture(t)
	e.descErr = errors.New("engine unavailable")
	refused("engine down", w, rc, permitRequest(), r, "engine_unverified")

	// A running or paused run can still dispatch; so can an unknown status.
	for _, st := range []enumspb.WorkflowExecutionStatus{enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING,
		enumspb.WORKFLOW_EXECUTION_STATUS_PAUSED, enumspb.WorkflowExecutionStatus(99)} {
		w, e, r, rc = permitFixture(t)
		e.desc = describe(t, WorkflowType, queue, "sha256:test", st)
		refused(st.String(), w, rc, permitRequest(), r, "engine_open")
	}

	// An attempt reserved before dispatch identities existed may have been
	// sent by any process: no resolution is offered.
	w, _, r, rc = permitFixture(t)
	w.c.Dispatches = append(w.c.Dispatches, customerservice.Dispatch{Ordinal: 2, State: "reserved"})
	refused("untracked", w, rc, permitRequest(), r, "dispatch_untracked")

	// Retirement must be proven for the exact process; a paused process,
	// an unanswerable check or a fact about another process is refused.
	w, _, r, rc = permitFixture(t)
	r.err = errors.New("docker unavailable")
	refused("retirement error", w, rc, permitRequest(), r, "retirement_unverified")
	w, _, r, rc = permitFixture(t)
	r.facts[permitProcess] = customerservice.RetirementFact{Process: "0123456789ab/42/9000", Retired: true, Source: "docker_inspect", Detail: "absent"}
	refused("other process", w, rc, permitRequest(), r, "retirement_unverified")
	w, _, r, rc = permitFixture(t)
	r.facts[permitProcess] = customerservice.RetirementFact{Process: permitProcess, Retired: false, Source: "docker_inspect", Detail: "paused"}
	o := refused("paused", w, rc, permitRequest(), r, "dispatch_not_retired")
	if o.Dispatches[0].Retired == nil || *o.Dispatches[0].Retired || o.Dispatches[0].Retirement != "docker_inspect:paused" {
		t.Errorf("paused: dispatch view %+v", o.Dispatches[0])
	}

	// The resolution follows the recorded facts, never the operator's wish.
	for _, res := range []string{ports.ResolutionKnownCompletion, ports.ResolutionRetiredWithoutSend, "simulated_completion", ""} {
		w, _, r, rc = permitFixture(t)
		rq = permitRequest()
		rq.Resolution = res
		refused("resolution "+res, w, rc, rq, r, "resolution_requires_provider_evidence")
	}

	// The store's own refusal keeps its bounded finding.
	w, _, r, rc = permitFixture(t)
	w.resolveOut, w.resolveErr = "", domain.Refuse("evidence_ref_required")
	o, err := rc.ResolvePermit(ctx, permitRequest(), r)
	if !errors.Is(err, ErrRefused) || o.Finding != "evidence_ref_required" || len(w.got) != 1 {
		t.Errorf("store refusal: %+v %v calls %d", o, err, len(w.got))
	}
	// A store failure is an error, not a refusal.
	w, _, r, rc = permitFixture(t)
	w.resolveOut, w.resolveErr = "", errors.New("database unavailable")
	if o, err := rc.ResolvePermit(ctx, permitRequest(), r); err == nil || errors.Is(err, ErrRefused) || o.Outcome == "released" {
		t.Errorf("store failure: %+v %v", o, err)
	}

	// Positive: the verified case reaches the store once, with the engine
	// status and the retirement facts the procedure checked.
	w, _, r, rc = permitFixture(t)
	o, err = rc.ResolvePermit(ctx, permitRequest(), r)
	if err != nil || o.Outcome != "released" || o.Permit != "released" || len(w.got) != 1 || r.checked != 1 {
		t.Fatalf("verified case: %+v %v calls %d checks %d", o, err, len(w.got), r.checked)
	}
	g := w.got[0]
	if g.ExecutionID != testExec || g.Generation != 7 || g.WorkflowRunID != "run-1" || g.EngineStatus != "WORKFLOW_EXECUTION_STATUS_FAILED" ||
		g.Resolution != ports.ResolutionProviderEvidence || g.EvidenceRef != "ticket:provider/42" ||
		len(g.Retired) != 1 || g.Retired[0] != r.facts[permitProcess] {
		t.Errorf("store request: %+v", g)
	}
	// An identical repeat is reported as already resolved by the store.
	w.resolveOut = "already_resolved"
	if o, err := rc.ResolvePermit(ctx, permitRequest(), r); err != nil || o.Outcome != "already_resolved" {
		t.Errorf("repeat: %+v %v", o, err)
	}

	// No confirmed dispatch: nothing to retire, retired_without_send only.
	w, _, r, rc = permitFixture(t)
	w.c.Dispatches = []customerservice.Dispatch{{Ordinal: 1, State: "failed", Tracked: true, Completion: ports.CompletionNone}}
	rq = permitRequest()
	rq.Resolution, rq.EvidenceRef = ports.ResolutionRetiredWithoutSend, ""
	if o, err := rc.ResolvePermit(ctx, rq, r); err != nil || o.Outcome != "released" || r.checked != 0 || len(w.got[0].Retired) != 0 {
		t.Errorf("retired without send: %+v %v checks %d", o, err, r.checked)
	}

	// A held permit is not checked here; the store refuses it.
	w, _, r, rc = permitFixture(t)
	w.c.Permit.State, w.c.ExecutionState = "held", customerservice.StateAwaiting
	w.resolveOut, w.resolveErr = "", domain.Refuse("permit_not_uncertain")
	if o, err := rc.ResolvePermit(ctx, permitRequest(), r); !errors.Is(err, ErrRefused) || o.Finding != "permit_not_uncertain" || r.checked != 0 {
		t.Errorf("held permit: %+v %v", o, err)
	}
}
