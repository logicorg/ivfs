package assetvaluetypes

import (
	"fmt"

	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
)

// checkScale refuses a value with more decimal places than the column keeps:
// PostgreSQL would round it, so the value stored would not be the one entered,
// and entering it again would conflict with its own rounded copy.
func checkScale(value decimal.Decimal) error {
	if !value.Round(model.MoneyScale).Equal(value) {
		return errors.ErrInvalidParameter{Description: fmt.Sprintf(
			"value %s has more than %d decimal places", value, model.MoneyScale,
		)}
	}
	return nil
}
