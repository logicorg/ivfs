package accountsetup

import (
	"testing"

	ast "github.com/logicorg/ivfs/finance/common/types/accountsetuptypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/stretchr/testify/require"
)

func TestScaffold(t *testing.T) {
	tests := map[ast.AccountType]struct {
		want            []balanceSpec
		institutionKind string
	}{
		ast.AccountTypeBank: {
			want:            []balanceSpec{{"Cash", model.LedgerAccountAsset}},
			institutionKind: "bank",
		},
		ast.AccountTypeCard: {
			want:            []balanceSpec{{"Card balance", model.LedgerAccountLiability}},
			institutionKind: "card issuer",
		},
		ast.AccountTypeBrokerage: {
			want:            []balanceSpec{{"Cash", model.LedgerAccountAsset}, {"Investments", model.LedgerAccountAsset}},
			institutionKind: "broker",
		},
		ast.AccountTypeCash: {
			want:            []balanceSpec{{"Cash", model.LedgerAccountAsset}},
			institutionKind: "cash",
		},
		ast.AccountTypeLoan: {
			want:            []balanceSpec{{"Principal", model.LedgerAccountLiability}},
			institutionKind: "lender",
		},
		ast.AccountTypeRealAsset: {
			want:            []balanceSpec{{"Cash", model.LedgerAccountAsset}, {"Investments", model.LedgerAccountAsset}},
			institutionKind: "real assets",
		},
	}

	require.Len(t, tests, len(ast.AccountTypes), "every account type has a case")
	for accountType, tc := range tests {
		t.Run(string(accountType), func(t *testing.T) {
			require.Equal(t, tc.want, scaffold(accountType))
			require.Equal(t, tc.institutionKind, institutionKind(accountType))
		})
	}
}

func TestSharedAccounts(t *testing.T) {
	require.Equal(t, []balanceSpec{
		{"Opening balances", model.LedgerAccountEquity},
		{"FX clearing", model.LedgerAccountAsset},
	}, sharedAccounts())
}

func TestInstitutionAndAccountName(t *testing.T) {
	tests := map[string]struct {
		input           ast.OpenAccountInput
		wantInstitution string
		wantAccount     string
	}{
		"a named account": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeBank, InstitutionName: "Revolut", AccountName: "Revolut Joint"},
			wantInstitution: "Revolut",
			wantAccount:     "Revolut Joint",
		},
		"an unnamed account takes the institution's name": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeBrokerage, InstitutionName: "IBKR"},
			wantInstitution: "IBKR",
			wantAccount:     "IBKR",
		},
		"an unnamed cash account is the wallet": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeCash},
			wantInstitution: "Physical cash",
			wantAccount:     "Wallet",
		},
		"a named cash account": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeCash, AccountName: "Travel cash"},
			wantInstitution: "Physical cash",
			wantAccount:     "Travel cash",
		},
		"a real asset without an institution": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeRealAsset, AccountName: "Home"},
			wantInstitution: "Real assets",
			wantAccount:     "Home",
		},
		"an unnamed real asset without an institution": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeRealAsset, InstitutionName: " "},
			wantInstitution: "Real assets",
			wantAccount:     "Real assets",
		},
		"a real asset at an institution": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeRealAsset, InstitutionName: "Vault Co"},
			wantInstitution: "Vault Co",
			wantAccount:     "Vault Co",
		},
		"a loan": {
			input:           ast.OpenAccountInput{Type: ast.AccountTypeLoan, InstitutionName: "Intesa", AccountName: "Mortgage"},
			wantInstitution: "Intesa",
			wantAccount:     "Mortgage",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.wantInstitution, institutionName(tc.input))
			require.Equal(t, tc.wantAccount, accountName(tc.input))
		})
	}
}

func TestBuiltInInstitution(t *testing.T) {
	tests := map[string]struct {
		input ast.OpenAccountInput
		want  bool
	}{
		"a cash account":                        {input: ast.OpenAccountInput{Type: ast.AccountTypeCash}, want: true},
		"a real asset without an institution":   {input: ast.OpenAccountInput{Type: ast.AccountTypeRealAsset}, want: true},
		"a real asset with a blank institution": {input: ast.OpenAccountInput{Type: ast.AccountTypeRealAsset, InstitutionName: "  "}, want: true},
		"a real asset at an institution":        {input: ast.OpenAccountInput{Type: ast.AccountTypeRealAsset, InstitutionName: "Vault Co"}},
		"a loan":                                {input: ast.OpenAccountInput{Type: ast.AccountTypeLoan, InstitutionName: "Intesa"}},
		"a bank account":                        {input: ast.OpenAccountInput{Type: ast.AccountTypeBank, InstitutionName: "Revolut"}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, builtInInstitution(tc.input))
		})
	}
}
