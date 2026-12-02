package cache

import (
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/config"
	_ "github.com/lesismal/fit/handler/respond"
	"github.com/lesismal/fit/listener"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/runtime"
)

// testHost is the module.AdminHost of the tests: only the body limit.
type testHost struct{}

func (testHost) Engine() *fib.Engine              { return nil }
func (testHost) MaxBody() int64                   { return 1 << 20 }
func (testHost) Config() *config.Config           { return nil }
func (testHost) Closing() <-chan struct{}         { return nil }
func (testHost) Audit(string, string, any, error) {}

// adminMux serves the endpoints the package registered, as the Admin API
// does.
func adminMux(t *testing.T) *stdhttp.ServeMux {
	t.Helper()
	mux := stdhttp.NewServeMux()
	var caps []string
	for _, ext := range module.AdminExtensions() {
		caps = append(caps, ext.Capability)
		if ext.Capability == Capability {
			for _, ep := range ext.Endpoints {
				mux.Handle(ep.Pattern, ep.Handle(testHost{}))
			}
		}
	}
	if !slices.Contains(caps, Capability) || !slices.Contains(caps, CapabilityPrefix) {
		t.Fatalf("the capabilities registered: %v", caps)
	}
	return mux
}

// TestCachePurge purges a response a cache zone keeps through the Admin
// API, by URL and by tag, and reads what the zones keep.
func TestCachePurge(t *testing.T) {
	c, err := config.Load([]byte(`{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "routes": [{"middleware": [{"module": "cache", "params": {"zone": "admin"}}],
    "handler": {"module": "respond", "params": {"body": "x", "headers": {"Cache-Control": "max-age=60", "Cache-Tag": "t"}}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	g, err := runtime.Compile(c, runtime.Env{})
	if err != nil {
		t.Fatal(err)
	}
	rt := new(runtime.Runtime)
	rt.Swap(g)
	s, err := listener.Start(rt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.Close()
		rt.Close()
	})
	site := "http://" + s.Addrs()[0].Addr.String()
	client := &stdhttp.Client{Timeout: 10 * time.Second}
	mux := adminMux(t)
	fetch := func(path string) string {
		resp, err := client.Get(site + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header.Get("Cache-Status")
	}
	do := func(req *stdhttp.Request) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		body, _ := io.ReadAll(rec.Body)
		return rec.Code, string(body)
	}
	purge := func(body string) (int, string) {
		req := httptest.NewRequest("POST", "/cache/purge", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return do(req)
	}
	fetch("/a")
	fetch("/b")
	if _, got := do(httptest.NewRequest("GET", "/cache", nil)); !strings.Contains(got, `"zone":"admin","keys":2`) {
		t.Errorf("GET /cache: %s", got)
	}
	if status, got := purge(`{"zone": "admin", "urls": ["` + site + `/a"]}`); status != 200 || got != `{"purged":1}`+"\n" {
		t.Errorf("by URL: %d %s", status, got)
	}
	if cs := fetch("/a"); !strings.HasPrefix(cs, "fit; fwd=uri-miss") {
		t.Errorf("/a after its purge: %q", cs)
	}
	if cs := fetch("/b"); !strings.HasPrefix(cs, "fit; hit") {
		t.Errorf("/b: %q", cs)
	}
	if status, got := purge(`{"tags": ["t"]}`); status != 200 || got != `{"purged":2}`+"\n" {
		t.Errorf("by tag: %d %s", status, got)
	}
	fetch("/img/a")
	fetch("/img/b")
	fetch("/other")
	if status, got := purge(`{"zone": "admin", "prefixes": ["` + site + `/img/"]}`); status != 200 || got != `{"purged":2}`+"\n" {
		t.Errorf("by prefix: %d %s", status, got)
	}
	if cs := fetch("/other"); !strings.HasPrefix(cs, "fit; hit") {
		t.Errorf("/other after the purge of /img/: %q", cs)
	}
	for body, want := range map[string]int{
		`{"zone": "nothing", "all": true}`: 404,
		`{"zone": "admin"}`:                400,
		`{"urls": ["/relative"]}`:          400,
		`{"prefixes": ["img/"]}`:           400,
		`not json`:                         400,
	} {
		if status, got := purge(body); status != want {
			t.Errorf("%s: %d %s, want %d", body, status, got, want)
		}
	}
	req := httptest.NewRequest("POST", "/cache/purge", strings.NewReader(`{"all": true}`))
	req.Header.Set("Content-Type", "text/plain")
	if status, got := do(req); status != 415 || !strings.Contains(got, "application/json") {
		t.Errorf("a body not JSON: %d %s", status, got)
	}
}

// findDifference returns the difference whose ID is id, or nil.
func findDifference(diffs []module.DriftDifference, id string) *module.DriftDifference {
	for i := range diffs {
		if diffs[i].ID == id {
			return &diffs[i]
		}
	}
	return nil
}

func loadConfig(t *testing.T, doc string) *config.Config {
	t.Helper()
	c, err := config.Load([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestCheckZones checks the cache rule: a zone a route uses and no pool
// holds is drift, and a zone kept with no use is info.
func TestCheckZones(t *testing.T) {
	c := loadConfig(t, `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "routes": [{"middleware": [{"module": "cache", "params": {"zone": "i121-kept"}}],
    "handler": {"module": "respond", "params": {"body": "x"}}}]}`)
	d := findDifference(checkZones(c, nil), "cache:zone:i121-kept:missing")
	if d == nil || d.Kind != module.DriftKind || d.Category != "cache" || d.Config != "i121-kept" || d.Reapply != "apply the config again to open the zone" {
		t.Errorf("a zone no route has: %+v", d)
	}
	for _, d := range checkZones(c, []ZoneStats{{Zone: "i121-kept", Keys: 2, Bytes: 100}}) {
		if d.Kind == module.DriftKind {
			t.Errorf("a zone that is open drifts: %+v", d)
		}
	}
	c = loadConfig(t, `{"listeners": [{"name": "web", "address": "127.0.0.1:0"}]}`)
	d = findDifference(checkZones(c, []ZoneStats{{Zone: "kept", Keys: 2, Bytes: 100, DiskEntries: 3, DiskBytes: 400}}), "cache:zone:kept:kept")
	if d == nil || d.Kind != module.InfoKind || d.Reapply != "" {
		t.Fatalf("a kept zone: %+v", d)
	}
	if states, ok := d.Running.(zoneState); !ok || states.Keys != 2 || states.Bytes != 100 || states.DiskEntries != 3 || states.DiskBytes != 400 {
		t.Errorf("what the zone keeps: %+v", d.Running)
	}
	// The registered check reads the zones kept now.
	checks := module.DriftChecks()
	if len(checks) != 1 || !reflect.DeepEqual(checks[0](c), checkZones(c, Zones())) {
		t.Errorf("the drift checks registered: %d", len(checks))
	}
}

// TestZoneOf: a cache middleware's zone is its zone param, or default when
// the param is empty or not a name.
func TestZoneOf(t *testing.T) {
	for _, c := range []struct{ params, want string }{
		{`{"zone": "pages"}`, "pages"},
		{`{"zone": ""}`, "default"},
		{`{"zone": 5}`, "default"},
		{`{}`, "default"},
	} {
		v, err := config.ParseValue([]byte(c.params), "")
		if err != nil {
			t.Fatal(err)
		}
		if got := zoneOf(config.ModuleRef{Module: "cache", Params: v}); got != c.want {
			t.Errorf("the zone of %s: %q, want %q", c.params, got, c.want)
		}
	}
}
