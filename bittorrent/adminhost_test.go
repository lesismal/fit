package bittorrent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lesismal/fib"

	"github.com/lesismal/fit/admin"
	"github.com/lesismal/fit/app/console"
	"github.com/lesismal/fit/config"
	_ "github.com/lesismal/fit/handler/respond"
	"github.com/lesismal/fit/listener"
	"github.com/lesismal/fit/runtime"
)

// The tests of the endpoints the package adds to the Admin API run them in
// a real Admin API, and in a console in front of it, as fit serves them.

// doc is a config with one listener on a free port, answering body.
func doc(body string) string {
	return `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "routes": [{"handler": {"module": "respond", "params": {"body": "` + body + `"}}}]}`
}

// testEngine returns a running fib engine, stopped when t ends.
func testEngine(t *testing.T) *fib.Engine {
	t.Helper()
	return startEngine(t)
}

// fixture is a running server with its Configs and Admin API.
type fixture struct {
	configs *admin.Configs
	api     string // the Admin API's base URL
	client  *http.Client
}

// startEnv runs doc with the Admin API a, on a free loopback port when it
// has none, env compiling the configs.
func startEnv(t *testing.T, doc string, a *config.Admin, env runtime.Env) *fixture {
	t.Helper()
	data := []byte(doc)
	c, err := config.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	g, err := runtime.Compile(c, env)
	if err != nil {
		t.Fatal(err)
	}
	rt := new(runtime.Runtime)
	rt.Swap(g)
	s, err := listener.Start(rt)
	if err != nil {
		t.Fatal(err)
	}
	if a.Address == "" {
		a.Address = "127.0.0.1:0"
	}
	f := &fixture{configs: admin.NewConfigs(rt, s, env, c, data, admin.SourceFile, a.HistoryLen()),
		client: &http.Client{Timeout: 10 * time.Second}}
	srv, err := admin.Start(a, f.configs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Shutdown(context.Background())
		_ = s.Close()
		rt.Close()
	})
	f.api = "http://" + srv.Addr().String()
	return f
}

func (f *fixture) do(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := f.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func (f *fixture) get(t *testing.T, path string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", f.api+path, nil)
	return f.do(t, req)
}

// consoleFixture is a console in front of a fixture's Configs, with the
// lines it logged.
type consoleFixture struct {
	*fixture
	console *admin.Console
	url     string

	mu   sync.Mutex
	logs []string
}

func (f *consoleFixture) logged(want string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.logs {
		if strings.Contains(l, want) {
			return true
		}
	}
	return false
}

// logLines is a copy of the logs so far.
func (f *consoleFixture) logLines() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.logs)
}

// browser is a client with cookies, as a browser on the console's pages is.
type browser struct {
	t    *testing.T
	f    *consoleFixture
	c    *http.Client
	csrf string
}

func (f *consoleFixture) browser(t *testing.T) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, f: f, c: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (b *browser) do(method, path, body string, header ...string) (int, string, http.Header) {
	b.t.Helper()
	req, _ := http.NewRequest(method, b.f.url+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.csrf != "" {
		req.Header.Set(console.CSRFHeader, b.csrf)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data), resp.Header
}

func (b *browser) login(user, password string) int {
	b.t.Helper()
	code, body, _ := b.do("POST", "/api/login", `{"username": "`+user+`", "password": "`+password+`"}`)
	if code == http.StatusOK {
		var s struct{ CSRF string }
		_ = json.Unmarshal([]byte(body), &s)
		b.csrf = s.CSRF
	}
	return code
}
