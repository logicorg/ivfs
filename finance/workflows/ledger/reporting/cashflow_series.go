package reporting

import (
	"fmt"

	ledgeractivity "github.com/logicorg/ivfs/finance/activities/ledger/reporting"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// CashflowSeries reports each period's category totals and flows. It reuses
// the single-period activities rather than grouping in SQL, so a month here
// always matches the same month on its own; they run in parallel, so a year
// costs about as long as its slowest month.
func CashflowSeries(ctx workflow.Context, params rpt.CashflowSeriesParams) (*rpt.CashflowSeriesResult, error) {
	if err := params.Validate(); err != nil {
		return nil, err
	}

	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())
	la := (*ledgeractivity.Activities)(nil)

	periods := len(params.Bounds) - 1
	totals := make([]workflow.Future, periods)
	flows := make([]workflow.Future, periods)
	for i := range periods {
		from, to := params.Bounds[i], params.Bounds[i+1]
		totals[i] = workflow.ExecuteActivity(ctx, la.CategoryTotals, rpt.CategoryTotalsParams{From: from, To: to})
		flows[i] = workflow.ExecuteActivity(ctx, la.CashflowFlows, rpt.CashflowFlowsParams{From: from, To: to})
	}

	result := rpt.CashflowSeriesResult{Periods: make([]rpt.CashflowSeriesPeriod, periods)}
	for i := range periods {
		from, to := params.Bounds[i], params.Bounds[i+1]
		var t rpt.CategoryTotalsResult
		if err := totals[i].Get(ctx, &t); err != nil {
			return nil, fmt.Errorf("total categories from %s: %w", from.Format("2006-01-02"), err)
		}
		var f rpt.CashflowFlowsResult
		if err := flows[i].Get(ctx, &f); err != nil {
			return nil, fmt.Errorf("report cashflow flows from %s: %w", from.Format("2006-01-02"), err)
		}
		result.Periods[i] = rpt.CashflowSeriesPeriod{From: from, To: to, Totals: t.Totals, Flows: f.Flows}
	}
	return &result, nil
}
