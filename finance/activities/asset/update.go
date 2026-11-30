package asset

import (
	"context"
	"fmt"
	"strings"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// UpdateAsset changes the fields of an asset that params flag. A blank name is
// refused, and a name or an ISIN another asset has is a conflict: InsertAsset
// finds assets by name, so two with one name would make it return either.
// Writing the same fields again changes nothing more, so a retry is harmless.
func (a *AssetActivity) UpdateAsset(
	ctx context.Context,
	params at.UpdateAssetParams,
) (*at.UpdateAssetResult, error) {
	if params.Name != nil && strings.TrimSpace(*params.Name) == "" {
		return nil, errors.ErrMissingRequiredParameter{Parameters: []string{"Name"}}
	}

	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	var result *at.UpdateAssetResult
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		query, err := findAssetQuery(tx, params.FindBy)
		if err != nil {
			return err
		}
		// The lock keeps a concurrent update of other fields from being
		// overwritten by this one's stale copy.
		asset := &model.Asset{}
		if err := query.Limit(1).For("UPDATE").Scan(ctx, asset); err != nil {
			if sqllib.IsNotFound(err) {
				return errors.ErrNotFound{ResourceType: "Asset", Err: err}
			}
			return fmt.Errorf("retrieve asset: %w", err)
		}

		if params.Name != nil {
			asset.Name = strings.TrimSpace(*params.Name)
		}
		if params.UpdateDescription {
			asset.Description = blankToNil(params.Description)
		}
		if params.UpdateTicker {
			asset.Ticker = blankToNil(params.Ticker)
		}
		if params.UpdateISIN {
			asset.ISIN = blankToNil(params.ISIN)
		}
		if params.CreatedAt != nil {
			asset.CreatedAt = *params.CreatedAt
		}

		_, err = tx.NewUpdate().Model(asset).WherePK().Exec(ctx)
		if conflict := sqllib.AlreadyExists(err, "Asset"); conflict != nil {
			return conflict
		}
		if err != nil {
			return fmt.Errorf("update asset %d: %w", asset.ID, err)
		}
		result = &at.UpdateAssetResult{ID: asset.ID}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// blankToNil is s, or none when it is blank: an empty ISIN stored would
// collide with the next one, since ISINs are unique.
func blankToNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	return s
}
