package model

import "testing"

func TestJournalEntryFlow(t *testing.T) {
	var fa int64 = 1
	var (
		cash        = &LedgerAccount{Kind: LedgerAccountAsset, FinancialAccountID: &fa, Name: "Cash"}
		card        = &LedgerAccount{Kind: LedgerAccountLiability, FinancialAccountID: &fa, Name: "Card balance"}
		investments = &LedgerAccount{Kind: LedgerAccountAsset, FinancialAccountID: &fa, Name: "investments"}
		clearing    = &LedgerAccount{Kind: LedgerAccountAsset, Name: "FX clearing"}
		expenses    = &LedgerAccount{Kind: LedgerAccountExpense, Name: "Expenses"}
		income      = &LedgerAccount{Kind: LedgerAccountIncome, Name: "Income"}
		opening     = &LedgerAccount{Kind: LedgerAccountEquity, Name: "Opening balances"}
	)

	tests := map[string]struct {
		accounts []*LedgerAccount
		want     JournalEntryFlow
	}{
		"an expense":                           {accounts: []*LedgerAccount{expenses, cash}, want: JournalEntryFlowExpense},
		"an expense split over categories":     {accounts: []*LedgerAccount{expenses, expenses, cash}, want: JournalEntryFlowExpense},
		"an expense paid by card":              {accounts: []*LedgerAccount{expenses, card}, want: JournalEntryFlowExpense},
		"an income":                            {accounts: []*LedgerAccount{cash, income}, want: JournalEntryFlowIncome},
		"a transfer":                           {accounts: []*LedgerAccount{cash, card}, want: JournalEntryFlowTransfer},
		"a transfer with a charge":             {accounts: []*LedgerAccount{cash, card, expenses}, want: JournalEntryFlowTransfer},
		"a transfer between currencies":        {accounts: []*LedgerAccount{cash, clearing, clearing, cash}, want: JournalEntryFlowTransfer},
		"a payslip with tax withheld":          {accounts: []*LedgerAccount{cash, expenses, income}, want: ""},
		"a trade":                              {accounts: []*LedgerAccount{investments, cash}, want: ""},
		"an opening balance":                   {accounts: []*LedgerAccount{cash, opening}, want: ""},
		"three balances":                       {accounts: []*LedgerAccount{cash, cash, card}, want: ""},
		"a category without a balance":         {accounts: []*LedgerAccount{expenses, income}, want: ""},
		"a posting without its ledger account": {accounts: []*LedgerAccount{expenses, nil}, want: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			entry := &JournalEntry{}
			for _, account := range tc.accounts {
				entry.Postings = append(entry.Postings, Posting{LedgerAccount: account})
			}
			if got := entry.Flow(); got != tc.want {
				t.Fatalf("Flow() = %q, want %q", got, tc.want)
			}
		})
	}
}
