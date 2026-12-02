package manualvalues

import (
	"net/http"
	"testing"
	"time"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows/assets/assetvalues"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestUpdate checks that only the fields in the body reach UpdateAssetValue,
// with the value's asset and a date as the start of its UTC day, that a value
// not found is a 404 and a taken day a 409, and that a body Huma or the date
// rejects runs no workflow.
func TestUpdate(t *testing.T) {
	update := func(params avt.UpdateAssetValueParams, err error) *apitest.WorkflowCall {
		params.ID, params.AssetID = 11, 7
		return &apitest.WorkflowCall{Workflow: assetvalues.UpdateAssetValue, Params: params, Err: err}
	}
	dec3 := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"change every field": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11",
			Body: `{"date":"2026-12-03","value":"240.10","currencyId":1}`,
			Call: update(avt.UpdateAssetValueParams{
				ObservedAt: &dec3, Value: new(decimal.RequireFromString("240.1")), CurrencyID: new(int64(1)),
			}, nil),
			WantStatus: http.StatusNoContent,
		},
		"change only the value": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"value":"240.10"}`,
			Call:       update(avt.UpdateAssetValueParams{Value: new(decimal.RequireFromString("240.1"))}, nil),
			WantStatus: http.StatusNoContent,
		},
		"a value that is not the asset's": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"value":"240.10"}`,
			Call: update(avt.UpdateAssetValueParams{Value: new(decimal.RequireFromString("240.1"))},
				temporal.NewApplicationError("resource AssetValue not found with ID: 11", "ErrNotFound")),
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource AssetValue not found with ID: 11"),
		},
		"a day another value has": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"date":"2026-12-03"}`,
			Call: update(avt.UpdateAssetValueParams{ObservedAt: &dec3}, temporal.NewApplicationError(
				"resource AssetValue conflict: a value for 2026-12-03 already exists; change or delete it instead", "ErrResourceConflict")),
			WantStatus: http.StatusConflict,
			WantBody: apitest.Problem(http.StatusConflict,
				"resource AssetValue conflict: a value for 2026-12-03 already exists; change or delete it instead"),
		},
		"a date that is not a day": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"date":"3 December"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"a value that is not a decimal": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"value":"cheap"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid currency": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/11", Body: `{"currencyId":0}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid value id": {
			Method: http.MethodPatch, Path: "/api/assets/7/manual-values/0", Body: `{"value":"240.10"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
