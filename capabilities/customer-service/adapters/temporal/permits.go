package temporal

import (
	"context"
	"errors"
	"time"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// RDV2-WS-P05-CORRECTIONS F04: the narrow, evidence-bound operator
// procedure for an uncertain live permit. It verifies the binding,
// environment, execution, generation and the execution's own engine run,
// requires a terminal execution and a closed run, proves every process that
// confirmed a dispatch retired (Retirement) and lets the store decide the
// completion evidence. There is no force option and no public surface.

// Retirement proves that the process which confirmed a dispatch can no
// longer send: it is gone, or was replaced after the confirmation. A paused
// or merely idle process is not retired; deadline expiry proves nothing.
type Retirement interface {
	Check(ctx context.Context, d customerservice.Dispatch) (customerservice.RetirementFact, error)
}

// PermitRequest is the operator's resolution of one uncertain permit.
type PermitRequest struct {
	ExecutionID string
	Generation  int64
	Resolution  string
	EvidenceRef string
	Note, Actor string
}

// PermitDispatch is the identifier-only view of one model attempt.
type PermitDispatch struct {
	Ordinal     int        `json:"ordinal"`
	State       string     `json:"state"`
	Tracked     bool       `json:"tracked"`
	Process     string     `json:"process,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	Deadline    time.Time  `json:"deadline"`
	Completion  string     `json:"completion"`
	Retired     *bool      `json:"retired,omitempty"`
	Retirement  string     `json:"retirement,omitempty"`
}

// PermitOutcome is the bounded report of the read or the resolution.
type PermitOutcome struct {
	ExecutionID   string           `json:"executionId"`
	Generation    int64            `json:"generation,omitempty"`
	Permit        string           `json:"permit,omitempty"`
	State         string           `json:"state,omitempty"`
	WorkflowRunID string           `json:"workflowRunId,omitempty"`
	Engine        string           `json:"engine"`
	Dispatches    []PermitDispatch `json:"dispatches,omitempty"`
	Required      string           `json:"requiredResolution,omitempty"`
	Resolution    string           `json:"resolution,omitempty"`
	Finding       string           `json:"finding,omitempty"`
	Outcome       string           `json:"outcome"`
}

// PermitCase reports the permit, the engine evidence and the attempts of
// one execution (read-only; the engine is described when a run is bound).
func (rc Recovery) PermitCase(ctx context.Context, executionID string) (PermitOutcome, error) {
	o, _, _, err := rc.permitCase(ctx, executionID)
	if err == nil {
		o.Outcome = "read"
	}
	return o, err
}

func (rc Recovery) permitCase(ctx context.Context, executionID string) (PermitOutcome, customerservice.PermitCase, Run, error) {
	o := PermitOutcome{ExecutionID: executionID, Engine: "unchecked"}
	c, err := rc.Worker.LivePermitCase(ctx, executionID)
	if errors.Is(err, customerservice.ErrExecutionNotFound) {
		o.Outcome, o.Finding = "refused", "execution_absent"
		return o, c, Run{}, ErrRefused
	}
	if err != nil {
		return o, c, Run{}, err
	}
	o.State, o.WorkflowRunID, o.Required = c.ExecutionState, c.WorkflowRunID, c.RequiredResolution()
	if c.Permit != nil {
		o.Generation, o.Permit, o.Resolution = c.Permit.Generation, c.Permit.State, c.Permit.Resolution
	}
	for _, d := range c.Dispatches {
		o.Dispatches = append(o.Dispatches, PermitDispatch{Ordinal: d.Ordinal, State: d.State, Tracked: d.Tracked, Process: d.Process,
			ConfirmedAt: d.ConfirmedAt, Deadline: d.Deadline, Completion: d.Completion})
	}
	var run Run
	if c.WorkflowRunID != "" {
		run, err = verifyRun(ctx, rc.Engine, rc.TaskQueue, c.WorkflowID, c.RequestHash, c.WorkflowRunID)
		o.Engine = engineText(run, err)
	}
	return o, c, run, nil
}

// ResolvePermit verifies every precondition, then asks the store to
// release the permit with the verified facts. A refusal changes nothing and
// returns ErrRefused with a bounded finding; an identical repeat of an
// accepted resolution is reported as already_resolved.
func (rc Recovery) ResolvePermit(ctx context.Context, rq PermitRequest, retire Retirement) (PermitOutcome, error) {
	o, c, run, err := rc.permitCase(ctx, rq.ExecutionID)
	if err != nil {
		return o, err
	}
	refuse := func(finding string) (PermitOutcome, error) {
		o.Outcome, o.Finding = "refused", finding
		return o, ErrRefused
	}
	switch {
	case !c.Bound:
		return refuse("binding_mismatch")
	case c.Permit == nil:
		return refuse("no_permit")
	case c.Permit.Generation != rq.Generation:
		return refuse("generation_mismatch")
	}
	var facts []customerservice.RetirementFact
	if c.Permit.State == "uncertain" {
		switch {
		case !customerservice.Terminal(c.ExecutionState):
			return refuse("execution_open")
		case c.WorkflowRunID == "":
			return refuse("no_run")
		case o.Engine == "mismatched" || o.Engine == "not_found" || o.Engine == "unavailable":
			return refuse("engine_unverified")
		case !Closed(run.Status):
			return refuse("engine_open")
		case o.Required == "":
			return refuse("dispatch_untracked")
		}
		for i, d := range c.Dispatches {
			if d.Process == "" {
				continue
			}
			f, err := retire.Check(ctx, d)
			if err != nil {
				return refuse("retirement_unverified")
			}
			if f.Process != d.Process {
				return refuse("retirement_unverified")
			}
			retired := f.Retired
			o.Dispatches[i].Retired, o.Dispatches[i].Retirement = &retired, f.Source+":"+f.Detail
			if !f.Retired {
				return refuse("dispatch_not_retired")
			}
			facts = append(facts, f)
		}
		if rq.Resolution != o.Required {
			return refuse("resolution_requires_" + o.Required)
		}
	}
	out, err := rc.Worker.ResolveLivePermit(ctx, customerservice.PermitResolution{ExecutionID: rq.ExecutionID, Generation: rq.Generation,
		WorkflowRunID: c.WorkflowRunID, EngineStatus: o.Engine, Resolution: rq.Resolution, Retired: facts, EvidenceRef: rq.EvidenceRef,
		Note: rq.Note, Actor: rq.Actor})
	if f := customerservice.PermitFinding(err); f != "" {
		return refuse(f)
	}
	if err != nil {
		return o, err
	}
	o.Outcome, o.Permit, o.Resolution = out, "released", rq.Resolution
	return o, nil
}
