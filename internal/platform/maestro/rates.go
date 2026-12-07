package maestro

import (
	"errors"
	"regexp"
)

// Cost statuses (ledger and usage read-model values).
const (
	CostNotApplicable = "not_applicable" // deterministic mode: no price exists
	CostEstimated     = "estimated"      // every billable quantity known and priced
	CostUnknown       = "unknown"        // a quantity or a price is missing
)

// RateCard is one versioned price list for one model/region in one
// currency. Prices are integer micro-units of the currency per one million
// units, so arithmetic is exact. A rate card is configuration with a source
// and an as-of date; it is an estimate input, not a bill, and never an
// approved spending limit.
type RateCard struct {
	Version  string // e.g. vertex-gemini-x@2026-12-07
	Currency string // ISO 4217
	Model    string
	Region   string
	AsOf     string // YYYY-MM-DD the published price was read
	Source   string // URL of the published price
	// Micro-units of Currency per 1,000,000 units.
	InputPerMillion     int64
	OutputPerMillion    int64
	ReasoningPerMillion int64
	CachedPerMillion    int64
}

var (
	rateVersion = regexp.MustCompile(`^[a-z0-9][a-z0-9.@_-]{0,63}$`)
	currency    = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Validate checks the identity fields and non-negative prices.
func (r RateCard) Validate() error {
	if !rateVersion.MatchString(r.Version) || !currency.MatchString(r.Currency) || r.Model == "" || r.AsOf == "" || r.Source == "" {
		return errors.New("rate card: version, currency, model, as-of date and source are required")
	}
	if r.InputPerMillion < 0 || r.OutputPerMillion < 0 || r.ReasoningPerMillion < 0 || r.CachedPerMillion < 0 {
		return errors.New("rate card: negative price")
	}
	return nil
}

// Estimate prices one observation. It returns CostUnknown (and no amount)
// unless input and output quantities are both known; reasoning and cached
// quantities count when reported. Each dimension is rounded half up to a
// whole micro-unit, then summed (documented rounding rule).
func (r RateCard) Estimate(u Usage) (micros int64, status string) {
	if u.InputUnits == nil || u.OutputUnits == nil {
		return 0, CostUnknown
	}
	part := func(units *int, perMillion int64) int64 {
		if units == nil {
			return 0
		}
		return (int64(*units)*perMillion + 500_000) / 1_000_000
	}
	billedInput := *u.InputUnits
	if u.CachedInputUnits != nil && *u.CachedInputUnits <= billedInput {
		billedInput -= *u.CachedInputUnits
	}
	micros = part(&billedInput, r.InputPerMillion) + part(u.OutputUnits, r.OutputPerMillion) +
		part(u.ReasoningUnits, r.ReasoningPerMillion) + part(u.CachedInputUnits, r.CachedPerMillion)
	return micros, CostEstimated
}
