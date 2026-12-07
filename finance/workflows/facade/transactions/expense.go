package transactions

import (
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	"github.com/logicorg/ivfs/pkg/model"
	"go.temporal.io/sdk/workflow"
)

// RecordExpense records money paid from a balance for an expense category: the
// balance is credited and "Expenses" in its currency debited, with the
// category on that posting (ADR 0008). A payment spent on several things gives
// lines instead of a category, and "Expenses" is debited once per line, in the
// one entry. Paid from a joint account, each line is split by the account's
// ratio: every co-owner's share balance is debited their part, and "Expenses"
// the person's, unless the person owns all of it. One a co-owner owns, such as
// their withdrawal, debits their share balance with all of it instead, and is
// no expense of the person's. Paying by card credits a liability, so the
// amount owed grows. A named counterparty is retrieved, or created, and set on
// the entry. It fails with ErrInvalidParameter, writing nothing, when the
// balance is not a balance, the category is not an expense one, or the owner
// is not a co-owner of the account. A repeated idempotency key returns the
// entry first posted with it, counterparty included.
func RecordExpense(ctx workflow.Context, input tt.RecordExpenseInput) (*tt.RecordResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	m, err := expenseMovement(ctx, input)
	if err != nil {
		return nil, err
	}
	return post(ctx, m)
}

// expenseMovement checks that the balance and the categories can play their
// roles in an expense and returns the movement it is, for recording it or for
// updating an entry to it. With lines, the first is the movement's own debit
// and the others its splits.
func expenseMovement(ctx workflow.Context, input tt.RecordExpenseInput) (movement, error) {
	m := movement{
		kind:           "expense",
		idempotencyKey: input.IdempotencyKey,
		amount:         input.Amount,
		occurredAt:     input.OccurredAt,
		description:    input.Description,
		tagIDs:         input.TagIDs,
	}
	var err error
	if input.OwnedByCoOwnerID != 0 {
		m, err = ownedByCoOwner(ctx, m, input.BalanceLedgerAccountID, input.OwnedByCoOwnerID, model.PostingDebit)
	} else {
		m, err = categorizedExpense(ctx, m, input)
	}
	if err != nil {
		return movement{}, err
	}
	m.counterpartyID, err = counterpartyOf(ctx, input.Counterparty)
	if err != nil {
		return movement{}, err
	}
	return m, nil
}

// categorizedExpense books m from the balance to "Expenses", with the category
// or the lines, split between a joint account's owners unless the person owns
// all of it.
func categorizedExpense(ctx workflow.Context, m movement, input tt.RecordExpenseInput) (movement, error) {
	categoryID, others := input.CategoryID, input.Lines
	if len(input.Lines) > 0 {
		categoryID, others = input.Lines[0].CategoryID, input.Lines[1:]
	}
	balance, expenses, err := categorized(ctx, input.BalanceLedgerAccountID, categoryID, model.LedgerAccountExpense)
	if err != nil {
		return movement{}, err
	}
	m.splits, err = expenseSplits(ctx, others, balance.CurrencyID)
	if err != nil {
		return movement{}, err
	}
	m.from, m.to, m.toCategory = balance.ID, expenses, categoryID
	if input.OwnedByMe {
		return m, nil
	}
	return splitByOwners(ctx, m, balance.ID, model.PostingDebit)
}
