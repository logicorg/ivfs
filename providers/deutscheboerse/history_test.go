package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

const (
	testISIN = "IE00B4L5Y983"
	testSalt = "testsalt"
)

// testNow is a Wednesday, noon UTC, while Xetra is open.
var testNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// answer is what the fake API answers.
type answer struct {
	status int
	body   string
}

// row is a day of a price history as the API writes it, with close a number
// as written, or nil for a session with no trades.
type row struct {
	date  string
	close any
}

// pageJSON is a page of a price history of total rows.
func pageJSON(total int, rows ...row) string {
	data := make([]map[string]any, len(rows))
	for i, r := range rows {
		data[i] = map[string]any{"date": r.date, "close": nil}
		if r.close != nil {
			data[i]["close"] = json.RawMessage(r.close.(string))
		}
	}
	body, err := json.Marshal(map[string]any{"data": data, "totalCount": total, "tradedInPercent": false})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func ok(total int, rows ...row) answer { return answer{http.StatusOK, pageJSON(total, rows...)} }

// pageKey names the page a request asks for: the market, the dates, and the
// offset, as "XETR 2026-10-23..2026-11-29 @0".
func pageKey(q url.Values) string {
	return fmt.Sprintf("%s %s..%s @%s", q.Get("mic"), q.Get("minDate"), q.Get("maxDate"), q.Get("offset"))
}

// fakeAPI is a history client asking a fake API, which serves pages by
// pageKey and fails t on any other request, or on one not signed as the
// site signs it, counting them all.
func fakeAPI(t *testing.T, pages map[string]answer) (*historyClient, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		if !checkSigned(t, req) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		q := req.URL.Query()
		if req.URL.Path != "/v1/data/price_history" || q.Get("isin") != testISIN {
			t.Errorf("unexpected request %s", req.URL)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		a, ok := pages[pageKey(q)]
		if !ok {
			t.Errorf("unexpected page %q", pageKey(q))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	t.Cleanup(server.Close)
	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	c := newHistoryClient(baseURL, server.Client(), signer{salt: testSalt})
	c.now = func() time.Time { return testNow }
	return c, &requests
}

// checkSigned reports whether req carries the headers the site computes for
// the URL it was sent to, failing t if not.
func checkSigned(t *testing.T, req *http.Request) bool {
	t.Helper()
	clientDate := req.Header.Get("Client-Date")
	signedAt, err := time.Parse(time.RFC3339, clientDate)
	if err != nil {
		t.Errorf("Client-Date %q is not a time: %v", clientDate, err)
		return false
	}
	rawURL := "http://" + req.Host + req.URL.RequestURI()
	if got, want := req.Header.Get("X-Client-TraceId"), md5Hex(clientDate+rawURL+testSalt); got != want {
		t.Errorf("X-Client-TraceId is %q, not %q, the hash of %s", got, want, rawURL)
		return false
	}
	if got, want := req.Header.Get("X-Security"), md5Hex(signedAt.Format("200601021504")); got != want {
		t.Errorf("X-Security is %q, not %q", got, want)
		return false
	}
	return true
}

func TestHistoryCloses(t *testing.T) {
	from, to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	const dates = "2026-11-01..2026-11-30"
	// Xetra's closing auction ends at 17:30 in Berlin, 16:30 UTC in winter;
	// Frankfurt's floor at 22:00, 21:00 UTC.
	xetraClose := func(d int) time.Time { return time.Date(2026, 11, d, 16, 30, 0, 0, time.UTC) }
	tests := map[string]struct {
		mic      string
		from, to time.Time
		pages    map[string]answer
		want     []bar
		wantErr  string
	}{
		"rows newest first, oldest first after": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{"XETR " + dates + " @0": ok(2, row{"2026-11-27", "127.23"}, row{"2026-11-26", "125.82"})},
			want: []bar{
				{close: decimal.RequireFromString("125.82"), observedAt: xetraClose(26)},
				{close: decimal.RequireFromString("127.23"), observedAt: xetraClose(27)},
			},
		},
		"every page, by the rows each one has": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{
				"XETR " + dates + " @0": ok(3, row{"2026-11-27", "127.23"}, row{"2026-11-26", "125.82"}),
				"XETR " + dates + " @2": ok(3, row{"2026-11-25", "122.34"}),
			},
			want: []bar{
				{close: decimal.RequireFromString("122.34"), observedAt: xetraClose(25)},
				{close: decimal.RequireFromString("125.82"), observedAt: xetraClose(26)},
				{close: decimal.RequireFromString("127.23"), observedAt: xetraClose(27)},
			},
		},
		"Frankfurt closes later, a date with a time is its day, no trades is no bar": {
			mic: frankfurt, from: from, to: to,
			pages: map[string]answer{"XFRA " + dates + " @0": ok(2, row{"2026-11-27T00:00:00", "127.1"}, row{"2026-11-26", nil})},
			want:  []bar{{close: decimal.RequireFromString("127.1"), observedAt: time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC)}},
		},
		"no total, every page until an empty one": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{
				"XETR " + dates + " @0": ok(0, row{"2026-11-27", "127.23"}, row{"2026-11-26", "125.82"}),
				"XETR " + dates + " @2": ok(0, row{"2026-11-25", "122.34"}),
				"XETR " + dates + " @3": ok(0),
			},
			want: []bar{
				{close: decimal.RequireFromString("122.34"), observedAt: xetraClose(25)},
				{close: decimal.RequireFromString("125.82"), observedAt: xetraClose(26)},
				{close: decimal.RequireFromString("127.23"), observedAt: xetraClose(27)},
			},
		},
		"an instant is the day it falls on in Berlin": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{"XETR " + dates + " @0": ok(2,
				row{"2026-11-26T23:00:00.000Z", "127.23"}, row{"2026-11-26T00:00:00+01:00", "125.82"})},
			want: []bar{
				{close: decimal.RequireFromString("125.82"), observedAt: xetraClose(26)},
				{close: decimal.RequireFromString("127.23"), observedAt: xetraClose(27)},
			},
		},
		"today's session, still open, observed now": {
			mic: xetra, from: from, to: testNow,
			pages: map[string]answer{"XETR 2026-11-01..2026-12-02 @0": ok(1, row{"2026-12-02", "128.5"})},
			want:  []bar{{close: decimal.RequireFromString("128.5"), observedAt: testNow}},
		},
		"no rows": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": ok(0)},
			wantErr: "resource Instrument not found with ID: IE00B4L5Y983 on XETR",
		},
		"not listed": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": {http.StatusNotFound, `{}`}},
			wantErr: "resource Instrument not found with ID: IE00B4L5Y983 on XETR",
		},
		"quoted in percent": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{"XETR " + dates + " @0": {http.StatusOK,
				`{"data":[{"date":"2026-11-27","close":98.5}],"totalCount":1,"tradedInPercent":true}`}},
			wantErr: "resource Instrument not found with ID: IE00B4L5Y983: bonds are quoted in percent of nominal, not per unit",
		},
		"a signature refused": {
			mic: xetra, from: from, to: to,
			pages: map[string]answer{"XETR " + dates + " @0": {http.StatusForbidden, ``}},
			wantErr: "the Deutsche Börse API refused the request's signature (403 Forbidden); the site may have a new salt: " +
				"set -salt to tracing.salt in live.deutsche-boerse.com's main.*.js",
		},
		"rate limited": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": {http.StatusTooManyRequests, ``}},
			wantErr: "the Deutsche Börse API is rate limiting this address; try again in a few minutes",
		},
		"failing": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": {http.StatusServiceUnavailable, ``}},
			wantErr: "the Deutsche Börse API answered 503 Service Unavailable for IE00B4L5Y983 on XETR",
		},
		"not JSON": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": {http.StatusOK, `<html>`}},
			wantErr: "the Deutsche Börse API's answer for IE00B4L5Y983 on XETR is not a price history",
		},
		"a close that is not a number, refused as it is decoded": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": ok(1, row{"2026-11-27", `"n/a"`})},
			wantErr: `the Deutsche Börse API's answer for IE00B4L5Y983 on XETR is not a price history: json: cannot unmarshal string "n/a"`,
		},
		"a date that is not one": {
			mic: xetra, from: from, to: to,
			pages:   map[string]answer{"XETR " + dates + " @0": ok(1, row{"27/11/2026", "127.23"})},
			wantErr: `the Deutsche Börse API answered a row of IE00B4L5Y983 on XETR that is not a close: the date "27/11/2026" is not one`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, _ := fakeAPI(t, tt.pages)
			got, err := c.closes(context.Background(), testISIN, tt.mic, tt.from, tt.to)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// An API that ignores offset would serve its first page forever.
func TestHistoryClosesBoundsPages(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(pageJSON(1_000_000, row{"2026-11-27", "127.23"})))
	}))
	t.Cleanup(server.Close)
	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	c := newHistoryClient(baseURL, server.Client(), signer{salt: testSalt})

	_, err = c.closes(context.Background(), testISIN, xetra, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	require.EqualError(t, err, "invalid parameter: the Deutsche Börse API answered more than 60 pages for IE00B4L5Y983 on XETR; ask for a shorter range")
	require.EqualValues(t, maxPages, requests.Load())
}

func TestHistoryClosesCaches(t *testing.T) {
	from, to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		answer answer
		// later is how long after the first call the second is made.
		later        time.Duration
		wantRequests int32
	}{
		"a history, reused":             {answer: ok(1, row{"2026-11-27", "127.23"}), later: time.Minute, wantRequests: 1},
		"an instrument not listed, too": {answer: answer{http.StatusNotFound, `{}`}, later: time.Minute, wantRequests: 1},
		"a failure, not":                {answer: answer{http.StatusServiceUnavailable, ``}, later: time.Minute, wantRequests: 2},
		"a history, asked again later":  {answer: ok(1, row{"2026-11-27", "127.23"}), later: cacheTTL, wantRequests: 2},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c, requests := fakeAPI(t, map[string]answer{"XETR 2026-11-01..2026-11-30 @0": tt.answer})
			first, firstErr := c.closes(context.Background(), testISIN, xetra, from, to)
			c.now = func() time.Time { return testNow.Add(tt.later) }
			second, secondErr := c.closes(context.Background(), testISIN, xetra, from, to)

			require.Equal(t, tt.wantRequests, requests.Load())
			require.Equal(t, first, second)
			require.Equal(t, firstErr, secondErr)
		})
	}
}
