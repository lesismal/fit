package webdav

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	stdhttp "net/http"

	fib "github.com/lesismal/fib"

	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/observe"
)

// adminHandler returns what serves pattern among the endpoints the package
// registered, for the fit of no engine, as the tests' handlers are.
func adminHandler(t *testing.T, pattern string) stdhttp.Handler {
	t.Helper()
	mux := stdhttp.NewServeMux()
	found := false
	for _, ext := range module.AdminExtensions() {
		if ext.Capability != "webdav" {
			continue
		}
		for _, ep := range ext.Endpoints {
			mux.Handle(ep.Pattern, ep.Handler(nil))
			found = found || ep.Pattern == pattern
		}
	}
	if !found {
		t.Fatalf("no endpoint %s", pattern)
	}
	return mux
}

func adminDo(t *testing.T, method, target string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	adminHandler(t, "GET /webdav").ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	body, _ := io.ReadAll(rec.Body)
	return rec.Code, string(body)
}

// TestShareAcrossReload checks that a root's locks outlive the config that
// took them while another serves the root, as across a reload, and that
// the share goes with the last config.
func TestShareAcrossReload(t *testing.T) {
	root := t.TempDir()
	old, err := load(t, `{"root": `+quote(root)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, old)
	c.expect(201, "PUT", "/f.txt", nil, "a")
	resp, _ := c.expect(200, "LOCK", "/f.txt", nil, lockBody)
	token := lockToken(t, resp.Header.Get("Lock-Token"))

	next, err := load(t, `{"root": `+quote(root)+`, "max_locks": 5, "max_lock_timeout": "1h"}`)
	if err != nil {
		t.Fatal(err)
	}
	old.Cleanup()
	c2 := serve(t, next)
	c2.expect(423, "PUT", "/f.txt", nil, "b")
	c2.expect(204, "PUT", "/f.txt", map[string]string{"If": "(<" + token + ">)"}, "b")
	locks, _ := Locks(nil, root)
	if len(locks) != 1 || locks[0].Token != token || locks[0].Path != "/f.txt" || locks[0].Depth != "infinity" || locks[0].Scope != "exclusive" {
		t.Fatalf("locks %+v", locks)
	}
	var stats []ShareStats
	for _, s := range Shares(nil) {
		if s.Root == root {
			stats = append(stats, s)
		}
	}
	if len(stats) != 1 || stats[0].Handlers != 1 || stats[0].MaxLocks != 5 || stats[0].Locks != 1 {
		t.Fatalf("shares %+v", stats)
	}
	next.Cleanup()
	if locks, _ := Locks(nil, root); len(locks) != 0 {
		t.Fatalf("locks left with no config: %+v", locks)
	}
}

// TestAdminEndpoints checks GET /webdav, GET /webdav/locks and DELETE
// /webdav/locks/{token}, and the counters they report.
func TestAdminEndpoints(t *testing.T) {
	root := t.TempDir()
	w, err := load(t, `{"root": `+quote(root)+`, "max_upload_bytes": 100}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(201, "PUT", "/f.txt", user("alice"), "hello")
	c.expect(200, "GET", "/f.txt", nil, "")
	c.expect(413, "PUT", "/g.txt", nil, strings.Repeat("x", 200))
	resp, _ := c.expect(200, "LOCK", "/f.txt", user("alice"), lockBody)
	token := lockToken(t, resp.Header.Get("Lock-Token"))

	code, body := adminDo(t, "GET", "/webdav")
	var shares []ShareStats
	if err := json.Unmarshal([]byte(body), &shares); code != 200 || err != nil {
		t.Fatalf("GET /webdav: %d %s", code, body)
	}
	var s *ShareStats
	for i := range shares {
		if shares[i].Root == root {
			s = &shares[i]
		}
	}
	if s == nil || s.Requests["PUT"] != 2 || s.Requests["GET"] != 1 || s.Requests["LOCK"] != 1 ||
		s.UploadedBytes != 5 || s.DownloadedBytes != 5 || s.Puts != 1 || s.Locks != 1 {
		t.Fatalf("share %+v", s)
	}

	code, body = adminDo(t, "GET", "/webdav/locks?root="+root)
	var locks []LockInfo
	if err := json.Unmarshal([]byte(body), &locks); code != 200 || err != nil || len(locks) != 1 || locks[0].Principal != "alice" || locks[0].Expires == nil {
		t.Fatalf("GET /webdav/locks: %d %s", code, body)
	}
	if code, _ := adminDo(t, "DELETE", "/webdav/locks/"+token); code != 204 {
		t.Fatalf("DELETE: %d", code)
	}
	if code, _ := adminDo(t, "DELETE", "/webdav/locks/"+token); code != 404 {
		t.Fatalf("DELETE again: %d", code)
	}
	c.expect(204, "PUT", "/f.txt", nil, "free again")

	tw := &observe.TextWriter{}
	WriteMetrics(tw, nil)
	text := string(tw.B)
	for _, want := range []string{
		`fit_webdav_requests_total{root="` + root + `",method="PUT"} 3`,
		`fit_webdav_bytes_total{root="` + root + `",direction="download"} 5`,
		`fit_webdav_puts_total{root="` + root + `",result="ok"} 2`,
		`fit_webdav_locks{root="` + root + `"} 0`,
		`fit_webdav_overloaded_total{root="` + root + `"} 0`,
		`fit_webdav_pool_queued{disk_io_timeout="30s"} 0`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics lack %s:\n%s", want, text)
		}
	}
}

// TestLocksListing checks the locks listed, by path, with their depth and
// scope; the requests of a method not counted apart; and the shares of an
// engine with none.
func TestLocksListing(t *testing.T) {
	root := t.TempDir()
	w, err := load(t, `{"root": `+quote(root)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, w)
	c.expect(201, "PUT", "/b.txt", nil, "b")
	c.expect(201, "PUT", "/a.txt", nil, "a")
	c.expect(200, "LOCK", "/b.txt", nil, lockBody)
	c.expect(200, "LOCK", "/a.txt", map[string]string{"Depth": "0"}, strings.Replace(lockBody, "exclusive", "shared", 1))
	c.do("REPORT", "/a.txt", nil, "")
	c.expect(409, "PUT", "/no/such/dir.txt", nil, "x")
	other := t.TempDir()
	w2, err := load(t, `{"root": `+quote(other)+`}`)
	if err != nil {
		t.Fatal(err)
	}
	c2 := serve(t, w2)
	c2.expect(201, "PUT", "/z.txt", nil, "z")
	c2.expect(200, "LOCK", "/z.txt", nil, lockBody)
	if all, err := Locks(nil, ""); err != nil || len(all) != 3 || (all[0].Root < root) != (other < root) {
		t.Fatalf("all locks %+v %v", all, err)
	}
	locks, err := Locks(nil, root)
	if err != nil || len(locks) != 2 {
		t.Fatalf("locks %+v %v", locks, err)
	}
	if a, b := locks[0], locks[1]; a.Path != "/a.txt" || a.Depth != "0" || a.Scope != "shared" || b.Path != "/b.txt" || b.Scope != "exclusive" {
		t.Fatalf("locks %+v", locks)
	}
	for _, s := range Shares(nil) {
		if s.Root == root && s.Requests["other"] != 1 {
			t.Fatalf("requests %+v", s.Requests)
		}
	}

	rec := httptest.NewRecorder()
	listShares(new(fib.Engine)).ServeHTTP(rec, httptest.NewRequest("GET", "/webdav", nil))
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("the shares of an engine with none: %s", body)
	}
	tw := &observe.TextWriter{}
	WriteMetrics(tw, new(fib.Engine))
	if len(tw.B) != 0 {
		t.Fatalf("metrics of an engine with none: %s", tw.B)
	}
}
