package main

import (
	"fmt"
	"testing"

	"github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestMarkets(t *testing.T) {
	tests := map[string]struct {
		isin, exchange, kind string
		want                 []string
		wantErr              error
	}{
		"Xetra by name":            {isin: "IE00B4L5Y983", exchange: "XETRA", kind: "etf", want: []string{"XETR"}},
		"Xetra by MIC":             {isin: "IE00B4L5Y983", exchange: "XETR", kind: "etf", want: []string{"XETR"}},
		"Frankfurt as typed":       {isin: "de0007164600", exchange: "  börse   frankfurt ", kind: "stock", want: []string{"XFRA"}},
		"no exchange, Xetra first": {isin: "DE0007164600", kind: "stock", want: []string{"XETR", "XFRA"}},
		"an ETC, priced per unit":  {isin: "DE000A0S9GB0", exchange: "XETRA", kind: "commodity", want: []string{"XETR"}},
		"no ISIN": {
			exchange: "XETRA", kind: "etf",
			wantErr: errors.ErrNotFound{ResourceType: "Instrument", ID: "none, as the asset has no ISIN"},
		},
		"a malformed ISIN": {
			isin: "IE00B4L5Y98", kind: "etf",
			wantErr: errors.ErrInvalidParameter{Description: `the ISIN "IE00B4L5Y98" is not one: ` +
				"write two letters, nine letters or digits and a digit, such as DE0007164600"},
		},
		"a bond, however the kind is written": {
			isin: "DE0001102580", exchange: "XETRA", kind: " Bond",
			wantErr: errors.ErrNotFound{ResourceType: "Instrument", ID: "DE0001102580",
				Err: errInPercent},
		},
		"an exchange that is not Deutsche Börse's": {
			isin: "US0378331005", exchange: "Nasdaq", kind: "stock",
			wantErr: errors.ErrNotFound{ResourceType: "Instrument", ID: "US0378331005",
				Err: fmt.Errorf(`the exchange "NASDAQ" is not a Deutsche Börse market; this provider prices Xetra and Frankfurt`)},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := markets(tt.isin, tt.exchange, tt.kind)
			if tt.wantErr != nil {
				require.Equal(t, tt.wantErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
