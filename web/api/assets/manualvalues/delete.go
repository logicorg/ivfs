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

func registerDelete(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "delete-manual-asset-value",
		Method:      http.MethodDelete,
		Path:        "/api/assets/{id}/manual-values/{valueId}",
		Summary:     "Delete a value entered by hand",
		Description: "Deleting a value that does not exist, or is another asset's, changes nothing.",
		Tags:        tags,
		Errors:      []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *DeleteManualValueInput) (*struct{}, error) {
		return nil, gateway.RunWorkflowWithoutResult(ctx, c, assetvalues.DeleteAssetValue,
			avt.DeleteAssetValueParams{ID: in.ValueID, AssetID: in.ID})
	})
}
