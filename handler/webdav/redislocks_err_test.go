package webdav

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/sync/redis/wire"
)

// TestRedisLocksErrors checks what needs no Redis: a reply the script
// would not give and a lock that does not decode, taken for the lock
// system being unavailable; a connection not free within the request
// timeout; and every operation failing as unavailable when a connection
// cannot be made, then backed off.
func TestRedisLocksErrors(t *testing.T) {
	d := config.Duration(50 * time.Millisecond)
	r, err := newRedisLocks(&SharedLocks{Redis: &config.RedisStorage{Address: "127.0.0.1:1",
		PasswordFile: filepath.Join(t.TempDir(), "missing")}, Prefix: "test/", RequestTimeout: &d}, "/r")
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	if r.keys[0] != "test/r/locks" {
		t.Errorf("keys %v", r.keys)
	}
	if _, _, err := r.reply(wire.Value{Kind: wire.KindInt}); err == nil {
		t.Error("reply: no error for an integer")
	}
	if _, err := r.one("ok", "not json"); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
		t.Errorf("one: %v", err)
	}

	for range cap(r.slots) {
		r.slots <- struct{}{}
	}
	start := time.Now()
	if _, err := r.Get(time.Now(), "t"); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
		t.Errorf("Get with no connection free: %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("waited %v for a connection", time.Since(start))
	}
	for range cap(r.slots) {
		<-r.slots
	}

	now := time.Now()
	for name, op := range map[string]func() error{
		"Create":    func() error { _, err := r.Create(now, fibwebdav.LockDetails{Root: "/a", Duration: -1}); return err },
		"Refresh":   func() error { _, err := r.Refresh(now, "t", time.Minute); return err },
		"Unlock":    func() error { return r.Unlock(now, "t") },
		"Get":       func() error { _, err := r.Get(now, "t"); return err },
		"LookupErr": func() error { _, err := r.LookupErr(now, "/a", true); return err },
	} {
		if err := op(); !errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if l := r.Lookup(now, "/a", true); l != nil {
		t.Errorf("Lookup: %v", l)
	}
}

// TestRedisLocksInfinite checks a lock that does not expire, kept in Redis
// and found by Lookup as by LookupErr.
func TestRedisLocksInfinite(t *testing.T) {
	c, _ := redisServer(t)
	r := openLocks(t, c, "infinite", 0)
	now := time.Now()
	token, err := r.Create(now, fibwebdav.LockDetails{Root: "/a", Duration: -1, Principal: "u"})
	if err != nil {
		t.Fatal(err)
	}
	ls := r.Lookup(now, "/a", false)
	if len(ls) != 1 || ls[0].Token != token || ls[0].Duration != -1 || !ls[0].Expires.IsZero() {
		t.Fatalf("%+v", ls)
	}
}
