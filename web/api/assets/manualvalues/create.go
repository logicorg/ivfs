package manualvalues

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows/assets/assetvalues"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerCreate(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "create-manual-asset-value",
		Method:      http.MethodPost,
		Path:        "/api/assets/{id}/manual-values",
		Summary:     "Enter the value of an asset on a day",
		Description: "An asset has one value a day, in any currency. Entering the same value again returns it; " +
			"another one on a day that has a value is a conflict, and changes nothing.",
		Tags:   tags,
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusConflict},
	}, func(ctx context.Context, in *CreateManualValueInput) (*CreateManualValueOutput, error) {
		day, err := parseDate(in.Body.Date)
		if err != nil {
			return nil, err
		}
		result, err := gateway.RunWorkflow[avt.InsertAssetValueResult](ctx, c, assetvalues.InsertAssetValue, avt.InsertAssetValueParams{
			AssetID: in.ID, CurrencyID: in.Body.CurrencyID, Date: day, Value: in.Body.Value.Decimal,
		})
		if err != nil {
			return nil, err
		}
		return &CreateManualValueOutput{Body: CreatedManualValue{ID: result.ID}}, nil
	})
}
