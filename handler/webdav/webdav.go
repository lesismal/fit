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
// client_cert or forward_auth middleware on its route does.
package webdav

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	fibhttp "github.com/lesismal/fib/http"
	fibwebdav "github.com/lesismal/fib/webdav"

	"github.com/lesismal/fit/config"
	"github.com/lesismal/fit/internal/dotfile"
	"github.com/lesismal/fit/internal/filepool"
	"github.com/lesismal/fit/logs"
	"github.com/lesismal/fit/module"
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
)

// WebDAV is the handler webdav.
type WebDAV struct {
	Root                  string           `json:"root" fit:"required" doc:"The directory served. No request reaches outside it, by .. or by a symbolic link that leads out. It must exist."`
	Prefix                string           `json:"prefix,omitempty" doc:"The URL path the directory is served under, taken off each request's path and put in front of every href the handler answers with, as /dav. When left out, the route's own: the part before * of its match.path, when its paths all share it, as /dav for [\"/dav\", \"/dav/*\"]; / for a route matched otherwise, by path_regexp, expr or nothing."`
	ReadOnly              bool             `json:"read_only,omitempty" doc:"Serve the directory without changing it: OPTIONS, GET, HEAD and PROPFIND are served, and every other method, LOCK included, is answered 405. OPTIONS then reports WebDAV class 1 alone, with which macOS and Windows mount the share read-only."`
	Dotfiles              string           `json:"dotfiles,omitempty" enum:"allow,deny" default:"\"allow\"" doc:"Whether files and directories whose names start with a dot are served: allow serves them as other names, as macOS Finder needs for the ._ and .DS_Store files it writes beside those it copies; deny answers a request for one, or for anything under a dot directory, 404, refuses one as the destination of a COPY or MOVE with 403, and leaves such names out of PROPFIND and listings, though a DELETE, COPY or MOVE of their directory takes them along. On Windows deny also hides a name shaped as an 8.3 short name, as GIT~1 for .git. Names starting with .davprops or .fib-webdav-, the handler's own, are refused 403 either way. allow when left out."`
	MaxUploadBytes        int64            `json:"max_upload_bytes,omitempty" min:"0" doc:"The largest PUT body, in bytes: one whose Content-Length is larger is answered 413 before anything is written, and one streamed past it is given up at once, its temporary file removed and the old content left, and answered 413. Every body is bounded by limits.max_body_bytes too, 16 MiB by default, which applies to every listener: raise it for larger uploads. No bound of the handler's own when left out or 0."`
	MaxLockTimeout        *config.Duration `json:"max_lock_timeout,omitempty" default:"\"1h\"" doc:"The longest a lock is granted for without a refresh, whatever the client asks. 1h when left out."`
	MaxLocks              int              `json:"max_locks,omitempty" min:"0" default:"10000" doc:"The most locks the handler holds at once; a LOCK past it is answered 503 with Retry-After. davfs2 takes a lock for each file it opens. 10000 when left out or 0."`
	AllowPropfindInfinity bool             `json:"allow_propfind_infinity,omitempty" doc:"Let PROPFIND list a whole tree, Depth infinity, which a request with no Depth header asks for too. Without it such a request is refused 403, as Apache's mod_dav does by default, and clients list one collection at a time."`
	MaxPropfindResponses  int              `json:"max_propfind_responses,omitempty" min:"0" default:"100000" doc:"The most resources one PROPFIND answers for; past it the answer ends with a 507 for the request's URL. 100000 when left out or 0."`
	MaxXMLBytes           int64            `json:"max_xml_bytes,omitempty" min:"0" default:"1048576" doc:"The largest XML body of a PROPFIND, PROPPATCH or LOCK, in bytes; a larger one is answered 413. 1 MiB when left out or 0."`
	DiskIOTimeout         *config.Duration `json:"disk_io_timeout,omitempty" default:"\"30s\"" doc:"How long a request's disk work may wait for a worker of the pool it runs on before the request is answered 503 with Retry-After, as when the disk is too slow for the requests that keep coming. Once taken up, the work runs as long as the disk takes. 30s when left out."`
	Browse                *bool            `json:"browse,omitempty" default:"true" doc:"Answer a browser's GET of a directory with an HTML list of what is in it. False answers it 403, as nginx's autoindex off does; WebDAV clients list with PROPFIND, which is not affected. True when left out."`

	dav  fibwebdav.Handler
	dir  *fibwebdav.Dir
	pool *filepool.Pool
}

var log = logs.Named(config.LoggerWebDAV)

// Provision opens the root and sets the fib Handler up.
func (w *WebDAV) Provision(ctx *module.Context) error {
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
	prefix := w.Prefix
	if prefix == "" {
		prefix = routePrefix(ctx.RoutePaths())
	} else if !strings.HasPrefix(prefix, "/") {
		return ctx.Errorf("prefix", "%q does not start with /", prefix)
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
	w.dir = dir
	w.pool = sharedPool(timeout)
	graph := ctx.Graph()
	w.dav = fibwebdav.Handler{
		Prefix:                prefix,
		FileSystem:            dir,
		MaxLocks:              w.MaxLocks,
		MaxXMLBytes:           w.MaxXMLBytes,
		AllowPropfindInfinity: w.AllowPropfindInfinity,
		MaxPropfindResponses:  w.MaxPropfindResponses,
		ReadOnly:              w.ReadOnly,
		MaxPutBytes:           w.MaxUploadBytes,
		NoListing:             w.Browse != nil && !*w.Browse,
		Hide:                  hider(w.Dotfiles == dotfile.Deny, dotfile.ShortNames, dotfile.Aliases),
		Logger: func(c *fibhttp.Context, err error) {
			log.Warnf("webdav %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		},
		Offload: offload(w.pool, graph),
	}
	if w.MaxLockTimeout != nil {
		w.dav.MaxLockTimeout = w.MaxLockTimeout.Std()
	}
	return nil
}

// Cleanup closes the root, once the requests that held the config are
// over.
func (w *WebDAV) Cleanup() {
	if w.dir != nil {
		_ = w.dir.Close()
	}
}

// ServeHTTP serves a WebDAV request.
func (w *WebDAV) ServeHTTP(c *fibhttp.Context) { w.dav.ServeHTTP(c) }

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
// the pool's timeout. The config is held while work is queued or running,
// so that the root stays open for it.
func offload(pool *filepool.Pool, graph module.Holder) func(work func(error)) {
	return func(work func(error)) {
		graph.Retain()
		ok := pool.Submit(func() {
			defer graph.Release()
			work(nil)
		}, func() {
			defer graph.Release()
			work(fmt.Errorf("%w (%v)", errPoolTimeout, pool.Timeout()))
		})
		if !ok {
			graph.Release()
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
