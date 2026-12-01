package investments

import (
	"errors"
	"slices"
	"testing"
	"time"

	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	catt "github.com/logicorg/ivfs/finance/common/types/categorytypes"
	ct "github.com/logicorg/ivfs/finance/common/types/currencytypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	pft "github.com/logicorg/ivfs/finance/common/types/portfoliotypes"
	currencieswf "github.com/logicorg/ivfs/finance/workflows/currencies"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	categorieswf "github.com/logicorg/ivfs/finance/workflows/ledger/categories"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.temporal.io/sdk/testsuite"
)

type WorkflowUnitTestSuite struct {
	suite.Suite
	testsuite.WorkflowTestSuite
}

func TestWorkflowUnitTestSuite(t *testing.T) { suite.Run(t, new(WorkflowUnitTestSuite)) }

// ibkr is the brokerage account the trades are made in. It holds "Cash" and
// "Investments" in EUR, and only "Cash" in USD.
const ibkr int64 = 20

var (
	euro   = &model.Currency{ID: 1, Code: "EUR", Precision: 2}
	dollar = &model.Currency{ID: 2, Code: "USD", Precision: 2}

	cash        = model.LedgerAccount{ID: 500, FinancialAccountID: ptr.Int64(ibkr), CurrencyID: 1, Name: "Cash", Kind: model.LedgerAccountAsset}
	investments = model.LedgerAccount{ID: 501, FinancialAccountID: ptr.Int64(ibkr), CurrencyID: 1, Name: "investments", Kind: model.LedgerAccountAsset}
	cashUSD     = model.LedgerAccount{ID: 502, FinancialAccountID: ptr.Int64(ibkr), CurrencyID: 2, Name: "Cash", Kind: model.LedgerAccountAsset}

	// The shared accounts a vest's categories are booked on, in EUR as ibkr's
	// investments are.
	income   = model.LedgerAccount{ID: 600, CurrencyID: 1, Name: "Income", Kind: model.LedgerAccountIncome}
	expenses = model.LedgerAccount{ID: 601, CurrencyID: 1, Name: "Expenses", Kind: model.LedgerAccountExpense}

	// The equity accounts a transfer in of a known cost is booked against, in
	// EUR.
	openingBalances = model.LedgerAccount{ID: 700, CurrencyID: 1, Name: "Opening balances", Kind: model.LedgerAccountEquity}
	contributions   = model.LedgerAccount{ID: 701, CurrencyID: 1, Name: "Contributions", Kind: model.LedgerAccountEquity}

	// The categories a vest names, which have no currency. A closed one is
	// still a category of an entry.
	compensation = model.Category{ID: 30, Name: "RSU compensation", Kind: model.LedgerAccountIncome}
	taxWithheld  = model.Category{ID: 31, Name: "Tax withheld", Kind: model.LedgerAccountExpense}
	oldPlan      = model.Category{ID: 32, Name: "Old plan", Kind: model.LedgerAccountIncome, ClosedAt: ptr.NewPtr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))}
)

// unknownCategory is an ID no category has.
const unknownCategory int64 = 999

// mockCategories lets a vest retrieve its categories by ID, failing on
// unknownCategory as RetrieveCategory does, and find the "Income" and
// "Expenses" accounts in EUR. The mocks are optional, as a vest reads one
// category or two.
func mockCategories(env *testsuite.TestWorkflowEnvironment) {
	for _, category := range []model.Category{compensation, taxWithheld, oldPlan} {
		env.OnWorkflow(categorieswf.RetrieveCategory, mock.Anything, catt.RetrieveCategoryParams{ID: category.ID}).
			Return(&catt.RetrieveCategoryResult{Category: &category}, nil).Maybe()
	}
	env.OnWorkflow(categorieswf.RetrieveCategory, mock.Anything, catt.RetrieveCategoryParams{ID: unknownCategory}).
		Return(nil, errors.New("resource Category not found with ID: 999")).Maybe()
	for _, account := range []model.LedgerAccount{income, expenses} {
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
			CurrencyID: account.CurrencyID, Name: account.Name, Kind: account.Kind,
		}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: account.ID}, nil).Maybe()
	}
}

// mockEquityAccounts lets a transfer in find the equity accounts in EUR. The
// mocks are optional, as a transfer in books against one or none.
func mockEquityAccounts(env *testsuite.TestWorkflowEnvironment) {
	for _, account := range []model.LedgerAccount{openingBalances, contributions} {
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
			CurrencyID: account.CurrencyID, Name: account.Name, Kind: account.Kind,
		}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: account.ID}, nil).Maybe()
	}
}

// checking is an account that holds no investments.
const checking int64 = 21

// mockInvestments lets a transfer in of an unknown cost find the "Investments"
// balance of ibkr, and none of checking. The mocks are optional, as only that
// shape looks.
func mockInvestments(env *testsuite.TestWorkflowEnvironment) {
	for account, balances := range map[int64][]model.LedgerAccount{ibkr: {investments}, checking: nil} {
		env.OnWorkflow(ledgeraccountswf.ListLedgerAccounts, mock.Anything, act.ListLedgerAccountsParams{
			FinancialAccountID: ptr.Int64(account),
			NameContains:       "Investments",
			Kinds:              []model.LedgerAccountKind{model.LedgerAccountAsset},
			IncludeClosed:      true,
		}).Return(&act.ListLedgerAccountsResult{LedgerAccounts: balances}, nil).Maybe()
	}
}

// mockBrokerage lets the trades find the currencies, an unknown code failing
// as RetrieveCurrency does, and the balances of ibkr in each. The mocks are
// optional, as a case reads one currency or none.
func mockBrokerage(env *testsuite.TestWorkflowEnvironment) {
	for _, currency := range []*model.Currency{euro, dollar} {
		env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, &ct.RetrieveCurrencyParams{Code: currency.Code}).
			Return(currency, nil).Maybe()
	}
	env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, &ct.RetrieveCurrencyParams{Code: "XYZ"}).
		Return(nil, errors.New("resource Currency not found with code: XYZ")).Maybe()

	for currencyID, balances := range map[int64][]model.LedgerAccount{euro.ID: {cash, investments}, dollar.ID: {cashUSD}} {
		env.OnWorkflow(ledgeraccountswf.ListLedgerAccounts, mock.Anything, act.ListLedgerAccountsParams{
			FinancialAccountID: ptr.Int64(ibkr),
			CurrencyID:         ptr.Int64(currencyID),
			Kinds:              []model.LedgerAccountKind{model.LedgerAccountAsset},
			IncludeClosed:      true,
		}).Return(&act.ListLedgerAccountsResult{LedgerAccounts: balances}, nil).Maybe()
	}
}

// requireTrade compares trades by value, as tradeInput does, so a builder's
// 1053.00 equals the 1053 a case wants.
func requireTrade(t *testing.T, want, got trade) {
	t.Helper()
	require.True(t, want.amount.Equal(got.amount), "amount: want %s, got %s", want.amount, got.amount)
	require.True(t, want.unitsDelta.Equal(got.unitsDelta), "units: want %s, got %s", want.unitsDelta, got.unitsDelta)
	require.Equal(t, want.costBasis == nil, got.costBasis == nil, "whether the trade has a cost basis")
	if want.costBasis != nil {
		require.True(t, want.costBasis.Equal(*got.costBasis), "cost basis: want %s, got %s", want.costBasis, got.costBasis)
	}
	want.amount, want.unitsDelta, want.costBasis = got.amount, got.unitsDelta, got.costBasis
	require.Equal(t, want, got)
}

// normalizeVest rewrites the decimals of a vest from their strings, so two
// vests recording the same values compare equal whatever their scale: 600.00
// and 600 both become 600.
func normalizeVest(v pft.RegisterVestInput) pft.RegisterVestInput {
	normalize := func(d decimal.Decimal) decimal.Decimal { return decimal.RequireFromString(d.String()) }
	v.Units, v.CostBasisAmount = normalize(v.Units), normalize(v.CostBasisAmount)
	postings := make([]jt.PostingInput, len(v.Entry.Postings))
	for i, posting := range v.Entry.Postings {
		posting.Amount = normalize(posting.Amount)
		postings[i] = posting
	}
	v.Entry.Postings = postings
	return v
}

// tradeInput matches the trade want by what it records rather than by its
// representation: a decimal such as 1053.00 arrives as 1053, equal in value
// but not in its fields.
func tradeInput(want pft.RegisterInvestmentTradeInput) any {
	sameDecimal := func(a, b *decimal.Decimal) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }
	sameID := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	sameString := func(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

	return mock.MatchedBy(func(got pft.RegisterInvestmentTradeInput) bool {
		if got.MovementKind() != want.MovementKind() || got.FinancialAccountID != want.FinancialAccountID || got.AssetID != want.AssetID ||
			!got.UnitsDelta.Equal(want.UnitsDelta) || !sameDecimal(got.CostBasisAmount, want.CostBasisAmount) ||
			!sameID(got.CostBasisCurrencyID, want.CostBasisCurrencyID) {
			return false
		}
		gotEntry, wantEntry := got.Entry, want.Entry
		if gotEntry.IdempotencyKey != wantEntry.IdempotencyKey || !gotEntry.OccurredAt.Equal(wantEntry.OccurredAt) ||
			!sameString(gotEntry.Description, wantEntry.Description) ||
			gotEntry.CounterpartyID != nil || len(gotEntry.Metadata) != 0 || len(gotEntry.Postings) != len(wantEntry.Postings) ||
			!slices.Equal(gotEntry.TagIDs, wantEntry.TagIDs) {
			return false
		}
		for i, posting := range wantEntry.Postings {
			if gotEntry.Postings[i].LedgerAccountID != posting.LedgerAccountID || gotEntry.Postings[i].Side != posting.Side ||
				!gotEntry.Postings[i].Amount.Equal(posting.Amount) {
				return false
			}
		}
		return true
	})
}
