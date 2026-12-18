package main

import (
	"bytes"
	"io"
	"net/http"
	"time"
)

var (
	// sinkLarge is the body of /proxy/large, the 1 MiB response of the
	// throughput download scenario.
	sinkLarge = bytes.Repeat([]byte("a"), 1<<20)
	// sinkVendor is the 300 KiB response HttpArena's slow-read, range-bomb,
	// window-stall and abort-storm attacks use (/static/vendor.js there).
	sinkVendor = bytes.Repeat([]byte("a"), 300<<10)
)

// sinkHandler is the backend the resilience attacks send through the proxy
// servers: a cheap GET, a body sink that discards without buffering, the
// vendor response, the larger download response, and a 404 for /parse (the
// bench servers are proxies and do not parse request bodies, which the
// parser-differential attacks report as no-endpoint).
func sinkHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/parse" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/proxy/vendor.js" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		http.ServeContent(w, r, "vendor.js", time.Time{}, bytes.NewReader(sinkVendor))
		return
	}
	if r.URL.Path == "/proxy/large" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		http.ServeContent(w, r, "large.bin", time.Time{}, bytes.NewReader(sinkLarge))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		_, _ = io.Copy(io.Discard, r.Body)
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = io.WriteString(w, "hello, world")
}

func serveSink(addr string) error {
	srv := &http.Server{Addr: addr, Handler: http.HandlerFunc(sinkHandler)}
	srv.ErrorLog = nil
	return srv.ListenAndServe()
}
