package reporting

import (
	"context"
	"time"

	activity "github.com/logicorg/ivfs/finance/activities/ledger/reporting"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (s *WorkflowUnitTestSuite) TestCashflowSeries() {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	february := january.AddDate(0, 1, 0)
	march := january.AddDate(0, 2, 0)
	twoMonths := rpt.CashflowSeriesParams{Bounds: []time.Time{january, february, march}}

	totalOf := func(amount int64) []rpt.CategoryTotal {
		return []rpt.CategoryTotal{{CategoryID: ptr.Int64(1), Kind: model.LedgerAccountExpense, CurrencyID: 2, CurrencyCode: "EUR", Total: decimal.NewFromInt(amount)}}
	}
	// Every amount is set, as a zero decimal does not come back the same out of
	// the workflow's JSON.
	flowOf := func(invested int64) []rpt.CashflowFlows {
		one := decimal.NewFromInt(1)
		return []rpt.CashflowFlows{{
			CurrencyID: 2, CurrencyCode: "EUR", Invested: decimal.NewFromInt(invested),
			RealisedGain: one, RealisedLoss: one, ConvertedIn: one, ConvertedOut: one, Borrowed: one, Repaid: one,
		}}
	}

	tests := map[string]struct {
		params      rpt.CashflowSeriesParams
		februaryErr error
		want        *rpt.CashflowSeriesResult
		wantErr     string
	}{
		"each month's totals and flows, in order": {
			params: twoMonths,
			want: &rpt.CashflowSeriesResult{Periods: []rpt.CashflowSeriesPeriod{
				{From: january, To: february, Totals: totalOf(120), Flows: flowOf(100)},
				{From: february, To: march, Totals: totalOf(80), Flows: flowOf(300)},
			}},
		},
		"a month's activity failing": {params: twoMonths, februaryErr: assert.AnError, wantErr: "from 2026-02-01"},
		"bounds out of order":        {params: rpt.CashflowSeriesParams{Bounds: []time.Time{february, january}}, wantErr: "must be after"},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			ra := activity.Activities{}
			env.OnActivity(ra.CategoryTotals, mock.Anything, rpt.CategoryTotalsParams{From: january, To: february}).
				Return(&rpt.CategoryTotalsResult{Totals: totalOf(120)}, nil).Maybe()
			env.OnActivity(ra.CashflowFlows, mock.Anything, rpt.CashflowFlowsParams{From: january, To: february}).
				Return(&rpt.CashflowFlowsResult{Flows: flowOf(100)}, nil).Maybe()
			env.OnActivity(ra.CategoryTotals, mock.Anything, rpt.CategoryTotalsParams{From: february, To: march}).
				Return(&rpt.CategoryTotalsResult{Totals: totalOf(80)}, nil).Maybe()
			env.OnActivity(ra.CashflowFlows, mock.Anything, rpt.CashflowFlowsParams{From: february, To: march}).
				Return(func(_ context.Context, _ rpt.CashflowFlowsParams) (*rpt.CashflowFlowsResult, error) {
					if tc.februaryErr != nil {
						return nil, tc.februaryErr
					}
					return &rpt.CashflowFlowsResult{Flows: flowOf(300)}, nil
				}).Maybe()

			env.ExecuteWorkflow(CashflowSeries, tc.params)
			if tc.wantErr != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantErr)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var got *rpt.CashflowSeriesResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			assert.Equal(s.T(), tc.want, got)
		})
	}
}
