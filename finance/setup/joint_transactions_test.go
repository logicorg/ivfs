package setup

import (
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	ct "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	"github.com/logicorg/ivfs/finance/workflows/facade/accountsetup"
	"github.com/logicorg/ivfs/finance/workflows/facade/transactions"
	"github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// Test_JointTransactions records expenses and incomes on a joint account
// through the transactions facade, against the real workflows, activities,
// and database, shared and owned by one of the owners. It checks what the
// mocked tests cannot: that the co-owners' share balances are found and that
// the entries are accepted by the ledger.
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

	// Anna puts in 500 of her own and takes 80 out for her shoes, and the
	// person buys a book of their own for 10: none of it is split.

	var shareAnna model.LedgerAccount
	temporaltesting.Retrieve(s.T(), s.DB, &shareAnna, balances["Share: Anna"])
	s.runWorkflow(transactions.RecordIncome, tt.RecordIncomeInput{
		IdempotencyKey: "deposit", BalanceLedgerAccountID: balances["Cash"], OwnedByCoOwnerID: *shareAnna.CounterpartyID,
		Amount: decimal.NewFromInt(500), OccurredAt: occurredAt,
	}, nil)
	s.runWorkflow(transactions.RecordExpense, tt.RecordExpenseInput{
		IdempotencyKey: "shoes", BalanceLedgerAccountID: balances["Cash"], OwnedByCoOwnerID: *shareAnna.CounterpartyID,
		Amount: decimal.NewFromInt(80), OccurredAt: occurredAt,
	}, nil)
	s.runWorkflow(transactions.RecordExpense, tt.RecordExpenseInput{
		IdempotencyKey: "book", BalanceLedgerAccountID: balances["Cash"], CategoryID: groceries.CategoryID, OwnedByMe: true,
		Amount: decimal.NewFromInt(10), OccurredAt: occurredAt,
	}, nil)
	s.requireBalance(balances["Cash"], 1320)
	s.requireBalance(balances["Share: Anna"], 693)
	s.requireBalance(balances["Share: Ben"], 182)
}
