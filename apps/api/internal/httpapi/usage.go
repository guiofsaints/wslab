package httpapi

import (
	"context"

	"github.com/guiofsaints/rdv2-lab/apps/api/internal/httpgen"
	customerservice "github.com/guiofsaints/rdv2-lab/capabilities/customer-service"
)

// GetUsage serves the bounded, tenant-authorized study usage read
// (RDV2-WS-P05). Absent values stay absent: unknown is never zero.
func (s *Server) GetUsage(ctx context.Context, req httpgen.GetUsageRequestObject) (httpgen.GetUsageResponseObject, error) {
	ac, ok := s.authContext(ctx, req.Params.XRdv2Tenant)
	if !ok {
		return nil, errUnauthenticated
	}
	f := customerservice.UsageFilter{From: req.Params.From, To: req.Params.To}
	if req.Params.ExecutionId != nil {
		f.ExecutionID = *req.Params.ExecutionId
	}
	if req.Params.Limit != nil {
		f.Limit = *req.Params.Limit
	}
	u, err := s.Identity.Contacts.GetUsage(ctx, ac, f)
	if err == nil {
		return httpgen.GetUsage200JSONResponse{Body: usageOf(u)}, nil
	}
	p, known := commandProblem(err)
	if !known {
		s.dependencyError(ctx, "getUsage", err)
		return httpgen.GetUsage503ApplicationProblemPlusJSONResponse{ServiceUnavailableApplicationProblemPlusJSONResponse: httpgen.ServiceUnavailableApplicationProblemPlusJSONResponse{Body: unavailable()}}, nil
	}
	switch p.Status {
	case 400:
		return httpgen.GetUsage400ApplicationProblemPlusJSONResponse{BadRequestApplicationProblemPlusJSONResponse: httpgen.BadRequestApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 403:
		return httpgen.GetUsage403ApplicationProblemPlusJSONResponse{ForbiddenApplicationProblemPlusJSONResponse: httpgen.ForbiddenApplicationProblemPlusJSONResponse{Body: p}}, nil
	case 404:
		return httpgen.GetUsage404ApplicationProblemPlusJSONResponse{ExecutionNotFoundApplicationProblemPlusJSONResponse: httpgen.ExecutionNotFoundApplicationProblemPlusJSONResponse{Body: p}}, nil
	}
	return nil, err
}

func usageOf(u customerservice.UsageSummary) httpgen.UsageSummary {
	out := httpgen.UsageSummary{EnvironmentId: u.EnvironmentID, TenantId: u.TenantID, Truncated: u.Truncated,
		Executions: make([]httpgen.UsageExecution, 0, len(u.Executions)), Totals: make([]httpgen.UsageTotal, 0, len(u.Totals))}
	for _, e := range u.Executions {
		ue := httpgen.UsageExecution{ExecutionId: e.ExecutionID, State: httpgen.ExecutionState(e.State), ModelMode: httpgen.ModelMode(e.ModelMode),
			Provider: e.Provider, ModelId: optional(e.ModelID), Attempts: make([]httpgen.UsageAttempt, 0, len(e.Attempts)), Cost: costOf(e.Cost)}
		for _, a := range e.Attempts {
			ue.Attempts = append(ue.Attempts, httpgen.UsageAttempt{Kind: httpgen.UsageAttemptKind(a.Kind), Ordinal: a.Ordinal,
				Outcome: httpgen.UsageAttemptOutcome(a.Outcome), QuantitySource: httpgen.QuantitySource(a.QuantitySource),
				ReservedInputUnits: a.ReservedInput, ReservedOutputUnits: a.ReservedOut, InputUnits: a.Input, OutputUnits: a.Output,
				ReasoningUnits: a.Reasoning, CostStatus: httpgen.CostStatus(a.CostStatus), AmountMicros: a.AmountMicros,
				Currency: optional(a.Currency), RateVersion: optional(a.RateVersion)})
		}
		out.Executions = append(out.Executions, ue)
	}
	for _, t := range u.Totals {
		out.Totals = append(out.Totals, httpgen.UsageTotal{ModelMode: httpgen.ModelMode(t.ModelMode), Executions: t.Executions,
			SucceededExecutions: t.SucceededExecutions, ModelAttempts: t.ModelAttempts, ToolAttempts: t.ToolAttempts,
			UnknownOutcomeAttempts: t.UnknownOutcome, ReservedInputUnits: t.ReservedInput, ReservedOutputUnits: t.ReservedOutput,
			SyntheticOutputUnits: t.SyntheticOutput, ReportedInputUnits: t.ReportedInput, ReportedOutputUnits: t.ReportedOutput,
			UnreportedModelAttempts: t.UnreportedAttempts, Cost: costOf(t.Cost),
			CostPerSuccess: httpgen.CostPerSuccess{Status: httpgen.CostPerSuccessStatus(t.CostPerSuccess.Status), Micros: t.CostPerSuccess.Micros,
				Currency: optional(t.CostPerSuccess.Currency)}})
	}
	return out
}

func costOf(c customerservice.UsageCost) httpgen.UsageCost {
	return httpgen.UsageCost{Status: httpgen.CostStatus(c.Status), KnownSubtotalMicros: c.KnownSubtotal, Currency: optional(c.Currency)}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
