package coowners

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	cot "github.com/logicorg/ivfs/finance/common/types/coownertypes"
	internalerrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
)

// ListCoOwners returns the co-owners of a financial account, none when it is
// not joint.
func (a *Activities) ListCoOwners(ctx context.Context, params cot.ListCoOwnersParams) (*cot.ListCoOwnersResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}

	// An account that does not exist would otherwise look like one that is not
	// joint, and its entries would go unsplit.
	err = db.NewSelect().Model((*model.FinancialAccount)(nil)).Column("fa.id").
		Where("fa.id = ?", params.FinancialAccountID).Scan(ctx, new(int64))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, internalerrors.ErrNotFound{ResourceType: "FinancialAccount", ID: params.FinancialAccountID}
	}
	if err != nil {
		return nil, fmt.Errorf("retrieve financial account: %w", err)
	}

	coOwners, err := listCoOwners(ctx, db, params.FinancialAccountID)
	if err != nil {
		return nil, err
	}
	return &cot.ListCoOwnersResult{CoOwners: coOwners}, nil
}
