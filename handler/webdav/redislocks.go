package webdav

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/sync/redis/wire"
)

// SharedLocks keeps a share's locks in Redis, for the instances of fit that
// serve one directory, on NFS say, to see each other's.
type SharedLocks struct {
	Redis          *config.RedisStorage `json:"redis" fit:"required" doc:"The Redis the locks are kept in: Redis 6.2 or later (or Valkey), a standalone server or a primary (not Redis Cluster). Each lock operation is one Lua script run, on Redis's clock. Its maxmemory-policy must not evict keys (noeviction): max_locks bounds them instead."`
	Prefix         string               `json:"prefix,omitempty" default:"\"fit/webdav/\"" doc:"What the keys start with, before name. fit/webdav/ when left out."`
	Name           string               `json:"name,omitempty" doc:"Which directory's locks these are: the instances that serve one directory set the same name, and those that serve another a different one. The root's absolute path when left out, which is enough when every instance mounts the directory at the same path."`
	RequestTimeout *config.Duration     `json:"request_timeout,omitempty" default:"\"2s\"" doc:"How long a lock operation may wait for Redis, connecting included; past it, or while Redis cannot be reached, the request is answered 503 with Retry-After rather than served as if nothing were locked. 2s when left out."`
}

// The defaults of SharedLocks.
const (
	DefaultSharedLocksPrefix  = "fit/webdav/"
	DefaultSharedLocksTimeout = 2 * time.Second
	// redisConns bounds the connections a share keeps to Redis; a lock
	// operation waits for one, within the request timeout.
	redisConns = 16
	// redisBackoff is how long after a failed round trip lock operations
	// are refused at once, rather than each wait for Redis again.
	redisBackoff = time.Second
)

// redisLimits bound a reply: a lookup of every lock, max_locks of them.
var redisLimits = wire.Limits{MaxBulk: 64 << 20, MaxElems: 1 << 16, MaxBytes: 64 << 20}

// identity says which store s is, for shares to be kept by.
func (s *SharedLocks) identity(root string) string {
	b, _ := json.Marshal(struct {
		R              *config.RedisStorage
		Prefix, Name   string
		RequestTimeout time.Duration
	}{s.Redis, s.keyPrefix(), s.name(root), s.timeout()})
	return string(b)
}

func (s *SharedLocks) keyPrefix() string {
	if s.Prefix == "" {
		return DefaultSharedLocksPrefix
	}
	return s.Prefix
}

func (s *SharedLocks) name(root string) string {
	if s.Name != "" {
		return s.Name
	}
	return strings.TrimPrefix(root, "/")
}

func (s *SharedLocks) timeout() time.Duration {
	if s.RequestTimeout == nil {
		return DefaultSharedLocksTimeout
	}
	return s.RequestTimeout.Std()
}

// redisLocks is a fib LockSystem kept in Redis: every operation is one run
// of luaLocks, on Redis's clock, so that the instances sharing it agree on
// what is locked and when a lock expires. Its calls block, within the
// request timeout: fib's Handler makes them in Offload's work, on the disk
// pool, never on a fib worker. While Redis cannot be reached they fail
// with fib's ErrLockSystemUnavailable, which the Handler answers 503.
type redisLocks struct {
	opts    wire.Options
	pwFile  string
	keys    []string // the locks, the index by root, the expiries
	timeout time.Duration

	maxLocks atomic.Int64
	// count is the live locks as the last operation found them, for the
	// metrics, which do not go to Redis.
	count atomic.Int64
	// downUntil is when lock operations go to Redis again after a failed
	// round trip, in Unix nanoseconds.
	downUntil atomic.Int64

	slots chan struct{} // a slot for each connection in use
	mu    sync.Mutex
	idle  []*wire.Conn
}

// newRedisLocks returns the locks s keeps for root. It does not connect;
// an error is a TLS file that does not read.
func newRedisLocks(s *SharedLocks, root string) (*redisLocks, error) {
	c := s.Redis
	r := &redisLocks{
		opts: wire.Options{Addr: c.Addr(), Username: c.Username, DB: c.DB, Protocol: 2,
			DialTimeout: s.timeout(), ClientName: "fit-webdav", Limits: redisLimits},
		pwFile:  c.PasswordFile,
		timeout: s.timeout(),
		slots:   make(chan struct{}, redisConns),
	}
	base := s.keyPrefix() + s.name(root) + "/"
	r.keys = []string{base + "locks", base + "roots", base + "expiries"}
	if c.TLS {
		host, _, _ := net.SplitHostPort(c.Addr())
		tc := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
		if c.CAFile != "" {
			pem, err := os.ReadFile(c.CAFile)
			if err != nil {
				return nil, err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, fmt.Errorf("%s: no PEM certificates", c.CAFile)
			}
			tc.RootCAs = pool
		}
		if c.CertFile != "" {
			cert, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
			if err != nil {
				return nil, err
			}
			tc.Certificates = []tls.Certificate{cert}
		}
		r.opts.TLS = tc
	}
	return r, nil
}

// close closes the idle connections; those in use close as they come back.
func (r *redisLocks) close() {
	r.mu.Lock()
	idle := r.idle
	r.idle = nil
	r.maxLocks.Store(-1)
	r.mu.Unlock()
	for _, c := range idle {
		_ = c.Close()
	}
}

// errBackoff is a lock operation refused while Redis is backed off.
var errBackoff = errors.New("could not reach Redis a moment ago")

// unavailable wraps err as fib's ErrLockSystemUnavailable.
func unavailable(err error) error {
	return fmt.Errorf("%w: webdav shared_locks: %w", fibwebdav.ErrLockSystemUnavailable, err)
}

// run runs luaLocks with op and args and returns its reply: a status, a
// payload and the count of live locks.
func (r *redisLocks) run(op string, args ...string) (status, payload string, err error) {
	if time.Now().UnixNano() < r.downUntil.Load() {
		return "", "", unavailable(errBackoff)
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	select {
	case r.slots <- struct{}{}:
	case <-ctx.Done():
		return "", "", unavailable(fmt.Errorf("no connection to Redis free within %v", r.timeout))
	}
	defer func() { <-r.slots }()
	c, err := r.conn(ctx)
	if err == nil {
		var v wire.Value
		v, err = r.eval(ctx, c, op, args)
		if err == nil {
			status, payload, err = r.reply(v)
		}
		if c.Broken() != nil || err != nil && !isScriptError(err) {
			_ = c.Close()
		} else {
			r.mu.Lock()
			if r.maxLocks.Load() >= 0 {
				r.idle = append(r.idle, c)
				c = nil
			}
			r.mu.Unlock()
			if c != nil {
				_ = c.Close()
			}
		}
	}
	if err != nil {
		if !isScriptError(err) {
			r.downUntil.Store(time.Now().Add(redisBackoff).UnixNano())
		}
		return "", "", unavailable(err)
	}
	return status, payload, nil
}

// isScriptError reports whether err is one Redis answered with, the
// connection still good.
func isScriptError(err error) bool {
	var we *wire.Error
	return errors.As(err, &we)
}

// conn returns an idle connection, or a new one.
func (r *redisLocks) conn(ctx context.Context) (*wire.Conn, error) {
	r.mu.Lock()
	if n := len(r.idle); n > 0 {
		c := r.idle[n-1]
		r.idle = r.idle[:n-1]
		r.mu.Unlock()
		return c, nil
	}
	r.mu.Unlock()
	o := r.opts
	if r.pwFile != "" {
		data, err := os.ReadFile(r.pwFile)
		if err != nil {
			return nil, err
		}
		o.Password = strings.TrimRight(string(data), "\r\n")
	}
	return wire.Dial(ctx, o)
}

// eval runs the script by its digest, and by its source when Redis does
// not have it yet.
func (r *redisLocks) eval(ctx context.Context, c *wire.Conn, op string, args []string) (wire.Value, error) {
	cmd := make([]string, 0, 4+len(r.keys)+len(args))
	cmd = append(cmd, "EVALSHA", luaLocksSHA, strconv.Itoa(len(r.keys)))
	cmd = append(cmd, r.keys...)
	cmd = append(cmd, op, strconv.FormatInt(max(r.maxLocks.Load(), 0), 10))
	cmd = append(cmd, args...)
	v, err := c.Do(ctx, cmd...)
	if err == nil {
		err = v.Err()
	}
	var we *wire.Error
	if errors.As(err, &we) && we.Code() == "NOSCRIPT" {
		cmd[0], cmd[1] = "EVAL", luaLocks
		if v, err = c.Do(ctx, cmd...); err == nil {
			err = v.Err()
		}
	}
	return v, err
}

// reply reads the script's reply, {status, payload, count}.
func (r *redisLocks) reply(v wire.Value) (status, payload string, err error) {
	if v.Kind != wire.KindArray || len(v.Elems) != 3 {
		return "", "", fmt.Errorf("unexpected reply %v from the lock script", v.Kind)
	}
	status, _ = v.Elems[0].Text()
	payload, _ = v.Elems[1].Text()
	if n, ok := v.Elems[2].Text(); ok {
		if c, err := strconv.ParseInt(n, 10, 64); err == nil {
			r.count.Store(c)
		}
	}
	return status, payload, nil
}

// redisLock is a lock as the script keeps it.
type redisLock struct {
	Token     string `json:"t,omitempty"`
	Root      string `json:"r"`
	ZeroDepth int    `json:"z"`
	Shared    int    `json:"s"`
	Owner     string `json:"o"`
	Principal string `json:"p"`
	// Duration is the lock's in milliseconds, -1 for one that does not
	// expire; Expires is when it does, in Unix milliseconds on Redis's
	// clock, 0 for never.
	Duration int64 `json:"d"`
	Expires  int64 `json:"x"`
}

func (l redisLock) lock() fibwebdav.Lock {
	out := fibwebdav.Lock{Token: l.Token, LockDetails: fibwebdav.LockDetails{
		Root: l.Root, OwnerXML: l.Owner, ZeroDepth: l.ZeroDepth != 0, Shared: l.Shared != 0,
		Principal: l.Principal, Duration: time.Duration(l.Duration) * time.Millisecond}}
	if l.Duration < 0 {
		out.Duration = -1
	}
	if l.Expires > 0 {
		out.Expires = time.UnixMilli(l.Expires)
	}
	return out
}

// lockName is name as the script keys it: no trailing slash but the root's.
func lockName(name string) string {
	if name = strings.TrimRight(name, "/"); name == "" {
		return "/"
	}
	return name
}

func millis(d time.Duration) string {
	if d < 0 {
		return "-1"
	}
	return strconv.FormatInt(d.Milliseconds(), 10)
}

func bit(b bool) int {
	if b {
		return 1
	}
	return 0
}

// newLockToken returns a lock token, as fib's MemLS makes them.
func newLockToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (r *redisLocks) Create(_ time.Time, d fibwebdav.LockDetails) (string, error) {
	token, err := newLockToken()
	if err != nil {
		return "", err
	}
	l, _ := json.Marshal(redisLock{Root: lockName(d.Root), ZeroDepth: bit(d.ZeroDepth), Shared: bit(d.Shared),
		Owner: d.OwnerXML, Principal: d.Principal, Duration: d.Duration.Milliseconds()})
	if d.Duration < 0 {
		l, _ = json.Marshal(redisLock{Root: lockName(d.Root), ZeroDepth: bit(d.ZeroDepth), Shared: bit(d.Shared),
			Owner: d.OwnerXML, Principal: d.Principal, Duration: -1})
	}
	status, _, err := r.run("create", token, string(l))
	switch {
	case err != nil:
		return "", err
	case status == "locked":
		return "", fibwebdav.ErrLocked
	case status == "full":
		return "", fibwebdav.ErrTooManyLocks
	}
	return token, nil
}

func (r *redisLocks) Refresh(_ time.Time, token string, d time.Duration) (fibwebdav.Lock, error) {
	status, payload, err := r.run("refresh", token, millis(d))
	if err != nil {
		return fibwebdav.Lock{}, err
	}
	return r.one(status, payload)
}

func (r *redisLocks) Unlock(_ time.Time, token string) error {
	status, _, err := r.run("unlock", token)
	if err != nil {
		return err
	}
	if status != "ok" {
		return fibwebdav.ErrNoSuchLock
	}
	return nil
}

func (r *redisLocks) Get(_ time.Time, token string) (fibwebdav.Lock, error) {
	status, payload, err := r.run("get", token)
	if err != nil {
		return fibwebdav.Lock{}, err
	}
	return r.one(status, payload)
}

// one decodes the lock of a reply, ErrNoSuchLock when there is none.
func (r *redisLocks) one(status, payload string) (fibwebdav.Lock, error) {
	if status != "ok" {
		return fibwebdav.Lock{}, fibwebdav.ErrNoSuchLock
	}
	var l redisLock
	if err := json.Unmarshal([]byte(payload), &l); err != nil {
		return fibwebdav.Lock{}, unavailable(fmt.Errorf("a lock that does not decode: %w", err))
	}
	return l.lock(), nil
}

// Lookup is LookupErr without its error, which fib's Handler does not
// call, as it calls LookupErr.
func (r *redisLocks) Lookup(now time.Time, name string, deep bool) []fibwebdav.Lock {
	locks, _ := r.LookupErr(now, name, deep)
	return locks
}

func (r *redisLocks) LookupErr(_ time.Time, name string, deep bool) ([]fibwebdav.Lock, error) {
	_, payload, err := r.run("lookup", lockName(name), strconv.Itoa(bit(deep)))
	if err != nil {
		return nil, err
	}
	// cjson encodes an empty table as an object.
	if payload == "" || payload == "{}" {
		return nil, nil
	}
	var ls []redisLock
	if err := json.Unmarshal([]byte(payload), &ls); err != nil {
		return nil, unavailable(fmt.Errorf("locks that do not decode: %w", err))
	}
	out := make([]fibwebdav.Lock, len(ls))
	for i, l := range ls {
		out[i] = l.lock()
	}
	return out, nil
}

// SetMaxLocks bounds the locks of every instance that shares them, as the
// latest config of this one has it; 0 is no bound.
func (r *redisLocks) SetMaxLocks(n int) {
	r.mu.Lock()
	if r.maxLocks.Load() >= 0 {
		r.maxLocks.Store(int64(n))
	}
	r.mu.Unlock()
}

// Len returns the live locks as the last operation found them, all the
// instances' together, with no round trip.
func (r *redisLocks) Len(time.Time) int { return int(r.count.Load()) }

// luaLocks does each lock operation in one run. KEYS: the locks, a hash of
// token to lock (JSON); the roots, a sorted set of "<root>\0<token>" for
// lookups by name; the expiries, a sorted set of token by when it expires
// (+inf for never). ARGV: the operation, max_locks (0 none), and its
// arguments. It answers {status, payload, live locks}.
const luaLocks = `local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local L, R, E = KEYS[1], KEYS[2], KEYS[3]
local op, maxLocks = ARGV[1], tonumber(ARGV[2])
local function drop(tok)
  local v = redis.call('HGET', L, tok)
  if v then
    redis.call('ZREM', R, cjson.decode(v).r .. '\0' .. tok)
    redis.call('HDEL', L, tok)
  end
  redis.call('ZREM', E, tok)
end
-- Each run removes at most 100 expired locks; lookups skip the others.
for _, tok in ipairs(redis.call('ZRANGEBYSCORE', E, '-inf', now, 'LIMIT', 0, 100)) do drop(tok) end
local function live(tok)
  local v = redis.call('HGET', L, tok)
  if not v then return nil end
  local l = cjson.decode(v)
  if l.x ~= 0 and l.x <= now then return nil end
  l.t = tok
  return l
end
local function rooted(lo, hi, out, deepOnly, skipRoot)
  for _, m in ipairs(redis.call('ZRANGEBYLEX', R, lo, hi)) do
    local p = string.find(m, '\0', 1, true)
    if not (skipRoot and string.sub(m, 1, p - 1) == skipRoot) then
      local l = live(string.sub(m, p + 1))
      if l and (not deepOnly or l.z == 0) then table.insert(out, l) end
    end
  end
end
local function at(name, out, deepOnly)
  rooted('[' .. name .. '\0', '(' .. name .. '\1', out, deepOnly, nil)
end
local function covering(name, deep)
  local out = {}
  if name ~= '/' then
    at('/', out, true)
    local acc = ''
    local segs = {}
    for s in string.gmatch(name, '[^/]+') do table.insert(segs, s) end
    for i = 1, #segs - 1 do
      acc = acc .. '/' .. segs[i]
      at(acc, out, true)
    end
  end
  at(name, out, false)
  if deep then
    if name == '/' then
      rooted('[/', '(0', out, false, '/')
    else
      rooted('[' .. name .. '/', '(' .. name .. '0', out, false, nil)
    end
  end
  return out
end
local function expires(l)
  if l.d < 0 then return 0 end
  return now + l.d
end
local function put(tok, l)
  l.t = nil
  redis.call('HSET', L, tok, cjson.encode(l))
  if l.x == 0 then
    redis.call('ZADD', E, '+inf', tok)
  else
    redis.call('ZADD', E, l.x, tok)
  end
end
local status, payload = 'ok', ''
if op == 'create' then
  local tok, l = ARGV[3], cjson.decode(ARGV[4])
  for _, o in ipairs(covering(l.r, l.z == 0)) do
    if o.s == 0 or l.s == 0 then status = 'locked' end
  end
  if status == 'ok' and maxLocks > 0 and redis.call('ZCARD', E) >= maxLocks then status = 'full' end
  if status == 'ok' then
    l.x = expires(l)
    put(tok, l)
    redis.call('ZADD', R, 0, l.r .. '\0' .. tok)
  end
elseif op == 'refresh' then
  local l = live(ARGV[3])
  if l then
    local tok = l.t
    l.d = tonumber(ARGV[4])
    l.x = expires(l)
    put(tok, l)
    l.t = tok
    payload = cjson.encode(l)
  else
    status = 'none'
  end
elseif op == 'unlock' then
  if live(ARGV[3]) then drop(ARGV[3]) else status = 'none' end
elseif op == 'get' then
  local l = live(ARGV[3])
  if l then payload = cjson.encode(l) else status = 'none' end
elseif op == 'lookup' then
  payload = cjson.encode(covering(ARGV[3], ARGV[4] == '1'))
else
  return redis.error_reply('ERR unknown lock operation ' .. op)
end
return {status, payload, redis.call('ZCARD', E)}
`

var luaLocksSHA = func() string {
	sum := sha1.Sum([]byte(luaLocks))
	return hex.EncodeToString(sum[:])
}()
