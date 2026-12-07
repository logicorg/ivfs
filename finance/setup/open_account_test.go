package setup

import (
	"fmt"
	"time"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	act "github.com/logicorg/ivfs/finance/common/types/accounttypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	"github.com/logicorg/ivfs/finance/registration"
	"github.com/logicorg/ivfs/finance/workflows/facade/accountsetup"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/internal/pkg/tenancy"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// Test_OpenAccount opens accounts the way a client does, through the account
// setup facade (ADR 0006), against the real workflows, activities, and
// database. It checks what the mocked tests cannot: that a missing institution
// is recognised through the real chain of child workflow errors and nothing is
// written, that repeating a request changes nothing and posts no second
// opening entry, that adding a currency leaves the others alone, and that
// ListAccounts and the balances see what was opened.
func (s *UnitTestSuite) Test_OpenAccount() {
	temporaltesting.Insert(s.T(), s.DB, testhelpers.USDollar())
	openedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	revolut := ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Personal",
		Currencies:        []ast.CurrencyBalance{{Code: "EUR", OpeningBalance: decimal.NewFromInt(1200)}},
		OpeningBalancesAt: openedAt,
	}

	// A new institution is not created until the request confirms it.

	var notFound ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, revolut, &notFound)
	require.Equal(s.T(), ast.OpenAccountResult{Outcome: ast.OutcomeInstitutionNotFound, InstitutionName: "Revolut"}, notFound)
	require.Equal(s.T(), 0, s.Count[model.Institution]())
	require.Equal(s.T(), 0, s.Count[model.FinancialAccount]())
	require.Equal(s.T(), 0, s.Count[model.LedgerAccount]())

	revolut.CreateInstitution = true
	var opened ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, revolut, &opened)
	require.Equal(s.T(), ast.OutcomeOpened, opened.Outcome)
	require.Equal(s.T(), []string{
		"Revolut / Revolut Personal / Cash EUR",
		"Opening balances EUR",
		"FX clearing EUR",
	}, describe(opened.Balances.Balances))
	require.Len(s.T(), opened.OpeningEntries, 1)

	// Opening the same account again changes nothing.

	var reopened ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, revolut, &reopened)
	require.Equal(s.T(), opened, reopened)
	require.Equal(s.T(), 1, s.Count[model.JournalEntry]())

	// Opening it with another currency adds that currency's balances only.

	var withDollars ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Personal",
		Currencies: []ast.CurrencyBalance{{Code: "usd"}},
	}, &withDollars)
	require.Equal(s.T(), opened.FinancialAccountID, withDollars.FinancialAccountID)
	require.Equal(s.T(), []string{
		"Revolut / Revolut Personal / Cash USD",
		"Opening balances USD",
		"FX clearing USD",
	}, describe(withDollars.Balances.Balances))
	require.Empty(s.T(), withDollars.OpeningEntries)

	// A savings vault holds its opening balance once, however often it is
	// added.

	vault := ast.AddBalanceInput{
		FinancialAccountID: opened.FinancialAccountID, Name: "Savings vault", CurrencyCode: "EUR",
		OpeningBalance: decimal.NewFromInt(500), OpeningBalanceAt: openedAt,
	}
	var added, addedAgain ast.AddBalanceResult
	s.runWorkflow(accountsetup.AddBalance, vault, &added)
	s.runWorkflow(accountsetup.AddBalance, vault, &addedAgain)
	require.Equal(s.T(), added, addedAgain)
	require.Len(s.T(), added.OpeningEntries, 1)
	require.Equal(s.T(), 2, s.Count[model.JournalEntry]())

	// A wallet needs no institution: "Physical cash" is created on first use.

	var wallet ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, ast.OpenAccountInput{
		Type:              ast.AccountTypeCash,
		Currencies:        []ast.CurrencyBalance{{Code: "EUR", OpeningBalance: decimal.NewFromInt(80)}},
		OpeningBalancesAt: openedAt,
	}, &wallet)
	require.Equal(s.T(), []string{
		"Physical cash / Wallet / Cash EUR",
		"Opening balances EUR",
		"FX clearing EUR",
	}, describe(wallet.Balances.Balances))

	// Everything opened is listed once, and the opening balances add up.

	var listed act.ListAccountsResult
	s.runWorkflow(ledgeraccountswf.ListAccounts, act.ListAccountsParams{}, &listed)
	require.ElementsMatch(s.T(), []string{
		"Revolut / Revolut Personal / Cash EUR",
		"Revolut / Revolut Personal / Cash USD",
		"Revolut / Revolut Personal / Savings vault EUR",
		"Physical cash / Wallet / Cash EUR",
		"Opening balances EUR",
		"FX clearing EUR",
		"Opening balances USD",
		"FX clearing USD",
	}, describe(listed.Accounts))

	s.requireBalance(opened.Balances.Balances[0].LedgerAccountID, 1200)
	s.requireBalance(added.LedgerAccountID, 500)
	s.requireBalance(wallet.Balances.Balances[0].LedgerAccountID, 80)
	s.requireBalance(opened.Balances.Balances[1].LedgerAccountID, 1200+500+80)
}

// Test_OpenAccount_Joint opens a joint account through the facade against the
// real database. It checks that the co-owners' counterparties are created,
// that each gets a share balance in every currency, including ones added
// later, that the ratio stays as first given, and that an account with
// balances cannot become joint.
func (s *UnitTestSuite) Test_OpenAccount_Joint() {
	temporaltesting.Insert(s.T(), s.DB, testhelpers.USDollar())
	anna := []ast.CoOwner{{Name: "Anna", Share: decimal.RequireFromString("0.5")}}

	joint := ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Joint", CreateInstitution: true,
		Currencies: []ast.CurrencyBalance{{Code: "EUR", OpeningBalance: decimal.NewFromInt(1000)}},
		CoOwners:   anna,
	}
	var opened ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, joint, &opened)
	require.Equal(s.T(), anna, opened.CoOwners)
	require.Equal(s.T(), []string{
		"Revolut / Revolut Joint / Cash EUR",
		"Revolut / Revolut Joint / Share: Anna EUR",
		"Opening balances EUR",
		"FX clearing EUR",
	}, describe(opened.Balances.Balances))
	require.Equal(s.T(), 1, s.Count[model.Counterparty]())

	// Half of the opening balance was Anna's, so half of it is the person's.

	s.requireBalance(opened.Balances.Balances[0].LedgerAccountID, 1000)
	s.requireBalance(opened.Balances.Balances[1].LedgerAccountID, 500)
	s.requireBalance(opened.Balances.Balances[2].LedgerAccountID, 500)

	// Another ratio is not taken: the account keeps the one it was opened with.

	joint.CoOwners = []ast.CoOwner{{Name: "Anna", Share: decimal.RequireFromString("0.3")}}
	var reopened ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, joint, &reopened)
	require.Equal(s.T(), opened, reopened)

	// A currency or a balance added later gets the co-owners' share balances.

	var withDollars ast.OpenAccountResult
	s.runWorkflow(accountsetup.OpenAccount, ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Joint",
		Currencies: []ast.CurrencyBalance{{Code: "USD"}},
	}, &withDollars)
	require.Equal(s.T(), anna, withDollars.CoOwners)
	require.Equal(s.T(), []string{
		"Revolut / Revolut Joint / Cash USD",
		"Revolut / Revolut Joint / Share: Anna USD",
		"Opening balances USD",
		"FX clearing USD",
	}, describe(withDollars.Balances.Balances))

	var vault ast.AddBalanceResult
	s.runWorkflow(accountsetup.AddBalance, ast.AddBalanceInput{
		FinancialAccountID: opened.FinancialAccountID, Name: "Savings vault", CurrencyCode: "EUR",
	}, &vault)
	require.Equal(s.T(), []string{
		"Revolut / Revolut Joint / Savings vault EUR",
		"Revolut / Revolut Joint / Share: Anna EUR",
		"Opening balances EUR",
		"FX clearing EUR",
	}, describe(vault.Balances.Balances))
	require.Equal(s.T(), 2, s.CountWhere[model.LedgerAccount]("name = ?", "Share: Anna"))

	// An account opened without co-owners has balances, so it stays personal.

	personal := ast.OpenAccountInput{
		Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Personal",
		Currencies: []ast.CurrencyBalance{{Code: "EUR"}},
	}
	s.runWorkflow(accountsetup.OpenAccount, personal, nil)
	personal.CoOwners = anna
	env := s.NewTestWorkflowEnvironment()
	registration.Register(env, tenancy.Static(s.DB))
	env.ExecuteWorkflow(accountsetup.OpenAccount, personal)
	require.ErrorContains(s.T(), env.GetWorkflowError(), "already has balances and cannot become joint")
	require.Equal(s.T(), 1, s.Count[model.FinancialAccountCoOwner]())
}

// describe names each row the way a person would read it: the institution,
// the financial account, and the balance in its currency, or only the
// balance for a shared account.
func describe(rows []act.AccountSummary) []string {
	described := make([]string, 0, len(rows))
	for _, row := range rows {
		name := fmt.Sprintf("%s %s", row.LedgerAccountName, row.CurrencyCode)
		if row.FinancialAccountID != nil {
			name = fmt.Sprintf("%s / %s / %s", row.InstitutionName, row.FinancialAccountName, name)
		}
		described = append(described, name)
	}
	return described
}

// requireBalance checks a ledger account's balance, in its natural direction.
func (s *UnitTestSuite) requireBalance(ledgerAccountID int64, want int64) {
	s.T().Helper()

	var balance jt.LedgerAccountBalanceResult
	s.runWorkflow(reportingwf.LedgerAccountBalance, jt.LedgerAccountBalanceParams{LedgerAccountID: ledgerAccountID}, &balance)
	require.Truef(s.T(), balance.Balance.Equal(decimal.NewFromInt(want)),
		"%s balance %s, want %d", balance.LedgerAccountName, balance.Balance, want)
}
