package asset

import (
	"context"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// RetrieveAsset retrieves an asset from the DB
func (a *AssetActivity) RetrieveAsset(
	ctx context.Context,
	params at.RetrieveAssetParams,
) (*at.RetrieveAssetResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	query, err := findAssetQuery(db, params)
	if err != nil {
		return nil, err
	}

	retrieved := &model.Asset{}
	err = query.Scan(ctx, retrieved)
	if err != nil {
		if sqllib.IsNotFound(err) {
			return nil, errors.ErrNotFound{
				ResourceType: "Asset",
				Err:          err,
			}
		}
		return nil, err
	}

	return &at.RetrieveAssetResult{Asset: retrieved}, nil
}

// findAssetQuery selects the asset fb identifies, by the first of ID, name,
// ISIN, and ticker it sets.
func findAssetQuery(db bun.IDB, fb at.RetrieveAssetParams) (*bun.SelectQuery, error) {
	if fb.ID < 0 {
		return nil, errors.ErrInvalidParameter{Description: "ID must be greater than or equal to 0"}
	}
	switch {
	case fb.ID > 0:
		return model.FindAssetByIDQuery(db, fb.ID), nil
	case fb.Name != "":
		return model.FindAssetByNameQuery(db, fb.Name), nil
	case fb.ISIN != "":
		return model.FindAssetByISINQuery(db, fb.ISIN), nil
	case fb.Ticker != "":
		return model.FindAssetByTickerQuery(db, fb.Ticker), nil
	}
	return nil, errors.ErrInvalidParameter{Description: "at least one asset identifier must be provided (ID, Name, ISIN, or Ticker)"}
}

// RetrieveAllAssets retrives all assets from the DB
func (a *AssetActivity) RetrieveAllAssets(ctx context.Context) ([]*model.Asset, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	assets := make([]*model.Asset, 0)

	err = db.NewSelect().Model((*model.Asset)(nil)).Scan(ctx, assets)
	if err != nil {
		return nil, err
	}
	return assets, nil
}
