package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The hashes were computed with md5(1), not with this package, so that a
// mistake in both the code and its expectation cannot cancel out.
func TestSignerHeaders(t *testing.T) {
	const rawURL = "https://api.live.deutsche-boerse.com/v1/data/price_history?isin=IE00B4L5Y983&mic=XETR"
	tests := map[string]struct {
		salt                          string
		now                           time.Time
		clientDate, traceID, security string
	}{
		"winter, an hour ahead of UTC": {
			salt: defaultSalt, now: time.Date(2026, 12, 1, 9, 4, 5, 999, time.UTC),
			clientDate: "2026-12-01T10:04:05+01:00", traceID: "dece1a47fafeec9466cba9879561fd5e", security: "2c64189f97dcf9588bd4e43ad433e4d2",
		},
		"summer, two hours ahead": {
			salt: defaultSalt, now: time.Date(2026, 7, 1, 9, 4, 5, 0, time.UTC),
			clientDate: "2026-07-01T11:04:05+02:00", traceID: "6455dd2b40cd352e8abddd9f7f1bd5aa", security: "f4ad04ff6e7cbb2b4fcb962b48cbe8fa",
		},
		"another salt changes the trace ID only": {
			salt: "othersalt", now: time.Date(2026, 12, 1, 9, 4, 5, 0, time.UTC),
			clientDate: "2026-12-01T10:04:05+01:00", traceID: "faaa77033fae3756842ef4bb3e1b4f51", security: "2c64189f97dcf9588bd4e43ad433e4d2",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := signer{salt: tt.salt}.headers(rawURL, tt.now)
			require.Equal(t, tt.clientDate, got.Get("Client-Date"))
			require.Equal(t, tt.traceID, got.Get("X-Client-TraceId"))
			require.Equal(t, tt.security, got.Get("X-Security"))
		})
	}
}
