package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValues(t *testing.T) {
	// A range is asked for from lookback before it: 2026-11-27 less 35 days.
	const dates = "2026-10-23..2026-11-29"
	week := ok(2, row{"2026-11-27", "127.23"}, row{"2026-11-26", "125.82"})
	friday := `{"date":"%s","value":"127.23","currency":"EUR","observedAt":"2026-11-27T16:30:00Z"}`
	tests := map[string]struct {
		path         string
		pages        map[string]answer
		wantStatus   int
		wantBody     string
		wantRequests int32
	}{
		"a weekend, which repeats Friday's close": {
			path:       "/v1/values?isin=IE00B4L5Y983&exchange=XETRA&kind=etf&from=2026-11-27&to=2026-11-29",
			pages:      map[string]answer{"XETR " + dates + " @0": week},
			wantStatus: http.StatusOK, wantRequests: 1,
			wantBody: `{"values":[` + fmt.Sprintf(friday, "2026-11-27") + `,` + fmt.Sprintf(friday, "2026-11-28") + `,` +
				fmt.Sprintf(friday, "2026-11-29") + `]}`,
		},
		"no exchange, Frankfurt when Xetra has none": {
			path: "/v1/values?isin=ie00b4l5y983&from=2026-11-27&to=2026-11-27",
			pages: map[string]answer{
				"XETR 2026-10-23..2026-11-27 @0": {http.StatusNotFound, `{}`},
				"XFRA 2026-10-23..2026-11-27 @0": ok(1, row{"2026-11-27", "127.1"}),
			},
			wantStatus: http.StatusOK, wantRequests: 2,
			wantBody: `{"values":[{"date":"2026-11-27","value":"127.1","currency":"EUR","observedAt":"2026-11-27T21:00:00Z"}]}`,
		},
		"today, observed now while Xetra is open": {
			path:       "/v1/values?isin=IE00B4L5Y983&exchange=XETR&from=2026-12-02&to=2026-12-02",
			pages:      map[string]answer{"XETR 2026-10-28..2026-12-02 @0": ok(1, row{"2026-12-02", "128.5"})},
			wantStatus: http.StatusOK, wantRequests: 1,
			wantBody: `{"values":[{"date":"2026-12-02","value":"128.5","currency":"EUR","observedAt":"2026-12-02T12:00:00Z"}]}`,
		},
		"neither market lists it": {
			path: "/v1/values?isin=IE00B4L5Y983&from=2026-11-27&to=2026-11-27",
			pages: map[string]answer{
				"XETR 2026-10-23..2026-11-27 @0": ok(0),
				"XFRA 2026-10-23..2026-11-27 @0": {http.StatusNotFound, `{}`},
			},
			wantStatus: http.StatusNotFound, wantRequests: 2,
			wantBody: `{"title":"Not Found","status":404,"detail":"resource Instrument not found with ID: IE00B4L5Y983 on XFRA"}`,
		},
		"a bond of no kind, which Frankfurt is not asked for": {
			path: "/v1/values?isin=IE00B4L5Y983&from=2026-11-27&to=2026-11-27",
			pages: map[string]answer{"XETR 2026-10-23..2026-11-27 @0": {http.StatusOK,
				`{"data":[{"date":"2026-11-27","close":98.5}],"totalCount":1,"tradedInPercent":true}`}},
			wantStatus: http.StatusNotFound, wantRequests: 1,
			wantBody: `{"title":"Not Found","status":404,"detail":"resource Instrument not found with ID: IE00B4L5Y983: ` +
				`bonds are quoted in percent of nominal, not per unit"}`,
		},
		"closes only after the range": {
			path:       "/v1/values?isin=IE00B4L5Y983&exchange=XETRA&from=2026-11-25&to=2026-11-25",
			pages:      map[string]answer{"XETR 2026-10-21..2026-11-25 @0": ok(1, row{"2026-11-26", "125.82"})},
			wantStatus: http.StatusNotFound, wantRequests: 1,
			wantBody: `{"title":"Not Found","status":404,"detail":"resource Instrument not found with ID: IE00B4L5Y983 on XETR"}`,
		},
		"a ticker alone, which it cannot look up": {
			path:       "/v1/values?ticker=VWCE&exchange=XETRA&from=2026-11-27&to=2026-11-27",
			wantStatus: http.StatusNotFound,
			wantBody:   `{"title":"Not Found","status":404,"detail":"resource Instrument not found with ID: none, as the asset has no ISIN"}`,
		},
		"another exchange's asset": {
			path:       "/v1/values?isin=US0378331005&exchange=NASDAQ&from=2026-11-27&to=2026-11-27",
			wantStatus: http.StatusNotFound,
			wantBody: `{"title":"Not Found","status":404,"detail":"resource Instrument not found with ID: US0378331005: ` +
				`the exchange \"NASDAQ\" is not a Deutsche Börse market; this provider prices Xetra and Frankfurt"}`,
		},
		"neither an ISIN nor a ticker": {
			path:       "/v1/values?exchange=XETRA&from=2026-11-27&to=2026-11-27",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"title":"Bad Request","status":400,"detail":"missing required parameters: isin or ticker"}`,
		},
		"a range with no end": {
			path:       "/v1/values?isin=IE00B4L5Y983&from=2026-11-27",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"title":"Bad Request","status":400,"detail":"missing required parameters: to"}`,
		},
		"a signature refused": {
			path:       "/v1/values?isin=IE00B4L5Y983&exchange=XETRA&from=2026-11-27&to=2026-11-29",
			pages:      map[string]answer{"XETR " + dates + " @0": {http.StatusForbidden, ``}},
			wantStatus: http.StatusBadGateway, wantRequests: 1,
			wantBody: `{"title":"Bad Gateway","status":502,"detail":"the Deutsche Börse API refused the request's signature ` +
				`(403 Forbidden); the site may have a new salt: set -salt to tracing.salt in live.deutsche-boerse.com's main.*.js"}`,
		},
		"rates, which it has none of": {
			path:       "/v1/rates?base=EUR&quote=USD&from=2026-11-27&to=2026-11-27",
			wantStatus: http.StatusNotFound,
			wantBody:   "404 page not found\n",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, requests := fakeAPI(t, tt.pages)
			rec := httptest.NewRecorder()
			newHandler(c).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			require.Equal(t, tt.wantStatus, rec.Code)
			if rec.Header().Get("Content-Type") == "text/plain; charset=utf-8" {
				require.Equal(t, tt.wantBody, rec.Body.String())
			} else {
				require.JSONEq(t, tt.wantBody, rec.Body.String())
			}
			require.Equal(t, tt.wantRequests, requests.Load())
		})
	}
}
