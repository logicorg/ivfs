package portfolio

import (
	"time"

	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	pft "github.com/logicorg/ivfs/finance/common/types/portfoliotypes"
	"github.com/logicorg/ivfs/internal/pkg/temporaltesting"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/model/testhelpers"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func (s *UnitTestSuite) TestRegisterInvestmentTradeValidation() {
	tests := []struct {
		name string
		in   pft.RegisterInvestmentTradeInput
	}{
		{name: "missing account"},
		{
			name: "missing asset",
			in:   pft.RegisterInvestmentTradeInput{FinancialAccountID: 1},
		},
		{
			name: "missing idempotency key",
			in: pft.RegisterInvestmentTradeInput{
				FinancialAccountID: 1,
				AssetID:            1,
				UnitsDelta:         decimal.NewFromInt(1),
			},
		},
	}
	for _, tt := range tests {
		s.Run(tt.name, func() {
			_, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, tt.in)
			require.Error(s.T(), err)
		})
	}
}

func (s *UnitTestSuite) TestRegisterInvestmentTradeAndPosition() {
	// test RegisterInvestmentTrade activity

	input := pft.RegisterInvestmentTradeInput{
		FinancialAccountID:  s.financialAccount.ID,
		AssetID:             s.asset.ID,
		UnitsDelta:          decimal.NewFromInt(1),
		CostBasisAmount:     ptr.NewPtr(decimal.NewFromInt(100)),
		CostBasisCurrencyID: ptr.Int64(s.eur.ID),
		Entry: jt.PostJournalEntryInput{
			IdempotencyKey: "buy-aapl-1", OccurredAt: time.Now().UTC(),
			Postings: []jt.PostingInput{
				{LedgerAccountID: s.offset.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
				{LedgerAccountID: s.cash.ID, Amount: decimal.NewFromInt(100), Side: model.PostingCredit},
			},
		},
	}

	activityResult, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, input)
	require.NoError(s.T(), err)

	var result pft.RegisterInvestmentTradeResult
	require.NoError(s.T(), activityResult.Get(&result))
	require.NotZero(s.T(), result.JournalEntryID)
	require.NotZero(s.T(), result.PositionMovementID)

	// test PositionAt activtiy

	params := pft.PositionAtParams{
		FinancialAccountID: s.financialAccount.ID,
		AssetID:            s.asset.ID,
	}

	positionResult, err := s.Env.ExecuteActivity(s.pa.PositionAt, params)
	require.NoError(s.T(), err)

	var position pft.PositionAtResult
	require.NoError(s.T(), positionResult.Get(&position))
	require.True(s.T(), position.Units.Equal(decimal.NewFromInt(1)))

	// test RegisterInvestmentTrade idempotency

	retryResult, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, input)
	require.NoError(s.T(), err)

	var retry pft.RegisterInvestmentTradeResult
	require.NoError(s.T(), retryResult.Get(&retry))
	require.Equal(s.T(), result.JournalEntryID, retry.JournalEntryID)
	require.Equal(s.T(), result.PositionMovementID, retry.PositionMovementID)
	require.EqualValues(s.T(), 1, s.CountWhere[model.PositionMovement]("journal_entry_id = ?", result.JournalEntryID))
}

// The cost basis is in a currency of its own, so a trade can carry it in another
// currency than the one it was paid in, and the amount and the currency are
// given together or not at all.
func (s *UnitTestSuite) Test_RegisterInvestmentTrade_CostBasis() {
	usd := testhelpers.USDollar()
	temporaltesting.Insert(s.T(), s.DB, usd)

	tests := map[string]struct {
		amount   *decimal.Decimal
		currency *int64
		expErr   string
	}{
		"in another currency than the cash": {amount: ptr.NewPtr(decimal.NewFromInt(110)), currency: ptr.Int64(usd.ID)},
		"unknown":                           {},
		"an amount without a currency":      {amount: ptr.NewPtr(decimal.NewFromInt(110)), expErr: "given together"},
		"a currency without an amount":      {currency: ptr.Int64(usd.ID), expErr: "given together"},
		"in a currency that does not exist": {amount: ptr.NewPtr(decimal.NewFromInt(110)), currency: ptr.Int64(999999), expErr: "Currency"},
	}

	day := 0
	for name, tc := range tests {
		day++
		s.Run(name, func() {
			input := s.trade("cost-basis-"+name, s.asset, 1, day)
			input.CostBasisAmount, input.CostBasisCurrencyID = tc.amount, tc.currency

			activityResult, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, input)

			if tc.expErr != "" {
				require.ErrorContains(s.T(), err, tc.expErr)
				return
			}
			require.NoError(s.T(), err)

			var result pft.RegisterInvestmentTradeResult
			require.NoError(s.T(), activityResult.Get(&result))
			var stored model.PositionMovement
			require.NoError(s.T(), s.DB.NewSelect().Model(&stored).Where("id = ?", result.PositionMovementID).Scan(s.T().Context()))
			require.Equal(s.T(), model.PositionMovementTrade, stored.Kind)
			require.Equal(s.T(), tc.currency, stored.CostBasisCurrencyID)
			if tc.amount == nil {
				require.Nil(s.T(), stored.CostBasisAmount)
				return
			}
			require.True(s.T(), tc.amount.Equal(*stored.CostBasisAmount))
		})
	}
}

// transferIn books 2 units of asset at a cost of 100 EUR on "Investments"
// against equity, as a transfer in of a known cost does.
func (s *UnitTestSuite) transferIn(key string, asset *model.Asset, equity *model.LedgerAccount) pft.RegisterInvestmentTradeInput {
	input := s.trade(key, asset, 2, 1)
	input.Kind = model.PositionMovementTransferIn
	input.Entry.Postings = []jt.PostingInput{
		{LedgerAccountID: s.holding.ID, Amount: decimal.NewFromInt(100), Side: model.PostingDebit},
		{LedgerAccountID: equity.ID, Amount: decimal.NewFromInt(100), Side: model.PostingCredit},
	}
	input.CostBasisAmount, input.CostBasisCurrencyID = ptr.NewPtr(decimal.NewFromInt(100)), ptr.Int64(s.eur.ID)
	return input
}

// registered returns the input a case registers: a buy of 2 units of asset at
// a cost of 100 EUR, or the transfer in of them.
func (s *UnitTestSuite) registered(kind model.PositionMovementKind, key string, asset *model.Asset, equity *model.LedgerAccount) pft.RegisterInvestmentTradeInput {
	if kind == model.PositionMovementTransferIn {
		return s.transferIn(key, asset, equity)
	}
	input := s.trade(key, asset, 2, 1)
	input.Kind = kind
	input.CostBasisAmount, input.CostBasisCurrencyID = ptr.NewPtr(decimal.NewFromInt(100)), ptr.Int64(s.eur.ID)
	return input
}

// deleteRegistered deletes the asset and what was registered of it under key.
func (s *UnitTestSuite) deleteRegistered(key string, asset *model.Asset) {
	temporaltesting.DeleteWhere(s.T(), s.DB, (*model.PositionMovement)(nil), "asset_id = ?", asset.ID)
	var entryIDs []int64
	require.NoError(s.T(), s.DB.NewSelect().Model((*model.JournalEntry)(nil)).Column("id").Where("idempotency_key = ?", key).Scan(s.T().Context(), &entryIDs))
	for _, id := range entryIDs {
		temporaltesting.DeleteJournalEntry(s.T(), s.DB, id)
	}
	temporaltesting.DeleteIgnoreNotFound(s.T(), s.DB, (*model.Asset)(nil), asset.ID)
}

// The movement takes the kind of the input, a trade when none is given, and
// the cost basis it states.
func (s *UnitTestSuite) Test_RegisterInvestmentTrade_Kind() {
	equity := &model.LedgerAccount{CurrencyID: s.eur.ID, Name: "opening balances", Kind: model.LedgerAccountEquity}
	temporaltesting.Insert(s.T(), s.DB, equity)

	tests := map[string]struct {
		kind model.PositionMovementKind
		want model.PositionMovementKind
	}{
		"a trade by default": {want: model.PositionMovementTrade},
		"a trade by name":    {kind: model.PositionMovementTrade, want: model.PositionMovementTrade},
		"a transfer in":      {kind: model.PositionMovementTransferIn, want: model.PositionMovementTransferIn},
	}

	for name, tc := range tests {
		key := "kind-" + name
		asset := &model.Asset{Name: key, Kind: model.AssetKindStock}
		temporaltesting.Insert(s.T(), s.DB, asset)

		s.Run(name, func() {
			activityResult, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, s.registered(tc.kind, key, asset, equity))

			require.NoError(s.T(), err)
			var result pft.RegisterInvestmentTradeResult
			require.NoError(s.T(), activityResult.Get(&result))
			var stored model.PositionMovement
			require.NoError(s.T(), s.DB.NewSelect().Model(&stored).Where("id = ?", result.PositionMovementID).Scan(s.T().Context()))
			require.Equal(s.T(), tc.want, stored.Kind)
			require.Equal(s.T(), ptr.Int64(s.eur.ID), stored.CostBasisCurrencyID)
			require.True(s.T(), decimal.NewFromInt(100).Equal(*stored.CostBasisAmount))
		})

		s.deleteRegistered(key, asset)
	}
}

// A retry returns what the key registered, as it is: the kind of the retry
// does not change it.
func (s *UnitTestSuite) Test_RegisterInvestmentTrade_Kind_Idempotency() {
	equity := &model.LedgerAccount{CurrencyID: s.eur.ID, Name: "opening balances", Kind: model.LedgerAccountEquity}
	temporaltesting.Insert(s.T(), s.DB, equity)

	tests := map[string]struct {
		first model.PositionMovementKind
		retry model.PositionMovementKind
		want  model.PositionMovementKind
	}{
		"a transfer in retried":            {first: model.PositionMovementTransferIn, retry: model.PositionMovementTransferIn, want: model.PositionMovementTransferIn},
		"a trade retried as a transfer in": {first: model.PositionMovementTrade, retry: model.PositionMovementTransferIn, want: model.PositionMovementTrade},
	}

	for name, tc := range tests {
		key := "kind-retry-" + name
		asset := &model.Asset{Name: key, Kind: model.AssetKindStock}
		temporaltesting.Insert(s.T(), s.DB, asset)

		s.Run(name, func() {
			first, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, s.registered(tc.first, key, asset, equity))
			require.NoError(s.T(), err)
			var result pft.RegisterInvestmentTradeResult
			require.NoError(s.T(), first.Get(&result))

			retried, err := s.Env.ExecuteActivity(s.pa.RegisterInvestmentTrade, s.registered(tc.retry, key, asset, equity))

			require.NoError(s.T(), err)
			var retry pft.RegisterInvestmentTradeResult
			require.NoError(s.T(), retried.Get(&retry))
			require.Equal(s.T(), result.JournalEntryID, retry.JournalEntryID)
			require.Equal(s.T(), result.PositionMovementID, retry.PositionMovementID)
			var stored []model.PositionMovement
			require.NoError(s.T(), s.DB.NewSelect().Model(&stored).Where("journal_entry_id = ?", result.JournalEntryID).Scan(s.T().Context()))
			require.Len(s.T(), stored, 1)
			require.Equal(s.T(), tc.want, stored[0].Kind)
		})

		s.deleteRegistered(key, asset)
	}
}
