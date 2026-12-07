package transactions

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	ct "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	cpt "github.com/logicorg/ivfs/finance/common/types/counterpartytypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	categorieswf "github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	coownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	counterpartieswf "github.com/logicorg/ivfs/finance/workflows/ledger/counterparties"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"
)

type WorkflowUnitTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
}

func TestWorkflowUnitTestSuite(t *testing.T) { suite.Run(t, new(WorkflowUnitTestSuite)) }

// The ledger accounts the transactions are recorded between, as
// RetrieveLedgerAccount reports them: the balances of Revolut Personal (10)
// and of a mortgage (11), and the shared accounts, which belong to no
// financial account.
var (
	cash           = &model.LedgerAccount{ID: 100, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Name: "Cash", Kind: model.LedgerAccountAsset}
	cardBalance    = &model.LedgerAccount{ID: 101, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Name: "Card balance", Kind: model.LedgerAccountLiability}
	savingsVault   = &model.LedgerAccount{ID: 102, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Name: "Savings vault", Kind: model.LedgerAccountAsset}
	cashUSD        = &model.LedgerAccount{ID: 103, FinancialAccountID: ptr.Int64(10), CurrencyID: 2, Name: "Cash (USD)", Kind: model.LedgerAccountAsset}
	principal      = &model.LedgerAccount{ID: 104, FinancialAccountID: ptr.Int64(11), CurrencyID: 1, Name: "Principal", Kind: model.LedgerAccountLiability}
	expenses       = &model.LedgerAccount{ID: 200, CurrencyID: 1, Name: "Expenses", Kind: model.LedgerAccountExpense}
	expensesUSD    = &model.LedgerAccount{ID: 201, CurrencyID: 2, Name: "Expenses", Kind: model.LedgerAccountExpense}
	income         = &model.LedgerAccount{ID: 210, CurrencyID: 1, Name: "Income", Kind: model.LedgerAccountIncome}
	incomeUSD      = &model.LedgerAccount{ID: 211, CurrencyID: 2, Name: "Income", Kind: model.LedgerAccountIncome}
	openingBalance = &model.LedgerAccount{ID: 300, CurrencyID: 1, Name: "Opening balances", Kind: model.LedgerAccountEquity}
	fxClearing     = &model.LedgerAccount{ID: 301, CurrencyID: 1, Name: "FX clearing", Kind: model.LedgerAccountAsset}
	fxClearingUSD  = &model.LedgerAccount{ID: 302, CurrencyID: 2, Name: "FX clearing", Kind: model.LedgerAccountAsset}
)

// The categories an expense or an income names, as RetrieveCategory reports
// them. A closed one is still a category of an entry.
var (
	groceries = &model.Category{ID: 20, Name: "Groceries", Kind: model.LedgerAccountExpense}
	oldHobby  = &model.Category{ID: 21, Name: "Old hobby", Kind: model.LedgerAccountExpense, ClosedAt: ptr.NewPtr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))}
	interest  = &model.Category{ID: 22, Name: "Mortgage interest", Kind: model.LedgerAccountExpense}
	salary    = &model.Category{ID: 30, Name: "Salary", Kind: model.LedgerAccountIncome}
)

// The balances of Revolut Joint (12), a joint account of which Anna owns 0.3
// and Ben 0.2: its cash, and each co-owner's share balance.
var (
	jointCash = &model.LedgerAccount{ID: 105, FinancialAccountID: ptr.Int64(12), CurrencyID: 1, Name: "Cash", Kind: model.LedgerAccountAsset}
	shareAnna = &model.LedgerAccount{ID: 106, FinancialAccountID: ptr.Int64(12), CurrencyID: 1, Name: "Share: Anna", Kind: model.LedgerAccountLiability, CounterpartyID: ptr.Int64(62)}
	shareBen  = &model.LedgerAccount{ID: 107, FinancialAccountID: ptr.Int64(12), CurrencyID: 1, Name: "Share: Ben", Kind: model.LedgerAccountLiability, CounterpartyID: ptr.Int64(63)}
)

// mockLedgerAccounts lets RetrieveLedgerAccount find every fixture account,
// CreateLedgerAccount find the "Expenses" and "Income" account of each
// fixture currency, and ListShareBalances find Anna's and Ben's share
// balances for the joint cash, and none for any other balance. The mocks are
// optional, as each case uses only some.
func mockLedgerAccounts(env *testsuite.TestWorkflowEnvironment) {
	shared := []*model.LedgerAccount{expenses, expensesUSD, income, incomeUSD}
	balances := []*model.LedgerAccount{cash, cardBalance, savingsVault, cashUSD, principal, jointCash, shareAnna, shareBen}
	for _, account := range append(append(balances, openingBalance, fxClearing, fxClearingUSD), shared...) {
		env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, act.RetrieveLedgerAccountParams{ID: account.ID}).
			Return(&act.RetrieveLedgerAccountResult{LedgerAccount: account}, nil).Maybe()
	}
	for _, balance := range balances {
		listed := &cot.ListShareBalancesResult{ShareBalances: []cot.ShareBalance{}, Precision: 2}
		if balance == jointCash {
			listed.ShareBalances = []cot.ShareBalance{
				{LedgerAccountID: shareAnna.ID, CounterpartyID: *shareAnna.CounterpartyID, Share: decimal.RequireFromString("0.3")},
				{LedgerAccountID: shareBen.ID, CounterpartyID: *shareBen.CounterpartyID, Share: decimal.RequireFromString("0.2")},
			}
		}
		env.OnWorkflow(coownerswf.ListShareBalances, mock.Anything, cot.ListShareBalancesParams{BalanceLedgerAccountID: balance.ID}).
			Return(listed, nil).Maybe()
	}
	for _, account := range shared {
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
			CurrencyID: account.CurrencyID, Name: account.Name, Kind: account.Kind,
		}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: account.ID}, nil).Maybe()
	}
}

// mockCategories lets RetrieveCategory find every fixture category.
func mockCategories(env *testsuite.TestWorkflowEnvironment) {
	for _, category := range []*model.Category{groceries, oldHobby, interest, salary} {
		env.OnWorkflow(categorieswf.RetrieveCategory, mock.Anything, ct.RetrieveCategoryParams{ID: category.ID}).
			Return(&ct.RetrieveCategoryResult{Category: category}, nil).Maybe()
	}
}

// samePostings reports whether got books what want does, on the same accounts
// and with the same categories.
func samePostings(got, want []jt.PostingInput) bool {
	if len(got) != len(want) {
		return false
	}
	for i, posting := range want {
		sameCategory := (got[i].CategoryID == nil) == (posting.CategoryID == nil) &&
			(posting.CategoryID == nil || *got[i].CategoryID == *posting.CategoryID)
		if got[i].LedgerAccountID != posting.LedgerAccountID || got[i].Side != posting.Side ||
			!got[i].Amount.Equal(posting.Amount) || !sameCategory {
			return false
		}
	}
	return true
}

// sameCounterparty reports whether got and want name the same counterparty,
// or both none.
func sameCounterparty(got, want *int64) bool {
	return (got == nil) == (want == nil) && (got == nil || *got == *want)
}

// The counterparties an expense or an income names, as CreateCounterparty
// retrieves or creates them.
var (
	shop     = &model.Counterparty{ID: 60, Name: "Esselunga"}
	employer = &model.Counterparty{ID: 61, Name: "ACME"}
)

// mockCounterparties lets CreateCounterparty find every fixture counterparty
// by its name. The mocks are optional, as each case uses only some.
func mockCounterparties(env *testsuite.TestWorkflowEnvironment) {
	for _, counterparty := range []*model.Counterparty{shop, employer} {
		env.OnWorkflow(counterpartieswf.CreateCounterparty, mock.Anything, cpt.CreateCounterpartyInput{Name: counterparty.Name}).
			Return(&cpt.CreateCounterpartyResult{CounterpartyID: counterparty.ID}, nil).Maybe()
	}
}

// mockCreateCounterparty makes CreateCounterparty fail with err for the
// shop's name, or else retrieve the shop, once when reached and failing the
// workflow when not, so a case shows whether a refused transaction got that
// far.
func mockCreateCounterparty(env *testsuite.TestWorkflowEnvironment, reached bool, err string) {
	call := env.OnWorkflow(counterpartieswf.CreateCounterparty, mock.Anything, cpt.CreateCounterpartyInput{Name: shop.Name})
	switch {
	case err != "":
		call.Return(nil, errors.New(err)).Once()
	case reached:
		call.Return(&cpt.CreateCounterpartyResult{CounterpartyID: shop.ID}, nil).Once()
	default:
		call.Never()
	}
}

// nameOf is the name a transaction gives its counterparty, empty for none.
func nameOf(counterparty *model.Counterparty) string {
	if counterparty == nil {
		return ""
	}
	return counterparty.Name
}

// idOf is the id an entry gets for its counterparty, nil for none.
func idOf(counterparty *model.Counterparty) *int64 {
	if counterparty == nil {
		return nil
	}
	return &counterparty.ID
}

// entry matches the journal entry want by what it books rather than by its
// representation: a decimal such as 12.50 arrives as 12.5, equal in value but
// not in its fields.
func entry(want jt.PostJournalEntryInput) any {
	return mock.MatchedBy(func(got jt.PostJournalEntryInput) bool {
		sameDescription := (got.Description == nil) == (want.Description == nil) &&
			(got.Description == nil || *got.Description == *want.Description)
		if got.IdempotencyKey != want.IdempotencyKey || !got.OccurredAt.Equal(want.OccurredAt) || !sameDescription ||
			!sameCounterparty(got.CounterpartyID, want.CounterpartyID) || len(got.Metadata) != 0 || !slices.Equal(got.TagIDs, want.TagIDs) {
			return false
		}
		return samePostings(got.Postings, want.Postings)
	})
}

// replacement matches the replace want by what it books, as entry does, and
// checks that it carries no position movement.
func replacement(want jt.ReplaceJournalEntryInput) any {
	return mock.MatchedBy(func(got jt.ReplaceJournalEntryInput) bool {
		sameDescription := (got.Description == nil) == (want.Description == nil) &&
			(got.Description == nil || *got.Description == *want.Description)
		if got.JournalEntryID != want.JournalEntryID || !got.OccurredAt.Equal(want.OccurredAt) || !sameDescription ||
			!maps.Equal(got.Metadata, want.Metadata) || len(got.Movements) != 0 || !slices.Equal(got.TagIDs, want.TagIDs) ||
			got.UpdateCounterparty != want.UpdateCounterparty || !sameCounterparty(got.CounterpartyID, want.CounterpartyID) {
			return false
		}
		return samePostings(got.Postings, want.Postings)
	})
}

// soldSince is a holding an update left negative, as ReplaceJournalEntry
// reports it.
var soldSince = []lt.NegativeHolding{{FinancialAccountID: 10, FinancialAccountName: "Revolut Personal", AssetID: 7, AssetName: "ACME", Units: decimal.NewFromInt(-3)}}
