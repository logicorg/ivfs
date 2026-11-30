package assets

import (
	"net/http"
	"testing"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	assetswf "github.com/logicorg/ivfs/finance/workflows/assets"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"go.temporal.io/sdk/temporal"
)

// TestUpdate checks that only the fields in the body are passed to
// UpdateAsset, that an empty optional field clears it, that a missing asset is
// a 404 and a taken name or ISIN a 409, and that a body Huma rejects runs no
// workflow.
func TestUpdate(t *testing.T) {
	update := func(params at.UpdateAssetParams, err error) *apitest.WorkflowCall {
		params.FindBy = at.RetrieveAssetParams{ID: 7}
		return &apitest.WorkflowCall{Workflow: assetswf.UpdateAsset, Params: params, Err: err}
	}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"rename an asset": {
			Method: http.MethodPatch, Path: "/api/assets/7", Body: `{"name":"All-World"}`,
			Call:       update(at.UpdateAssetParams{Name: ptr.NewPtr("All-World")}, nil),
			WantStatus: http.StatusNoContent,
		},
		"set every field": {
			Method: http.MethodPatch, Path: "/api/assets/7",
			Body: `{"name":"All-World","ticker":"VWCE","isin":"IE00BK5BQT80","description":"acc"}`,
			Call: update(at.UpdateAssetParams{
				Name:   ptr.NewPtr("All-World"),
				Ticker: ptr.NewPtr("VWCE"), UpdateTicker: true,
				ISIN: ptr.NewPtr("IE00BK5BQT80"), UpdateISIN: true,
				Description: ptr.NewPtr("acc"), UpdateDescription: true,
			}, nil),
			WantStatus: http.StatusNoContent,
		},
		"clear the optional fields": {
			Method: http.MethodPatch, Path: "/api/assets/7", Body: `{"ticker":"","isin":"","description":""}`,
			Call:       update(at.UpdateAssetParams{UpdateTicker: true, UpdateISIN: true, UpdateDescription: true}, nil),
			WantStatus: http.StatusNoContent,
		},
		"an asset that does not exist": {
			Method: http.MethodPatch, Path: "/api/assets/7", Body: `{"name":"All-World"}`,
			Call: update(at.UpdateAssetParams{Name: ptr.NewPtr("All-World")},
				temporal.NewApplicationError("resource Asset not found", "ErrNotFound")),
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource Asset not found"),
		},
		"a name another asset has": {
			Method: http.MethodPatch, Path: "/api/assets/7", Body: `{"name":"Gold"}`,
			Call: update(at.UpdateAssetParams{Name: ptr.NewPtr("Gold")},
				temporal.NewApplicationError(`resource Asset conflict: another asset is already named "Gold"`, "ErrResourceConflict")),
			WantStatus: http.StatusConflict,
			WantBody:   apitest.Problem(http.StatusConflict, `resource Asset conflict: another asset is already named "Gold"`),
		},
		"an empty name": {
			Method: http.MethodPatch, Path: "/api/assets/7", Body: `{"name":""}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid id": {
			Method: http.MethodPatch, Path: "/api/assets/0", Body: `{"name":"All-World"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
