package webdav

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	stdhttp "net/http"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/filepool"
	"github.com/lesismal/fit/module"
)

const testTimeout = 10 * time.Second

// load provisions a webdav handler with params, for a route matching
// routePaths.
func load(t *testing.T, params string, routePaths ...string) (*WebDAV, error) {
	t.Helper()
	v, err := config.ParseValue([]byte(`{"module": "webdav", "params": `+params+`}`), "handler")
	if err != nil {
		t.Fatal(err)
	}
	var ref config.ModuleRef
	if err := v.Decode(&ref); err != nil {
		t.Fatal(err)
	}
	m, err := module.Load(module.Handlers, ref, &module.Env{RoutePaths: routePaths})
	if err != nil {
		return nil, err
	}
	t.Cleanup(m.(*WebDAV).Cleanup)
	return m.(*WebDAV), nil
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// serve serves h until the test ends, with streamed request bodies, and
// returns a client for it.
func serve(t *testing.T, h fibhttp.Handler) *client {
	t.Helper()
	config := fibhttp.DefaultConfig()
	config.StreamRequestBody = true
	engine, err := fib.New(fib.DefaultConfig(), fib.Binding{Addr: "127.0.0.1:0", Handler: fibhttp.NewHandlerWithConfig(config, h)})
	if err != nil {
		t.Fatal(err)
	}
	addr, err := engine.LocalAddr()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- engine.Run() }()
	t.Cleanup(func() {
		engine.Stop()
		select {
		case <-done:
		case <-time.After(testTimeout):
			t.Error("engine did not stop")
		}
		_ = engine.Close()
	})
	tr := &stdhttp.Transport{DisableCompression: true}
	t.Cleanup(tr.CloseIdleConnections)
	return &client{t: t, base: "http://" + addr.String(), c: &stdhttp.Client{Transport: tr, Timeout: testTimeout}}
}

type client struct {
	t    *testing.T
	base string
	c    *stdhttp.Client
}

// expect sends a request and checks its status, and returns its response
// with the body read.
func (c *client) expect(status int, method, target string, header map[string]string, body string) (*stdhttp.Response, string) {
	c.t.Helper()
	resp, data := c.do(method, target, header, body)
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s: status %d, want %d; body %q", method, target, resp.StatusCode, status, data)
	}
	return resp, data
}

// do sends a request and returns its response with the body read.
func (c *client) do(method, target string, header map[string]string, body string) (*stdhttp.Response, string) {
	c.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := stdhttp.NewRequest(method, c.base+target, r)
	if err != nil {
		c.t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.c.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, target, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("%s %s: reading body: %v", method, target, err)
	}
	return resp, string(data)
}

func TestProvisionErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ params, want string }{
		{`{}`, "root"},
		{`{"root": ` + quote(filepath.Join(dir, "missing")) + `}`, "root"},
		{`{"root": ` + quote(file) + `}`, "not a directory"},
		{`{"root": ` + quote(dir) + `, "prefix": "dav"}`, "does not start with /"},
		{`{"root": ` + quote(dir) + `, "disk_io_timeout": "0s"}`, "more than 0"},
		{`{"root": ` + quote(dir) + `, "dotfiles": "hide"}`, "dotfiles"},
		{`{"root": ` + quote(dir) + `, "max_locks": -1}`, "max_locks"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {}}`, "redis"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {"address": "nowhere"}}}`, "not a host and port"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {"username": "u"}}}`, "password_file"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {"ca_file": "x"}}}`, "need tls"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {"tls": true, "cert_file": "x"}}}`, "go together"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {}, "request_timeout": "0s"}}`, "more than 0"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {}, "name": "a\nb"}}`, "control character"},
		{`{"root": ` + quote(dir) + `, "shared_locks": {"redis": {"tls": true, "ca_file": ` + quote(filepath.Join(dir, "ca.pem")) + `}}}`, "ca.pem"},
	} {
		_, err := load(t, tc.params)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one about %q", tc.params, err, tc.want)
		}
	}
}

func TestRoutePrefix(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		want  string
	}{
		{nil, ""},
		{[]string{"/*"}, ""},
		{[]string{"/dav/*"}, "/dav"},
		{[]string{"/dav", "/dav/*"}, "/dav"},
		{[]string{"/dav*"}, "/dav"},
		{[]string{"/a/*", "/b/*"}, ""},
	} {
		if got := routePrefix(tc.paths); got != tc.want {
			t.Errorf("routePrefix(%q) = %q, want %q", tc.paths, got, tc.want)
		}
	}
}

// TestServe checks the handler end to end under the route's prefix, and
// that its disk work runs on the pool.
func TestServe(t *testing.T) {
	root := t.TempDir()
	// A disk_io_timeout no other test uses, for a pool of this test's own.
	w, err := load(t, `{"root": `+quote(root)+`, "disk_io_timeout": "29s"}`, "/dav", "/dav/*")
	if err != nil {
		t.Fatal(err)
	}
	var jobs atomic.Int32
	w.pool.Hook = func() { jobs.Add(1) }
	c := serve(t, w)
	resp, _ := c.expect(200, "OPTIONS", "/dav/", nil, "")
	if got := resp.Header.Get("Dav"); got != "1, 2" {
		t.Fatalf("DAV %q", got)
	}
	c.expect(201, "MKCOL", "/dav/docs", nil, "")
	big := strings.Repeat("0123456789abcdef", 1<<16)
	c.expect(201, "PUT", "/dav/docs/a.txt", nil, big)
	if data, err := os.ReadFile(filepath.Join(root, "docs", "a.txt")); err != nil || string(data) != big {
		t.Fatalf("on disk: %d bytes, %v", len(data), err)
	}
	if _, body := c.expect(200, "GET", "/dav/docs/a.txt", nil, ""); body != big {
		t.Fatalf("GET: %d bytes", len(body))
	}
	_, body := c.expect(207, "PROPFIND", "/dav/docs", map[string]string{"Depth": "1"}, "")
	if !strings.Contains(body, "<D:href>/dav/docs/a.txt</D:href>") {
		t.Fatalf("PROPFIND hrefs lack the prefix: %s", body)
	}
	c.expect(201, "COPY", "/dav/docs/a.txt", map[string]string{"Destination": c.base + "/dav/docs/b.txt"}, "")
	c.expect(201, "MOVE", "/dav/docs/b.txt", map[string]string{"Destination": "/dav/c.txt"}, "")
	_, lock := c.expect(200, "LOCK", "/dav/c.txt", nil, `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`)
	if !strings.Contains(lock, "<D:locktoken>") {
		t.Fatalf("LOCK: %s", lock)
	}
	c.expect(423, "DELETE", "/dav/c.txt", nil, "")
	c.expect(204, "DELETE", "/dav/docs", nil, "")
	c.expect(404, "GET", "/other", nil, "")
	// The handler's own names.
	c.expect(403, "PUT", "/dav/.davprops", nil, "x")
	// Finder's files, with dotfiles allow.
	c.expect(201, "PUT", "/dav/._c.txt", nil, "x")
	if jobs.Load() == 0 {
		t.Fatal("no work ran on the pool")
	}
}

func TestReadOnly(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := load(t, `{"root": `+quote(root)+`, "read_only": true}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, w)
	resp, _ := c.expect(200, "OPTIONS", "/f.txt", nil, "")
	if got := resp.Header.Get("Dav"); got != "1" {
		t.Fatalf("DAV %q, want 1", got)
	}
	c.expect(200, "GET", "/f.txt", nil, "")
	c.expect(207, "PROPFIND", "/", map[string]string{"Depth": "1"}, "")
	for _, m := range []string{"PUT", "DELETE", "MKCOL", "PROPPATCH", "LOCK"} {
		c.expect(405, m, "/f.txt", nil, "x")
	}
}

func TestDotfilesDeny(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".env", "f.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w, err := load(t, `{"root": `+quote(root)+`, "dotfiles": "deny"}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, w)
	c.expect(404, "GET", "/.env", nil, "")
	c.expect(404, "PUT", "/.git/config", nil, "x")
	c.expect(403, "COPY", "/f.txt", map[string]string{"Destination": "/.f"}, "")
	_, body := c.expect(207, "PROPFIND", "/", map[string]string{"Depth": "1"}, "")
	if strings.Contains(body, ".env") || !strings.Contains(body, "f.txt") {
		t.Fatalf("PROPFIND: %s", body)
	}
}

func TestLimits(t *testing.T) {
	root := t.TempDir()
	w, err := load(t, `{"root": `+quote(root)+`, "max_upload_bytes": 1000, "browse": false, "max_xml_bytes": 100}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, w)
	c.expect(201, "PUT", "/f", nil, strings.Repeat("a", 1000))
	c.expect(413, "PUT", "/f", nil, strings.Repeat("b", 1001))
	if _, body := c.expect(200, "GET", "/f", nil, ""); body != strings.Repeat("a", 1000) {
		t.Fatalf("the target changed: %q", body)
	}
	c.expect(403, "GET", "/", nil, "")
	c.expect(207, "PROPFIND", "/", map[string]string{"Depth": "1"}, "")
	c.expect(413, "PROPFIND", "/", map[string]string{"Depth": "0"}, `<D:propfind xmlns:D="DAV:"><D:prop>`+strings.Repeat(`<D:getetag/>`, 20)+`</D:prop></D:propfind>`)
}

// TestOffloadRefuses checks that work the pool cannot take up is refused,
// with the config's hold given back: when the queue is full, and when it
// waited past the timeout.
func TestOffloadRefuses(t *testing.T) {
	pool := filepool.New(1, 1, 50*time.Millisecond)
	var held atomic.Int32
	graph := holder{&held}
	st := &share{}
	run := offload(pool, graph, st)
	release := make(chan struct{})
	started := make(chan struct{})
	run(func(err error) {
		if err != nil {
			t.Errorf("first work refused: %v", err)
		}
		close(started)
		<-release
	})
	<-started
	expired := make(chan error, 1)
	run(func(err error) { expired <- err })
	full := make(chan error, 1)
	run(func(err error) { full <- err })
	if err := <-full; !errors.Is(err, errPoolFull) {
		t.Fatalf("with the queue full: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	select {
	case err := <-expired:
		if !errors.Is(err, errPoolTimeout) {
			t.Fatalf("past the timeout: %v", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("the queued work was never answered")
	}
	if n := st.overloaded.Load(); n != 2 {
		t.Fatalf("overloaded %d, want 2", n)
	}
	deadline := time.Now().Add(testTimeout)
	for held.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d holds on the config left", held.Load())
		}
		time.Sleep(time.Millisecond)
	}
}

type holder struct{ n *atomic.Int32 }

func (h holder) Retain()  { h.n.Add(1) }
func (h holder) Release() { h.n.Add(-1) }
