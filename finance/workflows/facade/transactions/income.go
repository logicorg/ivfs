package transactions

import (
	tt "github.com/logicorg/ivfs/finance/common/types/transactiontypes"
	"github.com/logicorg/ivfs/pkg/model"
	"go.temporal.io/sdk/workflow"
)

// RecordIncome records money from an income category arriving in a balance:
// "Income" in the balance's currency is credited, with the category on that
// posting, and the balance debited (ADR 0008). Arriving in a joint account, it
// is split by the account's ratio: every co-owner's share balance is credited
// their part, and "Income" the person's, unless the person owns all of it. One
// a co-owner owns, such as their deposit, credits their share balance with all
// of it instead, and is no income of the person's. A cashback paid onto a card
// debits a liability, so the amount owed shrinks. A named counterparty is
// retrieved, or created, and set on the entry. It fails with
// ErrInvalidParameter, writing nothing, when the balance is not a balance, the
// category is not an income one, or the owner is not a co-owner of the
// account. A repeated idempotency key returns the entry first posted with it,
// counterparty included.
func RecordIncome(ctx workflow.Context, input tt.RecordIncomeInput) (*tt.RecordResult, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}

	m, err := incomeMovement(ctx, input)
	if err != nil {
		return nil, err
	}
	return post(ctx, m)
}

// incomeMovement checks that the balance and the category can play their
// roles in an income and returns the movement it is, for recording it or for
// updating an entry to it.
func incomeMovement(ctx workflow.Context, input tt.RecordIncomeInput) (movement, error) {
	m := movement{
		kind:           "income",
		idempotencyKey: input.IdempotencyKey,
		amount:         input.Amount,
		occurredAt:     input.OccurredAt,
		description:    input.Description,
		tagIDs:         input.TagIDs,
	}
	var err error
	if input.OwnedByCoOwnerID != 0 {
		m, err = ownedByCoOwner(ctx, m, input.BalanceLedgerAccountID, input.OwnedByCoOwnerID, model.PostingCredit)
	} else {
		m, err = categorizedIncome(ctx, m, input)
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

// categorizedIncome books m from "Income", with the category, to the balance,
// split between a joint account's owners unless the person owns all of it.
func categorizedIncome(ctx workflow.Context, m movement, input tt.RecordIncomeInput) (movement, error) {
	balance, income, err := categorized(ctx, input.BalanceLedgerAccountID, input.CategoryID, model.LedgerAccountIncome)
	if err != nil {
		return movement{}, err
	}
	m.from, m.fromCategory, m.to = income, input.CategoryID, balance.ID
	if input.OwnedByMe {
		return m, nil
	}
	return splitByOwners(ctx, m, balance.ID, model.PostingCredit)
}
