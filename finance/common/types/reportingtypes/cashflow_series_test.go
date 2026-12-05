package reportingtypes

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCashflowSeriesParams_Validate(t *testing.T) {
	january := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	months := func(n int) []time.Time {
		bounds := make([]time.Time, n+1)
		for i := range bounds {
			bounds[i] = january.AddDate(0, i, 0)
		}
		return bounds
	}

	tt := []struct {
		name      string
		params    CashflowSeriesParams
		wantError string
	}{
		{name: "one month", params: CashflowSeriesParams{Bounds: months(1)}},
		{name: "the most periods", params: CashflowSeriesParams{Bounds: months(MaxCashflowSeriesPeriods)}},
		{name: "one period too many", params: CashflowSeriesParams{Bounds: months(MaxCashflowSeriesPeriods + 1)}, wantError: "at most 36 periods"},
		{name: "no bounds", params: CashflowSeriesParams{}, wantError: "invalid parameter"},
		{name: "a single bound", params: CashflowSeriesParams{Bounds: months(0)}, wantError: "invalid parameter"},
		{name: "a zero bound", params: CashflowSeriesParams{Bounds: []time.Time{january, {}}}, wantError: "missing required parameter"},
		{name: "an empty period", params: CashflowSeriesParams{Bounds: []time.Time{january, january}}, wantError: "invalid parameter"},
		{name: "bounds out of order", params: CashflowSeriesParams{Bounds: []time.Time{january.AddDate(0, 1, 0), january}}, wantError: "invalid parameter"},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.params.Validate()
			if tc.wantError == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantError)
		})
	}
}
