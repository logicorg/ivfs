package accountsetup

import (
	"errors"
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
)

// TestSetOpeningBalance checks that the opening balance is set against the
// "Opening balances" account of the balance's currency, at the given instant
// or else at the time of the request, and never only if absent; that no entry
// left is returned as none; and that a failing step fails the workflow.
func (s *WorkflowUnitTestSuite) TestSetOpeningBalance() {
	start := time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)
	given := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cash := &model.LedgerAccount{ID: 100, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Name: "Cash", Kind: model.LedgerAccountAsset}
	opening := &model.LedgerAccount{ID: 200, CurrencyID: 1, Name: "Opening balances", Kind: model.LedgerAccountEquity}

	mockAccounts := func(env *testsuite.TestWorkflowEnvironment) {
		env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, act.RetrieveLedgerAccountParams{ID: 100}).
			Return(&act.RetrieveLedgerAccountResult{LedgerAccount: cash}, nil)
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
			CurrencyID: 1, Name: "Opening balances", Kind: model.LedgerAccountEquity,
		}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: 200}, nil)
		env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, act.RetrieveLedgerAccountParams{ID: 200}).
			Return(&act.RetrieveLedgerAccountResult{LedgerAccount: opening}, nil)
	}

	tests := map[string]struct {
		input ast.SetOpeningBalanceInput
		mock  func(env *testsuite.TestWorkflowEnvironment)
		want  *ast.SetOpeningBalanceResult
		// wantError is the error expected, none if empty.
		wantError string
	}{
		"at a given instant": {
			input: ast.SetOpeningBalanceInput{LedgerAccountID: 100, Amount: decimal.RequireFromString("1200.50"), At: given},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				mockAccounts(env)
				env.OnWorkflow(journalwf.SetOpeningEntry, mock.Anything, openingEntry(jt.SetOpeningBalanceInput{
					LedgerAccountID: 100, OpeningAccountID: 200, Amount: decimal.RequireFromString("1200.50"), At: given,
				})).Return(&jt.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)}, nil).Once()
			},
			want: &ast.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)},
		},
		"at the time of the request": {
			input: ast.SetOpeningBalanceInput{LedgerAccountID: 100, Amount: decimal.NewFromInt(10)},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				mockAccounts(env)
				env.OnWorkflow(journalwf.SetOpeningEntry, mock.Anything, openingEntry(jt.SetOpeningBalanceInput{
					LedgerAccountID: 100, OpeningAccountID: 200, Amount: decimal.NewFromInt(10), At: start,
				})).Return(&jt.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)}, nil).Once()
			},
			want: &ast.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)},
		},
		"removed": {
			input: ast.SetOpeningBalanceInput{LedgerAccountID: 100, At: given},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				mockAccounts(env)
				env.OnWorkflow(journalwf.SetOpeningEntry, mock.Anything, openingEntry(jt.SetOpeningBalanceInput{
					LedgerAccountID: 100, OpeningAccountID: 200, At: given,
				})).Return(&jt.SetOpeningBalanceResult{}, nil).Once()
			},
			want: &ast.SetOpeningBalanceResult{},
		},
		"an invalid request": {
			input:     ast.SetOpeningBalanceInput{},
			mock:      func(*testsuite.TestWorkflowEnvironment) {},
			wantError: "validation error",
		},
		"an unknown ledger account": {
			input: ast.SetOpeningBalanceInput{LedgerAccountID: 100, Amount: decimal.NewFromInt(10)},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, mock.Anything).
					Return(nil, errors.New("resource LedgerAccount not found"))
			},
			wantError: "retrieve ledger account 100",
		},
		"a date after a posting": {
			input: ast.SetOpeningBalanceInput{LedgerAccountID: 100, Amount: decimal.NewFromInt(10), At: given},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				mockAccounts(env)
				env.OnWorkflow(journalwf.SetOpeningEntry, mock.Anything, mock.Anything).
					Return(nil, errors.New(`the opening balance of "Cash" must be dated before 2025-12-01`))
			},
			wantError: "set the opening balance of Cash",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			env.SetStartTime(start)
			tc.mock(env)

			env.ExecuteWorkflow(SetOpeningBalance, tc.input)

			if tc.wantError != "" {
				require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
				return
			}
			require.NoError(s.T(), env.GetWorkflowError())
			var got *ast.SetOpeningBalanceResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), tc.want, got)
			env.AssertExpectations(s.T())
		})
	}
}
