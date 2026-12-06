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

func (s *WorkflowUnitTestSuite) TestCreateCoOwners() {
	input := cot.CreateCoOwnersInput{
		FinancialAccountID: 3,
		CoOwners:           []cot.CoOwner{{CounterpartyID: 4, Share: decimal.RequireFromString("0.5")}},
	}
	created := &cot.CreateCoOwnersResult{CoOwners: []model.FinancialAccountCoOwner{
		{FinancialAccountID: 3, CounterpartyID: 4, Share: decimal.RequireFromString("0.5")},
	}}

	tests := []struct {
		name    string
		result  *cot.CreateCoOwnersResult
		err     error
		wantErr string
	}{
		{name: "success", result: created},
		{name: "activity error", err: assert.AnError, wantErr: assert.AnError.Error()},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			env := s.NewTestWorkflowEnvironment()
			aa := activity.Activities{}
			env.OnActivity(aa.CreateCoOwners, mock.Anything, input).Return(tt.result, tt.err)

			env.ExecuteWorkflow(CreateCoOwners, input)

			if tt.wantErr != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tt.wantErr)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result *cot.CreateCoOwnersResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			require.Len(s.T(), result.CoOwners, 1)
			require.Equal(s.T(), int64(4), result.CoOwners[0].CounterpartyID)
			require.True(s.T(), result.CoOwners[0].Share.Equal(decimal.RequireFromString("0.5")))
		})
	}
}
