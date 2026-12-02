package value

import (
	"context"
	"fmt"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// InsertAssetValue inserts the value of an asset on a day, or returns the one
// already there unchanged when it has the same currency and value, so a retry
// is harmless. Any other value on that UTC day is a conflict: an asset has one
// value a day, or the one that counts would be a tie.
func (a *AssetValueActivity) InsertAssetValue(ctx context.Context, params avt.InsertAssetValueParams) (*avt.InsertAssetValueResult, error) {
	if err := params.Validate(); err != nil {
		return nil, err
	}
	params.Date = params.Date.UTC()

	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	var result *avt.InsertAssetValueResult
	err = db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		existing, err := valueOnDay(ctx, tx, params.AssetID, params.Date, 0)
		if err != nil {
			return err
		}
		if existing != nil {
			result, err = sameOrTaken(existing, params)
			return err
		}

		assetValue := &model.AssetValue{
			AssetID:    params.AssetID,
			CurrencyID: params.CurrencyID,
			Value:      params.Value,
			ObservedAt: params.Date,
		}
		_, err = tx.NewInsert().Model(assetValue).Returning("id").Exec(ctx)
		if notFound := sqllib.ParentNotFound(err); notFound != nil {
			return notFound
		}
		if err != nil {
			return fmt.Errorf("insert asset value: %w", err)
		}
		result = &avt.InsertAssetValueResult{ID: assetValue.ID}
		return nil
	})
	if sqllib.IsAlreadyExists(err) {
		// A concurrent insert took the day after the lookup, possibly this
		// one's own retry; the aborted transaction cannot look, so look again.
		existing, lookupErr := valueOnDay(ctx, db, params.AssetID, params.Date, 0)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if existing != nil {
			return sameOrTaken(existing, params)
		}
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}

// sameOrTaken returns existing when it is the value params enter again, and
// the conflict of a taken day otherwise.
func sameOrTaken(existing *model.AssetValue, params avt.InsertAssetValueParams) (*avt.InsertAssetValueResult, error) {
	if existing.CurrencyID != params.CurrencyID || !existing.Value.Equal(params.Value) {
		return nil, dayTaken(params.Date)
	}
	return &avt.InsertAssetValueResult{ID: existing.ID}, nil
}
