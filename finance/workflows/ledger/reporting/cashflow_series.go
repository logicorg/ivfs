package reporting

import (
	"fmt"
	"time"

	ledgeractivity "github.com/logicorg/ivfs/finance/activities/ledger/reporting"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// CashflowSeries reports each period's category totals and flows. It runs the
// same activities as the single-period reports, so a month in the series
// always matches the month on its own. A period that fails fails the series:
// a chart with a hole in it would read as a month with nothing in it.
func CashflowSeries(ctx workflow.Context, params rpt.CashflowSeriesParams) (*rpt.CashflowSeriesResult, error) {
	if err := params.Validate(); err != nil {
		return nil, err
	}
	var err error

	// The gateway waits 30s for the whole workflow, so an attempt that hangs
	// is cut short in time to retry, and the retries end before the gateway
	// gives up, failing with the period at fault rather than a bare timeout.
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout:    8 * time.Second,
		ScheduleToCloseTimeout: 25 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:        500 * time.Millisecond,
			BackoffCoefficient:     2.0,
			MaximumAttempts:        3,
			NonRetryableErrorTypes: workflows.NonRetryableErrorTypes,
		},
	})
	la := (*ledgeractivity.Activities)(nil)

	selector := workflow.NewSelector(ctx)

	// Cancelling spares the activities not started yet once one has failed;
	// those running do not heartbeat, so they finish unseen.
	actctx, cancel := workflow.WithCancel(ctx)
	defer cancel()
	pending := 0

	periods := len(params.Bounds) - 1
	result := rpt.CashflowSeriesResult{Periods: make([]rpt.CashflowSeriesPeriod, periods)}
	for i := range periods {
		from, to := params.Bounds[i], params.Bounds[i+1]

		result.Periods[i].From, result.Periods[i].To = from, to

		future := workflow.ExecuteActivity(actctx, la.CategoryTotals, rpt.CategoryTotalsParams{From: from, To: to})
		selector.AddFuture(future, func(f workflow.Future) {
			var res rpt.CategoryTotalsResult
			if err = f.Get(actctx, &res); err != nil {
				err = fmt.Errorf("get category totals from %s: %w", from.Format("2006-01-02"), err)
				cancel()
				return
			}
			result.Periods[i].Totals = res.Totals
		})
		pending++

		future = workflow.ExecuteActivity(actctx, la.CashflowFlows, rpt.CashflowFlowsParams{From: from, To: to})
		selector.AddFuture(future, func(f workflow.Future) {
			var res rpt.CashflowFlowsResult
			if err = f.Get(actctx, &res); err != nil {
				err = fmt.Errorf("get cashflow flows from %s: %w", from.Format("2006-01-02"), err)
				cancel()
				return
			}
			result.Periods[i].Flows = res.Flows
		})
		pending++
	}

	for range pending {
		selector.Select(ctx)
		if err != nil {
			return nil, err
		}
	}

	return &result, nil
}
