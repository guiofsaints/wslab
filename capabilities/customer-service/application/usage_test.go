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

// P05-A21 labeled cost-per-success fixtures: failed attempts and failed
// executions count in the numerator, zero successes is undefined, missing
// prices stay partial/unknown and mock usage is never priced.
func TestCostPerSuccessFixtures(t *testing.T) {
	est := func(v int64) ports.UsageAttempt {
		return ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostEstimated, AmountMicros: micros(v), Currency: "USD"}
	}
	unknown := ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostUnknown}
	mock := ports.UsageAttempt{Kind: "model", CostStatus: maestro.CostNotApplicable}
	exec := func(state string, as ...ports.UsageAttempt) UsageExecution {
		return UsageExecution{UsageExecution: ports.UsageExecution{State: state, Attempts: as}}
	}
	for name, tc := range map[string]struct {
		cohort    []UsageExecution
		truncated bool
		status    string
		micros    *int64
	}{
		// 3 attempts (one failed) in a success + a failed execution: (100+50+30)/1.
		"failed attempts and executions count": {[]UsageExecution{exec("succeeded", est(100), est(50)), exec("failed", est(30))}, false,
			maestro.CostEstimated, micros(180)},
		// (90+60)/2 successes, rounded down per success.
		"two successes":    {[]UsageExecution{exec("succeeded", est(90)), exec("succeeded", est(61))}, false, maestro.CostEstimated, micros(75)},
		"zero successes":   {[]UsageExecution{exec("failed", est(30)), exec("expired", est(5))}, false, CostUndefined, nil},
		"missing price":    {[]UsageExecution{exec("succeeded", est(100), unknown)}, false, CostPartial, nil},
		"nothing priced":   {[]UsageExecution{exec("succeeded", unknown)}, false, maestro.CostUnknown, nil},
		"mock usage":       {[]UsageExecution{exec("succeeded", mock), exec("failed", mock)}, false, maestro.CostNotApplicable, nil},
		"truncated cohort": {[]UsageExecution{exec("succeeded", est(100))}, true, CostPartial, nil},
	} {
		var tot UsageTotal
		var all []ports.UsageAttempt
		for _, e := range tc.cohort {
			tot.add(e)
			all = append(all, e.Attempts...)
		}
		got := costPerSuccess(costOf(all), tot.SucceededExecutions, tc.truncated)
		if got.Status != tc.status || (got.Micros == nil) != (tc.micros == nil) || (tc.micros != nil && *got.Micros != *tc.micros) {
			t.Errorf("%s: %+v (micros %v)", name, got, got.Micros)
		}
	}
}
