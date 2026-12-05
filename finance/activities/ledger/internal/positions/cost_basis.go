package positions

import (
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/uptrace/bun"
)

// basisPlaces is the scale of the basis column, to which an average-cost
// removal is rounded, so a replayed basis has no more digits than a stored one.
const basisPlaces = 18

// CostBasis is the cost basis of one asset held in one financial account,
// replayed from its movements (ADR 0009).
type CostBasis struct {
	// Units is the units held after the movements replayed.
	Units decimal.Decimal
	// Amounts is the basis in each currency it is in, by currency id, without
	// the zero ones. While Unknown, it is only the part the movements stated,
	// not what the units cost.
	Amounts map[int64]decimal.Decimal
	Unknown bool
}

// Average returns the cost of one unit and its currency. There is none while
// the units are zero or negative, the basis is unknown, or it is in more than
// one currency, since amounts in different currencies cannot be added.
func (b *CostBasis) Average() (currencyID int64, amount decimal.Decimal, ok bool) {
	if b.Unknown || !b.Units.IsPositive() || len(b.Amounts) != 1 {
		return 0, decimal.Zero, false
	}
	for currencyID, amount := range b.Amounts {
		return currencyID, amount.DivRound(b.Units, basisPlaces), true
	}
	return 0, decimal.Zero, false
}

// Removal is the basis a movement that decreased the units, other than a split,
// took out of its position: what the units that went had cost.
type Removal struct {
	// CurrencyID is the currency of Amount, or 0 when Amount is a zero that
	// had none, such as the basis of units that cost nothing.
	CurrencyID int64
	Amount     decimal.Decimal
	// Unknown is set when what the units cost cannot be told, so neither can a
	// gain on them.
	Unknown bool
}

// apply replays a movement on the basis and returns what it removed, which
// means something only for a decrease other than a split.
func (b *CostBasis) apply(m model.PositionMovement) Removal {
	held := b.Units
	b.Units = held.Add(m.UnitsDelta)

	switch {
	case m.CostBasisAmount != nil:
		b.add(*m.CostBasisCurrencyID, *m.CostBasisAmount)
		return Removal{CurrencyID: *m.CostBasisCurrencyID, Amount: m.CostBasisAmount.Neg()}
	case m.Kind == model.PositionMovementSplit:
		// A split changes how many units the same cost is spread over.
		return Removal{}
	case m.UnitsDelta.IsPositive():
		b.Unknown = true
		return Removal{}
	case b.Units.IsZero():
		removal := b.removeAll()
		// Selling everything removes the basis, whatever it was, so the holding
		// starts again from a known zero.
		b.Amounts = map[int64]decimal.Decimal{}
		b.Unknown = false
		return removal
	case b.Unknown || !held.IsPositive() || b.Units.IsNegative() || len(b.Amounts) > 1:
		// Selling more than is held removes a cost the extra units never had,
		// so neither that nor the basis left is known.
		b.Unknown = true
		return Removal{Unknown: true}
	default:
		// The units left keep their share of the basis, which removes the
		// average cost of the ones that went. There is at most one currency
		// here, so the loop runs at most once.
		var removal Removal
		for currencyID, amount := range b.Amounts {
			kept := amount.Mul(b.Units).DivRound(held, basisPlaces)
			b.Amounts[currencyID] = kept
			removal = Removal{CurrencyID: currencyID, Amount: amount.Sub(kept)}
		}
		return removal
	}
}

// removeAll is the removal of the whole basis, which is only known while it
// is in at most one currency.
func (b *CostBasis) removeAll() Removal {
	if b.Unknown || len(b.Amounts) > 1 {
		return Removal{Unknown: true}
	}
	for currencyID, amount := range b.Amounts {
		return Removal{CurrencyID: currencyID, Amount: amount}
	}
	return Removal{}
}

func (b *CostBasis) add(currencyID int64, amount decimal.Decimal) {
	total := b.Amounts[currencyID].Add(amount)
	if total.IsZero() {
		delete(b.Amounts, currencyID)
		return
	}
	b.Amounts[currencyID] = total
}

// CostBasisMovementsQuery selects the effective movements UnitsQuery counts,
// in the order their basis is replayed: by position, then when they occurred,
// then when they were recorded, then by id.
func CostBasisMovementsQuery(db bun.IDB, filter Filter) *bun.SelectQuery {
	query := EffectiveMovementsQuery(db).OrderExpr("pm.financial_account_id, pm.asset_id, pm.occurred_at, pm.created_at, pm.id")
	if filter.FinancialAccountID > 0 {
		query = query.Where("pm.financial_account_id = ?", filter.FinancialAccountID)
	}
	if filter.AssetID > 0 {
		query = query.Where("pm.asset_id = ?", filter.AssetID)
	}
	if !filter.At.IsZero() {
		query = query.Where("pm.occurred_at <= ?", filter.At)
	}
	return query
}

// ReplayCostBasis replays the movements CostBasisMovementsQuery selects, in
// its order, and returns the basis of each position.
//
// A movement without a basis removes the average cost when it decreases the
// units, and makes the basis unknown when it increases them, except a split.
func ReplayCostBasis(movements []model.PositionMovement) map[Pair]*CostBasis {
	bases, _ := ReplayRemovals(movements)
	return bases
}

// ReplayRemovals replays like ReplayCostBasis and also returns, by movement
// id, the basis each movement that decreased the units took out, which is what
// a gain on a sale is measured against.
func ReplayRemovals(movements []model.PositionMovement) (map[Pair]*CostBasis, map[int64]Removal) {
	bases := make(map[Pair]*CostBasis)
	removals := make(map[int64]Removal)
	for _, m := range movements {
		pair := Pair{FinancialAccountID: m.FinancialAccountID, AssetID: m.AssetID}
		basis, ok := bases[pair]
		if !ok {
			basis = &CostBasis{Amounts: map[int64]decimal.Decimal{}}
			bases[pair] = basis
		}
		removal := basis.apply(m)
		if m.UnitsDelta.IsNegative() && m.Kind != model.PositionMovementSplit {
			removals[m.ID] = removal
		}
	}
	return bases, removals
}
