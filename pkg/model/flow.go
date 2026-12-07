package model

import "github.com/uptrace/bun"

// JournalEntryFlow is what a journal entry does with money, read from the kinds
// of the accounts it posts to. It is not stored: the ledger records postings,
// and the transaction that wrote them is an intent on top.
type JournalEntryFlow string

const (
	// JournalEntryFlowExpense is money leaving one balance for expense
	// categories.
	JournalEntryFlowExpense JournalEntryFlow = "expense"
	// JournalEntryFlowIncome is money reaching one balance from income
	// categories.
	JournalEntryFlowIncome JournalEntryFlow = "income"
	// JournalEntryFlowTransfer is money moving between two balances, possibly
	// with charges and across currencies.
	JournalEntryFlowTransfer JournalEntryFlow = "transfer"
)

// IsValidJournalEntryFlow returns true if the given flow is valid.
func IsValidJournalEntryFlow(f JournalEntryFlow) bool {
	switch f {
	case JournalEntryFlowExpense, JournalEntryFlowIncome, JournalEntryFlowTransfer:
		return true
	default:
		return false
	}
}

// isBalance reports whether the account holds money of a financial account,
// as opposed to a category total, an equity account, or an "FX clearing"
// account, which has no financial account.
func (la *LedgerAccount) isBalance() bool {
	return (la.Kind == LedgerAccountAsset || la.Kind == LedgerAccountLiability) && la.FinancialAccountID != nil
}

// Flow returns the flow of the entry, or "" when it has none: a trade or a
// vest, which posts to a brokerage's "Investments", an opening balance, or
// anything else with a shape no flow has. Sides are ignored, so a refund
// credited to "Expenses" is an expense, except on a co-owner's share balance
// of a joint account. A share posting with a category is the co-owner's part
// of a shared expense or income, which is no balance. One without a category,
// against another balance of the account and nothing else, is all that
// co-owner's: an expense when it leaves their share, which is then debited, or
// an income when it reaches it. An opening balance of a joint account also
// posts to "Opening balances", so it stays without a flow. The postings must
// be loaded with their ledger accounts.
// WhereJournalEntryFlow is the same rule in SQL.
func (e *JournalEntry) Flow() JournalEntryFlow {
	var balances, expenses, incomes, debitedShares, creditedShares int
	for _, posting := range e.Postings {
		account := posting.LedgerAccount
		switch {
		case account == nil, account.IsBrokerageInvestments():
			return ""
		case account.Kind == LedgerAccountExpense:
			expenses++
		case account.Kind == LedgerAccountIncome:
			incomes++
		case account.isBalance() && account.CounterpartyID != nil && posting.CategoryID != nil:
			// Counted with the category's other postings, as part of one amount.
		case account.isBalance():
			balances++
			if account.CounterpartyID != nil && posting.Side == PostingDebit {
				debitedShares++
			} else if account.CounterpartyID != nil {
				creditedShares++
			}
		}
	}
	coOwned := len(e.Postings) == 2 && balances == 2 && debitedShares+creditedShares == 1
	switch {
	case balances == 1 && expenses > 0 && incomes == 0, coOwned && debitedShares == 1:
		return JournalEntryFlowExpense
	case balances == 1 && incomes > 0 && expenses == 0, coOwned && creditedShares == 1:
		return JournalEntryFlowIncome
	case balances == 2 && incomes == 0 && debitedShares+creditedShares == 0:
		return JournalEntryFlowTransfer
	default:
		return ""
	}
}

// flowConditions are the counts of postings, by what they post to, that each
// flow requires.
var flowConditions = map[JournalEntryFlow]string{
	JournalEntryFlowExpense: `(balances = 1 AND expenses > 0 AND incomes = 0)
		OR (postings = 2 AND balances = 2 AND debited_shares = 1 AND credited_shares = 0)`,
	JournalEntryFlowIncome: `(balances = 1 AND incomes > 0 AND expenses = 0)
		OR (postings = 2 AND balances = 2 AND debited_shares = 0 AND credited_shares = 1)`,
	JournalEntryFlowTransfer: "balances = 2 AND incomes = 0 AND debited_shares = 0 AND credited_shares = 0",
}

// WhereJournalEntryFlow keeps the journal entries, aliased je, whose Flow is
// flow. An invalid flow keeps none.
func WhereJournalEntryFlow(q *bun.SelectQuery, flow JournalEntryFlow) *bun.SelectQuery {
	conditions, ok := flowConditions[flow]
	if !ok {
		return q.Where("FALSE")
	}
	// An aggregate without GROUP BY yields one row even for no postings, so
	// the conditions decide alone.
	return q.Where(`EXISTS (SELECT 1 FROM (
		SELECT
			count(*) AS postings,
			count(*) FILTER (WHERE la.kind IN (?, ?) AND la.financial_account_id IS NOT NULL
				AND (la.counterparty_id IS NULL OR p.category_id IS NULL)) AS balances,
			count(*) FILTER (WHERE la.counterparty_id IS NOT NULL AND p.category_id IS NULL AND p.side = ?) AS debited_shares,
			count(*) FILTER (WHERE la.counterparty_id IS NOT NULL AND p.category_id IS NULL AND p.side = ?) AS credited_shares,
			count(*) FILTER (WHERE la.kind = ?) AS expenses,
			count(*) FILTER (WHERE la.kind = ?) AS incomes,
			count(*) FILTER (WHERE la.kind = ? AND la.financial_account_id IS NOT NULL AND lower(la.name) = lower(?)) AS investments
		FROM ledger.posting AS p JOIN ledger.ledger_account AS la ON la.id = p.ledger_account_id
		WHERE p.journal_entry_id = je.id
	) AS counts WHERE investments = 0 AND (`+conditions+`))`,
		LedgerAccountAsset, LedgerAccountLiability, PostingDebit, PostingCredit, LedgerAccountExpense, LedgerAccountIncome,
		LedgerAccountAsset, BrokerageInvestmentsBalance)
}
