package coownertypes

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestSplit(t *testing.T) {
	tests := map[string]struct {
		amount    string
		precision int32
		shares    []string
		want      []string
	}{
		"half":                                {amount: "100", precision: 2, shares: []string{"0.5"}, want: []string{"50"}},
		"two co-owners":                       {amount: "1000", precision: 2, shares: []string{"0.3", "0.2"}, want: []string{"300", "200"}},
		"a third, rounded to cents":           {amount: "100", precision: 2, shares: []string{"0.333333333333333333"}, want: []string{"33.33"}},
		"half a cent, rounded to even (down)": {amount: "0.01", precision: 2, shares: []string{"0.5"}, want: []string{"0"}},
		"half a cent, rounded to even (up)":   {amount: "0.03", precision: 2, shares: []string{"0.5"}, want: []string{"0.02"}},
		"a negative amount":                   {amount: "-0.03", precision: 2, shares: []string{"0.5"}, want: []string{"-0.02"}},
		"a currency without decimals":         {amount: "125", precision: 0, shares: []string{"0.5"}, want: []string{"62"}},
		"three co-owners, whose parts never exceed the amount": {amount: "0.02", precision: 2, shares: []string{"0.33", "0.33", "0.33"}, want: []string{"0.01", "0", "0.01"}},
		"a negative cent, split three ways":                    {amount: "-0.01", precision: 2, shares: []string{"0.3", "0.3", "0.3"}, want: []string{"0", "-0.01", "0"}},
		"no co-owners":                                         {amount: "100", precision: 2, want: []string{}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			shares := make([]decimal.Decimal, len(tc.shares))
			for i, share := range tc.shares {
				shares[i] = decimal.RequireFromString(share)
			}

			parts := Split(decimal.RequireFromString(tc.amount), tc.precision, shares)

			got := make([]string, len(parts))
			for i, part := range parts {
				got[i] = part.String()
			}
			require.Equal(t, tc.want, got)
		})
	}
}
