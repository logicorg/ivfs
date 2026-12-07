package coowners

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// CreateCoOwners makes a financial account joint, before it has any balance.
// An account that already has co-owners is returned with them unchanged,
// whatever the input says, so a retry is harmless and a different ratio is
// never applied to an account whose entries were split by the first one.
func (a *Activities) CreateCoOwners(ctx context.Context, input cot.CreateCoOwnersInput) (*cot.CreateCoOwnersResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}
	if err := input.Validate(); err != nil {
		return nil, err
	}

	var coOwners []model.FinancialAccountCoOwner
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Without the lock, two concurrent creates would each find no
		// co-owners and both insert, merging two ratios into one account. NO
		// KEY UPDATE serialises them without conflicting with the key locks
		// that inserting the account's balances takes.
		var account model.FinancialAccount
		err := tx.NewSelect().Model(&account).Column("fa.id", "fa.closed_at").
			Where("fa.id = ?", input.FinancialAccountID).For("NO KEY UPDATE").Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return internalerrors.ErrNotFound{ResourceType: "FinancialAccount", ID: input.FinancialAccountID}
		}
		if err != nil {
			return fmt.Errorf("lock financial account: %w", err)
		}

		coOwners, err = listCoOwners(ctx, tx, input.FinancialAccountID)
		if err != nil {
			return err
		}
		if len(coOwners) > 0 {
			return nil
		}

		if account.ClosedAt != nil {
			return internalerrors.ErrResourceClosed{ResourceType: "FinancialAccount", ID: account.ID}
		}
		// Entries already posted on the account were not split, so making it
		// joint now would leave them out of the co-owners' shares.
		balances, err := tx.NewSelect().Model((*model.LedgerAccount)(nil)).
			Where("la.financial_account_id = ?", account.ID).Count(ctx)
		if err != nil {
			return fmt.Errorf("count balances: %w", err)
		}
		if balances > 0 {
			return internalerrors.ErrResourceConflict{
				ResourceType: "FinancialAccount",
				Reason:       fmt.Sprintf("account %d already has balances and cannot become joint: open a new joint account and move the money to it", account.ID),
			}
		}

		rows := make([]model.FinancialAccountCoOwner, len(input.CoOwners))
		for i, coOwner := range input.CoOwners {
			rows[i] = model.FinancialAccountCoOwner{FinancialAccountID: account.ID, CounterpartyID: coOwner.CounterpartyID, Share: coOwner.Share}
		}
		_, err = tx.NewInsert().Model(&rows).Exec(ctx)
		if notFound := sqllib.ParentNotFound(err); notFound != nil {
			return notFound
		}
		if err != nil {
			return fmt.Errorf("insert co-owners: %w", err)
		}
		coOwners, err = listCoOwners(ctx, tx, account.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &cot.CreateCoOwnersResult{CoOwners: coOwners}, nil
}
