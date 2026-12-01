package investments

import (
	"errors"
	"time"

	it "github.com/logicorg/ivfs/finance/common/types/investmenttypes"
	jt "github.com/logicorg/ivfs/finance/common/types/journaltypes"
	lt "github.com/logicorg/ivfs/finance/common/types/ledgertypes"
	pft "github.com/logicorg/ivfs/finance/common/types/portfoliotypes"
	ledgeraccountswf "github.com/logicorg/ivfs/finance/workflows/ledger/accounts"
	portfoliowf "github.com/logicorg/ivfs/finance/workflows/ledger/portfolio"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"
)

// TestRecordInvestment checks that each kind finds the balances of its
// currency, whatever the case it is typed in, is registered as its builder
// makes it with the key prefixed by its kind, and passes the warnings on.
func (s *WorkflowUnitTestSuite) TestRecordInvestment() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		input    it.RecordInvestmentInput
		want     pft.RegisterInvestmentTradeInput
		warnings []lt.NegativeHolding
	}{
		"a buy with a tag, in a currency code typed in lower case": {
			input: it.RecordInvestmentInput{Kind: it.KindBuy, Buy: &it.BuyAssetInput{
				IdempotencyKey: "5d0c", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
				Amount: decimal.RequireFromString("1050.00"), Fee: decimal.RequireFromString("3.00"), CurrencyCode: " eur",
				OccurredAt: occurredAt, Description: "monthly plan", TagIDs: []int64{5},
			}},
			want: pft.RegisterInvestmentTradeInput{
				Entry: jt.PostJournalEntryInput{
					IdempotencyKey: "buy:5d0c",
					OccurredAt:     occurredAt,
					Description:    ptr.NewPtr("monthly plan"),
					TagIDs:         []int64{5},
					Postings: []jt.PostingInput{
						{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(1053), Side: model.PostingDebit},
						{LedgerAccountID: cash.ID, Amount: decimal.NewFromInt(1053), Side: model.PostingCredit},
					},
				},
				FinancialAccountID:  ibkr,
				AssetID:             7,
				UnitsDelta:          decimal.NewFromInt(10),
				CostBasisAmount:     ptr.NewPtr(decimal.NewFromInt(1053)),
				CostBasisCurrencyID: ptr.NewPtr(euro.ID),
			},
		},
		"a sale with tags, of more units than are held": {
			input: it.RecordInvestmentInput{Kind: it.KindSell, Sell: &it.SellAssetInput{
				IdempotencyKey: "8e41", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(100),
				Amount: decimal.NewFromInt(12000), CurrencyCode: "EUR", OccurredAt: occurredAt, TagIDs: []int64{5, 6},
			}},
			want: pft.RegisterInvestmentTradeInput{
				Entry: jt.PostJournalEntryInput{
					IdempotencyKey: "sell:8e41",
					OccurredAt:     occurredAt,
					TagIDs:         []int64{5, 6},
					Postings: []jt.PostingInput{
						{LedgerAccountID: cash.ID, Amount: decimal.NewFromInt(12000), Side: model.PostingDebit},
						{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(12000), Side: model.PostingCredit},
					},
				},
				FinancialAccountID: ibkr,
				AssetID:            7,
				UnitsDelta:         decimal.NewFromInt(-100),
			},
			warnings: []lt.NegativeHolding{{FinancialAccountID: ibkr, AssetID: 7, At: occurredAt, Units: decimal.NewFromInt(-90)}},
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			mockBrokerage(env)
			env.OnWorkflow(portfoliowf.RegisterInvestmentTrade, mock.Anything, tradeInput(tc.want)).
				Return(&pft.RegisterInvestmentTradeResult{JournalEntryID: 41, PositionMovementID: 42, Warnings: tc.warnings}, nil).Once()

			env.ExecuteWorkflow(RecordInvestment, tc.input)

			require.NoError(s.T(), env.GetWorkflowError())
			var got *it.TradeResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), int64(41), got.JournalEntryID)
			require.Equal(s.T(), int64(42), got.PositionMovementID)
			require.Len(s.T(), got.Warnings, len(tc.warnings))
			for i, warning := range tc.warnings {
				require.Equal(s.T(), warning.AssetID, got.Warnings[i].AssetID)
				require.True(s.T(), warning.Units.Equal(got.Warnings[i].Units))
			}
			env.AssertExpectations(s.T())
		})
	}
}

// TestRecordInvestment_Vest checks that a vest retrieves its categories, the
// tax one only when units are withheld, and is registered as its builder makes
// it with the key prefixed by its kind.
func (s *WorkflowUnitTestSuite) TestRecordInvestment_Vest() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		input    it.VestInput
		postings []jt.PostingInput
		units    decimal.Decimal
	}{
		"with a tag and units withheld for tax": {
			input: it.VestInput{
				IdempotencyKey: "a71f", FinancialAccountID: ibkr, AssetID: 7,
				UnitsVested: decimal.NewFromInt(100), UnitsWithheld: decimal.NewFromInt(40), FairMarketValue: decimal.RequireFromString("10.00"),
				CurrencyCode: "eur", IncomeCategoryID: compensation.ID, TaxCategoryID: taxWithheld.ID,
				OccurredAt: occurredAt, TagIDs: []int64{5},
			},
			postings: []jt.PostingInput{
				{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(600), Side: model.PostingDebit},
				{LedgerAccountID: expenses.ID, Amount: decimal.NewFromInt(400), Side: model.PostingDebit, CategoryID: ptr.NewPtr(taxWithheld.ID)},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingCredit, CategoryID: ptr.NewPtr(compensation.ID)},
			},
			units: decimal.NewFromInt(60),
		},
		"with a closed income category": {
			input: it.VestInput{
				IdempotencyKey: "a71f", FinancialAccountID: ibkr, AssetID: 7,
				UnitsVested: decimal.NewFromInt(100), FairMarketValue: decimal.RequireFromString("10.00"),
				CurrencyCode: "EUR", IncomeCategoryID: oldPlan.ID,
				OccurredAt: occurredAt,
			},
			postings: []jt.PostingInput{
				{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingCredit, CategoryID: ptr.NewPtr(oldPlan.ID)},
			},
			units: decimal.NewFromInt(100),
		},
		// The unknown tax category would fail the vest if it were retrieved.
		"without withholding, leaving the tax category unused": {
			input: it.VestInput{
				IdempotencyKey: "a71f", FinancialAccountID: ibkr, AssetID: 7,
				UnitsVested: decimal.NewFromInt(100), FairMarketValue: decimal.RequireFromString("10.00"),
				CurrencyCode: "EUR", IncomeCategoryID: compensation.ID, TaxCategoryID: unknownCategory,
				OccurredAt: occurredAt,
			},
			postings: []jt.PostingInput{
				{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingDebit},
				{LedgerAccountID: income.ID, Amount: decimal.NewFromInt(1000), Side: model.PostingCredit, CategoryID: ptr.NewPtr(compensation.ID)},
			},
			units: decimal.NewFromInt(100),
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			want := normalizeVest(pft.RegisterVestInput{
				Entry:               jt.PostJournalEntryInput{IdempotencyKey: "vest:a71f", OccurredAt: occurredAt, Postings: tc.postings, TagIDs: tc.input.TagIDs},
				FinancialAccountID:  ibkr,
				AssetID:             7,
				Units:               tc.units,
				CostBasisAmount:     tc.postings[0].Amount,
				CostBasisCurrencyID: euro.ID,
			})
			env := s.NewTestWorkflowEnvironment()
			mockBrokerage(env)
			mockCategories(env)
			env.OnWorkflow(portfoliowf.RegisterVest, mock.Anything, mock.MatchedBy(func(got pft.RegisterVestInput) bool {
				return assert.ObjectsAreEqual(want, normalizeVest(got))
			})).Return(&pft.RegisterVestResult{JournalEntryID: 61, PositionMovementID: 62}, nil).Once()

			env.ExecuteWorkflow(RecordInvestment, it.RecordInvestmentInput{Kind: it.KindVest, Vest: &tc.input})

			require.NoError(s.T(), env.GetWorkflowError())
			var got *it.TradeResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), &it.TradeResult{JournalEntryID: 61, PositionMovementID: 62}, got)
			env.AssertExpectations(s.T())
		})
	}
}

// TestRecordInvestment_TransferIn checks that a transfer in of a known cost is
// registered with the entry that books it against its source's equity account,
// and one of an unknown cost as a movement alone, with no entry and no
// balances in a currency or equity accounts looked up, even when the form sends
// the ones it remembers, both under a key prefixed by the kind.
func (s *WorkflowUnitTestSuite) TestRecordInvestment_TransferIn() {
	occurredAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	transferIn := func(source it.TransferInSource) *it.TransferInInput {
		return &it.TransferInInput{
			IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
			Amount: decimal.RequireFromString("900.00"), CurrencyCode: "eur", Source: source,
			OccurredAt: occurredAt, TagIDs: []int64{5},
		}
	}
	booked := func(equity int64) *pft.RegisterInvestmentTradeInput {
		return &pft.RegisterInvestmentTradeInput{
			Kind: model.PositionMovementTransferIn,
			Entry: jt.PostJournalEntryInput{
				IdempotencyKey: "transferIn:c3f9",
				OccurredAt:     occurredAt,
				TagIDs:         []int64{5},
				Postings: []jt.PostingInput{
					{LedgerAccountID: investments.ID, Amount: decimal.NewFromInt(900), Side: model.PostingDebit},
					{LedgerAccountID: equity, Amount: decimal.NewFromInt(900), Side: model.PostingCredit},
				},
			},
			FinancialAccountID:  ibkr,
			AssetID:             7,
			UnitsDelta:          decimal.NewFromInt(10),
			CostBasisAmount:     ptr.NewPtr(decimal.NewFromInt(900)),
			CostBasisCurrencyID: ptr.NewPtr(euro.ID),
		}
	}

	tests := map[string]struct {
		input *it.TransferInInput
		// trade is what a transfer in of a known cost registers, and movement
		// what one of an unknown cost does.
		trade     *pft.RegisterInvestmentTradeInput
		movement  *pft.RegisterPositionMovementInput
		wantEntry int64
		warnings  []lt.NegativeHolding
	}{
		"held before tracking started":       {input: transferIn(it.TransferInOpening), trade: booked(openingBalances.ID), wantEntry: 41},
		"moved in from an untracked account": {input: transferIn(it.TransferInContribution), trade: booked(contributions.ID), wantEntry: 41},
		"of an unknown cost": {
			input: &it.TransferInInput{
				IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
				OccurredAt: occurredAt, Description: "from the old broker",
			},
			movement: &pft.RegisterPositionMovementInput{
				IdempotencyKey: "transferIn:c3f9", Kind: model.PositionMovementTransferIn, AssetID: 7, OccurredAt: occurredAt,
				Description: ptr.NewPtr("from the old broker"),
				Legs:        []pft.PositionMovementLeg{{FinancialAccountID: ibkr, UnitsDelta: decimal.NewFromInt(10)}},
			},
		},
		"of an unknown cost, with a remembered currency and source, onto a short holding": {
			input: &it.TransferInInput{
				IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
				CurrencyCode: "EUR", Source: it.TransferInOpening, OccurredAt: occurredAt,
			},
			movement: &pft.RegisterPositionMovementInput{
				IdempotencyKey: "transferIn:c3f9", Kind: model.PositionMovementTransferIn, AssetID: 7, OccurredAt: occurredAt,
				Legs: []pft.PositionMovementLeg{{FinancialAccountID: ibkr, UnitsDelta: decimal.NewFromInt(10)}},
			},
			warnings: []lt.NegativeHolding{{FinancialAccountID: ibkr, AssetID: 7, At: occurredAt, Units: decimal.NewFromInt(-5)}},
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			if tc.trade != nil {
				mockBrokerage(env)
				mockEquityAccounts(env)
				env.OnWorkflow(portfoliowf.RegisterInvestmentTrade, mock.Anything, tradeInput(*tc.trade)).
					Return(&pft.RegisterInvestmentTradeResult{JournalEntryID: 41, PositionMovementID: 42}, nil).Once()
			}
			if tc.movement != nil {
				mockInvestments(env)
				env.OnWorkflow(portfoliowf.RegisterPositionMovement, mock.Anything, *tc.movement).
					Return(&pft.RegisterPositionMovementResult{PositionMovementIDs: []int64{42}, Warnings: tc.warnings}, nil).Once()
			}

			env.ExecuteWorkflow(RecordInvestment, it.RecordInvestmentInput{Kind: it.KindTransferIn, TransferIn: tc.input})

			require.NoError(s.T(), env.GetWorkflowError())
			var got *it.TradeResult
			require.NoError(s.T(), env.GetWorkflowResult(&got))
			require.Equal(s.T(), tc.wantEntry, got.JournalEntryID)
			require.Equal(s.T(), int64(42), got.PositionMovementID)
			require.Len(s.T(), got.Warnings, len(tc.warnings))
			for i, warning := range tc.warnings {
				require.True(s.T(), warning.Units.Equal(got.Warnings[i].Units))
			}
			env.AssertExpectations(s.T())
		})
	}
}

// TestRecordInvestment_Errors checks that an invalid request, an unknown
// currency, an account without the two balances in it, or a vest's category
// that is unknown or of the wrong kind fail before anything is written, since neither
// register workflow is mocked where a case does not reach it, and that a
// failing write's error is returned.
func (s *WorkflowUnitTestSuite) TestRecordInvestment_Errors() {
	occurredAt := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)
	buy := func(currencyCode string) it.RecordInvestmentInput {
		return it.RecordInvestmentInput{Kind: it.KindBuy, Buy: &it.BuyAssetInput{
			IdempotencyKey: "5d0c", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
			Amount: decimal.NewFromInt(1050), CurrencyCode: currencyCode, OccurredAt: occurredAt,
		}}
	}
	sell := func(currencyCode string) it.RecordInvestmentInput {
		return it.RecordInvestmentInput{Kind: it.KindSell, Sell: &it.SellAssetInput{
			IdempotencyKey: "8e41", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(4),
			Amount: decimal.NewFromInt(480), CurrencyCode: currencyCode, OccurredAt: occurredAt,
		}}
	}
	vest := func(income, tax int64) it.RecordInvestmentInput {
		return it.RecordInvestmentInput{Kind: it.KindVest, Vest: &it.VestInput{
			IdempotencyKey: "a71f", FinancialAccountID: ibkr, AssetID: 7,
			UnitsVested: decimal.NewFromInt(100), UnitsWithheld: decimal.NewFromInt(40), FairMarketValue: decimal.NewFromInt(10),
			CurrencyCode: "EUR", IncomeCategoryID: income, TaxCategoryID: tax, OccurredAt: occurredAt,
		}}
	}
	transferIn := func(amount int64, currencyCode string) it.RecordInvestmentInput {
		return it.RecordInvestmentInput{Kind: it.KindTransferIn, TransferIn: &it.TransferInInput{
			IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
			Amount: decimal.NewFromInt(amount), CurrencyCode: currencyCode, Source: it.TransferInOpening, OccurredAt: occurredAt,
		}}
	}
	failedTrade := func(err error) func(env *testsuite.TestWorkflowEnvironment) {
		return func(env *testsuite.TestWorkflowEnvironment) {
			env.OnWorkflow(portfoliowf.RegisterInvestmentTrade, mock.Anything, mock.Anything).Return(nil, err)
		}
	}

	tests := map[string]struct {
		input     it.RecordInvestmentInput
		mock      func(env *testsuite.TestWorkflowEnvironment)
		wantError string
	}{
		"a kind with another kind's facts": {
			input:     it.RecordInvestmentInput{Kind: it.KindSell, Buy: buy("EUR").Buy},
			wantError: `invalid parameter: an investment of kind "sell" needs its facts in the field "sell"`,
		},
		"a buy with invalid facts": {
			input:     it.RecordInvestmentInput{Kind: it.KindBuy, Buy: &it.BuyAssetInput{FinancialAccountID: ibkr, AssetID: 7, CurrencyCode: "EUR"}},
			wantError: "validation error",
		},
		"a buy in an unknown currency": {
			input:     buy("XYZ"),
			wantError: "retrieve currency XYZ",
		},
		"a sale in a currency the account holds no investments in": {
			input:     sell("USD"),
			wantError: `invalid parameter: financial account 20 has no "Cash" and "Investments" balances in USD: open it again as a brokerage with USD to add them`,
		},
		"a failed buy": {
			input:     buy("EUR"),
			mock:      failedTrade(errors.New("resource FinancialAccount with ID: 20 is closed")),
			wantError: "register buy: ",
		},
		"a vest whose income category is an expense one": {
			input:     vest(taxWithheld.ID, taxWithheld.ID),
			wantError: `invalid parameter: "Tax withheld" is an expense category, not an income one`,
		},
		"a vest whose tax category is an income one": {
			input:     vest(compensation.ID, compensation.ID),
			wantError: `invalid parameter: "RSU compensation" is an income category, not an expense one`,
		},
		"a vest whose tax category is unknown": {
			input:     vest(compensation.ID, unknownCategory),
			wantError: "retrieve category 999: ",
		},
		"a failed vest": {
			input: vest(compensation.ID, taxWithheld.ID),
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(portfoliowf.RegisterVest, mock.Anything, mock.Anything).
					Return(nil, errors.New("resource LedgerAccount is closed"))
			},
			wantError: "register vest: ",
		},
		"a transfer in of a cost in a currency the account holds no investments in": {
			input:     transferIn(900, "USD"),
			wantError: `invalid parameter: financial account 20 has no "Cash" and "Investments" balances in USD`,
		},
		"a transfer in whose equity account cannot be created": {
			input: transferIn(900, "EUR"),
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(ledgeraccountswf.CreateLedgerAccount, mock.Anything, mock.Anything).
					Return(nil, errors.New("database unavailable"))
			},
			wantError: "ensure the Opening balances account of currency 1: ",
		},
		"a failed transfer in of a known cost": {
			input:     transferIn(900, "EUR"),
			mock:      failedTrade(errors.New("resource FinancialAccount with ID: 20 is closed")),
			wantError: "register transferIn: ",
		},
		"a failed transfer in of an unknown cost": {
			input: transferIn(0, ""),
			mock: func(env *testsuite.TestWorkflowEnvironment) {
				env.OnWorkflow(portfoliowf.RegisterPositionMovement, mock.Anything, mock.Anything).
					Return(nil, errors.New("resource Asset not found with ID: 7"))
			},
			wantError: "register transferIn: ",
		},
		"a transfer in of an unknown cost into an account that holds no investments": {
			input: func() it.RecordInvestmentInput {
				in := transferIn(0, "")
				in.TransferIn.FinancialAccountID = checking
				return in
			}(),
			wantError: `invalid parameter: financial account 21 has no "Investments" balance to hold units`,
		},
		"a failed sale": {
			input:     sell("EUR"),
			mock:      failedTrade(errors.New("resource Asset not found with ID: 7")),
			wantError: "resource Asset not found with ID: 7",
		},
	}

	for name, tc := range tests {
		s.Run(name, func() {
			env := s.NewTestWorkflowEnvironment()
			if tc.mock != nil {
				tc.mock(env)
			}
			mockBrokerage(env)
			mockCategories(env)
			mockEquityAccounts(env)
			mockInvestments(env)

			env.ExecuteWorkflow(RecordInvestment, tc.input)

			require.ErrorContains(s.T(), env.GetWorkflowError(), tc.wantError)
		})
	}
}
