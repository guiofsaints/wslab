package temporal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

const (
	testEnv  = "local-test"
	testExec = "e0000000-0000-4000-8000-000000000001"
)

func input() customerservice.StartPayload {
	ref := customerservice.ExecutionRef{EnvironmentID: testEnv, TenantID: "0a000000-0000-4000-8000-00000000000a",
		ExecutionID: testExec, SubjectID: "subject", RequestHash: "sha256:test"}
	return customerservice.StartPayload{Version: 1, Ref: ref, WorkflowID: customerservice.WorkflowID(testEnv, testExec),
		AgentDefinition: "followup-assistant@1", WorkflowVersion: WorkflowType}
}

func newEnv(t *testing.T) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	var s testsuite.WorkflowTestSuite
	env := s.NewTestWorkflowEnvironment()
	env.RegisterWorkflowWithOptions(FollowupWorkflow, workflowOptions())
	env.RegisterActivity(&Activities{})
	env.SetStartWorkflowOptions(clientOptions(input().WorkflowID))
	return env
}

func clientOptions(id string) client.StartWorkflowOptions { return client.StartWorkflowOptions{ID: id} }

func step(state string) customerservice.StepResult { return customerservice.StepResult{State: state} }

func TestApprovedJourneyWaitsForSignalThenCompletesOnce(t *testing.T) {
	env := newEnv(t)
	var a *Activities
	start := env.Now()
	expires := start.Add(300 * time.Second)
	env.OnActivity(a.RecordWorkflowRun, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity(a.LoadExecution, mock.Anything, mock.Anything).Return(step(customerservice.StateRequested), nil).Once()
	env.OnActivity(a.PrepareProposal, mock.Anything, mock.Anything).
		Return(customerservice.StepResult{State: customerservice.StateAwaiting, Revision: 1, ExpiresAt: expires}, nil).Once()
	resolved := false
	env.OnActivity(a.ResolveDecisionOrExpire, mock.Anything, mock.Anything).Return(
		func(_ context.Context, _ customerservice.ExecutionRef) (customerservice.StepResult, error) {
			if resolved {
				return customerservice.StepResult{State: customerservice.StateScheduled, Outcome: customerservice.OutcomeApproved}, nil
			}
			return customerservice.StepResult{State: customerservice.StateAwaiting, Outcome: customerservice.OutcomePending, ExpiresAt: expires}, nil
		})
	env.RegisterDelayedCallback(func() {
		resolved = true // the decision committed in PostgreSQL; the signal only wakes the workflow
		env.SignalWorkflow(DecisionSignal, customerservice.DecisionPayload{Version: 1})
	}, 30*time.Second)
	env.OnActivity(a.CompleteFollowup, mock.Anything, mock.Anything).
		Return(customerservice.StepResult{State: customerservice.StateSucceeded, FollowupID: "f1"}, nil).Once()

	env.ExecuteWorkflow(FollowupWorkflow, input())
	if !env.IsWorkflowCompleted() || env.GetWorkflowError() != nil {
		t.Fatalf("workflow: %v", env.GetWorkflowError())
	}
	var r Result
	_ = env.GetWorkflowResult(&r)
	if r.State != customerservice.StateSucceeded || r.FollowupID != "f1" {
		t.Fatalf("result %+v", r)
	}
	if took := env.Now().Sub(start); took >= 300*time.Second {
		t.Fatalf("signal did not wake the workflow before the deadline (%s)", took)
	}
	env.AssertExpectations(t)
}

func TestNoDecisionExpiresAtTheDatabaseDeadline(t *testing.T) {
	env := newEnv(t)
	var a *Activities
	start := env.Now()
	expires := start.Add(300 * time.Second)
	env.OnActivity(a.RecordWorkflowRun, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(a.LoadExecution, mock.Anything, mock.Anything).
		Return(customerservice.StepResult{State: customerservice.StateAwaiting, Revision: 1, ExpiresAt: expires}, nil)
	env.OnActivity(a.ResolveDecisionOrExpire, mock.Anything, mock.Anything).Return(
		func(_ context.Context, _ customerservice.ExecutionRef) (customerservice.StepResult, error) {
			if env.Now().Before(expires) {
				return customerservice.StepResult{State: customerservice.StateAwaiting, Outcome: customerservice.OutcomePending, ExpiresAt: expires}, nil
			}
			return customerservice.StepResult{State: customerservice.StateExpired, Outcome: customerservice.StateExpired}, nil
		})
	env.ExecuteWorkflow(FollowupWorkflow, input())
	var r Result
	if err := env.GetWorkflowResult(&r); err != nil || r.State != customerservice.StateExpired {
		t.Fatalf("%+v %v", r, err)
	}
	if took := env.Now().Sub(start); took < 300*time.Second || took > 302*time.Second {
		t.Fatalf("expiry timer drifted: %s", took)
	}
}

func TestFutureDueTimeSleepsDurably(t *testing.T) {
	env := newEnv(t)
	var a *Activities
	start := env.Now()
	due := start.Add(2 * time.Hour)
	env.OnActivity(a.RecordWorkflowRun, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(a.LoadExecution, mock.Anything, mock.Anything).Return(step(customerservice.StateScheduled), nil)
	calls := 0
	env.OnActivity(a.CompleteFollowup, mock.Anything, mock.Anything).Return(
		func(_ context.Context, _ customerservice.ExecutionRef) (customerservice.StepResult, error) {
			calls++
			if env.Now().Before(due) {
				return customerservice.StepResult{State: customerservice.StateScheduled, Outcome: customerservice.OutcomePending, DueAt: due}, nil
			}
			return customerservice.StepResult{State: customerservice.StateSucceeded, FollowupID: "f1"}, nil
		})
	env.ExecuteWorkflow(FollowupWorkflow, input())
	var r Result
	if err := env.GetWorkflowResult(&r); err != nil || r.State != customerservice.StateSucceeded || calls != 2 || env.Now().Before(due) {
		t.Fatalf("%+v %v calls=%d now=%s", r, err, calls, env.Now().Sub(start))
	}
}

func TestPreparationFailureIsRecordedSafely(t *testing.T) {
	env := newEnv(t)
	var a *Activities
	env.OnActivity(a.RecordWorkflowRun, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(a.LoadExecution, mock.Anything, mock.Anything).Return(step(customerservice.StateRequested), nil)
	env.OnActivity(a.PrepareProposal, mock.Anything, mock.Anything).Return(customerservice.StepResult{}, temporal.NewApplicationError("dependency unavailable", "Dependency")).Times(3)
	env.OnActivity(a.RecordFailure, mock.Anything, mock.Anything, customerservice.ErrorPreparationFailed).
		Return(customerservice.StepResult{State: customerservice.StateFailed, ErrorCode: customerservice.ErrorPreparationFailed}, nil).Once()
	env.ExecuteWorkflow(FollowupWorkflow, input())
	var r Result
	if err := env.GetWorkflowResult(&r); err != nil || r.ErrorCode != customerservice.ErrorPreparationFailed {
		t.Fatalf("%+v %v", r, err)
	}
	env.AssertExpectations(t)
}

func TestUnrecordableFailureNeedsReconciliation(t *testing.T) {
	env := newEnv(t)
	var a *Activities
	env.OnActivity(a.RecordWorkflowRun, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	env.OnActivity(a.LoadExecution, mock.Anything, mock.Anything).Return(step(customerservice.StateScheduled), nil)
	env.OnActivity(a.CompleteFollowup, mock.Anything, mock.Anything).Return(customerservice.StepResult{}, temporal.NewApplicationError("dependency unavailable", "Dependency"))
	env.OnActivity(a.RecordFailure, mock.Anything, mock.Anything, mock.Anything).Return(customerservice.StepResult{}, temporal.NewApplicationError("dependency unavailable", "Dependency"))
	env.ExecuteWorkflow(FollowupWorkflow, input())
	var appErr *temporal.ApplicationError
	if err := env.GetWorkflowError(); !errors.As(err, &appErr) || appErr.Type() != ErrTypeFinalization {
		t.Fatalf("want %s, got %v", ErrTypeFinalization, err)
	}
}

func TestForgedInputNeverRunsActivities(t *testing.T) {
	env := newEnv(t)
	in := input()
	in.Ref.EnvironmentID = "local-other" // payload cannot override the workflow identity
	env.ExecuteWorkflow(FollowupWorkflow, in)
	var appErr *temporal.ApplicationError
	if err := env.GetWorkflowError(); !errors.As(err, &appErr) || appErr.Type() != ErrTypeNonRetryable {
		t.Fatalf("forged input: %v", err)
	}
}
