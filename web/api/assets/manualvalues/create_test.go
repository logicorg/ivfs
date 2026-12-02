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

// TestCreate checks that the form reaches InsertAssetValue with its date as
// the start of the UTC day and its value exact, that a taken day is a 409 and
// an unknown asset or currency a 404, and that a form Huma or the date
// rejects runs no workflow.
func TestCreate(t *testing.T) {
	dec1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	insert := func(value string, result *avt.InsertAssetValueResult, err error) *apitest.WorkflowCall {
		return &apitest.WorkflowCall{
			Workflow: assetvalues.InsertAssetValue,
			Params:   avt.InsertAssetValueParams{AssetID: 7, CurrencyID: 2, Date: dec1, Value: decimal.RequireFromString(value)},
			Result:   result, Err: err,
		}
	}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"enter a value": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01","value":"231.45","currencyId":2}`,
			Call:       insert("231.45", &avt.InsertAssetValueResult{ID: 11}, nil),
			WantStatus: http.StatusOK, WantBody: `{"id":11}`,
		},
		"a value with many digits": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01","value":"0.00012345","currencyId":2}`,
			Call:       insert("0.00012345", &avt.InsertAssetValueResult{ID: 11}, nil),
			WantStatus: http.StatusOK, WantBody: `{"id":11}`,
		},
		"a day that has a value": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body: `{"date":"2026-12-01","value":"231.45","currencyId":2}`,
			Call: insert("231.45", nil, temporal.NewApplicationError(
				"resource AssetValue conflict: a value for 2026-12-01 already exists; change or delete it instead", "ErrResourceConflict")),
			WantStatus: http.StatusConflict,
			WantBody: apitest.Problem(http.StatusConflict,
				"resource AssetValue conflict: a value for 2026-12-01 already exists; change or delete it instead"),
		},
		"an asset that does not exist": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01","value":"231.45","currencyId":2}`,
			Call:       insert("231.45", nil, temporal.NewApplicationError("resource Asset not found with ID: 7", "ErrNotFound")),
			WantStatus: http.StatusNotFound,
			WantBody:   apitest.Problem(http.StatusNotFound, "resource Asset not found with ID: 7"),
		},
		"no date": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"value":"231.45","currencyId":2}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"a date that is not a day": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01T10:00:00Z","value":"231.45","currencyId":2}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"a value that is not a decimal": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01","value":"1e3","currencyId":2}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"no currency": {
			Method: http.MethodPost, Path: "/api/assets/7/manual-values",
			Body:       `{"date":"2026-12-01","value":"231.45"}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
		"an invalid id": {
			Method: http.MethodPost, Path: "/api/assets/0/manual-values",
			Body:       `{"date":"2026-12-01","value":"231.45","currencyId":2}`,
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
