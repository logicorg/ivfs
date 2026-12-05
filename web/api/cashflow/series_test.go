package cashflow

import (
	"net/http"
	"testing"
	"time"

	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestSeries checks that the bounds reach CashflowSeries as instants, that
// each period's totals and flows are answered as exact amounts, and that
// bounds that do not parse, or that the workflow rejects, are a 422.
func TestSeries(t *testing.T) {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	february := january.AddDate(0, 1, 0)
	march := january.AddDate(0, 2, 0)
	path := "/api/cashflow/series?bounds=2026-01-01T00:00:00Z&bounds=2026-02-01T00:00:00Z&bounds=2026-03-01T00:00:00Z"
	twoMonths := rpt.CashflowSeriesParams{Bounds: []time.Time{january, february, march}}

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"two months": {
			Method: http.MethodGet, Path: path,
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.CashflowSeries, Params: twoMonths,
				Result: rpt.CashflowSeriesResult{Periods: []rpt.CashflowSeriesPeriod{
					{
						From: january, To: february,
						Totals: []rpt.CategoryTotal{{CategoryID: ptr.Int64(3), Kind: model.LedgerAccountExpense, CurrencyID: 1, CurrencyCode: "EUR", Total: decimal.RequireFromString("120.50")}},
						Flows:  []rpt.CashflowFlows{{CurrencyID: 1, CurrencyCode: "EUR", Invested: decimal.RequireFromString("100")}},
					},
					{From: february, To: march},
				}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"periods":[` +
				`{"from":"2026-01-01T00:00:00Z","to":"2026-02-01T00:00:00Z",` +
				`"totals":[{"categoryId":3,"kind":"expense","currencyId":1,"currencyCode":"EUR","total":"120.5"}],` +
				`"flows":[{"currencyId":1,"currencyCode":"EUR","invested":"100","realisedGain":"0","realisedLoss":"0","gainUnknown":false,` +
				`"convertedIn":"0","convertedOut":"0","borrowed":"0","repaid":"0"}]},` +
				`{"from":"2026-02-01T00:00:00Z","to":"2026-03-01T00:00:00Z","totals":[],"flows":[]}]}`,
		},
		"a bound that is not an instant": {
			Method: http.MethodGet, Path: "/api/cashflow/series?bounds=2026-01-01&bounds=2026-02-01T00:00:00Z",
			WantStatus: http.StatusUnprocessableEntity,
		},
		"bounds the workflow rejects": {
			Method: http.MethodGet, Path: "/api/cashflow/series?bounds=2026-02-01T00:00:00Z&bounds=2026-01-01T00:00:00Z",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.CashflowSeries, Params: rpt.CashflowSeriesParams{Bounds: []time.Time{february, january}},
				Err: temporal.NewApplicationError("invalid parameter: bounds[1] must be after bounds[0]", "ErrInvalidParameter"),
			},
			WantStatus: http.StatusUnprocessableEntity,
		},
		"no bounds": {
			Method: http.MethodGet, Path: "/api/cashflow/series",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
