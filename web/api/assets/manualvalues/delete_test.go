package manualvalues

import (
	"net/http"
	"testing"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows/assets/assetvalues"
	"github.com/logicorg/ivfs/web/api/apitest"
)

// TestDelete checks that the value and its asset are passed to
// DeleteAssetValue, so it cannot delete another asset's, and that an invalid
// id runs no workflow.
func TestDelete(t *testing.T) {
	apitest.RunCases(t, Register, map[string]apitest.Case{
		"delete a value": {
			Method: http.MethodDelete, Path: "/api/assets/7/manual-values/11",
			Call: &apitest.WorkflowCall{
				Workflow: assetvalues.DeleteAssetValue, Params: avt.DeleteAssetValueParams{ID: 11, AssetID: 7},
				Result: avt.DeleteAssetValueResult{},
			},
			WantStatus: http.StatusNoContent,
		},
		"an invalid asset id": {
			Method: http.MethodDelete, Path: "/api/assets/0/manual-values/11",
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid value id": {
			Method: http.MethodDelete, Path: "/api/assets/7/manual-values/0",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
