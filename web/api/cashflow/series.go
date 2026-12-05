package cashflow

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/web/api/categories"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerSeries(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "get-cashflow-series",
		Method:      http.MethodGet,
		Path:        "/api/cashflow/series",
		Summary:     "Report each period's category totals and flows over consecutive periods",
		Description: "Each period answers what GET /api/categories/totals and GET /api/cashflow/flows answer for it " +
			"alone. The caller gives the bounds, so a month can start at midnight in the reader's time zone.",
		Tags:   tags,
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *SeriesInput) (*SeriesOutput, error) {
		params := rpt.CashflowSeriesParams{Bounds: make([]time.Time, 0, len(in.Bounds))}
		for i, text := range in.Bounds {
			bound, err := time.Parse(time.RFC3339, text)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(fmt.Sprintf(
					"bounds[%d] %q is not an RFC 3339 instant, such as 2026-01-01T00:00:00Z", i, text))
			}
			params.Bounds = append(params.Bounds, bound)
		}
		result, err := gateway.RunWorkflow[rpt.CashflowSeriesResult](ctx, c, reportingwf.CashflowSeries, params)
		if err != nil {
			return nil, err
		}
		out := &SeriesOutput{Body: SeriesList{Periods: make([]SeriesPeriod, 0, len(result.Periods))}}
		for _, p := range result.Periods {
			period := SeriesPeriod{
				From: p.From, To: p.To,
				Totals: make([]categories.CategoryTotal, 0, len(p.Totals)),
				Flows:  make([]CurrencyFlows, 0, len(p.Flows)),
			}
			for _, total := range p.Totals {
				period.Totals = append(period.Totals, categories.NewCategoryTotal(total))
			}
			for _, f := range p.Flows {
				period.Flows = append(period.Flows, newCurrencyFlows(f))
			}
			out.Body.Periods = append(out.Body.Periods, period)
		}
		return out, nil
	})
}
