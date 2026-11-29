package journal

import (
	"time"

	activity "github.com/logicorg/ivfs/finance/activities/ledger/journal"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestSetOpeningEntry checks that the activity's result is returned as is and its
// failure fails the workflow.
func (s *WorkflowUnitTestSuite) TestSetOpeningEntry() {
	input := jt.SetOpeningBalanceInput{LedgerAccountID: 3, OpeningAccountID: 4, Amount: decimal.NewFromInt(100), At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	tests := map[string]struct {
		result  []any
		wantErr bool
	}{
		"success":          {result: []any{&jt.SetOpeningBalanceResult{JournalEntryID: ptr.NewPtr(int64(10))}, nil}},
		"activity failure": {result: []any{nil, assert.AnError}, wantErr: true},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			ja := activity.Activities{}
			env.OnActivity(ja.SetOpeningBalance, mock.Anything, input).Return(tc.result...)

			env.ExecuteWorkflow(SetOpeningEntry, input)

			if tc.wantErr {
				require.Error(s.T(), env.GetWorkflowError())
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var result *jt.SetOpeningBalanceResult
			require.NoError(s.T(), env.GetWorkflowResult(&result))
			assert.Equal(s.T(), tc.result[0], result)
		})
	}
}
