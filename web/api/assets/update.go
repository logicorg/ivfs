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

func registerUpdate(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "update-asset",
		Method:      http.MethodPatch,
		Path:        "/api/assets/{id}",
		Summary:     "Change an asset's name, ticker, ISIN, or description",
		Description: "A name or an ISIN another asset has is a conflict, and changes nothing.",
		Tags:        tags,
		Errors:      []int{http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusConflict},
	}, func(ctx context.Context, in *UpdateAssetInput) (*struct{}, error) {
		params := at.UpdateAssetParams{FindBy: at.RetrieveAssetParams{ID: in.ID}, Name: in.Body.Name}
		params.Ticker, params.UpdateTicker = optional(in.Body.Ticker)
		params.ISIN, params.UpdateISIN = optional(in.Body.ISIN)
		params.Description, params.UpdateDescription = optional(in.Body.Description)
		return nil, gateway.RunWorkflowWithoutResult(ctx, c, assetswf.UpdateAsset, params)
	})
}

// optional is the change to an optional field: none when the body omits it,
// and clearing it when the body sends it empty.
func optional(s *string) (*string, bool) {
	if s == nil {
		return nil, false
	}
	if *s == "" {
		return nil, true
	}
	return s, true
}
