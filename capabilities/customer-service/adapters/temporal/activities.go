package temporal

import (
	"context"
	"errors"

	"go.temporal.io/sdk/temporal"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// Activities are thin adapters onto the capability's Worker facade. Errors
// carry no driver, SQL or payload text into workflow history.
type Activities struct {
	Worker customerservice.Worker
	// EffectCommitted, when set, runs after the effect, success and audit
	// transaction committed and before the activity result reaches the
	// engine (test barrier of local environments only; nil otherwise).
	EffectCommitted func(ctx context.Context, executionID string)
}

func historyErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, customerservice.ErrNonRetryable):
		return temporal.NewNonRetryableApplicationError("execution reference or state rejected", ErrTypeNonRetryable, nil)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return temporal.NewApplicationError("dependency timeout", "Timeout")
	default:
		return temporal.NewApplicationError("dependency unavailable", "Dependency")
	}
}

// RecordWorkflowRun binds the engine run to the execution once.
func (a *Activities) RecordWorkflowRun(ctx context.Context, ref customerservice.ExecutionRef, workflowID, runID string) error {
	return historyErr(a.Worker.RecordWorkflowRun(ctx, ref, workflowID, runID))
}

// LoadExecution returns the current persisted state.
func (a *Activities) LoadExecution(ctx context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	r, err := a.Worker.LoadExecution(ctx, ref)
	return r, historyErr(err)
}

// PrepareProposal runs the bounded preparation path.
func (a *Activities) PrepareProposal(ctx context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	r, err := a.Worker.PrepareProposal(ctx, ref)
	return r, historyErr(err)
}

// ResolveDecisionOrExpire runs the database arbitration.
func (a *Activities) ResolveDecisionOrExpire(ctx context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	r, err := a.Worker.ResolveDecisionOrExpire(ctx, ref)
	return r, historyErr(err)
}

// CompleteFollowup commits or returns the one effect.
func (a *Activities) CompleteFollowup(ctx context.Context, ref customerservice.ExecutionRef) (customerservice.StepResult, error) {
	r, err := a.Worker.CompleteFollowup(ctx, ref)
	if err == nil && r.State == customerservice.StateSucceeded && a.EffectCommitted != nil {
		a.EffectCommitted(ctx, ref.ExecutionID)
	}
	return r, historyErr(err)
}

// RecordFailure records a guarded safe failure.
func (a *Activities) RecordFailure(ctx context.Context, ref customerservice.ExecutionRef, code string) (customerservice.StepResult, error) {
	r, err := a.Worker.RecordFailure(ctx, ref, code)
	return r, historyErr(err)
}
