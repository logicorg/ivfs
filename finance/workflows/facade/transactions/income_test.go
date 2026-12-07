package transactions

import (
	"errors"
	"time"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	ct "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	categorieswf "github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	coownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestRecordIncome checks that an income credits "Income" in the balance's
// currency with the category on that posting, debits the balance it arrives
// in, an asset or a liability alike, and is posted with the key prefixed by
// its type.
func (s *WorkflowUnitTestSuite) TestRecordIncome() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)
	amount := decimal.RequireFromString("2000.50")

	tests := []struct {
		name     string
		balance  *model.LedgerAccount
		category *model.Category
		// account is the shared account the category's side is booked on.
		account     *model.LedgerAccount
		description string
		tags        []int64
		// counterparty is the one the transaction names, nil for none.
		counterparty *model.Counterparty
	}{
		{name: "a salary into cash, with a note and a tag", balance: cash, category: salary, account: income, description: "October salary", tags: []int64{5}},
		{name: "a cashback onto the card, without a note", balance: cardBalance, category: salary, account: income},
		{name: "paid in dollars", balance: cashUSD, category: salary, account: incomeUSD},
		{name: "paid by an employer", balance: cash, category: salary, account: income, counterparty: employer},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			env := s.NewTestWorkflowEnvironment()
			mockLedgerAccounts(env)
			mockCategories(env)
			mockCounterparties(env)
			want := jt.PostJournalEntryInput{
				IdempotencyKey: "income:77ab",
				OccurredAt:     occurredAt,
				Postings: []jt.PostingInput{
					{LedgerAccountID: tc.balance.ID, Amount: amount, Side: model.PostingDebit},
					{LedgerAccountID: tc.account.ID, Amount: amount, Side: model.PostingCredit, CategoryID: ptr.Int64(tc.category.ID)},
				},
			}
			if tc.description != "" {
				want.Description = ptr.NewPtr(tc.description)
			}
			want.TagIDs = tc.tags
			want.CounterpartyID = idOf(tc.counterparty)
			env.OnWorkflow(journalwf.PostJournalEntry, mock.Anything, entry(want)).
				Return(&jt.PostJournalEntryResult{JournalEntryID: 43}, nil).Once()

			env.ExecuteWorkflow(RecordIncome, tt.RecordIncomeInput{
				IdempotencyKey: "77ab", BalanceLedgerAccountID: tc.balance.ID, CategoryID: tc.category.ID,
				Amount: amount, OccurredAt: occurredAt, Description: tc.description,
				TagIDs: tc.tags, Counterparty: nameOf(tc.counterparty),
			})

			require.NoError(s.T(), env.GetWorkflowError())
			var got *tt.RecordResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), &tt.RecordResult{JournalEntryID: 43}, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestRecordIncome_Joint checks that an income arriving in a joint account's
// balance credits each co-owner's share balance with their part, rounded
// half-even, and "Income" with the rest, and that one arriving in a share
// balance is not split. An income the person owns is not split either, and
// one a co-owner owns, such as their deposit, goes whole onto their share
// balance, with no category.
func (s *WorkflowUnitTestSuite) TestRecordIncome_Joint() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		balance *model.LedgerAccount
		amount  string
		// ownedByMe keeps the whole amount the person's.
		ownedByMe bool
		// coOwner is the counterparty id of the co-owner who owns the whole
		// amount, which then names no category.
		coOwner int64
		want    []jt.PostingInput
	}{
		{
			name: "a refund, all the person's", balance: jointCash, amount: "100", ownedByMe: true,
			want: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(100), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
		{
			name: "Anna's deposit", balance: jointCash, amount: "500", coOwner: 62,
			want: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.NewFromInt(500), Side: model.PostingDebit},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.NewFromInt(500), Side: model.PostingCredit},
			},
		},
		{
			name: "owned by the person, into an account that is not joint", balance: cash, amount: "100", ownedByMe: true,
			want: []jt.PostingInput{
				{LedgerAccountID: cash.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(100), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
		{
			name: "a salary, shared", balance: jointCash, amount: "100",
			want: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(50), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.NewFromInt(30), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
				{LedgerAccountID: shareBen.ID, Amount: decimal.NewFromInt(20), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
		{
			name: "five cents, Ben's part rounded away", balance: jointCash, amount: "0.05",
			want: []jt.PostingInput{
				{LedgerAccountID: jointCash.ID, Amount: decimal.RequireFromString("0.05"), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.RequireFromString("0.03"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
				{LedgerAccountID: shareAnna.ID, Amount: decimal.RequireFromString("0.02"), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
		{
			name: "arriving in a share balance, not split", balance: shareAnna, amount: "100",
			want: []jt.PostingInput{
				{LedgerAccountID: shareAnna.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(100), Side: model.PostingCredit, CategoryID: ptr.Int64(salary.ID)},
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			env := s.NewTestWorkflowEnvironment()
			mockLedgerAccounts(env)
			mockCategories(env)
			want := jt.PostJournalEntryInput{IdempotencyKey: "income:77ab", OccurredAt: occurredAt, Postings: tc.want}
			env.OnWorkflow(journalwf.PostJournalEntry, mock.Anything, entry(want)).
				Return(&jt.PostJournalEntryResult{JournalEntryID: 43}, nil).Once()

			input := tt.RecordIncomeInput{
				IdempotencyKey: "77ab", BalanceLedgerAccountID: tc.balance.ID, CategoryID: salary.ID,
				Amount: decimal.RequireFromString(tc.amount), OccurredAt: occurredAt,
				OwnedByMe: tc.ownedByMe, OwnedByCoOwnerID: tc.coOwner,
			}
			if tc.coOwner != 0 {
				input.CategoryID = 0
			}
			env.ExecuteWorkflow(RecordIncome, input)

			require.NoError(s.T(), env.GetWorkflowError())
			var got *tt.RecordResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), &tt.RecordResult{JournalEntryID: 43}, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestRecordIncome_Errors checks that an invalid request, or a balance or a
// category that cannot play its role, fails before anything is posted, since
// PostJournalEntry is mocked only where a case reaches it, and that a failing
// child workflow's error is returned.
func (s *WorkflowUnitTestSuite) TestRecordIncome_Errors() {
	tests := []struct {
		name string
		// key, balance, and category are what the request names.
		key               string
		balance, category int64
		// unknownAccount and unknownCategory make that retrieval fail.
		unknownAccount, unknownCategory int64
		// accountErr and postErr are what CreateLedgerAccount and
		// PostJournalEntry fail with, when reached.
		accountErr, postErr string
		// counterpartyErr is what CreateCounterparty fails with, when reached.
		counterpartyErr string
		// shareBalancesErr is what ListShareBalances fails with.
		shareBalancesErr string
		// coOwner is the counterparty id the request says owns the amount.
		coOwner   int64
		wantError string
	}{
		{name: "owned by someone who is not a co-owner", key: "77ab", balance: jointCash.ID, coOwner: 99, wantError: `counterparty 99 is not a co-owner of the account "Cash" belongs to`},
		{name: "owned by a co-owner, into an account that is not joint", key: "77ab", balance: cash.ID, coOwner: 62, wantError: "counterparty 62 is not a co-owner"},
		{name: "owned by a co-owner, into a shared account", key: "77ab", balance: expenses.ID, coOwner: 62, wantError: `"Expenses" is not a balance`},
		{name: "an invalid request", balance: cash.ID, category: salary.ID, wantError: "validation error"},
		{name: "a balance that is a shared account", key: "77ab", balance: expenses.ID, category: salary.ID, wantError: `invalid parameter: "Expenses" is not a balance`},
		{name: "a balance of no financial account", key: "77ab", balance: fxClearing.ID, category: salary.ID, wantError: `invalid parameter: "FX clearing" is not a balance`},
		{name: "a category of the other kind", key: "77ab", balance: cash.ID, category: groceries.ID, wantError: `invalid parameter: "Groceries" is an expense category, not an income one`},
		{name: "an unknown account", key: "77ab", balance: 999, category: salary.ID, unknownAccount: 999, wantError: "retrieve ledger account 999"},
		{name: "an unknown category", key: "77ab", balance: cash.ID, category: 999, unknownCategory: 999, wantError: "retrieve category 999"},
		{name: "a shared account that cannot be found", key: "77ab", balance: cash.ID, category: salary.ID, accountErr: "resource Currency with ID: 1 is closed", wantError: "find the Income account of currency 1"},
		{
			name: "a joint account whose co-owner has no share balance", key: "77ab", balance: jointCash.ID, category: salary.ID,
			shareBalancesErr: "co-owner Ben has no share balance", wantError: "co-owner Ben has no share balance",
		},
		{name: "a counterparty that cannot be created", key: "77ab", balance: cash.ID, category: salary.ID, counterpartyErr: "insert counterparty: connection reset", wantError: `counterparty "Esselunga"`},
		{name: "a failed posting", key: "77ab", balance: cash.ID, category: salary.ID, postErr: "resource LedgerAccount with ID: 100 is closed", wantError: "resource LedgerAccount with ID: 100 is closed"},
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
			if tc.accountErr != "" {
				env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, mock.Anything).Return(nil, errors.New(tc.accountErr))
			}
			if tc.postErr != "" {
				env.OnWorkflow(journalwf.PostJournalEntry, mock.Anything, mock.Anything).Return(nil, errors.New(tc.postErr))
			}
			if tc.shareBalancesErr != "" {
				env.OnWorkflow(coownerswf.ListShareBalances, mock.Anything, mock.Anything).Return(nil, errors.New(tc.shareBalancesErr))
			}
			// The shop is named in every case, so one refused by the checks shows
			// it creates no counterparty.
			mockCreateCounterparty(env, tc.postErr != "", tc.counterpartyErr)
			mockLedgerAccounts(env)
			mockCategories(env)

			env.ExecuteWorkflow(RecordIncome, tt.RecordIncomeInput{
				IdempotencyKey: tc.key, BalanceLedgerAccountID: tc.balance, CategoryID: tc.category,
				Amount: decimal.RequireFromString("2000.50"), OccurredAt: time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC),
				Counterparty: shop.Name, OwnedByCoOwnerID: tc.coOwner,
			})

			require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
		})
	}
}
