package reporting

import (
	"time"

	activity "github.com/logicorg/ivfs/finance/activities/ledger/reporting"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (s *WorkflowUnitTestSuite) TestCashflowFlows() {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	input := rpt.CashflowFlowsParams{From: january, To: january.AddDate(0, 1, 0)}
	// Every amount is set, as a zero decimal does not come back the same out of
	// the workflow's JSON.
	zero := decimal.RequireFromString("0")
	flows := &rpt.CashflowFlowsResult{Flows: []rpt.CashflowFlows{{
		CurrencyID: 2, CurrencyCode: "EUR", Invested: decimal.RequireFromString("100"),
		RealisedGain: zero, RealisedLoss: zero, ConvertedIn: zero, ConvertedOut: zero,
		Borrowed: decimal.RequireFromString("15"), Repaid: zero,
	}}}

	tests := map[string]struct {
		result  *rpt.CashflowFlowsResult
		err     error
		want    *rpt.CashflowFlowsResult
		wantErr bool
	}{
		"the activity's flows": {result: flows, want: flows},
		"the activity failing": {err: assert.AnError, wantErr: true},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			ra := activity.Activities{}
			env.OnActivity(ra.CashflowFlows, mock.Anything, input).Return(tc.result, tc.err)
			env.ExecuteWorkflow(CashflowFlows, input)
			if tc.wantErr {
				require.Error(s.T(), env.GetWorkflowError())
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var got *rpt.CashflowFlowsResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			assert.Equal(s.T(), tc.want, got)
		})
	}
}
