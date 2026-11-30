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

// TestSetOpeningBalance checks that the activity's result is returned as is,
// its failure fails the workflow, and an omitted date becomes the workflow's
// time.
func (s *WorkflowUnitTestSuite) TestSetOpeningBalance() {
	given := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		at          time.Time
		result      []any
		wantNowDate bool
		wantErr     bool
	}{
		"success":          {at: given, result: []any{&jt.SetOpeningBalanceResult{JournalEntryID: ptr.NewPtr(int64(10))}, nil}},
		"no date is now":   {result: []any{&jt.SetOpeningBalanceResult{}, nil}, wantNowDate: true},
		"activity failure": {at: given, result: []any{nil, assert.AnError}, wantErr: true},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			ja := activity.Activities{}
			input := jt.SetOpeningBalanceInput{LedgerAccountID: 3, Amount: decimal.NewFromInt(100), At: tc.at}
			env.OnActivity(ja.SetOpeningBalance, mock.Anything, mock.MatchedBy(func(got jt.SetOpeningBalanceInput) bool {
				if tc.wantNowDate {
					return !got.At.IsZero() && got.LedgerAccountID == input.LedgerAccountID
				}
				return assert.ObjectsAreEqual(input, got)
			})).Return(tc.result...)

			env.ExecuteWorkflow(SetOpeningBalance, input)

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
