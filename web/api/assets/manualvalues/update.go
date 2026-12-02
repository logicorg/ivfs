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

func registerUpdate(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "update-manual-asset-value",
		Method:      http.MethodPatch,
		Path:        "/api/assets/{id}/manual-values/{valueId}",
		Summary:     "Change the day, value, or currency of a value entered by hand",
		Description: "A value of another asset is not found. Moving it to a day that has another value is a conflict, and changes nothing.",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusConflict},
	}, func(ctx context.Context, in *UpdateManualValueInput) (*struct{}, error) {
		params := avt.UpdateAssetValueParams{ID: in.ValueID, AssetID: in.ID, CurrencyID: in.Body.CurrencyID}
		if in.Body.Date != nil {
			day, err := parseDate(*in.Body.Date)
			if err != nil {
				return nil, err
			}
			params.ObservedAt = &day
		}
		if in.Body.Value != nil {
			params.Value = &in.Body.Value.Decimal
		}
		return nil, gateway.RunWorkflowWithoutResult(ctx, c, assetvalues.UpdateAssetValue, params)
	})
}
