package transactiontypes

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestRecordIncomeInput_Validate(t *testing.T) {
	valid := func() RecordIncomeInput {
		return RecordIncomeInput{
			IdempotencyKey: "77ab", BalanceLedgerAccountID: 1, CategoryID: 2,
			Amount: decimal.NewFromInt(2000), OccurredAt: time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC),
		}
	}

	tests := map[string]struct {
		mutate    func(*RecordIncomeInput)
		wantError string
	}{
		"an income":                            {mutate: func(*RecordIncomeInput) {}},
		"an income with a note":                {mutate: func(i *RecordIncomeInput) { i.Description = "October salary" }},
		"with tags":                            {mutate: func(i *RecordIncomeInput) { i.TagIDs = []int64{3, 4} }},
		"with a counterparty":                  {mutate: func(i *RecordIncomeInput) { i.Counterparty = " Esselunga " }},
		"a blank counterparty":                 {mutate: func(i *RecordIncomeInput) { i.Counterparty = "  " }, wantError: "invalid parameter: the counterparty is blank"},
		"a tag id of zero":                     {mutate: func(i *RecordIncomeInput) { i.TagIDs = []int64{3, 0} }, wantError: "tag id 0"},
		"a blank idempotency key":              {mutate: func(i *RecordIncomeInput) { i.IdempotencyKey = "" }, wantError: "validation error"},
		"no balance":                           {mutate: func(i *RecordIncomeInput) { i.BalanceLedgerAccountID = 0 }, wantError: "validation error"},
		"a negative category":                  {mutate: func(i *RecordIncomeInput) { i.CategoryID = -1 }, wantError: "validation error"},
		"no category":                          {mutate: func(i *RecordIncomeInput) { i.CategoryID = 0 }, wantError: "names the categoryId it comes from"},
		"owned by a co-owner":                  {mutate: func(i *RecordIncomeInput) { i.CategoryID, i.OwnedByCoOwnerID = 0, 62 }},
		"owned by a co-owner, with a category": {mutate: func(i *RecordIncomeInput) { i.OwnedByCoOwnerID = 62 }, wantError: "omit categoryId"},
		"owned by the person and a co-owner": {
			mutate:    func(i *RecordIncomeInput) { i.CategoryID, i.OwnedByMe, i.OwnedByCoOwnerID = 0, true, 62 },
			wantError: "not both",
		},
		"a negative co-owner": {mutate: func(i *RecordIncomeInput) { i.OwnedByCoOwnerID = -1 }, wantError: "validation error"},
		"a zero amount":       {mutate: func(i *RecordIncomeInput) { i.Amount = decimal.Zero }, wantError: "validation error"},
		"a negative amount":   {mutate: func(i *RecordIncomeInput) { i.Amount = decimal.NewFromInt(-2000) }, wantError: "validation error"},
		"no occurrence date":  {mutate: func(i *RecordIncomeInput) { i.OccurredAt = time.Time{} }, wantError: "missing required parameters: OccurredAt"},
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
