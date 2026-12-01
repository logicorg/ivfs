// Command deutscheboerse is an asset value provider (ADR 0014): it answers
// v1 of docs/specs/asset-value-provider.v1.yaml with the daily closes of
// Xetra and Börse Frankfurt, for assets with an ISIN, from the API
// live.deutsche-boerse.com's own pages call.
//
// That API is undocumented and signs its requests with a salt the site
// ships, which -salt replaces when the site changes it. Its prices are free
// for non-commercial use only (live.deutsche-boerse.com/disclaimer).
//
// The spec has no authentication, so it listens where only the gateway can
// reach it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "the address to listen on, reachable from the gateway alone")
	upstream := flag.String("api", "https://api.live.deutsche-boerse.com", "the base URL of Deutsche Börse's API")
	salt := flag.String("salt", defaultSalt, "the salt requests are signed with, tracing.salt in live.deutsche-boerse.com's main.*.js")
	flag.Parse()
	if err := serve(*addr, *upstream, *salt); err != nil {
		log.Fatalln(err)
	}
}

// serve answers on addr from the API at upstream until it is interrupted.
func serve(addr, upstream, salt string) error {
	baseURL, err := url.Parse(upstream)
	if err != nil || (baseURL.Scheme != "https" && baseURL.Scheme != "http") || baseURL.Host == "" {
		return fmt.Errorf("-api %q is not an absolute URL, such as https://api.live.deutsche-boerse.com", upstream)
	}
	if salt == "" {
		return fmt.Errorf("-salt is empty; leave it out for the default, or set it to tracing.salt in live.deutsche-boerse.com's main.*.js")
	}
	// Bounded on its own: a request outlives a gateway that gave up on it, so
	// that its answer is cached.
	history := newHistoryClient(baseURL, &http.Client{Timeout: 15 * time.Second}, signer{salt: salt})
	server := &http.Server{Addr: addr, Handler: newHandler(history), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Shutdown: %v", err)
		}
	}()

	log.Printf("Listening on %s, asking %s", addr, baseURL)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server failed: %w", err)
	}
	return nil
}
