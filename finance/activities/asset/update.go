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
// refused, and so is a name or an ISIN another asset has: InsertAsset finds
// assets by name (ADR 0005), so two with one name would make it return either.
// Writing the same fields again changes nothing more, so a retry is harmless.
func (a *AssetActivity) UpdateAsset(
	ctx context.Context,
	params at.UpdateAssetParams,
) (*at.UpdateAssetResult, error) {
	if err := validateFindBy(params.FindBy); err != nil {
		return nil, err
	}
	if params.Name != nil && strings.TrimSpace(*params.Name) == "" {
		return nil, errors.ErrMissingRequiredParameter{Parameters: []string{"Name"}}
	}

	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	var result *at.UpdateAssetResult
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		asset, err := findAssetForUpdate(ctx, tx, params.FindBy)
		if err != nil {
			return err
		}

		if params.Name != nil {
			asset.Name = *params.Name
			taken, err := tx.NewSelect().Model((*model.Asset)(nil)).
				Where("name = ?", asset.Name).Where("id <> ?", asset.ID).Exists(ctx)
			if err != nil {
				return fmt.Errorf("check asset name: %w", err)
			}
			if taken {
				return errors.ErrResourceConflict{ResourceType: "Asset", Reason: fmt.Sprintf("another asset is already named %q", asset.Name)}
			}
		}
		if params.UpdateDescription {
			asset.Description = params.Description
		}
		if params.UpdateTicker {
			asset.Ticker = params.Ticker
		}
		if params.UpdateISIN {
			asset.ISIN = params.ISIN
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

// findAssetForUpdate locks the asset fb names, so the name check and the write
// see the same row.
func findAssetForUpdate(ctx context.Context, tx bun.Tx, fb at.RetrieveAssetParams) (*model.Asset, error) {
	query := tx.NewSelect().Model((*model.Asset)(nil))
	switch {
	case fb.ID > 0:
		query = query.Where("id = ?", fb.ID)
	case fb.Name != "":
		query = query.Where("name = ?", fb.Name)
	case fb.ISIN != "":
		query = query.Where("isin = ?", fb.ISIN)
	default:
		query = query.Where("ticker = ?", fb.Ticker)
	}

	asset := &model.Asset{}
	if err := query.Limit(1).For("UPDATE").Scan(ctx, asset); err != nil {
		if sqllib.IsNotFound(err) {
			return nil, errors.ErrNotFound{ResourceType: "Asset", Err: err}
		}
		return nil, fmt.Errorf("retrieve asset: %w", err)
	}
	return asset, nil
}

func validateFindBy(fb at.RetrieveAssetParams) error {
	if fb.ID <= 0 && fb.Name == "" && fb.Ticker == "" && fb.ISIN == "" {
		return errors.ErrInvalidParameter{Description: "at least one of ID, Name, ISIN or Ticker must be provided to find the asset"}
	}
	return nil
}
