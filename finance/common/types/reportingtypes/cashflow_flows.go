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
	CurrencyID   int64  `json:"currencyId"`
	CurrencyCode string `json:"currencyCode"`
	// Invested is the net put into investments at cost: what "Investments"
	// took in, less what it gave out, plus the realised gain and less the
	// realised loss. It is negative when more came out of investments, at
	// cost, than went in.
	Invested decimal.Decimal `json:"invested"`
	// RealisedGain and RealisedLoss sum the sales in the currency whose
	// proceeds were above, or below, the average cost of the units sold. They
	// are not income or expenses, which the ledger does not book (ADR 0009).
	RealisedGain decimal.Decimal `json:"realisedGain"`
	RealisedLoss decimal.Decimal `json:"realisedLoss"`
	// GainUnknown is set when a sale in the period had a cost that cannot be
	// told. Such a sale counts at cost: no gain or loss, and Invested is only
	// the cash it moved.
	GainUnknown bool `json:"gainUnknown"`
	// ConvertedIn and ConvertedOut are what currency conversions brought into
	// this currency and took out of it, without their fees, which are
	// expenses.
	ConvertedIn  decimal.Decimal `json:"convertedIn"`
	ConvertedOut decimal.Decimal `json:"convertedOut"`
	// Borrowed and Repaid are the increases and decreases of debts, netted
	// within each entry, so moving a debt from one lender to another is
	// neither.
	Borrowed decimal.Decimal `json:"borrowed"`
	Repaid   decimal.Decimal `json:"repaid"`
}

// CashflowFlowsResult is the flows of each currency with any in the period,
// ordered by currency id.
type CashflowFlowsResult struct {
	Flows []CashflowFlows `json:"flows"`
}
