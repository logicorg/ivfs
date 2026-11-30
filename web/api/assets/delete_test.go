package assets

import (
	"net/http"
	"testing"

	at "github.com/logicorg/ivfs/finance/common/types/assettypes"
	assetswf "github.com/logicorg/ivfs/finance/workflows/assets"
	"github.com/logicorg/ivfs/web/api/apitest"
	"go.temporal.io/sdk/temporal"
)

// TestDelete checks that the id is passed to DeleteAsset, that an asset still
// referenced is a 409, and that an invalid id runs no workflow.
func TestDelete(t *testing.T) {
	apitest.RunCases(t, Register, map[string]apitest.Case{
		"delete an asset": {
			Method: http.MethodDelete, Path: "/api/assets/7",
			Call:       &apitest.WorkflowCall{Workflow: assetswf.DeleteAsset, Params: at.DeleteAssetParams{ID: 7}},
			WantStatus: http.StatusNoContent,
		},
		"delete an asset still referenced": {
			Method: http.MethodDelete, Path: "/api/assets/7",
			Call: &apitest.WorkflowCall{
				Workflow: assetswf.DeleteAsset,
				Params:   at.DeleteAssetParams{ID: 7},
				Err:      temporal.NewApplicationError("resource Asset conflict: still referenced by portfolio.position_movement.asset_id", "ErrResourceConflict"),
			},
			WantStatus: http.StatusConflict,
			WantBody:   apitest.Problem(http.StatusConflict, "resource Asset conflict: still referenced by portfolio.position_movement.asset_id"),
		},
		"an invalid id": {
			Method: http.MethodDelete, Path: "/api/assets/0",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
