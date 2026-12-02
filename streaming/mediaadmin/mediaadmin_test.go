package mediaadmin

import (
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lesismal/fib"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/handler/mediatokens"
	"github.com/lesismal/fit/medialib"
	"github.com/lesismal/fit/module"
)

// The media pages' endpoints and the console's routes, under the media
// capability. Package admin's tests serve them (admin/media_test.go and the
// rest).
func TestRegistered(t *testing.T) {
	found := false
	for _, ext := range module.AdminExtensions() {
		if ext.Capability == Capability {
			found = len(ext.Endpoints) == 28
		}
	}
	if !found {
		t.Error("the media endpoints are not registered")
	}
	found = false
	for _, ext := range module.ConsoleExtensions() {
		found = found || ext.Name == Capability
	}
	if !found {
		t.Error("the media console routes are not registered")
	}
	if defaultMaxTTL != mediatokens.DefaultMaxTTL {
		t.Errorf("defaultMaxTTL %s, media_tokens' %s", defaultMaxTTL, mediatokens.DefaultMaxTTL)
	}
}

// The hosts and origins of URLs: a listener's own host, or the console's
// Host when it listens on every address, checked strictly.
func TestMediaOrigins(t *testing.T) {
	for in, want := range map[string]string{
		"example.com:9400": "example.com", "[::1]:9400": "::1", "10.0.0.1": "10.0.0.1", "::1": "::1", "fe80::1": "fe80::1",
		"": "", "a b": "", "evil.example\r\nX: y": "", "[::1": "", "[]:80": "", "0.0.0.0:80": "", "[::]:80": "", "a:b:c": "",
		"x[y]": "", strings.Repeat("a", 300): "", strings.Repeat("a", 254) + ":1": "",
	} {
		if got := hostOf(in); got != want {
			t.Errorf("hostOf(%q) = %q, want %q", in, got, want)
		}
	}
	wild := &mediaListener{scheme: "http", port: "9401"}
	for host, want := range map[string]string{"media.example:9400": "http://media.example:9401", "[2001:db8::1]:9400": "http://[2001:db8::1]:9401", "bad host": "http://127.0.0.1:9401"} {
		if got := wild.origin(host); got != want {
			t.Errorf("origin for %q: %s, want %s", host, got, want)
		}
	}
	own := &mediaListener{scheme: "https", host: "::1", port: "8443"}
	if got := own.origin("media.example"); got != "https://[::1]:8443" {
		t.Errorf("a listener's own host: %s", got)
	}
	v := &mediaView{listeners: []*mediaListener{{name: "a"}, {name: "b"}}}
	if v.listenerFor(nil).name != "a" || v.listenerFor([]string{"b"}).name != "b" || v.listenerFor([]string{"c"}) != nil {
		t.Error("listenerFor")
	}
}

// host is an Admin API's host of cfg that tells no listeners, and
// listenersHost one that does.
type host struct {
	cfg *config.Config
}

func (h host) Engine() *fib.Engine                        { return nil }
func (h host) MaxBody() int64                             { return 1 << 20 }
func (h host) Config() *config.Config                     { return h.cfg }
func (h host) Closing() <-chan struct{}                   { return nil }
func (h host) Audit(user, op string, args any, err error) {}

type listenersHost struct {
	host
	ls      []module.AdminListener
	version uint64
}

func (h listenersHost) Listeners() []module.AdminListener { return h.ls }
func (h listenersHost) GraphVersion() uint64              { return h.version }

// The listeners and routes the media pages read: those serving HTTP, on
// the port they are bound to; the vod, hls and media_tokens routes' params.
func TestView(t *testing.T) {
	cfg, err := config.Load([]byte(`{"listeners": [{"name": "w", "address": ":0"}], "media_library": [{"name": "films", "roots": ["/tmp"]}],
		"routes": [
			{"name": "v", "handler": {"module": "vod", "params": {"library": "films", "auth": "p", "cors": "*"}}},
			{"handler": {"module": "hls", "params": {"prefix": "/live"}}},
			{"name": "t", "handler": {"module": "media_tokens", "params": {"auth": "p", "url_base": "https://m.example/", "max_ttl": "1h"}}},
			{"handler": {"module": "media_tokens", "params": {"auth": "q"}}},
			{"handler": {"module": "respond", "params": {"status": 204}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	// A host that tells no listeners.
	v := viewOf(host{cfg})
	if len(v.listeners) != 0 || len(v.routes) != 2 || len(v.tokens) != 2 || graphVersion(host{cfg}) != 0 {
		t.Fatalf("%+v", v)
	}
	if r := v.routes[0]; r.name != "v" || r.prefix != "/vod/films/" || r.auth != "p" || r.cors != "*" || r.library != "films" || r.listener != nil {
		t.Errorf("vod: %+v", r)
	}
	if r := v.routes[1]; r.name != "#2" || r.prefix != "/live/" || r.module != "hls" {
		t.Errorf("hls: %+v", r)
	}
	if tr := v.tokens[0]; tr.name != "t" || tr.urlBase != "https://m.example" || tr.maxTTL.String() != "1h0m0s" || tr.urlPrefixes == nil {
		t.Errorf("media_tokens: %+v", tr)
	}
	if tr := v.tokens[1]; tr.maxTTL != defaultMaxTTL {
		t.Errorf("media_tokens' default max_ttl: %+v", tr)
	}

	bound := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9401}
	lh := listenersHost{host: host{cfg}, version: 7, ls: []module.AdminListener{
		{Name: "redirect", Address: ":80", Redirect: true},
		{Name: "h3", Address: ":443", Protocols: []string{"h3"}},
		{Name: "w", Address: "127.0.0.1:0", Bound: bound, Protocols: []string{"h2"}},
		{Name: "s", Address: ":8443", TLS: true},
	}}
	v = viewOf(lh)
	if len(v.listeners) != 2 || graphVersion(lh) != 7 {
		t.Fatalf("%+v", v.listeners)
	}
	if l := v.listeners[0]; l.name != "w" || l.scheme != "http" || l.host != "127.0.0.1" || l.port != "9401" {
		t.Errorf("w: %+v", l)
	}
	if l := v.listeners[1]; l.name != "s" || l.scheme != "https" || l.host != "" || l.port != "8443" {
		t.Errorf("s: %+v", l)
	}
	if o := loadOrigins(lh, 7); o.version != 7 || len(o.listeners) != 1 || o.listeners[0].name != "w" {
		t.Errorf("origins: %+v", o)
	}
	// The console's sources: the origins as read, for the Host asked.
	add := newConsole(lh)
	r := httptest.NewRequest("GET", "/", nil)
	if got := add.Sources(r); len(got) != 1 || got[0] != "http://127.0.0.1:9401" {
		t.Errorf("sources: %v", got)
	}
	if !add.StreamBody("PATCH", "/media/library/a/uploads/b") || add.StreamBody("POST", "/media/library/a/uploads/b") {
		t.Error("StreamBody")
	}
}

// The paths of an upload's PATCH.
func TestUploadPath(t *testing.T) {
	if name, id, ok := uploadPath("/media/library/a/uploads/b"); !ok || name != "a" || id != "b" {
		t.Errorf("%q %q %v", name, id, ok)
	}
	for _, p := range []string{"/media/library/x", "/media/library//uploads/x", "/media/library/a/uploads/", "/media/library/a/uploads/b/c", "/other"} {
		if _, _, ok := uploadPath(p); ok {
			t.Errorf("uploadPath(%q)", p)
		}
	}
}

// TestFileStatus: what each error of a change answers.
func TestFileStatus(t *testing.T) {
	for err, want := range map[error]int{
		medialib.ErrNoItem: 404, medialib.ErrNoUpload: 404, medialib.ErrNoUploads: 404, medialib.ErrRemoved: 404,
		medialib.ErrBadPath: 400, medialib.ErrNotMedia: 400, medialib.ErrUploadSize: 400, medialib.ErrNoChange: 400, medialib.ErrBadSidecar: 400,
		medialib.ErrOutside: 403, medialib.ErrExists: 409, medialib.ErrChanged: 409, medialib.ErrOffset: 409, medialib.ErrUploadBusy: 409,
		medialib.ErrTooLarge: 413, medialib.ErrTooMany: 429, medialib.ErrBusy: 503, medialib.ErrNoSpace: 507, io.EOF: 500,
	} {
		if got := fileStatus(fmt.Errorf("x: %w", err)); got != want {
			t.Errorf("%v: %d, want %d", err, got, want)
		}
	}
	for _, err := range []error{medialib.ErrBusy, medialib.ErrUploadBusy} {
		w := httptest.NewRecorder()
		writeFileError(w, err)
		if w.Header().Get("Retry-After") != "1" {
			t.Errorf("%v: no Retry-After", err)
		}
	}
}
