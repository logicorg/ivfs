package reportingtypes

import (
	"fmt"
	"time"

	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
)

// MaxCashflowSeriesPeriods caps a series so its workflow's history, two
// activities per period, stays small: three years of months.
const MaxCashflowSeriesPeriods = 36

// CashflowSeriesParams splits a range into consecutive periods. The caller
// draws the boundaries, so a month starts where its reader's day does.
type CashflowSeriesParams struct {
	// Bounds are the instants between periods, oldest first: period i runs
	// from Bounds[i], included, to Bounds[i+1], excluded, as in
	// CategoryTotalsParams.
	Bounds []time.Time `json:"bounds"`
}

// Validate checks the parameters without the database.
func (p *CashflowSeriesParams) Validate() error {
	if len(p.Bounds) < 2 {
		return internalerrors.ErrInvalidParameter{Description: "a series needs at least two bounds, the start and the end of one period"}
	}
	if periods := len(p.Bounds) - 1; periods > MaxCashflowSeriesPeriods {
		return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf(
			"a series has at most %d periods, not %d; ask for a shorter range", MaxCashflowSeriesPeriods, periods)}
	}
	for i, bound := range p.Bounds {
		if bound.IsZero() {
			return internalerrors.ErrMissingRequiredParameter{Parameters: []string{fmt.Sprintf("bounds[%d]", i)}}
		}
		if i > 0 && !bound.After(p.Bounds[i-1]) {
			return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf(
				"bounds[%d] (%s) must be after bounds[%d] (%s)", i, bound.Format(time.RFC3339), i-1, p.Bounds[i-1].Format(time.RFC3339))}
		}
	}
	return nil
}

// CashflowSeriesPeriod is one period's category totals and flows, as
// CategoryTotals and CashflowFlows report them.
type CashflowSeriesPeriod struct {
	// From is the start of the period, included.
	From time.Time `json:"from"`
	// To is the end of the period, excluded.
	To time.Time `json:"to"`
	// Totals are the period's category totals.
	Totals []CategoryTotal `json:"totals"`
	// Flows are the period's flows besides income and expenses.
	Flows []CashflowFlows `json:"flows"`
}

// CashflowSeriesResult has one entry per period, oldest first.
type CashflowSeriesResult struct {
	// Periods follow the order of the bounds.
	Periods []CashflowSeriesPeriod `json:"periods"`
}
