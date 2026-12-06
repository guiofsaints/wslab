package temporal

import (
	"encoding/json"
	"os"
	"testing"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// TestReplayRecordedHistory replays a real history of an approved
// execution, recorded from the local engine by `make test-workflows`
// (RDV2-WS-P04, synthetic identifiers only), against the current workflow
// code. A change that alters the command sequence fails here.
func TestReplayRecordedHistory(t *testing.T) {
	f, err := os.Open("testdata/followup-approved.history.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	h, err := client.HistoryFromJSON(f, client.HistoryJSONOptions{})
	if err != nil {
		t.Fatal(err)
	}
	started := h.Events[0].GetWorkflowExecutionStartedEventAttributes()
	var in struct {
		WorkflowID string `json:"workflowId"`
	}
	if err := jsonPayload(started.GetInput().GetPayloads()[0].GetData(), &in); err != nil {
		t.Fatal(err)
	}
	r := worker.NewWorkflowReplayer()
	r.RegisterWorkflowWithOptions(FollowupWorkflow, workflowOptions())
	if err := r.ReplayWorkflowHistoryWithOptions(nil, h, worker.ReplayWorkflowHistoryOptions{
		OriginalExecution: workflow.Execution{ID: in.WorkflowID, RunID: started.GetOriginalExecutionRunId()}}); err != nil {
		t.Fatalf("replay: %v", err)
	}
}

func jsonPayload(b []byte, v any) error { return json.Unmarshal(b, v) }
