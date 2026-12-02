package assetvalues

import (
	"github.com/logicorg/ivfs/finance/activities/asset/value"
	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows"
	"go.temporal.io/sdk/workflow"
)

// ListAssetValues lists the values of an asset, oldest first, from Since when
// it is set.
func ListAssetValues(ctx workflow.Context, params avt.RetrieveAssetValuesParams) (*avt.RetrieveAssetValuesResult, error) {
	ctx = workflow.WithActivityOptions(ctx, workflows.GetDefaultActivityOptions())

	var ava *value.AssetValueActivity
	res := new(avt.RetrieveAssetValuesResult)
	err := workflow.ExecuteActivity(ctx, ava.RetrieveAssetValues, params).Get(ctx, res)
	return res, err
}
