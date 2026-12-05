package cashflow

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	reportingwf "github.com/logicorg/ivfs/finance/workflows/ledger/reporting"
	"github.com/logicorg/ivfs/web/api/gateway"
	"go.temporal.io/sdk/client"
)

func registerFlows(api huma.API, c client.Client) {
	huma.Register(api, huma.Operation{
		OperationID: "get-cashflow-flows",
		Method:      http.MethodGet,
		Path:        "/api/cashflow/flows",
		Summary:     "Report what moved into and out of investments, other currencies, and debts over a period",
		Description: "Flows are per currency, besides the income and expenses GET /api/categories/totals reports, " +
			"over the same entries: the period is half-open and only posted entries count. An entry against an " +
			"equity account, such as an opening balance or a transfer in, is left out.",
		Tags:   tags,
		Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *FlowsInput) (*FlowsOutput, error) {
		result, err := gateway.RunWorkflow[rpt.CashflowFlowsResult](ctx, c, reportingwf.CashflowFlows,
			rpt.CashflowFlowsParams{From: in.From, To: in.To})
		if err != nil {
			return nil, err
		}
		out := &FlowsOutput{Body: FlowList{Flows: make([]CurrencyFlows, 0, len(result.Flows))}}
		for _, f := range result.Flows {
			out.Body.Flows = append(out.Body.Flows, newCurrencyFlows(f))
		}
		return out, nil
	})
}

// newCurrencyFlows is a workflow's flows in one currency as the API answers them.
func newCurrencyFlows(f rpt.CashflowFlows) CurrencyFlows {
	return CurrencyFlows{
		CurrencyID: f.CurrencyID, CurrencyCode: f.CurrencyCode,
		Invested:     gateway.NewAmount(f.Invested),
		RealisedGain: gateway.NewAmount(f.RealisedGain), RealisedLoss: gateway.NewAmount(f.RealisedLoss),
		GainUnknown: f.GainUnknown,
		ConvertedIn: gateway.NewAmount(f.ConvertedIn), ConvertedOut: gateway.NewAmount(f.ConvertedOut),
		Borrowed: gateway.NewAmount(f.Borrowed), Repaid: gateway.NewAmount(f.Repaid),
	}
}
