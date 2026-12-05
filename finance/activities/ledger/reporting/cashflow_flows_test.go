package reporting

import (
	"time"

	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	rpt "github.com/logicorg/ivfs/finance/common/types/reportingtypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// leg posts amount to account: a debit when positive, a credit when negative.
type leg struct {
	account *model.LedgerAccount
	amount  string
}

// units is a movement of the asset in the brokerage. Without a basis currency
// it has no basis.
type units struct {
	kind     model.PositionMovementKind
	delta    int64
	basis    string
	currency *model.Currency
}

// booking is an entry with its legs and at most one movement, or, without
// legs, a movement of its own.
type booking struct {
	at   time.Time
	legs []leg
	move *units
}

// flows is a CashflowFlows wanted, its zero amounts left empty.
type flows struct {
	invested, gain, loss, in, out, borrowed, repaid string
	unknown                                         bool
}

// Test_CashflowFlows checks the flows of January 2026 over the bookings of
// each case, by currency code.
func (s *UnitTestSuite) Test_CashflowFlows() {
	fixture := s.buildReportingFixture(s.T())
	euro := fixture.Currency
	dollar := &model.Currency{Code: "USD", Name: "US dollar", Symbol: "$", Precision: 2}
	temporaltesting.Insert(s.T(), s.DB, dollar)
	asset := &model.Asset{Name: "AAPL", Kind: model.AssetKindStock}
	temporaltesting.Insert(s.T(), s.DB, asset)

	bank, broker := &fixture.BankFinancialAccount.ID, &fixture.BrokerFinancialAccount.ID
	account := func(currency *model.Currency, financialAccountID *int64, name string, kind model.LedgerAccountKind) *model.LedgerAccount {
		a := &model.LedgerAccount{CurrencyID: currency.ID, FinancialAccountID: financialAccountID, Name: name, Kind: kind}
		temporaltesting.Insert(s.T(), s.DB, a)
		return a
	}
	cash := fixture.Cash
	dollarCash := account(dollar, bank, "Cash", model.LedgerAccountAsset)
	brokerCash := account(euro, broker, model.BrokerageCashBalance, model.LedgerAccountAsset)
	investments := account(euro, broker, model.BrokerageInvestmentsBalance, model.LedgerAccountAsset)
	income := account(euro, nil, lt.IncomeAccountName, model.LedgerAccountIncome)
	expenses := account(euro, nil, lt.ExpensesAccountName, model.LedgerAccountExpense)
	dollarExpenses := account(dollar, nil, lt.ExpensesAccountName, model.LedgerAccountExpense)
	fxEuro := account(euro, nil, lt.FXClearingAccountName, model.LedgerAccountAsset)
	fxDollar := account(dollar, nil, lt.FXClearingAccountName, model.LedgerAccountAsset)
	opening := account(euro, nil, lt.OpeningBalancesAccountName, model.LedgerAccountEquity)
	amex := account(euro, bank, "Amex card balance", model.LedgerAccountLiability)
	visa := account(euro, bank, "Visa card balance", model.LedgerAccountLiability)
	principal := account(euro, bank, "Principal", model.LedgerAccountLiability)

	december := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	january := december.AddDate(0, 1, 0)
	february := january.AddDate(0, 1, 0)

	// vest is 100 units vested at 10 with 40 withheld for 400 of tax.
	vest := booking{at: january,
		legs: []leg{{investments, "1000"}, {income, "-1000"}, {expenses, "400"}, {investments, "-400"}},
		move: &units{kind: model.PositionMovementVest, delta: 60, basis: "600", currency: euro},
	}
	// sell sells units for proceeds, net of fees.
	sell := func(at time.Time, delta int64, proceeds string) booking {
		return booking{at: at,
			legs: []leg{{brokerCash, proceeds}, {investments, "-" + proceeds}},
			move: &units{kind: model.PositionMovementTrade, delta: delta},
		}
	}

	tests := map[string]struct {
		bookings []booking
		want     map[string]flows
	}{
		"no entries": {
			bookings: []booking{},
			want:     map[string]flows{},
		},
		"income and expenses paid from cash are only CategoryTotals'": {
			bookings: []booking{
				{at: january, legs: []leg{{cash, "2000"}, {income, "-2000"}}},
				{at: january.AddDate(0, 0, 3), legs: []leg{{expenses, "120"}, {cash, "-120"}}},
				{at: january.AddDate(0, 0, 9), legs: []leg{{expenses, "15"}, {cash, "-15"}}},
			},
			want: map[string]flows{},
		},
		"income and expenses in two currencies are only CategoryTotals'": {
			bookings: []booking{
				{at: january, legs: []leg{{cash, "2000"}, {income, "-2000"}}},
				{at: january.AddDate(0, 0, 3), legs: []leg{{dollarExpenses, "300"}, {dollarCash, "-300"}}},
			},
			want: map[string]flows{},
		},
		"a refund is only CategoryTotals'": {
			bookings: []booking{
				{at: january, legs: []leg{{expenses, "80"}, {cash, "-80"}}},
				{at: january.AddDate(0, 0, 5), legs: []leg{{cash, "100"}, {expenses, "-100"}}},
			},
			want: map[string]flows{},
		},
		"only the card part of a month of income and expenses is a flow": {
			bookings: []booking{
				{at: january, legs: []leg{{cash, "2000"}, {income, "-2000"}}},
				{at: january.AddDate(0, 0, 3), legs: []leg{{expenses, "120"}, {cash, "-120"}}},
				{at: january.AddDate(0, 0, 9), legs: []leg{{expenses, "15"}, {amex, "-15"}}},
			},
			want: map[string]flows{"EUR": {borrowed: "15"}},
		},
		"a vest not sold is invested": {
			bookings: []booking{vest},
			want:     map[string]flows{"EUR": {invested: "600"}},
		},
		"a vest sold at its value moves nothing": {
			bookings: []booking{vest, sell(january.AddDate(0, 0, 1), -60, "600")},
			want:     map[string]flows{},
		},
		"a vest sold above its value gains": {
			bookings: []booking{vest, sell(january.AddDate(0, 0, 1), -60, "900")},
			want:     map[string]flows{"EUR": {gain: "300"}},
		},
		"a vest sold below its value loses": {
			bookings: []booking{vest, sell(january.AddDate(0, 0, 1), -60, "480")},
			want:     map[string]flows{"EUR": {loss: "120"}},
		},
		"a sale removes the average cost of the whole holding": {
			bookings: []booking{
				{at: december, legs: []leg{{investments, "300"}, {brokerCash, "-300"}}, move: &units{kind: model.PositionMovementTrade, delta: 60, basis: "300", currency: euro}},
				vest,
				sell(january.AddDate(0, 0, 1), -60, "600"),
			},
			want: map[string]flows{"EUR": {invested: "150", gain: "150"}},
		},
		"a sale in the period of a vest before it": {
			bookings: []booking{
				{at: december, legs: vest.legs, move: vest.move},
				sell(january, -60, "900"),
			},
			want: map[string]flows{"EUR": {invested: "-600", gain: "300"}},
		},
		"a sale of units with an unknown cost counts at cost": {
			bookings: []booking{
				{at: december, move: &units{kind: model.PositionMovementTransferIn, delta: 10}},
				sell(january, -10, "100"),
			},
			want: map[string]flows{"EUR": {invested: "-100", unknown: true}},
		},
		"a sale with a cost in another currency is unknown": {
			bookings: []booking{
				{at: december, legs: []leg{{investments, "100"}, {brokerCash, "-100"}}, move: &units{kind: model.PositionMovementTrade, delta: 10, basis: "110", currency: dollar}},
				sell(january, -10, "150"),
			},
			want: map[string]flows{"EUR": {invested: "-150", unknown: true}},
		},
		"opening balances, transfers between own accounts and other periods are left out": {
			bookings: []booking{
				{at: january, legs: []leg{{investments, "500"}, {opening, "-500"}}, move: &units{kind: model.PositionMovementTransferIn, delta: 5, basis: "500", currency: euro}},
				{at: january, legs: []leg{{brokerCash, "100"}, {cash, "-100"}}},
				{at: december, legs: []leg{{amex, "-50"}, {expenses, "50"}}},
				{at: february, legs: []leg{{amex, "-50"}, {expenses, "50"}}},
			},
			want: map[string]flows{},
		},
		"a conversion takes out of one currency and brings into the other": {
			bookings: []booking{{at: january, legs: []leg{
				{fxEuro, "300"}, {cash, "-300"}, {dollarCash, "324.15"}, {fxDollar, "-324.15"}, {expenses, "2"}, {cash, "-2"},
			}}},
			want: map[string]flows{"EUR": {out: "300"}, "USD": {in: "324.15"}},
		},
		"card purchases are borrowed, and payments and cashback repay": {
			bookings: []booking{
				{at: january, legs: []leg{{expenses, "45"}, {amex, "-45"}}},
				{at: january, legs: []leg{{amex, "30"}, {cash, "-30"}}},
				{at: january, legs: []leg{{amex, "5"}, {income, "-5"}}},
			},
			want: map[string]flows{"EUR": {borrowed: "45", repaid: "35"}},
		},
		"moving a debt between lenders is neither": {
			bookings: []booking{{at: january, legs: []leg{{amex, "2000"}, {visa, "-2000"}}}},
			want:     map[string]flows{},
		},
		"a mortgage is borrowed and its instalments repay only the principal": {
			bookings: []booking{
				{at: january, legs: []leg{{cash, "240000"}, {principal, "-240000"}}},
				{at: january.AddDate(0, 0, 1), legs: []leg{{principal, "400"}, {expenses, "800"}, {cash, "-1200"}}},
			},
			want: map[string]flows{"EUR": {borrowed: "240000", repaid: "400"}},
		},
	}

	for name, tc := range tests {
		var entryIDs, movementIDs []int64
		for _, b := range tc.bookings {
			var movements []*model.PositionMovement
			if b.move != nil {
				m := &model.PositionMovement{Kind: b.move.kind, FinancialAccountID: *broker, AssetID: asset.ID, UnitsDelta: decimal.NewFromInt(b.move.delta), OccurredAt: b.at}
				if b.move.currency != nil {
					m.CostBasisAmount, m.CostBasisCurrencyID = new(decimal.RequireFromString(b.move.basis)), &b.move.currency.ID
				}
				movements = append(movements, m)
			}
			if len(b.legs) == 0 {
				temporaltesting.InsertPositionMovement(s.T(), s.DB, movements[0])
				movementIDs = append(movementIDs, movements[0].ID)
				continue
			}
			postings := make([]model.Posting, len(b.legs))
			for n, l := range b.legs {
				amount, side := decimal.RequireFromString(l.amount), model.PostingDebit
				if amount.IsNegative() {
					amount, side = amount.Neg(), model.PostingCredit
				}
				postings[n] = model.Posting{LedgerAccountID: l.account.ID, Amount: amount, Side: side}
			}
			entry := &model.JournalEntry{OccurredAt: b.at}
			temporaltesting.InsertPostedJournalEntryWithMovements(s.T(), s.DB, entry, postings, movements)
			entryIDs = append(entryIDs, entry.ID)
		}

		s.Run(name, func() {
			activityResult, err := s.Env.ExecuteActivity(s.ra.CashflowFlows, rpt.CashflowFlowsParams{From: january, To: february})
			require.NoError(s.T(), err)

			var result rpt.CashflowFlowsResult
			require.NoError(s.T(), activityResult.Get(&result))
			got := make(map[string]flows, len(result.Flows))
			for _, f := range result.Flows {
				got[f.CurrencyCode] = flows{
					invested: amountOf(f.Invested), gain: amountOf(f.RealisedGain), loss: amountOf(f.RealisedLoss),
					in: amountOf(f.ConvertedIn), out: amountOf(f.ConvertedOut),
					borrowed: amountOf(f.Borrowed), repaid: amountOf(f.Repaid), unknown: f.GainUnknown,
				}
			}
			require.Equal(s.T(), tc.want, got)
		})

		for _, id := range entryIDs {
			temporaltesting.DeleteWhere(s.T(), s.DB, (*model.PositionMovement)(nil), "journal_entry_id = ?", id)
			temporaltesting.DeleteJournalEntry(s.T(), s.DB, id)
		}
		for _, id := range movementIDs {
			temporaltesting.Delete(s.T(), s.DB, (*model.PositionMovement)(nil), id)
		}
	}
}

// amountOf is the amount as flows holds it, empty when zero.
func amountOf(amount decimal.Decimal) string {
	if amount.IsZero() {
		return ""
	}
	return amount.String()
}

func (s *UnitTestSuite) Test_CashflowFlows_Errors() {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		params    rpt.CashflowFlowsParams
		wantError string
	}{
		"no period":     {params: rpt.CashflowFlowsParams{}, wantError: "missing required parameter"},
		"an empty one":  {params: rpt.CashflowFlowsParams{From: january, To: january}, wantError: "invalid parameter"},
		"one backwards": {params: rpt.CashflowFlowsParams{From: january, To: january.AddDate(0, 0, -1)}, wantError: "invalid parameter"},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			_, err := s.Env.ExecuteActivity(s.ra.CashflowFlows, tc.params)
			require.ErrorContains(s.T(), err, tc.wantError)
		})
	}
}
