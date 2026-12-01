package journaltypes

import (
	"testing"

	"github.com/logicorg/ivfs/pkg/model"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestOpeningBalanceKey(t *testing.T) {
	require.Equal(t, "opening-balance:42", OpeningBalanceKey(42))
}

// TestOpeningBalancePostings checks that an opening balance is booked in the
// balance's natural direction against "Opening balances": a debit for money
// held in an asset, a credit for money owed on a liability, the other way
// round for a negative amount, and nothing for zero.
func TestOpeningBalancePostings(t *testing.T) {
	const balance, opening = 10, 20

	tests := map[string]struct {
		kind   model.LedgerAccountKind
		amount string
		want   []PostingInput
	}{
		"money held in an asset": {
			kind:   model.LedgerAccountAsset,
			amount: "1200.50",
			want: []PostingInput{
				{LedgerAccountID: balance, Amount: decimal.RequireFromString("1200.50"), Side: model.PostingDebit},
				{LedgerAccountID: opening, Amount: decimal.RequireFromString("1200.50"), Side: model.PostingCredit},
			},
		},
		"an overdrawn asset": {
			kind:   model.LedgerAccountAsset,
			amount: "-75",
			want: []PostingInput{
				{LedgerAccountID: balance, Amount: decimal.NewFromInt(75), Side: model.PostingCredit},
				{LedgerAccountID: opening, Amount: decimal.NewFromInt(75), Side: model.PostingDebit},
			},
		},
		"money owed on a card": {
			kind:   model.LedgerAccountLiability,
			amount: "300",
			want: []PostingInput{
				{LedgerAccountID: balance, Amount: decimal.NewFromInt(300), Side: model.PostingCredit},
				{LedgerAccountID: opening, Amount: decimal.NewFromInt(300), Side: model.PostingDebit},
			},
		},
		"a card in credit": {
			kind:   model.LedgerAccountLiability,
			amount: "-20",
			want: []PostingInput{
				{LedgerAccountID: balance, Amount: decimal.NewFromInt(20), Side: model.PostingDebit},
				{LedgerAccountID: opening, Amount: decimal.NewFromInt(20), Side: model.PostingCredit},
			},
		},
		"zero": {
			kind:   model.LedgerAccountAsset,
			amount: "0.00",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := OpeningBalancePostings(balance, tc.kind, opening, decimal.RequireFromString(tc.amount))
			require.Len(t, got, len(tc.want))
			for i := range tc.want {
				require.Equal(t, tc.want[i].LedgerAccountID, got[i].LedgerAccountID)
				require.Equal(t, tc.want[i].Side, got[i].Side)
				require.Truef(t, tc.want[i].Amount.Equal(got[i].Amount), "amount %s, want %s", got[i].Amount, tc.want[i].Amount)
			}
		})
	}
}

// TestOpeningBalanceAmount checks that a posting on a balance reads back in
// the balance's natural direction, the inverse of OpeningBalancePostings.
func TestOpeningBalanceAmount(t *testing.T) {
	tests := map[string]struct {
		kind model.LedgerAccountKind
		side model.PostingSide
		want int64
	}{
		"a debit on an asset":     {kind: model.LedgerAccountAsset, side: model.PostingDebit, want: 10},
		"a credit on an asset":    {kind: model.LedgerAccountAsset, side: model.PostingCredit, want: -10},
		"a credit on a liability": {kind: model.LedgerAccountLiability, side: model.PostingCredit, want: 10},
		"a debit on a liability":  {kind: model.LedgerAccountLiability, side: model.PostingDebit, want: -10},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := OpeningBalanceAmount(tc.kind, decimal.NewFromInt(10), tc.side)
			require.Truef(t, decimal.NewFromInt(tc.want).Equal(got), "amount %s", got)
		})
	}
}
