package value

import (
	"context"
	"fmt"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// UpdateAssetValue changes the fields params set on a value of the asset. A
// value of another asset is not found, so a caller cannot reach it through the
// wrong asset. Moving it to a UTC day that has another value is a conflict, as
// for InsertAssetValue. Writing the same fields again changes nothing more.
func (a *AssetValueActivity) UpdateAssetValue(ctx context.Context, params avt.UpdateAssetValueParams) (*avt.UpdateAssetValueResult, error) {
	if err := params.Validate(); err != nil {
		return nil, err
	}

	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	var result *avt.UpdateAssetValueResult
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		assetValue := &model.AssetValue{}
		err := tx.NewSelect().Model(assetValue).
			Where("id = ?", params.ID).
			Where("asset_id = ?", params.AssetID).
			For("UPDATE").
			Scan(ctx)
		if sqllib.IsNotFound(err) {
			return errors.ErrNotFound{ResourceType: "AssetValue", ID: params.ID, Err: err}
		}
		if err != nil {
			return fmt.Errorf("retrieve asset value %d: %w", params.ID, err)
		}

		if params.ObservedAt != nil {
			assetValue.ObservedAt = params.ObservedAt.UTC()
			taken, err := valueOnDay(ctx, tx, assetValue.AssetID, assetValue.ObservedAt, assetValue.ID)
			if err != nil {
				return err
			}
			if taken != nil {
				return dayTaken(assetValue.ObservedAt)
			}
		}
		if params.CurrencyID != nil {
			assetValue.CurrencyID = *params.CurrencyID
		}
		if params.Value != nil {
			assetValue.Value = *params.Value
		}

		_, err = tx.NewUpdate().Model(assetValue).WherePK().Exec(ctx)
		if notFound := sqllib.ParentNotFound(err); notFound != nil {
			return notFound
		}
		if sqllib.IsAlreadyExists(err) {
			// A concurrent write took the day after the lookup above.
			return dayTaken(assetValue.ObservedAt)
		}
		if err != nil {
			return fmt.Errorf("update asset value %d: %w", assetValue.ID, err)
		}
		result = &avt.UpdateAssetValueResult{AssetValue: assetValue}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
