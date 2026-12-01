package investments

import (
	"testing"
	"time"

	it "github.com/logicorg/ivfs/finance/common/types/investmenttypes"
	pft "github.com/logicorg/ivfs/finance/common/types/portfoliotypes"
	"github.com/logicorg/ivfs/pkg/model"
	"github.com/logicorg/ivfs/pkg/ptr"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// TestBuildTransferIn checks that a transfer in of a known cost moves it from
// the equity account to "Investments" and adds the units at that cost.
func TestBuildTransferIn(t *testing.T) {
	occurredAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	b := &brokerage{currency: euro, cash: cash.ID, investments: investments.ID}

	tests := map[string]struct {
		input  it.TransferInInput
		equity int64
	}{
		"with a note and a tag": {input: it.TransferInInput{
			IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
			Amount: decimal.RequireFromString("900.00"), CurrencyCode: "EUR", Source: it.TransferInOpening,
			OccurredAt: occurredAt, Description: "held before tracking", TagIDs: []int64{5},
		}, equity: openingBalances.ID},
		"of a fraction of a unit": {input: it.TransferInInput{
			IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.RequireFromString("0.5"),
			Amount: decimal.RequireFromString("45.25"), CurrencyCode: "EUR", Source: it.TransferInContribution,
			OccurredAt: occurredAt,
		}, equity: contributions.ID},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			requireTrade(t, trade{
				kind:               "transferIn",
				movementKind:       model.PositionMovementTransferIn,
				idempotencyKey:     "c3f9",
				financialAccountID: ibkr,
				assetID:            7,
				from:               tc.equity,
				to:                 investments.ID,
				amount:             tc.input.Amount,
				unitsDelta:         tc.input.Units,
				costBasis:          &tc.input.Amount,
				currencyID:         euro.ID,
				occurredAt:         occurredAt,
				description:        tc.input.Description,
				tagIDs:             tc.input.TagIDs,
			}, buildTransferIn(&tc.input, b, tc.equity))
		})
	}
}

// TestBuildTransferInMovement checks that a transfer in of an unknown cost is
// one leg that adds the units with no basis, under a key prefixed by its kind.
func TestBuildTransferInMovement(t *testing.T) {
	occurredAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := map[string]struct {
		description string
		want        *string
	}{
		"with a note":    {description: "from the old broker", want: ptr.NewPtr("from the old broker")},
		"without a note": {},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			in := it.TransferInInput{
				IdempotencyKey: "c3f9", FinancialAccountID: ibkr, AssetID: 7, Units: decimal.NewFromInt(10),
				OccurredAt: occurredAt, Description: tc.description,
			}

			got := buildTransferInMovement(&in)

			require.Equal(t, pft.RegisterPositionMovementInput{
				IdempotencyKey: "transferIn:c3f9",
				Kind:           model.PositionMovementTransferIn,
				AssetID:        7,
				OccurredAt:     occurredAt,
				Description:    tc.want,
				Legs:           []pft.PositionMovementLeg{{FinancialAccountID: ibkr, UnitsDelta: decimal.NewFromInt(10)}},
			}, got)
		})
	}
}
