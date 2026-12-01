package main

import (
	"net/http"
	"time"
)

// lookback is how long before a range the history is asked from, so that a
// first date with no session of its own, such as a Monday after a long
// weekend, carries the close before it forward.
const lookback = 35 * 24 * time.Hour

// server answers v1 of docs/specs/asset-value-provider.v1.yaml from
// Deutsche Börse. It has no rates, so /v1/rates answers 404, which the spec
// reads as none here.
type server struct {
	history *historyClient
}

func newHandler(history *historyClient) http.Handler {
	s := &server{history: history}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/values", s.values)
	return mux
}
