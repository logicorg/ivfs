package reporting

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/logicorg/ivfs/finance/activities/ledger/internal/positions"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// flowClass is the kind of balance a flowRow nets.
type flowClass string

const (
	flowInvestments flowClass = "investments"
	flowFXClearing  flowClass = "fx_clearing"
	flowLiability   flowClass = "liability"
)

// flowRow is the net of one entry's postings to one class of balance in one
// currency, and for investments of one financial account, as debits less
// credits.
type flowRow struct {
	JournalEntryID     int64           `bun:"journal_entry_id"`
	Class              flowClass       `bun:"class"`
	FinancialAccountID *int64          `bun:"financial_account_id"`
	CurrencyID         int64           `bun:"currency_id"`
	CurrencyCode       string          `bun:"currency_code"`
	Debits             decimal.Decimal `bun:"debits"`
}

// CashflowFlows reports, by currency, what moved into and out of investments,
// other currencies, and debts over the posted entries of a period, besides
// the income and expenses CategoryTotals reports. An entry with a posting to
// an equity account is left out: opening balances and transfers in bring in
// money that was already there.
func (a *Activities) CashflowFlows(ctx context.Context, params rpt.CashflowFlowsParams) (*rpt.CashflowFlowsResult, error) {
	db, err := a.Pools.For(ctx)
	if err != nil {
		return nil, err
	}

	if err := params.Validate(); err != nil {
		return nil, err
	}

	var rows []flowRow
	if err := flowRowsQuery(db, params).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("net cashflow balances: %w", err)
	}
	var brokerages []int64
	for _, row := range rows {
		if row.Class == flowInvestments && !slices.Contains(brokerages, *row.FinancialAccountID) {
			brokerages = append(brokerages, *row.FinancialAccountID)
		}
	}
	var movements []model.PositionMovement
	if len(brokerages) > 0 {
		// A sale's removal depends only on the movements of its position before
		// it, and a movement of an entry occurs when the entry does.
		query := positions.CostBasisMovementsQuery(db, positions.Filter{}).
			Where("pm.financial_account_id IN (?)", bun.List(brokerages)).
			Where("pm.occurred_at < ?", params.To)
		if err := query.Scan(ctx, &movements); err != nil {
			return nil, fmt.Errorf("load position movements: %w", err)
		}
	}

	return &rpt.CashflowFlowsResult{Flows: sumFlows(rows, movements)}, nil
}

// flowRowsQuery nets each counted entry's postings to "Investments", to
// "FX clearing", and to liabilities other than co-owners' shares.
func flowRowsQuery(db bun.IDB, params rpt.CashflowFlowsParams) *bun.SelectQuery {
	class := db.NewRaw(`CASE WHEN la.kind = ? THEN ? WHEN la.financial_account_id IS NULL THEN ? ELSE ? END`,
		model.LedgerAccountLiability, flowLiability, flowFXClearing, flowInvestments)
	// Only investments are told apart by financial account, to match a sale's
	// proceeds to its own brokerage.
	financialAccount := db.NewRaw("CASE WHEN la.kind = ? THEN NULL ELSE la.financial_account_id END", model.LedgerAccountLiability)
	query := db.NewSelect().
		TableExpr("ledger.posting AS p").
		Join("JOIN ledger.journal_entry AS je ON je.id = p.journal_entry_id").
		Join("JOIN ledger.ledger_account AS la ON la.id = p.ledger_account_id").
		Join("JOIN currency.currency AS c ON c.id = la.currency_id").
		ColumnExpr("p.journal_entry_id").
		ColumnExpr("(?) AS class", class).
		ColumnExpr("(?) AS financial_account_id", financialAccount).
		ColumnExpr("la.currency_id").
		ColumnExpr("c.code AS currency_code").
		ColumnExpr("SUM(CASE WHEN p.side = ? THEN p.amount ELSE -p.amount END) AS debits", model.PostingDebit).
		WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			// A co-owner's share of a joint account is their money in it, not
			// a debt of the person's: what moves it is none of their cashflow.
			return q.
				Where("la.kind = ? AND la.counterparty_id IS NULL", model.LedgerAccountLiability).
				WhereOr("la.kind = ? AND la.financial_account_id IS NULL AND lower(la.name) = lower(?)", model.LedgerAccountAsset, lt.FXClearingAccountName).
				WhereOr("la.kind = ? AND la.financial_account_id IS NOT NULL AND lower(la.name) = lower(?)", model.LedgerAccountAsset, model.BrokerageInvestmentsBalance)
		}).
		GroupExpr("p.journal_entry_id, (?), (?), la.currency_id, c.code", class, financialAccount)
	return whereCountedEntry(query, params)
}

// whereCountedEntry keeps the posted entries, aliased je, of the period
// without a posting to an equity account.
func whereCountedEntry(query *bun.SelectQuery, params rpt.CashflowFlowsParams) *bun.SelectQuery {
	return query.
		Where("je.status = ?", model.JournalEntryPosted).
		Where("je.occurred_at >= ?", params.From).
		Where("je.occurred_at < ?", params.To).
		Where(`NOT EXISTS (
			SELECT 1 FROM ledger.posting AS ep
			JOIN ledger.ledger_account AS ela ON ela.id = ep.ledger_account_id
			WHERE ep.journal_entry_id = je.id AND ela.kind = ?)`, model.LedgerAccountEquity)
}

// proceedsKey is a sale's entry and brokerage, which find its proceeds.
type proceedsKey struct{ journalEntryID, financialAccountID int64 }

// sumFlows sums the rows by currency, and measures the gain of each sale among
// the replayed movements whose entry and brokerage have a row of investments.
func sumFlows(rows []flowRow, movements []model.PositionMovement) []rpt.CashflowFlows {
	byCurrency := map[int64]*rpt.CashflowFlows{}
	flowsOf := func(currencyID int64, code string) *rpt.CashflowFlows {
		flows, ok := byCurrency[currencyID]
		if !ok {
			flows = &rpt.CashflowFlows{CurrencyID: currencyID, CurrencyCode: code}
			byCurrency[currencyID] = flows
		}
		return flows
	}

	// proceeds holds the "Investments" postings of each sale's entry and
	// brokerage, by currency.
	proceeds := map[proceedsKey][]flowRow{}
	for _, row := range rows {
		flows := flowsOf(row.CurrencyID, row.CurrencyCode)
		switch row.Class {
		case flowInvestments:
			flows.Invested = flows.Invested.Add(row.Debits)
			key := proceedsKey{row.JournalEntryID, *row.FinancialAccountID}
			proceeds[key] = append(proceeds[key], row)
		case flowFXClearing:
			// Money handed to the clearing account left this currency.
			if row.Debits.IsPositive() {
				flows.ConvertedOut = flows.ConvertedOut.Add(row.Debits)
			} else {
				flows.ConvertedIn = flows.ConvertedIn.Sub(row.Debits)
			}
		case flowLiability:
			// A credit to a liability is more owed.
			if row.Debits.IsPositive() {
				flows.Repaid = flows.Repaid.Add(row.Debits)
			} else {
				flows.Borrowed = flows.Borrowed.Sub(row.Debits)
			}
		}
	}

	_, removals := positions.ReplayRemovals(movements)
	var sales []model.PositionMovement
	salesPerEntry := map[proceedsKey]int{}
	for _, m := range movements {
		if m.Kind != model.PositionMovementTrade || !m.UnitsDelta.IsNegative() || m.JournalEntryID == nil {
			continue
		}
		key := proceedsKey{*m.JournalEntryID, m.FinancialAccountID}
		if _, counted := proceeds[key]; counted {
			sales = append(sales, m)
			salesPerEntry[key]++
		}
	}
	for _, sale := range sales {
		key := proceedsKey{*sale.JournalEntryID, sale.FinancialAccountID}
		received := proceeds[key]
		removal := removals[sale.ID]
		known := !removal.Unknown && len(received) == 1 && salesPerEntry[key] == 1 &&
			(removal.CurrencyID == 0 || removal.CurrencyID == received[0].CurrencyID)
		if !known {
			for _, row := range received {
				byCurrency[row.CurrencyID].GainUnknown = true
			}
			continue
		}
		flows := byCurrency[received[0].CurrencyID]
		gain := received[0].Debits.Neg().Sub(removal.Amount)
		if gain.IsPositive() {
			flows.RealisedGain = flows.RealisedGain.Add(gain)
		} else {
			flows.RealisedLoss = flows.RealisedLoss.Sub(gain)
		}
		flows.Invested = flows.Invested.Add(gain)
	}

	result := make([]rpt.CashflowFlows, 0, len(byCurrency))
	for _, flows := range byCurrency {
		if flows.GainUnknown || !flows.Invested.IsZero() || !flows.RealisedGain.IsZero() || !flows.RealisedLoss.IsZero() ||
			!flows.ConvertedIn.IsZero() || !flows.ConvertedOut.IsZero() || !flows.Borrowed.IsZero() || !flows.Repaid.IsZero() {
			result = append(result, *flows)
		}
	}
	slices.SortFunc(result, func(a, b rpt.CashflowFlows) int { return cmp.Compare(a.CurrencyID, b.CurrencyID) })
	return result
}
