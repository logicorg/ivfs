package assetvaluetypes

import (
	"time"

	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// UpdateAssetValueParams changes the value with ID, which has to be one of the
// asset with AssetID; an omitted field stays as it is.
type UpdateAssetValueParams struct {
	ID         int64
	AssetID    int64
	ObservedAt *time.Time
	CurrencyID *int64
	Value      *decimal.Decimal
}

// Validate checks the value and its asset are set, and a new value fits the
// column.
func (p *UpdateAssetValueParams) Validate() error {
	var missing []string
	if p.ID == 0 {
		missing = append(missing, "ID")
	}
	if p.AssetID == 0 {
		missing = append(missing, "AssetID")
	}
	if len(missing) > 0 {
		return errors.ErrMissingRequiredParameter{Parameters: missing}
	}
	if p.Value != nil {
		return checkScale(*p.Value)
	}
	return nil
}

// UpdateAssetValueResult is the result of an update asset value operation
type UpdateAssetValueResult struct {
	AssetValue *model.AssetValue
}
