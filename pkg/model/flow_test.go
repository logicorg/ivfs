package model

import "testing"

func TestJournalEntryFlow(t *testing.T) {
	var fa, anna, ben int64 = 1, 4, 5
	var (
		cash        = &LedgerAccount{Kind: LedgerAccountAsset, FinancialAccountID: &fa, Name: "Cash"}
		card        = &LedgerAccount{Kind: LedgerAccountLiability, FinancialAccountID: &fa, Name: "Card balance"}
		investments = &LedgerAccount{Kind: LedgerAccountAsset, FinancialAccountID: &fa, Name: "investments"}
		clearing    = &LedgerAccount{Kind: LedgerAccountAsset, Name: "FX clearing"}
		expenses    = &LedgerAccount{Kind: LedgerAccountExpense, Name: "Expenses"}
		income      = &LedgerAccount{Kind: LedgerAccountIncome, Name: "Income"}
		opening     = &LedgerAccount{Kind: LedgerAccountEquity, Name: "Opening balances"}
		annasShare  = &LedgerAccount{Kind: LedgerAccountLiability, FinancialAccountID: &fa, Name: "Share: Anna", CounterpartyID: &anna}
		bensShare   = &LedgerAccount{Kind: LedgerAccountLiability, FinancialAccountID: &fa, Name: "Share: Ben", CounterpartyID: &ben}
	)
	var category int64 = 40
	// A posting's side and category matter only on a share balance.
	on := func(accounts ...*LedgerAccount) []Posting {
		postings := make([]Posting, 0, len(accounts))
		for _, account := range accounts {
			postings = append(postings, Posting{LedgerAccount: account, Side: PostingDebit})
		}
		return postings
	}

	tests := map[string]struct {
		postings []Posting
		want     JournalEntryFlow
	}{
		"an expense":                           {postings: on(expenses, cash), want: JournalEntryFlowExpense},
		"an expense split over categories":     {postings: on(expenses, expenses, cash), want: JournalEntryFlowExpense},
		"an expense paid by card":              {postings: on(expenses, card), want: JournalEntryFlowExpense},
		"an income":                            {postings: on(cash, income), want: JournalEntryFlowIncome},
		"a transfer":                           {postings: on(cash, card), want: JournalEntryFlowTransfer},
		"a transfer with a charge":             {postings: on(cash, card, expenses), want: JournalEntryFlowTransfer},
		"a transfer between currencies":        {postings: on(cash, clearing, clearing, cash), want: JournalEntryFlowTransfer},
		"a payslip with tax withheld":          {postings: on(cash, expenses, income), want: ""},
		"a trade":                              {postings: on(investments, cash), want: ""},
		"an opening balance":                   {postings: on(cash, opening), want: ""},
		"three balances":                       {postings: on(cash, cash, card), want: ""},
		"a category without a balance":         {postings: on(expenses, income), want: ""},
		"a posting without its ledger account": {postings: on(expenses, nil), want: ""},
		"a shared expense on a joint account": {
			postings: []Posting{
				{LedgerAccount: expenses, Side: PostingDebit, CategoryID: &category},
				{LedgerAccount: annasShare, Side: PostingDebit, CategoryID: &category},
				{LedgerAccount: cash, Side: PostingCredit},
			},
			want: JournalEntryFlowExpense,
		},
		"a shared income on a joint account": {
			postings: []Posting{
				{LedgerAccount: cash, Side: PostingDebit},
				{LedgerAccount: income, Side: PostingCredit, CategoryID: &category},
				{LedgerAccount: annasShare, Side: PostingCredit, CategoryID: &category},
			},
			want: JournalEntryFlowIncome,
		},
		"a co-owner's withdrawal": {
			postings: []Posting{{LedgerAccount: annasShare, Side: PostingDebit}, {LedgerAccount: cash, Side: PostingCredit}},
			want:     JournalEntryFlowExpense,
		},
		"a co-owner's deposit": {
			postings: []Posting{{LedgerAccount: cash, Side: PostingDebit}, {LedgerAccount: annasShare, Side: PostingCredit}},
			want:     JournalEntryFlowIncome,
		},
		"a gift from a co-owner's share": {
			postings: []Posting{{LedgerAccount: expenses, Side: PostingDebit, CategoryID: &category}, {LedgerAccount: annasShare, Side: PostingCredit}},
			want:     JournalEntryFlowExpense,
		},
		"an opening balance on a joint account": {
			postings: []Posting{
				{LedgerAccount: cash, Side: PostingDebit},
				{LedgerAccount: annasShare, Side: PostingCredit},
				{LedgerAccount: opening, Side: PostingCredit},
			},
			want: "",
		},
		"between two co-owners' shares": {
			postings: []Posting{{LedgerAccount: annasShare, Side: PostingDebit}, {LedgerAccount: bensShare, Side: PostingCredit}},
			want:     "",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			entry := &JournalEntry{Postings: tc.postings}
			if got := entry.Flow(); got != tc.want {
				t.Fatalf("Flow() = %q, want %q", got, tc.want)
			}
		})
	}
}
