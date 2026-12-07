package application

import (
	"testing"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
)

func micros(v int64) *int64 { return &v }

// P05-A16/A21: aggregate cost never hides unknown parts, never mixes
// currencies and never prices deterministic usage.
func TestCostOfKeepsUncertainty(t *testing.T) {
	est := func(v int64, cur string) ports.UsageAttempt {
		return ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostEstimated, AmountMicros: micros(v), Currency: cur}
	}
	unknown := ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostUnknown}
	tool := ports.UsageAttempt{Kind: "tool", CostStatus: ""}
	mock := ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostNotApplicable}
	for name, tc := range map[string]struct {
		in     []ports.UsageAttempt
		status string
		sum    *int64
	}{
		"empty":          {nil, maestro.CostNotApplicable, nil},
		"mock and tool":  {[]ports.UsageAttempt{mock, tool}, maestro.CostNotApplicable, nil},
		"only unknown":   {[]ports.UsageAttempt{unknown, tool}, maestro.CostUnknown, nil},
		"estimated":      {[]ports.UsageAttempt{est(10, "USD"), est(5, "USD")}, maestro.CostEstimated, micros(15)},
		"partial":        {[]ports.UsageAttempt{est(10, "USD"), unknown}, CostPartial, micros(10)},
		"currency mix":   {[]ports.UsageAttempt{est(10, "USD"), est(7, "EUR")}, CostPartial, micros(10)},
		"amount missing": {[]ports.UsageAttempt{{Kind: "model", CostStatus: maestro.CostEstimated}}, maestro.CostUnknown, nil},
	} {
		got := costOf(tc.in)
		if got.Status != tc.status || (got.KnownSubtotal == nil) != (tc.sum == nil) || (tc.sum != nil && *got.KnownSubtotal != *tc.sum) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestUsageQueryFilters(t *testing.T) {
	now := time.Now()
	from, to := now.Add(-time.Hour), now
	if q, err := usageQuery(UsageFilter{From: &from, To: &to}); err != nil || q.Limit != DefaultUsageLimit {
		t.Fatalf("window: %+v %v", q, err)
	}
	if q, err := usageQuery(UsageFilter{ExecutionID: "00000000-0000-4000-8000-000000000001", Limit: 200}); err != nil || q.Limit != 200 {
		t.Fatalf("execution: %+v %v", q, err)
	}
	if _, err := usageQuery(UsageFilter{ExecutionID: "00000000-0000-4000-8000-000000000001", Limit: -1}); err != ErrInvalidInput {
		t.Fatalf("negative limit: %v", err)
	}
}

// Cost per success: a zero denominator stays undefined (no division).
func TestUsageTotalCountsFailedAttempts(t *testing.T) {
	out := 3
	var tot UsageTotal
	tot.add(UsageExecution{UsageExecution: ports.UsageExecution{State: "failed", Attempts: []ports.UsageAttempt{
		{Kind: "model", Outcome: "failed", QuantitySource: maestro.SourceNotReported, ReservedOut: 512},
		{Kind: "model", Outcome: "succeeded", QuantitySource: maestro.SourceSynthetic, Output: &out, ReservedOut: 512},
		{Kind: "model", Outcome: "unknown", QuantitySource: maestro.SourceNotReported, ReservedOut: 512},
	}}})
	if tot.SucceededExecutions != 0 || tot.ModelAttempts != 3 || tot.UnknownOutcome != 1 || tot.UnreportedAttempts != 2 ||
		tot.SyntheticOutput != 3 || tot.ReservedOutput != 1536 {
		t.Fatalf("totals: %+v", tot)
	}
}
