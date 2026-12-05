package cashflow

import (
	"time"

	"github.com/logicorg/ivfs/web/api/categories"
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

// SeriesInput is the request of GET /api/cashflow/series.
type SeriesInput struct {
	// Bounds are RFC 3339 instants, parsed by the handler: Huma's query
	// parsing takes no list of times.
	Bounds []string `query:"bounds,explode" required:"true" doc:"the instants between periods, oldest first, one parameter each, such as bounds=2026-01-01T00:00:00Z&bounds=2026-02-01T00:00:00Z for January; at most 36 periods"`
}

// SeriesPeriod is one period's category totals and flows.
type SeriesPeriod struct {
	// From is the start of the period, included.
	From time.Time `json:"from"`
	// To is the end of the period, excluded.
	To time.Time `json:"to"`
	// Totals are as GET /api/categories/totals answers them.
	Totals []categories.CategoryTotal `json:"totals"`
	// Flows are as GET /api/cashflow/flows answers them.
	Flows []CurrencyFlows `json:"flows"`
}

// SeriesList is one entry per period, in the order of the bounds.
type SeriesList struct {
	// Periods follow the order of the bounds.
	Periods []SeriesPeriod `json:"periods"`
}

// SeriesOutput is the response of GET /api/cashflow/series.
type SeriesOutput struct {
	// Body is the series.
	Body SeriesList
}
