package webdav

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fib "github.com/lesismal/fib"
	fibhttp "github.com/lesismal/fib/http"
	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/observe"
)

// A share is a root a fit serves over WebDAV: its locks and what its
// requests did, shared by the webdav handlers of every route that serves
// it, and kept across reloads while a config serves it, so that a reload
// neither drops the locks clients hold nor starts the counters again. Two
// routes that serve one directory, one read-only, say, see each other's
// locks, as they lock the same files.

// shareKey is what a share is kept by: the fit, by its engine, the root's
// absolute path, and where its locks are kept, "" for in memory and the
// shared_locks settings otherwise, so that a config that changes them
// starts a share of its own.
type shareKey struct {
	engine *fib.Engine
	root   string
	store  string
}

// shareLocks is a share's locks: a fib MemLS, or the redisLocks of
// shared_locks.
type shareLocks interface {
	fibwebdav.LockSystem
	SetMaxLocks(n int)
	Len(now time.Time) int
}

// lookupLocks is ls.Lookup, with the error of a LockSystem that can fail.
func lookupLocks(ls fibwebdav.LockSystem, now time.Time, name string, deep bool) ([]fibwebdav.Lock, error) {
	if le, ok := ls.(fibwebdav.LookupErrer); ok {
		return le.LookupErr(now, name, deep)
	}
	return ls.Lookup(now, name, deep), nil
}

// methods are the methods counted apart; the last counts the others.
var methods = []string{"OPTIONS", "GET", "HEAD", "PUT", "DELETE", "MKCOL", "COPY", "MOVE", "PROPFIND", "PROPPATCH", "LOCK", "UNLOCK", "other"}

func methodIndex(m string) int {
	if i := slices.Index(methods[:len(methods)-1], m); i >= 0 {
		return i
	}
	return len(methods) - 1
}

type share struct {
	key  shareKey
	refs int // under sharesMu
	// maxLocks is locks' bound, the latest config's; under sharesMu.
	maxLocks int
	// locks are the share's, as every handler of it takes them.
	locks shareLocks
	// redis is locks when they are kept in Redis, closed with the share.
	redis *redisLocks
	// pool is the disk pool of the handler provisioned last.
	pool atomic.Pointer[poolRef]

	requests [13]atomic.Uint64 // by methods
	// uploaded counts the bytes PUT bodies brought, downloaded those GET
	// answered with.
	uploaded, downloaded atomic.Uint64
	// puts and putsFailed count PUTs that reached their temporary file, by
	// whether they replaced their target.
	puts, putsFailed atomic.Uint64
	// overloaded counts requests answered 503 because the disk pool could
	// not take their work up.
	overloaded atomic.Uint64
}

// poolRef is a pool with its timeout, for the metrics.
type poolRef struct {
	pool    interface{ Queued() int }
	timeout time.Duration
}

var (
	sharesMu sync.Mutex
	shares   = map[shareKey]*share{}
)

func init() {
	module.RegisterAdmin(module.AdminExtension{
		Capability: "webdav",
		Endpoints: []module.AdminEndpoint{
			{Pattern: "GET /webdav", Handler: func(e *fib.Engine) http.Handler { return listShares(e) }},
			{Pattern: "GET /webdav/locks", Handler: func(e *fib.Engine) http.Handler { return listLocks(e) }},
			{Pattern: "DELETE /webdav/locks/{token}", Handler: func(e *fib.Engine) http.Handler { return forceUnlock(e) }},
		},
		Metrics: WriteMetrics,
	})
}

// takeShare returns the share of root on engine with its locks kept as sl
// says, in memory when it is nil, made when no config serves it so yet,
// with maxLocks as its bound: the latest config's.
func takeShare(engine *fib.Engine, root string, sl *SharedLocks, maxLocks int) (*share, error) {
	sharesMu.Lock()
	defer sharesMu.Unlock()
	k := shareKey{engine: engine, root: root}
	if sl != nil {
		k.store = sl.identity(root)
	}
	st := shares[k]
	if st == nil {
		st = &share{key: k}
		if sl == nil {
			st.locks = fibwebdav.NewMemLS()
		} else {
			r, err := newRedisLocks(sl, root)
			if err != nil {
				return nil, err
			}
			st.locks, st.redis = r, r
		}
		shares[k] = st
	}
	st.refs++
	st.maxLocks = maxLocks
	st.locks.SetMaxLocks(maxLocks)
	return st, nil
}

// giveShare gives back a hold on st; once none is left, the share, its locks
// and its counters go.
func giveShare(st *share) {
	sharesMu.Lock()
	defer sharesMu.Unlock()
	if st.refs--; st.refs == 0 {
		delete(shares, st.key)
		if st.redis != nil {
			st.redis.close()
		}
	}
}

// count counts a request of c's method, and the bytes of a GET's answer.
func (st *share) count(c *fibhttp.Context) {
	i := methodIndex(c.Request.Method)
	st.requests[i].Add(1)
	if i == 1 {
		c.OnFinish(st.answered)
	}
}

// answered is the OnFinish hook of a GET.
func (st *share) answered(status int, _ http.Header, size int64) {
	if status < 300 && size > 0 {
		st.downloaded.Add(uint64(size))
	}
}

// put is fib's Handler.OnPut.
func (st *share) put(_ string, n int64, err error) {
	st.uploaded.Add(uint64(max(n, 0)))
	if err != nil {
		st.putsFailed.Add(1)
	} else {
		st.puts.Add(1)
	}
}

// ShareStats is what a share holds and did, as GET /webdav answers.
type ShareStats struct {
	Root string `json:"root"`
	// LocksIn is where the locks are kept: "memory", or "redis" with
	// shared_locks, Locks then counting every instance's.
	LocksIn         string            `json:"locks_in"`
	Handlers        int               `json:"handlers"`
	Locks           int               `json:"locks"`
	MaxLocks        int               `json:"max_locks"`
	Requests        map[string]uint64 `json:"requests"`
	UploadedBytes   uint64            `json:"uploaded_bytes"`
	DownloadedBytes uint64            `json:"downloaded_bytes"`
	Puts            uint64            `json:"puts"`
	PutsFailed      uint64            `json:"puts_failed"`
	Overloaded      uint64            `json:"overloaded"`
	PoolQueued      int               `json:"pool_queued"`
}

// engineShares returns engine's shares, by root.
func engineShares(engine *fib.Engine) []*share {
	sharesMu.Lock()
	var out []*share
	for k, st := range shares {
		if k.engine == engine {
			out = append(out, st)
		}
	}
	sharesMu.Unlock()
	slices.SortFunc(out, func(a, b *share) int { return strings.Compare(a.key.root, b.key.root) })
	return out
}

// Shares returns what the shares of engine's webdav handlers hold and did,
// by root; none when no webdav route runs.
func Shares(engine *fib.Engine) []ShareStats {
	now := time.Now()
	var out []ShareStats
	for _, st := range engineShares(engine) {
		s := ShareStats{Root: st.key.root, LocksIn: "memory", Locks: st.locks.Len(now), Requests: map[string]uint64{},
			UploadedBytes: st.uploaded.Load(), DownloadedBytes: st.downloaded.Load(),
			Puts: st.puts.Load(), PutsFailed: st.putsFailed.Load(), Overloaded: st.overloaded.Load()}
		if st.redis != nil {
			s.LocksIn = "redis"
		}
		sharesMu.Lock()
		s.Handlers, s.MaxLocks = st.refs, st.maxLocks
		sharesMu.Unlock()
		for i, m := range methods {
			if n := st.requests[i].Load(); n > 0 {
				s.Requests[m] = n
			}
		}
		if p := st.pool.Load(); p != nil {
			s.PoolQueued = p.pool.Queued()
		}
		out = append(out, s)
	}
	return out
}

// LockInfo is a lock a share holds, as GET /webdav/locks answers.
type LockInfo struct {
	Root  string `json:"root"`
	Path  string `json:"path"`
	Token string `json:"token"`
	// Depth is "0" or "infinity"; Scope "exclusive" or "shared".
	Depth     string `json:"depth"`
	Scope     string `json:"scope"`
	Principal string `json:"principal,omitempty"`
	Owner     string `json:"owner,omitempty"`
	// Expires is when the lock ends unless refreshed; none for a lock that
	// lasts until unlocked.
	Expires *time.Time `json:"expires,omitempty"`
}

// Locks returns the locks of engine's shares, of the one whose root is root
// when it is not empty, by root and path; with shared_locks, every
// instance's. It fails when the Redis of shared_locks cannot be reached.
func Locks(engine *fib.Engine, root string) ([]LockInfo, error) {
	now := time.Now()
	out := []LockInfo{}
	for _, st := range engineShares(engine) {
		if root != "" && st.key.root != root {
			continue
		}
		locks, err := lookupLocks(st.locks, now, "/", true)
		if err != nil {
			return nil, fmt.Errorf("the locks of %s: %w", st.key.root, err)
		}
		for _, l := range locks {
			li := LockInfo{Root: st.key.root, Path: l.Root, Token: l.Token, Depth: "infinity", Scope: "exclusive",
				Principal: l.Principal, Owner: l.OwnerXML}
			if l.ZeroDepth {
				li.Depth = "0"
			}
			if l.Shared {
				li.Scope = "shared"
			}
			if !l.Expires.IsZero() {
				e := l.Expires.UTC()
				li.Expires = &e
			}
			out = append(out, li)
		}
	}
	slices.SortFunc(out, func(a, b LockInfo) int {
		if c := strings.Compare(a.Root, b.Root); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return out, nil
}

// errNoLock is ForceUnlock's for a token no share holds.
var errNoLock = errors.New("no webdav lock has that token")

// ForceUnlock removes the lock whose token is token from engine's shares,
// whoever holds it: one a client that crashed left, say.
func ForceUnlock(engine *fib.Engine, token string) error {
	now := time.Now()
	var failed error
	for _, st := range engineShares(engine) {
		err := st.locks.Unlock(now, token)
		if err == nil {
			log.Infof("webdav %s: lock %s removed through the Admin API", st.key.root, token)
			return nil
		}
		if errors.Is(err, fibwebdav.ErrLockSystemUnavailable) && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return failed
	}
	return errNoLock
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// listShares serves GET /webdav: the shares, what they hold and did.
func listShares(engine *fib.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		s := Shares(engine)
		if s == nil {
			s = []ShareStats{}
		}
		writeJSON(w, http.StatusOK, s)
	}
}

// listLocks serves GET /webdav/locks[?root=]: the locks held.
func listLocks(engine *fib.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		locks, err := Locks(engine, r.URL.Query().Get("root"))
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, locks)
	}
}

// forceUnlock serves DELETE /webdav/locks/{token}.
func forceUnlock(engine *fib.Engine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := ForceUnlock(engine, r.PathValue("token")); err != nil {
			status := http.StatusNotFound
			if errors.Is(err, fibwebdav.ErrLockSystemUnavailable) {
				status = http.StatusServiceUnavailable
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// WriteMetrics writes the metrics of engine's webdav shares, by root.
func WriteMetrics(w observe.MetricWriter, engine *fib.Engine) {
	all := engineShares(engine)
	if len(all) == 0 {
		return
	}
	now := time.Now()
	w.Family("fit_webdav_requests_total", "counter", "Requests to webdav handlers, by the root they serve and method.")
	for _, st := range all {
		for i, m := range methods {
			if n := st.requests[i].Load(); n > 0 {
				w.Sample("fit_webdav_requests_total", float64(n), "root", st.key.root, "method", m)
			}
		}
	}
	w.Family("fit_webdav_bytes_total", "counter", "Bytes webdav handlers took in PUT bodies (upload) and sent in answers to GET (download).")
	for _, st := range all {
		w.Sample("fit_webdav_bytes_total", float64(st.uploaded.Load()), "root", st.key.root, "direction", "upload")
		w.Sample("fit_webdav_bytes_total", float64(st.downloaded.Load()), "root", st.key.root, "direction", "download")
	}
	w.Family("fit_webdav_puts_total", "counter", "Uploads to webdav handlers, by result: ok, the target replaced; failed, given up (the client went, the body passed max_upload_bytes, the disk pool refused it) or failed on the disk, the target left as it was.")
	for _, st := range all {
		w.Sample("fit_webdav_puts_total", float64(st.puts.Load()), "root", st.key.root, "result", "ok")
		w.Sample("fit_webdav_puts_total", float64(st.putsFailed.Load()), "root", st.key.root, "result", "failed")
	}
	w.Family("fit_webdav_locks", "gauge", "Locks webdav clients hold, by root.")
	for _, st := range all {
		w.Sample("fit_webdav_locks", float64(st.locks.Len(now)), "root", st.key.root)
	}
	w.Family("fit_webdav_overloaded_total", "counter", "Requests to webdav handlers answered 503 because the disk pool could not take their work up: its queue full, or past disk_io_timeout.")
	for _, st := range all {
		w.Sample("fit_webdav_overloaded_total", float64(st.overloaded.Load()), "root", st.key.root)
	}
	w.Family("fit_webdav_pool_queued", "gauge", "Work of webdav handlers waiting for a worker of the disk pool, by the pool's disk_io_timeout.")
	seen := map[time.Duration]bool{}
	for _, st := range all {
		if p := st.pool.Load(); p != nil && !seen[p.timeout] {
			seen[p.timeout] = true
			w.Sample("fit_webdav_pool_queued", float64(p.pool.Queued()), "disk_io_timeout", p.timeout.String())
		}
	}
}
