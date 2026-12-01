package main

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	ierrors "github.com/logicorg/ivfs/internal/pkg/errors"
	"github.com/logicorg/ivfs/pkg/assetvalue"
	"github.com/logicorg/ivfs/pkg/assetvalue/provider"
)

// maxValuePlaces is the most decimal places the spec allows a value.
const maxValuePlaces = 8

// currency is what the closes are in. The price history does not say: Xetra
// trades in euros alone, and the site shows the history's turnover in euros
// for Frankfurt too.
const currency = "EUR"

type dayValue struct {
	Date       string    `json:"date"`
	Value      string    `json:"value"`
	Currency   string    `json:"currency"`
	ObservedAt time.Time `json:"observedAt"`
}

// values serves GET /v1/values: the closes of the asset's ISIN on the first
// of its markets that has any in the range.
func (s *server) values(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()
	r, err := provider.ParseRange(query)
	if err != nil {
		provider.WriteError(w, err)
		return
	}
	if query.Get("isin") == "" && query.Get("ticker") == "" {
		provider.WriteError(w, ierrors.ErrMissingRequiredParameter{Parameters: []string{"isin or ticker"}})
		return
	}
	isin := normalISIN(query.Get("isin"))
	mics, err := markets(isin, query.Get("exchange"), query.Get("kind"))
	if err != nil {
		provider.WriteError(w, err)
		return
	}
	dates, err := r.Dates()
	if err != nil {
		provider.WriteError(w, err)
		return
	}

	var notFound ierrors.ErrNotFound
	for _, mic := range mics {
		bars, err := s.history.closes(req.Context(), isin, mic, r.From.Add(-lookback), r.To)
		// An instrument quoted in percent is one on every market, so the
		// next is not asked.
		if errors.As(err, &notFound) && !errors.Is(notFound.Err, errInPercent) {
			continue
		}
		if err != nil {
			provider.WriteError(w, err)
			return
		}
		series := assetvalue.CarryForward(dates, bars, func(b bar) time.Time { return b.observedAt })
		if len(series) == 0 {
			notFound = ierrors.ErrNotFound{ResourceType: "Instrument", ID: isin + " on " + mic}
			continue
		}
		values := make([]dayValue, len(series))
		for i, d := range series {
			value := d.Row.close.Round(maxValuePlaces)
			if value.IsNegative() {
				provider.WriteError(w, fmt.Errorf("the Deutsche Börse API answered a close of %s for %s on %s on %s, "+
					"and the spec allows no negative value", value, isin, mic, d.Row.observedAt.Format(time.DateOnly)))
				return
			}
			values[i] = dayValue{
				Date: d.Date.Format(time.DateOnly), Value: value.String(), Currency: currency, ObservedAt: d.Row.observedAt,
			}
		}
		provider.WriteJSON(w, map[string]any{"values": values})
		return
	}
	provider.WriteError(w, notFound)
}
