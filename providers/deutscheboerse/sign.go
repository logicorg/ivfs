package main

import (
	"crypto/md5" //nolint: gosec // the site's scheme, not ours to choose; it protects nothing
	"encoding/hex"
	"net/http"
	"time"
)

// defaultSalt is the salt live.deutsche-boerse.com's own pages sign their
// requests with, tracing.salt in the site's main.*.js bundle. It changes when
// the site is rebuilt, which is why -salt can replace it.
const defaultSalt = "af5a8d16eb5dc49f8a72b26fd9185475c7a"

// signer computes the headers api.live.deutsche-boerse.com refuses a request
// without. They are no secret, every browser on the site computes them, but
// the scheme is undocumented and may change without notice.
type signer struct {
	salt string
}

// headers returns the headers for a GET of rawURL, which must be the URL
// exactly as sent, query included, since it is part of the hash. A browser
// signs with its own local time, so this signs as one in Berlin does, which
// is what most of the site's visitors send.
func (s signer) headers(rawURL string, now time.Time) http.Header {
	now = now.In(berlin)
	clientDate := now.Format("2006-01-02T15:04:05Z07:00")
	h := http.Header{}
	h.Set("Client-Date", clientDate)
	h.Set("X-Client-TraceId", md5Hex(clientDate+rawURL+s.salt))
	h.Set("X-Security", md5Hex(now.Format("200601021504")))
	return h
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s)) //nolint: gosec // as on the import
	return hex.EncodeToString(sum[:])
}
