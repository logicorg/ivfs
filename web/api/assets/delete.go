package assets

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	assetswf "github.com/logicorg/ivfs/finance/workflows/assets"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerDelete(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "delete-asset",
		Method:      http.MethodDelete,
		Path:        "/api/assets/{id}",
		Summary:     "Delete an asset that nothing references",
		Description: "An asset with position movements or values cannot be deleted. Deleting an asset that does not exist changes nothing.",
		Tags:        tags,
		Errors:      []int{http.StatusUnprocessableEntity, http.StatusConflict},
	}, func(ctx context.Context, in *DeleteAssetInput) (*struct{}, error) {
		return nil, gateway.RunWorkflowWithoutResult(ctx, c, assetswf.DeleteAsset, at.DeleteAssetParams{ID: in.ID})
	})
}
