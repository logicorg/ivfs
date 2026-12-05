package cashflow

import (
	"net/http"
	"testing"
	"time"

	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/web/api/apitest"
	"github.com/shopspring/decimal"
	"go.temporal.io/sdk/temporal"
)

// TestFlows checks that the period reaches CashflowFlows, that each flow is
// answered as an exact amount, and that a period the workflow rejects, or one
// not given, is a 422.
func TestFlows(t *testing.T) {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	february := january.AddDate(0, 1, 0)
	month := rpt.CashflowFlowsParams{From: january, To: february}
	path := "/api/cashflow/flows?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z"

	apitest.RunCases(t, Register, map[string]apitest.Case{
		"a month": {
			Method: http.MethodGet, Path: path,
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.CashflowFlows, Params: month,
				Result: rpt.CashflowFlowsResult{Flows: []rpt.CashflowFlows{
					{
						CurrencyID: 1, CurrencyCode: "EUR",
						Invested: decimal.RequireFromString("-49.5"), RealisedGain: decimal.RequireFromString("0.5"),
						ConvertedOut: decimal.RequireFromString("100"), Borrowed: decimal.RequireFromString("15"),
						Repaid: decimal.RequireFromString("10.25"),
					},
					{CurrencyID: 2, CurrencyCode: "USD", RealisedLoss: decimal.RequireFromString("3"), GainUnknown: true, ConvertedIn: decimal.RequireFromString("110")},
				}},
			},
			WantStatus: http.StatusOK,
			WantBody: `{"flows":[` +
				`{"currencyId":1,"currencyCode":"EUR","invested":"-49.5","realisedGain":"0.5","realisedLoss":"0","gainUnknown":false,` +
				`"convertedIn":"0","convertedOut":"100","borrowed":"15","repaid":"10.25"},` +
				`{"currencyId":2,"currencyCode":"USD","invested":"0","realisedGain":"0","realisedLoss":"3","gainUnknown":true,` +
				`"convertedIn":"110","convertedOut":"0","borrowed":"0","repaid":"0"}]}`,
		},
		"a month without flows": {
			Method: http.MethodGet, Path: path,
			Call:       &apitest.WorkflowCall{Workflow: reportingwf.CashflowFlows, Params: month, Result: rpt.CashflowFlowsResult{}},
			WantStatus: http.StatusOK, WantBody: `{"flows":[]}`,
		},
		"a period that ends before it starts": {
			Method: http.MethodGet, Path: "/api/cashflow/flows?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z",
			Call: &apitest.WorkflowCall{
				Workflow: reportingwf.CashflowFlows, Params: rpt.CashflowFlowsParams{From: february, To: january},
				Err: temporal.NewApplicationError("invalid parameter: the end of the period must be after its start", "ErrInvalidParameter"),
			},
			WantStatus: http.StatusUnprocessableEntity,
		},
		"a period without an end": {
			Method: http.MethodGet, Path: "/api/cashflow/flows?from=2026-01-01T00:00:00Z",
			WantStatus: http.StatusUnprocessableEntity,
		},
	})
}
