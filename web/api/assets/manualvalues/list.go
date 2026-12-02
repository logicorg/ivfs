package manualvalues

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows/assets/assetvalues"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerList(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "list-manual-asset-values",
		Method:      http.MethodGet,
		Path:        "/api/assets/{id}/manual-values",
		Summary:     "List the values of an asset entered by hand",
		Tags:        tags,
		Errors:      []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *ListManualValuesInput) (*ListManualValuesOutput, error) {
		result, err := gateway.RunWorkflow[avt.RetrieveAssetValuesResult](ctx, c, assetvalues.ListAssetValues,
			avt.RetrieveAssetValuesParams{AssetID: in.ID})
		if err != nil {
			return nil, err
		}
		out := &ListManualValuesOutput{Body: ManualValueList{Values: make([]ManualValue, 0, len(result.AssetValues))}}
		for _, v := range result.AssetValues {
			out.Body.Values = append(out.Body.Values, ManualValue{
				ID: v.ID, Date: v.ObservedAt.UTC().Format(time.DateOnly),
				Value: gateway.NewAmount(v.Value), CurrencyID: v.CurrencyID,
			})
		}
		return out, nil
	})
}
