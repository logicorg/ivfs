package transactions

import (
	"errors"
	"time"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	ct "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	categorieswf "github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestUpdateExpense checks that an update replaces the entry with the postings
// RecordExpense would post, crediting the balance and debiting "Expenses"
// with the category, and returns the warnings of the replace. Changing the
// category of an expense is this update: the posting stays on "Expenses".
func (s *WorkflowUnitTestSuite) TestUpdateExpense() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		balance     *model.LedgerAccount
		description string
		tags        []int64
		// counterparty is the one the transaction names, nil for none; every
		// case without one clears it on an update.
		counterparty *model.Counterparty
		warnings     []lt.NegativeHolding
		// ownedByMe makes the expense all the person's.
		ownedByMe bool
		// coOwner is the counterparty id of the co-owner who owns the expense,
		// 0 for none; the request then names no category.
		coOwner int64
		// postings are those the entry is replaced with, when not the balance's
		// credit and the debit of "Expenses".
		postings []jt.PostingInput
	}{
		{name: "paid by card, with a note and a tag", balance: cardBalance, description: "Esselunga", tags: []int64{5}},
		{name: "paid from a joint account, now all the person's", balance: jointCash, ownedByMe: true},
		{
			name: "paid from a joint account, now Ben's", balance: jointCash, coOwner: 63,
			postings: []jt.PostingInput{
				{LedgerAccountID: shareBen.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingDebit},
				{LedgerAccountID: jointCash.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit},
			},
		},
		{
			name: "paid from a joint account, split again", balance: jointCash,
			postings: []jt.PostingInput{
				{LedgerAccountID: expenses.ID, Amount: decimal.RequireFromString("6.25"), Side: model.PostingDebit, CategoryID: ptr.Int64(groceries.ID)},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.RequireFromString("3.75"), Side: model.PostingDebit, CategoryID: ptr.Int64(groceries.ID)},
				{LedgerAccountID: shareBen.ID, Amount: decimal.RequireFromString("2.50"), Side: model.PostingDebit, CategoryID: ptr.Int64(groceries.ID)},
				{LedgerAccountID: jointCash.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit},
			},
		},
		{name: "paid from cash, without a note", balance: cash},
		{name: "an entry that was a trade", balance: cash, warnings: soldSince},
		{name: "paid to a shop, set or changed", balance: cardBalance, counterparty: shop},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			env := s.NewTestWorkflowEnvironment()
			mockLedgerAccounts(env)
			mockCategories(env)
			mockCounterparties(env)
			want := jt.ReplaceJournalEntryInput{
				JournalEntryID: 41, UpdateCounterparty: true,
				OccurredAt: occurredAt,
				Postings: []jt.PostingInput{
					{LedgerAccountID: expenses.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingDebit, CategoryID: ptr.Int64(groceries.ID)},
					{LedgerAccountID: tc.balance.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit},
				},
			}
			if tc.postings != nil {
				want.Postings = tc.postings
			}
			if tc.description != "" {
				want.Description = ptr.NewPtr(tc.description)
			}
			want.TagIDs = tc.tags
			want.CounterpartyID = idOf(tc.counterparty)
			env.OnWorkflow(journalwf.ReplaceJournalEntry, mock.Anything, replacement(want)).
				Return(&jt.ReplaceJournalEntryResult{JournalEntryID: 41, Warnings: tc.warnings}, nil).Once()

			categoryID := groceries.ID
			if tc.coOwner != 0 {
				categoryID = 0
			}
			env.ExecuteWorkflow(UpdateExpense, tt.UpdateExpenseInput{
				JournalEntryID: 41, BalanceLedgerAccountID: tc.balance.ID, CategoryID: categoryID,
				OwnedByMe: tc.ownedByMe, OwnedByCoOwnerID: tc.coOwner,
				Amount: decimal.RequireFromString("12.50"), OccurredAt: occurredAt, Description: tc.description,
				TagIDs: tc.tags, Counterparty: nameOf(tc.counterparty),
			})

			require.NoError(s.T(), env.GetWorkflowError())
			var got *tt.UpdateResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), &tt.UpdateResult{JournalEntryID: 41, Warnings: tc.warnings}, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestUpdateExpense_Lines checks that an update to an expense with lines
// replaces the entry with the postings RecordExpense would post for them.
func (s *WorkflowUnitTestSuite) TestUpdateExpense_Lines() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		balance *model.LedgerAccount
		lines   []tt.Split
		// account is the shared account the lines are booked on.
		account *model.LedgerAccount
	}{
		{
			name: "two lines", balance: cardBalance, account: expenses,
			lines: []tt.Split{{CategoryID: groceries.ID, Amount: decimal.NewFromInt(10)}, {CategoryID: oldHobby.ID, Amount: decimal.RequireFromString("2.50")}},
		},
		{
			name: "three lines in dollars, two of one category", balance: cashUSD, account: expensesUSD,
			lines: []tt.Split{
				{CategoryID: groceries.ID, Amount: decimal.NewFromInt(5)},
				{CategoryID: interest.ID, Amount: decimal.NewFromInt(3)},
				{CategoryID: groceries.ID, Amount: decimal.RequireFromString("4.50")},
			},
		},
		{name: "one line", balance: cash, account: expenses, lines: []tt.Split{{CategoryID: groceries.ID, Amount: decimal.RequireFromString("12.50")}}},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			env := s.NewTestWorkflowEnvironment()
			mockLedgerAccounts(env)
			mockCategories(env)
			postings := make([]jt.PostingInput, 0, len(tc.lines)+1)
			for _, line := range tc.lines {
				postings = append(postings, jt.PostingInput{LedgerAccountID: tc.account.ID, Amount: line.Amount, Side: model.PostingDebit, CategoryID: ptr.Int64(line.CategoryID)})
			}
			postings = append(postings, jt.PostingInput{LedgerAccountID: tc.balance.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit})
			want := jt.ReplaceJournalEntryInput{JournalEntryID: 41, OccurredAt: occurredAt, Postings: postings, UpdateCounterparty: true}
			env.OnWorkflow(journalwf.ReplaceJournalEntry, mock.Anything, replacement(want)).
				Return(&jt.ReplaceJournalEntryResult{JournalEntryID: 41}, nil).Once()

			env.ExecuteWorkflow(UpdateExpense, tt.UpdateExpenseInput{
				JournalEntryID: 41, BalanceLedgerAccountID: tc.balance.ID,
				Amount: decimal.RequireFromString("12.50"), OccurredAt: occurredAt, Lines: tc.lines,
			})

			require.NoError(s.T(), env.GetWorkflowError())
			var got *tt.UpdateResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), &tt.UpdateResult{JournalEntryID: 41}, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestUpdateExpense_Errors checks that an invalid request, or a balance or a
// category that cannot play its role, fails before anything is replaced, since
// ReplaceJournalEntry is mocked only where a case reaches it, and that a
// failing child workflow's error is returned.
func (s *WorkflowUnitTestSuite) TestUpdateExpense_Errors() {
	tests := []struct {
		name string
		// entry, balance, and category are the ids the request names.
		entry, balance, category int64
		lines                    []tt.Split
		// unknownAccount and unknownCategory make that retrieval fail.
		unknownAccount, unknownCategory int64
		// replaceErr is what ReplaceJournalEntry fails with, when reached.
		replaceErr string
		// counterpartyErr is what CreateCounterparty fails with, when reached.
		counterpartyErr string
		wantError       string
	}{
		{name: "an invalid request", balance: cash.ID, category: groceries.ID, wantError: "validation error"},
		{name: "a balance that is a shared account", entry: 41, balance: income.ID, category: groceries.ID, wantError: `invalid parameter: "Income" is not a balance`},
		{name: "a balance of no financial account", entry: 41, balance: fxClearing.ID, category: groceries.ID, wantError: `invalid parameter: "FX clearing" is not a balance`},
		{name: "a category of the other kind", entry: 41, balance: cash.ID, category: salary.ID, wantError: `invalid parameter: "Salary" is an income category, not an expense one`},
		{
			name: "a line of the other kind", entry: 41, balance: cash.ID,
			lines:     []tt.Split{{CategoryID: groceries.ID, Amount: decimal.NewFromInt(10)}, {CategoryID: salary.ID, Amount: decimal.RequireFromString("2.50")}},
			wantError: `invalid parameter: "Salary" is an income category, not an expense one`,
		},
		{
			name: "a first line of the other kind", entry: 41, balance: cash.ID,
			lines:     []tt.Split{{CategoryID: salary.ID, Amount: decimal.NewFromInt(10)}, {CategoryID: groceries.ID, Amount: decimal.RequireFromString("2.50")}},
			wantError: `invalid parameter: "Salary" is an income category, not an expense one`,
		},
		{name: "an unknown category", entry: 41, balance: cash.ID, category: 999, unknownCategory: 999, wantError: "retrieve category 999"},
		{name: "an unknown account", entry: 41, balance: 999, category: groceries.ID, unknownAccount: 999, wantError: "retrieve ledger account 999"},
		{name: "a counterparty that cannot be created", entry: 41, balance: cash.ID, category: groceries.ID, counterpartyErr: "insert counterparty: connection reset", wantError: `counterparty "Esselunga"`},
		{name: "an unknown entry", entry: 41, balance: cash.ID, category: groceries.ID, replaceErr: "resource JournalEntry not found with ID: 41", wantError: "update expense: "},
		{name: "a closed account the entry never touched", entry: 41, balance: cash.ID, category: groceries.ID, replaceErr: "resource LedgerAccount with ID: 100 is closed", wantError: "resource LedgerAccount with ID: 100 is closed"},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			env := s.NewTestWorkflowEnvironment()
			if tc.unknownAccount != 0 {
				env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, act.RetrieveLedgerAccountParams{ID: tc.unknownAccount}).
					Return(nil, errors.New("resource LedgerAccount not found"))
			}
			if tc.unknownCategory != 0 {
				env.OnWorkflow(categorieswf.RetrieveCategory, mock.Anything, ct.RetrieveCategoryParams{ID: tc.unknownCategory}).
					Return(nil, errors.New("resource Category not found"))
			}
			if tc.replaceErr != "" {
				env.OnWorkflow(journalwf.ReplaceJournalEntry, mock.Anything, mock.Anything).Return(nil, errors.New(tc.replaceErr))
			}
			// The shop is named in every case, so one refused by the checks shows
			// it creates no counterparty.
			mockCreateCounterparty(env, tc.replaceErr != "", tc.counterpartyErr)
			mockLedgerAccounts(env)
			mockCategories(env)

			env.ExecuteWorkflow(UpdateExpense, tt.UpdateExpenseInput{
				JournalEntryID: tc.entry, BalanceLedgerAccountID: tc.balance, CategoryID: tc.category,
				Amount: decimal.RequireFromString("12.50"), OccurredAt: time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC),
				Lines:        tc.lines,
				Counterparty: shop.Name,
			})

			require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
		})
	}
}
