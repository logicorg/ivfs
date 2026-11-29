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

func registerGet(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "get-asset",
		Method:      http.MethodGet,
		Path:        "/api/assets/{id}",
		Summary:     "Get an asset",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *GetAssetInput) (*GetAssetOutput, error) {
		result, err := gateway.RunWorkflow[at.RetrieveAssetResult](ctx, c, assetswf.RetrieveAsset, &at.RetrieveAssetParams{ID: in.ID})
		if err != nil {
			return nil, err
		}
		return &GetAssetOutput{Body: fromModel(result.Asset)}, nil
	})
}
