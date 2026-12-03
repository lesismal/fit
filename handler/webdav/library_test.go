package webdav

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/medialib"
	"github.com/lesismal/fit/module"
)

// copyTree copies the directory src to a new one and returns it.
func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// testLibrary is the library films of roots on an engine of its own, as the
// role media_library applies it, scanned once.
type testLibrary struct {
	engine *fib.Engine
	conf   []config.MediaLibrary
	lib    *medialib.Library
}

func newTestLibrary(t *testing.T, extra string, roots ...string) *testLibrary {
	t.Helper()
	list := make([]string, len(roots))
	for i, r := range roots {
		list[i] = quote(r)
	}
	c, err := config.Load([]byte(`{"listeners": [{"name": "web", "address": "127.0.0.1:0"}],
  "media_library": [{"name": "films", "roots": [` + strings.Join(list, ", ") + `]` + extra + `}]}`))
	if err != nil {
		t.Fatal(err)
	}
	tl := &testLibrary{engine: new(fib.Engine), conf: c.MediaLibrary}
	if err := medialib.Apply(tl.engine, tl.conf, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { medialib.Remove(tl.engine) })
	tl.lib = medialib.Lookup(tl.engine, "films")
	tl.waitScans(t, 1)
	return tl
}

// waitScans waits until the library has ended n scans in all.
func (tl *testLibrary) waitScans(t *testing.T, n uint64) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for st := tl.lib.Status(); st.Scans < n || st.Scanning; st = tl.lib.Status() {
		if time.Now().After(deadline) {
			t.Fatalf("%d scans, want %d: %+v", st.Scans, n, st)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// rescan scans the library again and waits for it.
func (tl *testLibrary) rescan(t *testing.T) {
	t.Helper()
	tl.waitScans(t, tl.lib.Status().Scans)
	n := tl.lib.Status().Scans
	tl.lib.Rescan()
	tl.waitScans(t, n+1)
}

// loadWith provisions a webdav handler of params with the library's config
// and engine.
func (tl *testLibrary) load(t *testing.T, params string) (*WebDAV, error) {
	t.Helper()
	v, err := config.ParseValue([]byte(`{"module": "webdav", "params": `+params+`}`), "handler")
	if err != nil {
		t.Fatal(err)
	}
	var ref config.ModuleRef
	if err := v.Decode(&ref); err != nil {
		t.Fatal(err)
	}
	m, err := module.Load(module.Handlers, ref, &module.Env{Engine: tl.engine, MediaLibrary: tl.conf, RoutePaths: []string{"/media/*"}})
	if err != nil {
		return nil, err
	}
	t.Cleanup(m.(*WebDAV).Cleanup)
	return m.(*WebDAV), nil
}

var hrefRE = regexp.MustCompile(`<D:href>([^<]*)</D:href>`)

// listing returns the hrefs a Depth 1 PROPFIND of target answers with.
func listing(t *testing.T, c *client, target string) []string {
	t.Helper()
	_, body := c.expect(207, "PROPFIND", target, map[string]string{"Depth": "1"}, "")
	var out []string
	for _, m := range hrefRE.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return out
}

// TestLibraryView serves a media library over WebDAV and checks the tree:
// the files of the items that can be served, the roots merged, no sidecar,
// no file the catalog lacks; reads with Range and the ETag PROPFIND gives;
// every change refused; a file changed since the scan answered 404, and the
// tree following each scan.
func TestLibraryView(t *testing.T) {
	root := copyTree(t, "../../medialib/testdata/lib")
	extra := t.TempDir()
	clip, err := os.ReadFile(filepath.Join(root, "clips", "late.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(extra, "more"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(extra, "more", "x.mp4"), clip, 0o644); err != nil {
		t.Fatal(err)
	}
	tl := newTestLibrary(t, "", root, extra)
	w, err := tl.load(t, `{"library": "films"}`)
	if err != nil {
		t.Fatal(err)
	}
	if w.AuthenticationAdvised() != "" {
		t.Fatal("a library view is read-only, wanting no authentication")
	}
	c := serve(t, asUser(w))

	if got := listing(t, c, "/media/"); !slices.Equal(got, []string{"/media/", "/media/clips/", "/media/films/", "/media/more/"}) {
		t.Fatalf("root: %v", got)
	}
	films := listing(t, c, "/media/films/")
	for _, want := range []string{"/media/films/bbb.mp4", "/media/films/bbb.360p.mp4", "/media/films/bbb.audio-fr.m4a",
		"/media/films/bbb.jpg", "/media/films/bbb.en.srt", "/media/films/sintel-hd.mp4", "/media/films/subs/"} {
		if !slices.Contains(films, want) {
			t.Errorf("films lacks %s: %v", want, films)
		}
	}
	if slices.Contains(films, "/media/films/sintel.json") {
		t.Errorf("films lists the sidecar: %v", films)
	}
	for _, p := range []string{"/media/notes.txt", "/media/broken.mp4", "/media/films/sintel.json", "/media/nothing"} {
		c.expect(404, "GET", p, nil, "")
	}

	data, err := os.ReadFile(filepath.Join(root, "films", "bbb.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	resp, body := c.expect(200, "GET", "/media/films/bbb.mp4", nil, "")
	if body != string(data) || resp.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("GET: %d bytes, %s", len(body), resp.Header.Get("Content-Type"))
	}
	etag := resp.Header.Get("Etag")
	_, prop := c.expect(207, "PROPFIND", "/media/films/bbb.mp4", map[string]string{"Depth": "0"}, "")
	if etag == "" || !strings.Contains(prop, "<D:getetag>"+strings.ReplaceAll(etag, `"`, "&#34;")+"</D:getetag>") {
		t.Fatalf("ETag %q not in PROPFIND: %s", etag, prop)
	}
	c.expect(304, "GET", "/media/films/bbb.mp4", map[string]string{"If-None-Match": etag}, "")
	if _, part := c.expect(206, "GET", "/media/films/bbb.mp4", map[string]string{"Range": "bytes=10-19"}, ""); part != string(data[10:20]) {
		t.Fatalf("range: %q", part)
	}
	if _, more := c.expect(200, "GET", "/media/more/x.mp4", nil, ""); more != string(clip) {
		t.Fatal("the second root's file")
	}

	resp, _ = c.expect(200, "OPTIONS", "/media/films/bbb.mp4", nil, "")
	if dav := resp.Header.Get("Dav"); dav != "1" {
		t.Fatalf("DAV %q", dav)
	}
	for _, m := range []string{"PUT", "DELETE", "MKCOL", "PROPPATCH", "LOCK", "UNLOCK"} {
		c.expect(405, m, "/media/films/bbb.mp4", nil, "x")
	}
	c.expect(405, "MOVE", "/media/films/bbb.mp4", map[string]string{"Destination": "/media/films/y.mp4"}, "")

	// A file changed since the scan is not served; the next scan has it.
	poster := filepath.Join(root, "films", "bbb.jpg")
	if err := os.WriteFile(poster, []byte("a new poster"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.expect(404, "GET", "/media/films/bbb.jpg", nil, "")
	tl.rescan(t)
	if _, got := c.expect(200, "GET", "/media/films/bbb.jpg", nil, ""); got != "a new poster" {
		t.Fatalf("poster after the scan: %q", got)
	}
	// A file removed leaves the tree with the next scan.
	if err := os.RemoveAll(filepath.Join(extra, "more")); err != nil {
		t.Fatal(err)
	}
	tl.rescan(t)
	if got := listing(t, c, "/media/"); slices.Contains(got, "/media/more/") {
		t.Fatalf("root after removal: %v", got)
	}
	c.expect(404, "GET", "/media/more/x.mp4", nil, "")
}

// TestLibraryNotReady checks that a library the role has not applied yet is
// answered 503 with Retry-After.
func TestLibraryNotReady(t *testing.T) {
	tl := newTestLibrary(t, "", copyTree(t, "../../medialib/testdata/lib"))
	medialib.Remove(tl.engine)
	w, err := tl.load(t, `{"library": "films"}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	resp, _ := c.expect(503, "PROPFIND", "/media/", map[string]string{"Depth": "1"}, "")
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
}

// TestLibraryPoolBusy holds the library's file pool, as a hung disk would,
// and checks that a read is answered 503 within file_timeout, and at once
// when the queue is full, while the files are served again once the pool
// is free.
func TestLibraryPoolBusy(t *testing.T) {
	tl := newTestLibrary(t, `, "file_workers": 1, "file_queue": 1, "file_timeout": "200ms"`, copyTree(t, "../../medialib/testdata/lib"))
	w, err := tl.load(t, `{"library": "films"}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(200, "GET", "/media/films/bbb.jpg", nil, "")

	hold := make(chan struct{})
	held := make(chan struct{})
	if !tl.lib.Submit(func() { close(held); <-hold }, nil) {
		t.Fatal("the pool refused the holding job")
	}
	<-held
	start := time.Now()
	resp, _ := c.expect(503, "GET", "/media/films/bbb.jpg", nil, "")
	if d := time.Since(start); d > 5*time.Second || resp.Header.Get("Retry-After") == "" {
		t.Fatalf("answered after %v, Retry-After %q", d, resp.Header.Get("Retry-After"))
	}
	if !tl.lib.Submit(func() {}, nil) {
		t.Fatal("the queue refused")
	}
	c.expect(503, "PROPFIND", "/media/films/", map[string]string{"Depth": "1"}, "")
	close(hold)
	deadline := time.Now().Add(testTimeout)
	for {
		resp, _ := c.do("GET", "/media/films/bbb.jpg", nil, "")
		if resp.StatusCode == 200 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after the pool is free: %d", resp.StatusCode)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n := Shares(nil); len(n) != 0 {
		// Shares are by engine: the test's handler is under tl.engine.
		t.Fatalf("shares of the nil engine: %+v", n)
	}
	if st := Shares(tl.engine); len(st) != 1 || st[0].Root != "library:films" || st[0].Overloaded < 2 {
		t.Fatalf("shares: %+v", st)
	}
}

// TestLibraryParams checks the params a library view refuses.
func TestLibraryParams(t *testing.T) {
	tl := newTestLibrary(t, "", copyTree(t, "../../medialib/testdata/lib"))
	for _, tc := range []struct{ params, want string }{
		{`{"library": "nope"}`, "no media_library"},
		{`{"library": "films", "root": "/tmp"}`, "root"},
		{`{"library": "films", "user_dirs": true}`, "user_dirs"},
		{`{"library": "films", "write_users": ["a"]}`, "write_users"},
		{`{"library": "films", "max_upload_bytes": 5}`, "max_upload_bytes"},
		{`{"library": "films", "disk_io_timeout": "1s"}`, "disk_io_timeout"},
		{`{"library": "films", "prefix": "media"}`, "does not start with /"},
		{`{}`, "set root"},
	} {
		_, err := tl.load(t, tc.params)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error about %q", tc.params, err, tc.want)
		}
	}
}
