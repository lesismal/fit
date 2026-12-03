package webdav

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	fibhttp "github.com/lesismal/fib/http"
	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/observe"
)

// asUser serves w as an auth middleware in front of it would: the request
// authenticated as the user its X-Test-User header names, when it has one.
func asUser(w *WebDAV) fibhttp.Handler {
	return fibhttp.HandlerFunc(func(c *fibhttp.Context) {
		if u := c.Request.Header.Get("X-Test-User"); u != "" {
			observe.Authenticate(c).User = u
		}
		w.ServeHTTP(c)
	})
}

func user(name string) map[string]string { return map[string]string{"X-Test-User": name} }

func with(h map[string]string, k, v string) map[string]string {
	m := map[string]string{k: v}
	for k, v := range h {
		m[k] = v
	}
	return m
}

const lockBody = `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`

// lockToken takes a LOCK's token from its Lock-Token header.
func lockToken(t *testing.T, h string) string {
	t.Helper()
	if !strings.HasPrefix(h, "<") || !strings.HasSuffix(h, ">") {
		t.Fatalf("Lock-Token %q", h)
	}
	return h[1 : len(h)-1]
}

// TestUserDirs checks that each user is served a directory of their own,
// made on their first request, and reaches nothing of another's, their
// locks included; and that a request with no user, or a user who cannot
// have a directory, is answered 403.
func TestUserDirs(t *testing.T) {
	root := t.TempDir()
	w, err := load(t, `{"root": `+quote(root)+`, "user_dirs": true}`, "/dav", "/dav/*")
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	alice, bob := user("alice"), user("bob")
	c.expect(207, "PROPFIND", "/dav/", with(alice, "Depth", "1"), "")
	if info, err := os.Stat(filepath.Join(root, "alice")); err != nil || !info.IsDir() {
		t.Fatalf("alice's directory: %v, %v", info, err)
	}
	c.expect(201, "PUT", "/dav/f.txt", alice, "alice's")
	c.expect(201, "PUT", "/dav/f.txt", bob, "bob's")
	if _, body := c.expect(200, "GET", "/dav/f.txt", alice, ""); body != "alice's" {
		t.Fatalf("alice reads %q", body)
	}
	if b, err := os.ReadFile(filepath.Join(root, "bob", "f.txt")); err != nil || string(b) != "bob's" {
		t.Fatalf("bob's file on disk: %q, %v", b, err)
	}
	_, body := c.expect(207, "PROPFIND", "/dav/", with(bob, "Depth", "1"), "")
	if !strings.Contains(body, "<D:href>/dav/f.txt</D:href>") || strings.Contains(body, "alice") {
		t.Fatalf("bob's PROPFIND: %s", body)
	}
	c.expect(404, "GET", "/dav/../alice/f.txt", bob, "")
	c.expect(403, "DELETE", "/dav/", bob, "")

	// A lock is its home's: bob neither sees nor can use alice's.
	resp, _ := c.expect(200, "LOCK", "/dav/f.txt", alice, lockBody)
	token := lockToken(t, resp.Header.Get("Lock-Token"))
	c.expect(423, "PUT", "/dav/f.txt", alice, "x")
	c.expect(204, "PUT", "/dav/f.txt", bob, "bob's again")
	if _, body := c.expect(207, "PROPFIND", "/dav/f.txt", with(bob, "Depth", "0"), ""); strings.Contains(body, token) {
		t.Fatalf("bob sees alice's lock: %s", body)
	}
	c.expect(409, "UNLOCK", "/dav/f.txt", with(bob, "Lock-Token", "<"+token+">"), "")
	resp, _ = c.expect(200, "LOCK", "/dav/f.txt", bob, lockBody)
	bobToken := lockToken(t, resp.Header.Get("Lock-Token"))
	c.expect(204, "PUT", "/dav/f.txt", with(alice, "If", "(<"+token+">)"), "x")
	c.expect(412, "PUT", "/dav/f.txt", with(alice, "If", "(<"+bobToken+">)"), "y")
	c.expect(204, "UNLOCK", "/dav/f.txt", with(alice, "Lock-Token", "<"+token+">"), "")
	c.expect(204, "UNLOCK", "/dav/f.txt", with(bob, "Lock-Token", "<"+bobToken+">"), "")

	// No user, or one with no directory to be had.
	c.expect(403, "PROPFIND", "/dav/", map[string]string{"Depth": "0"}, "")
	for _, u := range []string{".x", "a:b", "a\\b", "trail.", "NUL", "con.txt", "a\tb"} {
		c.expect(403, "PROPFIND", "/dav/", with(user(u), "Depth", "0"), "")
	}
	// A user differing from one served only in case would share their
	// directory where names fold case.
	c.expect(403, "GET", "/dav/f.txt", user("Alice"), "")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("root holds %d entries, want alice and bob", len(entries))
	}
}

// TestUserDirsNotADirectory checks that a user whose name is taken by a
// file is answered 500, and the file left.
func TestUserDirsNotADirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "carol"), []byte("c"), 0o666); err != nil {
		t.Fatal(err)
	}
	w, err := load(t, `{"root": `+quote(root)+`, "user_dirs": true}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(500, "PROPFIND", "/", with(user("carol"), "Depth", "0"), "")
	if b, err := os.ReadFile(filepath.Join(root, "carol")); err != nil || string(b) != "c" {
		t.Fatalf("carol's file: %q, %v", b, err)
	}
}

// TestUserLists checks read_only_users and write_users, with user_dirs and
// without.
func TestUserLists(t *testing.T) {
	for _, dirs := range []bool{false, true} {
		root := t.TempDir()
		params := `{"root": ` + quote(root) + `, "write_users": ["alice", "bob"], "read_only_users": ["guest"]`
		if dirs {
			params += `, "user_dirs": true`
		}
		w, err := load(t, params+`}`)
		if err != nil {
			t.Fatal(err)
		}
		c := serve(t, asUser(w))
		c.expect(201, "PUT", "/f.txt", user("alice"), "a")
		bobPut := 204
		if dirs {
			bobPut = 201 // bob's own directory
		}
		c.expect(bobPut, "PUT", "/f.txt", user("bob"), "b")
		for _, u := range []string{"guest", "carol"} {
			resp, _ := c.expect(200, "OPTIONS", "/", user(u), "")
			if got := resp.Header.Get("Dav"); got != "1" {
				t.Fatalf("user_dirs=%v: %s's DAV %q", dirs, u, got)
			}
			c.expect(405, "PUT", "/f.txt", user(u), "x")
			c.expect(405, "LOCK", "/f.txt", user(u), lockBody)
			c.expect(207, "PROPFIND", "/", with(user(u), "Depth", "1"), "")
		}
		if !dirs {
			c.expect(405, "DELETE", "/f.txt", nil, "")
			if _, body := c.expect(200, "GET", "/f.txt", nil, ""); body != "b" {
				t.Fatalf("anonymous GET %q", body)
			}
		}
	}

	// Without write_users, everyone but read_only_users writes.
	w, err := load(t, `{"root": `+quote(t.TempDir())+`, "read_only_users": ["guest"]}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(201, "PUT", "/f.txt", nil, "a")
	c.expect(204, "PUT", "/f.txt", user("carol"), "c")
	c.expect(405, "PUT", "/f.txt", user("guest"), "g")
}

// TestUserListErrors checks that lists that cannot be meant are refused.
func TestUserListErrors(t *testing.T) {
	root := quote(t.TempDir())
	for params, want := range map[string]string{
		`{"root": ` + root + `, "write_users": ["a", ""]}`:                       "write_users[1]: empty user",
		`{"root": ` + root + `, "read_only_users": [""]}`:                        "read_only_users[0]: empty user",
		`{"root": ` + root + `, "write_users": ["a"], "read_only_users": ["a"]}`: `write_users[0]: "a" is in read_only_users too`,
	} {
		if _, err := load(t, params); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q", params, err, want)
		}
	}
}

// TestPrincipal checks that a lock is its user's: another user, with its
// token, can neither unlock it nor write under it.
func TestPrincipal(t *testing.T) {
	w, err := load(t, `{"root": `+quote(t.TempDir())+`}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(201, "PUT", "/f.txt", user("alice"), "a")
	resp, body := c.expect(200, "LOCK", "/f.txt", user("alice"), lockBody)
	if !strings.Contains(body, "lockdiscovery") {
		t.Fatalf("LOCK: %s", body)
	}
	token := lockToken(t, resp.Header.Get("Lock-Token"))
	c.expect(403, "UNLOCK", "/f.txt", with(user("bob"), "Lock-Token", "<"+token+">"), "")
	c.expect(423, "PUT", "/f.txt", with(user("bob"), "If", "(<"+token+">)"), "b")
	c.expect(204, "PUT", "/f.txt", with(user("alice"), "If", "(<"+token+">)"), "a2")
}

// TestAuthenticationAdvised checks why each kind of webdav wants
// authenticating.
func TestAuthenticationAdvised(t *testing.T) {
	root := quote(t.TempDir())
	for params, want := range map[string]string{
		`{"root": ` + root + `}`:                                          "lets anyone",
		`{"root": ` + root + `, "read_only": true}`:                       "",
		`{"root": ` + root + `, "write_users": ["a"]}`:                    "write_users",
		`{"root": ` + root + `, "read_only": true, "user_dirs": true}`:    "user_dirs",
		`{"root": ` + root + `, "read_only_users": ["g"]}`:                "lets anyone",
		`{"root": ` + root + `, "read_only": true, "write_users": ["a"]}`: "",
	} {
		w, err := load(t, params)
		if err != nil {
			t.Fatal(err)
		}
		got := w.AuthenticationAdvised()
		if want == "" && got != "" || !strings.Contains(got, want) {
			t.Fatalf("%s: %q, want %q", params, got, want)
		}
	}
}

// TestScopedLocks checks a home's view of the shared locks directly.
func TestScopedLocks(t *testing.T) {
	ls := fibwebdav.NewMemLS()
	a, b := scopedLocks{ls: ls, home: "/a"}, scopedLocks{ls: ls, home: "/ab"}
	now := time.Now()
	ta, err := a.Create(now, fibwebdav.LockDetails{Root: "/", Duration: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	tb, err := b.Create(now, fibwebdav.LockDetails{Root: "/x", Duration: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if l, err := a.Get(now, ta); err != nil || l.Root != "/" {
		t.Fatalf("a's lock: %+v, %v", l, err)
	}
	if _, err := a.Get(now, tb); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("a gets b's lock: %v", err)
	}
	if got := a.Lookup(now, "/x", true); len(got) != 1 || got[0].Token != ta {
		t.Fatalf("a's lookup: %+v", got)
	}
	if got := b.Lookup(now, "/", true); len(got) != 1 || got[0].Root != "/x" {
		t.Fatalf("b's lookup: %+v", got)
	}
	if _, err := a.Refresh(now, tb, time.Hour); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("a refreshes b's lock: %v", err)
	}
	if err := a.Unlock(now, tb); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("a unlocks b's lock: %v", err)
	}
	if l, err := b.Refresh(now, tb, time.Hour); err != nil || l.Root != "/x" {
		t.Fatalf("b refreshes: %+v, %v", l, err)
	}
	if err := a.Unlock(now, ta); err != nil {
		t.Fatal(err)
	}
}

// TestUserDirsLimits checks a user who would be one past the directories a
// config serves, answered 503 with Retry-After, and one whose directory
// cannot be made, answered 500.
func TestUserDirsLimits(t *testing.T) {
	root := t.TempDir()
	w, err := load(t, `{"root": `+quote(root)+`, "user_dirs": true}`)
	if err != nil {
		t.Fatal(err)
	}
	c := serve(t, asUser(w))
	c.expect(207, "PROPFIND", "/", with(user("dave"), "Depth", "0"), "")
	w.homesMu.Lock()
	for i := len(w.homes); i < maxHomes; i++ {
		w.homes[fmt.Sprintf("filler%d", i)] = &home{}
	}
	w.homesMu.Unlock()
	resp, _ := c.expect(503, "PROPFIND", "/", with(user("erin"), "Depth", "0"), "")
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	c.expect(207, "PROPFIND", "/", with(user("dave"), "Depth", "0"), "")

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	locked := t.TempDir()
	w2, err := load(t, `{"root": `+quote(locked)+`, "user_dirs": true}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	serve(t, asUser(w2)).expect(500, "PROPFIND", "/", with(user("frank"), "Depth", "0"), "")
}

// failRefresh is a LockSystem whose Refresh fails.
type failRefresh struct{ fibwebdav.LockSystem }

func (failRefresh) Refresh(time.Time, string, time.Duration) (fibwebdav.Lock, error) {
	return fibwebdav.Lock{}, fibwebdav.ErrLockSystemUnavailable
}

// TestScopedLocksErrors checks a home's Get of a token no lock has, and a
// Refresh the locks of every home fail.
func TestScopedLocksErrors(t *testing.T) {
	now := time.Now()
	s := scopedLocks{ls: failRefresh{fibwebdav.NewMemLS()}, home: "/a"}
	if _, err := s.Get(now, "none"); !errors.Is(err, fibwebdav.ErrNoSuchLock) {
		t.Fatalf("Get: %v", err)
	}
	token, err := s.Create(now, fibwebdav.LockDetails{Root: "/x", Duration: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(now, token, time.Minute); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
		t.Fatalf("Refresh: %v", err)
	}
}
