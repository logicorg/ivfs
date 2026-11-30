package assets

import (
	"net/http"
	"testing"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	assetswf "github.com/logicorg/ivfs/finance/workflows/assets"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"go.temporal.io/sdk/temporal"
)

// TestGet checks that an asset is returned with its optional fields only when
// set, that a missing one is a 404, and that an invalid id runs no workflow.
func TestGet(t *testing.T) {
	apitest.RunCases(t, Register, map[string]apitest.Case{
		"an asset": {
			Method: http.MethodGet, Path: "/api/assets/7",
			Call: &apitest.WorkflowCall{
				Workflow: assetswf.RetrieveAsset,
				Params:   &at.RetrieveAssetParams{ID: 7},
				Result: at.RetrieveAssetResult{Asset: &model.Asset{
					ID: 7, Name: "Vanguard FTSE All-World", Kind: model.AssetKindETF,
					Ticker: ptr.NewPtr("VWCE"), ISIN: ptr.NewPtr("IE00BK5BQT80"),
				}},
			},
			WantStatus: http.StatusOK,
			WantBody:   `{"id":7,"name":"Vanguard FTSE All-World","kind":"etf","ticker":"VWCE","isin":"IE00BK5BQT80"}`,
		},
		"an asset that does not exist": {
			Method: http.MethodGet, Path: "/api/assets/9",
			Call: &apitest.WorkflowCall{
				Workflow: assetswf.RetrieveAsset,
				Params:   &at.RetrieveAssetParams{ID: 9},
				Err:      temporal.NewApplicationError("resource Asset not found", "ErrNotFound"),
			},
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource Asset not found"),
		},
		"an invalid id": {
			Method: http.MethodGet, Path: "/api/assets/0",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
