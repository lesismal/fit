package webdav

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/sync/redis/wire"
)

// redisImage is the Redis the shared locks are tested against, as the
// other shared stores' tests.
const redisImage = "redis:8.2.2"

// redisServer runs Redis in Docker with a password, its port on 127.0.0.1,
// and returns its config and container ID, skipping the test without
// Docker.
func redisServer(t *testing.T) (*config.RedisStorage, string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getenv("FIT_E2E_DOCKER") == "0" {
		t.Skip("no Docker here")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skipf("no Docker daemon: %v", err)
	}
	if exec.Command("docker", "image", "inspect", redisImage).Run() != nil {
		if out, err := exec.Command("docker", "pull", redisImage).CombinedOutput(); err != nil {
			t.Fatalf("docker pull: %v\n%s", err, out)
		}
	}
	out, err := exec.Command("docker", "run", "-d", "--rm", "-p", "127.0.0.1::6379", redisImage,
		"redis-server", "--requirepass", "s3cret").CombinedOutput()
	if err != nil {
		t.Fatalf("docker run: %v\n%s", err, out)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	out, err = exec.Command("docker", "port", id, "6379/tcp").CombinedOutput()
	if err != nil {
		t.Fatalf("docker port: %v\n%s", err, out)
	}
	addr, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	pw := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(pw, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(testTimeout)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		conn, err := wire.Dial(ctx, wire.Options{Addr: addr, Password: "s3cret", Protocol: 2})
		if err == nil {
			v, err := conn.Do(ctx, "PING")
			_ = conn.Close()
			cancel()
			if err == nil && v.Str == "PONG" {
				break
			}
		} else {
			cancel()
		}
		if time.Now().After(deadline) {
			t.Fatal("Redis did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return &config.RedisStorage{Address: addr, PasswordFile: pw, DB: 2}, id
}

// openLocks returns the redisLocks of name on c, closed when the test ends.
func openLocks(t *testing.T, c *config.RedisStorage, name string, maxLocks int) *redisLocks {
	t.Helper()
	d := config.Duration(time.Second)
	r, err := newRedisLocks(&SharedLocks{Redis: c, Name: name, RequestTimeout: &d}, "/unused")
	if err != nil {
		t.Fatal(err)
	}
	r.SetMaxLocks(maxLocks)
	t.Cleanup(r.close)
	return r
}

// pair is two instances' redisLocks sharing their locks, each operation
// going to one of them in turn.
type pair struct{ a, b *redisLocks }

func (p *pair) one(i int) *redisLocks {
	if i%2 == 0 {
		return p.a
	}
	return p.b
}

// TestLockConformance runs the same operations on fib's MemLS and on two
// instances sharing redisLocks, and checks that they answer alike: which
// locks conflict (exclusive and shared, depth 0 and infinity, above and
// below), lookups shallow and deep, Get, Refresh, Unlock, expiry and
// max_locks, every other operation through the other instance.
func TestLockConformance(t *testing.T) {
	c, _ := redisServer(t)
	p := &pair{openLocks(t, c, "conf", 0), openLocks(t, c, "conf", 0)}
	mem := fibwebdav.NewMemLS()
	now := func() time.Time { return time.Now() }
	step := 0
	type outcome struct {
		token string
		err   error
	}
	create := func(d fibwebdav.LockDetails) (outcome, outcome) {
		t.Helper()
		step++
		tm, em := mem.Create(now(), d)
		tr, er := p.one(step).Create(now(), d)
		if !errors.Is(em, er) && !(em == nil && er == nil) {
			t.Fatalf("create %+v: memory %v, redis %v", d, em, er)
		}
		return outcome{tm, em}, outcome{tr, er}
	}
	lock := func(root string, zero, shared bool) (string, string) {
		m, r := create(fibwebdav.LockDetails{Root: root, ZeroDepth: zero, Shared: shared, Duration: time.Minute, OwnerXML: "<D:href>o</D:href>", Principal: "u"})
		return m.token, r.token
	}
	roots := func(locks []fibwebdav.Lock) []string {
		var out []string
		for _, l := range locks {
			out = append(out, l.Root)
		}
		slices.Sort(out)
		return out
	}
	lookup := func(name string, deep bool) {
		t.Helper()
		step++
		m := roots(mem.Lookup(now(), name, deep))
		got, err := p.one(step).LookupErr(now(), name, deep)
		if err != nil {
			t.Fatal(err)
		}
		if r := roots(got); !slices.Equal(m, r) {
			t.Fatalf("lookup %s deep=%v: memory %v, redis %v", name, deep, m, r)
		}
	}

	ma, ra := lock("/a", false, false)                                 // deep exclusive on /a
	create(fibwebdav.LockDetails{Root: "/a/b", Duration: time.Minute}) // below it: locked
	create(fibwebdav.LockDetails{Root: "/", ZeroDepth: true, Duration: time.Minute})
	create(fibwebdav.LockDetails{Root: "/", Duration: time.Minute})                   // deep on /: locked
	lock("/ab", false, false)                                                         // a sibling, not below /a
	lock("/s", true, true)                                                            // depth 0 shared on /s
	lock("/s", false, true)                                                           // shared on shared
	create(fibwebdav.LockDetails{Root: "/s", ZeroDepth: true, Duration: time.Minute}) // exclusive on shared: locked
	lock("/s/x", false, false)                                                        // below a depth 0 lock: fine
	lock("/z/y/x", true, false)
	for _, name := range []string{"/", "/a", "/a/b/c", "/ab", "/s", "/s/x", "/s/x/y", "/z", "/z/y/x", "/z/y/x/w", "/none"} {
		lookup(name, false)
		lookup(name, true)
	}

	l, err := p.b.Get(now(), ra)
	if err != nil || l.Root != "/a" || l.ZeroDepth || l.Shared || l.Principal != "u" || l.OwnerXML != "<D:href>o</D:href>" ||
		l.Duration != time.Minute || time.Until(l.Expires) < 50*time.Second {
		t.Fatalf("get through the other instance: %+v, %v", l, err)
	}
	if l, err := p.b.Refresh(now(), ra, -1); err != nil || !l.Expires.IsZero() || l.Duration >= 0 {
		t.Fatalf("refresh to infinite: %+v, %v", l, err)
	}
	if _, err := p.a.Get(now(), "urn:uuid:none"); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("get of no lock: %v", err)
	}
	if err := p.b.Unlock(now(), ra); err != nil {
		t.Fatal(err)
	}
	if err := mem.Unlock(now(), ma); err != nil {
		t.Fatal(err)
	}
	if err := p.a.Unlock(now(), ra); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("second unlock: %v", err)
	}
	lock("/a/b", false, false) // free once /a's lock is gone

	// Expiry, on Redis's clock.
	short := fibwebdav.LockDetails{Root: "/short", Duration: 300 * time.Millisecond}
	tok, err := p.a.Create(now(), short)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.b.Create(now(), short); err != fibwebdav.ErrLocked {
		t.Fatalf("locked before it expires: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	if _, err := p.b.Get(now(), tok); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("expired lock: %v", err)
	}
	if _, err := p.b.Create(now(), short); err != nil {
		t.Fatalf("after expiry: %v", err)
	}

	// max_locks bounds both instances' together.
	n := p.a.Len(now())
	p.a.SetMaxLocks(n + 1)
	p.b.SetMaxLocks(n + 1)
	if _, err := p.a.Create(now(), fibwebdav.LockDetails{Root: "/m1", Duration: time.Minute}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.b.Create(now(), fibwebdav.LockDetails{Root: "/m2", Duration: time.Minute}); err != fibwebdav.ErrTooManyLocks {
		t.Fatalf("past max_locks: %v", err)
	}
	if p.b.Len(now()) != n+1 {
		t.Fatalf("Len %d, want %d", p.b.Len(now()), n+1)
	}

	// Another name keeps other locks.
	other := openLocks(t, c, "other", 0)
	if got, err := other.LookupErr(now(), "/", true); err != nil || len(got) != 0 {
		t.Fatalf("another name's locks: %+v, %v", got, err)
	}
}

// TestSharedLocksAcrossInstances serves one directory through two webdav
// handlers with shared_locks, as two instances of fit on NFS would be, and
// checks that a lock taken through one guards the files through the other,
// for its holder alone, and goes through either.
func TestSharedLocksAcrossInstances(t *testing.T) {
	c, _ := redisServer(t)
	dir := t.TempDir()
	// Two roots of their own, one a link to the other, so that each handler
	// has its own share, as an instance has, both on one directory.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	params := func(root string) string {
		return `{"root": ` + quote(root) + `, "shared_locks": {"name": "photos", "request_timeout": "1s", "redis": {"address": ` +
			quote(c.Address) + `, "password_file": ` + quote(c.PasswordFile) + `, "db": 2}}}`
	}
	wa, err := load(t, params(dir))
	if err != nil {
		t.Fatal(err)
	}
	wb, err := load(t, params(link))
	if err != nil {
		t.Fatal(err)
	}
	if wa.share == wb.share || wa.share.redis == nil {
		t.Fatal("the two handlers share one share")
	}
	a, b := serve(t, asUser(wa)), serve(t, asUser(wb))
	ann, bob := user("ann"), user("bob")
	a.expect(201, "PUT", "/f", ann, "one")
	resp, _ := a.expect(200, "LOCK", "/f", ann, lockBody)
	token := lockToken(t, resp.Header.Get("Lock-Token"))
	held := with(ann, "If", "(<"+token+">)")

	b.expect(423, "PUT", "/f", ann, "two")
	b.expect(423, "PUT", "/f", with(bob, "If", "(<"+token+">)"), "two")
	b.expect(423, "LOCK", "/f", bob, lockBody)
	b.expect(204, "PUT", "/f", held, "two")
	if _, body := b.expect(207, "PROPFIND", "/f", map[string]string{"Depth": "0"},
		`<?xml version="1.0"?><D:propfind xmlns:D="DAV:"><D:prop><D:lockdiscovery/></D:prop></D:propfind>`); !strings.Contains(body, token) {
		t.Fatalf("lockdiscovery through the other instance: %s", body)
	}
	b.expect(403, "UNLOCK", "/f", with(bob, "Lock-Token", "<"+token+">"), "")
	b.expect(204, "UNLOCK", "/f", with(ann, "Lock-Token", "<"+token+">"), "")
	a.expect(204, "PUT", "/f", bob, "three")

	// A deep lock on a collection, through b, guards a new member through a.
	a.expect(201, "MKCOL", "/d", ann, "")
	resp, _ = b.expect(200, "LOCK", "/d", ann, lockBody)
	dtoken := lockToken(t, resp.Header.Get("Lock-Token"))
	a.expect(423, "PUT", "/d/new", bob, "x")
	a.expect(423, "DELETE", "/d", ann, "")
	// DELETE through a takes the lock with it, for b too.
	a.expect(204, "DELETE", "/d", with(ann, "If", "(<"+dtoken+">)"), "")
	if _, err := wb.share.redis.Get(time.Now(), dtoken); err != fibwebdav.ErrNoSuchLock {
		t.Fatalf("the deleted collection's lock: %v", err)
	}

	// The Admin API of either lists and removes the other's locks.
	resp, _ = a.expect(200, "LOCK", "/f", ann, lockBody)
	token = lockToken(t, resp.Header.Get("Lock-Token"))
	locks, err := Locks(nil, link)
	if err != nil || len(locks) != 1 || locks[0].Token != token {
		t.Fatalf("locks through b: %+v, %v", locks, err)
	}
	if st := Shares(nil); len(st) != 2 || st[0].LocksIn != "redis" {
		t.Fatalf("shares: %+v", st)
	}
	if err := ForceUnlock(nil, token); err != nil {
		t.Fatal(err)
	}
	b.expect(204, "PUT", "/f", bob, "four")
}

// TestSharedLocksRedisDown checks that while Redis cannot be reached,
// changes, LOCK and UNLOCK are answered 503 with Retry-After within the
// request timeout, not served as if nothing were locked, while GET and
// PROPFIND are served; that the Admin API says so; and that all goes on
// once Redis is back, the locks it kept still held.
func TestSharedLocksRedisDown(t *testing.T) {
	c, id := redisServer(t)
	w, err := load(t, `{"root": `+quote(t.TempDir())+`, "shared_locks": {"request_timeout": "300ms", "redis": {"address": `+
		quote(c.Address)+`, "password_file": `+quote(c.PasswordFile)+`}}}`)
	if err != nil {
		t.Fatal(err)
	}
	cl := serve(t, asUser(w))
	ann := user("ann")
	cl.expect(201, "PUT", "/f", ann, "one")
	resp, _ := cl.expect(200, "LOCK", "/f", ann, lockBody)
	token := lockToken(t, resp.Header.Get("Lock-Token"))
	held := with(ann, "If", "(<"+token+">)")

	if out, err := exec.Command("docker", "pause", id).CombinedOutput(); err != nil {
		t.Fatalf("docker pause: %v\n%s", err, out)
	}
	paused := true
	defer func() {
		if paused {
			_ = exec.Command("docker", "unpause", id).Run()
		}
	}()
	for _, r := range []struct {
		method string
		header map[string]string
		body   string
	}{
		{"PUT", ann, "two"},
		{"PUT", held, "two"},
		{"DELETE", held, ""},
		{"LOCK", ann, lockBody},
		{"UNLOCK", with(ann, "Lock-Token", "<"+token+">"), ""},
	} {
		start := time.Now()
		resp, _ := cl.expect(503, r.method, "/f", r.header, r.body)
		if resp.Header.Get("Retry-After") == "" {
			t.Errorf("%s: no Retry-After", r.method)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s answered after %v", r.method, d)
		}
	}
	if _, body := cl.expect(200, "GET", "/f", ann, ""); body != "one" {
		t.Fatalf("GET while down: %q", body)
	}
	cl.expect(207, "PROPFIND", "/f", map[string]string{"Depth": "0"}, "")
	if _, err := Locks(nil, ""); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
		t.Fatalf("Locks while down: %v", err)
	}
	if code, body := adminDo(t, "GET", "/webdav/locks"); code != 503 {
		t.Fatalf("GET /webdav/locks while down: %d %s", code, body)
	}
	if code, body := adminDo(t, "DELETE", "/webdav/locks/"+token); code != 503 {
		t.Fatalf("DELETE /webdav/locks while down: %d %s", code, body)
	}

	if out, err := exec.Command("docker", "unpause", id).CombinedOutput(); err != nil {
		t.Fatalf("docker unpause: %v\n%s", err, out)
	}
	paused = false
	deadline := time.Now().Add(testTimeout)
	for {
		resp, _ := cl.do("PUT", "/f", ann, "three")
		if resp.StatusCode == 423 {
			break
		}
		if resp.StatusCode != 503 || time.Now().After(deadline) {
			t.Fatalf("PUT after Redis is back: %d", resp.StatusCode)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl.expect(204, "PUT", "/f", held, "three")
	cl.expect(204, "UNLOCK", "/f", with(ann, "Lock-Token", "<"+token+">"), "")
}

// downLocks is a LockSystem that cannot be reached.
type downLocks struct{ fibwebdav.LockSystem }

func (downLocks) LookupErr(time.Time, string, bool) ([]fibwebdav.Lock, error) {
	return nil, fibwebdav.ErrLockSystemUnavailable
}

// TestScopedLocksLookupErr checks that a home's locks fail as the locks of
// every home do, so that user_dirs answers 503 too.
func TestScopedLocksLookupErr(t *testing.T) {
	s := scopedLocks{ls: downLocks{fibwebdav.NewMemLS()}, home: "/a"}
	if _, err := s.LookupErr(time.Now(), "/x", true); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
		t.Fatalf("LookupErr: %v", err)
	}
	if _, err := (scopedLocks{ls: fibwebdav.NewMemLS(), home: "/a"}).LookupErr(time.Now(), "/x", true); err != nil {
		t.Fatal(err)
	}
}
