package journal

import (
	"time"

	activity "github.com/logicorg/ivfs/finance/activities/ledger/journal"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestRetrieveOpeningBalance checks that the activity's result is returned as is and its
// failure fails the workflow.
func (s *WorkflowUnitTestSuite) TestRetrieveOpeningBalance() {
	input := jt.RetrieveOpeningBalanceParams{LedgerAccountID: 3}
	tests := map[string]struct {
		result  []any
		wantErr bool
	}{
		"success":          {result: []any{&jt.RetrieveOpeningBalanceResult{JournalEntryID: 10, Amount: decimal.NewFromInt(100), At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil}},
		"activity failure": {result: []any{nil, assert.AnError}, wantErr: true},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			ja := activity.Activities{}
			env.OnActivity(ja.RetrieveOpeningBalance, mock.Anything, input).Return(tc.result...)

			env.ExecuteWorkflow(RetrieveOpeningBalance, input)

			if tc.wantErr {
				require.Error(s.T(), env.GetWorkflowError())
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result *jt.RetrieveOpeningBalanceResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			assert.Equal(s.T(), tc.result[0], result)
		})
	}
}
