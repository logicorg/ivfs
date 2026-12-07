package coowners

import (
	activity "github.com/logicorg/ivfs/finance/activities/ledger/coowners"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func (s *WorkflowUnitTestSuite) TestListCoOwners() {
	params := cot.ListCoOwnersParams{FinancialAccountID: 3}
	listed := &cot.ListCoOwnersResult{CoOwners: []model.FinancialAccountCoOwner{
		{FinancialAccountID: 3, CounterpartyID: 4, Share: decimal.RequireFromString("0.5")},
	}}

	tests := []struct {
		name    string
		result  *cot.ListCoOwnersResult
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
			env.OnActivity(aa.ListCoOwners, mock.Anything, params).Return(tt.result, tt.err)

			env.ExecuteWorkflow(ListCoOwners, params)

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tt.wantErr)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result *cot.ListCoOwnersResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			require.Len(s.T(), result.CoOwners, 1)
			require.Equal(s.T(), int64(4), result.CoOwners[0].CounterpartyID)
		})
	}
}
