package reporting

import (
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Test_LedgerAccountBalance checks that a balance is reported in the account's
// natural direction, cut off at the requested instant, and together with the
// account's name, kind, and currency code, whether it is closed, the co-owner
// of a share balance, and its opening entry whatever the cut-off. The
// entries are seeded once and only read by the cases, since a posted entry
// cannot be deleted.
func (s *UnitTestSuite) Test_LedgerAccountBalance() {
	fixture := s.buildReportingFixture(s.T())

	cash := &model.LedgerAccount{FinancialAccountID: &fixture.BankFinancialAccount.ID, CurrencyID: fixture.Currency.ID, Name: "Revolut EUR", Kind: model.LedgerAccountAsset}
	card := &model.LedgerAccount{CurrencyID: fixture.Currency.ID, Name: "Credit card", Kind: model.LedgerAccountLiability}
	salary := &model.LedgerAccount{CurrencyID: fixture.Currency.ID, Name: "Salary", Kind: model.LedgerAccountIncome}
	groceries := &model.LedgerAccount{CurrencyID: fixture.Currency.ID, Name: "Groceries", Kind: model.LedgerAccountExpense}
	closedAt := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	gifts := &model.LedgerAccount{CurrencyID: fixture.Currency.ID, Name: "Gifts", Kind: model.LedgerAccountExpense, ClosedAt: &closedAt}
	savings := &model.LedgerAccount{FinancialAccountID: &fixture.BankFinancialAccount.ID, CurrencyID: fixture.Currency.ID, Name: "Savings", Kind: model.LedgerAccountAsset}
	opening := &model.LedgerAccount{CurrencyID: fixture.Currency.ID, Name: "Opening balances", Kind: model.LedgerAccountEquity}
	for _, account := range []*model.LedgerAccount{cash, card, salary, groceries, gifts, savings, opening} {
		temporaltesting.Insert(s.T(), s.DB, account)
	}
	anna := &model.Counterparty{Name: "Anna"}
	temporaltesting.Insert(s.T(), s.DB, anna)
	temporaltesting.InsertCoOwners(s.T(), s.DB, model.FinancialAccountCoOwner{
		FinancialAccountID: fixture.BankFinancialAccount.ID, CounterpartyID: anna.ID, Share: decimal.RequireFromString("0.5"),
	})
	annasShare := &model.LedgerAccount{
		FinancialAccountID: &fixture.BankFinancialAccount.ID, CurrencyID: fixture.Currency.ID, Name: "Share: Anna",
		Kind: model.LedgerAccountLiability, CounterpartyID: &anna.ID,
	}
	temporaltesting.Insert(s.T(), s.DB, annasShare)

	january := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	february := january.AddDate(0, 1, 0)
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, &model.JournalEntry{OccurredAt: january},
		model.Posting{LedgerAccountID: cash.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingDebit},
		model.Posting{LedgerAccountID: salary.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingCredit},
	)
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, &model.JournalEntry{OccurredAt: february},
		model.Posting{LedgerAccountID: groceries.ID, Amount: decimal.NewFromInt(30), Side: model.PostingDebit},
		model.Posting{LedgerAccountID: card.ID, Amount: decimal.NewFromInt(30), Side: model.PostingCredit},
	)

	december := january.AddDate(0, -1, 0)
	openingEntry := &model.JournalEntry{OccurredAt: december, IdempotencyKey: ptr.NewPtr(jt.OpeningBalanceKey(savings.ID))}
	temporaltesting.InsertPostedJournalEntry(s.T(), s.DB, openingEntry,
		model.Posting{LedgerAccountID: savings.ID, Amount: decimal.NewFromInt(200), Side: model.PostingDebit},
		model.Posting{LedgerAccountID: opening.ID, Amount: decimal.NewFromInt(200), Side: model.PostingCredit},
	)

	tests := map[string]struct {
		account     func() *model.LedgerAccount
		at          time.Time
		wantBalance int64
		// wantOpening is the opening amount, when the account has one.
		wantOpening *int64
	}{
		"an asset, debit-normal":     {account: func() *model.LedgerAccount { return cash }, wantBalance: 1000},
		"a liability, credit-normal": {account: func() *model.LedgerAccount { return card }, wantBalance: 30},
		"income, credit-normal":      {account: func() *model.LedgerAccount { return salary }, wantBalance: 1000},
		"an expense, debit-normal":   {account: func() *model.LedgerAccount { return groceries }, wantBalance: 30},
		"before its first entry":     {account: func() *model.LedgerAccount { return groceries }, at: january, wantBalance: 0},
		"at the instant of an entry": {account: func() *model.LedgerAccount { return cash }, at: january, wantBalance: 1000},
		"a closed account":           {account: func() *model.LedgerAccount { return gifts }, wantBalance: 0},
		"a co-owner's share balance": {account: func() *model.LedgerAccount { return annasShare }, wantBalance: 0},
		"with an opening balance": {
			account: func() *model.LedgerAccount { return savings }, wantBalance: 200, wantOpening: ptr.NewPtr(int64(200)),
		},
		"with an opening balance, cut off before it": {
			account: func() *model.LedgerAccount { return savings }, at: december.Add(-time.Hour), wantBalance: 0, wantOpening: ptr.NewPtr(int64(200)),
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			account := tc.account()
			activityResult, err := s.Env.ExecuteActivity(s.ra.LedgerAccountBalance, jt.LedgerAccountBalanceParams{LedgerAccountID: account.ID, At: tc.at})
			require.NoError(s.T(), err)

			var got jt.LedgerAccountBalanceResult
			require.NoError(s.T(), activityResult.Get(&got))
			require.Truef(s.T(), got.Balance.Equal(decimal.NewFromInt(tc.wantBalance)), "balance %s, want %d", got.Balance, tc.wantBalance)
			got.Balance = decimal.Decimal{}
			var wantOpening *jt.OpeningBalance
			if tc.wantOpening != nil {
				require.NotNil(s.T(), got.OpeningBalance)
				require.Truef(s.T(), got.OpeningBalance.Amount.Equal(decimal.NewFromInt(*tc.wantOpening)), "opening %s, want %d", got.OpeningBalance.Amount, *tc.wantOpening)
				require.True(s.T(), december.Equal(got.OpeningBalance.At))
				wantOpening = &jt.OpeningBalance{JournalEntryID: openingEntry.ID, Amount: got.OpeningBalance.Amount, At: got.OpeningBalance.At}
			}
			require.Equal(s.T(), jt.LedgerAccountBalanceResult{
				LedgerAccountID:   account.ID,
				LedgerAccountName: account.Name,
				Kind:              account.Kind,
				CurrencyID:        fixture.Currency.ID,
				CurrencyCode:      "EUR",
				Closed:            account.ClosedAt != nil,
				CoOwnerID:         account.CounterpartyID,
				OpeningBalance:    wantOpening,
			}, got)
		})
	}
}

func (s *UnitTestSuite) Test_LedgerAccountBalance_Errors() {
	tests := map[string]struct {
		ledgerAccountID int64
		wantError       string
	}{
		"no id":         {ledgerAccountID: 0, wantError: "invalid parameter"},
		"a negative id": {ledgerAccountID: -1, wantError: "invalid parameter"},
		"an unknown id": {ledgerAccountID: 999999, wantError: "resource LedgerAccount not found"},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			_, err := s.Env.ExecuteActivity(s.ra.LedgerAccountBalance, jt.LedgerAccountBalanceParams{LedgerAccountID: tc.ledgerAccountID})
			require.ErrorContains(s.T(), err, tc.wantError)
		})
	}
}
