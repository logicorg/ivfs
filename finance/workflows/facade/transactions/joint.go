package transactions

import (
	"fmt"
	"slices"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	coownerswf "github.com/logicorg/ivfs/finance/workflows/ledger/coowners"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/workflow"
)

// splitByOwners takes the co-owners' parts out of what the movement books on
// its category side, when the balance belongs to a joint account. Each line,
// the category's own posting or a split on that side, is split by the
// account's ratio: the line keeps the person's part, and every co-owner's part
// goes on their share balance, on the same side and with the line's category.
// The movement is returned unchanged for a balance of an account that is not
// joint, and for a share balance, which is never split.
//
// The category on a share balance's posting is what lets an entry be read back
// as the transaction it was: a line is the sum of its category's postings,
// even when the person's part of it rounds to nothing and is not posted, and a
// share balance's posting without one is an amount owned by that co-owner.
// For that sum to be the line, lines of one category are merged before the
// split. Reports count a category only on "Income" and "Expenses", so the
// co-owners' parts are never the person's income or expense.
//
// The co-owners and the currency's precision never change, so reading them
// before posting cannot split by a stale ratio.
func splitByOwners(ctx workflow.Context, m movement, balanceID int64, side model.PostingSide) (movement, error) {
	listed, err := shareBalancesOf(ctx, balanceID)
	if err != nil {
		return movement{}, err
	}
	if len(listed.ShareBalances) == 0 {
		return m, nil
	}

	shares := make([]decimal.Decimal, len(listed.ShareBalances))
	for i, shareBalance := range listed.ShareBalances {
		shares[i] = shareBalance.Share
	}
	// owned splits a line between the co-owners, returning the person's part
	// and the co-owners' parts as splits on their share balances.
	owned := func(amount decimal.Decimal, category int64) (decimal.Decimal, []split) {
		parts := cot.Split(amount, listed.Precision, shares)
		splits := make([]split, len(parts))
		for i, part := range parts {
			splits[i] = split{account: listed.ShareBalances[i].LedgerAccountID, category: category, amount: part, side: side}
			amount = amount.Sub(part)
		}
		return amount, splits
	}

	firstAccount, firstCategory := m.to, m.toCategory
	if side == model.PostingCredit {
		firstAccount, firstCategory = m.from, m.fromCategory
	}
	// A line of the first one's category is merged into it by dropping it:
	// the first line gets whatever the other lines on its side leave.
	var lines, others []split
	for _, s := range m.splits {
		if s.side != side {
			others = append(others, s)
			continue
		}
		if s.account == firstAccount && s.category == firstCategory {
			continue
		}
		if i := slices.IndexFunc(lines, func(line split) bool { return line.account == s.account && line.category == s.category }); i >= 0 {
			lines[i].amount = lines[i].amount.Add(s.amount)
			continue
		}
		lines = append(lines, s)
	}

	// The category's own posting gets what the splits on its side leave, so
	// only the co-owners' parts of the first line are added here.
	first := m.amount
	for _, line := range lines {
		first = first.Sub(line.amount)
	}
	_, splits := owned(first, firstCategory)
	for _, line := range lines {
		var owners []split
		line.amount, owners = owned(line.amount, line.category)
		splits = append(splits, line)
		splits = append(splits, owners...)
	}
	splits = append(splits, others...)
	m.splits = splits
	return m, nil
}

// ownedByCoOwner books the whole movement between the balance and the share
// balance of the co-owner who owns it, with no category: their deposit or
// their withdrawal is not the person's income or expense. side is where the
// share balance goes, debit for an expense and credit for an income. It fails
// with ErrInvalidParameter when the balance is not a balance, or the
// counterparty is not a co-owner of its account, which a share balance has
// none of.
func ownedByCoOwner(ctx workflow.Context, m movement, balanceID, coOwnerID int64, side model.PostingSide) (movement, error) {
	accounts, err := retrieveLedgerAccounts(ctx, balanceID)
	if err != nil {
		return movement{}, err
	}
	if err := checkBalance(accounts[0]); err != nil {
		return movement{}, err
	}
	listed, err := shareBalancesOf(ctx, balanceID)
	if err != nil {
		return movement{}, err
	}
	i := slices.IndexFunc(listed.ShareBalances, func(shareBalance cot.ShareBalance) bool { return shareBalance.CounterpartyID == coOwnerID })
	if i < 0 {
		return movement{}, internalerrors.ErrInvalidParameter{
			Description: fmt.Sprintf("counterparty %d is not a co-owner of the account %q belongs to", coOwnerID, accounts[0].Name),
		}
	}

	m.from, m.to = balanceID, listed.ShareBalances[i].LedgerAccountID
	if side == model.PostingCredit {
		m.from, m.to = m.to, m.from
	}
	return m, nil
}

// shareBalancesOf lists the share balances an amount on the balance is split
// onto, none when its account is not joint.
func shareBalancesOf(ctx workflow.Context, balanceID int64) (cot.ListShareBalancesResult, error) {
	var listed cot.ListShareBalancesResult
	err := workflow.ExecuteChildWorkflow(ctx, coownerswf.ListShareBalances, cot.ListShareBalancesParams{BalanceLedgerAccountID: balanceID}).Get(ctx, &listed)
	if err != nil {
		return cot.ListShareBalancesResult{}, fmt.Errorf("share balances of ledger account %d: %w", balanceID, err)
	}
	return listed, nil
}
