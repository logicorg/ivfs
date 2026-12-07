package accountsetup

import (
	"errors"
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	ct "github.com/logicorg/ivfs/finance/common/types/currencytypes"
	it "github.com/logicorg/ivfs/finance/common/types/institutiontypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	currencieswf "github.com/logicorg/ivfs/finance/workflows/currencies"
	institutionwf "github.com/logicorg/ivfs/finance/workflows/institution"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	ledgercoownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	journalwf "github.com/logicorg/ivfs/finance/workflows/ledger/journal"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
)

// addBalanceFixtures is a savings vault added to Revolut Personal, in EUR, as
// the child workflows report it.
type addBalanceFixtures struct {
	euro            *model.Currency
	institution     *model.Institution
	account         *model.FinancialAccount
	vault           *model.LedgerAccount
	openingBalances *model.LedgerAccount
	fxClearing      *model.LedgerAccount
	// coOwners are the account's co-owners, none unless a case makes it joint.
	coOwners []model.FinancialAccountCoOwner
	// shares are the share balances of coOwners, in the same order.
	shares []*model.LedgerAccount
}

// joint is the fixtures with Anna owning half of the account.
func (f addBalanceFixtures) joint() addBalanceFixtures {
	f.coOwners = []model.FinancialAccountCoOwner{{
		FinancialAccountID: f.account.ID, CounterpartyID: 7, Share: decimal.RequireFromString("0.5"), Counterparty: &model.Counterparty{ID: 7, Name: "Anna"},
	}}
	f.shares = []*model.LedgerAccount{{ID: 101, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Currency: f.euro, Name: "Share: Anna", Kind: model.LedgerAccountLiability, CounterpartyID: ptr.Int64(7)}}
	return f
}

func newAddBalanceFixtures() addBalanceFixtures {
	euro := &model.Currency{ID: 1, Code: "EUR"}
	return addBalanceFixtures{
		euro:            euro,
		institution:     &model.Institution{ID: 2, Name: "Revolut"},
		account:         &model.FinancialAccount{ID: 10, InstitutionID: 2, Name: "Revolut Personal"},
		vault:           &model.LedgerAccount{ID: 100, FinancialAccountID: ptr.Int64(10), CurrencyID: 1, Currency: euro, Name: "Savings vault", Kind: model.LedgerAccountAsset},
		openingBalances: &model.LedgerAccount{ID: 200, CurrencyID: 1, Currency: euro, Name: "Opening balances", Kind: model.LedgerAccountEquity},
		fxClearing:      &model.LedgerAccount{ID: 201, CurrencyID: 1, Currency: euro, Name: "FX clearing", Kind: model.LedgerAccountAsset},
	}
}

// mockLookups mocks the currency, financial account, institution, and
// co-owner lookups.
func (f addBalanceFixtures) mockLookups(env *testsuite.TestWorkflowEnvironment) {
	env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, &ct.RetrieveCurrencyParams{Code: "EUR"}).Return(f.euro, nil)
	env.OnWorkflow(ledgeraccountswf.RetrieveFinancialAccount, mock.Anything, act.RetrieveFinancialAccountParams{ID: f.account.ID}).
		Return(&act.RetrieveFinancialAccountResult{FinancialAccount: f.account}, nil)
	env.OnWorkflow(institutionwf.RetrieveInstitution, mock.Anything, it.RetrieveInstitutionParams{ID: f.institution.ID}).
		Return(&it.RetrieveInstitutionResult{Institution: f.institution}, nil)
	env.OnWorkflow(ledgercoownerswf.ListCoOwners, mock.Anything, cot.ListCoOwnersParams{FinancialAccountID: f.account.ID}).
		Return(&cot.ListCoOwnersResult{CoOwners: f.coOwners}, nil)
}

// mockLedgerAccounts mocks creating and retrieving the vault and the shared
// accounts, as the child workflows would find or create them.
func (f addBalanceFixtures) mockLedgerAccounts(env *testsuite.TestWorkflowEnvironment) {
	for input, account := range map[act.CreateLedgerAccountInput]*model.LedgerAccount{
		{FinancialAccountID: nil, CurrencyID: 1, Name: "Opening balances", Kind: model.LedgerAccountEquity}: f.openingBalances,
		{FinancialAccountID: nil, CurrencyID: 1, Name: "FX clearing", Kind: model.LedgerAccountAsset}:       f.fxClearing,
	} {
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, input).Return(&act.CreateLedgerAccountResult{LedgerAccountID: account.ID}, nil)
	}
	env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
		FinancialAccountID: ptr.Int64(f.account.ID), CurrencyID: 1, Name: "Savings vault", Kind: model.LedgerAccountAsset,
	}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: f.vault.ID}, nil)
	for _, share := range f.shares {
		env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, act.CreateLedgerAccountInput{
			FinancialAccountID: ptr.Int64(f.account.ID), CurrencyID: 1, Name: share.Name, Kind: model.LedgerAccountLiability, CounterpartyID: share.CounterpartyID,
		}).Return(&act.CreateLedgerAccountResult{LedgerAccountID: share.ID}, nil)
	}
	for _, account := range append([]*model.LedgerAccount{f.vault, f.openingBalances, f.fxClearing}, f.shares...) {
		env.OnWorkflow(ledgeraccountswf.RetrieveLedgerAccount, mock.Anything, act.RetrieveLedgerAccountParams{ID: account.ID}).
			Return(&act.RetrieveLedgerAccountResult{LedgerAccount: account}, nil)
	}
}

// wantBalances are the result rows: the vault, the share balances, and the
// shared accounts.
func (f addBalanceFixtures) wantBalances() []act.AccountSummary {
	balances := []act.AccountSummary{{
		LedgerAccountID: 100, LedgerAccountName: "Savings vault", Kind: model.LedgerAccountAsset, CurrencyID: 1, CurrencyCode: "EUR",
		FinancialAccountID: ptr.Int64(10), FinancialAccountName: "Revolut Personal", InstitutionName: "Revolut",
	}}
	for _, share := range f.shares {
		balances = append(balances, act.AccountSummary{
			LedgerAccountID: share.ID, LedgerAccountName: share.Name, Kind: model.LedgerAccountLiability, CurrencyID: 1, CurrencyCode: "EUR",
			FinancialAccountID: ptr.Int64(10), FinancialAccountName: "Revolut Personal", InstitutionName: "Revolut",
		})
	}
	return append(balances,
		act.AccountSummary{LedgerAccountID: 200, LedgerAccountName: "Opening balances", Kind: model.LedgerAccountEquity, CurrencyID: 1, CurrencyCode: "EUR"},
		act.AccountSummary{LedgerAccountID: 201, LedgerAccountName: "FX clearing", Kind: model.LedgerAccountAsset, CurrencyID: 1, CurrencyCode: "EUR"},
	)
}

// openingEntry matches the opening balance want by value rather than by
// representation: a decimal such as 500.50 arrives as 500.5, equal in value
// but not in its fields.
func openingEntry(want jt.SetOpeningBalanceInput) any {
	return mock.MatchedBy(func(got jt.SetOpeningBalanceInput) bool {
		return got.LedgerAccountID == want.LedgerAccountID &&
			got.Amount.Equal(want.Amount) && got.At.Equal(want.At) && got.IfAbsent == want.IfAbsent
	})
}

// TestAddBalance checks that the balance is created under the financial
// account with the shared accounts of its currency, that its opening balance
// is set against "Opening balances" only if the balance has none yet,
// at the given instant or else at the time of the request, and that no entry
// is posted without an opening balance.
func (s *WorkflowUnitTestSuite) TestAddBalance() {
	f := newAddBalanceFixtures()
	start := time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)
	given := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		input ast.AddBalanceInput
		// postedAt is when the opening entry is expected, none if zero.
		postedAt time.Time
		// fixtures are what the child workflows find.
		fixtures addBalanceFixtures
	}{
		"to a joint account, whose co-owners get share balances in the currency": {
			input:    ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR"},
			fixtures: f.joint(),
		},
		"with an opening balance at a given instant": {
			input:    ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR", OpeningBalance: decimal.RequireFromString("500.50"), OpeningBalanceAt: given},
			postedAt: given,
			fixtures: f,
		},
		"with an opening balance at the time of the request": {
			input:    ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR", OpeningBalance: decimal.RequireFromString("500.50")},
			postedAt: start,
			fixtures: f,
		},
		"without an opening balance": {
			input:    ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR"},
			fixtures: f,
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			env.SetStartTime(start)
			tc.fixtures.mockLookups(env)
			tc.fixtures.mockLedgerAccounts(env)
			want := &ast.AddBalanceResult{Outcome: ast.OutcomeOpened, LedgerAccountID: 100, Balances: ast.Balances{Balances: tc.fixtures.wantBalances()}}
			if !tc.postedAt.IsZero() {
				env.OnWorkflow(journalwf.SetOpeningBalance, mock.Anything, openingEntry(jt.SetOpeningBalanceInput{
					LedgerAccountID: 100, Amount: decimal.RequireFromString("500.50"), At: tc.postedAt, IfAbsent: true,
				})).Return(&jt.SetOpeningBalanceResult{JournalEntryID: ptr.Int64(500)}, nil).Once()
				want.OpeningEntries = []ast.OpeningEntry{{LedgerAccountID: 100, JournalEntryID: 500}}
			}

			env.ExecuteWorkflow(AddBalance, tc.input)

			require.NoError(s.T(), env.GetWorkflowError())
			var got *ast.AddBalanceResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), want, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestAddBalance_Errors checks that an invalid request, an unknown currency, or
// a closed account or institution fails before any ledger account is created,
// since none of those child workflows is mocked, and that a failing step's
// error is returned.
func (s *WorkflowUnitTestSuite) TestAddBalance_Errors() {
	f := newAddBalanceFixtures()
	closedAt := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	input := ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR"}

	tests := map[string]struct {
		input     ast.AddBalanceInput
		mock      func(env *testsuite.TestWorkflowEnvironment)
		wantError string
	}{
		"an invalid request": {
			input:     ast.AddBalanceInput{FinancialAccountID: 10, CurrencyCode: "EUR"},
			mock:      func(*testsuite.TestWorkflowEnvironment) {},
			wantError: "validation error",
		},
		"an unknown currency": {
			input: input,
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, mock.Anything).Return(nil, errors.New("resource Currency not found"))
			},
			wantError: "retrieve currency EUR",
		},
		"a closed financial account": {
			input: input,
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, mock.Anything).Return(f.euro, nil)
				closed := *f.account
				closed.ClosedAt = &closedAt
				env.OnWorkflow(ledgeraccountswf.RetrieveFinancialAccount, mock.Anything, mock.Anything).
					Return(&act.RetrieveFinancialAccountResult{FinancialAccount: &closed}, nil)
			},
			wantError: "resource FinancialAccount with ID: 10 is closed",
		},
		"a closed institution": {
			input: input,
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, mock.Anything).Return(f.euro, nil)
				env.OnWorkflow(ledgeraccountswf.RetrieveFinancialAccount, mock.Anything, mock.Anything).
					Return(&act.RetrieveFinancialAccountResult{FinancialAccount: f.account}, nil)
				closed := *f.institution
				closed.ClosedAt = &closedAt
				env.OnWorkflow(institutionwf.RetrieveInstitution, mock.Anything, mock.Anything).
					Return(&it.RetrieveInstitutionResult{Institution: &closed}, nil)
			},
			wantError: "resource Institution with ID: 2 is closed",
		},
		"listing the co-owners fails": {
			input: input,
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(currencieswf.RetrieveCurrency, mock.Anything, mock.Anything).Return(f.euro, nil)
				env.OnWorkflow(ledgeraccountswf.RetrieveFinancialAccount, mock.Anything, mock.Anything).
					Return(&act.RetrieveFinancialAccountResult{FinancialAccount: f.account}, nil)
				env.OnWorkflow(institutionwf.RetrieveInstitution, mock.Anything, mock.Anything).
					Return(&it.RetrieveInstitutionResult{Institution: f.institution}, nil)
				env.OnWorkflow(ledgercoownerswf.ListCoOwners, mock.Anything, mock.Anything).Return(nil, errors.New("database down"))
			},
			wantError: "list the co-owners of financial account 10",
		},
		"creating the balance fails": {
			input: input,
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				f.mockLookups(env)
				env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, mock.Anything).Return(nil, errors.New("database down"))
			},
			wantError: "create ledger account Savings vault",
		},
		"the balance already has a different opening balance": {
			input: ast.AddBalanceInput{FinancialAccountID: 10, Name: "Savings vault", CurrencyCode: "EUR", OpeningBalance: decimal.NewFromInt(100)},
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				f.mockLookups(env)
				f.mockLedgerAccounts(env)
				env.OnWorkflow(journalwf.SetOpeningBalance, mock.Anything, mock.Anything).
					Return(nil, errors.New(`resource LedgerAccount conflict: balance "Savings vault" already has an opening balance of 40`))
			},
			wantError: "already has an opening balance of 40",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			tc.mock(env)
			env.ExecuteWorkflow(AddBalance, tc.input)

			require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
		})
	}
}
