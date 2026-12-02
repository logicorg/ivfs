package value

import (
	"context"
	"fmt"
	"time"

	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/sqllib"
	"github.com/uptrace/bun"
)

// valueOnDay is the value of the asset observed on the UTC day of at, other
// than the one with exceptID, or none. One per asset per day is the rule the
// asset_value_asset_utc_day_key index enforces, with the same expression.
func valueOnDay(ctx context.Context, db bun.IDB, assetID int64, at time.Time, exceptID int64) (*model.AssetValue, error) {
	existing := &model.AssetValue{}
	err := db.NewSelect().Model(existing).
		Where("asset_id = ?", assetID).
		Where("(observed_at AT TIME ZONE 'UTC')::date = ?::date", utcDay(at)).
		Where("id <> ?", exceptID).
		Limit(1).
		Scan(ctx)
	if sqllib.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("retrieve the value of asset %d on %s: %w", assetID, utcDay(at), err)
	}
	return existing, nil
}

// dayTaken is the conflict of a value entered on a day that has one already.
func dayTaken(at time.Time) error {
	return errors.ErrResourceConflict{
		ResourceType: "AssetValue",
		Reason:       fmt.Sprintf("a value for %s already exists; change or delete it instead", utcDay(at)),
	}
}

func utcDay(t time.Time) string {
	return t.UTC().Format(time.DateOnly)
}
