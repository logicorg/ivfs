package journal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
)

// RetrieveOpeningBalance returns a balance's opening entry, with the amount it
// books on the balance in its natural direction. A ledger account with no
// opening entry, or none at all, fails with ErrNotFound.
func (a *Activities) RetrieveOpeningBalance(ctx context.Context, params jt.RetrieveOpeningBalanceParams) (*jt.RetrieveOpeningBalanceResult, error) {
	if params.LedgerAccountID <= 0 {
		return nil, internalerrors.ErrInvalidParameter{Description: "ledger account id must be greater than 0"}
	}
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	var balance model.LedgerAccount
	if err := db.NewSelect().Model(&balance).Where("la.id = ?", params.LedgerAccountID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, internalerrors.ErrNotFound{ResourceType: "LedgerAccount", ID: params.LedgerAccountID}
		}
		return nil, fmt.Errorf("retrieve ledger account %d: %w", params.LedgerAccountID, err)
	}

	var entry model.JournalEntry
	err = db.NewSelect().Model(&entry).Relation("Postings").
		Where("je.idempotency_key = ?", jt.OpeningBalanceKey(balance.ID)).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, internalerrors.ErrNotFound{ResourceType: "OpeningBalance", ID: balance.ID}
	}
	if err != nil {
		return nil, fmt.Errorf("retrieve the opening entry of ledger account %d: %w", balance.ID, err)
	}

	return &jt.RetrieveOpeningBalanceResult{
		JournalEntryID: entry.ID,
		Amount:         openingAmount(&balance, entry.Postings),
		At:             entry.OccurredAt,
	}, nil
}
