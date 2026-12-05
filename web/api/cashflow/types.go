package cashflow

import (
	"time"

	"github.com/logicorg/ivfs/web/api/gateway"
)

// FlowsInput is the request of GET /api/cashflow/flows.
type FlowsInput struct {
	From time.Time `query:"from" required:"true" doc:"count entries that occurred at or after this instant"`
	To   time.Time `query:"to" required:"true" doc:"count entries that occurred before this instant"`
}

// CurrencyFlows is what moved in one currency during a period besides income
// and expenses.
type CurrencyFlows struct {
	CurrencyID   int64          `json:"currencyId"`
	CurrencyCode string         `json:"currencyCode"`
	Invested     gateway.Amount `json:"invested" doc:"net put into investments at cost; negative when more came out at cost than went in"`
	RealisedGain gateway.Amount `json:"realisedGain" doc:"what sales received above the average cost of the units sold"`
	RealisedLoss gateway.Amount `json:"realisedLoss" doc:"what sales received below the average cost of the units sold, positive"`
	GainUnknown  bool           `json:"gainUnknown" doc:"a sale had a cost that cannot be told, so it has no gain or loss and lowers invested by what it received"`
	ConvertedIn  gateway.Amount `json:"convertedIn" doc:"what conversions brought into this currency, without their fees"`
	ConvertedOut gateway.Amount `json:"convertedOut" doc:"what conversions took out of this currency, without their fees"`
	Borrowed     gateway.Amount `json:"borrowed" doc:"the increase of debts, netted within each entry"`
	Repaid       gateway.Amount `json:"repaid" doc:"the decrease of debts, netted within each entry"`
}

// FlowList is the flows of each currency with any in the period, ordered by
// currency id.
type FlowList struct {
	Flows []CurrencyFlows `json:"flows"`
}

// FlowsOutput is the response of GET /api/cashflow/flows.
type FlowsOutput struct {
	Body FlowList
}
