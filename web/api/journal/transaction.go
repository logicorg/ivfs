package journal

import (
	"time"

	fxt "github.com/logicorg/ivfs/finance/common/types/fxtypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/web/api/gateway"
	"github.com/logicorg/ivfs/web/api/transactions"
)

// EntryTransaction is a journal entry as the transaction forms show it and the
// endpoints that correct an entry take it. Exactly one field is set.
type EntryTransaction struct {
	Expense  *transactions.Expense  `json:"expense,omitempty"`
	Income   *transactions.Income   `json:"income,omitempty"`
	Transfer *transactions.Transfer `json:"transfer,omitempty"`
}

// transactionOf reads entry back as the expense, income, or transfer whose
// postings it has, or returns nil when no transaction posts them: a draft,
// which a correction refuses, a trade or a vest, whose units a form cannot
// show, an opening balance, a refund credited to "Expenses", or an entry built
// by hand. A balance is an asset or liability of a financial account, and an
// asset of none is an "FX clearing" account, only found in an FX conversion.
//
// On a joint account, a co-owner's share balance with a category holds their
// part of a shared amount, so a line is the sum of its category's postings,
// which reads it back exactly even when the person's part rounds to zero. A
// share balance without one is a balance: against another balance of its
// account, the amount is all that co-owner's. joint says the entry's sole
// balance belongs to a joint account, where an amount with no share postings
// is all the person's; it cannot be told from the postings.
func transactionOf(entry *model.JournalEntry, joint bool) *EntryTransaction {
	if entry.Status != model.JournalEntryPosted {
		return nil
	}
	p, ok := classify(entry)
	if !ok {
		return nil
	}
	fx := entry.Metadata["type"] == fxt.FXConversionEntryType
	if fx != (len(p.clearing) > 0) || (fx && len(p.shares) > 0) {
		return nil
	}
	d := detailsOf(entry)

	switch {
	case !fx && len(p.balances) == 1 && p.balances[0].Side == model.PostingCredit && len(p.incomes) == 0 && len(p.parts) > 0:
		return expenseOf(p, d, joint)
	case !fx && len(p.balances) == 1 && p.balances[0].Side == model.PostingDebit && len(p.expenses) == 0 && len(p.incomes) <= 1 && len(p.parts) > 0:
		return incomeOf(p, d, joint)
	case !fx && len(p.balances) == 2 && len(p.parts) == 0 && ownedByCoOwner(p.balances) != nil:
		return coOwnedOf(p, d)
	case len(p.balances) == 2 && len(p.incomes) == 0 && len(p.shares) == 0 && (!fx || len(p.expenses) <= 1):
		return transferOf(p, d, fx)
	}
	return nil
}

// classified are an entry's postings by the role each plays in a transaction.
type classified struct {
	// balances are on balances, a co-owner's share balance without a category
	// included.
	balances []model.Posting
	// clearing are on "FX clearing" accounts.
	clearing []model.Posting
	// expenses are the debits of "Expenses".
	expenses []model.Posting
	// incomes are the credits of "Income".
	incomes []model.Posting
	// shares are on co-owners' share balances with a category: their parts of
	// a shared amount.
	shares []model.Posting
	// parts are the postings with a category, in the entry's order, so lines
	// read back in the order they were posted.
	parts []model.Posting
}

// classify sorts entry's postings by role, or reports false for a posting no
// transaction makes.
func classify(entry *model.JournalEntry) (classified, bool) {
	var p classified
	for _, posting := range entry.Postings {
		account := posting.LedgerAccount
		switch {
		case account.IsBrokerageInvestments():
			return classified{}, false
		case account.Kind == model.LedgerAccountExpense:
			if posting.Side != model.PostingDebit || posting.CategoryID == nil {
				return classified{}, false
			}
			p.expenses = append(p.expenses, posting)
			p.parts = append(p.parts, posting)
		case account.Kind == model.LedgerAccountIncome:
			if posting.Side != model.PostingCredit || posting.CategoryID == nil {
				return classified{}, false
			}
			p.incomes = append(p.incomes, posting)
			p.parts = append(p.parts, posting)
		case isBalance(account) && account.CounterpartyID != nil && posting.CategoryID != nil:
			p.shares = append(p.shares, posting)
			p.parts = append(p.parts, posting)
		case isBalance(account):
			p.balances = append(p.balances, posting)
		case account.Kind == model.LedgerAccountAsset:
			p.clearing = append(p.clearing, posting)
		default:
			return classified{}, false
		}
	}
	return p, true
}

// details are the fields every transaction read back takes from its entry.
type details struct {
	// occurredAt is when the money moved.
	occurredAt time.Time
	// description is the entry's note, empty for none.
	description string
	// tagIDs are the entry's tags.
	tagIDs []int64
}

// detailsOf are entry's details.
func detailsOf(entry *model.JournalEntry) details {
	d := details{occurredAt: entry.OccurredAt}
	if entry.Description != nil {
		d.description = *entry.Description
	}
	for _, tag := range entry.Tags {
		d.tagIDs = append(d.tagIDs, tag.ID)
	}
	return d
}

// expenseOf reads p, one balance credited, back as an expense, its lines the
// sums of a split's parts.
func expenseOf(p classified, d details, joint bool) *EntryTransaction {
	balance := p.balances[0]
	if !sharesOf(p.shares, balance, model.PostingDebit) {
		return nil
	}
	expense := &transactions.Expense{
		BalanceLedgerAccountID: balance.LedgerAccountID, Amount: gateway.NewAmount(balance.Amount),
		OccurredAt: d.occurredAt, Description: d.description, TagIDs: d.tagIDs, OwnedByMe: joint && len(p.shares) == 0,
	}
	lines := splitsOf(p.expenses)
	if len(p.shares) > 0 {
		lines = linesOf(p.parts)
	}
	if len(lines) == 1 {
		expense.CategoryID = lines[0].CategoryID
	} else {
		expense.Lines = lines
	}
	return &EntryTransaction{Expense: expense}
}

// incomeOf reads p, one balance debited, back as an income of one category.
func incomeOf(p classified, d details, joint bool) *EntryTransaction {
	balance := p.balances[0]
	lines := linesOf(p.parts)
	if len(lines) != 1 || !sharesOf(p.shares, balance, model.PostingCredit) {
		return nil
	}
	return &EntryTransaction{Income: &transactions.Income{
		BalanceLedgerAccountID: balance.LedgerAccountID, CategoryID: lines[0].CategoryID,
		Amount: gateway.NewAmount(balance.Amount), OccurredAt: d.occurredAt, Description: d.description, TagIDs: d.tagIDs,
		OwnedByMe: joint && len(p.shares) == 0,
	}}
}

// coOwnedOf reads p, an amount between a balance and a co-owner's share
// balance of its account, back as that co-owner's expense when it leaves the
// balance, or income when it arrives.
func coOwnedOf(p classified, d details) *EntryTransaction {
	share, balance := p.balances[0], p.balances[1]
	if share.LedgerAccount.CounterpartyID == nil {
		share, balance = balance, share
	}
	coOwnerID := *share.LedgerAccount.CounterpartyID
	if share.Side == model.PostingDebit {
		return &EntryTransaction{Expense: &transactions.Expense{
			BalanceLedgerAccountID: balance.LedgerAccountID, OwnedByCoOwnerID: coOwnerID,
			Amount: gateway.NewAmount(balance.Amount), OccurredAt: d.occurredAt, Description: d.description, TagIDs: d.tagIDs,
		}}
	}
	return &EntryTransaction{Income: &transactions.Income{
		BalanceLedgerAccountID: balance.LedgerAccountID, OwnedByCoOwnerID: coOwnerID,
		Amount: gateway.NewAmount(balance.Amount), OccurredAt: d.occurredAt, Description: d.description, TagIDs: d.tagIDs,
	}}
}

// transferOf reads p, one balance credited and another debited, back as a
// transfer, its "Expenses" debits the charges.
func transferOf(p classified, d details, fx bool) *EntryTransaction {
	from, to := p.balances[0], p.balances[1]
	if from.Side == model.PostingDebit {
		from, to = to, from
	}
	if from.Side != model.PostingCredit || to.Side != model.PostingDebit {
		return nil
	}
	transfer := &transactions.Transfer{
		FromLedgerAccountID: from.LedgerAccountID, ToLedgerAccountID: to.LedgerAccountID,
		Amount: gateway.NewAmount(from.Amount), OccurredAt: d.occurredAt, Description: d.description, TagIDs: d.tagIDs,
		Charges: splitsOf(p.expenses),
	}
	if fx {
		transfer.ToAmount = gateway.NewAmount(to.Amount)
	}
	return &EntryTransaction{Transfer: transfer}
}

// isBalance reports whether account is a balance: an asset or liability of a
// financial account, a co-owner's share balance included.
func isBalance(account *model.LedgerAccount) bool {
	return (account.Kind == model.LedgerAccountAsset || account.Kind == model.LedgerAccountLiability) && account.FinancialAccountID != nil
}

// soleBalanceOf is the ledger account id of the one balance an expense or
// income would post to, for asking whether it belongs to a joint account, or
// 0 when the entry posts to a share balance, which settles who owns the
// amount, or is no posted expense or income.
func soleBalanceOf(entry *model.JournalEntry) int64 {
	if entry.Status != model.JournalEntryPosted {
		return 0
	}
	var balance int64
	categorized := false
	for _, posting := range entry.Postings {
		account := posting.LedgerAccount
		switch {
		case account.Kind == model.LedgerAccountExpense || account.Kind == model.LedgerAccountIncome:
			categorized = true
		case isBalance(account) && account.CounterpartyID != nil:
			return 0
		case isBalance(account):
			if balance != 0 {
				return 0
			}
			balance = account.ID
		}
	}
	if !categorized {
		return 0
	}
	return balance
}

// sharesOf reports whether every share posting is on the side given and on a
// share balance of the account balance belongs to, as a split posts them.
func sharesOf(shares []model.Posting, balance model.Posting, side model.PostingSide) bool {
	for _, share := range shares {
		if share.Side != side || *share.LedgerAccount.FinancialAccountID != *balance.LedgerAccount.FinancialAccountID {
			return false
		}
	}
	return true
}

// ownedByCoOwner is the co-owner's counterparty id when balances move an
// amount between a balance and a co-owner's share balance of the same
// account, on opposite sides, or nil.
func ownedByCoOwner(balances []model.Posting) *int64 {
	first, second := balances[0].LedgerAccount, balances[1].LedgerAccount
	if balances[0].Side == balances[1].Side || *first.FinancialAccountID != *second.FinancialAccountID {
		return nil
	}
	switch {
	case first.CounterpartyID != nil && second.CounterpartyID == nil:
		return first.CounterpartyID
	case first.CounterpartyID == nil && second.CounterpartyID != nil:
		return second.CounterpartyID
	}
	return nil
}

// splitsOf are the "Expenses" debits as lines or charges, nil for none.
func splitsOf(postings []model.Posting) []transactions.SplitForm {
	if len(postings) == 0 {
		return nil
	}
	splits := make([]transactions.SplitForm, len(postings))
	for i, posting := range postings {
		splits[i] = transactions.SplitForm{CategoryID: *posting.CategoryID, Amount: gateway.NewAmount(posting.Amount)}
	}
	return splits
}

// linesOf sums postings by category, in the order each category first
// appears: the lines a split posted the parts of.
func linesOf(postings []model.Posting) []transactions.SplitForm {
	var lines []transactions.SplitForm
	index := map[int64]int{}
	for _, posting := range postings {
		i, ok := index[*posting.CategoryID]
		if !ok {
			i = len(lines)
			index[*posting.CategoryID] = i
			lines = append(lines, transactions.SplitForm{CategoryID: *posting.CategoryID})
		}
		lines[i].Amount = gateway.NewAmount(lines[i].Amount.Add(posting.Amount))
	}
	return lines
}
