// Package joint finds the share balances an amount on a joint account's
// balance is split onto, for the activities that post one.
package joint

import (
	"context"
	"fmt"

	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// ShareBalance is a co-owner's share balance in one currency, with the share
// of the account they own.
type ShareBalance struct {
	// CounterpartyID is the co-owner.
	CounterpartyID int64
	// CoOwner is the co-owner's name, for errors.
	CoOwner string
	// LedgerAccountID is the share balance, zero when the co-owner has none in
	// the currency.
	LedgerAccountID int64
	// Share is the fraction of the account the co-owner owns.
	Share decimal.Decimal
}

// ShareBalancesTx returns the share balances that an amount on the balance is
// split onto, in the balance's currency and ordered by co-owner name. There
// are none when the balance's account is not joint, and when the balance is
// itself a share balance, which is never split.
//
// A share balance is found by its co-owner, not its name, so one renamed, or
// whose counterparty was, is still found. A missing one is returned with a
// zero id rather than failing, so a caller that ends up posting nothing, such
// as clearing an amount, is not blocked by it; one that posts calls
// RequireAll.
func ShareBalancesTx(ctx context.Context, db bun.IDB, balanceID int64) ([]ShareBalance, error) {
	var rows []struct {
		CounterpartyID        int64
		Name                  string
		LedgerAccountID       *int64
		Share                 decimal.Decimal
		BalanceCounterpartyID *int64
	}
	err := db.NewSelect().
		TableExpr("account.financial_account_co_owner AS fco").
		Join("JOIN ledger.counterparty AS cp ON cp.id = fco.counterparty_id").
		Join("JOIN ledger.ledger_account AS b ON b.financial_account_id = fco.financial_account_id").
		Join(`LEFT JOIN ledger.ledger_account AS s ON s.financial_account_id = b.financial_account_id
			AND s.currency_id = b.currency_id AND s.counterparty_id = fco.counterparty_id`).
		ColumnExpr("cp.id AS counterparty_id, cp.name, s.id AS ledger_account_id, fco.share, b.counterparty_id AS balance_counterparty_id").
		Where("b.id = ?", balanceID).
		OrderExpr("lower(cp.name), cp.id").
		Scan(ctx, &rows)
	if err != nil {
		return nil, fmt.Errorf("find the share balances of ledger account %d: %w", balanceID, err)
	}
	if len(rows) == 0 || rows[0].BalanceCounterpartyID != nil {
		return nil, nil
	}

	shares := make([]ShareBalance, len(rows))
	for i, row := range rows {
		shares[i] = ShareBalance{CounterpartyID: row.CounterpartyID, CoOwner: row.Name, Share: row.Share}
		if row.LedgerAccountID != nil {
			shares[i].LedgerAccountID = *row.LedgerAccountID
		}
	}
	return shares, nil
}

// RequireAll fails when a co-owner has no share balance in the currency of
// the balance: the amount cannot be split without one.
func RequireAll(shares []ShareBalance, balanceID int64) error {
	for _, share := range shares {
		if share.LedgerAccountID == 0 {
			return internalerrors.ErrInvalidParameter{Description: fmt.Sprintf(
				"co-owner %s has no share balance in the currency of ledger account %d to split onto; open the account again in that currency to create it",
				share.CoOwner, balanceID)}
		}
	}
	return nil
}
