package main

import (
	"context"
	"net/http"
	"time"

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/assetvalue"
)

// lookback is how long before a range Yahoo is asked from, so that a first
// date with no session of its own, such as a Monday after a long weekend, or
// a fund priced once a month, carries the close before it forward.
const lookback = 35 * 24 * time.Hour

// server answers v1 of docs/specs/asset-value-provider.v1.yaml from Yahoo.
type server struct {
	charts *chartClient
}

func newHandler(charts *chartClient) http.Handler {
	s := &server{charts: charts}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/values", s.values)
	mux.HandleFunc("GET /v1/rates", s.rates)
	return mux
}

// series returns the bars of symbol answering for the dates of r, which is
// a range provider.ParseRange returned, and the chart they are from.
func (s *server) series(ctx context.Context, symbol string, r assetvalue.Range) (chart, []assetvalue.Dated[bar], error) {
	dates, err := r.Dates()
	if err != nil {
		return chart{}, nil, err
	}
	ch, err := s.charts.closes(ctx, symbol, r.From.Add(-lookback), r.To)
	if err != nil {
		return chart{}, nil, err
	}
	series := assetvalue.CarryForward(dates, ch.bars, func(b bar) time.Time { return b.observedAt })
	if len(series) == 0 {
		return chart{}, nil, ierrors.ErrNotFound{ResourceType: "Symbol", ID: symbol}
	}
	return ch, series, nil
}
