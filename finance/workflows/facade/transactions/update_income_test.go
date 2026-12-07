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

// TestUpdateIncome checks that an update replaces the entry with the postings
// RecordIncome would post, crediting "Income" with the category and debiting
// the balance, and returns the warnings of the replace.
func (s *WorkflowUnitTestSuite) TestUpdateIncome() {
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
		// ownedByMe makes the income all the person's.
		ownedByMe bool
		// coOwner is the counterparty id of the co-owner who owns the income, 0
		// for none; the request then names no category.
		coOwner int64
		// postings are those the entry is replaced with, when not the balance's
		// debit and the credit of "Income".
		postings []jt.PostingInput
	}{
		{name: "a cashback onto the card, with a note and a tag", balance: cardBalance, description: "October salary", tags: []int64{5}},
		{name: "into a joint account, now all the person's", balance: jointCash, ownedByMe: true},
		{
			name: "into a joint account, now Anna's", balance: jointCash, coOwner: 62,
			postings: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingDebit},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit},
			},
		},
		{
			name: "into a joint account, split again", balance: jointCash,
			postings: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.RequireFromString("6.25"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.RequireFromString("3.75"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
				{LedgerAccountID: shareBen.ID, Amount: decimal.RequireFromString("2.50"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
		{name: "a salary into cash, without a note", balance: cash},
		{name: "an entry that was a trade", balance: cash, warnings: soldSince},
		{name: "paid by an employer, set or changed", balance: cash, counterparty: employer},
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
					{LedgerAccountID: tc.balance.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingDebit},
					{LedgerAccountID: income.ID, Amount: decimal.RequireFromString("12.50"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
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

			categoryID := salary.ID
			if tc.coOwner != 0 {
				categoryID = 0
			}
			env.ExecuteWorkflow(UpdateIncome, tt.UpdateIncomeInput{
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

// TestUpdateIncome_Errors checks that an invalid request, or a balance or a
// category that cannot play its role, fails before anything is replaced, since
// ReplaceJournalEntry is mocked only where a case reaches it, and that a
// failing child workflow's error is returned.
func (s *WorkflowUnitTestSuite) TestUpdateIncome_Errors() {
	tests := []struct {
		name string
		// entry, balance, and category are the ids the request names.
		entry, balance, category int64
		// unknownAccount and unknownCategory make that retrieval fail.
		unknownAccount, unknownCategory int64
		// replaceErr is what ReplaceJournalEntry fails with, when reached.
		replaceErr string
		// counterpartyErr is what CreateCounterparty fails with, when reached.
		counterpartyErr string
		wantError       string
	}{
		{name: "an invalid request", balance: cash.ID, category: salary.ID, wantError: "validation error"},
		{name: "a balance that is a shared account", entry: 41, balance: expenses.ID, category: salary.ID, wantError: `invalid parameter: "Expenses" is not a balance`},
		{name: "a balance of no financial account", entry: 41, balance: fxClearing.ID, category: salary.ID, wantError: `invalid parameter: "FX clearing" is not a balance`},
		{name: "a category of the other kind", entry: 41, balance: cash.ID, category: groceries.ID, wantError: `invalid parameter: "Groceries" is an expense category, not an income one`},
		{name: "an unknown category", entry: 41, balance: cash.ID, category: 999, unknownCategory: 999, wantError: "retrieve category 999"},
		{name: "an unknown account", entry: 41, balance: 999, category: salary.ID, unknownAccount: 999, wantError: "retrieve ledger account 999"},
		{name: "a counterparty that cannot be created", entry: 41, balance: cash.ID, category: salary.ID, counterpartyErr: "insert counterparty: connection reset", wantError: `counterparty "Esselunga"`},
		{name: "an unknown entry", entry: 41, balance: cash.ID, category: salary.ID, replaceErr: "resource JournalEntry not found with ID: 41", wantError: "update income: "},
		{name: "a closed account the entry never touched", entry: 41, balance: cash.ID, category: salary.ID, replaceErr: "resource LedgerAccount with ID: 100 is closed", wantError: "resource LedgerAccount with ID: 100 is closed"},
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

			env.ExecuteWorkflow(UpdateIncome, tt.UpdateIncomeInput{
				JournalEntryID: tc.entry, BalanceLedgerAccountID: tc.balance, CategoryID: tc.category,
				Amount: decimal.RequireFromString("12.50"), OccurredAt: time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC),
				Counterparty: shop.Name,
			})

			require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
		})
	}
}
