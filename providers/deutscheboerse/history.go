package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
	_ "time/tzdata" // the image has no zoneinfo, and sessions end in Berlin time

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// cacheTTL is how long an answer is reused: the holdings screen asks for
// today's value of every asset on each visit.
const cacheTTL = 10 * time.Minute

// pageSize is the rows asked for at once. The site's own pages ask for 25; a
// server that caps it lower still answers, only in more pages.
const pageSize = 500

// maxPages bounds the pages read for one range, a century of sessions at
// pageSize, so that an API that ignores offset cannot loop forever.
const maxPages = 60

// maxPageSize bounds what is read of one page, about 150 bytes a row.
const maxPageSize = 4 << 20

// userAgent is a browser's, as the API serves the site's pages.
const userAgent = "Mozilla/5.0 (compatible; ivfs-deutscheboerse-provider/1)"

// berlin is where both markets' sessions are timed.
var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return loc
}()

// sessionEnds is when each market's closing price is set, Berlin time:
// Xetra's closing auction, and the end of Frankfurt's floor trading.
var sessionEnds = map[string]time.Duration{
	xetra:     17*time.Hour + 30*time.Minute,
	frankfurt: 22 * time.Hour,
}

// errInPercent is why an instrument quoted in percent of nominal, a bond,
// has no value per unit.
var errInPercent = errors.New("bonds are quoted in percent of nominal, not per unit")

// bar is an instrument's close of one session, or its latest price while the
// session is open.
type bar struct {
	close      decimal.Decimal
	observedAt time.Time
}

// historyClient reads daily closes from the API live.deutsche-boerse.com's
// own pages call. It is undocumented and signed with a salt the site ships,
// so it may change or refuse requests without notice.
type historyClient struct {
	baseURL    *url.URL
	httpClient *http.Client
	signer     signer
	now        func() time.Time

	mu    sync.Mutex
	cache map[historyKey]cachedHistory
}

type historyKey struct {
	isin, mic string
	from, to  time.Time
}

// cachedHistory is an answer, an instrument the market does not list
// included.
type cachedHistory struct {
	bars    []bar
	err     error
	expires time.Time
}

func newHistoryClient(baseURL *url.URL, httpClient *http.Client, s signer) *historyClient {
	return &historyClient{
		baseURL: baseURL, httpClient: httpClient, signer: s, now: time.Now, cache: make(map[historyKey]cachedHistory),
	}
}

// wirePage is the part of a price_history answer read. A close stays the
// number the API wrote until rounded, and is null for a session with no
// trades.
type wirePage struct {
	Data []struct {
		Date  string       `json:"date"`
		Close *json.Number `json:"close"`
	} `json:"data"`
	TotalCount      int  `json:"totalCount"`
	TradedInPercent bool `json:"tradedInPercent"`
}

// closes returns the daily bars of isin on mic from from to to, both
// midnight UTC and both included, oldest first, or ierrors.ErrNotFound when
// mic does not list isin.
func (c *historyClient) closes(ctx context.Context, isin, mic string, from, to time.Time) ([]bar, error) {
	key := historyKey{isin: isin, mic: mic, from: from, to: to}
	c.mu.Lock()
	hit, ok := c.cache[key]
	c.mu.Unlock()
	if ok && c.now().Before(hit.expires) {
		return hit.bars, hit.err
	}

	// Not cancelled with the request, so that an answer slower than the
	// gateway's timeout is still cached for its next request. The HTTP
	// client's own timeout bounds it.
	bars, err := c.fetch(context.WithoutCancel(ctx), isin, mic, from, to)
	var notFound ierrors.ErrNotFound
	if err != nil && !errors.As(err, &notFound) {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, v := range c.cache {
		if !now.Before(v.expires) {
			delete(c.cache, k)
		}
	}
	c.cache[key] = cachedHistory{bars: bars, err: err, expires: now.Add(cacheTTL)}
	return bars, err
}

// fetch reads every page of isin's history on mic from from to to.
func (c *historyClient) fetch(ctx context.Context, isin, mic string, from, to time.Time) ([]bar, error) {
	notFound := ierrors.ErrNotFound{ResourceType: "Instrument", ID: isin + " on " + mic}
	var bars []bar
	for offset, pages := 0, 0; ; pages++ {
		if pages == maxPages {
			return nil, ierrors.ErrInvalidParameter{Description: fmt.Sprintf(
				"the Deutsche Börse API answered more than %d pages for %s on %s; ask for a shorter range", maxPages, isin, mic)}
		}
		page, err := c.page(ctx, isin, mic, from, to, offset)
		if err != nil {
			return nil, err
		}
		if page.TradedInPercent {
			return nil, ierrors.ErrNotFound{ResourceType: "Instrument", ID: isin, Err: errInPercent}
		}
		for _, row := range page.Data {
			if row.Close == nil {
				continue
			}
			b, err := c.bar(mic, row.Date, row.Close.String())
			if err != nil {
				return nil, fmt.Errorf("the Deutsche Börse API answered a row of %s on %s that is not a close: %w", isin, mic, err)
			}
			bars = append(bars, b)
		}
		offset += len(page.Data)
		// Without a total, only an empty page says there are no more: a
		// short one may be the server capping the page size.
		if len(page.Data) == 0 || (page.TotalCount > 0 && offset >= page.TotalCount) {
			break
		}
	}
	if len(bars) == 0 {
		return nil, notFound
	}
	slices.SortStableFunc(bars, func(a, b bar) int { return a.observedAt.Compare(b.observedAt) })
	return bars, nil
}

// page asks for the rows of isin's history on mic from offset on.
func (c *historyClient) page(ctx context.Context, isin, mic string, from, to time.Time, offset int) (wirePage, error) {
	endpoint := c.baseURL.JoinPath("v1", "data", "price_history")
	endpoint.RawQuery = url.Values{
		"isin":                    {isin},
		"mic":                     {mic},
		"minDate":                 {from.Format(time.DateOnly)},
		"maxDate":                 {to.Format(time.DateOnly)},
		"limit":                   {strconv.Itoa(pageSize)},
		"offset":                  {strconv.Itoa(offset)},
		"cleanSplit":              {"false"},
		"cleanPayout":             {"false"},
		"cleanSubscriptionRights": {"false"},
	}.Encode()
	rawURL := endpoint.String()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return wirePage{}, fmt.Errorf("build the request: %w", err)
	}
	req.Header = c.signer.headers(rawURL, c.now())
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return wirePage{}, fmt.Errorf("call the Deutsche Börse API: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageSize+1))
	if err != nil {
		return wirePage{}, fmt.Errorf("read the Deutsche Börse API's answer: %w", err)
	}
	if len(body) > maxPageSize {
		return wirePage{}, fmt.Errorf("the Deutsche Börse API's answer for %s on %s is larger than %d MiB", isin, mic, maxPageSize>>20)
	}

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return wirePage{}, ierrors.ErrNotFound{ResourceType: "Instrument", ID: isin + " on " + mic}
	case http.StatusUnauthorized, http.StatusForbidden:
		return wirePage{}, fmt.Errorf("the Deutsche Börse API refused the request's signature (%s); the site may have a new salt: "+
			"set -salt to tracing.salt in live.deutsche-boerse.com's main.*.js", resp.Status)
	case http.StatusTooManyRequests:
		return wirePage{}, fmt.Errorf("the Deutsche Börse API is rate limiting this address; try again in a few minutes")
	default:
		return wirePage{}, fmt.Errorf("the Deutsche Börse API answered %s for %s on %s", resp.Status, isin, mic)
	}
	var page wirePage
	if err := json.Unmarshal(body, &page); err != nil {
		return wirePage{}, fmt.Errorf("the Deutsche Börse API's answer for %s on %s is not a price history: %w", isin, mic, err)
	}
	return page, nil
}

// bar reads a row dated date, closing at price, on mic. Its close is
// observed when mic's session ends that day, or now while it is still open.
func (c *historyClient) bar(mic, date, price string) (bar, error) {
	day, err := sessionDay(date)
	if err != nil {
		return bar{}, fmt.Errorf("the date %q is not one: %w", date, err)
	}
	value, err := decimal.NewFromString(price)
	if err != nil {
		return bar{}, fmt.Errorf("the close %q is not a number: %w", price, err)
	}
	observedAt := day.Add(sessionEnds[mic])
	if now := c.now(); observedAt.After(now) {
		observedAt = now
	}
	return bar{close: value, observedAt: observedAt.UTC()}, nil
}

// sessionDay returns the Berlin midnight starting the session a row's date
// names. An instant, such as 2026-11-26T23:00:00Z, is the day it falls on in
// Berlin, 27 November; a date, alone or with a time and no offset, is its
// own, the time saying nothing of when the session closed.
func sessionDay(date string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, date); err == nil {
		y, m, d := t.In(berlin).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, berlin), nil
	}
	if len(date) > len(time.DateOnly) && date[len(time.DateOnly)] == 'T' {
		date = date[:len(time.DateOnly)]
	}
	return time.ParseInLocation(time.DateOnly, date, berlin)
}
