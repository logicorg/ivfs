package manualvalues

import (
	"net/http"
	"testing"
	"time"

	avt "github.com/logicorg/ivfs/finance/common/types/assetvaluetypes"
	"github.com/logicorg/ivfs/finance/workflows/assets/assetvalues"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
)

// TestList checks that the asset is passed to ListAssetValues, that a value is
// listed with its UTC day and its exact digits, that none is an empty list,
// and that an invalid id runs no workflow.
func TestList(t *testing.T) {
	list := func(values ...*model.AssetValue) *apitest.WorkflowCall {
		return &apitest.WorkflowCall{
			Workflow: assetvalues.ListAssetValues,
			Params:   avt.RetrieveAssetValuesParams{AssetID: 7},
			Result:   avt.RetrieveAssetValuesResult{AssetValues: values},
		}
	}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"list the values": {
			Method: http.MethodGet, Path: "/api/assets/7/manual-values",
			Call: list(
				&model.AssetValue{ID: 1, AssetID: 7, CurrencyID: 2, Value: decimal.RequireFromString("231.45000000"),
					ObservedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
				// Observed late on 2 December in UTC, already the 3rd at UTC+2: its day is the UTC one.
				&model.AssetValue{ID: 2, AssetID: 7, CurrencyID: 1, Value: decimal.RequireFromString("0.00012345"),
					ObservedAt: time.Date(2026, 12, 3, 0, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))},
			),
			WantStatus: http.StatusOK,
			WantBody: `{"values":[{"id":1,"date":"2026-12-01","value":"231.45","currencyId":2},` +
				`{"id":2,"date":"2026-12-02","value":"0.00012345","currencyId":1}]}`,
		},
		"list no values": {
			Method: http.MethodGet, Path: "/api/assets/7/manual-values",
			Call:       list(),
			WantStatus: http.StatusOK, WantBody: `{"values":[]}`,
		},
		"an invalid id": {
			Method: http.MethodGet, Path: "/api/assets/0/manual-values",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
