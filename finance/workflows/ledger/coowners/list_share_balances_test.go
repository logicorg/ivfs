package coowners

import (
	activity "github.com/logicorg/ivfs/finance/activities/ledger/coowners"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (s *WorkflowUnitTestSuite) TestListShareBalances() {
	params := cot.ListShareBalancesParams{BalanceLedgerAccountID: 3}
	listed := &cot.ListShareBalancesResult{
		ShareBalances: []cot.ShareBalance{{LedgerAccountID: 4, Share: decimal.RequireFromString("0.5")}},
		Precision:     2,
	}

	tests := []struct {
		name    string
		result  *cot.ListShareBalancesResult
		err     error
		wantErr string
	}{
		{name: "success", result: listed},
		{name: "activity error", err: assert.AnError, wantErr: assert.AnError.Error()},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			env := s.NewTestWorkflowEnvironment()
			aa := activity.Activities{}
			env.OnActivity(aa.ListShareBalances, mock.Anything, params).Return(tt.result, tt.err)

			env.ExecuteWorkflow(ListShareBalances, params)

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tt.wantErr)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result *cot.ListShareBalancesResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			require.Equal(s.T(), listed.Precision, result.Precision)
			require.Len(s.T(), result.ShareBalances, 1)
			require.Equal(s.T(), int64(4), result.ShareBalances[0].LedgerAccountID)
		})
	}
}
