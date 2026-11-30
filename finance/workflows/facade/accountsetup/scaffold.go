// Package accountsetup is the facade that opens accounts and adds balances to
// them, composing the institution, account, and journal workflows (ADR 0006).
package accountsetup

import (
	"strings"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	"github.com/logicorg/ivfs/pkg/model"
)

// The names ADR 0006 gives the balances and shared accounts it creates.
const (
	cashBalance        = model.BrokerageCashBalance
	cardBalance        = "Card balance"
	principalBalance   = "Principal"
	investmentsBalance = model.BrokerageInvestmentsBalance
	openingBalances    = lt.OpeningBalancesAccountName
	fxClearing         = lt.FXClearingAccountName
	wallet             = "Wallet"
)

// balanceSpec is a ledger account the facade creates by name and kind, in a
// currency it is given.
type balanceSpec struct {
	name string
	kind model.LedgerAccountKind
}

// scaffold returns the balances an account of the given type gets in each of
// its currencies, the first being the one its opening balance goes to.
func scaffold(accountType ast.AccountType) []balanceSpec {
	switch accountType {
	case ast.AccountTypeCard:
		return []balanceSpec{{cardBalance, model.LedgerAccountLiability}}
	case ast.AccountTypeLoan:
		return []balanceSpec{{principalBalance, model.LedgerAccountLiability}}
	case ast.AccountTypeBrokerage, ast.AccountTypeRealAsset:
		// A real asset keeps a brokerage's names, so that its "Investments" is
		// left out of net worth and its units are traded by the same rules.
		return []balanceSpec{{cashBalance, model.LedgerAccountAsset}, {investmentsBalance, model.LedgerAccountAsset}}
	default:
		return []balanceSpec{{cashBalance, model.LedgerAccountAsset}}
	}
}

// sharedAccounts returns the accounts of no financial account every currency
// gets once,
// shared by every account in it; "Opening balances" is the first.
func sharedAccounts() []balanceSpec {
	return []balanceSpec{{openingBalances, model.LedgerAccountEquity}, {fxClearing, model.LedgerAccountAsset}}
}

// institutionKind is the kind a new institution gets, from the type of the
// account it is created for.
func institutionKind(accountType ast.AccountType) string {
	switch accountType {
	case ast.AccountTypeCard:
		return "card issuer"
	case ast.AccountTypeBrokerage:
		return "broker"
	case ast.AccountTypeCash:
		return "cash"
	case ast.AccountTypeLoan:
		return "lender"
	case ast.AccountTypeRealAsset:
		return "real assets"
	default:
		return "bank"
	}
}

// institutionName is the institution the account belongs to: the one the
// request names, "Physical cash" for a cash account, or "Real assets" for a
// real asset account that names none.
func institutionName(input ast.OpenAccountInput) string {
	switch {
	case input.Type == ast.AccountTypeCash:
		return ast.PhysicalCashInstitution
	case unnamedRealAsset(input):
		return ast.RealAssetsInstitution
	default:
		return input.InstitutionName
	}
}

// builtInInstitution reports whether the account belongs to an institution
// whose name is a constant, which is created without asking since it cannot
// be misspelt.
func builtInInstitution(input ast.OpenAccountInput) bool {
	return input.Type == ast.AccountTypeCash || unnamedRealAsset(input)
}

// unnamedRealAsset reports whether the input is a real asset account that
// names no institution, which validation allows.
func unnamedRealAsset(input ast.OpenAccountInput) bool {
	return input.Type == ast.AccountTypeRealAsset && strings.TrimSpace(input.InstitutionName) == ""
}

// accountName is the financial account's name: the one the request gives, or
// else "Wallet" for a cash account and the institution's name for the others.
func accountName(input ast.OpenAccountInput) string {
	switch {
	case input.AccountName != "":
		return input.AccountName
	case input.Type == ast.AccountTypeCash:
		return wallet
	default:
		return institutionName(input)
	}
}
