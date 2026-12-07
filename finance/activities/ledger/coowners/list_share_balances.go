package coowners

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/logicorg/ivfs/finance/activities/ledger/internal/joint"
	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
)

// ListShareBalances returns the share balances an amount on the balance is
// split onto, with the precision of its currency. There are none when the
// balance's account is not joint, or the balance is itself a share balance.
// It is for a caller about to post a split, so it fails with
// ErrInvalidParameter when a co-owner has no share balance in the currency.
func (a *Activities) ListShareBalances(ctx context.Context, params cot.ListShareBalancesParams) (*cot.ListShareBalancesResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}

	// A balance that does not exist would otherwise look like one that is not
	// joint, and its amount would go unsplit.
	result := &cot.ListShareBalancesResult{ShareBalances: []cot.ShareBalance{}}
	err = db.NewSelect().
		TableExpr("ledger.ledger_account AS la").
		Join("JOIN currency.currency AS c ON c.id = la.currency_id").
		ColumnExpr("c.precision").
		Where("la.id = ?", params.BalanceLedgerAccountID).
		Scan(ctx, &result.Precision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, internalerrors.ErrNotFound{ResourceType: "LedgerAccount", ID: params.BalanceLedgerAccountID}
	}
	if err != nil {
		return nil, fmt.Errorf("retrieve ledger account %d: %w", params.BalanceLedgerAccountID, err)
	}

	shares, err := joint.ShareBalancesTx(ctx, db, params.BalanceLedgerAccountID)
	if err != nil {
		return nil, err
	}
	if err := joint.RequireAll(shares, params.BalanceLedgerAccountID); err != nil {
		return nil, err
	}
	for _, share := range shares {
		result.ShareBalances = append(result.ShareBalances, cot.ShareBalance{LedgerAccountID: share.LedgerAccountID, CounterpartyID: share.CounterpartyID, Share: share.Share})
	}
	return result, nil
}
