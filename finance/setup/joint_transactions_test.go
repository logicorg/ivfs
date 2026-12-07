package setup

import (
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	ct "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	"github.com/logicorg/ivfs/finance/workflows/facade/accountsetup"
	"github.com/logicorg/ivfs/finance/workflows/facade/transactions"
	"github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// Test_JointTransactions records an expense and an income on a joint account
// through the transactions facade, against the real workflows, activities,
// and database. It checks what the mocked tests cannot: that the co-owners'
// share balances are found and that the split entries are accepted by the
// ledger.
func (s *UnitTestSuite) Test_JointTransactions() {
	var opened ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Joint", CreateInstitution: true,
		Currencies: []ast.CurrencyBalance{{Code: "EUR", OpeningBalance: decimal.NewFromInt(1000)}},
		CoOwners: []ast.CoOwner{
			{Name: "Anna", Share: decimal.RequireFromString("0.3")},
			{Name: "Ben", Share: decimal.RequireFromString("0.2")},
		},
	}, &opened)
	balances := map[string]int64{}
	for _, balance := range opened.Balances.Balances {
		balances[balance.LedgerAccountName] = balance.LedgerAccountID
	}
	var groceries, interest ct.CategoryResult
	s.runWorkflow(categories.CreateCategory, ct.CreateCategoryInput{Name: "Groceries", Kind: model.LedgerAccountExpense}, &groceries)
	s.runWorkflow(categories.CreateCategory, ct.CreateCategoryInput{Name: "Interest", Kind: model.LedgerAccountIncome}, &interest)
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	// Groceries for 100: Anna owes 30 of it and Ben 20, so 50 is the person's.

	s.runWorkflow(transactions.RecordExpense, tt.RecordExpenseInput{
		IdempotencyKey: "groceries", BalanceLedgerAccountID: balances["Cash"], CategoryID: groceries.CategoryID,
		Amount: decimal.NewFromInt(100), OccurredAt: occurredAt,
	}, nil)
	s.requireBalance(balances["Cash"], 900)
	s.requireBalance(balances["Share: Anna"], 270)
	s.requireBalance(balances["Share: Ben"], 180)

	// Interest of 10, of which Anna's part is 3 and Ben's 2.

	s.runWorkflow(transactions.RecordIncome, tt.RecordIncomeInput{
		IdempotencyKey: "interest", BalanceLedgerAccountID: balances["Cash"], CategoryID: interest.CategoryID,
		Amount: decimal.NewFromInt(10), OccurredAt: occurredAt,
	}, nil)
	s.requireBalance(balances["Cash"], 910)
	s.requireBalance(balances["Share: Anna"], 273)
	s.requireBalance(balances["Share: Ben"], 182)
}
