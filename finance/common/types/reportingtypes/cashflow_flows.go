package reportingtypes

import (
	"time"

	"github.com/shopspring/decimal"
)

// CashflowFlowsParams selects the period to report flows over, half-open as in
// CategoryTotalsParams, so the two read the same entries.
type CashflowFlowsParams struct {
	From time.Time `json:"from" jsonschema:"count entries that occurred at or after this RFC 3339 instant, such as 2026-01-01T00:00:00Z"`
	To   time.Time `json:"to" jsonschema:"count entries that occurred before this RFC 3339 instant, such as 2026-02-01T00:00:00Z"`
}

// Validate checks the parameters without the database.
func (p *CashflowFlowsParams) Validate() error {
	return (&CategoryTotalsParams{From: p.From, To: p.To}).Validate()
}

// CashflowFlows is what moved in one currency during a period besides income
// and expenses, which CategoryTotals reports. Every amount is zero or more,
// except Invested. Entries against an equity account, such as opening
// balances and transfers in, are left out, as they bring in money that was
// already there.
type CashflowFlows struct {
	// CurrencyID is the currency every amount is in.
	CurrencyID int64 `json:"currencyId"`
	// CurrencyCode is the code of the currency, such as EUR.
	CurrencyCode string `json:"currencyCode"`
	// Invested is the net put into investments at cost: what "Investments"
	// took in, less what it gave out, plus the realised gain and less the
	// realised loss. It is negative when more came out of investments, at
	// cost, than went in.
	Invested decimal.Decimal `json:"invested"`
	// RealisedGain sums the sales in the currency whose proceeds were above the
	// average cost of the units sold. It is not income, which the ledger does
	// not book.
	RealisedGain decimal.Decimal `json:"realisedGain"`
	// RealisedLoss sums, as a positive amount, the sales in the currency whose
	// proceeds were below the average cost of the units sold. It is not an
	// expense, which the ledger does not book.
	RealisedLoss decimal.Decimal `json:"realisedLoss"`
	// GainUnknown is set when a sale in the period had a cost that cannot be
	// told. Such a sale has no gain or loss, and lowers Invested by what it
	// received rather than by its cost.
	GainUnknown bool `json:"gainUnknown"`
	// ConvertedIn is what currency conversions brought into this currency,
	// without their fees, which are expenses.
	ConvertedIn decimal.Decimal `json:"convertedIn"`
	// ConvertedOut is what currency conversions took out of this currency,
	// without their fees, which are expenses.
	ConvertedOut decimal.Decimal `json:"convertedOut"`
	// Borrowed is the increase of debts, netted within each entry, so moving a
	// debt from one lender to another is not borrowing.
	Borrowed decimal.Decimal `json:"borrowed"`
	// Repaid is the decrease of debts, netted within each entry, so moving a
	// debt from one lender to another is not repaying.
	Repaid decimal.Decimal `json:"repaid"`
}

// CashflowFlowsResult is the flows of each currency with any in the period,
// ordered by currency id.
type CashflowFlowsResult struct {
	Flows []CashflowFlows `json:"flows"`
}
