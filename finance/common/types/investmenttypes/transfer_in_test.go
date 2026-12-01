package investmenttypes

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestTransferInInput_Validate(t *testing.T) {
	valid := func() TransferInInput {
		return TransferInInput{
			IdempotencyKey: "c3f9", FinancialAccountID: 1, AssetID: 2,
			Units: decimal.NewFromInt(10), Amount: decimal.RequireFromString("900.00"), CurrencyCode: "EUR",
			Source: TransferInOpening, OccurredAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		}
	}
	unknownCost := func(i *TransferInInput) {
		i.Amount, i.CurrencyCode, i.Source = decimal.Zero, "", ""
	}

	tests := map[string]struct {
		mutate    func(*TransferInInput)
		wantError string
	}{
		"an opening holding":       {mutate: func(*TransferInInput) {}},
		"a contribution":           {mutate: func(i *TransferInInput) { i.Source = TransferInContribution }},
		"a fraction":               {mutate: func(i *TransferInInput) { i.Units = decimal.RequireFromString("0.125") }},
		"with a note":              {mutate: func(i *TransferInInput) { i.Description = "from the old broker" }},
		"with tags":                {mutate: func(i *TransferInInput) { i.TagIDs = []int64{3, 4} }},
		"an unknown cost":          {mutate: unknownCost},
		"an unknown cost and note": {mutate: func(i *TransferInInput) { unknownCost(i); i.Description = "from the old broker" }},
		"an unknown cost with a remembered currency and source": {mutate: func(i *TransferInInput) {
			i.Amount = decimal.Zero
		}},
		"an unknown cost with tags": {
			mutate:    func(i *TransferInInput) { unknownCost(i); i.TagIDs = []int64{3} },
			wantError: "tags need the amount the units cost",
		},
		"a cost without a currency": {
			mutate:    func(i *TransferInInput) { i.CurrencyCode = " " },
			wantError: "missing required parameters: CurrencyCode",
		},
		"a cost without a source": {
			mutate:    func(i *TransferInInput) { i.Source = "" },
			wantError: "missing required parameters: Source",
		},
		"a cost without a currency or a source": {
			mutate:    func(i *TransferInInput) { i.CurrencyCode, i.Source = "", "" },
			wantError: "missing required parameters: CurrencyCode, Source",
		},
		"an unknown source":       {mutate: func(i *TransferInInput) { i.Source = "gift" }, wantError: "validation error"},
		"a tag id of zero":        {mutate: func(i *TransferInInput) { i.TagIDs = []int64{3, 0} }, wantError: "tag id 0"},
		"a blank idempotency key": {mutate: func(i *TransferInInput) { i.IdempotencyKey = " " }, wantError: "validation error"},
		"no financial account":    {mutate: func(i *TransferInInput) { i.FinancialAccountID = 0 }, wantError: "validation error"},
		"no asset":                {mutate: func(i *TransferInInput) { i.AssetID = 0 }, wantError: "validation error"},
		"zero units":              {mutate: func(i *TransferInInput) { i.Units = decimal.Zero }, wantError: "validation error"},
		"negative units":          {mutate: func(i *TransferInInput) { i.Units = decimal.NewFromInt(-10) }, wantError: "validation error"},
		"a negative amount":       {mutate: func(i *TransferInInput) { i.Amount = decimal.NewFromInt(-900) }, wantError: "validation error"},
		"no occurrence date":      {mutate: func(i *TransferInInput) { i.OccurredAt = time.Time{} }, wantError: "missing required parameters: OccurredAt"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			input := valid()
			tc.mutate(&input)

			err := input.Validate()

			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
		})
	}
}
