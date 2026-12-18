package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSinkHandler(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(sinkHandler))
	defer srv.Close()

	check := func(method, path string, body io.Reader, wantCode int) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != wantCode {
			resp.Body.Close()
			t.Fatalf("%s %s: status %d, want %d", method, path, resp.StatusCode, wantCode)
		}
		return resp
	}

	resp := check("GET", "/proxy", nil, 200)
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(data) != "hello, world" {
		t.Errorf("GET /proxy = %q", data)
	}

	resp = check("POST", "/proxy/upload", strings.NewReader(strings.Repeat("a", 1<<20)), 200)
	resp.Body.Close()

	resp = check("GET", "/parse", nil, 404)
	resp.Body.Close()

	resp = check("GET", "/proxy/vendor.js", nil, 200)
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if len(data) != 300<<10 {
		t.Errorf("/proxy/vendor.js is %d bytes, want 300 KiB", len(data))
	}

	resp = check("GET", "/proxy/large", nil, 200)
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if len(data) != 1<<20 {
		t.Errorf("/proxy/large is %d bytes, want 1 MiB", len(data))
	}

	req, _ := http.NewRequest("GET", srv.URL+"/proxy/large", nil)
	req.Header.Set("Range", "bytes=0-9")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || len(data) != 10 {
		t.Errorf("range: status %d, %d bytes", resp.StatusCode, len(data))
	}
}
