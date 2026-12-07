package application

import (
	"context"
	"time"

	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/domain"
	"github.com/guiofsaints/rdv2-lab/capabilities/customer-service/ports"
	"github.com/guiofsaints/rdv2-lab/internal/platform/authz"
	"github.com/guiofsaints/rdv2-lab/internal/platform/maestro"
)

// RDV2-WS-P05 bounded, tenant-authorized study usage read.

// Usage read bounds.
const (
	DefaultUsageLimit = 50
	MaxUsageLimit     = 200
	MaxUsageWindow    = 31 * 24 * time.Hour
)

// Cost statuses of an aggregate (attempts use the maestro statuses).
const (
	CostKnown   = "known"
	CostPartial = "partial"
)

// UsageFilter selects either one execution or a [From, To) window.
type UsageFilter struct {
	ExecutionID string
	From, To    *time.Time
	Limit       int
}

// UsageCost is a cost with its completeness; KnownSubtotal is nil when no
// amount is known.
type UsageCost struct {
	Status        string
	KnownSubtotal *int64
	Currency      string
}

// UsageExecution is one execution's attempts and cost.
type UsageExecution struct {
	ports.UsageExecution
	Cost UsageCost
}

// UsageTotal aggregates one model mode; modes are never summed together.
type UsageTotal struct {
	ModelMode                                         string
	Executions, SucceededExecutions                   int
	ModelAttempts, ToolAttempts, UnknownOutcome       int
	ReservedInput, ReservedOutput, SyntheticOutput    int
	ReportedInput, ReportedOutput, UnreportedAttempts int
	Cost                                              UsageCost
	CostPerSuccess                                    CostPerSuccess
}

// CostPerSuccess is the cohort cost divided by its succeeded executions;
// Micros is set only for known or estimated cost with successes.
type CostPerSuccess struct {
	Status   string
	Micros   *int64
	Currency string
}

// CostUndefined marks a cohort without successes (no denominator).
const CostUndefined = "undefined"

// costPerSuccess divides the cohort cost, failed attempts and failed
// executions included, by its successes. Nothing succeeded: undefined.
// A truncated cohort is incomplete, so a known cost becomes partial.
func costPerSuccess(c UsageCost, successes int, truncated bool) CostPerSuccess {
	status := c.Status
	if truncated && (status == CostKnown || status == maestro.CostEstimated) {
		status = CostPartial
	}
	switch {
	case status == maestro.CostNotApplicable:
		return CostPerSuccess{Status: status}
	case successes == 0:
		return CostPerSuccess{Status: CostUndefined, Currency: c.Currency}
	case status != CostKnown && status != maestro.CostEstimated:
		return CostPerSuccess{Status: status, Currency: c.Currency}
	}
	v := *c.KnownSubtotal / int64(successes)
	return CostPerSuccess{Status: status, Micros: &v, Currency: c.Currency}
}

// UsageSummary is the authorized usage read.
type UsageSummary struct {
	EnvironmentID, TenantID string
	Truncated               bool
	Executions              []UsageExecution
	Totals                  []UsageTotal
}

// GetUsage reads the usage ledger of the caller's selected tenant, limited
// to executions whose contact the caller may see. It requires usage:read.
func (s Service) GetUsage(ctx context.Context, ac authz.AuthContext, f UsageFilter) (out UsageSummary, err error) {
	ctx, end := span(ctx, "GetUsage")
	defer end(&err)
	j, err := s.journey()
	if err != nil {
		return out, err
	}
	q, err := usageQuery(f)
	if err != nil {
		return out, err
	}
	m, err := s.resolveFor(ctx, ac, authz.ActionUsageRead)
	if err != nil {
		return out, err
	}
	q.EnvironmentID, q.TenantID, q.AssignedTo = j.EnvironmentID, m.TenantID, domain.AssigneeFilter(m, ac.Subject())
	rows, err := j.Store.Usage(ctx, q)
	if err != nil {
		return out, err
	}
	if q.ExecutionID != "" && len(rows.Executions) == 0 {
		return out, ErrExecutionNotFound
	}
	out = UsageSummary{EnvironmentID: j.EnvironmentID, TenantID: m.TenantID, Truncated: rows.Truncated,
		Executions: make([]UsageExecution, 0, len(rows.Executions))}
	totals := map[string]*UsageTotal{}
	var modes []string
	for _, e := range rows.Executions {
		ue := UsageExecution{UsageExecution: e, Cost: costOf(e.Attempts)}
		out.Executions = append(out.Executions, ue)
		t := totals[e.ModelMode]
		if t == nil {
			t = &UsageTotal{ModelMode: e.ModelMode}
			totals[e.ModelMode] = t
			modes = append(modes, e.ModelMode)
		}
		t.add(ue)
	}
	for _, mode := range modes {
		t := totals[mode]
		var all []ports.UsageAttempt
		for _, e := range rows.Executions {
			if e.ModelMode == mode {
				all = append(all, e.Attempts...)
			}
		}
		t.Cost = costOf(all)
		t.CostPerSuccess = costPerSuccess(t.Cost, t.SucceededExecutions, rows.Truncated)
		out.Totals = append(out.Totals, *t)
	}
	return out, nil
}

func usageQuery(f UsageFilter) (ports.UsageQuery, error) {
	q := ports.UsageQuery{ExecutionID: f.ExecutionID, Limit: f.Limit}
	if q.Limit == 0 {
		q.Limit = DefaultUsageLimit
	}
	window := f.From != nil || f.To != nil
	switch {
	case q.Limit < 1 || q.Limit > MaxUsageLimit:
		return q, ErrInvalidInput
	case (f.ExecutionID == "") == !window:
		// Exactly one selector.
		return q, ErrInvalidInput
	case f.ExecutionID != "":
		if !domain.ValidUUID(f.ExecutionID) {
			return q, ErrInvalidInput
		}
	default:
		if f.From == nil || f.To == nil || !f.From.Before(*f.To) || f.To.Sub(*f.From) > MaxUsageWindow {
			return q, ErrInvalidInput
		}
		q.From, q.To = f.From.UTC(), f.To.UTC()
	}
	return q, nil
}

func (t *UsageTotal) add(e UsageExecution) {
	t.Executions++
	if e.State == domain.StateSucceeded {
		t.SucceededExecutions++
	}
	for _, a := range e.Attempts {
		t.ReservedInput += a.ReservedInput
		t.ReservedOutput += a.ReservedOut
		if a.Outcome == domain.AttemptUnknown {
			t.UnknownOutcome++
		}
		if a.Kind != "model" {
			t.ToolAttempts++
			continue
		}
		t.ModelAttempts++
		switch {
		case a.QuantitySource == maestro.SourceSynthetic && a.Output != nil:
			t.SyntheticOutput += *a.Output
		case a.QuantitySource == maestro.SourceProviderReported && a.Input != nil && a.Output != nil:
			t.ReportedInput += *a.Input
			t.ReportedOutput += *a.Output
		default:
			t.UnreportedAttempts++
		}
	}
}

// costOf combines attempt costs without hiding unknowns: not_applicable
// when nothing is priced (mock), known/estimated when every priced
// attempt has an amount in one currency, partial when some are unknown
// (the subtotal is then incomplete), unknown when none is known.
func costOf(as []ports.UsageAttempt) UsageCost {
	var known, unknown, estimated bool
	var sum int64
	currency := ""
	for _, a := range as {
		switch a.CostStatus {
		case maestro.CostNotApplicable, "":
			if a.Kind == "tool" || a.CostStatus == maestro.CostNotApplicable {
				continue
			}
			unknown = true
		case maestro.CostEstimated, CostKnown:
			if a.AmountMicros == nil || (currency != "" && a.Currency != currency) {
				unknown = true
				continue
			}
			currency = a.Currency
			sum += *a.AmountMicros
			known = true
			estimated = estimated || a.CostStatus == maestro.CostEstimated
		default:
			unknown = true
		}
	}
	switch {
	case !known && !unknown:
		return UsageCost{Status: maestro.CostNotApplicable}
	case !known:
		return UsageCost{Status: maestro.CostUnknown}
	case unknown:
		return UsageCost{Status: CostPartial, KnownSubtotal: &sum, Currency: currency}
	case estimated:
		return UsageCost{Status: maestro.CostEstimated, KnownSubtotal: &sum, Currency: currency}
	}
	return UsageCost{Status: CostKnown, KnownSubtotal: &sum, Currency: currency}
}
