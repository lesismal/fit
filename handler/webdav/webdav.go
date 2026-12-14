// Package webdav is the webdav handler: it serves a directory over WebDAV
// (RFC 4918, classes 1 and 2) with fib's webdav package, for Finder,
// Windows Explorer, davfs2, rclone, Cyberduck and the like to mount, sync
// and browse.
//
// Nothing of it runs on a fib worker that could wait for the disk: every
// file system call a request makes, its stat, open, read, write, list,
// rename and remove, runs on a pool of goroutines bounded in size and queue
// (fib's webdav Handler.Offload), and a request the pool cannot take up
// within disk_io_timeout is answered 503 with Retry-After. A PUT is written
// as it arrives, into a temporary file beside its target that replaces it
// only once the body is whole, the body held while more than 1 MiB of it
// waits for the disk; a PROPFIND and a GET are written as the client takes
// them, with no goroutine held while it is behind.
//
// The directory is opened as an os.Root, so no request reaches outside it,
// by .. or by a symbolic link. Names starting with .davprops, where dead
// properties are kept, and .fib-webdav-, the temporary files of uploads,
// copies and moves, are refused with 403. With dotfiles deny, a path with a
// segment that starts with a dot is answered 404, and PROPFIND and listings
// leave such names out; allow, the default, serves them as other names,
// since macOS Finder writes ._ and .DS_Store files beside the ones it
// copies.
//
// The handler does no authentication of its own: a basic_auth,
// client_cert or forward_auth middleware on its route does, and the handler
// reads who it let in from the request's access log entry. Locks are taken
// in that user's name. With user_dirs, each user is served a directory of
// their own, root/<user>, made on their first request; read_only_users and
// write_users say who may change what they are served.
package webdav

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	stdhttp "net/http"

	fibhttp "github.com/lesismal/fib/http"
	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/dotfile"
	"github.com/lesismal/fit/internal/filepool"
	"github.com/lesismal/fit/logs"
	"github.com/lesismal/fit/module"
	"github.com/lesismal/fit/observe"
)

func init() {
	module.Register(module.Info{ID: module.Handlers + ".webdav", New: func() any { return new(WebDAV) },
		Doc: "Serves a directory over WebDAV, for Finder, Windows Explorer, davfs2, rclone and other clients to mount, sync and browse: reads, uploads streamed to disk and replaced whole, collections, copies, moves, properties and locks. Every disk operation runs on a bounded pool, never on fib's workers."})
}

// The defaults of the handler's params.
const (
	DefaultDiskIOTimeout = 30 * time.Second
	// fileQueue bounds the work waiting for a worker of a pool.
	fileQueue = 4096
	// maxHomes bounds the users a handler with user_dirs serves a directory
	// of their own to, for the life of its config: a user past it is
	// answered 503.
	maxHomes = 10000
)

// WebDAV is the handler webdav.
type WebDAV struct {
	Root                  string           `json:"root,omitempty" fit:"common" doc:"The directory served. No request reaches outside it, by .. or by a symbolic link that leads out. It must exist. Set root or library."`
	Library               string           `json:"library,omitempty" doc:"Serve a media_library read-only, in root's place: the files of its items that can be served, their renditions, audio, subtitles and posters, at their paths under their roots, the roots merged into one tree, for Infuse, Kodi, VLC and the like to browse and play. Listings come from the library's catalog, not the disk, and change as each scan ends; files are read on the library's file pool, as the vod handler reads them, and one changed since the scan is answered 404. With it, only prefix, read_only, dotfiles, browse and the PROPFIND and XML bounds apply."`
	Prefix                string           `json:"prefix,omitempty" fit:"common" doc:"The URL path the directory is served under, taken off each request's path and put in front of every href the handler answers with, as /dav. When left out, the route's own: the part before * of its match.path, when its paths all share it, as /dav for [\"/dav\", \"/dav/*\"]; / for a route matched otherwise, by path_regexp, expr or nothing."`
	ReadOnly              bool             `json:"read_only,omitempty" fit:"common" doc:"Serve the directory without changing it: OPTIONS, GET, HEAD and PROPFIND are served, and every other method, LOCK included, is answered 405. OPTIONS then reports WebDAV class 1 alone, with which macOS and Windows mount the share read-only."`
	Dotfiles              string           `json:"dotfiles,omitempty" enum:"allow,deny" default:"\"allow\"" doc:"Whether files and directories whose names start with a dot are served: allow serves them as other names, as macOS Finder needs for the ._ and .DS_Store files it writes beside those it copies; deny answers a request for one, or for anything under a dot directory, 404, refuses one as the destination of a COPY or MOVE with 403, and leaves such names out of PROPFIND and listings, though a DELETE, COPY or MOVE of their directory takes them along. On Windows deny also hides a name shaped as an 8.3 short name, as GIT~1 for .git. Names starting with .davprops or .fib-webdav-, the handler's own, are refused 403 either way. allow when left out."`
	MaxUploadBytes        int64            `json:"max_upload_bytes,omitempty" min:"0" doc:"The largest PUT body, in bytes: one whose Content-Length is larger is answered 413 before anything is written, and one streamed past it is given up at once, its temporary file removed and the old content left, and answered 413. Every body is bounded by limits.max_streamed_body_bytes too, 1 GiB by default, which applies to every listener: raise it for larger uploads. No bound of the handler's own when left out or 0."`
	MaxLockTimeout        *config.Duration `json:"max_lock_timeout,omitempty" default:"\"1h\"" doc:"The longest a lock is granted for without a refresh, whatever the client asks. 1h when left out."`
	MaxLocks              int              `json:"max_locks,omitempty" min:"0" default:"10000" doc:"The most locks the handler holds at once; a LOCK past it is answered 503 with Retry-After. davfs2 takes a lock for each file it opens. 10000 when left out or 0."`
	AllowPropfindInfinity bool             `json:"allow_propfind_infinity,omitempty" doc:"Let PROPFIND list a whole tree, Depth infinity, which a request with no Depth header asks for too. Without it such a request is refused 403, as Apache's mod_dav does by default, and clients list one collection at a time."`
	MaxPropfindResponses  int              `json:"max_propfind_responses,omitempty" min:"0" default:"100000" doc:"The most resources one PROPFIND answers for; past it the answer ends with a 507 for the request's URL. 100000 when left out or 0."`
	MaxXMLBytes           int64            `json:"max_xml_bytes,omitempty" min:"0" default:"1048576" doc:"The largest XML body of a PROPFIND, PROPPATCH or LOCK, in bytes; a larger one is answered 413. 1 MiB when left out or 0."`
	DiskIOTimeout         *config.Duration `json:"disk_io_timeout,omitempty" default:"\"30s\"" doc:"How long a request's disk work may wait for a worker of the pool it runs on before the request is answered 503 with Retry-After, as when the disk is too slow for the requests that keep coming. Once taken up, the work runs as long as the disk takes. 30s when left out."`
	Browse                *bool            `json:"browse,omitempty" fit:"common" default:"true" doc:"Answer a browser's GET of a directory with an HTML list of what is in it. False answers it 403, as nginx's autoindex off does; WebDAV clients list with PROPFIND, which is not affected. True when left out."`
	UserDirs              bool             `json:"user_dirs,omitempty" fit:"common" doc:"Give each user a directory of their own, root/<user>, made on their first request: a user is who a middleware of the route authenticated the request as, and alice is served root/alice as the whole share, reaching nothing of anyone else's, their locks included. A request no middleware authenticated as a user is answered 403, and so is a user whose name cannot be a directory's: empty, starting with a dot, or holding a slash, a backslash, a control character or one of <>:\"|?*, or differing only in case from a user served before. At most 10000 users are served a directory for the life of a config; one past them is answered 503."`
	ReadOnlyUsers         []string         `json:"read_only_users,omitempty" doc:"Users served as read_only serves everyone: OPTIONS, GET, HEAD and PROPFIND, and every other method answered 405. A user is who the middleware of the route authenticated, as basic_auth's username."`
	SharedLocks           *SharedLocks     `json:"shared_locks,omitempty" doc:"Keep the locks in Redis rather than in this instance's memory, so that the instances of fit serving one directory, on NFS say, through a load balancer, see each other's: a file one client locked through one instance cannot be changed by another through another. max_locks then bounds all of theirs together. A lock operation that cannot reach Redis is answered 503 with Retry-After."`
	WriteUsers            []string         `json:"write_users,omitempty" doc:"When set, the only users who may change what they are served; everyone else, a request no middleware authenticated included, is served as read_only serves everyone. A user in read_only_users may not be in it. Anyone may write when left out, but read_only_users."`

	dir *fibwebdav.Dir
	// libfs is the library's tree, with library.
	libfs *libraryFS
	pool  *filepool.Pool
	// rw and ro serve a request without user_dirs: rw who may write, ro who
	// may not. They share the root and the locks.
	rw, ro *fibwebdav.Handler
	// readOnly and writers are ReadOnlyUsers and WriteUsers as sets.
	readOnly, writers map[string]bool
	// locks are the locks of every Handler of the webdav, those of each
	// home among them under the home's name.
	locks shareLocks
	// homes serve each user with user_dirs, keyed by the lowered name.
	homesMu sync.Mutex
	homes   map[string]*home
	// settings are what every Handler of the webdav shares.
	settings fibwebdav.Handler
	// share is the root's locks and counters, which every route serving it
	// shares, kept across reloads (share.go).
	share *share
}

// home is a user's directory with user_dirs, and the Handler that serves it.
type home struct {
	user string
	dav  *fibwebdav.Handler
}

var log = logs.Named(config.LoggerWebDAV)

// Provision opens the root and sets the fib Handler up.
func (w *WebDAV) Provision(ctx *module.Context) error {
	if w.Library != "" {
		prefix, err := w.prefix(ctx)
		if err != nil {
			return err
		}
		return w.provisionLibrary(ctx, prefix)
	}
	if w.Root == "" {
		return ctx.Errorf("root", "set root, the directory served, or library")
	}
	root, err := filepath.Abs(w.Root)
	if err != nil {
		return ctx.Errorf("root", "%v", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return ctx.Errorf("root", "%v", err)
	}
	if !info.IsDir() {
		return ctx.Errorf("root", "%s is not a directory", root)
	}
	prefix, err := w.prefix(ctx)
	if err != nil {
		return err
	}
	dir, err := fibwebdav.NewDir(root)
	if err != nil {
		return ctx.Errorf("root", "%v", err)
	}
	timeout := DefaultDiskIOTimeout
	if w.DiskIOTimeout != nil {
		if timeout = w.DiskIOTimeout.Std(); timeout <= 0 {
			_ = dir.Close()
			return ctx.Errorf("disk_io_timeout", "must be more than 0")
		}
	}
	w.readOnly, w.writers = map[string]bool{}, map[string]bool{}
	for i, u := range w.ReadOnlyUsers {
		if u == "" {
			_ = dir.Close()
			return ctx.Params.Field("read_only_users").Index(i).Errorf("empty user")
		}
		w.readOnly[u] = true
	}
	for i, u := range w.WriteUsers {
		if u == "" || w.readOnly[u] {
			_ = dir.Close()
			if u == "" {
				return ctx.Params.Field("write_users").Index(i).Errorf("empty user")
			}
			return ctx.Params.Field("write_users").Index(i).Errorf("%q is in read_only_users too", u)
		}
		w.writers[u] = true
	}
	w.dir = dir
	w.pool = sharedPool(timeout)
	maxLocks := fibwebdav.DefaultMaxLocks
	if w.MaxLocks > 0 {
		maxLocks = w.MaxLocks
	}
	if sl := w.SharedLocks; sl != nil {
		if err := checkSharedLocks(ctx, sl); err != nil {
			_ = dir.Close()
			return err
		}
	}
	w.share, err = takeShare(ctx.Engine(), root, w.SharedLocks, maxLocks)
	if err != nil {
		_ = dir.Close()
		return ctx.Errorf("shared_locks", "%v", err)
	}
	w.share.pool.Store(&poolRef{pool: w.pool, timeout: timeout})
	w.locks = w.share.locks
	maxPutBytes := w.MaxUploadBytes
	if maxPutBytes == 0 {
		// fib 1.13 bound a PUT at 10 GiB where MaxPutBytes was zero; fit's
		// webdav promises no bound of the handler's own when max_upload_bytes
		// is left out, bounded by limits.max_streamed_body_bytes alone, so a
		// negative removes fib's bound here.
		maxPutBytes = -1
	}
	w.settings = fibwebdav.Handler{
		Prefix:                prefix,
		MaxXMLBytes:           w.MaxXMLBytes,
		AllowPropfindInfinity: w.AllowPropfindInfinity,
		MaxPropfindResponses:  w.MaxPropfindResponses,
		MaxPutBytes:           maxPutBytes,
		NoListing:             w.Browse != nil && !*w.Browse,
		Hide:                  hider(w.Dotfiles == dotfile.Deny, dotfile.ShortNames, dotfile.Aliases),
		Principal:             userOf,
		Logger: func(c *fibhttp.Context, err error) {
			log.Warnf("webdav %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		},
		Offload: offload(w.pool, ctx.Graph(), w.share),
		OnPut:   w.share.put,
	}
	if w.MaxLockTimeout != nil {
		w.settings.MaxLockTimeout = w.MaxLockTimeout.Std()
	}
	if w.UserDirs {
		w.homes = map[string]*home{}
	} else {
		w.rw = w.handler(dir, w.locks, w.ReadOnly)
		w.ro = w.handler(dir, w.locks, true)
	}
	return nil
}

// prefix is the URL path served under: prefix, or the route's.
func (w *WebDAV) prefix(ctx *module.Context) (string, error) {
	if w.Prefix == "" {
		return routePrefix(ctx.RoutePaths()), nil
	}
	if !strings.HasPrefix(w.Prefix, "/") {
		return "", ctx.Errorf("prefix", "%q does not start with /", w.Prefix)
	}
	return w.Prefix, nil
}

// handler returns a fib Handler with the webdav's settings, serving fs with
// the locks ls.
func (w *WebDAV) handler(fs fibwebdav.FileSystem, ls fibwebdav.LockSystem, readOnly bool) *fibwebdav.Handler {
	s := &w.settings
	return &fibwebdav.Handler{
		Prefix:                s.Prefix,
		FileSystem:            fs,
		LockSystem:            ls,
		MaxLockTimeout:        s.MaxLockTimeout,
		MaxXMLBytes:           s.MaxXMLBytes,
		AllowPropfindInfinity: s.AllowPropfindInfinity,
		MaxPropfindResponses:  s.MaxPropfindResponses,
		Logger:                s.Logger,
		Principal:             s.Principal,
		Offload:               s.Offload,
		OnPut:                 s.OnPut,
		ReadOnly:              readOnly,
		Hide:                  s.Hide,
		MaxPutBytes:           s.MaxPutBytes,
		NoListing:             s.NoListing,
	}
}

// AuthenticationAdvised says why the route of a webdav that is not
// read-only wants a middleware that authenticates.
func (w *WebDAV) AuthenticationAdvised() string {
	switch {
	case w.Library != "":
		return ""
	case w.UserDirs:
		return "has user_dirs, which answers 403 every request no middleware authenticated as a user"
	case w.ReadOnly:
		return ""
	case len(w.WriteUsers) > 0:
		return "has write_users, which a request no middleware authenticated is never one of"
	}
	return "lets anyone who reaches it change the files it serves (read_only would not)"
}

// Cleanup closes the root, once the requests that held the config are
// over.
func (w *WebDAV) Cleanup() {
	if w.dir != nil {
		_ = w.dir.Close()
		w.dir = nil
	}
	if w.share != nil {
		giveShare(w.share)
		w.share = nil
	}
}

// ServeHTTP serves a WebDAV request.
func (w *WebDAV) ServeHTTP(c *fibhttp.Context) {
	w.share.count(c)
	if w.libfs != nil && !w.libfs.ready() {
		_ = c.WriteResponse(fibhttp.Response{StatusCode: stdhttp.StatusServiceUnavailable,
			Header: stdhttp.Header{"Retry-After": {"1"}, "Content-Type": {"text/plain; charset=utf-8"}},
			Body:   []byte("the media library is not loaded, or its first scan has not ended\n")})
		return
	}
	user := userOf(c)
	if !w.UserDirs {
		if w.mayWrite(user) {
			w.rw.ServeHTTP(c)
		} else {
			w.ro.ServeHTTP(c)
		}
		return
	}
	if !homeName(user) {
		if user != "" {
			log.Warnf("webdav %s %s: user %q cannot have a directory of that name", c.Request.Method, c.Request.URL.Path, user)
		}
		respond(c, stdhttp.StatusForbidden)
		return
	}
	key := strings.ToLower(user)
	w.homesMu.Lock()
	h := w.homes[key]
	w.homesMu.Unlock()
	if h != nil {
		w.serveHome(c, h, user)
		return
	}
	// The user's directory is made, or found, on the disk pool, and the
	// request goes on from there.
	var oerr error
	job := c.Async(func() {
		if oerr != nil {
			log.Warnf("webdav %s %s: %v", c.Request.Method, c.Request.URL.Path, oerr)
			respond(c, stdhttp.StatusServiceUnavailable)
			return
		}
		h, status, err := w.openHome(user, key)
		if err != nil {
			log.Warnf("webdav %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
			respond(c, status)
			return
		}
		w.serveHome(c, h, user)
	})
	w.settings.Offload(func(err error) {
		oerr = err
		job()
	})
}

// serveHome serves a request of user's with their home h.
func (w *WebDAV) serveHome(c *fibhttp.Context, h *home, user string) {
	if h.user != user {
		log.Warnf("webdav %s %s: user %q differs only in case from %q, whose directory it would share", c.Request.Method, c.Request.URL.Path, user, h.user)
		respond(c, stdhttp.StatusForbidden)
		return
	}
	h.dav.ServeHTTP(c)
}

// openHome makes user's directory when it is not there yet and returns the
// home that serves it, or the status to answer and why. It does I/O: it runs
// on the disk pool.
func (w *WebDAV) openHome(user, key string) (*home, int, error) {
	name := "/" + user
	ctx := context.Background()
	if err := w.dir.Mkdir(ctx, name, 0o777); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, stdhttp.StatusInternalServerError, fmt.Errorf("making the directory of user %q: %w", user, err)
	}
	if info, err := w.dir.Stat(ctx, name); err != nil || !info.IsDir() {
		if err == nil {
			err = errors.New("not a directory")
		}
		return nil, stdhttp.StatusInternalServerError, fmt.Errorf("the directory of user %q: %w", user, err)
	}
	sub, err := w.dir.Sub(name)
	if err != nil {
		return nil, stdhttp.StatusInternalServerError, fmt.Errorf("the directory of user %q: %w", user, err)
	}
	w.homesMu.Lock()
	defer w.homesMu.Unlock()
	if h := w.homes[key]; h != nil {
		return h, 0, nil
	}
	if len(w.homes) >= maxHomes {
		return nil, stdhttp.StatusServiceUnavailable, fmt.Errorf("user %q: %d users already have a directory, the most a config serves", user, maxHomes)
	}
	h := &home{user: user, dav: w.handler(sub, scopedLocks{ls: w.locks, home: name}, !w.mayWrite(user))}
	w.homes[key] = h
	return h, 0, nil
}

// mayWrite reports whether user may change what they are served.
func (w *WebDAV) mayWrite(user string) bool {
	switch {
	case w.ReadOnly || w.readOnly[user]:
		return false
	case len(w.writers) > 0:
		return w.writers[user]
	}
	return true
}

// userOf is who a middleware of the route authenticated the request c
// serves as, "" when none did.
func userOf(c *fibhttp.Context) string {
	if e := observe.EntryOf(c); e != nil {
		return e.User
	}
	return ""
}

// homeName reports whether user can name a directory of root's on every
// platform fit runs on, and one the handler does not hide or keep: not
// empty, ".." or starting with a dot, no slash, backslash or control
// character, none of the characters Windows refuses, not ending in a space or
// a dot, and no device name.
func homeName(user string) bool {
	if user == "" || len(user) > 255 || user[0] == '.' || strings.ContainsAny(user, "/\\<>:\"|?*") {
		return false
	}
	for _, r := range user {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if last := user[len(user)-1]; last == ' ' || last == '.' {
		return false
	}
	return !dotfile.Alias(user)
}

// respond answers c with status and no body, and Retry-After for a 503.
func respond(c *fibhttp.Context, status int) {
	r := fibhttp.Response{StatusCode: status}
	if status == stdhttp.StatusServiceUnavailable {
		r.Header = stdhttp.Header{"Retry-After": {"1"}}
	}
	_ = c.WriteResponse(r)
}

// scopedLocks are a home's locks among those of every home: a lock's root
// is kept with the home's name in front, so that each home reaches its own
// alone, and max_locks bounds them all together.
type scopedLocks struct {
	ls   fibwebdav.LockSystem
	home string
}

func (s scopedLocks) full(name string) string {
	if name == "/" {
		return s.home
	}
	return s.home + name
}

// own returns l with the home taken off its root, or false when it is
// another home's.
func (s scopedLocks) own(l fibwebdav.Lock) (fibwebdav.Lock, bool) {
	switch {
	case l.Root == s.home:
		l.Root = "/"
	case strings.HasPrefix(l.Root, s.home+"/"):
		l.Root = l.Root[len(s.home):]
	default:
		return l, false
	}
	return l, true
}

func (s scopedLocks) Create(now time.Time, d fibwebdav.LockDetails) (string, error) {
	d.Root = s.full(d.Root)
	return s.ls.Create(now, d)
}

func (s scopedLocks) Get(now time.Time, token string) (fibwebdav.Lock, error) {
	l, err := s.ls.Get(now, token)
	if err != nil {
		return l, err
	}
	l, ok := s.own(l)
	if !ok {
		return fibwebdav.Lock{}, fibwebdav.ErrNoSuchLock
	}
	return l, nil
}

func (s scopedLocks) Refresh(now time.Time, token string, d time.Duration) (fibwebdav.Lock, error) {
	if _, err := s.Get(now, token); err != nil {
		return fibwebdav.Lock{}, err
	}
	l, err := s.ls.Refresh(now, token, d)
	if err != nil {
		return l, err
	}
	l, _ = s.own(l)
	return l, nil
}

func (s scopedLocks) Unlock(now time.Time, token string) error {
	if _, err := s.Get(now, token); err != nil {
		return err
	}
	return s.ls.Unlock(now, token)
}

func (s scopedLocks) Lookup(now time.Time, name string, deep bool) []fibwebdav.Lock {
	locks, _ := s.LookupErr(now, name, deep)
	return locks
}

// LookupErr is fib's LookupErrer, failing as the locks of every home do.
func (s scopedLocks) LookupErr(now time.Time, name string, deep bool) ([]fibwebdav.Lock, error) {
	locks, err := lookupLocks(s.ls, now, s.full(name), deep)
	kept := locks[:0]
	for _, l := range locks {
		if l, ok := s.own(l); ok {
			kept = append(kept, l)
		}
	}
	return kept, err
}

// checkSharedLocks checks shared_locks' settings.
func checkSharedLocks(ctx *module.Context, sl *SharedLocks) error {
	at := ctx.Params.Field("shared_locks")
	r := sl.Redis
	if r == nil {
		return at.Field("redis").Errorf("required: the Redis the locks are kept in")
	}
	rat := at.Field("redis")
	if r.Address != "" {
		if _, _, err := net.SplitHostPort(r.Address); err != nil {
			return rat.Field("address").Errorf("%q is not a host and port", r.Address)
		}
	}
	switch {
	case r.Username != "" && r.PasswordFile == "":
		return rat.Field("username").Errorf("username needs password_file")
	case !r.TLS && (r.CAFile != "" || r.CertFile != "" || r.KeyFile != ""):
		return rat.Errorf("ca_file, cert_file and key_file need tls")
	case (r.CertFile == "") != (r.KeyFile == ""):
		return rat.Errorf("cert_file and key_file go together")
	case sl.RequestTimeout != nil && sl.RequestTimeout.Std() <= 0:
		return at.Field("request_timeout").Errorf("must be more than 0")
	case sl.Name != "" && strings.ContainsAny(sl.Name, "\x00\r\n"):
		return at.Field("name").Errorf("holds a control character")
	}
	return nil
}

// routePrefix is the prefix a route's paths share: each with its * and
// then its trailing slash taken off, when that comes to the same for all;
// "" (the root) otherwise.
func routePrefix(paths []string) string {
	prefix := ""
	for i, p := range paths {
		p = strings.TrimSuffix(p, "*")
		p = strings.TrimRight(p, "/")
		if i > 0 && p != prefix {
			return ""
		}
		prefix = p
	}
	return prefix
}

// hider returns the Hide of fib's Handler: dotfiles, and on Windows names
// of the shape of 8.3 short names, when deny, and on Windows, whatever
// dotfiles says, names Windows would open another file or a device for.
// It is nil when nothing is hidden.
func hider(deny, shortNames, aliases bool) func(string) bool {
	if !deny && !aliases {
		return nil
	}
	return func(name string) bool {
		if deny && (strings.HasPrefix(name, ".") || shortNames && dotfile.HasShortName(name)) {
			return true
		}
		return aliases && dotfile.Alias(name)
	}
}

// errPoolFull and errPoolTimeout are what Offload refuses work with.
var (
	errPoolFull    = errors.New("webdav: the disk pool's queue is full")
	errPoolTimeout = errors.New("webdav: the disk pool did not take the work up in time")
)

// offload is fib's Handler.Offload on pool: the work runs on a worker of
// the pool, or is refused when the queue is full or the work waited past
// the pool's timeout, which st counts. The config is held while work is
// queued or running, so that the root stays open for it.
func offload(pool *filepool.Pool, graph module.Holder, st *share) func(work func(error)) {
	return func(work func(error)) {
		graph.Retain()
		ok := pool.Submit(func() {
			defer graph.Release()
			work(nil)
		}, func() {
			defer graph.Release()
			st.overloaded.Add(1)
			work(fmt.Errorf("%w (%v)", errPoolTimeout, pool.Timeout()))
		})
		if !ok {
			graph.Release()
			st.overloaded.Add(1)
			work(errPoolFull)
		}
	}
}

var (
	poolsMu sync.Mutex
	pools   = map[time.Duration]*filepool.Pool{}
)

// sharedPool is the pool the webdav handlers with a disk_io_timeout of
// timeout share: a worker a CPU, and up to 4 a CPU, at least 16, while the
// disk keeps them waiting, as the static handler's (see filepool.Pool).
// A pool lives as long as the process, so there is one for each timeout
// configs have used.
func sharedPool(timeout time.Duration) *filepool.Pool {
	poolsMu.Lock()
	defer poolsMu.Unlock()
	p := pools[timeout]
	if p == nil {
		p = filepool.New(max(16, 4*goruntime.GOMAXPROCS(0)), fileQueue, timeout)
		pools[timeout] = p
	}
	return p
}
